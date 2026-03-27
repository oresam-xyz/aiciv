"""
Blueprint generators for freeform block construction.

Each function returns a list of (dx, dy, block_type) tuples relative to an
anchor point. The LLM picks a blueprint name, material, and size; procedural
code generates the block layout.
"""
from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class BlockPlacement:
    dx: int
    dy: int
    block_type: str


# Size presets
SIZE_MAP: dict[str, dict[str, int]] = {
    "small":  {"width": 4, "height": 4, "length": 5, "radius": 1},
    "medium": {"width": 6, "height": 6, "length": 10, "radius": 2},
    "large":  {"width": 9, "height": 9, "length": 16, "radius": 3},
}


def house(width: int, height: int, material: str) -> list[BlockPlacement]:
    """Rectangular walls with a door in the south center and an interior torch."""
    blocks: list[BlockPlacement] = []
    door_x = width // 2

    for x in range(width):
        for y in range(height):
            is_wall = x == 0 or x == width - 1 or y == 0 or y == height - 1
            if not is_wall:
                continue
            # Door opening in south wall center
            if y == height - 1 and x == door_x:
                blocks.append(BlockPlacement(x, y, "door"))
            else:
                blocks.append(BlockPlacement(x, y, material))

    # Interior torch
    blocks.append(BlockPlacement(width // 2, height // 2, "torch"))
    return blocks


def wall(length: int, direction: str, material: str) -> list[BlockPlacement]:
    """Straight wall in a cardinal direction."""
    dx, dy = _dir_vec(direction)
    return [BlockPlacement(dx * i, dy * i, material) for i in range(length)]


def fence(width: int, height: int) -> list[BlockPlacement]:
    """Fence perimeter with a door gate on the south side."""
    blocks: list[BlockPlacement] = []
    gate_x = width // 2

    for x in range(width):
        for y in range(height):
            is_edge = x == 0 or x == width - 1 or y == 0 or y == height - 1
            if not is_edge:
                continue
            if y == height - 1 and x == gate_x:
                blocks.append(BlockPlacement(x, y, "door"))
            else:
                blocks.append(BlockPlacement(x, y, "fence"))
    return blocks


def path(length: int, direction: str, material: str = "path") -> list[BlockPlacement]:
    """Straight path in a cardinal direction."""
    if material not in ("path", "cobblestone"):
        material = "path"
    dx, dy = _dir_vec(direction)
    return [BlockPlacement(dx * i, dy * i, material) for i in range(length)]


def tower(radius: int, material: str) -> list[BlockPlacement]:
    """Circular wall with a door at the south and a center torch."""
    blocks: list[BlockPlacement] = []
    # Use Bresenham-like circle
    for x in range(-radius, radius + 1):
        for y in range(-radius, radius + 1):
            d = (x * x + y * y) ** 0.5
            if abs(d - radius) < 0.8:
                # On the wall ring
                if y == radius and x == 0:
                    blocks.append(BlockPlacement(x, y, "door"))
                else:
                    blocks.append(BlockPlacement(x, y, material))

    # Center torch
    blocks.append(BlockPlacement(0, 0, "torch"))
    return blocks


def campsite() -> list[BlockPlacement]:
    """Simple campsite with log seating and a torch."""
    return [
        BlockPlacement(-1, -1, "log_block"),
        BlockPlacement(1, -1, "log_block"),
        BlockPlacement(-1, 1, "log_block"),
        BlockPlacement(1, 1, "log_block"),
        BlockPlacement(0, 0, "torch"),
    ]


# ── Helpers ─────────────────────────────────────────────────────────────────

def _dir_vec(direction: str) -> tuple[int, int]:
    dirs = {
        "north": (0, -1), "south": (0, 1), "east": (1, 0), "west": (-1, 0),
    }
    return dirs.get(direction, (1, 0))


BLUEPRINT_FUNCS = {
    "house": house,
    "wall": wall,
    "fence": fence,
    "path": path,
    "tower": tower,
    "campsite": campsite,
}


def generate_blueprint(
    blueprint: str,
    material: str = "wood_plank",
    size: str = "medium",
    direction: str = "east",
) -> list[BlockPlacement]:
    """Generate block placements for a named blueprint."""
    dims = SIZE_MAP.get(size, SIZE_MAP["medium"])

    if blueprint == "house":
        return house(dims["width"], dims["height"], material)
    elif blueprint == "wall":
        return wall(dims["length"], direction, material)
    elif blueprint == "fence":
        return fence(dims["width"], dims["height"])
    elif blueprint == "path":
        return path(dims["length"], direction, material)
    elif blueprint == "tower":
        return tower(dims["radius"], material)
    elif blueprint == "campsite":
        return campsite()
    else:
        return campsite()  # fallback
