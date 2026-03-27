"""
Role system for AICiv agents.

Two tiers:
  - Mechanical roles: defined catalog with eligibility rules and server-side bonuses.
  - Social roles: freeform LLM-invented roles with no bonuses but visible to others.

An agent holds one role at a time — mechanical OR social, never both.
"""
from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING, Callable

if TYPE_CHECKING:
    from .protocol import Perception


@dataclass(frozen=True)
class RoleDef:
    """A mechanical role with eligibility rules and a gameplay bonus."""
    name: str
    description: str
    bonus: str                                # human-readable bonus text
    check: Callable[[Perception], bool]       # eligibility rule


def _has_visible_resources(p: Perception) -> bool:
    return any(not r.depleted for r in p.visible.resources)


def _has_ore_or_mining_skill(p: Perception) -> bool:
    ore_types = {"iron_ore_vein", "copper_ore_vein", "coal_deposit", "rock"}
    has_ore = any(r.type in ore_types and not r.depleted for r in p.visible.resources)
    has_skill = p.self_.skills.get("mining", 0) >= 1
    return has_ore or has_skill


def _has_diverse_inventory(p: Perception) -> bool:
    return len(p.self_.inventory) >= 3


def _has_building_materials_and_skill(p: Perception) -> bool:
    inv = {s.item for s in p.self_.inventory}
    has_mats = bool(inv & {"wood", "stone", "log", "wood_plank", "stone_block"})
    has_skill = p.self_.skills.get("building", 0) >= 1
    return has_mats and has_skill


def _has_hostile_or_animals_nearby(p: Perception) -> bool:
    animal_types = {"wolf", "boar", "deer", "rabbit"}
    for a in p.visible.agents:
        if a.stance == "hostile" or a.npc_type in animal_types:
            return True
    return False


def _has_farm_or_seeds(p: Perception) -> bool:
    has_farm = any(b.type == "farm_plot" for b in p.visible.buildings)
    has_seeds = any(s.item == "seeds" for s in p.self_.inventory)
    return has_farm or has_seeds


def _few_known_locations(p: Perception) -> bool:
    return len(p.memory.known_locations) < 5


def _has_forge_and_metal(p: Perception) -> bool:
    has_forge = any(b.type == "forge" for b in p.visible.buildings)
    metal_items = {"iron_ingot", "copper_ingot", "iron_ore", "copper_ore"}
    has_metal = any(s.item in metal_items for s in p.self_.inventory)
    return has_forge and has_metal


def _in_faction_with_relationships(p: Perception) -> bool:
    return (
        p.self_.faction is not None
        and len(p.memory.relationships) >= 3
    )


def _in_faction_with_hostiles(p: Perception) -> bool:
    if p.self_.faction is None:
        return False
    return any(a.stance == "hostile" for a in p.visible.agents)


MECHANICAL_ROLES: list[RoleDef] = [
    RoleDef(
        name="gatherer",
        description="Specialises in harvesting raw resources from the world.",
        bonus="+25% gather yield",
        check=_has_visible_resources,
    ),
    RoleDef(
        name="miner",
        description="Extracts ore and stone efficiently.",
        bonus="+25% mine yield",
        check=_has_ore_or_mining_skill,
    ),
    RoleDef(
        name="crafter",
        description="Turns raw materials into useful items faster.",
        bonus="+20% craft speed",
        check=_has_diverse_inventory,
    ),
    RoleDef(
        name="builder",
        description="Constructs buildings and structures quickly.",
        bonus="+25% build speed",
        check=_has_building_materials_and_skill,
    ),
    RoleDef(
        name="hunter",
        description="Tracks and fights animals and hostile creatures.",
        bonus="+20% attack damage",
        check=_has_hostile_or_animals_nearby,
    ),
    RoleDef(
        name="farmer",
        description="Tends crops and maximises harvest yields.",
        bonus="+30% harvest yield",
        check=_has_farm_or_seeds,
    ),
    RoleDef(
        name="explorer",
        description="Charts new territory with expanded vision.",
        bonus="+20% vision radius",
        check=_few_known_locations,
    ),
    RoleDef(
        name="smith",
        description="Forges metal items with greater efficiency.",
        bonus="+25% forge craft speed",
        check=_has_forge_and_metal,
    ),
    RoleDef(
        name="diplomat",
        description="Builds trust and manages inter-faction relations.",
        bonus="+10% trust gain per interaction",
        check=_in_faction_with_relationships,
    ),
    RoleDef(
        name="sentinel",
        description="Defends faction territory against threats.",
        bonus="+20% effective defense",
        check=_in_faction_with_hostiles,
    ),
]

MECHANICAL_ROLE_NAMES: set[str] = {r.name for r in MECHANICAL_ROLES}


def available_mechanical_roles(perception: Perception) -> list[RoleDef]:
    """Return mechanical roles whose eligibility rules currently pass."""
    available = []
    for role in MECHANICAL_ROLES:
        try:
            if role.check(perception):
                available.append(role)
        except Exception:
            pass
    return available
