import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import { worldToChunkKey } from '../spatial/ChunkIndex';
import type { ResourceData } from '../types';

const TILE_PX = 16;

interface ResourceVisual {
  sprite: Phaser.GameObjects.Sprite;
  chunkKey: string;
}

export class ResourceRenderer {
  private active = new Map<string, ResourceVisual>();
  private pool: Phaser.GameObjects.Sprite[] = [];
  private visibleChunks = new Set<string>();

  constructor(private scene: Phaser.Scene) {
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.ResourceAdded, this.onResourceAdded, this);
    bus.on(Evt.ResourceRemoved, this.onResourceRemoved, this);
    bus.on(Evt.VisibleChunksChanged, this.onVisibilityChanged, this);
  }

  private onSnapshot() {
    // Return all active to pool
    for (const [, vis] of this.active) {
      vis.sprite.setVisible(false);
      this.pool.push(vis.sprite);
    }
    this.active.clear();

    // Create visuals for all resources
    for (const r of state.resources.values()) {
      if (r.depleted) continue;
      this.createVisual(r);
    }
  }

  private onResourceAdded(payload: { resource: ResourceData; chunkKey: string }) {
    const { resource: r } = payload;
    if (r.depleted) return;
    if (this.active.has(r.id)) return;
    this.createVisual(r);
  }

  private onResourceRemoved(payload: { id: string; chunkKey: string | null }) {
    const vis = this.active.get(payload.id);
    if (!vis) return;
    vis.sprite.setVisible(false);
    this.pool.push(vis.sprite);
    this.active.delete(payload.id);
  }

  private createVisual(r: ResourceData) {
    let sprite = this.pool.pop();
    if (!sprite) {
      sprite = this.scene.add.sprite(0, 0, 'atlas_resources', 'res_tree')
        .setDepth(10)
        .setOrigin(0.5, 0.5);
    }

    const frameName = `res_${r.type}`;
    // Check frame exists, fallback to first resource
    const atlas = this.scene.textures.get('atlas_resources');
    const frame = atlas.has(frameName) ? frameName : 'res_rock';

    sprite.setTexture('atlas_resources', frame);
    sprite.setPosition(r.position.x * TILE_PX + TILE_PX / 2, r.position.y * TILE_PX + TILE_PX / 2);
    sprite.setAlpha(0.4 + (r.quantity / 100) * 0.6);

    const ck = worldToChunkKey(r.position.x, r.position.y);
    sprite.setVisible(this.visibleChunks.has(ck));

    this.active.set(r.id, { sprite, chunkKey: ck });
  }

  private onVisibilityChanged(payload: { added: string[]; removed: string[]; all: Set<string> }) {
    this.visibleChunks = payload.all;
    for (const [, vis] of this.active) {
      vis.sprite.setVisible(payload.all.has(vis.chunkKey));
    }
  }
}
