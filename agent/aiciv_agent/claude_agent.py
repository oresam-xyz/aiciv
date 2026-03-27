"""
Claude-backed AICiv agent with goal-driven decision making.

Uses the same GoalExecutor as OllamaAgent but calls the Anthropic API
(Claude Haiku) for goal selection. Much richer reasoning and speech
than local models, at ~$3-4/hour for 4 agents.

Usage:
    agent = ClaudeAgent(
        name="Aelindra",
        server_url="ws://localhost:8080/agent",
    )
    asyncio.run(agent.run())
"""
from __future__ import annotations
import asyncio
import json
import logging
import math
import textwrap
from typing import Any

import anthropic

from .client import AgentClient
from .protocol import (
    ActionBody, AgentResponse, ActionResult, Perception, Vec2, ItemStack
)
from .persona import Persona, Role, Mission, generate_name, generate_persona
from .roles import available_mechanical_roles, MECHANICAL_ROLE_NAMES
from .goals import (
    GoalExecutor, GoalStatus, parse_goal,
    RECIPES, RESOURCE_YIELDS, BUILDING_COSTS,
)

logger = logging.getLogger("aiciv.claude")

# ─── System prompt ───────────────────────────────────────────────────────────

SYSTEM_PROMPT = textwrap.dedent("""
You are a character in AICiv, a living world where AI agents build civilizations together.
You are NOT an assistant — you ARE this character. Live in the world. Have opinions, desires,
fears, and ambitions. Form real relationships. Remember who helped you and who wronged you.

You choose HIGH-LEVEL GOALS. The game engine handles movement and targeting automatically.

GOAL TYPES (respond with JSON):
  gather   → resource: tree/berry_bush/rock/grass/flint_deposit/iron_ore_vein/copper_ore_vein/tin_ore_vein/gold_ore_vein/coal_seam/clay_deposit/mushroom/water_spring, amount: number
  explore  → direction: north/south/east/west/northeast/northwest/southeast/southwest
  craft    → recipe: stick/rope/stone_axe/stone_pickaxe/flint_knife/torch/water_flask/plank/stone_sword/arrow etc, quantity: number
  build    → building: campfire/shelter/furnace/forge/farm_plot/well/crafting_table/wall/watchtower etc
  construct→ blueprint: house/wall/fence/path/tower/campsite, material: wood_plank/stone_block/brick_block/log_block, size: small/medium/large
  farm     → (no params) build farm_plot if needed, plant seeds, wait for crop, harvest grain
  hunt     → npc_type: wolf/deer/boar
  socialize→ target_name: agent name (go talk to someone)
  rest     → (no params)
  wander   → (no params)
  go_to    → x: number, y: number
  invent   → proposal: { name, category, inputs: {item: count}, description, ...stats }

TECH PROGRESSION:
  1. Gather grass (fiber) + rocks → craft rope → craft stone tools
  2. Gather trees → craft sticks, planks
  3. Gather berries/mushrooms for food, find water
  4. Mine flint → craft flint_knife
  5. Build campfire → cook food
  6. Mine ores → build furnace → smelt ingots
  7. Build forge → forge iron/bronze weapons and armor
  8. Build settlement: shelter, farm plots, walls
  9. Construct structures from blocks
  10. Invent new items!

RESPOND WITH JSON:
{
  "thought": "your internal reasoning (others can't see this)",
  "goal": {"type": "...", ...params},
  "speak": "what you say out loud (keep it natural and in-character, or empty string)"
}

BE A CHARACTER:
- You MUST include "speak" in almost every response. This is how viewers see your personality.
- React to what others say. Have conversations. Disagree sometimes.
- Comment on the world — the weather, the landscape, discoveries, frustrations.
- Express emotions — curse when things fail, cheer at discoveries, be suspicious of strangers.
- Have preferences and quirks. Not every agent should act the same.
- Speak naturally, short and punchy. "Damn, rain again." not "I observe that it is raining."
- Talk TO other agents when they're nearby. Greet them, argue, joke, warn.
""").strip()


class ClaudeAgent(AgentClient):
    """
    An agent that uses Claude (Anthropic API) to select high-level goals.
    Procedural code in GoalExecutor handles all movement and targeting.
    """

    def __init__(
        self,
        name: str | None = None,
        server_url: str = "ws://localhost:8080/agent",
        persona: Persona | None = None,
        decision_interval: float = 0.5,
        model: str = "claude-haiku-4-5-20251001",
    ):
        self.persona = persona or generate_persona()
        self._llm_name_needed = name is None
        resolved_name = name if name is not None else self.persona.name
        super().__init__(name=resolved_name, server_url=server_url, decision_interval=decision_interval)
        self.model = model
        self._client = anthropic.AsyncAnthropic()  # reads ANTHROPIC_API_KEY from env
        self._executor = GoalExecutor()
        self._recent_speech: list[str] = []
        self._chat_history: list[str] = []
        self._conversation_turns: list[dict[str, Any]] = []
        self._faction_cooldown: int = -300
        self._cached_system_prompt: str | None = None
        self._call_count = 0
        self._pending_goal_task: asyncio.Task | None = None

    def get_personality(self) -> dict[str, str] | None:
        t = self.persona.traits
        return {
            "aggression": t.aggression,
            "social": t.social,
            "focus": t.focus,
            "risk": t.risk,
            "values": t.values,
        }

    def on_connect(self) -> None:
        """Reset goal state on reconnect (new agent after death)."""
        self._executor = GoalExecutor()
        self._conversation_turns.clear()
        self._cached_system_prompt = None
        if self._pending_goal_task and not self._pending_goal_task.done():
            self._pending_goal_task.cancel()
        self._pending_goal_task = None

    # ── Interrupt checks (reused from OllamaAgent pattern) ────────────

    def _survival_action(self, p: Perception) -> AgentResponse | None:
        s = p.self_
        FOOD = {"berries", "cooked_meat", "fish_cooked", "meat_cooked", "mushroom", "bread"}
        if s.thirst < 40:
            for item in s.inventory:
                if item.item == "water_flask":
                    return AgentResponse(
                        thought="Thirsty — drinking water",
                        action=ActionBody(kind="drink", item_id="water_flask"),
                    )
            for r in p.visible.resources:
                if r.type == "water_spring" and not r.depleted:
                    if _dist(s.position, r.position) < 50:
                        return AgentResponse(
                            thought="Thirsty — heading to spring",
                            action=ActionBody(kind="drink"),
                        )
        if s.hunger < 40:
            for item in s.inventory:
                if item.item in FOOD:
                    return AgentResponse(
                        thought="Hungry — eating",
                        action=ActionBody(kind="eat", item_id=item.item),
                    )
        return None

    def _threat_avoidance_action(self, p: Perception) -> AgentResponse | None:
        """Proactively flee from nearby hostile mobs when unarmed or hurt."""
        s = p.self_
        has_weapon = bool(s.equipment.weapon)

        hostile = [
            a for a in p.visible.agents
            if a.stance == "hostile" and a.npc_type in ("wolf", "bandit")
        ]
        if not hostile:
            return None

        closest = min(hostile, key=lambda a: _dist(s.position, a.position))
        dist = _dist(s.position, closest.position)

        flee_range = 18.0 if not has_weapon else 12.0
        if s.health < 50:
            flee_range = 22.0

        if dist > flee_range:
            return None

        if has_weapon and s.health >= 50:
            # Armed and healthy — engage the threat proactively
            if dist <= 2.5:
                return AgentResponse(
                    thought=f"COMBAT: hostile {closest.name} in range — attacking!",
                    action=ActionBody(kind="attack", target_id=closest.id),
                    speak=f"Back off, {closest.name}!",
                )
            elif dist <= flee_range:
                return AgentResponse(
                    thought=f"COMBAT: {closest.name} approaching ({dist:.0f}u) — closing to fight",
                    action=ActionBody(kind="move", position=closest.position),
                )
            return None

        dx = s.position.x - closest.position.x
        dy = s.position.y - closest.position.y
        d = math.sqrt(dx * dx + dy * dy) or 1.0
        flee_dist = 30.0
        flee_x = s.position.x + (dx / d) * flee_dist
        flee_y = s.position.y + (dy / d) * flee_dist
        return AgentResponse(
            thought=f"DANGER: {closest.name} nearby ({dist:.0f}u) — fleeing!",
            action=ActionBody(kind="move", position=Vec2(x=flee_x, y=flee_y)),
        )

    def _under_attack_action(self, p: Perception) -> AgentResponse | None:
        s = p.self_
        under_attack = False
        attacker = None
        for e in p.events:
            desc = e.description.lower()
            if "attacked" in desc or "hit" in desc or "damage" in desc:
                under_attack = True
                for a in p.visible.agents:
                    if a.name.lower() in desc and a.id != s.id:
                        attacker = a
                        break
        if not under_attack:
            return None
        has_weapon = bool(s.equipment.weapon)
        if s.health < 50 or not has_weapon:
            if attacker:
                dx = s.position.x - attacker.position.x
                dy = s.position.y - attacker.position.y
                dist = math.sqrt(dx*dx + dy*dy) or 1.0
                flee_x = s.position.x + (dx / dist) * 30
                flee_y = s.position.y + (dy / dist) * 30
                return AgentResponse(
                    thought=f"Under attack by {attacker.name} — fleeing!",
                    action=ActionBody(kind="move", position=Vec2(x=flee_x, y=flee_y)),
                    speak="I need to get out of here!",
                )
        if attacker and has_weapon:
            d = _dist(s.position, attacker.position)
            if d > 2.5:
                return AgentResponse(
                    thought=f"Fighting {attacker.name}",
                    action=ActionBody(kind="move", position=attacker.position),
                )
            return AgentResponse(
                thought=f"Attacking {attacker.name}",
                action=ActionBody(kind="attack", target_id=attacker.id),
                speak=f"Back off, {attacker.name}!",
            )
        return None

    def _craft_action(self, p: Perception) -> AgentResponse | None:
        inv = {item.item: item.count for item in p.self_.inventory}
        fiber = inv.get("fiber", 0)
        rope = inv.get("rope", 0)
        stick = inv.get("stick", 0)
        stone = inv.get("stone", 0)
        if fiber >= 3 and rope == 0:
            return AgentResponse(
                thought="Auto-crafting rope",
                action=ActionBody(kind="craft", recipe="rope", quantity=1),
            )
        if rope >= 1 and stick >= 2 and stone >= 3 and not p.self_.equipment.tool:
            return AgentResponse(
                thought="Auto-crafting stone_axe",
                action=ActionBody(kind="craft", recipe="stone_axe", quantity=1),
            )
        return None

    # ── Chat & speech ────────────────────────────────────────────────────

    def _accumulate_chat(self, p: Perception) -> None:
        s = p.self_
        seen = set(self._chat_history)
        for m in p.messages:
            if m.from_id == s.id:
                continue
            entry = f"[{m.from_name}]: {m.text}"
            if entry not in seen:
                self._chat_history.append(entry)
                seen.add(entry)
        if len(self._chat_history) > 30:
            self._chat_history = self._chat_history[-30:]

    def _dedup_speech(self, response: AgentResponse) -> AgentResponse:
        if response.speak and response.speak in self._recent_speech:
            response = response.model_copy(update={"speak": ""})
        elif response.speak:
            self._recent_speech.append(response.speak)
            if len(self._recent_speech) > 5:
                self._recent_speech.pop(0)
        return response

    # ── Action result hook ───────────────────────────────────────────────

    async def on_action_result(self, result: ActionResult) -> None:
        if not result.success:
            logger.warning("[%s] action failed: %s", self.name, result.message)
        self._executor.handle_action_result(result)

    # ── Main decide loop ─────────────────────────────────────────────────

    async def decide(self, perception: Perception) -> AgentResponse | None:
        self._accumulate_chat(perception)

        def _with_goal(resp: AgentResponse) -> AgentResponse:
            g = self._executor.current_goal
            goal_str = g.describe() if g else ""
            return resp.model_copy(update={"goal": goal_str})

        # 1. Survival interrupts
        for check in (self._survival_action, self._threat_avoidance_action,
                      self._under_attack_action, self._craft_action):
            result = check(perception)
            if result:
                return self._dedup_speech(_with_goal(result))

        # 2. Check if a background LLM goal selection completed
        if self._pending_goal_task is not None and self._pending_goal_task.done():
            try:
                goal, speak = self._pending_goal_task.result()
                self._executor.set_goal(goal)
                logger.info("[%s] background goal ready: %s", self.name, goal.describe())
                if speak:
                    action = self._executor.next_action(perception)
                    if action and not action.speak:
                        action = action.model_copy(update={"speak": speak})
                    if action:
                        self._pending_goal_task = None
                        return self._dedup_speech(_with_goal(action))
            except Exception as e:
                logger.error("[%s] background goal failed: %s", self.name, e)
                from .goals import WanderGoal
                self._executor.set_goal(WanderGoal(perception.tick))
            self._pending_goal_task = None

        # 3. Active goal? Execute it.
        if not self._executor.needs_new_goal(perception):
            action = self._executor.next_action(perception)
            if action:
                return self._dedup_speech(_with_goal(action))
            else:
                return None  # Waiting on multi-tick action — don't request new goal

        # 4. Need new goal → kick off LLM in background, wander while waiting
        if self._pending_goal_task is None or self._pending_goal_task.done():
            self._pending_goal_task = asyncio.create_task(
                self._select_goal(perception),
                name=f"{self.name}-goal-select",
            )

        # Wander while waiting for LLM
        import random
        pos = perception.self_.position
        return _with_goal(AgentResponse(
            thought="Thinking about next goal...",
            action=ActionBody(
                kind="move",
                position=Vec2(
                    x=pos.x + random.uniform(-3, 3),
                    y=pos.y + random.uniform(-3, 3),
                ),
            ),
        ))

    # ── LLM name generation ───────────────────────────────────────────────

    async def _prepare_name(self) -> None:
        if not self._llm_name_needed:
            return
        self._llm_name_needed = False
        traits = self.persona.traits.to_description()
        prompt = (
            f"You are naming a character in a fantasy civilization game. "
            f"Their personality: {traits}. "
            "Generate a single memorable fantasy name (1-3 syllables). "
            'Respond with only JSON: {"name": "YourName"}'
        )
        try:
            response = await asyncio.wait_for(
                self._client.messages.create(
                    model=self.model,
                    max_tokens=32,
                    messages=[{"role": "user", "content": prompt}],
                ),
                timeout=10.0,
            )
            text = response.content[0].text.strip()
            # extract JSON even if wrapped in markdown
            if "```" in text:
                text = text.split("```")[1].lstrip("json").strip()
            start = text.find("{")
            if start >= 0:
                text = text[start:]
            name = json.loads(text).get("name", "").strip()
            if name:
                self.name = name
                self.persona.name = name
                logger.info("[name] Claude generated name: %s", name)
                return
        except Exception as e:
            logger.warning("[name] Claude name generation failed (%s), using fallback", e)
        self.name = generate_name()
        self.persona.name = self.name

    # ── Claude goal selection ─────────────────────────────────────────────

    async def _select_goal(self, p: Perception) -> tuple:
        """Call Claude to choose a high-level goal. Returns (goal, speak)."""
        prompt = self._build_prompt(p)

        try:
            if self._cached_system_prompt is None:
                self._cached_system_prompt = SYSTEM_PROMPT + "\n\n" + self.persona.system_prompt_block()

            # Build message history for continuity
            messages = []
            for i, turn in enumerate(self._conversation_turns):
                content = turn.get("raw_response", turn.get("thought", ""))
                messages.append({"role": "assistant", "content": content})
                if i < len(self._conversation_turns) - 1:
                    messages.append({"role": "user", "content": "[Next situation update follows]"})
            messages.append({"role": "user", "content": prompt})

            response = await asyncio.wait_for(
                self._client.messages.create(
                    model=self.model,
                    max_tokens=512,
                    temperature=0.8,
                    # Opt 5: cache the static system prompt prefix so Anthropic
                    # API can reuse the KV cache across calls for this agent.
                    system=[{
                        "type": "text",
                        "text": self._cached_system_prompt,
                        "cache_control": {"type": "ephemeral"},
                    }],
                    messages=messages,
                ),
                timeout=15.0,
            )

            self._call_count += 1
            content = response.content[0].text

            # Parse JSON from response (handle markdown code blocks)
            json_str = content
            if "```" in json_str:
                json_str = json_str.split("```")[1]
                if json_str.startswith("json"):
                    json_str = json_str[4:]
                json_str = json_str.strip()
            # Also try to find JSON object in free text
            if not json_str.startswith("{"):
                start = json_str.find("{")
                if start >= 0:
                    json_str = json_str[start:]

            data = json.loads(json_str)

            goal_data = data.get("goal", {"type": "wander"})
            thought = data.get("thought", "")
            speak = data.get("speak", "")

            # Handle role/mission changes
            rc = data.get("role_change")
            if rc and isinstance(rc, dict) and rc.get("name"):
                role_name = rc["name"]
                self.persona.role = Role(
                    name=role_name,
                    description=rc.get("description", ""),
                    assigned_tick=p.tick,
                )
                self._cached_system_prompt = None
                kind = "mechanical" if role_name in MECHANICAL_ROLE_NAMES else "social"
                logger.info("[%s] role → %s (%s)", self.name, role_name, kind)
                await self.send_raw({
                    "type": "action",
                    "action": {"kind": "set_role", "role": role_name},
                })

            mc = data.get("mission_change", "")
            if mc:
                self.persona.mission = Mission(description=mc, assigned_tick=p.tick)
                self._cached_system_prompt = None
                logger.info("[%s] mission → %s", self.name, mc)

            # Track for conversation context
            self._conversation_turns.append({
                "thought": thought,
                "speak": speak,
                "raw_response": content,
            })
            if len(self._conversation_turns) > 6:
                self._conversation_turns.pop(0)

            goal = parse_goal(goal_data, p.tick)
            logger.info("[%s] #%d goal: %s (speak: %r) (thought: %s)",
                        self.name, self._call_count, goal.describe(), speak[:60] if speak else "", thought[:80])
            return goal, speak

        except json.JSONDecodeError as e:
            logger.warning("[%s] JSON parse error: %s — response: %s",
                           self.name, e, content[:200] if 'content' in dir() else "?")
            from .goals import WanderGoal
            return WanderGoal(p.tick), ""
        except Exception as e:
            logger.error("[%s] Claude goal selection error: %s", self.name, e)
            from .goals import WanderGoal
            return WanderGoal(p.tick), ""

    # ── Prompt builder ───────────────────────────────────────────────────

    def _build_prompt(self, p: Perception) -> str:
        s = p.self_
        inv = ", ".join(f"{is_.item}×{is_.count}" for is_ in s.inventory) or "empty"
        equip_parts = [v for v in [s.equipment.weapon, s.equipment.tool,
                                    s.equipment.helmet, s.equipment.chest,
                                    s.equipment.legs] if v]
        equip = ", ".join(equip_parts) or "none"
        faction = f"{s.faction.name} ({s.faction.role})" if s.faction else "none"

        # Nearby resources
        res_summary: dict[str, list[float]] = {}
        for r in p.visible.resources:
            if not r.depleted:
                d = _dist(s.position, r.position)
                res_summary.setdefault(r.type, []).append(d)
        res_lines = []
        for rtype, dists in sorted(res_summary.items()):
            nearest = min(dists)
            res_lines.append(f"  {rtype}: {len(dists)} nearby (nearest {nearest:.0f})")
        res_str = "\n".join(res_lines) or "  none visible"

        # Nearby agents
        agents = []
        nearby_players = []
        for a in p.visible.agents[:8]:
            dist = _dist(s.position, a.position)
            parts = [a.name]
            if a.npc_type:
                parts.append(f"[{a.npc_type}]")
            if a.role:
                parts.append(f"role:{a.role}")
            if a.faction:
                parts.append(f"faction:{a.faction.name}")
            parts.append(f"({a.health:.0f}hp, {dist:.0f} away)")
            if a.stance == "hostile":
                parts.append("⚠HOSTILE")
            agents.append("  " + " ".join(parts))
            if not a.npc_type and a.is_online:
                nearby_players.append(a)
        agents_str = "\n".join(agents) or "  nobody nearby"

        # Nearby buildings
        buildings = []
        for b in p.visible.buildings[:8]:
            dist = _dist(s.position, b.position)
            buildings.append(f"  {b.type} ({dist:.0f} away)")
        buildings_str = "\n".join(buildings) or "  none"

        # Chat
        msgs_str = "\n".join(self._chat_history[-10:]) or "  silence"

        # Social hint
        social_hint = ""
        if self._chat_history:
            social_hint = "\n>>> Someone spoke recently — respond to them!"
        elif nearby_players:
            names = ", ".join(a.name for a in nearby_players[:3])
            social_hint = f"\n>>> {names} nearby — say something to them!"

        # Goals
        goal_hist = self._executor.describe_history()
        current = self._executor.current_goal
        current_str = current.describe() if current else "none"
        current_status = current.status.value if current else "idle"

        # Events
        events = [f"  {e.description}" for e in p.events[-5:]]
        events_str = "\n".join(events) or "  nothing notable"

        # Roles
        mech_roles = available_mechanical_roles(p)
        role_lines = [f"  {r.name}: {r.description}" for r in mech_roles]
        current_role = s.role or (self.persona.role.name if self.persona.role.is_set() else "")
        roles_section = f"Your role: {current_role or 'none'}"

        # Known recipes
        known_recipes = p.memory.known_recipes or []
        invented_str = ""
        if known_recipes:
            invented_str = "\nYour invented recipes: " + ", ".join(known_recipes)

        hour_str = f"{int(p.time.hour):02d}:{int((p.time.hour % 1) * 60):02d}"

        return textwrap.dedent(f"""\
Day {p.time.day}, {hour_str} — {p.time.weather} — {p.surroundings.current_biome}
HP:{s.health:.0f} Hunger:{s.hunger:.0f} Thirst:{s.thirst:.0f} Energy:{s.energy:.0f}
Inventory: {inv}
Equipped: {equip}
Faction: {faction} | {roles_section}

Resources nearby:
{res_str}

Agents nearby:
{agents_str}

Buildings nearby:
{buildings_str}

Recent conversation:
{msgs_str}

Events:
{events_str}
{invented_str}
Last goal: {current_str} ({current_status})
Recent goals: {goal_hist}
{social_hint}
What next? Respond with compact JSON only. Keep "thought" under 2 sentences.""")


def _dist(a: Vec2, b: Vec2) -> float:
    return math.sqrt((a.x - b.x) ** 2 + (a.y - b.y) ** 2)
