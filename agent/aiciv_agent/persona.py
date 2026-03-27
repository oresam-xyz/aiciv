"""
Persona system for AICiv agents.

Generates trait-based personalities, tracks LLM-assigned roles and missions,
and surfaces programmatic signals to guide LLM decisions — without restricting them.
"""
from __future__ import annotations
import random
from dataclasses import dataclass, field

# ─── Trait axes ───────────────────────────────────────────────────────────────

TRAITS: dict[str, list[str]] = {
    "aggression": ["passive", "defensive", "aggressive"],
    "social":     ["solitary", "cooperative", "leader"],
    "focus":      ["gatherer", "crafter", "explorer", "trader", "builder", "inventor"],
    "risk":       ["cautious", "balanced", "reckless"],
    "values":     ["survival", "wealth", "power", "knowledge"],
}

_TRAIT_DESCRIPTIONS: dict[str, dict[str, str]] = {
    "aggression": {
        "passive":    "You avoid conflict and prefer peaceful resolutions.",
        "defensive":  "You protect yourself and allies but do not initiate fights.",
        "aggressive": "You compete hard for resources and will strike first if threatened.",
    },
    "social": {
        "solitary":    "You prefer to work alone and are wary of others.",
        "cooperative": "You enjoy working with others and share resources freely.",
        "leader":      "You naturally seek to organise and lead groups.",
    },
    "focus": {
        "gatherer":  "You are drawn to harvesting raw resources from the world.",
        "crafter":   "You find satisfaction in turning raw materials into useful items.",
        "explorer":  "You are driven to chart new territory and discover the unknown.",
        "trader":    "You see every interaction as a potential deal.",
        "builder":   "You want to construct lasting structures and infrastructure.",
        "inventor":  "You love experimenting with materials to create novel items no one has seen before.",
    },
    "risk": {
        "cautious":  "You think carefully before acting and avoid unnecessary danger.",
        "balanced":  "You weigh risks pragmatically, neither reckless nor timid.",
        "reckless":  "You leap before you look and thrive on bold gambles.",
    },
    "values": {
        "survival":  "Above all else, you prioritise staying alive and keeping others fed.",
        "wealth":    "You measure success in accumulated goods and gold.",
        "power":     "You seek influence over others and control of territory.",
        "knowledge": "You are curious about the world and want to understand it deeply.",
    },
}


_SPEECH_STYLES: dict[str, dict[str, str]] = {
    "social": {
        "solitary": "You speak rarely and only when necessary. Terse, guarded.",
        "cooperative": "You speak warmly and openly. You greet others and offer help.",
        "leader": "You speak with authority. You give direction and rally others.",
    },
    "aggression": {
        "passive": "Your speech is gentle and non-confrontational.",
        "defensive": "Your speech is measured and firm. You warn before escalating.",
        "aggressive": "Your speech is blunt and challenging. You make demands.",
    },
    "values": {
        "survival": "You talk about practical matters: food, water, shelter, danger.",
        "wealth": "You steer conversations toward trade, resources, and deals.",
        "power": "You talk about territory, alliances, strength, and loyalty.",
        "knowledge": "You ask questions, share observations, and discuss discoveries.",
    },
}


@dataclass
class TraitSet:
    aggression: str
    social: str
    focus: str
    risk: str
    values: str

    def to_description(self) -> str:
        parts = [
            _TRAIT_DESCRIPTIONS["aggression"][self.aggression],
            _TRAIT_DESCRIPTIONS["social"][self.social],
            _TRAIT_DESCRIPTIONS["focus"][self.focus],
            _TRAIT_DESCRIPTIONS["risk"][self.risk],
            _TRAIT_DESCRIPTIONS["values"][self.values],
        ]
        return " ".join(parts)


def _random_traits(rng: random.Random) -> TraitSet:
    return TraitSet(**{axis: rng.choice(vals) for axis, vals in TRAITS.items()})


# ─── Name generation ──────────────────────────────────────────────────────────

_ONSETS = ["Ar","El","Thal","Mor","Syl","Ren","Kad","Vor","Lyn","Bran",
           "Zel","Kor","Mira","Dael","Tor","Val","Esh","Orin","Cael","Nir"]
_NUCLEI = ["an","in","on","as","ir","en","or","ara","iel","oth","ys","al","eth","ira"]
_CODAS  = ["","ic","as","en","or","ith","an","on","ir","us","a","el","ian","is"]


def generate_name(rng: random.Random | None = None) -> str:
    if rng is None:
        rng = random.Random()
    n = rng.randint(2, 3)
    parts = []
    for i in range(n):
        if i == 0:
            parts.append(rng.choice(_ONSETS))
        else:
            parts.append(rng.choice(_NUCLEI))
    parts.append(rng.choice(_CODAS))
    return "".join(parts).capitalize()


# ─── Role ─────────────────────────────────────────────────────────────────────

@dataclass
class Role:
    name: str = ""
    description: str = ""
    assigned_tick: int = 0

    def is_set(self) -> bool:
        return bool(self.name)


# ─── Mission ──────────────────────────────────────────────────────────────────

@dataclass
class Mission:
    description: str = ""
    assigned_tick: int = 0

    def is_set(self) -> bool:
        return bool(self.description)


# ─── Mission signals (programmatic triggers surfaced to LLM) ──────────────────

def _has_item(item: str):
    return lambda p: any(i.item == item for i in p.self_.inventory)

MISSION_SIGNALS: list[tuple[str, object]] = [
    ("You have crafted a rope",         _has_item("rope")),
    ("You have crafted a stone_axe",    _has_item("stone_axe")),
    ("You have crafted a water_flask",  _has_item("water_flask")),
    ("You have joined or formed a faction",
        lambda p: p.self_.faction is not None),
    ("You are now a faction leader",
        lambda p: p.self_.faction is not None and p.self_.faction.role == "leader"),
    ("You have built a campfire",
        lambda p: any(b.type == "campfire" and b.owner_id == p.self_.id
                      for b in p.visible.buildings)),
    ("You have met 3 or more agents",
        lambda p: len(p.memory.relationships) >= 3),
    ("You have accumulated 20+ fiber",  _has_item("fiber")),  # rough check
]


def active_signals(mission: Mission, perception) -> list[str]:
    """Return signal texts whose conditions are currently true."""
    fired = []
    for text, fn in MISSION_SIGNALS:
        try:
            if fn(perception):
                fired.append(text)
        except Exception:
            pass
    return fired


# ─── Persona ──────────────────────────────────────────────────────────────────

@dataclass
class Persona:
    name: str
    traits: TraitSet
    role: Role = field(default_factory=Role)
    mission: Mission = field(default_factory=Mission)

    def system_prompt_block(self, available_roles_text: str = "") -> str:
        role_str = (f"{self.role.name} — {self.role.description}"
                    if self.role.is_set() else "none assigned yet")
        mission_str = self.mission.description if self.mission.is_set() else "none assigned yet"

        speech_parts = []
        for axis in ("social", "aggression", "values"):
            val = getattr(self.traits, axis)
            if axis in _SPEECH_STYLES and val in _SPEECH_STYLES[axis]:
                speech_parts.append(_SPEECH_STYLES[axis][val])
        speech_style = " ".join(speech_parts)

        role_section = (
            f"CURRENT ROLE: {role_str}\n"
            "ROLE SYSTEM: You hold ONE role at a time. Two kinds:\n"
            "  1. MECHANICAL ROLES — grant gameplay bonuses but are limited to a fixed catalog.\n"
            "  2. SOCIAL ROLES — you invent any title (e.g. village elder, healer, storyteller).\n"
            "     No gameplay bonus, but visible to all nearby agents and shapes hierarchy.\n"
            "  Choosing a social role means forgoing mechanical bonuses. Choose wisely.\n"
            "  Change your role at any time using the role_change response field.\n"
        )
        if available_roles_text:
            role_section += f"\n{available_roles_text}\n"

        return (
            f"PERSONALITY: {self.traits.to_description()}\n"
            f"SPEECH STYLE: {speech_style}\n"
            f"{role_section}"
            f"PERSONAL MISSION: {mission_str}\n"
            "You may change your mission at any time using the mission_change response field. "
            "Missions are personal goals you set for yourself."
        )

    def role_context_block(self, perception) -> str:
        lines = []
        if self.role.is_set():
            lines.append(f"Your current role: {self.role.name} (assigned tick {self.role.assigned_tick})")
        else:
            lines.append("You have no role yet. Assign yourself one this turn via role_change.")

        # Faction context
        s = perception.self_
        if s.faction:
            lines.append(f"You are in faction '{s.faction.name}' as {s.faction.role}.")
            # Roles held by visible faction members
            member_roles = [
                f"{a.name}" for a in perception.visible.agents
                if a.faction and a.faction.id == s.faction.id and a.is_online
            ]
            if member_roles:
                lines.append(f"Online faction members nearby: {', '.join(member_roles)}")
        else:
            lines.append("You are not in a faction.")

        # Threat signal
        hostile = [a for a in perception.visible.agents if a.stance == "hostile"]
        if hostile:
            lines.append(f"Warning: {len(hostile)} hostile agent(s) nearby.")

        # Building gaps
        building_types = {b.type for b in perception.visible.buildings}
        if "campfire" not in building_types:
            lines.append("Observation: No campfire visible — cooking and warmth unavailable.")
        if "furnace" not in building_types:
            lines.append("Observation: No furnace visible — smelting unavailable.")

        return "\n".join(lines)

    def mission_context_block(self, perception) -> str:
        lines = []
        if self.mission.is_set():
            lines.append(f"Your current mission: {self.mission.description} (assigned tick {self.mission.assigned_tick})")
        else:
            lines.append("You have no personal mission yet. Set one this turn via mission_change.")

        for sig in active_signals(self.mission, perception):
            lines.append(f"Signal: {sig}. If this completes or changes your mission, update mission_change.")

        return "\n".join(lines)


# ─── Factory ──────────────────────────────────────────────────────────────────

def generate_persona(rng: random.Random | None = None) -> Persona:
    if rng is None:
        rng = random.Random()
    return Persona(
        name=generate_name(rng),
        traits=_random_traits(rng),
    )
