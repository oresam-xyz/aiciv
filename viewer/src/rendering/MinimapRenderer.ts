import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import type { ChunkData } from '../types';

const CHUNK_SZ = 32;
const TILE_PX = 16;
const MM_W = 160;
const MM_H = 160;

const MINIMAP_COLORS: string[] = [
  '#5a8c3a', '#2d6e2d', '#3a7ab8', '#1e4a7a', '#d4b87a',
  '#c89a4a', '#e8eef5', '#7a7a8a', '#8a6a4a', '#8a8a9a', '#7a5a2a',
];

export class MinimapRenderer {
  private ctx: CanvasRenderingContext2D;
  /** Offscreen canvas for terrain layer (drawn incrementally). */
  private terrainCanvas: HTMLCanvasElement;
  private terrainCtx: CanvasRenderingContext2D;

  private boundsValid = false;
  private minCX = 0; private maxCX = 0;
  private minCY = 0; private maxCY = 0;

  private agentsDirty = true;
  private lastAgentDraw = 0;

  private camScrollX = 0;
  private camScrollY = 0;
  private camZoom = 1;
  private scaleW = 0;
  private scaleH = 0;

  constructor(private scene: Phaser.Scene) {
    const el = document.getElementById('minimap') as HTMLCanvasElement;
    this.ctx = el.getContext('2d')!;

    this.terrainCanvas = document.createElement('canvas');
    this.terrainCanvas.width = MM_W;
    this.terrainCanvas.height = MM_H;
    this.terrainCtx = this.terrainCanvas.getContext('2d')!;

    bus.on(Evt.ChunkAdded, this.onChunkAdded, this);
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.AgentMoved, () => { this.agentsDirty = true; });
    bus.on(Evt.AgentAdded, () => { this.agentsDirty = true; });
    bus.on(Evt.AgentRemoved, () => { this.agentsDirty = true; });

    // Use scene update event for periodic compositing (rate-limited)
    scene.events.on('update', this.onUpdate, this);
  }

  private onSnapshot() {
    this.boundsValid = false;
    this.recomputeBounds();

    // Clear and redraw all terrain
    this.terrainCtx.fillStyle = '#050508';
    this.terrainCtx.fillRect(0, 0, MM_W, MM_H);
    for (const c of state.chunks.values()) {
      this.drawChunkTerrain(c);
    }
    this.agentsDirty = true;
  }

  private onChunkAdded(c: ChunkData) {
    this.boundsValid = false;
    this.recomputeBounds();
    this.drawChunkTerrain(c);
    this.agentsDirty = true; // bounds changed → need to recomposite
  }

  private drawChunkTerrain(c: ChunkData) {
    if (!this.boundsValid) return;
    const spanX = Math.max(this.maxCX - this.minCX + 1, 1);
    const spanY = Math.max(this.maxCY - this.minCY + 1, 1);
    const cellW = MM_W / spanX;
    const cellH = MM_H / spanY;

    const px = (c.cx - this.minCX) * cellW;
    const py = (c.cy - this.minCY) * cellH;
    const midCode = c.tiles[16 * CHUNK_SZ + 16] ?? 0;
    this.terrainCtx.fillStyle = MINIMAP_COLORS[midCode] ?? '#222222';
    this.terrainCtx.fillRect(Math.floor(px), Math.floor(py), Math.ceil(cellW), Math.ceil(cellH));
  }

  private recomputeBounds() {
    let mn = Infinity, mx = -Infinity, mny = Infinity, mxy = -Infinity;
    for (const c of state.chunks.values()) {
      mn = Math.min(mn, c.cx); mx = Math.max(mx, c.cx);
      mny = Math.min(mny, c.cy); mxy = Math.max(mxy, c.cy);
    }
    if (!isFinite(mn)) return;
    this.minCX = mn; this.maxCX = mx;
    this.minCY = mny; this.maxCY = mxy;
    this.boundsValid = true;
  }

  /** Called every frame — rate-limits actual drawing to ~5Hz. */
  private onUpdate() {
    const now = performance.now();
    if (now - this.lastAgentDraw < 200 && !this.agentsDirty) return;

    // Cache camera state
    const cam = this.scene.cameras.main;
    this.camScrollX = cam.scrollX;
    this.camScrollY = cam.scrollY;
    this.camZoom = cam.zoom;
    this.scaleW = this.scene.scale.width;
    this.scaleH = this.scene.scale.height;

    this.composite();
    this.agentsDirty = false;
    this.lastAgentDraw = now;
  }

  private composite() {
    const ctx = this.ctx;
    if (!this.boundsValid) return;

    // Draw terrain layer
    ctx.clearRect(0, 0, MM_W, MM_H);
    ctx.drawImage(this.terrainCanvas, 0, 0);

    // Agent dots
    const spanX = Math.max(this.maxCX - this.minCX + 1, 1);
    const spanY = Math.max(this.maxCY - this.minCY + 1, 1);
    const cellW = MM_W / spanX;
    const cellH = MM_H / spanY;

    for (const a of state.agents.values()) {
      const cx = Math.floor(a.position.x / CHUNK_SZ);
      const cy = Math.floor(a.position.y / CHUNK_SZ);
      const px = (cx - this.minCX + 0.5) * cellW;
      const py = (cy - this.minCY + 0.5) * cellH;
      const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
      ctx.fillStyle = faction ? faction.color : '#ffffff';
      ctx.beginPath();
      ctx.arc(px, py, 2, 0, Math.PI * 2);
      ctx.fill();
    }

    // Camera viewport
    const camCX = Math.floor((this.camScrollX / TILE_PX) / CHUNK_SZ);
    const camCY = Math.floor((this.camScrollY / TILE_PX) / CHUNK_SZ);
    const vw = (this.scaleW / this.camZoom / TILE_PX / CHUNK_SZ) * cellW;
    const vh = (this.scaleH / this.camZoom / TILE_PX / CHUNK_SZ) * cellH;
    const vpx = (camCX - this.minCX) * cellW;
    const vpy = (camCY - this.minCY) * cellH;
    ctx.strokeStyle = 'rgba(255,255,255,0.5)';
    ctx.lineWidth = 1;
    ctx.strokeRect(vpx, vpy, vw, vh);
  }
}
