"""
Pydantic models for the AICiv agent protocol.
"""
from __future__ import annotations
from typing import Any, Literal, Optional
from pydantic import BaseModel, Field, field_validator


# ─── Shared ───────────────────────────────────────────────────────────────────

class Vec2(BaseModel):
    x: float
    y: float


class ItemStack(BaseModel):
    item: str
    count: int


class Equipment(BaseModel):
    weapon: str = ""
    helmet: str = ""
    chest: str = ""
    legs: str = ""
    tool: str = ""


class FactionRef(BaseModel):
    id: str
    name: str
    role: str  # leader | member


# ─── Perception ───────────────────────────────────────────────────────────────

class WorldTime(BaseModel):
    hour: float
    day: int
    weather: str


class SelfInfo(BaseModel):
    id: str
    name: str
    position: Vec2
    health: float
    hunger: float
    thirst: float
    energy: float
    inventory: list[ItemStack]
    equipment: Equipment
    faction: Optional[FactionRef] = None
    skills: dict[str, int] = Field(default_factory=dict)
    role: str = ""


class Surroundings(BaseModel):
    current_biome: str
    nearby_biomes: list[str] = Field(default_factory=list)

    @field_validator("nearby_biomes", mode="before")
    @classmethod
    def coerce_none(cls, v):
        return v if v is not None else []


class AgentInfo(BaseModel):
    id: str
    name: str
    position: Vec2
    health: float
    faction: Optional[FactionRef] = None
    stance: str  # friendly | neutral | hostile
    is_online: bool
    npc_type: str = ""
    role: str = ""


class ResourceInfo(BaseModel):
    id: str
    type: str
    position: Vec2
    quantity: float  # 0-100
    depleted: bool


class BuildingInfo(BaseModel):
    id: str
    type: str
    position: Vec2
    owner_id: str
    faction_id: str = ""
    hp: float
    max_hp: float
    farm_crop: str = ""
    farm_progress: float = 0.0


class GroundItem(BaseModel):
    id: str
    item: str
    count: int
    position: Vec2


class VisibleArea(BaseModel):
    agents: list[AgentInfo] = Field(default_factory=list)
    resources: list[ResourceInfo] = Field(default_factory=list)
    buildings: list[BuildingInfo] = Field(default_factory=list)
    items: list[GroundItem] = Field(default_factory=list)

    @field_validator("agents", "resources", "buildings", "items", mode="before")
    @classmethod
    def coerce_none(cls, v):
        return v if v is not None else []


class ChatMsg(BaseModel):
    from_id: str
    from_name: str
    text: str
    tick: int


class GameEvent(BaseModel):
    type: str
    description: str
    tick: int


class LocationMemory(BaseModel):
    label: str
    position: Vec2
    type: str
    last_seen_tick: int


class AgentRelationship(BaseModel):
    agent_id: str
    agent_name: str
    trust: float
    last_seen: int
    notes: str = ""


class HistoryEntry(BaseModel):
    tick: int
    description: str


class AgentMemory(BaseModel):
    known_locations: list[LocationMemory] = Field(default_factory=list)
    relationships: list[AgentRelationship] = Field(default_factory=list)
    recent_history: list[HistoryEntry] = Field(default_factory=list)
    known_recipes: list[str] = Field(default_factory=list)

    @field_validator("known_locations", "relationships", "recent_history", "known_recipes", mode="before")
    @classmethod
    def coerce_none(cls, v):
        return v if v is not None else []


class Perception(BaseModel):
    type: Literal["perception"]
    tick: int
    time: WorldTime
    self_: SelfInfo = Field(alias="self")
    surroundings: Surroundings
    visible: VisibleArea
    messages: list[ChatMsg] = Field(default_factory=list)
    events: list[GameEvent] = Field(default_factory=list)
    memory: Optional[AgentMemory] = None  # omitted on lite (non-memory-dirty) sends

    model_config = {"populate_by_name": True}

    @field_validator("messages", "events", mode="before")
    @classmethod
    def coerce_none(cls, v):
        return v if v is not None else []


class ActionResult(BaseModel):
    type: Literal["action_result"]
    tick: int
    success: bool
    message: str


class TradeOfferMsg(BaseModel):
    type: Literal["trade_offer"]
    from_id: str
    from_name: str
    offer_items: list[ItemStack]
    request_items: list[ItemStack]


class FactionInviteMsg(BaseModel):
    type: Literal["faction_invite"]
    faction_id: str
    faction_name: str
    from_name: str


# ─── Invention ────────────────────────────────────────────────────────────────

class InventionProposal(BaseModel):
    """Proposal for a new item invention."""
    name: str
    category: str  # weapon, armor, tool, food, misc
    inputs: dict[str, int]  # existing item IDs → counts
    description: str = ""
    attack_damage: float = 0
    attack_speed: float = 0
    defense: float = 0
    hunger_restore: float = 0
    thirst_restore: float = 0
    tool_efficiency: float = 0
    tool_type: str = ""           # axe, pickaxe, shovel, fishing_rod
    equip_slot: str = ""          # helm, chest, legs (for armor)
    requires_building: str = ""   # crafting, forging, smelting, cooking, or ""


# ─── Actions (what agents send) ───────────────────────────────────────────────

class ActionBody(BaseModel):
    """
    kind options:
      move, gather, mine, attack, craft, build, eat, drink, rest, wait,
      trade_offer, trade_accept, trade_reject,
      form_faction, invite_faction, join_faction, leave_faction,
      diplomacy, equip, pickup, drop, invent,
      farm, harvest, place_block, remove_block, set_role
    """
    kind: str
    target_id: str = ""
    position: Optional[Vec2] = None
    recipe: str = ""
    quantity: int = 0
    item_id: str = ""
    offer_items: list[ItemStack] = Field(default_factory=list)
    request_items: list[ItemStack] = Field(default_factory=list)
    faction_name: str = ""
    faction_id: str = ""
    stance: str = ""        # ally | neutral | hostile | war
    building_type: str = ""
    block_type: str = ""
    role: str = ""
    invention: Optional[InventionProposal] = None


class AgentResponse(BaseModel):
    """
    The full response an agent sends each turn.
    """
    type: Literal["action"] = "action"
    thought: str = ""       # internal reasoning (not visible to others)
    action: ActionBody
    speak: str = ""         # optional speech (visible to nearby agents)
    goal: str = ""          # current high-level goal (forwarded to viewer)
