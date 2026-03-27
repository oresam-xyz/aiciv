"""Tests for blueprint generators and ConstructGoal."""
import math

import pytest

from aiciv_agent.blueprints import (
    BlockPlacement,
    SIZE_MAP,
    generate_blueprint,
    house,
    wall,
    fence,
    path,
    tower,
    campsite,
)
from aiciv_agent.goals import (
    BLOCK_COSTS,
    ConstructGoal,
    GoalStatus,
    parse_goal,
)
from aiciv_agent.protocol import (
    ActionBody,
    AgentMemory,
    Equipment,
    ItemStack,
    Perception,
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
) -> Perception:
    return Perception(
        type="perception",
        tick=tick,
        time=WorldTime(hour=12.0, day=1, weather="clear"),
        self_=SelfInfo(
            id="100",
            name="TestAgent",
            position=position or Vec2(x=50, y=50),
            health=100,
            hunger=80,
            thirst=80,
            energy=80,
            inventory=inventory or [],
            equipment=Equipment(),
            faction=None,
        ),
        surroundings=Surroundings(current_biome="grassland", nearby_biomes=[]),
        visible=VisibleArea(agents=[], resources=[], buildings=[], items=[]),
        messages=[],
        events=[],
        memory=AgentMemory(),
    )


# ── Blueprint generators ────────────────────────────────────────────────────

class TestHouseBlueprint:
    def test_has_walls_door_torch(self):
        blocks = house(4, 4, "wood_plank")
        types = {b.block_type for b in blocks}
        assert "wood_plank" in types
        assert "door" in types
        assert "torch" in types

    def test_perimeter_only(self):
        """All wall blocks should be on the perimeter."""
        blocks = house(6, 6, "stone_block")
        for b in blocks:
            if b.block_type == "torch":
                continue  # interior torch is OK
            assert (
                b.dx == 0 or b.dx == 5 or b.dy == 0 or b.dy == 5
            ), f"non-perimeter block at ({b.dx}, {b.dy})"

    def test_door_is_south_center(self):
        blocks = house(6, 6, "wood_plank")
        doors = [b for b in blocks if b.block_type == "door"]
        assert len(doors) == 1
        assert doors[0].dy == 5  # south wall
        assert doors[0].dx == 3  # center of width 6


class TestWallBlueprint:
    def test_length_matches(self):
        blocks = wall(10, "east", "stone_block")
        assert len(blocks) == 10

    def test_direction_north(self):
        blocks = wall(5, "north", "wood_plank")
        for i, b in enumerate(blocks):
            assert b.dx == 0
            assert b.dy == -i

    def test_direction_east(self):
        blocks = wall(5, "east", "wood_plank")
        for i, b in enumerate(blocks):
            assert b.dx == i
            assert b.dy == 0


class TestFenceBlueprint:
    def test_has_fence_and_door(self):
        blocks = fence(4, 4)
        types = {b.block_type for b in blocks}
        assert "fence" in types
        assert "door" in types

    def test_perimeter_only(self):
        w, h = 6, 6
        blocks = fence(w, h)
        for b in blocks:
            assert (
                b.dx == 0 or b.dx == w - 1 or b.dy == 0 or b.dy == h - 1
            ), f"non-perimeter block at ({b.dx}, {b.dy})"


class TestPathBlueprint:
    def test_length_matches(self):
        blocks = path(8, "south")
        assert len(blocks) == 8

    def test_all_path_type(self):
        blocks = path(5, "east", "cobblestone")
        for b in blocks:
            assert b.block_type == "cobblestone"

    def test_defaults_to_path(self):
        blocks = path(3, "north", "invalid_material")
        for b in blocks:
            assert b.block_type == "path"


class TestTowerBlueprint:
    def test_has_walls_door_torch(self):
        blocks = tower(2, "stone_block")
        types = {b.block_type for b in blocks}
        assert "stone_block" in types
        assert "door" in types
        assert "torch" in types

    def test_center_torch(self):
        blocks = tower(3, "wood_plank")
        torches = [b for b in blocks if b.block_type == "torch"]
        assert any(b.dx == 0 and b.dy == 0 for b in torches)


class TestCampsiteBlueprint:
    def test_has_logs_and_torch(self):
        blocks = campsite()
        types = {b.block_type for b in blocks}
        assert "log_block" in types
        assert "torch" in types

    def test_block_count(self):
        blocks = campsite()
        assert len(blocks) == 5


class TestGenerateBlueprint:
    def test_all_blueprint_names(self):
        for name in ["house", "wall", "fence", "path", "tower", "campsite"]:
            blocks = generate_blueprint(name)
            assert len(blocks) > 0, f"blueprint {name} returned empty"

    def test_size_affects_output(self):
        small = generate_blueprint("house", "wood_plank", "small")
        large = generate_blueprint("house", "wood_plank", "large")
        assert len(large) > len(small)

    def test_unknown_blueprint_fallback(self):
        blocks = generate_blueprint("nonexistent_blueprint")
        assert len(blocks) > 0  # should fall back to campsite


class TestSizeMap:
    def test_all_sizes_present(self):
        for size in ["small", "medium", "large"]:
            assert size in SIZE_MAP
            for key in ["width", "height", "length", "radius"]:
                assert key in SIZE_MAP[size]

    def test_sizes_increase(self):
        for key in ["width", "height", "length", "radius"]:
            assert SIZE_MAP["small"][key] < SIZE_MAP["medium"][key] < SIZE_MAP["large"][key]


# ── BLOCK_COSTS ─────────────────────────────────────────────────────────────

class TestBlockCosts:
    def test_all_block_types_have_costs(self):
        expected = {"wood_plank", "stone_block", "brick_block", "log_block",
                    "thatch", "door", "torch", "fence", "path", "cobblestone"}
        assert set(BLOCK_COSTS.keys()) == expected

    def test_path_is_free(self):
        assert BLOCK_COSTS["path"] == {}

    def test_costs_are_valid(self):
        for btype, costs in BLOCK_COSTS.items():
            for item, count in costs.items():
                assert isinstance(item, str)
                assert count > 0, f"{btype} has non-positive cost for {item}"


# ── ConstructGoal ───────────────────────────────────────────────────────────

class TestConstructGoal:
    def test_parse_goal_construct(self):
        goal = parse_goal({
            "type": "construct",
            "blueprint": "house",
            "material": "wood_plank",
            "size": "small",
        }, 100)
        assert isinstance(goal, ConstructGoal)
        assert goal.blueprint == "house"
        assert goal.material == "wood_plank"
        assert goal.size == "small"

    def test_initializes_placements_on_first_action(self):
        goal = ConstructGoal(tick=1, blueprint="campsite")
        p = _make_perception(inventory=[
            ItemStack(item="wood_log", count=10),
            ItemStack(item="torch", count=5),
            ItemStack(item="stick", count=10),
            ItemStack(item="fiber", count=10),
        ])
        action = goal.next_action(p)
        assert goal._placements is not None
        assert len(goal._placements) == 5  # campsite has 5 blocks

    def test_gathers_materials_when_missing(self):
        goal = ConstructGoal(tick=1, blueprint="campsite")
        p = _make_perception(inventory=[])  # no materials
        action = goal.next_action(p)
        # Should spawn a sub-goal to gather materials
        assert goal._sub_goal is not None
        assert action is not None

    def test_places_blocks_when_materials_present(self):
        goal = ConstructGoal(tick=1, blueprint="campsite")
        p = _make_perception(
            position=Vec2(x=50, y=50),
            inventory=[
                ItemStack(item="wood_log", count=20),
                ItemStack(item="torch", count=5),
                ItemStack(item="stick", count=20),
                ItemStack(item="fiber", count=20),
            ],
        )
        action = goal.next_action(p)
        assert action is not None
        # First action should be place_block or move
        assert action.kind in ("place_block", "move")

    def test_completes_after_all_blocks(self):
        goal = ConstructGoal(tick=1, blueprint="campsite")
        p = _make_perception(
            position=Vec2(x=50, y=50),
            inventory=[
                ItemStack(item="wood_log", count=20),
                ItemStack(item="torch", count=5),
                ItemStack(item="stick", count=20),
                ItemStack(item="fiber", count=20),
            ],
        )
        # Keep getting actions until completed
        for _ in range(50):
            action = goal.next_action(p)
            if goal.status != GoalStatus.ACTIVE:
                break
        assert goal.status == GoalStatus.COMPLETED

    def test_describe_shows_progress(self):
        goal = ConstructGoal(tick=1, blueprint="house", material="wood_plank", size="small")
        p = _make_perception(
            position=Vec2(x=50, y=50),
            inventory=[
                ItemStack(item="plank", count=100),
                ItemStack(item="torch", count=10),
            ],
        )
        goal.next_action(p)  # init placements
        desc = goal.describe()
        assert "house" in desc
        assert "/" in desc  # shows progress fraction
