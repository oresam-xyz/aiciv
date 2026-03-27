"""Tests for the goal-driven agent system."""
import math

import pytest

from aiciv_agent.goals import (
    GoalStatus,
    GoalExecutor,
    GatherGoal,
    ExploreGoal,
    CraftGoal,
    BuildGoal,
    HuntGoal,
    SocializeGoal,
    RestGoal,
    WanderGoal,
    GoToGoal,
    parse_goal,
    RECIPES,
    RESOURCE_YIELDS,
    BUILDING_COSTS,
    ITEM_TO_RESOURCE,
    _dist,
)
from aiciv_agent.protocol import (
    ActionBody,
    ActionResult,
    AgentInfo,
    AgentMemory,
    AgentResponse,
    BuildingInfo,
    ChatMsg,
    Equipment,
    FactionRef,
    GameEvent,
    ItemStack,
    Perception,
    ResourceInfo,
    SelfInfo,
    Surroundings,
    Vec2,
    VisibleArea,
    WorldTime,
)


# ── Helpers ──────────────────────────────────────────────────────────────────

def _make_perception(
    tick: int = 1,
    position: Vec2 | None = None,
    inventory: list[ItemStack] | None = None,
    hunger: float = 80,
    thirst: float = 80,
    energy: float = 80,
    health: float = 100,
    visible_agents: list[AgentInfo] | None = None,
    visible_resources: list[ResourceInfo] | None = None,
    visible_buildings: list[BuildingInfo] | None = None,
    events: list[GameEvent] | None = None,
) -> Perception:
    return Perception(
        type="perception",
        tick=tick,
        time=WorldTime(hour=12.0, day=1, weather="clear"),
        self_=SelfInfo(
            id="100",
            name="TestAgent",
            position=position or Vec2(x=0, y=0),
            health=health,
            hunger=hunger,
            thirst=thirst,
            energy=energy,
            inventory=inventory or [],
            equipment=Equipment(),
            faction=None,
        ),
        surroundings=Surroundings(current_biome="grassland", nearby_biomes=[]),
        visible=VisibleArea(
            agents=visible_agents or [],
            resources=visible_resources or [],
            buildings=visible_buildings or [],
            items=[],
        ),
        messages=[],
        events=events or [],
        memory=AgentMemory(),
    )


def _make_resource(id: str, type: str, x: float, y: float, depleted: bool = False) -> ResourceInfo:
    return ResourceInfo(id=id, type=type, position=Vec2(x=x, y=y), quantity=100.0, depleted=depleted)


def _make_agent_info(id: str, name: str, x: float, y: float, npc_type: str = "", health: float = 100) -> AgentInfo:
    return AgentInfo(
        id=id, name=name, position=Vec2(x=x, y=y),
        health=health, stance="neutral", is_online=True, npc_type=npc_type,
    )


def _make_building(id: str, type: str, x: float, y: float) -> BuildingInfo:
    return BuildingInfo(
        id=id, type=type, position=Vec2(x=x, y=y),
        owner_id="100", hp=100, max_hp=100,
    )


# ── GatherGoal ───────────────────────────────────────────────────────────────

class TestGatherGoal:
    def test_moves_when_far(self):
        goal = GatherGoal(0, "tree", 3)
        res = _make_resource("r1", "tree", 10, 0)
        p = _make_perception(visible_resources=[res])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"
        assert action.position is not None
        assert action.position.x == 10.0

    def test_gathers_when_close(self):
        goal = GatherGoal(0, "tree", 3)
        res = _make_resource("r1", "tree", 1, 0)
        p = _make_perception(visible_resources=[res])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "gather"
        assert action.target_id == "r1"

    def test_tracks_collection_via_inventory(self):
        goal = GatherGoal(0, "tree", 2)
        res = _make_resource("r1", "tree", 1, 0)

        # Tick 1: first perception, no prior inventory
        p1 = _make_perception(tick=1, inventory=[ItemStack(item="wood_log", count=0)],
                              visible_resources=[res])
        goal.next_action(p1)
        assert goal.collected == 0

        # Tick 2: wood_log increased by 1
        p2 = _make_perception(tick=2, inventory=[ItemStack(item="wood_log", count=1)],
                              visible_resources=[res])
        goal.next_action(p2)
        assert goal.collected == 1

        # Tick 3: wood_log increased to 2 → should complete
        p3 = _make_perception(tick=3, inventory=[ItemStack(item="wood_log", count=2)],
                              visible_resources=[res])
        goal.next_action(p3)
        assert goal.collected == 2
        assert goal.status == GoalStatus.COMPLETED

    def test_fails_when_no_resource_visible_too_long(self):
        goal = GatherGoal(0, "tree", 5)
        p = _make_perception()  # no resources

        for _ in range(16):
            action = goal.next_action(p)
            if goal.status != GoalStatus.ACTIVE:
                break

        assert goal.status == GoalStatus.FAILED

    def test_wanders_when_no_resource(self):
        goal = GatherGoal(0, "tree", 5)
        p = _make_perception()
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"

    def test_ignores_depleted_resources(self):
        goal = GatherGoal(0, "tree", 1)
        res = _make_resource("r1", "tree", 1, 0, depleted=True)
        p = _make_perception(visible_resources=[res])
        action = goal.next_action(p)
        # Should wander, not gather the depleted resource
        assert action is not None
        assert action.kind == "move"


# ── ExploreGoal ──────────────────────────────────────────────────────────────

class TestExploreGoal:
    def test_computes_north_target(self):
        goal = ExploreGoal(0, "north", distance=25.0)
        p = _make_perception(position=Vec2(x=10, y=10))
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"
        # North = y-25
        assert action.position is not None
        assert action.position.y < 10

    def test_computes_east_target(self):
        goal = ExploreGoal(0, "east", distance=20.0)
        p = _make_perception(position=Vec2(x=0, y=0))
        action = goal.next_action(p)
        assert action is not None
        assert action.position is not None
        assert action.position.x > 0

    def test_completes_on_arrival(self):
        goal = ExploreGoal(0, "north", distance=3.0)
        # Start at 0,0, target will be 0,-3
        p1 = _make_perception(position=Vec2(x=0, y=0))
        goal.next_action(p1)

        # Arrive near target
        p2 = _make_perception(position=Vec2(x=0, y=-2.5))
        goal.next_action(p2)
        assert goal.status == GoalStatus.COMPLETED

    def test_fails_when_stuck(self):
        goal = ExploreGoal(0, "north", distance=50.0)
        # Agent doesn't move for 11+ ticks
        p = _make_perception(position=Vec2(x=5, y=5))
        for _ in range(12):
            goal.next_action(p)
            if goal.status != GoalStatus.ACTIVE:
                break
        assert goal.status == GoalStatus.FAILED


# ── CraftGoal ────────────────────────────────────────────────────────────────

class TestCraftGoal:
    def test_crafts_when_materials_present(self):
        goal = CraftGoal(0, "rope", 1)
        p = _make_perception(inventory=[ItemStack(item="fiber", count=3)])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "craft"
        assert action.recipe == "rope"
        assert goal.status == GoalStatus.COMPLETED

    def test_spawns_sub_goal_for_missing_materials(self):
        goal = CraftGoal(0, "rope", 1)
        # No fiber in inventory — needs to gather grass
        grass = _make_resource("r1", "grass", 1, 0)
        p = _make_perception(visible_resources=[grass])
        action = goal.next_action(p)
        assert action is not None
        # Should be gathering (or moving to) grass for fiber
        assert action.kind in ("gather", "move")
        assert goal._sub_goal is not None
        assert goal.status == GoalStatus.ACTIVE

    def test_fails_on_unknown_recipe(self):
        goal = CraftGoal(0, "nonexistent_item", 1)
        assert goal.status == GoalStatus.FAILED

    def test_fails_when_no_building_nearby(self):
        goal = CraftGoal(0, "iron_ingot", 1)
        # iron_ingot requires smelting — needs a furnace nearby
        p = _make_perception(inventory=[
            ItemStack(item="iron_ore", count=2),
            ItemStack(item="coal", count=1),
        ])
        action = goal.next_action(p)
        assert goal.status == GoalStatus.FAILED

    def test_crafts_with_building_nearby(self):
        goal = CraftGoal(0, "iron_ingot", 1)
        furnace = _make_building("b1", "smelting", 1, 0)
        p = _make_perception(
            inventory=[
                ItemStack(item="iron_ore", count=2),
                ItemStack(item="coal", count=1),
            ],
            visible_buildings=[furnace],
        )
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "craft"
        assert goal.status == GoalStatus.COMPLETED


# ── BuildGoal ────────────────────────────────────────────────────────────────

class TestBuildGoal:
    def test_builds_when_materials_present(self):
        goal = BuildGoal(0, "campfire")
        p = _make_perception(inventory=[
            ItemStack(item="wood_log", count=3),
            ItemStack(item="stone", count=2),
        ])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "build"
        assert action.building_type == "campfire"
        assert goal.status == GoalStatus.COMPLETED

    def test_gathers_missing_materials(self):
        goal = BuildGoal(0, "campfire")
        tree = _make_resource("r1", "tree", 1, 0)
        p = _make_perception(
            inventory=[ItemStack(item="stone", count=2)],
            visible_resources=[tree],
        )
        action = goal.next_action(p)
        assert action is not None
        assert action.kind in ("gather", "move")
        assert goal.status == GoalStatus.ACTIVE

    def test_fails_on_unknown_building(self):
        goal = BuildGoal(0, "magic_castle")
        assert goal.status == GoalStatus.FAILED


# ── HuntGoal ─────────────────────────────────────────────────────────────────

class TestHuntGoal:
    def test_moves_to_target(self):
        goal = HuntGoal(0, "wolf")
        wolf = _make_agent_info("w1", "Wolf", 10, 0, npc_type="wolf")
        p = _make_perception(visible_agents=[wolf])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"

    def test_attacks_when_close(self):
        goal = HuntGoal(0, "wolf")
        wolf = _make_agent_info("w1", "Wolf", 2, 0, npc_type="wolf")
        p = _make_perception(visible_agents=[wolf])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "attack"
        assert action.target_id == "w1"

    def test_completes_when_target_dies(self):
        goal = HuntGoal(0, "wolf")
        wolf = _make_agent_info("w1", "Wolf", 2, 0, npc_type="wolf")
        p1 = _make_perception(visible_agents=[wolf])
        goal.next_action(p1)
        assert goal._target_id == "w1"

        # Target disappears (died)
        p2 = _make_perception(visible_agents=[])
        goal.next_action(p2)
        assert goal.status == GoalStatus.COMPLETED

    def test_fails_when_no_target_found(self):
        goal = HuntGoal(0, "dragon")
        p = _make_perception()
        for _ in range(22):
            goal.next_action(p)
            if goal.status != GoalStatus.ACTIVE:
                break
        assert goal.status == GoalStatus.FAILED


# ── SocializeGoal ────────────────────────────────────────────────────────────

class TestSocializeGoal:
    def test_moves_toward_agent(self):
        goal = SocializeGoal(0, "Alice")
        alice = _make_agent_info("a1", "Alice", 20, 0)
        p = _make_perception(visible_agents=[alice])
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"

    def test_completes_when_close(self):
        goal = SocializeGoal(0, "Alice")
        alice = _make_agent_info("a1", "Alice", 3, 0)
        p = _make_perception(visible_agents=[alice])
        action = goal.next_action(p)
        assert goal.status == GoalStatus.COMPLETED

    def test_fails_when_target_not_visible(self):
        goal = SocializeGoal(0, "Alice")
        p = _make_perception()
        goal.next_action(p)
        assert goal.status == GoalStatus.FAILED

    def test_ignores_npcs(self):
        goal = SocializeGoal(0)
        npc = _make_agent_info("n1", "Wolf", 3, 0, npc_type="wolf")
        p = _make_perception(visible_agents=[npc])
        goal.next_action(p)
        assert goal.status == GoalStatus.FAILED


# ── RestGoal ─────────────────────────────────────────────────────────────────

class TestRestGoal:
    def test_rests_when_tired(self):
        goal = RestGoal(0)
        p = _make_perception(energy=30)
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "rest"
        assert goal.status == GoalStatus.ACTIVE

    def test_completes_when_rested(self):
        goal = RestGoal(0, threshold=80)
        p = _make_perception(energy=85)
        action = goal.next_action(p)
        assert action is None
        assert goal.status == GoalStatus.COMPLETED


# ── WanderGoal ───────────────────────────────────────────────────────────────

class TestWanderGoal:
    def test_moves_around(self):
        goal = WanderGoal(0, duration=5)
        p = _make_perception()
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"

    def test_completes_after_duration(self):
        goal = WanderGoal(0, duration=3)
        p = _make_perception()
        for _ in range(4):
            goal.next_action(p)
        assert goal.status == GoalStatus.COMPLETED


# ── GoToGoal ─────────────────────────────────────────────────────────────────

class TestGoToGoal:
    def test_moves_to_target(self):
        goal = GoToGoal(0, Vec2(x=50, y=50))
        p = _make_perception(position=Vec2(x=0, y=0))
        action = goal.next_action(p)
        assert action is not None
        assert action.kind == "move"
        assert action.position.x == 50

    def test_completes_on_arrival(self):
        goal = GoToGoal(0, Vec2(x=5, y=5))
        p = _make_perception(position=Vec2(x=5.5, y=5.5))
        action = goal.next_action(p)
        assert goal.status == GoalStatus.COMPLETED


# ── GoalExecutor ─────────────────────────────────────────────────────────────

class TestGoalExecutor:
    def test_needs_new_goal_initially(self):
        exe = GoalExecutor()
        p = _make_perception()
        assert exe.needs_new_goal(p) is True

    def test_does_not_need_goal_while_active(self):
        exe = GoalExecutor()
        goal = WanderGoal(0, duration=100)
        exe.set_goal(goal)
        p = _make_perception()
        assert exe.needs_new_goal(p) is False

    def test_needs_goal_when_completed(self):
        exe = GoalExecutor()
        goal = RestGoal(0, threshold=50)
        exe.set_goal(goal)
        p = _make_perception(energy=80)
        # Execute once to complete
        exe.next_action(p)
        assert exe.needs_new_goal(p) is True

    def test_needs_goal_on_timeout(self):
        exe = GoalExecutor(max_goal_ticks=3)
        goal = WanderGoal(0, duration=100)
        exe.set_goal(goal)
        p = _make_perception()
        # Run past timeout
        for _ in range(4):
            exe.next_action(p)
        assert exe.needs_new_goal(p) is True
        assert goal.status == GoalStatus.FAILED

    def test_tracks_goal_history(self):
        exe = GoalExecutor()
        g1 = RestGoal(0, threshold=50)
        exe.set_goal(g1)
        p = _make_perception(energy=80)
        exe.next_action(p)  # completes

        g2 = WanderGoal(0, duration=100)
        exe.set_goal(g2)
        assert len(exe.goal_history) == 1
        assert exe.goal_history[0] == ("rest", "completed")

    def test_history_limited_to_5(self):
        exe = GoalExecutor()
        for i in range(7):
            g = RestGoal(0, threshold=50)
            exe.set_goal(g)
            p = _make_perception(energy=80)
            exe.next_action(p)
        # Set one more to archive the 7th
        exe.set_goal(WanderGoal(0))
        assert len(exe.goal_history) <= 5

    def test_next_action_returns_response(self):
        exe = GoalExecutor()
        goal = WanderGoal(0, duration=100)
        exe.set_goal(goal)
        p = _make_perception()
        resp = exe.next_action(p)
        assert resp is not None
        assert isinstance(resp, AgentResponse)
        assert resp.action.kind == "move"
        assert "GOAL:" in resp.thought

    def test_handle_action_result_not_walkable(self):
        exe = GoalExecutor()
        goal = ExploreGoal(0, "north")
        exe.set_goal(goal)
        result = ActionResult(type="action_result", tick=1, success=False, message="tile not walkable")
        exe.handle_action_result(result)
        assert goal.status == GoalStatus.FAILED

    def test_describe_history_empty(self):
        exe = GoalExecutor()
        assert exe.describe_history() == "No previous goals."


# ── parse_goal ───────────────────────────────────────────────────────────────

class TestParseGoal:
    def test_gather(self):
        goal = parse_goal({"type": "gather", "resource": "tree", "amount": 10}, tick=5)
        assert isinstance(goal, GatherGoal)
        assert goal.resource_type == "tree"
        assert goal.amount == 10
        assert goal.created_tick == 5

    def test_explore(self):
        goal = parse_goal({"type": "explore", "direction": "south"}, tick=0)
        assert isinstance(goal, ExploreGoal)
        assert goal.direction == "south"

    def test_craft(self):
        goal = parse_goal({"type": "craft", "recipe": "stone_axe", "quantity": 2}, tick=0)
        assert isinstance(goal, CraftGoal)
        assert goal.recipe == "stone_axe"
        assert goal.quantity == 2

    def test_build(self):
        goal = parse_goal({"type": "build", "building": "campfire"}, tick=0)
        assert isinstance(goal, BuildGoal)
        assert goal.building == "campfire"

    def test_hunt(self):
        goal = parse_goal({"type": "hunt", "npc_type": "wolf"}, tick=0)
        assert isinstance(goal, HuntGoal)
        assert goal.npc_type == "wolf"

    def test_socialize(self):
        goal = parse_goal({"type": "socialize", "target_name": "Alice"}, tick=0)
        assert isinstance(goal, SocializeGoal)
        assert goal.target_name == "Alice"

    def test_rest(self):
        goal = parse_goal({"type": "rest"}, tick=0)
        assert isinstance(goal, RestGoal)

    def test_go_to(self):
        goal = parse_goal({"type": "go_to", "x": 10.5, "y": 20.3}, tick=0)
        assert isinstance(goal, GoToGoal)
        assert goal.target.x == 10.5
        assert goal.target.y == 20.3

    def test_wander_default(self):
        goal = parse_goal({"type": "wander"}, tick=0)
        assert isinstance(goal, WanderGoal)

    def test_unknown_type_defaults_to_wander(self):
        goal = parse_goal({"type": "dance"}, tick=0)
        assert isinstance(goal, WanderGoal)

    def test_missing_type_defaults_to_wander(self):
        goal = parse_goal({}, tick=0)
        assert isinstance(goal, WanderGoal)

    def test_gather_clamps_amount(self):
        goal = parse_goal({"type": "gather", "resource": "rock", "amount": -5}, tick=0)
        assert isinstance(goal, GatherGoal)
        assert goal.amount >= 1

    def test_defaults_for_missing_params(self):
        goal = parse_goal({"type": "gather"}, tick=0)
        assert isinstance(goal, GatherGoal)
        assert goal.resource_type == "tree"
        assert goal.amount == 5


# ── Data tables ──────────────────────────────────────────────────────────────

class TestDataTables:
    def test_resource_yields_has_entries(self):
        assert len(RESOURCE_YIELDS) >= 10

    def test_item_to_resource_reverse(self):
        assert "wood_log" in ITEM_TO_RESOURCE
        assert "tree" in ITEM_TO_RESOURCE["wood_log"]

    def test_recipes_have_required_fields(self):
        for name, recipe in RECIPES.items():
            assert "inputs" in recipe, f"recipe {name} missing inputs"
            assert "output" in recipe, f"recipe {name} missing output"
            assert "count" in recipe, f"recipe {name} missing count"
            assert "requires" in recipe, f"recipe {name} missing requires"

    def test_building_costs_have_entries(self):
        assert len(BUILDING_COSTS) >= 10
        assert "campfire" in BUILDING_COSTS

    def test_all_recipe_inputs_are_known_items(self):
        """Verify recipe inputs are items that can be gathered, crafted, or dropped."""
        # Items obtainable outside crafting/gathering (mob drops, etc.)
        DROP_ITEMS = {"feather", "meat_raw", "grain", "seeds"}
        known_items = set(RESOURCE_YIELDS.values()) | DROP_ITEMS
        for name, recipe in RECIPES.items():
            known_items.add(recipe["output"])
        for name, recipe in RECIPES.items():
            for item in recipe["inputs"]:
                assert item in known_items, f"recipe {name} needs unknown item {item}"
