import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import { worldToChunkKey } from '../spatial/ChunkIndex';

const TILE_PX = 16;
const CHUNK_SZ = 32;
const CHUNK_PX = CHUNK_SZ * TILE_PX;

export class BlockRenderer {
  private chunkImages = new Map<string, Phaser.GameObjects.Image>();
  /** chunkKey → Set of "wx,wy" block keys in that chunk. */
  private chunkBlocks = new Map<string, Set<string>>();
  /** Torch glow sprites per "wx,wy" key. */
  private torchGlows = new Map<string, Phaser.GameObjects.Image>();

  constructor(private scene: Phaser.Scene) {
    bus.on(Evt.ChunkAdded, this.onChunkAdded, this);
    bus.on(Evt.BlockChanged, this.onBlockChanged, this);
    bus.on(Evt.BlockRemoved, this.onBlockRemoved, this);
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.VisibleChunksChanged, this.onVisibilityChanged, this);
  }

  private onSnapshot() {
    // Destroy all chunk images
    for (const [key, img] of this.chunkImages) {
      img.destroy();
      const texKey = `chunk_b_${key}`;
      if (this.scene.textures.exists(texKey)) {
        this.scene.textures.remove(texKey);
      }
    }
    this.chunkImages.clear();
    this.chunkBlocks.clear();

    // Destroy torch glows
    for (const glow of this.torchGlows.values()) glow.destroy();
    this.torchGlows.clear();

    // Index all blocks by chunk
    for (const [key] of state.blocks) {
      const [wxs, wys] = key.split(',');
      const wx = parseInt(wxs);
      const wy = parseInt(wys);
      const ck = worldToChunkKey(wx, wy);
      let set = this.chunkBlocks.get(ck);
      if (!set) { set = new Set(); this.chunkBlocks.set(ck, set); }
      set.add(key);
    }

    // Render chunks that have blocks
    for (const ck of this.chunkBlocks.keys()) {
      this.redrawChunk(ck);
    }
  }

  private onChunkAdded(c: { cx: number; cy: number }) {
    const ck = `${c.cx},${c.cy}`;
    if (this.chunkBlocks.has(ck)) {
      this.redrawChunk(ck);
    }
  }

  private onBlockChanged(payload: { wx: number; wy: number; chunkKey: string; type: string; hp: number }) {
    const bk = `${payload.wx},${payload.wy}`;
    let set = this.chunkBlocks.get(payload.chunkKey);
    if (!set) { set = new Set(); this.chunkBlocks.set(payload.chunkKey, set); }
    set.add(bk);
    this.redrawChunk(payload.chunkKey);
  }

  private onBlockRemoved(payload: { wx: number; wy: number; chunkKey: string }) {
    const bk = `${payload.wx},${payload.wy}`;
    const set = this.chunkBlocks.get(payload.chunkKey);
    if (set) {
      set.delete(bk);
      if (set.size === 0) this.chunkBlocks.delete(payload.chunkKey);
    }
    // Remove torch glow if it was a torch
    const glow = this.torchGlows.get(bk);
    if (glow) { glow.destroy(); this.torchGlows.delete(bk); }
    this.redrawChunk(payload.chunkKey);
  }

  private redrawChunk(ck: string) {
    const blockKeys = this.chunkBlocks.get(ck);

    // Clean up old image
    const oldImg = this.chunkImages.get(ck);
    if (oldImg) {
      oldImg.destroy();
      const texKey = `chunk_b_${ck}`;
      if (this.scene.textures.exists(texKey)) {
        this.scene.textures.remove(texKey);
      }
      this.chunkImages.delete(ck);
    }

    if (!blockKeys || blockKeys.size === 0) return;

    // Parse chunk coords
    const [cxs, cys] = ck.split(',');
    const cx = parseInt(cxs);
    const cy = parseInt(cys);
    const texKey = `chunk_b_${ck}`;

    const ct = this.scene.textures.createCanvas(texKey, CHUNK_PX, CHUNK_PX)!;
    const ctx = ct.context;
    ctx.imageSmoothingEnabled = false;

    const atlasTexture = this.scene.textures.get('atlas_blocks');
    const atlasSource = atlasTexture.getSourceImage() as HTMLCanvasElement;

    for (const bk of blockKeys) {
      const block = state.blocks.get(bk);
      if (!block) continue;
      const [wxs, wys] = bk.split(',');
      const wx = parseInt(wxs);
      const wy = parseInt(wys);

      // Local position within chunk
      const lx = (wx - cx * CHUNK_SZ) * TILE_PX;
      const ly = (wy - cy * CHUNK_SZ) * TILE_PX;

      const frameName = `blk_${block.type}`;
      const frame = atlasTexture.has(frameName)
        ? atlasTexture.get(frameName)
        : atlasTexture.get('blk_stone_block');

      const isGround = block.type === 'path' || block.type === 'cobblestone';
      if (isGround) ctx.globalAlpha = 0.8;

      ctx.drawImage(
        atlasSource,
        frame.cutX, frame.cutY, frame.cutWidth, frame.cutHeight,
        lx, ly, TILE_PX, TILE_PX,
      );

      if (isGround) ctx.globalAlpha = 1.0;

      // Handle torch glow separately
      if (block.type === 'torch') {
        this.addTorchGlow(bk, wx, wy);
      } else {
        // Remove glow if block changed from torch to something else
        const glow = this.torchGlows.get(bk);
        if (glow) { glow.destroy(); this.torchGlows.delete(bk); }
      }
    }

    ct.refresh();

    const img = this.scene.add.image(cx * CHUNK_PX, cy * CHUNK_PX, texKey)
      .setOrigin(0, 0)
      .setDepth(5);
    this.chunkImages.set(ck, img);
  }

  private addTorchGlow(bk: string, wx: number, wy: number) {
    let glow = this.torchGlows.get(bk);
    if (!glow) {
      glow = this.scene.add.image(
        wx * TILE_PX + TILE_PX / 2,
        wy * TILE_PX + TILE_PX / 2,
        'torch_glow',
      ).setOrigin(0.5, 0.5).setDepth(6).setAlpha(0.8);
      this.torchGlows.set(bk, glow);
    }
  }

  private onVisibilityChanged(payload: { added: string[]; removed: string[]; all: Set<string> }) {
    for (const key of payload.added) {
      const img = this.chunkImages.get(key);
      if (img) img.setVisible(true);
    }
    for (const key of payload.removed) {
      const img = this.chunkImages.get(key);
      if (img) img.setVisible(false);
    }
    // Toggle torch glow visibility
    for (const [bk, glow] of this.torchGlows) {
      const [wxs, wys] = bk.split(',');
      const ck = worldToChunkKey(parseInt(wxs), parseInt(wys));
      glow.setVisible(payload.all.has(ck));
    }
  }
}
