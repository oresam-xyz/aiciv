"""
Goal-driven autonomous agent system.

The LLM picks high-level goals (gather, explore, build). Procedural code
handles all movement, targeting, and multi-step execution. The LLM is only
consulted when a goal completes, fails, or times out.
"""
from __future__ import annotations

import math
import random
import time
from abc import ABC, abstractmethod
from enum import Enum
from typing import Optional

from aiciv_agent.protocol import (
    ActionBody,
    AgentResponse,
    Perception,
    Vec2,
)


# ── Data Tables ─────────────────────────────────────────────────────────────

RESOURCE_YIELDS: dict[str, str] = {
    "tree": "wood_log",
    "berry_bush": "berries",
    "mushroom": "mushroom",
    "rock": "stone",
    "iron_ore_vein": "iron_ore",
    "copper_ore_vein": "copper_ore",
    "tin_ore_vein": "tin_ore",
    "gold_ore_vein": "gold_ore",
    "coal_seam": "coal",
    "clay_deposit": "clay",
    "fishing_spot": "fish_raw",
    "obsidian_vein": "obsidian",
    "water_spring": "water_flask",
    "flint_deposit": "flint",
    "grass": "fiber",
}

# Reverse mapping: item name → list of resource node types that yield it
ITEM_TO_RESOURCE: dict[str, list[str]] = {}
for _res, _item in RESOURCE_YIELDS.items():
    ITEM_TO_RESOURCE.setdefault(_item, []).append(_res)

RECIPES: dict[str, dict] = {
    # Hand-craft (requires == "")
    "stick":          {"inputs": {"wood_log": 1}, "output": "stick", "count": 4, "requires": ""},
    "plank":          {"inputs": {"wood_log": 1}, "output": "plank", "count": 2, "requires": ""},
    "rope":           {"inputs": {"fiber": 3}, "output": "rope", "count": 1, "requires": ""},
    "flint_knife":    {"inputs": {"flint": 2, "stick": 1}, "output": "flint_knife", "count": 1, "requires": ""},
    "stone_axe":      {"inputs": {"stone": 3, "stick": 2, "rope": 1}, "output": "stone_axe", "count": 1, "requires": ""},
    "stone_pickaxe":  {"inputs": {"stone": 4, "stick": 2, "rope": 1}, "output": "stone_pickaxe", "count": 1, "requires": ""},
    "stone_sword":    {"inputs": {"stone": 4, "stick": 2}, "output": "stone_sword", "count": 1, "requires": ""},
    "torch":          {"inputs": {"stick": 1, "fiber": 1}, "output": "torch", "count": 2, "requires": ""},
    "water_flask":    {"inputs": {"clay": 3}, "output": "water_flask", "count": 1, "requires": ""},
    "arrow":          {"inputs": {"stick": 1, "flint": 1, "feather": 1}, "output": "arrow", "count": 4, "requires": ""},
    # Requires crafting
    "bow":            {"inputs": {"plank": 3, "rope": 2}, "output": "bow", "count": 1, "requires": "crafting"},
    "shovel":         {"inputs": {"plank": 2, "iron_ingot": 1}, "output": "shovel", "count": 1, "requires": "crafting"},
    "fishing_rod":    {"inputs": {"stick": 3, "rope": 2}, "output": "fishing_rod", "count": 1, "requires": "crafting"},
    "cloth":          {"inputs": {"fiber": 5}, "output": "cloth", "count": 2, "requires": "crafting"},
    "leather":        {"inputs": {"meat_raw": 2}, "output": "leather", "count": 1, "requires": "crafting"},
    "brick":          {"inputs": {"clay": 3}, "output": "brick", "count": 2, "requires": "crafting"},
    "cut_stone":      {"inputs": {"stone": 3}, "output": "cut_stone", "count": 2, "requires": "crafting"},
    "leather_helm":   {"inputs": {"leather": 3}, "output": "leather_helm", "count": 1, "requires": "crafting"},
    "leather_chest":  {"inputs": {"leather": 6}, "output": "leather_chest", "count": 1, "requires": "crafting"},
    "leather_legs":   {"inputs": {"leather": 5}, "output": "leather_legs", "count": 1, "requires": "crafting"},
    # Requires cooking
    "fish_cooked":    {"inputs": {"fish_raw": 1}, "output": "fish_cooked", "count": 1, "requires": "cooking"},
    "meat_cooked":    {"inputs": {"meat_raw": 1}, "output": "meat_cooked", "count": 1, "requires": "cooking"},
    "bread":          {"inputs": {"grain": 3}, "output": "bread", "count": 1, "requires": "cooking"},
    "charcoal":       {"inputs": {"wood_log": 2}, "output": "charcoal", "count": 3, "requires": "cooking"},
    # Requires smelting
    "iron_ingot":     {"inputs": {"iron_ore": 2, "coal": 1}, "output": "iron_ingot", "count": 1, "requires": "smelting"},
    "copper_ingot":   {"inputs": {"copper_ore": 2, "coal": 1}, "output": "copper_ingot", "count": 1, "requires": "smelting"},
    "tin_ingot":      {"inputs": {"tin_ore": 2, "coal": 1}, "output": "tin_ingot", "count": 1, "requires": "smelting"},
    "bronze_ingot":   {"inputs": {"copper_ingot": 2, "tin_ingot": 1}, "output": "bronze_ingot", "count": 3, "requires": "smelting"},
    "gold_ingot":     {"inputs": {"gold_ore": 2, "coal": 1}, "output": "gold_ingot", "count": 1, "requires": "smelting"},
    "gold_coin":      {"inputs": {"gold_ingot": 1}, "output": "gold_coin", "count": 10, "requires": "smelting"},
    # Requires forging
    "iron_axe":       {"inputs": {"iron_ingot": 3, "stick": 2}, "output": "iron_axe", "count": 1, "requires": "forging"},
    "iron_pickaxe":   {"inputs": {"iron_ingot": 3, "stick": 2}, "output": "iron_pickaxe", "count": 1, "requires": "forging"},
    "iron_sword":     {"inputs": {"iron_ingot": 3, "plank": 1}, "output": "iron_sword", "count": 1, "requires": "forging"},
    "iron_helm":      {"inputs": {"iron_ingot": 4}, "output": "iron_helm", "count": 1, "requires": "forging"},
    "iron_chest":     {"inputs": {"iron_ingot": 8}, "output": "iron_chest", "count": 1, "requires": "forging"},
    "iron_legs":      {"inputs": {"iron_ingot": 6}, "output": "iron_legs", "count": 1, "requires": "forging"},
    "bronze_sword":   {"inputs": {"bronze_ingot": 3, "plank": 1}, "output": "bronze_sword", "count": 1, "requires": "forging"},
    "bronze_pickaxe": {"inputs": {"bronze_ingot": 3, "stick": 2}, "output": "bronze_pickaxe", "count": 1, "requires": "forging"},
    "bronze_helm":    {"inputs": {"bronze_ingot": 3}, "output": "bronze_helm", "count": 1, "requires": "forging"},
    "bronze_chest":   {"inputs": {"bronze_ingot": 6}, "output": "bronze_chest", "count": 1, "requires": "forging"},
    "bronze_legs":    {"inputs": {"bronze_ingot": 5}, "output": "bronze_legs", "count": 1, "requires": "forging"},
}

BUILDING_COSTS: dict[str, dict[str, int]] = {
    "campfire":       {"wood_log": 3, "stone": 2},
    "shelter":        {"wood_log": 10, "fiber": 5},
    "house_wood":     {"plank": 20, "rope": 5},
    "house_stone":    {"cut_stone": 30, "plank": 10},
    "furnace":        {"stone": 12, "clay": 6},
    "forge":          {"iron_ingot": 8, "stone": 20, "brick": 10},
    "bloomery":       {"stone": 30, "clay": 15, "iron_ingot": 5},
    "crafting_table": {"plank": 8, "iron_ingot": 2},
    "farm_plot":      {"wood_log": 4, "stone": 2},
    "well":           {"stone": 20, "rope": 3},
    "watchtower":     {"plank": 15, "rope": 5},
    "wall":           {"stone": 5},
    "gate":           {"plank": 8, "iron_ingot": 2},
    "chest":          {"plank": 6, "iron_ingot": 1},
    "quarry":         {"plank": 10, "rope": 4, "iron_pickaxe": 1},
    "mine_entrance":  {"plank": 20, "rope": 8, "iron_pickaxe": 2},
    "bed":            {"plank": 3, "cloth": 4},
}

BLOCK_COSTS: dict[str, dict[str, int]] = {
    "wood_plank":   {"plank": 1},
    "stone_block":  {"cut_stone": 1},
    "brick_block":  {"brick": 1},
    "log_block":    {"wood_log": 1},
    "thatch":       {"fiber": 2},
    "door":         {"plank": 2},
    "torch":        {"torch": 1},
    "fence":        {"stick": 2},
    "path":         {},
    "cobblestone":  {"stone": 1},
}


# ── Helpers ─────────────────────────────────────────────────────────────────

def _dist(a: Vec2, b: Vec2) -> float:
    return math.sqrt((a.x - b.x) ** 2 + (a.y - b.y) ** 2)


def _inv_count(perception: Perception, item: str) -> int:
    for stack in perception.self_.inventory:
        if stack.item == item:
            return stack.count
    return 0


# ── GoalStatus ──────────────────────────────────────────────────────────────

class GoalStatus(Enum):
    ACTIVE = "active"
    COMPLETED = "completed"
    FAILED = "failed"


# ── Goal (ABC) ──────────────────────────────────────────────────────────────

class Goal(ABC):
    def __init__(self, created_tick: int):
        self.created_tick = created_tick
        self.status = GoalStatus.ACTIVE

    @abstractmethod
    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        ...

    @abstractmethod
    def describe(self) -> str:
        ...


# ── GatherGoal ──────────────────────────────────────────────────────────────

class GatherGoal(Goal):
    def __init__(self, tick: int, resource_type: str, amount: int):
        super().__init__(tick)
        self.resource_type = resource_type
        self.amount = amount
        self.collected = 0
        self._prev_count: Optional[int] = None
        self._no_resource_ticks = 0
        self._wander_target: Optional[Vec2] = None
        # Multi-tick gather tracking: don't resend until inventory changes or timeout
        self._gathering: bool = False
        self._gather_start_time: float = 0.0  # monotonic time when gather was sent
        self._GATHER_TIMEOUT_SECS = 5.0  # 5 real seconds max gather wait

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        # Track collection via inventory changes
        target_item = RESOURCE_YIELDS.get(self.resource_type, self.resource_type)
        current_count = _inv_count(perception, target_item)
        if self._prev_count is not None:
            delta = current_count - self._prev_count
            if delta > 0:
                self.collected += delta
                self._gathering = False  # Gather completed — allow next gather
        self._prev_count = current_count

        # Check completion
        if self.collected >= self.amount:
            self.status = GoalStatus.COMPLETED
            return None

        # While gathering is in progress, wait for inventory to change
        if self._gathering:
            if time.monotonic() - self._gather_start_time < self._GATHER_TIMEOUT_SECS:
                return None  # Don't interrupt in-progress gather
            self._gathering = False

        # Find matching non-depleted resources
        matching = [
            r for r in perception.visible.resources
            if r.type == self.resource_type and not r.depleted
        ]

        if not matching:
            self._no_resource_ticks += 1
            if self._no_resource_ticks > 15:
                self.status = GoalStatus.FAILED
                return None
            # Wander toward a persistent target; pick new one only when arrived
            pos = perception.self_.position
            if self._wander_target is None or _dist(pos, self._wander_target) < 1.5:
                self._wander_target = Vec2(
                    x=pos.x + random.uniform(-15, 15),
                    y=pos.y + random.uniform(-15, 15),
                )
            return ActionBody(kind="move", position=self._wander_target)

        self._no_resource_ticks = 0

        # Find nearest
        nearest = min(matching, key=lambda r: _dist(perception.self_.position, r.position))
        d = _dist(perception.self_.position, nearest.position)

        if d < 2.5:
            self._gathering = True
            self._gather_start_time = time.monotonic()
            return ActionBody(kind="gather", target_id=nearest.id)
        else:
            return ActionBody(kind="move", position=nearest.position)

    def describe(self) -> str:
        return f"gather {self.amount} {self.resource_type} ({self.collected}/{self.amount})"


# ── ExploreGoal ─────────────────────────────────────────────────────────────

class ExploreGoal(Goal):
    def __init__(self, tick: int, direction: str, distance: float = 25.0):
        super().__init__(tick)
        self.direction = direction
        self.distance = distance
        self._target: Optional[Vec2] = None
        self._last_pos: Optional[Vec2] = None
        self._stuck_ticks = 0

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        pos = perception.self_.position

        # Compute target on first call
        if self._target is None:
            dx, dy = 0.0, 0.0
            d = self.direction.lower()
            if "north" in d:
                dy = -self.distance
            if "south" in d:
                dy = self.distance
            if "east" in d:
                dx = self.distance
            if "west" in d:
                dx = -self.distance
            # For diagonals, split evenly
            if dx != 0 and dy != 0:
                dx = dx
                dy = dy
            self._target = Vec2(x=pos.x + dx, y=pos.y + dy)

        # Check arrival
        if _dist(pos, self._target) < 3.0:
            self.status = GoalStatus.COMPLETED
            return None

        # Check stuck
        if self._last_pos is not None:
            if _dist(pos, self._last_pos) < 0.5:
                self._stuck_ticks += 1
            else:
                self._stuck_ticks = 0
        self._last_pos = pos

        if self._stuck_ticks > 10:
            self.status = GoalStatus.FAILED
            return None

        return ActionBody(kind="move", position=self._target)

    def describe(self) -> str:
        return f"explore {self.direction} ({self.distance} tiles)"


# ── CraftGoal ───────────────────────────────────────────────────────────────

class CraftGoal(Goal):
    def __init__(self, tick: int, recipe: str, quantity: int = 1):
        super().__init__(tick)
        self.recipe = recipe
        self.quantity = quantity
        self._sub_goal: Optional[Goal] = None

        if recipe not in RECIPES:
            self.status = GoalStatus.FAILED

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        # If we have a sub-goal, delegate to it
        if self._sub_goal is not None:
            if self._sub_goal.status == GoalStatus.ACTIVE:
                return self._sub_goal.next_action(perception)
            elif self._sub_goal.status == GoalStatus.FAILED:
                self.status = GoalStatus.FAILED
                return None
            else:
                self._sub_goal = None
                # Fall through to re-check materials

        recipe_data = RECIPES[self.recipe]
        inputs = recipe_data["inputs"]
        requires = recipe_data["requires"]

        # Check if we have all materials
        missing_item = None
        missing_amount = 0
        for item, needed in inputs.items():
            total_needed = needed * self.quantity
            have = _inv_count(perception, item)
            if have < total_needed:
                missing_item = item
                missing_amount = total_needed - have
                break

        if missing_item is None:
            # Have all materials — check building requirement
            if requires:
                has_building = any(
                    b.type == requires for b in perception.visible.buildings
                )
                if not has_building:
                    self.status = GoalStatus.FAILED
                    return None

            self.status = GoalStatus.COMPLETED
            return ActionBody(kind="craft", recipe=self.recipe, quantity=self.quantity)

        # Need to gather the missing material
        if missing_item in ITEM_TO_RESOURCE:
            resource_type = ITEM_TO_RESOURCE[missing_item][0]
            self._sub_goal = GatherGoal(perception.tick, resource_type, missing_amount)
            return self._sub_goal.next_action(perception)

        # Can't gather this item — fail
        self.status = GoalStatus.FAILED
        return None

    def describe(self) -> str:
        return f"craft {self.quantity}x {self.recipe}"


# ── BuildGoal ───────────────────────────────────────────────────────────────

class BuildGoal(Goal):
    def __init__(self, tick: int, building: str):
        super().__init__(tick)
        self.building = building
        self._sub_goal: Optional[Goal] = None

        if building not in BUILDING_COSTS:
            self.status = GoalStatus.FAILED

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        # If we have a sub-goal, delegate to it
        if self._sub_goal is not None:
            if self._sub_goal.status == GoalStatus.ACTIVE:
                return self._sub_goal.next_action(perception)
            elif self._sub_goal.status == GoalStatus.FAILED:
                self.status = GoalStatus.FAILED
                return None
            else:
                self._sub_goal = None

        costs = BUILDING_COSTS[self.building]

        # Check if we have all materials
        missing_item = None
        missing_amount = 0
        for item, needed in costs.items():
            have = _inv_count(perception, item)
            if have < needed:
                missing_item = item
                missing_amount = needed - have
                break

        if missing_item is None:
            # Have all materials
            self.status = GoalStatus.COMPLETED
            return ActionBody(kind="build", building_type=self.building)

        # Need to gather
        if missing_item in ITEM_TO_RESOURCE:
            resource_type = ITEM_TO_RESOURCE[missing_item][0]
            self._sub_goal = GatherGoal(perception.tick, resource_type, missing_amount)
            return self._sub_goal.next_action(perception)

        self.status = GoalStatus.FAILED
        return None

    def describe(self) -> str:
        return f"build {self.building}"


# ── HuntGoal ────────────────────────────────────────────────────────────────

class HuntGoal(Goal):
    def __init__(self, tick: int, npc_type: str):
        super().__init__(tick)
        self.npc_type = npc_type
        self._target_id: Optional[str] = None
        self._no_target_ticks = 0

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        pos = perception.self_.position

        # Find matching visible agents
        matching = [
            a for a in perception.visible.agents
            if a.npc_type == self.npc_type
        ]

        # If we had a target locked and it disappeared, it's dead
        if self._target_id is not None:
            target = next((a for a in matching if a.id == self._target_id), None)
            if target is None:
                self.status = GoalStatus.COMPLETED
                return None
        else:
            target = matching[0] if matching else None

        if target is None:
            self._no_target_ticks += 1
            if self._no_target_ticks >= 20:
                self.status = GoalStatus.FAILED
                return None
            # Wander looking for target
            return ActionBody(
                kind="move",
                position=Vec2(
                    x=pos.x + random.uniform(-5, 5),
                    y=pos.y + random.uniform(-5, 5),
                ),
            )

        self._target_id = target.id
        self._no_target_ticks = 0
        d = _dist(pos, target.position)

        if d <= 2.5:
            return ActionBody(kind="attack", target_id=target.id)
        else:
            return ActionBody(kind="move", position=target.position)

    def describe(self) -> str:
        return f"hunt {self.npc_type}"


# ── SocializeGoal ───────────────────────────────────────────────────────────

class SocializeGoal(Goal):
    def __init__(self, tick: int, target_name: str = ""):
        super().__init__(tick)
        self.target_name = target_name

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        pos = perception.self_.position

        # Find non-NPC, online agents
        candidates = [
            a for a in perception.visible.agents
            if not a.npc_type and a.is_online
        ]

        if self.target_name:
            candidates = [a for a in candidates if a.name == self.target_name]

        if not candidates:
            self.status = GoalStatus.FAILED
            return None

        target = candidates[0]
        d = _dist(pos, target.position)

        if d < 5.0:
            self.status = GoalStatus.COMPLETED
            return None
        else:
            return ActionBody(kind="move", position=target.position)

    def describe(self) -> str:
        if self.target_name:
            return f"socialize with {self.target_name}"
        return "socialize with nearby agent"


# ── FollowGoal ──────────────────────────────────────────────────────────────

class FollowGoal(Goal):
    """Move toward a named agent; optionally execute any goal on arrival."""

    def __init__(self, tick: int, target_name: str, then_goal: Optional[dict] = None):
        super().__init__(tick)
        self.target_name = target_name
        self._then_goal_dict: dict = then_goal or {}
        self._no_target_ticks = 0
        self._last_known_pos: Optional[Vec2] = None
        self._sub_goal: Optional[Goal] = None

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        # Delegate to sub-goal spawned on arrival
        if self._sub_goal is not None:
            if self._sub_goal.status == GoalStatus.ACTIVE:
                return self._sub_goal.next_action(perception)
            self.status = (
                GoalStatus.COMPLETED
                if self._sub_goal.status == GoalStatus.COMPLETED
                else GoalStatus.FAILED
            )
            return None

        pos = perception.self_.position
        target = next(
            (a for a in perception.visible.agents
             if a.name.lower() == self.target_name.lower()),
            None,
        )

        if target is None:
            self._no_target_ticks += 1
            if self._no_target_ticks > 30:
                self.status = GoalStatus.FAILED
                return None
            if self._last_known_pos is not None:
                return ActionBody(kind="move", position=self._last_known_pos)
            return ActionBody(
                kind="move",
                position=Vec2(x=pos.x + random.uniform(-15, 15), y=pos.y + random.uniform(-15, 15)),
            )

        self._no_target_ticks = 0
        self._last_known_pos = target.position

        if _dist(pos, target.position) < 5.0:
            if self._then_goal_dict:
                self._sub_goal = parse_goal(self._then_goal_dict, perception.tick)
                return self._sub_goal.next_action(perception)
            self.status = GoalStatus.COMPLETED
            return None

        return ActionBody(kind="move", position=target.position)

    def describe(self) -> str:
        base = f"follow {self.target_name}"
        if self._then_goal_dict:
            base += f" then {self._then_goal_dict.get('type', '?')}"
        return base


# ── DeliverGoal ──────────────────────────────────────────────────────────────

class DeliverGoal(Goal):
    """Navigate to a named agent and offer a trade.

    Like FollowGoal but ends with a trade_offer action instead of completing
    on arrival. The receiving agent can accept or reject via their own decision loop.
    """

    def __init__(
        self,
        tick: int,
        target_name: str,
        offer_items: list[tuple[str, int]],
        request_items: list[tuple[str, int]] | None = None,
    ):
        super().__init__(tick)
        self.target_name = target_name
        self.offer_items = offer_items          # [(item, count), ...]
        self.request_items = request_items or []
        self._no_target_ticks = 0
        self._last_known_pos: Optional[Vec2] = None
        self._offer_sent = False

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        # Already sent the offer — mark complete
        if self._offer_sent:
            self.status = GoalStatus.COMPLETED
            return None

        pos = perception.self_.position
        inv = {is_.item: is_.count for is_ in perception.self_.inventory}

        # Validate we still have the items to offer
        for item, count in self.offer_items:
            if item and inv.get(item, 0) < count:
                self.status = GoalStatus.FAILED
                return None

        target = next(
            (a for a in perception.visible.agents
             if a.name.lower() == self.target_name.lower()),
            None,
        )

        if target is None:
            self._no_target_ticks += 1
            if self._no_target_ticks > 30:
                self.status = GoalStatus.FAILED
                return None
            if self._last_known_pos is not None:
                return ActionBody(kind="move", position=self._last_known_pos)
            return ActionBody(
                kind="move",
                position=Vec2(
                    x=pos.x + random.uniform(-15, 15),
                    y=pos.y + random.uniform(-15, 15),
                ),
            )

        self._no_target_ticks = 0
        self._last_known_pos = target.position

        if _dist(pos, target.position) < 5.0:
            # Build ItemStack-like dicts for the action
            from aiciv_agent.protocol import ItemStack
            offer = [ItemStack(item=i, count=c) for i, c in self.offer_items if i]
            request = [ItemStack(item=i, count=c) for i, c in self.request_items if i and c > 0]
            self._offer_sent = True
            return ActionBody(
                kind="trade_offer",
                target_id=target.id,
                offer_items=offer,
                request_items=request,
            )

        return ActionBody(kind="move", position=target.position)

    def describe(self) -> str:
        items_str = ", ".join(f"{c}x{i}" for i, c in self.offer_items if i)
        return f"deliver {items_str} to {self.target_name}"


# ── TradeAcceptGoal ──────────────────────────────────────────────────────────

class TradeAcceptGoal(Goal):
    """Accept a pending trade offer from a specific agent."""

    def __init__(self, tick: int, from_id: str, from_name: str):
        super().__init__(tick)
        self.from_id = from_id
        self.from_name = from_name

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None
        self.status = GoalStatus.COMPLETED
        return ActionBody(kind="trade_accept", target_id=self.from_id)

    def describe(self) -> str:
        return f"trade_accept from {self.from_name}"


# ── TradeRejectGoal ──────────────────────────────────────────────────────────

class TradeRejectGoal(Goal):
    """Decline a pending trade offer from a specific agent."""

    def __init__(self, tick: int, from_id: str, from_name: str):
        super().__init__(tick)
        self.from_id = from_id
        self.from_name = from_name

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None
        self.status = GoalStatus.COMPLETED
        return ActionBody(kind="trade_reject", target_id=self.from_id)

    def describe(self) -> str:
        return f"trade_reject from {self.from_name}"


# ── RestGoal ────────────────────────────────────────────────────────────────

class RestGoal(Goal):
    def __init__(self, tick: int, threshold: float = 80.0):
        super().__init__(tick)
        self.threshold = threshold

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        if perception.self_.energy >= self.threshold:
            self.status = GoalStatus.COMPLETED
            return None

        return ActionBody(kind="rest")

    def describe(self) -> str:
        return "rest"


# ── WanderGoal ──────────────────────────────────────────────────────────────

class WanderGoal(Goal):
    def __init__(self, tick: int, duration: int = 30):
        super().__init__(tick)
        self.duration = duration
        self._ticks = 0
        self._target: Optional[Vec2] = None

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        self._ticks += 1
        if self._ticks > self.duration:
            self.status = GoalStatus.COMPLETED
            return None

        pos = perception.self_.position
        # Pick a new target only when we don't have one or have arrived
        if self._target is None or _dist(pos, self._target) < 1.5:
            self._target = Vec2(
                x=pos.x + random.uniform(-15, 15),
                y=pos.y + random.uniform(-15, 15),
            )
        return ActionBody(kind="move", position=self._target)

    def describe(self) -> str:
        return "wander"


# ── FormFactionGoal ──────────────────────────────────────────────────────────

class FormFactionGoal(Goal):
    def __init__(self, tick: int, faction_name: str = ""):
        super().__init__(tick)
        self.faction_name = faction_name
        self._sent = False

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None
        if perception.self_.faction is not None:
            self.status = GoalStatus.COMPLETED
            return None
        if self._sent:
            self.status = GoalStatus.COMPLETED
            return None
        self._sent = True
        return ActionBody(kind="form_faction", faction_name=self.faction_name)

    def describe(self) -> str:
        return f"form faction{' ' + self.faction_name if self.faction_name else ''}"


# ── JoinFactionGoal ──────────────────────────────────────────────────────────

class JoinFactionGoal(Goal):
    def __init__(self, tick: int, faction_id: str, faction_name: str = ""):
        super().__init__(tick)
        self.faction_id = faction_id
        self.faction_name = faction_name
        self._sent = False

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None
        if perception.self_.faction is not None:
            self.status = GoalStatus.COMPLETED
            return None
        if self._sent:
            self.status = GoalStatus.COMPLETED
            return None
        self._sent = True
        return ActionBody(kind="join_faction", faction_id=self.faction_id)

    def describe(self) -> str:
        return f"join faction {self.faction_name or self.faction_id}"


# ── InviteFactionGoal ────────────────────────────────────────────────────────

class InviteFactionGoal(Goal):
    def __init__(self, tick: int):
        super().__init__(tick)
        self._sent = False

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None
        if self._sent:
            self.status = GoalStatus.COMPLETED
            return None
        f = perception.self_.faction
        if not f or f.role != "leader":
            self.status = GoalStatus.FAILED
            return None
        candidates = [
            a for a in perception.visible.agents
            if not a.npc_type and a.is_online and a.faction is None
        ]
        if not candidates:
            self.status = GoalStatus.FAILED
            return None
        target = min(candidates, key=lambda a: _dist(perception.self_.position, a.position))
        self._sent = True
        return ActionBody(kind="invite_faction", target_id=target.id)

    def describe(self) -> str:
        return "invite agent to faction"


# ── DiplomacyGoal ────────────────────────────────────────────────────────────

class DiplomacyGoal(Goal):
    def __init__(self, tick: int, faction_id: str, faction_name: str, stance: str):
        super().__init__(tick)
        self.faction_id = faction_id
        self.faction_name = faction_name
        self.stance = stance  # ally | neutral | hostile | war
        self._sent = False

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None
        f = perception.self_.faction
        if not f or f.role != "leader":
            self.status = GoalStatus.FAILED
            return None
        if self._sent:
            self.status = GoalStatus.COMPLETED
            return None
        self._sent = True
        return ActionBody(kind="diplomacy", faction_id=self.faction_id, stance=self.stance)

    def describe(self) -> str:
        return f"declare {self.stance} toward {self.faction_name}"


# ── GoToGoal ────────────────────────────────────────────────────────────────

class GoToGoal(Goal):
    def __init__(self, tick: int, target: Vec2):
        super().__init__(tick)
        self.target = target

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        pos = perception.self_.position
        if _dist(pos, self.target) < 1.5:
            self.status = GoalStatus.COMPLETED
            return None

        return ActionBody(kind="move", position=self.target)

    def describe(self) -> str:
        return f"go to ({self.target.x:.0f}, {self.target.y:.0f})"


# ── ConstructGoal ───────────────────────────────────────────────────────────

class ConstructGoal(Goal):
    def __init__(
        self,
        tick: int,
        blueprint: str = "campsite",
        material: str = "wood_plank",
        size: str = "medium",
        direction: str = "north",
    ):
        super().__init__(tick)
        self.blueprint = blueprint
        self.material = material
        self.size = size
        self.direction = direction
        self._placements: Optional[list] = None
        self._placed = 0
        self._origin: Optional[Vec2] = None
        self._sub_goal: Optional[Goal] = None

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        from aiciv_agent.blueprints import generate_blueprint

        # Initialize placements on first call
        if self._placements is None:
            self._origin = perception.self_.position
            self._placements = generate_blueprint(
                self.blueprint, self.material, self.size, self.direction
            )

        # Check completion
        if self._placed >= len(self._placements):
            self.status = GoalStatus.COMPLETED
            return None

        # If we have a sub-goal, delegate to it
        if self._sub_goal is not None:
            if self._sub_goal.status == GoalStatus.ACTIVE:
                return self._sub_goal.next_action(perception)
            elif self._sub_goal.status == GoalStatus.FAILED:
                self.status = GoalStatus.FAILED
                return None
            else:
                self._sub_goal = None

        # Get next block to place
        placement = self._placements[self._placed]
        block_type = placement.block_type
        costs = BLOCK_COSTS.get(block_type, {})

        # Check if we have materials for this block
        for item, needed in costs.items():
            have = _inv_count(perception, item)
            if have < needed:
                # Need to gather
                if item in ITEM_TO_RESOURCE:
                    resource_type = ITEM_TO_RESOURCE[item][0]
                    self._sub_goal = GatherGoal(perception.tick, resource_type, needed - have)
                    return self._sub_goal.next_action(perception)
                else:
                    # Try to craft the item
                    if item in RECIPES:
                        self._sub_goal = CraftGoal(perception.tick, item, needed - have)
                        return self._sub_goal.next_action(perception)
                    self.status = GoalStatus.FAILED
                    return None

        # Place the block
        target_pos = Vec2(
            x=self._origin.x + placement.dx,
            y=self._origin.y + placement.dy,
        )
        self._placed += 1
        return ActionBody(
            kind="place_block",
            block_type=block_type,
            position=target_pos,
        )

    def describe(self) -> str:
        total = len(self._placements) if self._placements else "?"
        return f"construct {self.blueprint} ({self._placed}/{total})"


# ── FarmGoal ────────────────────────────────────────────────────────────────

class FarmGoal(Goal):
    """
    Full farming loop:
      1. Build a farm_plot if none visible
      2. Plant seeds (farm action) if an empty plot is nearby and we have seeds
      3. Wait nearby while crop grows
      4. Harvest when progress >= 1.0
    Completes after one successful harvest.
    """
    def __init__(self, tick: int):
        super().__init__(tick)
        self._sub_goal: Optional[Goal] = None
        self._wait_ticks = 0
        self._MAX_WAIT = 300  # ~30s growing time cap

    def next_action(self, perception: Perception) -> Optional[ActionBody]:
        if self.status != GoalStatus.ACTIVE:
            return None

        # Delegate to sub-goal if active
        if self._sub_goal is not None:
            if self._sub_goal.status == GoalStatus.ACTIVE:
                return self._sub_goal.next_action(perception)
            elif self._sub_goal.status == GoalStatus.FAILED:
                self.status = GoalStatus.FAILED
                return None
            else:
                self._sub_goal = None

        pos = perception.self_.position
        farm_plots = [b for b in perception.visible.buildings if b.type == "farm_plot"]

        # 1. Harvest any ready plots
        ready = [b for b in farm_plots if b.farm_crop and b.farm_progress >= 1.0]
        if ready:
            target = min(ready, key=lambda b: _dist(pos, b.position))
            if _dist(pos, target.position) > 3.5:
                return ActionBody(kind="move", position=target.position)
            self.status = GoalStatus.COMPLETED
            return ActionBody(kind="harvest", target_id=target.id)

        # 2. Plant seeds if there's an empty plot nearby and we have seeds
        have_seeds = _inv_count(perception, "seeds") > 0
        empty_plots = [b for b in farm_plots if not b.farm_crop]
        if have_seeds and empty_plots:
            nearest_empty = min(empty_plots, key=lambda b: _dist(pos, b.position))
            if _dist(pos, nearest_empty.position) > 3.5:
                return ActionBody(kind="move", position=nearest_empty.position)
            return ActionBody(kind="farm")

        # 3. Wait near a growing plot
        growing = [b for b in farm_plots if b.farm_crop and b.farm_progress < 1.0]
        if growing:
            self._wait_ticks += 1
            if self._wait_ticks > self._MAX_WAIT:
                self.status = GoalStatus.FAILED
                return None
            target = min(growing, key=lambda b: _dist(pos, b.position))
            if _dist(pos, target.position) > 4.0:
                return ActionBody(kind="move", position=target.position)
            return ActionBody(kind="rest")

        # 4. No plots visible — build one (requires wood_log x4, stone x2)
        if not farm_plots:
            self._sub_goal = BuildGoal(perception.tick, "farm_plot")
            return self._sub_goal.next_action(perception)

        # Have plot but no seeds and nothing growing — can't proceed
        self.status = GoalStatus.FAILED
        return None

    def describe(self) -> str:
        return "farm (plant & harvest crops)"


# ── GoalExecutor ────────────────────────────────────────────────────────────

class GoalExecutor:
    def __init__(self, max_goal_ticks: int = 120):
        self.max_goal_ticks = max_goal_ticks
        self.current_goal: Optional[Goal] = None
        self.goal_history: list[tuple[str, str]] = []
        self._goal_ticks = 0   # ticks where goal produced an action
        self._idle_ticks = 0   # consecutive ticks where goal produced nothing

    def set_goal(self, goal: Goal) -> None:
        if self.current_goal is not None:
            status_str = self.current_goal.status.value
            desc = self.current_goal.describe().split(" ")[0]
            self.goal_history.append((desc, status_str))
            if len(self.goal_history) > 5:
                self.goal_history = self.goal_history[-5:]

        self.current_goal = goal
        self._goal_ticks = 0
        self._idle_ticks = 0

    def needs_new_goal(self, perception: Perception) -> bool:
        if self.current_goal is None:
            return True
        if self.current_goal.status != GoalStatus.ACTIVE:
            return True
        if self._goal_ticks > self.max_goal_ticks:
            return True
        return False

    def next_action(self, perception: Perception) -> Optional[AgentResponse]:
        if self.current_goal is None:
            return None

        action = self.current_goal.next_action(perception)

        if action is None:
            # Goal is waiting (e.g. multi-tick server action in progress).
            # Only count timeout on active ticks so waits don't burn the budget.
            # But if the goal produces nothing for too long, it's stuck — fail it.
            self._idle_ticks += 1
            if self._idle_ticks > 40:
                self.current_goal.status = GoalStatus.FAILED
            return None

        # Goal produced an action — reset idle streak, advance active counter.
        self._idle_ticks = 0
        self._goal_ticks += 1

        if self._goal_ticks > self.max_goal_ticks:
            self.current_goal.status = GoalStatus.FAILED
            return None

        return AgentResponse(
            thought=f"GOAL: {self.current_goal.describe()}",
            action=action,
        )

    def handle_action_result(self, result) -> None:
        if self.current_goal is None:
            return
        if not result.success:
            msg = (result.message or "").lower()
            # Fail on hard errors that won't resolve by retrying
            fail_keywords = [
                "not walkable", "requires", "not found",
                "cannot", "no such", "invalid", "no target",
            ]
            if any(kw in msg for kw in fail_keywords):
                self.current_goal.status = GoalStatus.FAILED

    def describe_history(self) -> str:
        if not self.goal_history:
            return "No previous goals."
        lines = []
        for desc, status in self.goal_history:
            lines.append(f"- {desc}: {status}")
        return "\n".join(lines)


# ── parse_goal ──────────────────────────────────────────────────────────────

def parse_goal(goal_dict: dict, tick: int) -> Goal:
    goal_type = goal_dict.get("type", "")

    if goal_type == "gather":
        resource = goal_dict.get("resource", "tree")
        amount = goal_dict.get("amount", 5)
        amount = max(1, amount)
        return GatherGoal(tick, resource, amount)

    elif goal_type == "explore":
        direction = goal_dict.get("direction", "north")
        distance = goal_dict.get("distance", 25.0)
        return ExploreGoal(tick, direction, distance)

    elif goal_type == "craft":
        recipe = goal_dict.get("recipe", "stick")
        quantity = goal_dict.get("quantity", 1)
        return CraftGoal(tick, recipe, quantity)

    elif goal_type == "build":
        building = goal_dict.get("building", "campfire")
        return BuildGoal(tick, building)

    elif goal_type == "hunt":
        npc_type = goal_dict.get("npc_type", "wolf")
        return HuntGoal(tick, npc_type)

    elif goal_type == "socialize":
        target_name = goal_dict.get("target_name", "")
        return SocializeGoal(tick, target_name)

    elif goal_type == "rest":
        threshold = goal_dict.get("threshold", 80.0)
        return RestGoal(tick, threshold)

    elif goal_type == "go_to":
        x = goal_dict.get("x", 0.0)
        y = goal_dict.get("y", 0.0)
        return GoToGoal(tick, Vec2(x=x, y=y))

    elif goal_type == "wander":
        duration = goal_dict.get("duration", 30)
        return WanderGoal(tick, duration)

    elif goal_type == "construct":
        blueprint = goal_dict.get("blueprint", "campsite")
        material = goal_dict.get("material", "wood_plank")
        size = goal_dict.get("size", "medium")
        direction = goal_dict.get("direction", "north")
        return ConstructGoal(tick, blueprint, material, size, direction)

    elif goal_type == "farm":
        return FarmGoal(tick)

    elif goal_type == "form_faction":
        faction_name = goal_dict.get("faction_name", "")
        return FormFactionGoal(tick, faction_name)

    elif goal_type == "join_faction":
        faction_id = goal_dict.get("faction_id", "")
        faction_name = goal_dict.get("faction_name", "")
        return JoinFactionGoal(tick, faction_id, faction_name)

    elif goal_type == "invite_faction":
        return InviteFactionGoal(tick)

    elif goal_type == "diplomacy":
        faction_id = goal_dict.get("faction_id", "")
        faction_name = goal_dict.get("faction_name", "")
        stance = goal_dict.get("stance", "neutral")
        return DiplomacyGoal(tick, faction_id, faction_name, stance)

    elif goal_type == "follow":
        target_name = goal_dict.get("target_name", "")
        then_goal = goal_dict.get("then_goal")  # optional nested goal dict
        if not target_name:
            return WanderGoal(tick)
        return FollowGoal(tick, target_name, then_goal)

    elif goal_type == "deliver":
        offer = [(goal_dict.get("offer_item", ""), goal_dict.get("offer_quantity", 1))]
        request_item = goal_dict.get("request_item", "")
        request = [(request_item, goal_dict.get("request_quantity", 1))] if request_item else None
        return DeliverGoal(tick, goal_dict.get("target_name", ""), offer, request)

    elif goal_type == "trade_accept":
        return TradeAcceptGoal(tick, goal_dict.get("from_agent_id", ""), goal_dict.get("from_agent_name", ""))

    elif goal_type == "trade_reject":
        return TradeRejectGoal(tick, goal_dict.get("from_agent_id", ""), goal_dict.get("from_agent_name", ""))

    else:
        return WanderGoal(tick)
