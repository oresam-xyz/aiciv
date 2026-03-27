"""
Scripted demo agents — no LLM needed.
Two agents that gather, craft, build, form a faction, and interact.
"""
from __future__ import annotations
import asyncio
import sys, os
sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from aiciv_agent.client import AgentClient
from aiciv_agent.protocol import Perception, AgentResponse, ActionBody, Vec2


class ScriptedAgent(AgentClient):
    """Runs through a scripted sequence of actions."""

    def __init__(self, name: str, script: list[dict], **kw):
        super().__init__(name, decision_interval=1.0, **kw)
        self._script = script
        self._step = 0
        self._wait_ticks = 0
        self._last_tick = 0

    async def decide(self, p: Perception) -> AgentResponse | None:
        if self._step >= len(self._script):
            return None

        # Wait between actions
        if self._wait_ticks > 0:
            if p.tick > self._last_tick:
                self._wait_ticks -= (p.tick - self._last_tick)
                self._last_tick = p.tick
            if self._wait_ticks > 0:
                return None

        self._last_tick = p.tick
        entry = self._script[self._step]
        self._step += 1

        # Optional wait after this action
        self._wait_ticks = entry.get("wait", 15)

        speak = entry.get("speak", "")
        thought = entry.get("thought", "")
        action_data = dict(entry.get("action", {"kind": "wait"}))

        # Resolve relative positions
        if "dx" in action_data or "dy" in action_data:
            dx = action_data.pop("dx", 0)
            dy = action_data.pop("dy", 0)
            action_data["position"] = Vec2(
                x=p.self_.position.x + dx,
                y=p.self_.position.y + dy,
            )

        # Resolve "nearest" resource targets
        if action_data.get("target_id") == "nearest":
            rtype = action_data.pop("resource_type", "")
            target = None
            for r in p.visible.resources:
                if r.type == rtype and not r.depleted:
                    if target is None or self._dist(p, r.position) < self._dist(p, target.position):
                        target = r
            if target:
                action_data["target_id"] = target.id
            else:
                # Skip — resource not found, try next step
                self._wait_ticks = 5
                return AgentResponse(
                    thought=f"Looking for {rtype}...",
                    action=ActionBody(kind="wait"),
                    speak="",
                )

        # Resolve "nearest_agent" targets
        if action_data.get("target_id") == "nearest_agent":
            action_data.pop("target_id")
            if p.visible.agents:
                closest = min(p.visible.agents, key=lambda a: self._dist(p, a.position))
                action_data["target_id"] = closest.id
            else:
                action_data["target_id"] = ""

        action = ActionBody(**action_data)
        return AgentResponse(thought=thought, action=action, speak=speak)

    def _dist(self, p: Perception, pos: Vec2) -> float:
        return ((p.self_.position.x - pos.x) ** 2 + (p.self_.position.y - pos.y) ** 2) ** 0.5


# ─── Scripts ──────────────────────────────────────────────────────────────────

SCRIPT_LEADER = [
    {"speak": "A new dawn... time to build a civilization.", "thought": "Surveying the land", "action": {"kind": "wait"}, "wait": 20},
    {"speak": "First, we need wood.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"speak": "Now fiber from the grass.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "grass"}, "wait": 30},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "grass"}, "wait": 30},
    {"speak": "Crafting sticks and rope.", "action": {"kind": "craft", "recipe": "stick"}, "wait": 20},
    {"action": {"kind": "craft", "recipe": "rope"}, "wait": 25},
    {"speak": "Let me gather some stone.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "flint_deposit"}, "wait": 30},
    {"speak": "A flint knife - our first tool!", "action": {"kind": "craft", "recipe": "flint_knife"}, "wait": 30},
    {"speak": "Now for a stone axe.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "rock"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "rock"}, "wait": 40},
    {"action": {"kind": "craft", "recipe": "stone_axe"}, "wait": 40},
    {"speak": "Equipping the axe.", "action": {"kind": "equip", "item_id": "stone_axe"}, "wait": 10},
    {"speak": "Let's build a campfire to cook food.", "action": {"kind": "build", "building_type": "campfire"}, "wait": 30},
    {"speak": "I shall found the Sunstone Alliance!", "action": {"kind": "form_faction", "faction_name": "Sunstone Alliance"}, "wait": 20},
    {"speak": "Come, friend! Join our faction!", "action": {"kind": "invite_faction", "target_id": "nearest_agent"}, "wait": 20},
    {"speak": "Let's gather berries to eat.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "berry_bush"}, "wait": 30},
    {"action": {"kind": "eat", "item_id": "berries"}, "speak": "Delicious!", "wait": 15},
    {"speak": "Time to explore further.", "action": {"kind": "move", "dx": 15, "dy": 10}, "wait": 30},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"action": {"kind": "craft", "recipe": "plank"}, "wait": 20},
    {"speak": "Torches for the night.", "action": {"kind": "craft", "recipe": "torch"}, "wait": 15},
    {"speak": "Onwards! There's a whole world to discover.", "action": {"kind": "move", "dx": -20, "dy": 15}, "wait": 30},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"speak": "We need more stone for a furnace.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "rock"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "rock"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "rock"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "clay_deposit"}, "speak": "Clay for the furnace.", "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "clay_deposit"}, "wait": 40},
    {"speak": "Building a furnace — the age of metal begins!", "action": {"kind": "build", "building_type": "furnace"}, "wait": 90},
    {"speak": "Now to find iron ore.", "action": {"kind": "move", "dx": 10, "dy": -15}, "wait": 30},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "iron_ore_vein"}, "wait": 50},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "coal_seam"}, "speak": "Coal for smelting.", "wait": 40},
    {"speak": "Our civilization grows stronger every day.", "action": {"kind": "wait"}, "wait": 30},
]

SCRIPT_GATHERER = [
    {"speak": "Greetings! What a beautiful world.", "action": {"kind": "wait"}, "wait": 25},
    {"speak": "I'll start gathering food for us.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "berry_bush"}, "wait": 35},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "berry_bush"}, "wait": 35},
    {"action": {"kind": "eat", "item_id": "berries"}, "speak": "Mmm, fresh berries.", "wait": 15},
    {"speak": "Need some wood too.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"speak": "Making sticks for tools.", "action": {"kind": "craft", "recipe": "stick"}, "wait": 20},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "grass"}, "wait": 30},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "grass"}, "wait": 30},
    {"action": {"kind": "craft", "recipe": "rope"}, "speak": "Rope — useful for everything.", "wait": 25},
    {"speak": "Heading towards that other person.", "action": {"kind": "move", "dx": -8, "dy": -5}, "wait": 25},
    {"action": {"kind": "join_faction"}, "speak": "I'd be honored to join!", "wait": 20},
    {"speak": "Let me gather mushrooms for variety.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "mushroom"}, "wait": 35},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "berry_bush"}, "wait": 35},
    {"speak": "I'll scout ahead.", "action": {"kind": "move", "dx": 20, "dy": 0}, "wait": 30},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"speak": "Found more resources this way!", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "rock"}, "wait": 40},
    {"action": {"kind": "craft", "recipe": "stone_pickaxe"}, "speak": "A pickaxe for mining!", "wait": 40},
    {"action": {"kind": "equip", "item_id": "stone_pickaxe"}, "wait": 10},
    {"speak": "Let me try mining some ore.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "copper_ore_vein"}, "wait": 50},
    {"action": {"kind": "gather", "target_id": "nearest", "resource_type": "copper_ore_vein"}, "wait": 50},
    {"speak": "Copper! This will be valuable.", "action": {"kind": "move", "dx": -15, "dy": 5}, "wait": 30},
    {"speak": "Heading back to share what I found.", "action": {"kind": "gather", "target_id": "nearest", "resource_type": "tree"}, "wait": 40},
    {"action": {"kind": "craft", "recipe": "plank"}, "wait": 20},
    {"speak": "What a productive day. The alliance is strong!", "action": {"kind": "wait"}, "wait": 30},
]


async def main():
    leader = ScriptedAgent("Aelindra", SCRIPT_LEADER)
    gatherer = ScriptedAgent("Tormund", SCRIPT_GATHERER)

    print("Starting demo agents: Aelindra (leader) and Tormund (gatherer)")
    print("Watch them in the viewer at http://localhost:5173")

    await asyncio.gather(leader.run(), gatherer.run())


if __name__ == "__main__":
    import logging
    logging.basicConfig(level=logging.INFO, format="%(asctime)s [%(levelname)s] %(name)s: %(message)s")
    asyncio.run(main())
