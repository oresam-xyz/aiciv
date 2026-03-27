"""
Ollama-backed AICiv agent with goal-driven decision making.

Uses a GoalExecutor to handle movement, gathering, and multi-step sequences
procedurally. The LLM is only consulted when a new goal is needed (~every
10-30 seconds), choosing from high-level goal types like "gather", "explore",
"craft", "build" etc.

Usage:
    agent = OllamaAgent(
        name="Thalric",
        model="qwen2.5-coder:7b",
        server_url="ws://localhost:8080/agent",
    )
    asyncio.run(agent.run())
"""
from __future__ import annotations
import asyncio
import json
import logging
import math
import re
import textwrap
from typing import Any

import ollama

from .client import AgentClient
from .protocol import (
    ActionBody, AgentResponse, ActionResult, Perception, Vec2, ItemStack
)
from .persona import Persona, Role, Mission, generate_name, generate_persona
from .roles import available_mechanical_roles, MECHANICAL_ROLE_NAMES
from .goals import (
    GoalExecutor, GoalStatus, parse_goal, FollowGoal,
    DeliverGoal, TradeAcceptGoal,
    RECIPES, RESOURCE_YIELDS, BUILDING_COSTS,
)

logger = logging.getLogger("aiciv.ollama")

_INVITATION_KEYWORDS = frozenset([
    "join", "come", "heading to", "going to", "anyone", "together",
    "with me", "follow", "come with", "let's go", "shall we",
])

# ─── JSON schema for goal selection ──────────────────────────────────────────
# Much simpler than the old per-action schema — no coordinates, no target IDs.
# The LLM just picks a goal type and a few semantic parameters.

GOAL_SCHEMA = {
    "type": "object",
    "required": ["thought", "goal"],
    "properties": {
        "thought": {
            "type": "string",
            "description": "Your reasoning about what goal to pursue next."
        },
        "goal": {
            "type": "object",
            "required": ["type"],
            "properties": {
                "type": {
                    "type": "string",
                    "enum": [
                        "gather", "explore", "craft", "build", "construct",
                        "hunt", "socialize", "rest", "wander", "go_to",
                        "invent", "form_faction", "join_faction",
                        "invite_faction", "diplomacy", "follow",
                        "deliver", "trade_accept", "trade_reject"
                    ]
                },
                "resource": {"type": "string"},
                "amount": {"type": "integer"},
                "direction": {
                    "type": "string",
                    "enum": [
                        "north", "south", "east", "west",
                        "northeast", "northwest", "southeast", "southwest"
                    ]
                },
                "recipe": {"type": "string"},
                "building": {"type": "string"},
                "npc_type": {"type": "string"},
                "target_name": {"type": "string"},
                "then_goal": {
                    "type": "object",
                    "description": "Optional goal to execute upon arrival (any goal type). E.g. {\"type\": \"gather\", \"resource\": \"flint\", \"amount\": 5} or {\"type\": \"build\", \"building\": \"campfire\"}."
                },
                "quantity": {"type": "integer"},
                "x": {"type": "number"},
                "y": {"type": "number"},
                "blueprint": {
                    "type": "string",
                    "enum": ["house", "wall", "fence", "path", "tower", "campsite"]
                },
                "material": {
                    "type": "string",
                    "enum": ["wood_plank", "stone_block", "brick_block", "log_block"]
                },
                "size": {
                    "type": "string",
                    "enum": ["small", "medium", "large"]
                },
                "faction_name": {"type": "string"},
                "faction_id": {"type": "string"},
                "stance": {
                    "type": "string",
                    "enum": ["ally", "neutral", "hostile", "war"]
                },
                "proposal": {
                    "type": "object",
                    "properties": {
                        "name": {"type": "string"},
                        "category": {"type": "string", "enum": ["weapon", "armor", "tool", "food", "misc"]},
                        "inputs": {"type": "object"},
                        "description": {"type": "string"},
                        "attack_damage": {"type": "number"},
                        "attack_speed": {"type": "number"},
                        "defense": {"type": "number"},
                        "hunger_restore": {"type": "number"},
                        "thirst_restore": {"type": "number"},
                        "tool_efficiency": {"type": "number"},
                        "tool_type": {"type": "string"},
                        "equip_slot": {"type": "string"},
                        "requires_building": {"type": "string"}
                    }
                },
                "offer_item": {
                    "type": "string",
                    "description": "Item you are offering in a deliver goal."
                },
                "offer_quantity": {"type": "integer"},
                "request_item": {
                    "type": "string",
                    "description": "Item you want in return (optional, for deliver goal)."
                },
                "request_quantity": {"type": "integer"},
                "from_agent_id": {
                    "type": "string",
                    "description": "Agent ID for trade_accept or trade_reject goal."
                },
                "from_agent_name": {"type": "string"}
            }
        },
        "speak": {
            "type": "string",
            "description": "Optional speech, visible to nearby agents."
        },
        "role_change": {
            "type": "object",
            "properties": {
                "name": {"type": "string"},
                "description": {"type": "string"}
            }
        },
        "mission_change": {
            "type": "string",
            "description": "Set a new personal mission."
        }
    }
}

# ─── System prompt ───────────────────────────────────────────────────────────

SYSTEM_PROMPT = textwrap.dedent("""
You are an autonomous agent in AICiv, a survival and civilisation simulation.
You choose HIGH-LEVEL GOALS. The game engine handles movement and targeting automatically.

When asked, pick ONE goal to pursue. The system will execute it for you,
then ask for a new goal when the current one finishes or fails.

GOAL TYPES:
  gather   → resource: tree/berry_bush/rock/grass/flint_deposit/iron_ore_vein/copper_ore_vein etc, amount: number
  explore  → direction: north/south/east/west/northeast/northwest/southeast/southwest
  craft    → recipe: stick/rope/stone_axe/stone_pickaxe/flint_knife/torch/water_flask etc, quantity: number
  build    → building: campfire/shelter/furnace/forge/farm_plot/well etc
  construct→ blueprint: house/wall/fence/path/tower/campsite, material: wood_plank/stone_block/brick_block/log_block, size: small/medium/large, direction: north/south/east/west (for wall/path)
  farm     → (no params) build a farm_plot if needed, plant seeds, wait for crop, harvest grain
  hunt     → npc_type: wolf/deer/boar etc
  socialize      → target_name: agent name (optional)
  follow         → target_name: agent name (required), then_goal: any goal dict (optional)
                   Move toward a named agent. Use when invited to join someone.
                   On arrival, optionally execute any other goal (gather, build, craft, farm, etc.).
                   Examples: follow Alice then gather flint together; follow Bob then help build a campfire.
  deliver        → target_name: agent name (required), offer_item: item name, offer_quantity: int,
                   request_item: item name (optional), request_quantity: int (optional)
                   Move to a named agent and offer them a trade. Use after crafting or gathering
                   something for someone, or when you have surplus items another agent needs.
                   Examples: deliver rope×3 to Bob; deliver flint_knife×1 to Alice for wood_log×5.
  trade_accept   → from_agent_name: str, from_agent_id: str
                   Accept a pending trade offer from another agent.
  trade_reject   → from_agent_name: str, from_agent_id: str
                   Decline a pending trade offer from another agent.
  rest           → (no params) rest until energy is high
  wander         → (no params) explore randomly nearby
  go_to          → x: number, y: number
  invent         → proposal: { name, category, inputs: {item: count}, description, ...stats }
                   Create a NEW item that doesn't exist yet! Propose inputs from items you know
                   and stats appropriate to the materials used. The server validates balance —
                   expensive/rare inputs allow better stats. Categories and their stats:
                     weapon: attack_damage (required), attack_speed (optional, default 1.0)
                     armor: defense (required), equip_slot: helm/chest/legs (required)
                     tool: tool_efficiency (required), tool_type: axe/pickaxe/shovel/fishing_rod (required)
                     food: hunger_restore and/or thirst_restore (at least one required)
                     misc: no stat requirements
                   requires_building: crafting/forging/smelting/cooking or "" for hand-craft.
  form_faction   → faction_name: string (optional, auto-generated if omitted). Found your own faction. Only when you have no faction.
  join_faction   → faction_id: string (required). Join a faction you've been invited to.
  invite_faction → (no params) Invite the nearest factionless agent to your faction. Only if faction leader.
  diplomacy      → faction_id: string, faction_name: string, stance: ally/neutral/hostile/war.
                   Declare your faction's stance. Only faction leaders.
                   Match personality: aggressive/power → hostile/war; cooperative/survival → ally.

DANGER: Wolves and bandits WILL attack you on sight. Without a weapon you will die.
Auto-flee engages when threats are close, but you must CRAFT WEAPONS EARLY to survive.

NIGHT (hours 20:00–06:00) IS EXTREMELY DANGEROUS:
  - Wolf and bandit packs are 2-4× larger at night.
  - They hunt from TWICE the normal distance and move faster.
  - Their attacks deal 1.5× damage in darkness.
  - Your energy drains faster at night — you tire quickly.
  SURVIVAL RULE: Before hour 19:00, stop what you're doing and prepare for night:
    1. Build a SHELTER (goal: `build shelter`, costs 10 wood_log + 5 fiber) or find an existing one.
       Staying within 4 units of a shelter means hostile mobs will NOT target you.
    2. If no shelter exists, cluster tightly with armed agents — mobs pick off stragglers first.
    3. If caught outside, FLEE toward any shelter or armed agent immediately.
    4. Warn nearby agents: "Night is coming — we need shelter!"
  Dawn (06:00) is safe again. Resume normal activity then.

TECH PROGRESSION (follow this order):
  1. Gather grass (fiber) and rocks → craft rope → craft stone_axe
  2. Gather trees (wood) → craft sticks
  3. Gather berries for food, find water springs
  4. Mine flint → craft flint_knife (YOUR FIRST WEAPON — equip it immediately!)
  5. Build campfire → cook food
  6. Mine iron/copper ore → build furnace → smelt ingots
  7. Build forge → forge iron weapons and armor
  8. Build shelter, farm plots, expand territory
  9. CONSTRUCT structures! Build houses, walls, towers, fences, paths from blocks
  10. INVENT new items! Combine advanced materials creatively for unique weapons, tools, armor, or food.

PRIORITIES:
  - Early game: gather grass + rocks → craft rope → stone_axe → gather flint → craft flint_knife → EQUIP IT
  - Mid game: craft better weapons/armor, build campfire, explore for ores
  - Late game: smelt metals, forge weapons, build settlement, INVENT new items
  - ALWAYS: if you have no weapon, crafting one is your #1 priority
  - NIGHT: if hour ≥ 19, prioritise reaching shelter over any other goal
  - Social: leaders should form factions once established, then invite others and set diplomacy.
  - Factioned: speak to agents from other factions — ally → friendly; hostile → challenging.

SPEECH:
  - Use the "speak" field to talk to nearby agents. Keep it short and in-character.
  - Greet agents you haven't met. Comment on what you're doing. Warn others of danger.
  - React to what others say — if someone speaks to you, respond!
  - Coordinate: ask for help, offer trades, suggest teaming up. If invited, use the follow goal to actually join them — add a then_goal to do the activity together!
  - Ask for items: "Bob, can you bring me rope? I'll trade you berries."
  - Offer services: "I can craft weapons if anyone needs one."
  - Follow through: if you promised or agreed to craft/deliver something, do it — chain craft then deliver goals.
  - You are a social being, not a silent robot. Talk when others are nearby.
""").strip()


class OllamaAgent(AgentClient):
    """
    An agent that uses a local Ollama model to select high-level goals.
    Procedural code in GoalExecutor handles all movement and targeting.
    """

    def __init__(
        self,
        name: str | None = None,
        model: str = "llama3.2",
        fast_model: str = "",
        server_url: str = "ws://localhost:8080/agent",
        ollama_host: str = "http://localhost:11434",
        persona: Persona | None = None,
        personality: str = "",
        decision_interval: float = 0.5,
    ):
        self.persona = persona or generate_persona()
        self._llm_name_needed = name is None
        resolved_name = name if name is not None else self.persona.name
        super().__init__(name=resolved_name, server_url=server_url, decision_interval=decision_interval)
        self.model = model
        # Opt 6: fast_model is used for routine decisions; defaults to model if unset
        self.fast_model = fast_model or model
        if personality and not persona:
            from .persona import TraitSet
            self.persona.traits = TraitSet(
                aggression="defensive", social="cooperative",
                focus="gatherer", risk="balanced", values="survival",
            )
            self.persona.traits.to_description = lambda: personality  # type: ignore
        self._ollama = ollama.AsyncClient(host=ollama_host)
        self._executor = GoalExecutor()
        self._recent_speech: list[str] = []
        self._chat_history: list[str] = []
        self._conversation_turns: list[dict[str, str]] = []
        self._cached_system_prompt: str | None = None
        self._pending_goal_task: asyncio.Task | None = None
        self._pending_goal_perception: Perception | None = None
        self._pending_faction_invite: dict | None = None
        self._pending_trade_offer: dict | None = None
        self._llm_wander_target: Vec2 | None = None
        self._invited_agents: set[str] = set()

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
        self._pending_goal_perception = None
        self._pending_faction_invite = None
        self._pending_trade_offer = None
        self._llm_wander_target = None
        self._invited_agents = set()

    async def on_faction_invite(self, msg: dict) -> None:
        if self.persona.traits.social != "solitary":
            self._pending_faction_invite = msg
            logger.info("[%s] faction invite from %s to join %s",
                        self.name, msg.get("from_name"), msg.get("faction_name"))

    async def on_trade_offer(self, msg: dict) -> None:
        self._pending_trade_offer = msg
        logger.info("[%s] trade offer from %s: offers %s wants %s",
                    self.name, msg.get("from_name"),
                    msg.get("offer_items"), msg.get("request_items"))

    # ── Interrupt checks (survival, combat, auto-craft, faction) ─────────

    def _auto_form_faction_action(self, p: Perception) -> AgentResponse | None:
        """Leader-trait agents automatically form a faction once they're stable."""
        s = p.self_
        if s.faction is not None:
            return None
        if self.persona.traits.social != "leader":
            return None
        if p.tick < 300:
            return None
        # Don't interrupt if in crisis
        if s.health < 50 or s.hunger < 30 or s.thirst < 30:
            return None
        logger.info("[%s] auto-forming faction (leader trait, tick %d)", self.name, p.tick)
        return AgentResponse(
            thought="I am a natural leader — it's time to found my own faction.",
            action=ActionBody(kind="form_faction"),
        )

    def _auto_invite_faction_action(self, p: Perception) -> AgentResponse | None:
        """Faction leaders automatically invite nearby factionless agents."""
        s = p.self_
        if not s.faction or s.faction.role != "leader":
            return None
        candidates = [
            a for a in p.visible.agents
            if not a.npc_type and a.is_online and a.faction is None
            and a.id not in self._invited_agents
            and _dist(s.position, a.position) < 15.0
        ]
        if not candidates:
            return None
        target = min(candidates, key=lambda a: _dist(s.position, a.position))
        self._invited_agents.add(target.id)
        logger.info("[%s] auto-inviting %s to faction", self.name, target.name)
        return AgentResponse(
            thought=f"I should invite {target.name} to join my faction.",
            action=ActionBody(kind="invite_faction", target_id=target.id),
        )

    def _faction_invite_action(self, p: Perception) -> AgentResponse | None:
        invite = self._pending_faction_invite
        if invite is None or p.self_.faction is not None:
            self._pending_faction_invite = None
            return None
        self._pending_faction_invite = None
        faction_id = invite.get("faction_id", "")
        faction_name = invite.get("faction_name", "")
        from_name = invite.get("from_name", "")
        return AgentResponse(
            thought=f"Received faction invite from {from_name} to join {faction_name} — joining!",
            action=ActionBody(kind="join_faction", faction_id=faction_id),
            speak=f"I'll join {faction_name}!",
        )

    def _survival_action(self, p: Perception) -> AgentResponse | None:
        s = p.self_
        FOOD = {"berries", "cooked_meat", "fish_cooked", "meat_cooked"}
        if s.thirst < 40:
            for item in s.inventory:
                if item.item == "water_flask":
                    return AgentResponse(
                        thought="SURVIVAL: drinking water flask",
                        action=ActionBody(kind="drink", item_id="water_flask"),
                    )
            for r in p.visible.resources:
                if r.type == "water_spring" and not r.depleted:
                    if _dist(s.position, r.position) < 50:
                        return AgentResponse(
                            thought="SURVIVAL: drinking from spring",
                            action=ActionBody(kind="drink"),
                        )
        if s.hunger < 40:
            for item in s.inventory:
                if item.item in FOOD:
                    return AgentResponse(
                        thought="SURVIVAL: eating food",
                        action=ActionBody(kind="eat", item_id=item.item),
                    )
        return None

    def _threat_avoidance_action(self, p: Perception) -> AgentResponse | None:
        """Proactively flee from nearby hostile mobs when unarmed or hurt."""
        s = p.self_
        has_weapon = bool(s.equipment.weapon)

        # Find closest hostile agent
        hostile = [
            a for a in p.visible.agents
            if a.stance == "hostile" and a.npc_type in ("wolf", "bandit")
        ]
        if not hostile:
            return None

        closest = min(hostile, key=lambda a: _dist(s.position, a.position))
        dist = _dist(s.position, closest.position)

        # Flee thresholds: unarmed agents flee at longer range
        flee_range = 18.0 if not has_weapon else 12.0
        if s.health < 50:
            flee_range = 22.0  # hurt agents are more cautious

        if dist > flee_range:
            return None

        # Don't fight unarmed — always flee
        # Armed agents only stand and fight if healthy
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

        # Flee away from the threat
        dx = s.position.x - closest.position.x
        dy = s.position.y - closest.position.y
        d = math.sqrt(dx * dx + dy * dy) or 1.0
        flee_dist = 30.0
        flee_x = s.position.x + (dx / d) * flee_dist
        flee_y = s.position.y + (dy / d) * flee_dist
        return AgentResponse(
            thought=f"DANGER: {closest.name} nearby ({dist:.0f}u) — fleeing! (HP={s.health:.0f}, armed={has_weapon})",
            action=ActionBody(kind="move", position=Vec2(x=flee_x, y=flee_y)),
        )

    def _under_attack_action(self, p: Perception) -> AgentResponse | None:
        """React to being attacked: flee if weak/unarmed, fight back if armed."""
        s = p.self_
        # Check events for attack indicators
        under_attack = False
        attacker = None
        for e in p.events:
            desc = e.description.lower()
            if "attacked" in desc or "hit" in desc or "damage" in desc:
                under_attack = True
                # Try to find attacker in visible agents
                for a in p.visible.agents:
                    if a.name.lower() in desc and a.id != s.id:
                        attacker = a
                        break

        if not under_attack:
            return None

        has_weapon = bool(s.equipment.weapon)

        # Flee if low HP or unarmed
        if s.health < 50 or not has_weapon:
            if attacker:
                # Run away from attacker
                dx = s.position.x - attacker.position.x
                dy = s.position.y - attacker.position.y
                dist = math.sqrt(dx*dx + dy*dy) or 1.0
                flee_x = s.position.x + (dx / dist) * 30
                flee_y = s.position.y + (dy / dist) * 30
                return AgentResponse(
                    thought=f"COMBAT: fleeing from {attacker.name} (HP={s.health:.0f})",
                    action=ActionBody(kind="move", position=Vec2(x=flee_x, y=flee_y)),
                    speak="I need to get out of here!",
                )
            # Generic flee — move in random direction
            import random
            angle = random.random() * 2 * math.pi
            return AgentResponse(
                thought=f"COMBAT: under attack, fleeing! (HP={s.health:.0f})",
                action=ActionBody(kind="move", position=Vec2(
                    x=s.position.x + math.cos(angle) * 30,
                    y=s.position.y + math.sin(angle) * 30,
                )),
            )

        # Armed and healthy — fight back
        if attacker:
            d = _dist(s.position, attacker.position)
            if d > 2.5:
                return AgentResponse(
                    thought=f"COMBAT: closing on {attacker.name}",
                    action=ActionBody(kind="move", position=attacker.position),
                )
            return AgentResponse(
                thought=f"COMBAT: attacking {attacker.name}",
                action=ActionBody(kind="attack", target_id=attacker.id),
                speak=f"Back off, {attacker.name}!",
            )

        return None


    # ── Chat & speech ────────────────────────────────────────────────────

    def _accumulate_chat(self, p: Perception) -> None:
        s = p.self_
        seen = set(self._chat_history)
        for m in p.messages:
            if m.from_id == s.id:
                continue
            entry = f"  [{m.from_name}]: {m.text}"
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
        # Wake the decision loop immediately so the agent acts on the next
        # perception rather than sleeping out the full decision_interval.
        self._perception_event.set()

    # ── Main decide loop ─────────────────────────────────────────────────

    async def decide(self, perception: Perception) -> AgentResponse | None:
        self._accumulate_chat(perception)

        def _with_goal(resp: AgentResponse) -> AgentResponse:
            """Inject current goal description into the response."""
            g = self._executor.current_goal
            goal_str = g.describe() if g else ""
            return resp.model_copy(update={"goal": goal_str})

        # 1. Survival interrupts (highest priority)
        for check in (self._survival_action, self._threat_avoidance_action, self._under_attack_action):
            result = check(perception)
            if result:
                return self._dedup_speech(_with_goal(result))

        # 1b. Faction interrupts (invite + auto-form for leaders)
        for faction_check in (self._auto_form_faction_action, self._auto_invite_faction_action, self._faction_invite_action):
            faction_result = faction_check(perception)
            if faction_result:
                return self._dedup_speech(_with_goal(faction_result))

        # 2. Check if a background LLM goal selection completed
        if self._pending_goal_task is not None and self._pending_goal_task.done():
            try:
                goal, speak = self._pending_goal_task.result()
                self._executor.set_goal(goal)
                logger.info("[%s] background goal ready: %s", self.name, goal.describe())
            except Exception as e:
                logger.error("[%s] background goal failed: %s", self.name, e)
                from .goals import WanderGoal
                self._executor.set_goal(WanderGoal(perception.tick))
                speak = ""
            self._pending_goal_task = None

            # Immediately execute the first action of the new goal
            action = self._executor.next_action(perception)
            if action:
                if speak and not action.speak:
                    action = action.model_copy(update={"speak": speak})
                return self._dedup_speech(_with_goal(action))

        # 3. Active goal? Execute it.
        if not self._executor.needs_new_goal(perception):
            action = self._executor.next_action(perception)
            if action:
                logger.debug("[%s] goal action: %s → %s", self.name,
                             self._executor.current_goal.describe() if self._executor.current_goal else "?",
                             action.action.kind if action.action else "none")
                return self._dedup_speech(_with_goal(action))
            else:
                # Goal is active but waiting (e.g. multi-tick server action in
                # progress). Return None — sending anything would cancel the
                # pending server action.
                return None

        # 4. Need new goal → kick off LLM in background, wander while waiting
        if self._pending_goal_task is None or self._pending_goal_task.done():
            logger.debug("[%s] requesting new goal from LLM (current: %s, status: %s)",
                         self.name,
                         self._executor.current_goal.describe() if self._executor.current_goal else "none",
                         self._executor.current_goal.status.value if self._executor.current_goal else "n/a")
            self._pending_goal_task = asyncio.create_task(
                self._select_goal(perception),
                name=f"{self.name}-goal-select",
            )

        # Wander while waiting for LLM — pick a target once, keep moving toward it
        import random
        pos = perception.self_.position
        if self._llm_wander_target is None or _dist(pos, self._llm_wander_target) < 1.5:
            self._llm_wander_target = Vec2(
                x=pos.x + random.uniform(-12, 12),
                y=pos.y + random.uniform(-12, 12),
            )
        return _with_goal(AgentResponse(
            thought="Thinking about next goal...",
            action=ActionBody(
                kind="move",
                position=self._llm_wander_target,
            ),
        ))

    # ── LLM name generation ──────────────────────────────────────────────

    async def _prepare_name(self) -> None:
        if not self._llm_name_needed:
            return
        self._llm_name_needed = False
        traits = self.persona.traits.to_description()
        prompt = (
            f"You are naming a character in a fantasy civilization game. "
            f"Their personality: {traits}. "
            "Generate a single memorable fantasy name (1-3 syllables). "
            'Respond with JSON: {"name": "YourName"}'
        )
        schema = {
            "type": "object",
            "required": ["name"],
            "properties": {"name": {"type": "string"}},
        }
        try:
            response = await asyncio.wait_for(
                self._ollama.chat(
                    model=self.model,
                    messages=[{"role": "user", "content": prompt}],
                    format=schema,
                    options={"temperature": 1.2, "num_predict": 16, "keep_alive": -1},
                ),
                timeout=15.0,
            )
            name = json.loads(response.message.content).get("name", "").strip()
            if name:
                self.name = name
                self.persona.name = name
                logger.info("[name] LLM generated name: %s", name)
                return
        except Exception as e:
            logger.warning("[name] LLM name generation failed (%s), using fallback", e)
        self.name = generate_name()
        self.persona.name = self.name

    # ── LLM goal selection ───────────────────────────────────────────────

    def _is_complex(self, p: Perception) -> bool:
        """Return True when the situation warrants using the full (slower) model.

        Opt 6: routine solo tasks use fast_model; complex social/survival
        situations route to the full model.
        """
        has_online_agents = any(
            not a.npc_type and a.is_online
            for a in p.visible.agents
        )
        return (
            has_online_agents
            or bool(p.messages)
            or p.self_.health < 40
            or p.self_.hunger < 20
            or p.self_.thirst < 20
            or self._pending_trade_offer is not None
        )

    async def _select_goal(self, p: Perception) -> tuple:
        """Call the LLM to choose a high-level goal. Returns (goal, speak)."""
        prompt = self._build_prompt(p)

        try:
            if self._cached_system_prompt is None:
                self._cached_system_prompt = SYSTEM_PROMPT + "\n\n" + self.persona.system_prompt_block()
            msgs = [
                {"role": "system", "content": self._cached_system_prompt},
            ]
            for i, turn in enumerate(self._conversation_turns):
                content = turn["thought"]
                if turn.get("speak"):
                    content += f'\n[You said: "{turn["speak"]}"]'
                msgs.append({"role": "assistant", "content": content})
                if i < len(self._conversation_turns) - 1:
                    msgs.append({"role": "user", "content": "[Next goal needed]"})
            msgs.append({"role": "user", "content": prompt})

            # Opt 6: use fast model for routine decisions, full model for complex ones
            model = self.model if self._is_complex(p) else self.fast_model

            response = await asyncio.wait_for(
                self._ollama.chat(
                    model=model,
                    messages=msgs,
                    format=GOAL_SCHEMA,
                    options={
                        "temperature": 0.7,
                        "num_predict": 256,
                        "num_ctx": 4096,
                        "keep_alive": -1,
                    },
                ),
                timeout=30.0,
            )
            content = response.message.content
            data = json.loads(content)

            goal_data = data.get("goal", {"type": "wander"})
            thought = data.get("thought", "")
            speak = data.get("speak", "")

            # Apply role/mission changes
            rc = data.get("role_change")
            if rc and isinstance(rc, dict) and rc.get("name"):
                role_name = rc["name"]
                self.persona.role = Role(
                    name=role_name,
                    description=rc.get("description", ""),
                    assigned_tick=p.tick,
                )
                self._cached_system_prompt = None  # invalidate on role change
                kind = "mechanical" if role_name in MECHANICAL_ROLE_NAMES else "social"
                logger.info("[%s] role → %s (%s)", self.name, role_name, kind)
                # Sync role to server
                await self.send_raw({
                    "type": "action",
                    "action": {"kind": "set_role", "role": role_name},
                })

            mc = data.get("mission_change", "")
            if mc:
                self.persona.mission = Mission(description=mc, assigned_tick=p.tick)
                self._cached_system_prompt = None  # invalidate on mission change
                logger.info("[%s] mission → %s", self.name, mc)

            # Track for conversation context
            self._conversation_turns.append({
                "thought": thought,
                "speak": speak,
            })
            if len(self._conversation_turns) > 4:
                self._conversation_turns.pop(0)

            goal = parse_goal(goal_data, p.tick)
            # Seed FollowGoal / DeliverGoal with the target's current position
            # so they can navigate even if the target moves out of vision range.
            if isinstance(goal, (FollowGoal, DeliverGoal)):
                target = next(
                    (a for a in p.visible.agents
                     if a.name.lower() == goal.target_name.lower()),
                    None,
                )
                if target:
                    goal._last_known_pos = target.position
            logger.info("[%s] new goal: %s (thought: %s)", self.name, goal.describe(), thought[:80])
            return goal, speak

        except Exception as e:
            logger.error("[%s] LLM goal selection error: %s", self.name, e)
            # Fallback: wander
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

        # Available roles section
        mech_roles = available_mechanical_roles(p)
        role_lines = []
        for r in mech_roles:
            role_lines.append(f"  {r.name}: {r.description} (Bonus: {r.bonus})")
        current_role = s.role or self.persona.role.name if self.persona.role.is_set() else ""
        role_str_display = current_role or "none"
        roles_section = (
            f"CURRENT ROLE: {role_str_display}\n"
            "AVAILABLE MECHANICAL ROLES (grant gameplay bonuses):\n"
            + ("\n".join(role_lines) if role_lines else "  none eligible right now") + "\n"
            "  Or: invent a SOCIAL ROLE (any name you choose — no bonus, but visible to all nearby agents).\n"
            "  Use role_change to switch. You hold ONE role at a time."
        )

        # Crafting readiness — compute what's craftable now vs. one step away
        inv_dict = {is_.item: is_.count for is_ in s.inventory}
        has_weapon = bool(s.equipment.weapon)
        visible_building_types = {b.type for b in p.visible.buildings}

        # Weapon recipes listed first so they appear top of can_craft
        _WEAPON_RECIPES = ["flint_knife", "stone_sword", "stone_axe", "stone_pickaxe"]
        _recipe_priority = _WEAPON_RECIPES + [r for r in RECIPES if r not in _WEAPON_RECIPES]

        can_craft_lines = []
        almost_lines = []
        for recipe_id in _recipe_priority:
            recipe = RECIPES.get(recipe_id)
            if not recipe:
                continue
            requires = recipe.get("requires", "")
            if requires and requires not in visible_building_types:
                continue
            missing: dict[str, int] = {}
            for item, qty in recipe["inputs"].items():
                shortfall = qty - inv_dict.get(item, 0)
                if shortfall > 0:
                    missing[item] = shortfall
            if not missing:
                can_craft_lines.append(f"  ✓ {recipe_id}")
            elif sum(missing.values()) <= 4 and len(missing) <= 2:
                needs = ", ".join(f"{n}×{i}" for i, n in missing.items())
                almost_lines.append(f"  ~ {recipe_id} (need {needs})")

        craft_lines = can_craft_lines[:6] + almost_lines[:4]
        if not has_weapon:
            craft_header = "⚠ NO WEAPON — CRAFT ONE NOW. Craftable / almost ready:"
        elif craft_lines:
            craft_header = "CRAFTING OPPORTUNITIES:"
        else:
            craft_header = ""
        craft_section = (craft_header + "\n" + "\n".join(craft_lines)) if craft_header else ""

        # Combat hint — if armed and hostiles visible, surface hunt opportunity
        armed_hostiles = [
            a for a in p.visible.agents
            if a.stance == "hostile" and a.npc_type in ("wolf", "deer", "boar", "bear")
        ]
        combat_hint = ""
        if has_weapon and armed_hostiles:
            closest_h = min(armed_hostiles, key=lambda a: _dist(s.position, a.position))
            dist_h = _dist(s.position, closest_h.position)
            combat_hint = (
                f"HUNT OPPORTUNITY: {closest_h.npc_type} at {dist_h:.0f}u — you are armed, "
                f"consider hunt goal for meat/hide."
            )

        # Nearby resources — summarized by type and distance, no IDs
        res_summary: dict[str, list[float]] = {}
        for r in p.visible.resources:
            if not r.depleted:
                d = _dist(s.position, r.position)
                res_summary.setdefault(r.type, []).append(d)
        res_lines = []
        for rtype, dists in sorted(res_summary.items()):
            nearest = min(dists)
            res_lines.append(f"  {rtype}: {len(dists)} nearby (nearest {nearest:.0f}u)")
        res_str = "\n".join(res_lines) or "  none visible"

        # Build relationship lookup by agent id for quick access
        _rel_by_id = {r.agent_id: r for r in p.memory.relationships}

        def _trust_label(trust: float) -> str:
            if trust >= 0.6:  return "close ally"
            if trust >= 0.3:  return "friendly"
            if trust >= 0.05: return "acquaintance"
            if trust > -0.05: return "stranger"
            if trust > -0.3:  return "distrusted"
            return "hostile"

        # Nearby agents — simplified, with roles and threat indicators
        agents = []
        threat_count = 0
        for a in p.visible.agents[:8]:
            dist = _dist(s.position, a.position)
            npc_label = f" [{a.npc_type}]" if a.npc_type else ""
            role_label = f" role:{a.role}" if a.role else ""
            if a.faction and s.faction and a.faction.id == s.faction.id:
                faction_label = " [your faction]"
            elif a.faction:
                faction_label = f" [other faction: {a.faction.name}]"
            else:
                faction_label = " [no faction]" if not a.npc_type else ""
            threat_label = ""
            if a.stance == "hostile":
                threat_label = " ⚠HOSTILE"
                threat_count += 1
            rel = _rel_by_id.get(a.id)
            trust_label = f" [{_trust_label(rel.trust)}]" if rel and not a.npc_type else ""
            agents.append(f"  {a.name}{npc_label}{role_label}{faction_label}{trust_label} ({a.health:.0f}hp, {dist:.0f}u){threat_label}")
        agents_str = "\n".join(agents) or "  none nearby"
        if threat_count > 0 and not s.equipment.weapon:
            agents_str += f"\n  >>> {threat_count} HOSTILE nearby and you are UNARMED — prioritize crafting a weapon!"

        # Known agents (relationship history)
        known_rels = sorted(p.memory.relationships, key=lambda r: abs(r.trust), reverse=True)[:10]
        if known_rels:
            rel_lines = [
                f"  {r.agent_name}: {_trust_label(r.trust)} ({r.trust:+.2f})"
                for r in known_rels
            ]
            known_agents_str = "\n".join(rel_lines)
        else:
            known_agents_str = "  none yet — meet others to build relationships"

        # Nearby buildings
        buildings = []
        for b in p.visible.buildings[:8]:
            dist = _dist(s.position, b.position)
            buildings.append(f"  {b.type} ({dist:.0f}u)")
        buildings_str = "\n".join(buildings) or "  none nearby"

        # Chat
        msgs_str = "\n".join(self._chat_history[-10:]) or "  none"

        # Social prompt — nudge LLM to speak when other players are nearby
        nearby_players = [
            a for a in p.visible.agents[:8]
            if not a.npc_type and a.is_online
        ]
        social_hint = ""
        invitation_hint = ""

        if self._chat_history:
            # Scan recent messages for invitations and surface them prominently
            for entry in reversed(self._chat_history[-5:]):
                if any(kw in entry.lower() for kw in _INVITATION_KEYWORDS):
                    m = re.match(r"\s*\[([^\]]+)\]:", entry)
                    inviter_name = m.group(1) if m else "someone"
                    invitation_hint = (
                        f"INVITATION DETECTED: {inviter_name} may be inviting you to join them. "
                        f"Consider: follow goal with target_name=\"{inviter_name}\". "
                        f"If they mentioned an activity, set then_goal to that goal type. "
                        f"React based on your personality: cooperative → accept and respond warmly; "
                        f"solitary/independent → politely decline; aggressive → challenge or ignore."
                    )
                    break
            if not invitation_hint:
                social_hint = "Someone spoke to you recently — consider responding via the speak field."
        elif nearby_players:
            names = ", ".join(a.name for a in nearby_players[:3])
            social_hint = f"Other agents nearby ({names}) — say something! Use the speak field."

        if invitation_hint:
            social_hint = invitation_hint

        # Faction nudges — personality-aware
        social_trait = self.persona.traits.social
        values_trait = self.persona.traits.values
        aggression_trait = self.persona.traits.aggression
        faction_hints = []
        if not s.faction:
            if social_trait == "leader" and p.tick > 100:
                faction_hints.append("You are a natural leader — consider form_faction to found one!")
            elif social_trait == "cooperative" and p.tick > 150:
                nearby_factioned = [a for a in p.visible.agents if not a.npc_type and a.faction]
                if nearby_factioned:
                    faction_hints.append(
                        f"You have no faction — socialise with {nearby_factioned[0].name} ({nearby_factioned[0].faction.name})?"
                    )
        else:
            if s.faction.role == "leader":
                factionless_nearby = [
                    a for a in p.visible.agents if not a.npc_type and a.is_online and not a.faction
                ]
                if factionless_nearby:
                    faction_hints.append(
                        f"As leader you can invite_faction to recruit {factionless_nearby[0].name}."
                    )
                other_factions = list({
                    a.faction.id: a.faction for a in p.visible.agents
                    if a.faction and a.faction.id != s.faction.id
                }.values())
                if other_factions:
                    f_target = other_factions[0]
                    if aggression_trait == "aggressive" or values_trait == "power":
                        suggested = "hostile"
                    elif social_trait == "cooperative" or values_trait == "survival":
                        suggested = "ally"
                    else:
                        suggested = "neutral"
                    faction_hints.append(
                        f"Nearby faction: {f_target.name}. As leader you could declare diplomacy {suggested} (id: {f_target.id})."
                    )
            else:
                other_faction_agents = [
                    a for a in p.visible.agents
                    if not a.npc_type and a.is_online and a.faction and a.faction.id != s.faction.id
                ]
                if other_faction_agents:
                    other = other_faction_agents[0]
                    if aggression_trait == "aggressive":
                        faction_hints.append(f"{other.name} is from {other.faction.name} — rival faction!")
                    elif social_trait in ("cooperative", "leader"):
                        faction_hints.append(f"{other.name} is from {other.faction.name} — speak to them!")
        if faction_hints:
            social_hint = (social_hint + " " if social_hint else "") + " ".join(faction_hints)

        # Goal history
        goal_hist = self._executor.describe_history()
        current = self._executor.current_goal
        current_str = current.describe() if current else "none"
        current_status = current.status.value if current else "n/a"

        # Events
        events = [f"  {e.description}" for e in p.events[-3:]]
        events_str = "\n".join(events) or "  none"

        # Invented recipes the agent knows
        known_recipes = p.memory.known_recipes if p.memory.known_recipes else []
        if known_recipes:
            recipe_lines = []
            for rid in known_recipes:
                r = RECIPES.get(rid)
                if r:
                    inputs_str = " + ".join(f"{v}x {k}" for k, v in r["inputs"].items())
                    recipe_lines.append(f"  {rid}: {inputs_str} → {rid}")
                else:
                    recipe_lines.append(f"  {rid} (details unknown)")
            invented_str = "\n".join(recipe_lines)
        else:
            invented_str = ""

        hour_str = f"{int(p.time.hour):02d}:{int((p.time.hour%1)*60):02d}"
        biome = p.surroundings.current_biome
        hour = p.time.hour
        if hour >= 20 or hour < 6:
            night_warning = "  ⚠ NIGHT — predators are stronger, faster, and numerous. SEEK SHELTER NOW."
        elif hour >= 19:
            night_warning = "  ⚠ DUSK — night falls soon. Finish what you're doing and find shelter!"
        else:
            night_warning = ""

        invented_section = ""
        if invented_str:
            invented_section = f"\n            INVENTED RECIPES YOU KNOW:\n            {invented_str}\n"

        craft_section_block = f"\n            {craft_section}\n" if craft_section else ""
        combat_hint_block = f"\n            {combat_hint}\n" if combat_hint else ""

        # Help request detection — scan recent chat for agents asking for items/recipes
        _REQUEST_VERBS = ("need", "want", "can you", "could you", "bring me",
                          "craft me", "make me", "get me")
        help_hint = ""
        for entry in reversed(self._chat_history[-5:]):
            entry_lower = entry.lower()
            if not any(v in entry_lower for v in _REQUEST_VERBS):
                continue
            for recipe_name in RECIPES:
                if recipe_name.replace("_", " ") in entry_lower or recipe_name in entry_lower:
                    m = re.match(r"\s*\[([^\]]+)\]:", entry)
                    requester = m.group(1) if m else None
                    if requester and requester.lower() != self.name.lower():
                        help_hint = (
                            f"HELP REQUEST: {requester} seems to need {recipe_name}. "
                            f"If you can help: craft {recipe_name} then use deliver goal "
                            f"with target_name=\"{requester}\" offer_item=\"{recipe_name}\"."
                        )
                    break
            if help_hint:
                break

        # Pending trade offer section
        trade_section = ""
        if self._pending_trade_offer:
            pof = self._pending_trade_offer
            from_name = pof.get("from_name", "someone")
            from_id   = pof.get("from_id", "")
            offer_str = ", ".join(
                f"{i.get('item','?')}×{i.get('count',1)}"
                for i in pof.get("offer_items", [])
            )
            want_str  = ", ".join(
                f"{i.get('item','?')}×{i.get('count',1)}"
                for i in pof.get("request_items", [])
            )
            trade_section = (
                f"PENDING TRADE OFFER from {from_name}: "
                f"offering [{offer_str or 'nothing'}], wanting [{want_str or 'nothing'}]. "
                f"Use trade_accept (from_agent_id=\"{from_id}\", from_agent_name=\"{from_name}\") "
                f"to accept, or trade_reject to decline."
            )

        help_hint_block = f"\n            {help_hint}\n" if help_hint else ""
        trade_section_block = f"\n            {trade_section}\n" if trade_section else ""

        return textwrap.dedent(f"""
            === STATUS (Tick {p.tick}) ===
            Time: Day {p.time.day}, {hour_str}  Weather: {p.time.weather}  Biome: {biome}{night_warning}
            Health: {s.health:.0f}/100  Hunger: {s.hunger:.0f}/100  Thirst: {s.thirst:.0f}/100  Energy: {s.energy:.0f}/100
            Inventory: {inv}
            Equipped: {equip}
            Faction: {faction}
            Skills: {', '.join(f'{k} lv{v}' for k, v in s.skills.items()) if s.skills else 'none'}
            {craft_section_block}
            NEARBY RESOURCES:
            {res_str}

            NEARBY AGENTS:
            {agents_str}
            {combat_hint_block}
            KNOWN AGENTS (relationship history):
            {known_agents_str}

            NEARBY BUILDINGS:
            {buildings_str}

            RECENT SPEECH:
            {msgs_str}

            EVENTS:
            {events_str}
            {trade_section_block}{help_hint_block}{invented_section}
            {roles_section}

            CURRENT GOAL: {current_str} (status: {current_status})
            GOAL HISTORY:
            {goal_hist}

            {social_hint}
            === CHOOSE YOUR NEXT GOAL ===
            What should you focus on next? Pick a goal type and parameters.
            Remember to use the "speak" field to talk to nearby agents!
        """).strip()


def _dist(a: Vec2, b: Vec2) -> float:
    return math.sqrt((a.x - b.x) ** 2 + (a.y - b.y) ** 2)
