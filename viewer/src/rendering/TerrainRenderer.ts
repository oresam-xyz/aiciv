import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import type { ChunkData } from '../types';

const TILE_PX = 16;
const CHUNK_SZ = 32;
const CHUNK_PX = CHUNK_SZ * TILE_PX;

export class TerrainRenderer {
  private chunkImages = new Map<string, Phaser.GameObjects.Image>();

  constructor(private scene: Phaser.Scene) {
    bus.on(Evt.ChunkAdded, this.onChunkAdded, this);
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.VisibleChunksChanged, this.onVisibilityChanged, this);
  }

  private onSnapshot() {
    // Destroy all existing chunk images and their textures
    for (const [key, img] of this.chunkImages) {
      img.destroy();
      const texKey = `chunk_t_${key}`;
      if (this.scene.textures.exists(texKey)) {
        this.scene.textures.remove(texKey);
      }
    }
    this.chunkImages.clear();

    // Render all chunks from snapshot
    for (const c of state.chunks.values()) {
      this.renderChunk(c);
    }
  }

  private onChunkAdded(c: ChunkData) {
    const key = `${c.cx},${c.cy}`;
    if (this.chunkImages.has(key)) return;
    this.renderChunk(c);
  }

  private renderChunk(c: ChunkData) {
    const key = `${c.cx},${c.cy}`;
    const texKey = `chunk_t_${key}`;

    // Clean up old if exists
    const old = this.chunkImages.get(key);
    if (old) {
      old.destroy();
      if (this.scene.textures.exists(texKey)) {
        this.scene.textures.remove(texKey);
      }
    }

    // Create chunk canvas texture
    const ct = this.scene.textures.createCanvas(texKey, CHUNK_PX, CHUNK_PX)!;
    const ctx = ct.context;
    ctx.imageSmoothingEnabled = false;

    // Get the tile atlas source canvas
    const atlasTexture = this.scene.textures.get('atlas_tiles');
    const atlasSource = atlasTexture.getSourceImage() as HTMLCanvasElement;

    for (let ty = 0; ty < CHUNK_SZ; ty++) {
      for (let tx = 0; tx < CHUNK_SZ; tx++) {
        const tileCode = c.tiles[ty * CHUNK_SZ + tx] ?? 0;
        const variant = ((tx * 7 + ty * 13) & 0x7fffffff) % 4;
        const frameName = `tile_${tileCode}_${variant}`;
        const frame = atlasTexture.get(frameName);

        ctx.drawImage(
          atlasSource,
          frame.cutX, frame.cutY, frame.cutWidth, frame.cutHeight,
          tx * TILE_PX, ty * TILE_PX, TILE_PX, TILE_PX,
        );
      }
    }
    ct.refresh();

    const img = this.scene.add.image(c.cx * CHUNK_PX, c.cy * CHUNK_PX, texKey)
      .setOrigin(0, 0)
      .setDepth(0);
    this.chunkImages.set(key, img);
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
  }
}
