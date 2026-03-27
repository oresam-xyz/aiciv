// Tile type integer codes (must match Go TileType iota order)
export const enum TileType {
  Grass = 0, Forest, Water, DeepWater, Sand, Desert, Snow, Mountain, Dirt, StoneFloor, FarmPlot
}

export const TILE_NAMES: Record<number, string> = {
  0: 'grass', 1: 'forest', 2: 'water', 3: 'deep_water', 4: 'sand',
  5: 'desert', 6: 'snow', 7: 'mountain', 8: 'dirt', 9: 'stone_floor', 10: 'farm_plot',
};

// Base colour per tile type
export const TILE_COLORS: number[] = [
  0x5a8c3a, // 0 grass
  0x2d6e2d, // 1 forest
  0x3a7ab8, // 2 water
  0x1e4a7a, // 3 deep_water
  0xd4b87a, // 4 sand
  0xc89a4a, // 5 desert
  0xe8eef5, // 6 snow
  0x7a7a8a, // 7 mountain
  0x8a6a4a, // 8 dirt
  0x8a8a9a, // 9 stone_floor
  0x7a5a2a, // 10 farm_plot
];

// Checkerboard alt colour
export const TILE_COLORS_ALT: number[] = [
  0x64993f, 0x337833, 0x4488c8, 0x235588, 0xdcc488,
  0xd4a455, 0xf0f5ff, 0x888899, 0x967255, 0x9898aa, 0x88662e,
];

// Detail accent colour (null = no detail)
export const TILE_DETAIL: (number | null)[] = [
  0x4a7a2a,  // grass
  0x1a4a1a,  // forest
  0x5a9acc,  // water
  null,      // deep_water
  null,      // sand
  0xb8883a,  // desert
  0xd0d8e8,  // snow
  0x999aaa,  // mountain
  null,      // dirt
  0x9a9aaa,  // stone_floor
  0x8a6030,  // farm_plot
];

export function tileColor(tileCode: number, alt: boolean): number {
  const arr = alt ? TILE_COLORS_ALT : TILE_COLORS;
  return arr[tileCode] ?? 0x222222;
}

export function tileDetail(tileCode: number): number | null {
  return TILE_DETAIL[tileCode] ?? null;
}

export function tileName(tileCode: number): string {
  return TILE_NAMES[tileCode] ?? 'unknown';
}

export const RESOURCE_COLORS: Record<string, number> = {
  tree:            0x1a5a1a,
  berry_bush:      0xcc3366,
  mushroom:        0xcc6633,
  rock:            0x888888,
  iron_ore_vein:   0xcc7744,
  copper_ore_vein: 0xcc8833,
  tin_ore_vein:    0xaaaacc,
  gold_ore_vein:   0xddcc22,
  coal_seam:       0x333344,
  clay_deposit:    0xcc9966,
  fishing_spot:    0x44aadd,
  obsidian_vein:   0x221133,
  water_spring:    0x66ccff,
  flint_deposit:   0xaaaaaa,
  grass:           0x88aa44,
};

export const BUILDING_COLORS: Record<string, number> = {
  'Campfire':        0xff6600,
  'Shelter':         0xaa8844,
  'Wooden House':    0xcc9944,
  'Stone House':     0x999988,
  'Furnace':         0xcc5500,
  'Forge':           0xdd6600,
  'Bloomery':        0xee7700,
  'Crafting Table':  0xaa7733,
  'Farm Plot':       0x88aa44,
  'Well':            0x6688cc,
  'Watchtower':      0xaaaa88,
  'Wall':            0x888888,
  'Gate':            0xaa9966,
  'Storage Chest':   0x886633,
  'Quarry':          0x777777,
  'Mine Entrance':   0x554444,
  'Bed':             0x8888cc,
};

export const BLOCK_COLORS: Record<string, number> = {
  wood_plank:   0xc4a050,
  stone_block:  0x8a8a9a,
  brick_block:  0xb85533,
  log_block:    0x7a5030,
  thatch:       0xc8b060,
  door:         0x9a7040,
  torch:        0xff9922,
  fence:        0xa08050,
  path:         0xa09070,
  cobblestone:  0x909090,
};

export const WEATHER_OVERLAY: Record<string, { color: number; alpha: number }> = {
  clear:   { color: 0x000000, alpha: 0 },
  cloudy:  { color: 0x334455, alpha: 0.15 },
  rain:    { color: 0x224466, alpha: 0.25 },
  storm:   { color: 0x112244, alpha: 0.40 },
};

export const NIGHT_OVERLAY = { color: 0x001133, alphaMax: 0.6 };
