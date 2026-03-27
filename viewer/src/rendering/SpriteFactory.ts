import Phaser from 'phaser';
import { TILE_COLORS, BUILDING_COLORS, BLOCK_COLORS } from '../Palette';

// ─── Helpers ─────────────────────────────────────────────────────────────────

function hexToRgb(hex: number): [number, number, number] {
  return [(hex >> 16) & 0xff, (hex >> 8) & 0xff, hex & 0xff];
}

function rgbToHex(r: number, g: number, b: number): number {
  return (r << 16) | (g << 8) | b;
}

function colorShift(hex: number, amount: number): number {
  let [r, g, b] = hexToRgb(hex);
  r = Math.max(0, Math.min(255, r + amount));
  g = Math.max(0, Math.min(255, g + amount));
  b = Math.max(0, Math.min(255, b + amount));
  return rgbToHex(r, g, b);
}

/** Seeded pseudo-random for deterministic pixel placement. */
function prand(x: number, y: number, seed: number): number {
  let h = (seed * 374761393 + x * 668265263 + y * 2147483647) | 0;
  h = ((h ^ (h >> 13)) * 1274126177) | 0;
  return ((h ^ (h >> 16)) >>> 0) / 4294967296;
}

type Ctx = CanvasRenderingContext2D;

function px(ctx: Ctx, x: number, y: number, hex: number, a = 1) {
  const [r, g, b] = hexToRgb(hex);
  ctx.fillStyle = `rgba(${r},${g},${b},${a})`;
  ctx.fillRect(x, y, 1, 1);
}

function rect(ctx: Ctx, x: number, y: number, w: number, h: number, hex: number, a = 1) {
  const [r, g, b] = hexToRgb(hex);
  ctx.fillStyle = `rgba(${r},${g},${b},${a})`;
  ctx.fillRect(x, y, w, h);
}

function circle(ctx: Ctx, cx: number, cy: number, rad: number, hex: number, a = 1) {
  const [r, g, b] = hexToRgb(hex);
  ctx.fillStyle = `rgba(${r},${g},${b},${a})`;
  ctx.beginPath();
  ctx.arc(cx + 0.5, cy + 0.5, rad, 0, Math.PI * 2);
  ctx.fill();
}

function line(ctx: Ctx, x0: number, y0: number, x1: number, y1: number, hex: number, a = 1) {
  // Bresenham for pixel-perfect lines
  let dx = Math.abs(x1 - x0), dy = Math.abs(y1 - y0);
  let sx = x0 < x1 ? 1 : -1, sy = y0 < y1 ? 1 : -1;
  let err = dx - dy;
  while (true) {
    px(ctx, x0, y0, hex, a);
    if (x0 === x1 && y0 === y1) break;
    let e2 = 2 * err;
    if (e2 > -dy) { err -= dy; x0 += sx; }
    if (e2 < dx) { err += dx; y0 += sy; }
  }
}

function tri(ctx: Ctx, x0: number, y0: number, x1: number, y1: number, x2: number, y2: number, hex: number, a = 1) {
  const [r, g, b] = hexToRgb(hex);
  ctx.fillStyle = `rgba(${r},${g},${b},${a})`;
  ctx.beginPath();
  ctx.moveTo(x0, y0);
  ctx.lineTo(x1, y1);
  ctx.lineTo(x2, y2);
  ctx.closePath();
  ctx.fill();
}

// ─── Tile Atlas ──────────────────────────────────────────────────────────────

const TILE_W = 16;
const TILE_H = 16;
const TILE_VARIANTS = 4;
const TILE_COUNT = 11;
// Atlas layout: 11 columns × 4 rows
const TILE_ATLAS_W = TILE_COUNT * TILE_W; // 176
const TILE_ATLAS_H = TILE_VARIANTS * TILE_H; // 64

function generateTileAtlas(scene: Phaser.Scene) {
  const ct = scene.textures.createCanvas('atlas_tiles', TILE_ATLAS_W, TILE_ATLAS_H)!;
  const ctx = ct.context;
  ctx.imageSmoothingEnabled = false;

  for (let tileType = 0; tileType < TILE_COUNT; tileType++) {
    for (let variant = 0; variant < TILE_VARIANTS; variant++) {
      const ox = tileType * TILE_W;
      const oy = variant * TILE_H;
      drawTile(ctx, ox, oy, tileType, variant);
      const frameName = `tile_${tileType}_${variant}`;
      ct.add(frameName, 0, ox, oy, TILE_W, TILE_H);
    }
  }
  ct.refresh();
}

function drawTile(ctx: Ctx, ox: number, oy: number, type: number, v: number) {
  const base = TILE_COLORS[type] ?? 0x222222;
  // Fill base
  rect(ctx, ox, oy, TILE_W, TILE_H, base);

  switch (type) {
    case 0: drawGrassTile(ctx, ox, oy, base, v); break;
    case 1: drawForestTile(ctx, ox, oy, base, v); break;
    case 2: drawWaterTile(ctx, ox, oy, base, v); break;
    case 3: drawDeepWaterTile(ctx, ox, oy, base, v); break;
    case 4: drawSandTile(ctx, ox, oy, base, v); break;
    case 5: drawDesertTile(ctx, ox, oy, base, v); break;
    case 6: drawSnowTile(ctx, ox, oy, base, v); break;
    case 7: drawMountainTile(ctx, ox, oy, base, v); break;
    case 8: drawDirtTile(ctx, ox, oy, base, v); break;
    case 9: drawStoneFloorTile(ctx, ox, oy, base, v); break;
    case 10: drawFarmPlotTile(ctx, ox, oy, base, v); break;
  }
}

function drawGrassTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const dark = colorShift(base, -15);
  const light = colorShift(base, 12);
  // Subtle ground variation
  for (let i = 0; i < 6; i++) {
    const gx = Math.floor(prand(i, v, 100) * 14) + 1;
    const gy = Math.floor(prand(i, v, 200) * 14) + 1;
    px(ctx, ox + gx, oy + gy, prand(i, v, 300) > 0.5 ? dark : light);
  }
  // Grass tufts
  const tufts = [[3, 12], [10, 8], [7, 4], [13, 13]];
  const t0 = tufts[(v) % 4], t1 = tufts[(v + 1) % 4];
  px(ctx, ox + t0[0], oy + t0[1], 0x4a7a2a);
  px(ctx, ox + t0[0], oy + t0[1] - 1, 0x4a7a2a);
  px(ctx, ox + t1[0], oy + t1[1], 0x4a7a2a);
  // Variant-specific details
  if (v === 1) { px(ctx, ox + 12, oy + 4, 0xcccc44); } // tiny flower
  if (v === 3) { rect(ctx, ox + 5, oy + 14, 2, 1, 0x8a6a4a); } // dirt patch
}

function drawForestTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const darker = colorShift(base, -20);
  const darkest = colorShift(base, -35);
  // Undergrowth spots
  for (let i = 0; i < 8; i++) {
    const gx = Math.floor(prand(i, v, 110) * 14) + 1;
    const gy = Math.floor(prand(i, v, 220) * 14) + 1;
    px(ctx, ox + gx, oy + gy, darker);
  }
  // Fallen leaves / shadow
  for (let i = 0; i < 4; i++) {
    const gx = Math.floor(prand(i, v, 330) * 13) + 1;
    const gy = Math.floor(prand(i, v, 440) * 13) + 1;
    px(ctx, ox + gx, oy + gy, darkest);
  }
  // Twigs
  if (v === 0 || v === 2) {
    const tx = 4 + v * 3;
    px(ctx, ox + tx, oy + 10, 0x5a3a1a);
    px(ctx, ox + tx + 1, oy + 11, 0x5a3a1a);
  }
}

function drawWaterTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const light = colorShift(base, 30);
  const highlight = colorShift(base, 50);
  // Wave pattern
  const waveY = 4 + v * 3;
  for (let x = 0; x < 16; x++) {
    const wy = waveY + (Math.sin((x + v * 4) * 0.8) > 0.3 ? 0 : 1);
    px(ctx, ox + x, oy + wy, light, 0.6);
  }
  // Specular highlights
  const hx = [3, 11, 7, 14][v];
  const hy = [2, 6, 12, 9][v];
  px(ctx, ox + hx, oy + hy, highlight, 0.7);
  px(ctx, ox + hx + 1, oy + hy, highlight, 0.4);
}

function drawDeepWaterTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const darker = colorShift(base, -15);
  // Depth variation
  for (let i = 0; i < 3; i++) {
    const gx = Math.floor(prand(i, v, 500) * 14) + 1;
    const gy = Math.floor(prand(i, v, 600) * 14) + 1;
    px(ctx, ox + gx, oy + gy, darker);
  }
  // Subtle highlight
  if (v < 2) {
    px(ctx, ox + 6 + v * 4, oy + 3 + v * 5, colorShift(base, 20), 0.4);
  }
}

function drawSandTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const dark = colorShift(base, -10);
  const light = colorShift(base, 10);
  // Grain texture
  for (let i = 0; i < 5; i++) {
    const gx = Math.floor(prand(i, v, 700) * 14) + 1;
    const gy = Math.floor(prand(i, v, 800) * 14) + 1;
    px(ctx, ox + gx, oy + gy, prand(i, v, 900) > 0.5 ? dark : light);
  }
  // Pebble
  if (v === 2) { px(ctx, ox + 9, oy + 11, 0xbbaa88); }
  // Shell
  if (v === 3) { px(ctx, ox + 4, oy + 7, 0xeeddcc); }
}

function drawDesertTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const dark = colorShift(base, -12);
  // Sand grain
  for (let i = 0; i < 4; i++) {
    const gx = Math.floor(prand(i, v, 1000) * 14) + 1;
    const gy = Math.floor(prand(i, v, 1100) * 14) + 1;
    px(ctx, ox + gx, oy + gy, dark);
  }
  // Crack lines
  if (v === 0 || v === 1) {
    const cx = 3 + v * 5;
    px(ctx, ox + cx, oy + 6, 0x8a6a30);
    px(ctx, ox + cx + 1, oy + 7, 0x8a6a30);
    px(ctx, ox + cx + 2, oy + 7, 0x8a6a30);
  }
  // Desert flower
  if (v === 3) { px(ctx, ox + 10, oy + 5, 0xcc4444); }
}

function drawSnowTile(ctx: Ctx, ox: number, oy: number, _base: number, v: number) {
  // Very subtle shadows
  const shadow = 0xd0d8e8;
  for (let i = 0; i < 3; i++) {
    const gx = Math.floor(prand(i, v, 1200) * 14) + 1;
    const gy = Math.floor(prand(i, v, 1300) * 14) + 1;
    px(ctx, ox + gx, oy + gy, shadow, 0.5);
  }
  // Rock poking through
  if (v === 2) { px(ctx, ox + 8, oy + 10, 0x99aabb); }
  if (v === 3) { px(ctx, ox + 5, oy + 12, 0x99aabb); px(ctx, ox + 6, oy + 12, 0x99aabb); }
}

function drawMountainTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const dark = colorShift(base, -20);
  const light = colorShift(base, 20);
  // Craggy texture
  for (let i = 0; i < 5; i++) {
    const gx = Math.floor(prand(i, v, 1400) * 14) + 1;
    const gy = Math.floor(prand(i, v, 1500) * 14) + 1;
    px(ctx, ox + gx, oy + gy, dark);
  }
  // Light from top-left
  for (let i = 0; i < 3; i++) {
    const gx = Math.floor(prand(i, v, 1600) * 7) + 1;
    const gy = Math.floor(prand(i, v, 1700) * 7) + 1;
    px(ctx, ox + gx, oy + gy, light);
  }
  // Crack lines
  const cx = 5 + v * 2;
  line(ctx, ox + cx, oy + 3, ox + cx + 2, oy + 8, dark);
}

function drawDirtTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const dark = colorShift(base, -10);
  const pebble = 0x9a8a6a;
  // Ground texture
  for (let i = 0; i < 5; i++) {
    const gx = Math.floor(prand(i, v, 1800) * 14) + 1;
    const gy = Math.floor(prand(i, v, 1900) * 14) + 1;
    px(ctx, ox + gx, oy + gy, dark);
  }
  // Pebbles
  const pbx = [4, 11, 8, 2][v];
  const pby = [5, 10, 3, 13][v];
  px(ctx, ox + pbx, oy + pby, pebble);
  // Weed
  if (v === 1) { px(ctx, ox + 7, oy + 9, 0x5a7a3a); }
}

function drawStoneFloorTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const groove = colorShift(base, -25);
  const light = colorShift(base, 15);
  // Masonry grid - mortar lines
  const hOffset = (v % 2) * 4;
  const vOffset = (v >> 1) * 4;
  // Horizontal groove
  for (let x = 0; x < 16; x++) {
    px(ctx, ox + x, oy + 7 + vOffset % 4, groove, 0.7);
  }
  // Vertical groove
  for (let y = 0; y < 16; y++) {
    px(ctx, ox + 7 + hOffset % 4, oy + y, groove, 0.7);
  }
  // Highlights on stone faces
  for (let i = 0; i < 3; i++) {
    const gx = Math.floor(prand(i, v, 2000) * 6) + 1;
    const gy = Math.floor(prand(i, v, 2100) * 6) + 1;
    px(ctx, ox + gx, oy + gy, light);
  }
}

function drawFarmPlotTile(ctx: Ctx, ox: number, oy: number, base: number, v: number) {
  const dark = colorShift(base, -12);
  // Furrow rows
  for (let row = 0; row < 4; row++) {
    const y = 1 + row * 4;
    for (let x = 0; x < 16; x++) {
      px(ctx, ox + x, oy + y, dark);
    }
  }
  // Seedlings
  if (v >= 2) {
    const sx = [4, 10][v - 2];
    px(ctx, ox + sx, oy + 5, 0x44882a);
    px(ctx, ox + sx, oy + 4, 0x55993a);
  }
}

// ─── Resource Atlas ──────────────────────────────────────────────────────────

const RES_NAMES = [
  'tree', 'berry_bush', 'mushroom', 'rock', 'iron_ore_vein',
  'copper_ore_vein', 'tin_ore_vein', 'gold_ore_vein', 'coal_seam',
  'clay_deposit', 'fishing_spot', 'obsidian_vein', 'water_spring',
  'flint_deposit', 'grass',
];

const RES_W = 16;
const RES_H = 16;
const RES_ATLAS_W = RES_NAMES.length * RES_W; // 240
const RES_ATLAS_H = RES_H; // 16

function generateResourceAtlas(scene: Phaser.Scene) {
  const ct = scene.textures.createCanvas('atlas_resources', RES_ATLAS_W, RES_ATLAS_H)!;
  const ctx = ct.context;
  ctx.imageSmoothingEnabled = false;

  for (let i = 0; i < RES_NAMES.length; i++) {
    const ox = i * RES_W;
    drawResource(ctx, ox, 0, RES_NAMES[i]);
    ct.add(`res_${RES_NAMES[i]}`, 0, ox, 0, RES_W, RES_H);
  }
  ct.refresh();
}

function drawResource(ctx: Ctx, ox: number, oy: number, type: string) {
  // Clear to transparent
  ctx.clearRect(ox, oy, RES_W, RES_H);

  switch (type) {
    case 'tree': drawTree(ctx, ox, oy); break;
    case 'berry_bush': drawBerryBush(ctx, ox, oy); break;
    case 'mushroom': drawMushroom(ctx, ox, oy); break;
    case 'rock': drawRock(ctx, ox, oy); break;
    case 'iron_ore_vein': drawOre(ctx, ox, oy, 0xcc7744); break;
    case 'copper_ore_vein': drawOre(ctx, ox, oy, 0xcc8833); break;
    case 'tin_ore_vein': drawOre(ctx, ox, oy, 0xaaaacc); break;
    case 'gold_ore_vein': drawOre(ctx, ox, oy, 0xddcc22); break;
    case 'coal_seam': drawCoal(ctx, ox, oy); break;
    case 'clay_deposit': drawClay(ctx, ox, oy); break;
    case 'fishing_spot': drawFishing(ctx, ox, oy); break;
    case 'obsidian_vein': drawObsidian(ctx, ox, oy); break;
    case 'water_spring': drawSpring(ctx, ox, oy); break;
    case 'flint_deposit': drawFlint(ctx, ox, oy); break;
    case 'grass': drawGrassResource(ctx, ox, oy); break;
  }
}

function drawTree(ctx: Ctx, ox: number, oy: number) {
  // Shadow
  rect(ctx, ox + 6, oy + 14, 5, 2, 0x000000, 0.2);
  // Trunk
  rect(ctx, ox + 7, oy + 8, 3, 7, 0x5a3a1a);
  px(ctx, ox + 8, oy + 9, 0x4a2a0a); // bark detail
  // Foliage - back layer (darker)
  tri(ctx, ox + 8, oy + 1, ox + 2, oy + 9, ox + 14, oy + 9, 0x1a5a1a);
  // Foliage - front layer (lighter)
  tri(ctx, ox + 8, oy + 3, ox + 4, oy + 9, ox + 12, oy + 9, 0x2a7a2a);
  // Highlight dots
  px(ctx, ox + 6, oy + 4, 0x3a8a3a);
  px(ctx, ox + 9, oy + 5, 0x3a8a3a);
}

function drawBerryBush(ctx: Ctx, ox: number, oy: number) {
  // Bush body
  circle(ctx, ox + 7, oy + 9, 5, 0x2a6a2a);
  // Highlight
  circle(ctx, ox + 6, oy + 7, 3, 0x3a7a3a, 0.7);
  // Berries
  px(ctx, ox + 5, oy + 8, 0xcc3366);
  px(ctx, ox + 9, oy + 7, 0xcc3366);
  px(ctx, ox + 7, oy + 11, 0xcc3366);
  px(ctx, ox + 10, oy + 10, 0xee4488);
}

function drawMushroom(ctx: Ctx, ox: number, oy: number) {
  // Shadow
  rect(ctx, ox + 6, oy + 14, 5, 1, 0x000000, 0.15);
  // Stem
  rect(ctx, ox + 7, oy + 10, 2, 5, 0xddddcc);
  // Cap
  circle(ctx, ox + 7, oy + 9, 4, 0xcc6633);
  // Cap highlight
  px(ctx, ox + 6, oy + 7, 0xdd8855);
  // White spots
  px(ctx, ox + 6, oy + 9, 0xeeeedd);
  px(ctx, ox + 9, oy + 8, 0xeeeedd);
}

function drawRock(ctx: Ctx, ox: number, oy: number) {
  // Shadow
  rect(ctx, ox + 4, oy + 12, 9, 2, 0x000000, 0.15);
  // Body
  circle(ctx, ox + 7, oy + 9, 5, 0x888888);
  rect(ctx, ox + 3, oy + 8, 10, 5, 0x888888);
  // Light face (top-left)
  rect(ctx, ox + 4, oy + 7, 4, 3, 0x999999);
  // Dark face (bottom-right)
  rect(ctx, ox + 8, oy + 10, 4, 3, 0x666666);
  // Highlight
  px(ctx, ox + 5, oy + 7, 0xaaaaaa);
}

function drawOre(ctx: Ctx, ox: number, oy: number, oreColor: number) {
  // Rock base
  rect(ctx, ox + 3, oy + 6, 10, 8, 0x777788);
  rect(ctx, ox + 4, oy + 5, 8, 2, 0x777788);
  // Dark edge
  rect(ctx, ox + 3, oy + 12, 10, 2, 0x555566);
  // Ore pixels
  rect(ctx, ox + 5, oy + 7, 2, 2, oreColor);
  rect(ctx, ox + 9, oy + 9, 2, 2, oreColor);
  px(ctx, ox + 6, oy + 10, oreColor);
  // Highlight on ore
  px(ctx, ox + 5, oy + 7, colorShift(oreColor, 30));
}

function drawCoal(ctx: Ctx, ox: number, oy: number) {
  // Dark rock base
  rect(ctx, ox + 3, oy + 6, 10, 8, 0x444455);
  rect(ctx, ox + 4, oy + 5, 8, 2, 0x444455);
  // Coal veins
  rect(ctx, ox + 5, oy + 7, 2, 2, 0x222233);
  rect(ctx, ox + 9, oy + 9, 2, 2, 0x222233);
  px(ctx, ox + 7, oy + 11, 0x222233);
  // Shiny coal highlights
  px(ctx, ox + 5, oy + 7, 0x667788);
  px(ctx, ox + 10, oy + 9, 0x667788);
}

function drawObsidian(ctx: Ctx, ox: number, oy: number) {
  // Dark rock base
  rect(ctx, ox + 3, oy + 6, 10, 8, 0x221133);
  rect(ctx, ox + 4, oy + 5, 8, 2, 0x331144);
  // Glassy highlights
  px(ctx, ox + 5, oy + 7, 0x9966cc);
  px(ctx, ox + 8, oy + 8, 0x7744aa);
  px(ctx, ox + 10, oy + 10, 0xbb88ee);
  // Dark edge
  rect(ctx, ox + 3, oy + 12, 10, 2, 0x110022);
}

function drawClay(ctx: Ctx, ox: number, oy: number) {
  // Mound shape
  rect(ctx, ox + 3, oy + 10, 10, 4, 0xcc9966);
  rect(ctx, ox + 4, oy + 8, 8, 2, 0xcc9966);
  // Highlight
  rect(ctx, ox + 5, oy + 9, 4, 2, 0xddaa77);
  // Shadow
  rect(ctx, ox + 3, oy + 13, 10, 1, 0xaa7744);
}

function drawFishing(ctx: Ctx, ox: number, oy: number) {
  // Ripple rings
  circle(ctx, ox + 7, oy + 8, 6, 0x44aadd, 0.25);
  circle(ctx, ox + 7, oy + 8, 4, 0x55bbee, 0.3);
  circle(ctx, ox + 7, oy + 8, 2, 0x66ccff, 0.4);
  // Fish silhouette
  px(ctx, ox + 6, oy + 9, 0x224466, 0.6);
  px(ctx, ox + 7, oy + 9, 0x224466, 0.6);
  px(ctx, ox + 8, oy + 9, 0x224466, 0.5);
  px(ctx, ox + 9, oy + 10, 0x224466, 0.3); // tail
}

function drawSpring(ctx: Ctx, ox: number, oy: number) {
  // Glow
  circle(ctx, ox + 7, oy + 9, 6, 0xaaddff, 0.2);
  // Pool
  circle(ctx, ox + 7, oy + 9, 4, 0x66ccff, 0.8);
  // Lighter ring
  circle(ctx, ox + 7, oy + 9, 3, 0x88ddff, 0.6);
  // Center
  circle(ctx, ox + 7, oy + 9, 1, 0xaaeeff, 0.9);
  // Bubbles
  px(ctx, ox + 6, oy + 6, 0xffffff, 0.6);
  px(ctx, ox + 8, oy + 5, 0xffffff, 0.5);
}

function drawFlint(ctx: Ctx, ox: number, oy: number) {
  // Angular shape
  tri(ctx, ox + 4, oy + 6, ox + 12, oy + 8, ox + 7, oy + 14, 0xaaaaaa);
  tri(ctx, ox + 6, oy + 5, ox + 11, oy + 7, ox + 8, oy + 12, 0x999999);
  // Glassy highlight
  px(ctx, ox + 7, oy + 7, 0xcccccc);
  px(ctx, ox + 8, oy + 8, 0xbbbbbb);
  // Dark edge
  px(ctx, ox + 9, oy + 12, 0x666666);
}

function drawGrassResource(ctx: Ctx, ox: number, oy: number) {
  const greens = [0x66aa33, 0x77bb44, 0x558822, 0x88cc55];
  // 4 blades of varying height
  for (let i = 0; i < 4; i++) {
    const bx = ox + 4 + i * 2;
    const bh = 4 + (i % 3);
    const by = oy + 15 - bh;
    rect(ctx, bx, by, 1, bh, greens[i]);
    // Lighter tip
    px(ctx, bx, by, colorShift(greens[i], 20));
  }
}

// ─── Block Atlas ─────────────────────────────────────────────────────────────

const BLK_NAMES = [
  'wood_plank', 'stone_block', 'brick_block', 'log_block', 'thatch',
  'door', 'torch', 'fence', 'path', 'cobblestone',
];

const BLK_W = 16;
const BLK_H = 16;

function generateBlockAtlas(scene: Phaser.Scene) {
  const ct = scene.textures.createCanvas('atlas_blocks', BLK_NAMES.length * BLK_W, BLK_H)!;
  const ctx = ct.context;
  ctx.imageSmoothingEnabled = false;

  for (let i = 0; i < BLK_NAMES.length; i++) {
    const ox = i * BLK_W;
    drawBlock(ctx, ox, 0, BLK_NAMES[i]);
    ct.add(`blk_${BLK_NAMES[i]}`, 0, ox, 0, BLK_W, BLK_H);
  }

  // Torch glow texture (48×48 radial gradient)
  generateTorchGlow(scene);

  ct.refresh();
}

function drawBlock(ctx: Ctx, ox: number, oy: number, type: string) {
  const base = BLOCK_COLORS[type] ?? 0x888888;
  rect(ctx, ox, oy, BLK_W, BLK_H, base);

  switch (type) {
    case 'wood_plank': {
      const dark = colorShift(base, -20);
      const grain = colorShift(base, -10);
      // Horizontal plank lines
      for (let y of [5, 10]) {
        for (let x = 0; x < 16; x++) px(ctx, ox + x, oy + y, dark, 0.6);
      }
      // Grain streaks
      for (let i = 0; i < 3; i++) {
        const gx = 2 + i * 5;
        rect(ctx, ox + gx, oy + 1, 1, 4, grain, 0.4);
        rect(ctx, ox + gx + 1, oy + 7, 1, 3, grain, 0.4);
      }
      // Border
      rect(ctx, ox, oy, 16, 1, dark, 0.4);
      rect(ctx, ox, oy, 1, 16, dark, 0.4);
      break;
    }
    case 'stone_block': {
      const groove = colorShift(base, -25);
      const light = colorShift(base, 15);
      // Bevel - light top/left
      rect(ctx, ox, oy, 16, 1, light, 0.5);
      rect(ctx, ox, oy, 1, 16, light, 0.5);
      // Dark bottom/right
      rect(ctx, ox, oy + 15, 16, 1, groove, 0.5);
      rect(ctx, ox + 15, oy, 1, 16, groove, 0.5);
      // Subtle inner grid
      for (let x = 0; x < 16; x++) px(ctx, ox + x, oy + 8, groove, 0.3);
      for (let y = 0; y < 16; y++) px(ctx, ox + 8, oy + y, groove, 0.3);
      break;
    }
    case 'brick_block': {
      const mortar = colorShift(base, 30);
      // Brick rows
      for (let row = 0; row < 4; row++) {
        const y = row * 4;
        for (let x = 0; x < 16; x++) px(ctx, ox + x, oy + y, mortar, 0.6);
        // Vertical mortar - offset every other row
        const vx = row % 2 === 0 ? 8 : 0;
        for (let dy = 0; dy < 4; dy++) {
          px(ctx, ox + vx, oy + y + dy, mortar, 0.6);
          if (row % 2 === 0) px(ctx, ox, oy + y + dy, mortar, 0.6);
        }
      }
      break;
    }
    case 'log_block': {
      const dark = colorShift(base, -25);
      const light = colorShift(base, 15);
      const bark = colorShift(base, -15);
      // Bark ring
      circle(ctx, ox + 7, oy + 7, 7, bark);
      // Inner wood
      circle(ctx, ox + 7, oy + 7, 5, base);
      // Growth rings
      circle(ctx, ox + 7, oy + 7, 4, light, 0.3);
      circle(ctx, ox + 7, oy + 7, 2, dark, 0.3);
      // Center dot
      px(ctx, ox + 7, oy + 7, dark);
      break;
    }
    case 'thatch': {
      const dark = colorShift(base, -15);
      const light = colorShift(base, 15);
      // Cross-hatch pattern
      for (let i = 0; i < 8; i++) {
        line(ctx, ox + i * 2, oy, ox + i * 2 + 8, oy + 15, dark, 0.4);
        line(ctx, ox + 15 - i * 2, oy, ox + 15 - i * 2 - 8, oy + 15, light, 0.3);
      }
      break;
    }
    case 'door': {
      const dark = colorShift(base, -20);
      const frame = colorShift(base, -30);
      // Frame
      rect(ctx, ox, oy, 1, 16, frame);
      rect(ctx, ox + 15, oy, 1, 16, frame);
      rect(ctx, ox, oy, 16, 1, frame);
      // Vertical plank lines
      for (let x of [5, 10]) {
        for (let y = 1; y < 16; y++) px(ctx, ox + x, oy + y, dark, 0.5);
      }
      // Handle
      px(ctx, ox + 12, oy + 8, 0xccaa44);
      px(ctx, ox + 12, oy + 9, 0xccaa44);
      break;
    }
    case 'torch': {
      ctx.clearRect(ox, oy, BLK_W, BLK_H);
      // Base
      rect(ctx, ox + 6, oy + 12, 4, 4, 0x666666);
      // Stick
      rect(ctx, ox + 7, oy + 5, 2, 7, 0x7a5030);
      // Flame
      px(ctx, ox + 7, oy + 3, 0xff6600);
      px(ctx, ox + 8, oy + 3, 0xff6600);
      px(ctx, ox + 7, oy + 4, 0xffaa00);
      px(ctx, ox + 8, oy + 4, 0xffaa00);
      px(ctx, ox + 7, oy + 2, 0xffcc44);
      px(ctx, ox + 8, oy + 2, 0xffcc44);
      px(ctx, ox + 8, oy + 1, 0xffdd66, 0.6);
      break;
    }
    case 'fence': {
      ctx.clearRect(ox, oy, BLK_W, BLK_H);
      const wood = 0xa08050;
      // Posts
      rect(ctx, ox + 1, oy + 2, 2, 12, wood);
      rect(ctx, ox + 13, oy + 2, 2, 12, wood);
      // Rails
      rect(ctx, ox + 1, oy + 5, 14, 1, wood);
      rect(ctx, ox + 1, oy + 10, 14, 1, wood);
      // Post tops
      rect(ctx, ox + 1, oy + 2, 2, 1, colorShift(wood, 15));
      rect(ctx, ox + 13, oy + 2, 2, 1, colorShift(wood, 15));
      break;
    }
    case 'path': {
      const dark = colorShift(base, -10);
      const light = colorShift(base, 10);
      // Worn earth
      for (let i = 0; i < 8; i++) {
        const gx = Math.floor(prand(i, 0, 3000) * 14) + 1;
        const gy = Math.floor(prand(i, 0, 3100) * 14) + 1;
        px(ctx, ox + gx, oy + gy, prand(i, 0, 3200) > 0.5 ? dark : light);
      }
      // Edge darkening
      for (let x = 0; x < 16; x++) {
        px(ctx, ox + x, oy, dark, 0.3);
        px(ctx, ox + x, oy + 15, dark, 0.3);
      }
      break;
    }
    case 'cobblestone': {
      const dark = colorShift(base, -20);
      const light = colorShift(base, 15);
      // Individual cobbles with gaps
      const cobbles = [
        [1, 1, 3, 3], [5, 0, 4, 3], [10, 1, 3, 2], [13, 0, 2, 3],
        [0, 5, 3, 3], [4, 4, 4, 4], [9, 4, 3, 3], [13, 4, 3, 3],
        [1, 9, 4, 3], [6, 9, 3, 3], [10, 8, 3, 4], [14, 9, 2, 3],
        [0, 13, 3, 3], [4, 13, 4, 2], [9, 13, 3, 2], [13, 13, 3, 3],
      ];
      // Fill gaps dark
      rect(ctx, ox, oy, 16, 16, dark);
      for (const [cx, cy, cw, ch] of cobbles) {
        rect(ctx, ox + cx, oy + cy, cw, ch, base);
        // Top-left highlight
        px(ctx, ox + cx, oy + cy, light, 0.5);
      }
      break;
    }
  }
}

function generateTorchGlow(scene: Phaser.Scene) {
  const size = 48;
  const ct = scene.textures.createCanvas('torch_glow', size, size)!;
  const ctx = ct.context;
  const cx = size / 2, cy = size / 2;
  const grad = ctx.createRadialGradient(cx, cy, 0, cx, cy, size / 2);
  grad.addColorStop(0, 'rgba(255,200,68,0.25)');
  grad.addColorStop(0.5, 'rgba(255,160,40,0.1)');
  grad.addColorStop(1, 'rgba(255,120,0,0)');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, size, size);
  ct.refresh();
}

// ─── Agent Atlas ─────────────────────────────────────────────────────────────

const AGENT_TYPES = ['human', 'deer', 'rabbit', 'wolf', 'bandit', 'trader'];
const AGENT_DIRS = ['down', 'up', 'right']; // left = flipX of right
const AGENT_W = 16;
const AGENT_H = 24;
const AGENT_ATLAS_W = AGENT_TYPES.length * AGENT_DIRS.length * AGENT_W; // 288
const AGENT_ATLAS_H = AGENT_H; // 24

function generateAgentAtlas(scene: Phaser.Scene) {
  const ct = scene.textures.createCanvas('atlas_agents', AGENT_ATLAS_W, AGENT_ATLAS_H)!;
  const ctx = ct.context;
  ctx.imageSmoothingEnabled = false;

  let col = 0;
  for (const type of AGENT_TYPES) {
    for (const dir of AGENT_DIRS) {
      const ox = col * AGENT_W;
      drawAgent(ctx, ox, 0, type, dir);
      ct.add(`${type}_${dir}`, 0, ox, 0, AGENT_W, AGENT_H);
      col++;
    }
  }
  ct.refresh();
}

function drawAgent(ctx: Ctx, ox: number, oy: number, type: string, dir: string) {
  ctx.clearRect(ox, oy, AGENT_W, AGENT_H);
  switch (type) {
    case 'human': drawHuman(ctx, ox, oy, dir); break;
    case 'deer': drawDeer(ctx, ox, oy, dir); break;
    case 'rabbit': drawRabbit(ctx, ox, oy, dir); break;
    case 'wolf': drawWolf(ctx, ox, oy, dir); break;
    case 'bandit': drawBandit(ctx, ox, oy, dir); break;
    case 'trader': drawTrader(ctx, ox, oy, dir); break;
  }
}

// Human: neutral grey body for faction tinting
const SKIN = 0xe8b878;
const HAIR = 0x553322;
const BODY_GREY = 0xbbbbbb; // will be tinted
const BODY_DARK = 0x999999;
const SHOE = 0x664422;

function drawHuman(ctx: Ctx, ox: number, oy: number, dir: string) {
  // Shadow
  rect(ctx, ox + 5, oy + 21, 6, 2, 0x000000, 0.2);

  if (dir === 'down') {
    // Legs
    rect(ctx, ox + 5, oy + 16, 2, 4, BODY_DARK);
    rect(ctx, ox + 9, oy + 16, 2, 4, BODY_DARK);
    // Shoes
    rect(ctx, ox + 5, oy + 19, 2, 2, SHOE);
    rect(ctx, ox + 9, oy + 19, 2, 2, SHOE);
    // Body
    rect(ctx, ox + 4, oy + 9, 8, 7, BODY_GREY);
    // Arms
    rect(ctx, ox + 2, oy + 10, 2, 5, BODY_GREY);
    rect(ctx, ox + 12, oy + 10, 2, 5, BODY_GREY);
    // Hands
    px(ctx, ox + 2, oy + 15, SKIN);
    px(ctx, ox + 3, oy + 15, SKIN);
    px(ctx, ox + 12, oy + 15, SKIN);
    px(ctx, ox + 13, oy + 15, SKIN);
    // Neck
    rect(ctx, ox + 6, oy + 7, 4, 2, SKIN);
    // Head
    rect(ctx, ox + 5, oy + 2, 6, 6, SKIN);
    // Hair
    rect(ctx, ox + 5, oy + 1, 6, 2, HAIR);
    px(ctx, ox + 5, oy + 3, HAIR);
    px(ctx, ox + 10, oy + 3, HAIR);
    // Eyes
    px(ctx, ox + 6, oy + 4, 0x222222);
    px(ctx, ox + 9, oy + 4, 0x222222);
    // Mouth
    px(ctx, ox + 7, oy + 6, 0xcc8866);
    px(ctx, ox + 8, oy + 6, 0xcc8866);
  } else if (dir === 'up') {
    // Legs
    rect(ctx, ox + 5, oy + 16, 2, 4, BODY_DARK);
    rect(ctx, ox + 9, oy + 16, 2, 4, BODY_DARK);
    rect(ctx, ox + 5, oy + 19, 2, 2, SHOE);
    rect(ctx, ox + 9, oy + 19, 2, 2, SHOE);
    // Body
    rect(ctx, ox + 4, oy + 9, 8, 7, BODY_GREY);
    // Arms
    rect(ctx, ox + 2, oy + 10, 2, 5, BODY_GREY);
    rect(ctx, ox + 12, oy + 10, 2, 5, BODY_GREY);
    // Head (back)
    rect(ctx, ox + 5, oy + 2, 6, 6, SKIN);
    // Hair (covers more of head from back)
    rect(ctx, ox + 5, oy + 1, 6, 4, HAIR);
    px(ctx, ox + 5, oy + 5, HAIR);
    px(ctx, ox + 10, oy + 5, HAIR);
  } else { // right
    // Legs
    rect(ctx, ox + 6, oy + 16, 2, 4, BODY_DARK);
    rect(ctx, ox + 8, oy + 16, 2, 4, BODY_DARK);
    rect(ctx, ox + 6, oy + 19, 2, 2, SHOE);
    rect(ctx, ox + 8, oy + 19, 2, 2, SHOE);
    // Body (narrower from side)
    rect(ctx, ox + 5, oy + 9, 5, 7, BODY_GREY);
    // Arm
    rect(ctx, ox + 4, oy + 10, 2, 5, BODY_GREY);
    px(ctx, ox + 4, oy + 15, SKIN);
    px(ctx, ox + 5, oy + 15, SKIN);
    // Head (profile)
    rect(ctx, ox + 5, oy + 2, 5, 6, SKIN);
    // Hair
    rect(ctx, ox + 5, oy + 1, 5, 2, HAIR);
    px(ctx, ox + 5, oy + 3, HAIR);
    // Eye
    px(ctx, ox + 9, oy + 4, 0x222222);
    // Ear
    px(ctx, ox + 5, oy + 4, SKIN);
  }
}

function drawDeer(ctx: Ctx, ox: number, oy: number, dir: string) {
  const body = 0x996633;
  const belly = 0xccaa77;
  const leg = 0x774422;

  // Shadow
  rect(ctx, ox + 3, oy + 21, 10, 2, 0x000000, 0.15);

  if (dir === 'down') {
    // Legs
    rect(ctx, ox + 4, oy + 17, 1, 5, leg);
    rect(ctx, ox + 6, oy + 17, 1, 5, leg);
    rect(ctx, ox + 9, oy + 17, 1, 5, leg);
    rect(ctx, ox + 11, oy + 17, 1, 5, leg);
    // Body
    rect(ctx, ox + 3, oy + 11, 10, 6, body);
    // Belly
    rect(ctx, ox + 4, oy + 14, 8, 3, belly, 0.7);
    // Head
    rect(ctx, ox + 5, oy + 6, 6, 5, body);
    // Snout
    rect(ctx, ox + 6, oy + 9, 4, 2, belly);
    // Eyes
    px(ctx, ox + 6, oy + 7, 0x222222);
    px(ctx, ox + 10, oy + 7, 0x222222);
    // Antlers
    px(ctx, ox + 5, oy + 5, body);
    px(ctx, ox + 4, oy + 4, body);
    px(ctx, ox + 3, oy + 3, body);
    px(ctx, ox + 10, oy + 5, body);
    px(ctx, ox + 11, oy + 4, body);
    px(ctx, ox + 12, oy + 3, body);
    // Tail
    px(ctx, ox + 8, oy + 10, 0xeeddcc);
  } else if (dir === 'up') {
    rect(ctx, ox + 4, oy + 17, 1, 5, leg);
    rect(ctx, ox + 6, oy + 17, 1, 5, leg);
    rect(ctx, ox + 9, oy + 17, 1, 5, leg);
    rect(ctx, ox + 11, oy + 17, 1, 5, leg);
    rect(ctx, ox + 3, oy + 11, 10, 6, body);
    rect(ctx, ox + 5, oy + 6, 6, 5, body);
    // Antlers from back
    px(ctx, ox + 5, oy + 5, body);
    px(ctx, ox + 4, oy + 4, body);
    px(ctx, ox + 10, oy + 5, body);
    px(ctx, ox + 11, oy + 4, body);
    // Tail (visible from back)
    rect(ctx, ox + 7, oy + 10, 2, 2, 0xeeddcc);
  } else { // right
    // Legs
    rect(ctx, ox + 4, oy + 17, 1, 5, leg);
    rect(ctx, ox + 6, oy + 17, 1, 5, leg);
    rect(ctx, ox + 10, oy + 17, 1, 5, leg);
    rect(ctx, ox + 12, oy + 17, 1, 5, leg);
    // Body (side view — longer)
    rect(ctx, ox + 3, oy + 12, 11, 5, body);
    // Belly
    rect(ctx, ox + 4, oy + 15, 9, 2, belly, 0.7);
    // Neck
    rect(ctx, ox + 11, oy + 8, 3, 5, body);
    // Head
    rect(ctx, ox + 12, oy + 6, 3, 4, body);
    // Snout
    px(ctx, ox + 14, oy + 8, belly);
    px(ctx, ox + 15, oy + 8, belly);
    // Eye
    px(ctx, ox + 14, oy + 7, 0x222222);
    // Antler
    px(ctx, ox + 13, oy + 5, body);
    px(ctx, ox + 13, oy + 4, body);
    px(ctx, ox + 14, oy + 3, body);
    // Tail
    px(ctx, ox + 2, oy + 12, 0xeeddcc);
    px(ctx, ox + 1, oy + 11, 0xeeddcc);
  }
}

function drawRabbit(ctx: Ctx, ox: number, oy: number, dir: string) {
  const body = 0xccaa77;
  const light = 0xddbb88;

  // Shadow
  rect(ctx, ox + 5, oy + 20, 6, 2, 0x000000, 0.12);

  if (dir === 'down') {
    // Body (round)
    rect(ctx, ox + 5, oy + 14, 6, 5, body);
    rect(ctx, ox + 6, oy + 13, 4, 7, body);
    // Head
    rect(ctx, ox + 5, oy + 10, 6, 4, body);
    // Ears
    rect(ctx, ox + 5, oy + 5, 2, 5, body);
    rect(ctx, ox + 9, oy + 5, 2, 5, body);
    px(ctx, ox + 6, oy + 6, 0xddaaaa, 0.7); // inner ear
    px(ctx, ox + 9, oy + 6, 0xddaaaa, 0.7);
    // Eyes
    px(ctx, ox + 6, oy + 11, 0x222222);
    px(ctx, ox + 9, oy + 11, 0x222222);
    // Nose
    px(ctx, ox + 7, oy + 12, 0xdd8888);
    // Feet
    rect(ctx, ox + 5, oy + 18, 2, 2, light);
    rect(ctx, ox + 9, oy + 18, 2, 2, light);
    // Tail
    px(ctx, ox + 8, oy + 19, 0xeeddcc);
  } else if (dir === 'up') {
    rect(ctx, ox + 5, oy + 14, 6, 5, body);
    rect(ctx, ox + 6, oy + 13, 4, 7, body);
    rect(ctx, ox + 5, oy + 10, 6, 4, body);
    rect(ctx, ox + 5, oy + 5, 2, 5, body);
    rect(ctx, ox + 9, oy + 5, 2, 5, body);
    rect(ctx, ox + 5, oy + 18, 2, 2, light);
    rect(ctx, ox + 9, oy + 18, 2, 2, light);
    // Cotton tail (visible from back)
    rect(ctx, ox + 7, oy + 18, 2, 2, 0xeeeedd);
  } else { // right
    // Body
    rect(ctx, ox + 5, oy + 14, 5, 4, body);
    rect(ctx, ox + 6, oy + 13, 4, 6, body);
    // Head
    rect(ctx, ox + 7, oy + 10, 4, 4, body);
    // Ear
    rect(ctx, ox + 9, oy + 5, 2, 5, body);
    px(ctx, ox + 9, oy + 6, 0xddaaaa, 0.7);
    // Eye
    px(ctx, ox + 10, oy + 11, 0x222222);
    // Nose
    px(ctx, ox + 11, oy + 12, 0xdd8888);
    // Feet
    rect(ctx, ox + 5, oy + 18, 2, 2, light);
    rect(ctx, ox + 8, oy + 18, 2, 2, light);
    // Tail
    px(ctx, ox + 4, oy + 15, 0xeeeedd);
  }
}

function drawWolf(ctx: Ctx, ox: number, oy: number, dir: string) {
  const body = 0x555566;
  const belly = 0x777788;
  const leg = 0x444455;

  // Shadow
  rect(ctx, ox + 3, oy + 21, 10, 2, 0x000000, 0.15);

  if (dir === 'down') {
    // Legs
    rect(ctx, ox + 3, oy + 17, 2, 5, leg);
    rect(ctx, ox + 6, oy + 17, 2, 5, leg);
    rect(ctx, ox + 8, oy + 17, 2, 5, leg);
    rect(ctx, ox + 11, oy + 17, 2, 5, leg);
    // Body
    rect(ctx, ox + 2, oy + 11, 12, 6, body);
    // Head
    rect(ctx, ox + 4, oy + 6, 8, 5, body);
    // Ears (pointed)
    px(ctx, ox + 4, oy + 5, body);
    px(ctx, ox + 4, oy + 4, body);
    px(ctx, ox + 11, oy + 5, body);
    px(ctx, ox + 11, oy + 4, body);
    // Eyes (red)
    px(ctx, ox + 6, oy + 7, 0xcc2222);
    px(ctx, ox + 10, oy + 7, 0xcc2222);
    // Snout
    rect(ctx, ox + 6, oy + 9, 4, 2, belly);
    // Fangs
    px(ctx, ox + 6, oy + 10, 0xeeeeee);
    px(ctx, ox + 9, oy + 10, 0xeeeeee);
    // Belly
    rect(ctx, ox + 5, oy + 14, 6, 3, belly, 0.6);
  } else if (dir === 'up') {
    rect(ctx, ox + 3, oy + 17, 2, 5, leg);
    rect(ctx, ox + 6, oy + 17, 2, 5, leg);
    rect(ctx, ox + 8, oy + 17, 2, 5, leg);
    rect(ctx, ox + 11, oy + 17, 2, 5, leg);
    rect(ctx, ox + 2, oy + 11, 12, 6, body);
    rect(ctx, ox + 4, oy + 6, 8, 5, body);
    px(ctx, ox + 4, oy + 5, body);
    px(ctx, ox + 4, oy + 4, body);
    px(ctx, ox + 11, oy + 5, body);
    px(ctx, ox + 11, oy + 4, body);
    // Bushy tail
    rect(ctx, ox + 6, oy + 10, 4, 2, body);
    px(ctx, ox + 7, oy + 9, body);
  } else { // right
    // Legs
    rect(ctx, ox + 3, oy + 17, 2, 5, leg);
    rect(ctx, ox + 5, oy + 17, 2, 5, leg);
    rect(ctx, ox + 9, oy + 17, 2, 5, leg);
    rect(ctx, ox + 11, oy + 17, 2, 5, leg);
    // Body
    rect(ctx, ox + 2, oy + 12, 12, 5, body);
    // Neck
    rect(ctx, ox + 11, oy + 8, 3, 5, body);
    // Head
    rect(ctx, ox + 11, oy + 6, 4, 5, body);
    // Ear
    px(ctx, ox + 13, oy + 5, body);
    px(ctx, ox + 13, oy + 4, body);
    // Eye
    px(ctx, ox + 14, oy + 7, 0xcc2222);
    // Snout
    px(ctx, ox + 15, oy + 9, belly);
    // Fang
    px(ctx, ox + 15, oy + 10, 0xeeeeee);
    // Belly
    rect(ctx, ox + 4, oy + 15, 8, 2, belly, 0.5);
    // Bushy tail
    rect(ctx, ox + 0, oy + 11, 3, 2, body);
    px(ctx, ox + 0, oy + 10, body);
  }
}

function drawBandit(ctx: Ctx, ox: number, oy: number, dir: string) {
  const hood = 0x332222;
  const cloth = 0x443333;
  const belt = 0x665544;

  // Shadow
  rect(ctx, ox + 5, oy + 21, 6, 2, 0x000000, 0.2);

  if (dir === 'down') {
    // Legs
    rect(ctx, ox + 5, oy + 16, 2, 4, cloth);
    rect(ctx, ox + 9, oy + 16, 2, 4, cloth);
    rect(ctx, ox + 5, oy + 19, 2, 2, 0x332211);
    rect(ctx, ox + 9, oy + 19, 2, 2, 0x332211);
    // Body
    rect(ctx, ox + 4, oy + 9, 8, 7, cloth);
    // Belt
    rect(ctx, ox + 4, oy + 14, 8, 1, belt);
    // Arms
    rect(ctx, ox + 2, oy + 10, 2, 5, cloth);
    rect(ctx, ox + 12, oy + 10, 2, 5, cloth);
    // Head with hood
    rect(ctx, ox + 5, oy + 2, 6, 7, hood);
    // Face opening
    rect(ctx, ox + 6, oy + 4, 4, 4, SKIN);
    // Red bandana
    rect(ctx, ox + 5, oy + 3, 6, 1, 0xcc3333);
    // Eyes (menacing)
    px(ctx, ox + 7, oy + 5, 0x222222);
    px(ctx, ox + 9, oy + 5, 0x222222);
    // Dagger at side
    rect(ctx, ox + 13, oy + 12, 1, 4, 0xaaaaaa);
    px(ctx, ox + 13, oy + 11, 0x888866); // hilt
  } else if (dir === 'up') {
    rect(ctx, ox + 5, oy + 16, 2, 4, cloth);
    rect(ctx, ox + 9, oy + 16, 2, 4, cloth);
    rect(ctx, ox + 5, oy + 19, 2, 2, 0x332211);
    rect(ctx, ox + 9, oy + 19, 2, 2, 0x332211);
    rect(ctx, ox + 4, oy + 9, 8, 7, cloth);
    rect(ctx, ox + 4, oy + 14, 8, 1, belt);
    rect(ctx, ox + 2, oy + 10, 2, 5, cloth);
    rect(ctx, ox + 12, oy + 10, 2, 5, cloth);
    rect(ctx, ox + 5, oy + 2, 6, 7, hood);
    // Dagger
    rect(ctx, ox + 13, oy + 12, 1, 4, 0xaaaaaa);
  } else { // right
    rect(ctx, ox + 6, oy + 16, 2, 4, cloth);
    rect(ctx, ox + 8, oy + 16, 2, 4, cloth);
    rect(ctx, ox + 6, oy + 19, 2, 2, 0x332211);
    rect(ctx, ox + 8, oy + 19, 2, 2, 0x332211);
    rect(ctx, ox + 5, oy + 9, 5, 7, cloth);
    rect(ctx, ox + 5, oy + 14, 5, 1, belt);
    rect(ctx, ox + 4, oy + 10, 2, 5, cloth);
    // Head with hood
    rect(ctx, ox + 5, oy + 2, 5, 7, hood);
    // Face
    rect(ctx, ox + 8, oy + 4, 2, 4, SKIN);
    // Bandana
    rect(ctx, ox + 5, oy + 3, 5, 1, 0xcc3333);
    // Eye
    px(ctx, ox + 9, oy + 5, 0x222222);
    // Dagger held forward
    rect(ctx, ox + 11, oy + 13, 1, 3, 0xaaaaaa);
    px(ctx, ox + 11, oy + 12, 0x888866);
  }
}

function drawTrader(ctx: Ctx, ox: number, oy: number, dir: string) {
  const cloth = 0x3388dd;
  const clothDark = 0x2266aa;
  const pack = 0x886633;

  // Shadow
  rect(ctx, ox + 5, oy + 21, 6, 2, 0x000000, 0.2);

  if (dir === 'down') {
    // Legs
    rect(ctx, ox + 5, oy + 16, 2, 4, clothDark);
    rect(ctx, ox + 9, oy + 16, 2, 4, clothDark);
    rect(ctx, ox + 5, oy + 19, 2, 2, 0x664433);
    rect(ctx, ox + 9, oy + 19, 2, 2, 0x664433);
    // Backpack (behind body)
    rect(ctx, ox + 3, oy + 5, 4, 10, pack);
    rect(ctx, ox + 3, oy + 5, 4, 1, colorShift(pack, 15));
    // Body
    rect(ctx, ox + 4, oy + 9, 8, 7, cloth);
    // Arms
    rect(ctx, ox + 2, oy + 10, 2, 5, cloth);
    rect(ctx, ox + 12, oy + 10, 2, 5, cloth);
    px(ctx, ox + 2, oy + 15, SKIN);
    px(ctx, ox + 12, oy + 15, SKIN);
    // Head
    rect(ctx, ox + 5, oy + 3, 6, 6, SKIN);
    // Hat (wide brim)
    rect(ctx, ox + 3, oy + 2, 10, 2, 0x664433);
    rect(ctx, ox + 5, oy + 0, 6, 2, 0x664433);
    // Eyes (friendly)
    px(ctx, ox + 6, oy + 5, 0x222222);
    px(ctx, ox + 9, oy + 5, 0x222222);
    // Smile
    px(ctx, ox + 7, oy + 7, 0xcc8866);
    px(ctx, ox + 8, oy + 7, 0xcc8866);
  } else if (dir === 'up') {
    rect(ctx, ox + 5, oy + 16, 2, 4, clothDark);
    rect(ctx, ox + 9, oy + 16, 2, 4, clothDark);
    rect(ctx, ox + 5, oy + 19, 2, 2, 0x664433);
    rect(ctx, ox + 9, oy + 19, 2, 2, 0x664433);
    // Backpack (visible from back)
    rect(ctx, ox + 4, oy + 4, 8, 12, pack);
    rect(ctx, ox + 5, oy + 5, 6, 1, colorShift(pack, 20)); // buckle
    rect(ctx, ox + 5, oy + 10, 6, 1, colorShift(pack, 20));
    // Arms (side of pack)
    rect(ctx, ox + 2, oy + 10, 2, 5, cloth);
    rect(ctx, ox + 12, oy + 10, 2, 5, cloth);
    // Head
    rect(ctx, ox + 5, oy + 3, 6, 5, SKIN);
    // Hat
    rect(ctx, ox + 3, oy + 2, 10, 2, 0x664433);
    rect(ctx, ox + 5, oy + 0, 6, 2, 0x664433);
  } else { // right
    rect(ctx, ox + 6, oy + 16, 2, 4, clothDark);
    rect(ctx, ox + 8, oy + 16, 2, 4, clothDark);
    rect(ctx, ox + 6, oy + 19, 2, 2, 0x664433);
    rect(ctx, ox + 8, oy + 19, 2, 2, 0x664433);
    // Backpack (on back)
    rect(ctx, ox + 3, oy + 4, 4, 11, pack);
    rect(ctx, ox + 3, oy + 4, 4, 1, colorShift(pack, 15));
    // Body
    rect(ctx, ox + 5, oy + 9, 5, 7, cloth);
    // Arm
    rect(ctx, ox + 10, oy + 10, 2, 5, cloth);
    px(ctx, ox + 10, oy + 15, SKIN);
    // Head
    rect(ctx, ox + 6, oy + 3, 4, 5, SKIN);
    // Hat
    rect(ctx, ox + 4, oy + 2, 8, 2, 0x664433);
    rect(ctx, ox + 6, oy + 0, 4, 2, 0x664433);
    // Eye
    px(ctx, ox + 9, oy + 5, 0x222222);
    // Ear
    px(ctx, ox + 6, oy + 5, SKIN);
  }
}

// ─── Building Atlas ──────────────────────────────────────────────────────────

const BLD_TYPES = [
  'Campfire', 'Shelter', 'Wooden House', 'Stone House', 'Furnace',
  'Forge', 'Bloomery', 'Crafting Table', 'Farm Plot', 'Well',
  'Watchtower', 'Wall', 'Gate', 'Storage Chest', 'Quarry',
  'Mine Entrance', 'Bed',
];

const BLD_W = 16;
const BLD_H = 24;
const BLD_ATLAS_W = BLD_TYPES.length * BLD_W;
const BLD_ATLAS_H = BLD_H;

function generateBuildingAtlas(scene: Phaser.Scene) {
  const ct = scene.textures.createCanvas('atlas_buildings', BLD_ATLAS_W, BLD_ATLAS_H)!;
  const ctx = ct.context;
  ctx.imageSmoothingEnabled = false;

  for (let i = 0; i < BLD_TYPES.length; i++) {
    const ox = i * BLD_W;
    drawBuilding(ctx, ox, 0, BLD_TYPES[i]);
    const key = BLD_TYPES[i].toLowerCase().replace(/ /g, '_');
    ct.add(`bld_${key}`, 0, ox, 0, BLD_W, BLD_H);
  }
  ct.refresh();
}

function drawBuilding(ctx: Ctx, ox: number, oy: number, type: string) {
  ctx.clearRect(ox, oy, BLD_W, BLD_H);
  const base = BUILDING_COLORS[type] ?? 0x888888;

  switch (type) {
    case 'Campfire': {
      // Stone ring
      const stones = [[5,16],[7,17],[9,17],[11,16],[11,14],[9,13],[7,13],[5,14]];
      for (const [sx, sy] of stones) {
        rect(ctx, ox + sx, oy + sy, 2, 2, 0x888888);
      }
      // Fire
      px(ctx, ox + 7, oy + 14, 0xff6600);
      px(ctx, ox + 8, oy + 14, 0xff6600);
      px(ctx, ox + 7, oy + 13, 0xffaa00);
      px(ctx, ox + 8, oy + 13, 0xffaa00);
      px(ctx, ox + 7, oy + 12, 0xffcc44);
      px(ctx, ox + 8, oy + 12, 0xffcc44);
      px(ctx, ox + 8, oy + 11, 0xffdd66, 0.7);
      px(ctx, ox + 7, oy + 15, 0xcc4400);
      // Smoke
      px(ctx, ox + 8, oy + 10, 0x888888, 0.3);
      px(ctx, ox + 7, oy + 9, 0x888888, 0.2);
      break;
    }
    case 'Shelter': {
      // A-frame lean-to
      const wood = 0xaa8844;
      // Support beams
      line(ctx, ox + 2, oy + 20, ox + 8, oy + 8, wood);
      line(ctx, ox + 14, oy + 20, ox + 8, oy + 8, wood);
      // Thatch covering
      for (let y = 9; y <= 19; y++) {
        const w = Math.floor((y - 8) * 0.6);
        for (let x = 8 - w; x <= 8 + w; x++) {
          if (x >= 2 && x <= 14) {
            px(ctx, ox + x, oy + y, 0xc8b060, 0.8);
          }
        }
      }
      // Opening on front
      rect(ctx, ox + 6, oy + 16, 4, 4, 0x332211, 0.6);
      break;
    }
    case 'Wooden House': {
      const wood = 0xcc9944;
      const roof = colorShift(wood, -30);
      // Shadow
      rect(ctx, ox + 2, oy + 19, 13, 3, 0x000000, 0.15);
      // Walls
      rect(ctx, ox + 2, oy + 12, 12, 9, wood);
      // Wood grain
      for (let y = 13; y < 21; y += 3) {
        for (let x = 3; x < 13; x++) px(ctx, ox + x, oy + y, colorShift(wood, -10), 0.4);
      }
      // Roof
      tri(ctx, ox + 8, oy + 5, ox + 0, oy + 12, ox + 16, oy + 12, roof);
      // Roof highlight
      line(ctx, ox + 8, oy + 5, ox + 1, oy + 12, colorShift(roof, 15), 0.5);
      // Window
      rect(ctx, ox + 4, oy + 14, 3, 3, 0x445566);
      px(ctx, ox + 5, oy + 14, 0x445566);
      px(ctx, ox + 5, oy + 15, 0x6688aa);
      // Door
      rect(ctx, ox + 9, oy + 15, 3, 6, 0x885522);
      px(ctx, ox + 11, oy + 18, 0xccaa44); // knob
      break;
    }
    case 'Stone House': {
      const stone = 0x999988;
      const roof = 0x665555;
      // Shadow
      rect(ctx, ox + 2, oy + 19, 13, 3, 0x000000, 0.15);
      // Walls
      rect(ctx, ox + 2, oy + 12, 12, 9, stone);
      // Mortar lines
      for (let y = 14; y < 21; y += 3) {
        for (let x = 2; x < 14; x++) px(ctx, ox + x, oy + y, colorShift(stone, -15), 0.5);
      }
      for (let y = 12; y < 21; y += 3) {
        px(ctx, ox + 8, oy + y, colorShift(stone, -15), 0.5);
        px(ctx, ox + 8, oy + y + 1, colorShift(stone, -15), 0.5);
      }
      // Roof
      tri(ctx, ox + 8, oy + 5, ox + 0, oy + 12, ox + 16, oy + 12, roof);
      // Window
      rect(ctx, ox + 4, oy + 14, 3, 3, 0x445566);
      px(ctx, ox + 5, oy + 15, 0x6688aa);
      // Cross pane
      for (let x = 4; x < 7; x++) px(ctx, ox + x, oy + 15, stone, 0.7);
      px(ctx, ox + 5, oy + 14, stone, 0.7);
      px(ctx, ox + 5, oy + 16, stone, 0.7);
      // Door
      rect(ctx, ox + 9, oy + 15, 3, 6, 0x7a5030);
      px(ctx, ox + 11, oy + 18, 0xccaa44);
      break;
    }
    case 'Furnace': {
      // Stone body
      rect(ctx, ox + 4, oy + 12, 8, 8, 0x888888);
      rect(ctx, ox + 5, oy + 10, 6, 2, 0x888888);
      // Chimney
      rect(ctx, ox + 6, oy + 8, 4, 3, 0x777777);
      // Opening (front)
      rect(ctx, ox + 5, oy + 15, 6, 4, 0x332211);
      // Fire inside
      px(ctx, ox + 6, oy + 16, 0xff6600);
      px(ctx, ox + 7, oy + 16, 0xffaa00);
      px(ctx, ox + 8, oy + 16, 0xff6600);
      px(ctx, ox + 7, oy + 15, 0xffcc44);
      break;
    }
    case 'Forge': {
      // Stone structure
      rect(ctx, ox + 2, oy + 10, 12, 10, 0x777777);
      // Chimney
      rect(ctx, ox + 10, oy + 5, 3, 6, 0x666666);
      // Smoke
      px(ctx, ox + 11, oy + 4, 0x888888, 0.3);
      px(ctx, ox + 11, oy + 3, 0x888888, 0.2);
      // Glow
      rect(ctx, ox + 3, oy + 14, 5, 4, 0xff4400, 0.3);
      // Anvil
      rect(ctx, ox + 3, oy + 17, 4, 2, 0x333333);
      rect(ctx, ox + 2, oy + 16, 6, 1, 0x444444);
      break;
    }
    case 'Bloomery': {
      // Tall clay tower
      rect(ctx, ox + 5, oy + 6, 6, 15, 0x997766);
      rect(ctx, ox + 6, oy + 4, 4, 3, 0x997766);
      // Opening glow
      rect(ctx, ox + 6, oy + 5, 4, 2, 0xff6600, 0.5);
      // Rough texture
      px(ctx, ox + 6, oy + 10, colorShift(0x997766, -15));
      px(ctx, ox + 9, oy + 13, colorShift(0x997766, -15));
      break;
    }
    case 'Crafting Table': {
      // Table surface
      rect(ctx, ox + 2, oy + 12, 12, 4, 0xaa7733);
      // Table top highlight
      rect(ctx, ox + 2, oy + 12, 12, 1, colorShift(0xaa7733, 15));
      // Legs
      rect(ctx, ox + 3, oy + 16, 2, 4, 0x885522);
      rect(ctx, ox + 11, oy + 16, 2, 4, 0x885522);
      // Tools on surface
      px(ctx, ox + 4, oy + 13, 0xaaaaaa); // hammer
      px(ctx, ox + 5, oy + 13, 0x888866);
      px(ctx, ox + 9, oy + 13, 0xaaaaaa); // saw
      break;
    }
    case 'Farm Plot': {
      // Wooden border
      rect(ctx, ox + 1, oy + 10, 14, 1, 0x885522);
      rect(ctx, ox + 1, oy + 21, 14, 1, 0x885522);
      rect(ctx, ox + 1, oy + 10, 1, 12, 0x885522);
      rect(ctx, ox + 14, oy + 10, 1, 12, 0x885522);
      // Tilled soil
      rect(ctx, ox + 2, oy + 11, 12, 10, 0x7a5a2a);
      // Furrows
      for (let y = 12; y < 21; y += 2) {
        for (let x = 2; x < 14; x++) px(ctx, ox + x, oy + y, 0x6a4a1a, 0.6);
      }
      // Seedlings
      px(ctx, ox + 5, oy + 13, 0x44882a);
      px(ctx, ox + 9, oy + 15, 0x44882a);
      px(ctx, ox + 7, oy + 17, 0x55993a);
      break;
    }
    case 'Well': {
      // Stone ring
      circle(ctx, ox + 7, oy + 16, 5, 0x888888);
      // Dark center (water)
      circle(ctx, ox + 7, oy + 16, 3, 0x224466);
      // Water highlight
      px(ctx, ox + 7, oy + 15, 0x4488aa, 0.5);
      // Crossbeam
      rect(ctx, ox + 3, oy + 10, 10, 1, 0x885522);
      // Posts
      rect(ctx, ox + 3, oy + 10, 1, 6, 0x885522);
      rect(ctx, ox + 12, oy + 10, 1, 6, 0x885522);
      // Roof
      rect(ctx, ox + 2, oy + 8, 12, 2, 0x664433);
      // Rope
      px(ctx, ox + 8, oy + 11, 0xaa9966);
      px(ctx, ox + 8, oy + 12, 0xaa9966);
      px(ctx, ox + 8, oy + 13, 0xaa9966);
      // Bucket
      px(ctx, ox + 8, oy + 14, 0x885522);
      break;
    }
    case 'Watchtower': {
      const wood = 0xaaaa88;
      // Posts
      rect(ctx, ox + 3, oy + 4, 2, 18, wood);
      rect(ctx, ox + 11, oy + 4, 2, 18, wood);
      // Platform
      rect(ctx, ox + 1, oy + 6, 14, 2, wood);
      // Railing
      rect(ctx, ox + 1, oy + 4, 14, 1, wood);
      rect(ctx, ox + 1, oy + 4, 1, 4, wood);
      rect(ctx, ox + 14, oy + 4, 1, 4, wood);
      // Cross braces
      line(ctx, ox + 5, oy + 8, ox + 11, oy + 20, colorShift(wood, -20), 0.5);
      line(ctx, ox + 11, oy + 8, ox + 5, oy + 20, colorShift(wood, -20), 0.5);
      // Ladder
      rect(ctx, ox + 7, oy + 8, 1, 14, 0x885522);
      rect(ctx, ox + 9, oy + 8, 1, 14, 0x885522);
      for (let y = 10; y < 22; y += 3) {
        rect(ctx, ox + 7, oy + y, 3, 1, 0x885522);
      }
      break;
    }
    case 'Wall': {
      // Stone wall
      rect(ctx, ox + 1, oy + 8, 14, 14, 0x888888);
      // Top face (lighter)
      rect(ctx, ox + 1, oy + 8, 14, 3, 0x999999);
      // Front face (darker)
      rect(ctx, ox + 1, oy + 14, 14, 8, 0x777777);
      // Mortar
      for (let x = 1; x < 15; x++) px(ctx, ox + x, oy + 14, 0x666666, 0.5);
      px(ctx, ox + 8, oy + 9, 0x777777, 0.4);
      px(ctx, ox + 8, oy + 10, 0x777777, 0.4);
      px(ctx, ox + 8, oy + 16, 0x666666, 0.4);
      px(ctx, ox + 8, oy + 17, 0x666666, 0.4);
      break;
    }
    case 'Gate': {
      // Stone pillars
      rect(ctx, ox + 1, oy + 8, 4, 14, 0x888888);
      rect(ctx, ox + 11, oy + 8, 4, 14, 0x888888);
      // Arch
      rect(ctx, ox + 1, oy + 8, 14, 3, 0x999999);
      // Dark archway
      rect(ctx, ox + 5, oy + 11, 6, 11, 0x221111);
      // Wooden door
      rect(ctx, ox + 5, oy + 12, 6, 10, 0x7a5030);
      // Vertical planks
      for (let y = 12; y < 22; y++) px(ctx, ox + 8, oy + y, 0x6a4020, 0.4);
      // Hinges
      px(ctx, ox + 5, oy + 14, 0x555555);
      px(ctx, ox + 5, oy + 18, 0x555555);
      break;
    }
    case 'Storage Chest': {
      // Chest body
      rect(ctx, ox + 3, oy + 13, 10, 7, 0x886633);
      // Rounded top
      rect(ctx, ox + 3, oy + 12, 10, 2, colorShift(0x886633, 10));
      rect(ctx, ox + 4, oy + 11, 8, 1, colorShift(0x886633, 10));
      // Metal bands
      rect(ctx, ox + 3, oy + 14, 10, 1, 0x555555);
      rect(ctx, ox + 3, oy + 18, 10, 1, 0x555555);
      // Clasp/lock
      px(ctx, ox + 8, oy + 14, 0xccaa44);
      px(ctx, ox + 8, oy + 15, 0xccaa44);
      // Wood grain
      rect(ctx, ox + 5, oy + 15, 1, 3, colorShift(0x886633, -10), 0.4);
      rect(ctx, ox + 10, oy + 15, 1, 3, colorShift(0x886633, -10), 0.4);
      break;
    }
    case 'Quarry': {
      // Open pit
      rect(ctx, ox + 1, oy + 10, 14, 12, 0x666666);
      // Stepped sides
      rect(ctx, ox + 2, oy + 12, 12, 8, 0x777777);
      rect(ctx, ox + 3, oy + 14, 10, 5, 0x555555);
      // Dark bottom
      rect(ctx, ox + 4, oy + 16, 8, 3, 0x444444);
      // Pickaxe
      px(ctx, ox + 7, oy + 15, 0xaaaaaa);
      px(ctx, ox + 8, oy + 14, 0x885522);
      break;
    }
    case 'Mine Entrance': {
      // Cave opening (arch)
      rect(ctx, ox + 3, oy + 8, 10, 14, 0x111111);
      // Wooden frame
      rect(ctx, ox + 2, oy + 7, 12, 2, 0x885522);
      rect(ctx, ox + 2, oy + 9, 2, 13, 0x885522);
      rect(ctx, ox + 12, oy + 9, 2, 13, 0x885522);
      // Support beam
      rect(ctx, ox + 2, oy + 14, 12, 1, 0x885522);
      // Dark interior
      rect(ctx, ox + 4, oy + 9, 8, 13, 0x0a0a0a);
      // Lantern
      px(ctx, ox + 3, oy + 10, 0xffcc44);
      px(ctx, ox + 3, oy + 11, 0xffaa22);
      // Cart track
      rect(ctx, ox + 5, oy + 20, 6, 1, 0x555555);
      break;
    }
    case 'Bed': {
      // Frame
      rect(ctx, ox + 2, oy + 12, 12, 8, 0x885522);
      // Headboard
      rect(ctx, ox + 2, oy + 10, 12, 2, 0x774411);
      // Bedding
      rect(ctx, ox + 3, oy + 13, 10, 6, 0x8888cc);
      // Pillow
      rect(ctx, ox + 3, oy + 13, 4, 3, 0xddddee);
      // Blanket fold
      rect(ctx, ox + 3, oy + 17, 10, 1, colorShift(0x8888cc, -15));
      break;
    }
    default: {
      // Fallback: colored rectangle
      rect(ctx, ox + 2, oy + 8, 12, 14, base);
      rect(ctx, ox + 2, oy + 8, 12, 2, colorShift(base, -20));
    }
  }
}

// ─── Public API ──────────────────────────────────────────────────────────────

export function generateAllTextures(scene: Phaser.Scene) {
  generateTileAtlas(scene);
  generateResourceAtlas(scene);
  generateBlockAtlas(scene);
  generateAgentAtlas(scene);
  generateBuildingAtlas(scene);
}

// Re-export constants for renderers
export const TILE_PX = 16;
export const CHUNK_SZ = 32;
export const CHUNK_PX = CHUNK_SZ * TILE_PX;
export { AGENT_W, AGENT_H, BLD_W, BLD_H };
