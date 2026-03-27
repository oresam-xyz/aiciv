"""Tests for Pydantic protocol models — validates all fields parse correctly,
including new fields (skills, npc_type, farm data) and backward compatibility."""
import pytest

from aiciv_agent.protocol import (
    ActionBody,
    AgentInfo,
    AgentMemory,
    AgentRelationship,
    AgentResponse,
    BuildingInfo,
    ChatMsg,
    Equipment,
    FactionRef,
    GameEvent,
    GroundItem,
    HistoryEntry,
    ItemStack,
    LocationMemory,
    Perception,
    ResourceInfo,
    SelfInfo,
    Surroundings,
    Vec2,
    VisibleArea,
    WorldTime,
    ActionResult,
    TradeOfferMsg,
    FactionInviteMsg,
)


# ── Basic model construction ──────────────────────────────────────────────────


class TestVec2:
    def test_create(self):
        v = Vec2(x=1.5, y=-3.0)
        assert v.x == 1.5
        assert v.y == -3.0


class TestItemStack:
    def test_create(self):
        s = ItemStack(item="wood_log", count=5)
        assert s.item == "wood_log"
        assert s.count == 5


class TestEquipment:
    def test_defaults_empty(self):
        e = Equipment()
        assert e.weapon == ""
        assert e.tool == ""

    def test_set_fields(self):
        e = Equipment(weapon="iron_sword", helmet="iron_helm")
        assert e.weapon == "iron_sword"
        assert e.helmet == "iron_helm"


# ── SelfInfo and new fields ───────────────────────────────────────────────────


class TestSelfInfo:
    def test_with_skills(self):
        s = SelfInfo(
            id="1", name="Agent", position=Vec2(x=0, y=0),
            health=100, hunger=80, thirst=80, energy=80,
            inventory=[], equipment=Equipment(),
            skills={"gathering": 5, "mining": 3},
        )
        assert s.skills["gathering"] == 5
        assert s.skills["mining"] == 3

    def test_skills_default_empty(self):
        s = SelfInfo(
            id="1", name="Agent", position=Vec2(x=0, y=0),
            health=100, hunger=80, thirst=80, energy=80,
            inventory=[], equipment=Equipment(),
        )
        assert s.skills == {}

    def test_with_faction(self):
        s = SelfInfo(
            id="1", name="Agent", position=Vec2(x=0, y=0),
            health=100, hunger=80, thirst=80, energy=80,
            inventory=[], equipment=Equipment(),
            faction=FactionRef(id="f1", name="Order", role="leader"),
        )
        assert s.faction is not None
        assert s.faction.name == "Order"

    def test_faction_defaults_none(self):
        s = SelfInfo(
            id="1", name="Agent", position=Vec2(x=0, y=0),
            health=100, hunger=80, thirst=80, energy=80,
            inventory=[], equipment=Equipment(),
        )
        assert s.faction is None


# ── AgentInfo and NPC type ────────────────────────────────────────────────────


class TestAgentInfo:
    def test_npc_type_field(self):
        a = AgentInfo(
            id="2", name="Wolf", position=Vec2(x=10, y=20),
            health=60, stance="hostile", is_online=False,
            npc_type="wolf",
        )
        assert a.npc_type == "wolf"

    def test_npc_type_defaults_empty(self):
        a = AgentInfo(
            id="2", name="Player", position=Vec2(x=10, y=20),
            health=100, stance="neutral", is_online=True,
        )
        assert a.npc_type == ""

    def test_with_faction(self):
        a = AgentInfo(
            id="2", name="Player", position=Vec2(x=0, y=0),
            health=100, stance="neutral", is_online=True,
            faction=FactionRef(id="f1", name="Order", role="member"),
        )
        assert a.faction is not None
        assert a.faction.role == "member"


# ── BuildingInfo and farm fields ──────────────────────────────────────────────


class TestBuildingInfo:
    def test_farm_fields(self):
        b = BuildingInfo(
            id="b1", type="farm_plot", position=Vec2(x=5, y=5),
            owner_id="a1", hp=60, max_hp=60,
            farm_crop="grain", farm_progress=0.75,
        )
        assert b.farm_crop == "grain"
        assert b.farm_progress == 0.75

    def test_farm_fields_default(self):
        b = BuildingInfo(
            id="b1", type="campfire", position=Vec2(x=5, y=5),
            owner_id="a1", hp=50, max_hp=50,
        )
        assert b.farm_crop == ""
        assert b.farm_progress == 0.0

    def test_faction_id_default(self):
        b = BuildingInfo(
            id="b1", type="campfire", position=Vec2(x=0, y=0),
            owner_id="a1", hp=50, max_hp=50,
        )
        assert b.faction_id == ""


# ── Perception full parse ─────────────────────────────────────────────────────


def _full_perception_dict():
    """Build a dict mimicking a full server perception JSON."""
    return {
        "type": "perception",
        "tick": 100,
        "time": {"hour": 14.5, "day": 3, "weather": "rain"},
        "self": {
            "id": "a1",
            "name": "TestAgent",
            "position": {"x": 10.0, "y": 20.0},
            "health": 95.0,
            "hunger": 70.0,
            "thirst": 65.0,
            "energy": 80.0,
            "inventory": [{"item": "wood_log", "count": 5}, {"item": "stone", "count": 3}],
            "equipment": {"weapon": "stone_sword", "tool": "stone_axe"},
            "faction": {"id": "f1", "name": "Builders", "role": "leader"},
            "skills": {"gathering": 4, "mining": 2, "crafting": 1},
        },
        "surroundings": {
            "current_biome": "forest",
            "nearby_biomes": ["grassland", "mountain"],
        },
        "visible": {
            "agents": [
                {
                    "id": "a2", "name": "OtherAgent", "position": {"x": 12, "y": 22},
                    "health": 80, "faction": {"id": "f1", "name": "Builders", "role": "member"},
                    "stance": "friendly", "is_online": True, "npc_type": "",
                },
                {
                    "id": "npc1", "name": "Wolf", "position": {"x": 15, "y": 18},
                    "health": 60, "stance": "hostile", "is_online": False, "npc_type": "wolf",
                },
            ],
            "resources": [
                {"id": "r1", "type": "tree", "position": {"x": 11, "y": 21}, "quantity": 85.0, "depleted": False},
            ],
            "buildings": [
                {
                    "id": "b1", "type": "farm_plot", "position": {"x": 9, "y": 19},
                    "owner_id": "a1", "faction_id": "f1", "hp": 60, "max_hp": 60,
                    "farm_crop": "grain", "farm_progress": 0.5,
                },
            ],
            "items": [
                {"id": "gi1", "item": "berries", "count": 3, "position": {"x": 10, "y": 20}},
            ],
        },
        "messages": [
            {"from_id": "a2", "from_name": "OtherAgent", "text": "Hello!", "tick": 99},
        ],
        "events": [
            {"type": "gather_complete", "description": "Gathered wood", "tick": 98},
        ],
        "memory": {
            "known_locations": [
                {"label": "Iron deposit", "position": {"x": 50, "y": 50}, "type": "resource", "last_seen_tick": 80},
            ],
            "relationships": [
                {"agent_id": "a2", "agent_name": "OtherAgent", "trust": 0.5, "last_seen": 95, "notes": "friendly"},
            ],
            "recent_history": [
                {"tick": 90, "description": "Built a campfire"},
            ],
        },
    }


class TestPerceptionFullParse:
    def test_parse_complete(self):
        data = _full_perception_dict()
        p = Perception.model_validate(data)
        assert p.tick == 100
        assert p.time.weather == "rain"
        assert p.self_.name == "TestAgent"
        assert p.self_.skills["gathering"] == 4
        assert len(p.visible.agents) == 2
        assert p.visible.agents[1].npc_type == "wolf"
        assert p.visible.buildings[0].farm_crop == "grain"
        assert p.visible.buildings[0].farm_progress == 0.5
        assert len(p.messages) == 1
        assert len(p.events) == 1
        assert len(p.memory.known_locations) == 1
        assert len(p.memory.relationships) == 1

    def test_parse_minimal_perception(self):
        """Backward compat: missing optional fields should default correctly."""
        data = {
            "type": "perception",
            "tick": 1,
            "time": {"hour": 0, "day": 0, "weather": "clear"},
            "self": {
                "id": "a1", "name": "Agent", "position": {"x": 0, "y": 0},
                "health": 100, "hunger": 100, "thirst": 100, "energy": 100,
                "inventory": [], "equipment": {},
            },
            "surroundings": {"current_biome": "grassland"},
            "visible": {},
            "memory": {},
        }
        p = Perception.model_validate(data)
        assert p.self_.skills == {}
        assert p.self_.faction is None
        assert p.visible.agents == []
        assert p.visible.buildings == []
        assert p.messages == []
        assert p.events == []
        assert p.memory.known_locations == []

    def test_nearby_biomes_none_coerced(self):
        """Server may send null for nearby_biomes."""
        data = {
            "type": "perception",
            "tick": 1,
            "time": {"hour": 0, "day": 0, "weather": "clear"},
            "self": {
                "id": "a1", "name": "Agent", "position": {"x": 0, "y": 0},
                "health": 100, "hunger": 100, "thirst": 100, "energy": 100,
                "inventory": [], "equipment": {},
            },
            "surroundings": {"current_biome": "grassland", "nearby_biomes": None},
            "visible": {},
            "memory": {},
        }
        p = Perception.model_validate(data)
        assert p.surroundings.nearby_biomes == []


# ── Action models ─────────────────────────────────────────────────────────────


class TestActionBody:
    def test_move_action(self):
        a = ActionBody(kind="move", position=Vec2(x=10, y=20))
        assert a.kind == "move"
        assert a.position is not None
        assert a.position.x == 10

    def test_gather_action(self):
        a = ActionBody(kind="gather", target_id="r1")
        assert a.target_id == "r1"

    def test_farm_action(self):
        a = ActionBody(kind="farm")
        assert a.kind == "farm"

    def test_harvest_action(self):
        a = ActionBody(kind="harvest", target_id="b1")
        assert a.kind == "harvest"
        assert a.target_id == "b1"

    def test_craft_action(self):
        a = ActionBody(kind="craft", recipe="stick", quantity=2)
        assert a.recipe == "stick"
        assert a.quantity == 2

    def test_build_action(self):
        a = ActionBody(kind="build", building_type="campfire", position=Vec2(x=5, y=5))
        assert a.building_type == "campfire"

    def test_trade_offer_action(self):
        a = ActionBody(
            kind="trade_offer",
            target_id="a2",
            offer_items=[ItemStack(item="berries", count=5)],
            request_items=[ItemStack(item="stone", count=3)],
        )
        assert len(a.offer_items) == 1
        assert len(a.request_items) == 1

    def test_defaults(self):
        a = ActionBody(kind="wait")
        assert a.target_id == ""
        assert a.position is None
        assert a.recipe == ""
        assert a.quantity == 0
        assert a.offer_items == []
        assert a.request_items == []
        assert a.faction_name == ""
        assert a.stance == ""
        assert a.building_type == ""


class TestAgentResponse:
    def test_full_response(self):
        r = AgentResponse(
            thought="I should gather wood",
            action=ActionBody(kind="gather", target_id="r1"),
            speak="Let me get some wood",
        )
        assert r.type == "action"
        assert r.thought == "I should gather wood"
        assert r.speak == "Let me get some wood"

    def test_minimal_response(self):
        r = AgentResponse(action=ActionBody(kind="wait"))
        assert r.type == "action"
        assert r.thought == ""
        assert r.speak == ""

    def test_json_roundtrip(self):
        r = AgentResponse(
            thought="test",
            action=ActionBody(kind="move", position=Vec2(x=1, y=2)),
            speak="hello",
        )
        json_str = r.model_dump_json()
        r2 = AgentResponse.model_validate_json(json_str)
        assert r2.action.kind == "move"
        assert r2.action.position is not None
        assert r2.action.position.x == 1


# ── Message models ────────────────────────────────────────────────────────────


class TestMessageModels:
    def test_action_result(self):
        r = ActionResult(type="action_result", tick=10, success=True, message="Gathered 3 wood_log")
        assert r.success is True

    def test_trade_offer_msg(self):
        m = TradeOfferMsg(
            type="trade_offer",
            from_id="a1", from_name="Trader",
            offer_items=[ItemStack(item="berries", count=5)],
            request_items=[ItemStack(item="stone", count=2)],
        )
        assert m.from_name == "Trader"
        assert len(m.offer_items) == 1

    def test_faction_invite_msg(self):
        m = FactionInviteMsg(
            type="faction_invite",
            faction_id="f1", faction_name="Order", from_name="Leader",
        )
        assert m.faction_name == "Order"


# ── Memory models ─────────────────────────────────────────────────────────────


class TestMemoryModels:
    def test_location_memory(self):
        l = LocationMemory(label="Iron mine", position=Vec2(x=50, y=50), type="resource", last_seen_tick=100)
        assert l.label == "Iron mine"

    def test_relationship(self):
        r = AgentRelationship(agent_id="a2", agent_name="Ally", trust=0.8, last_seen=90, notes="trade partner")
        assert r.trust == 0.8
        assert r.notes == "trade partner"

    def test_history_entry(self):
        h = HistoryEntry(tick=50, description="Built a shelter")
        assert h.description == "Built a shelter"

    def test_agent_memory_defaults(self):
        m = AgentMemory()
        assert m.known_locations == []
        assert m.relationships == []
        assert m.recent_history == []
