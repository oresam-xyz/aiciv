import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import type { BuildingData } from '../types';

const TILE_PX = 16;

interface BuildingVisual {
  container: Phaser.GameObjects.Container;
  bodySprite: Phaser.GameObjects.Sprite;
  bars: Phaser.GameObjects.Graphics;
}

export class BuildingRenderer {
  private active = new Map<string, BuildingVisual>();

  constructor(private scene: Phaser.Scene) {
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.BuildingAdded, this.onBuildingAdded, this);
    bus.on(Evt.BuildingUpdated, this.onBuildingUpdated, this);
    bus.on(Evt.BuildingRemoved, this.onBuildingRemoved, this);
    bus.on(Evt.VisibleChunksChanged, this.onVisibilityChanged, this);
  }

  private onSnapshot() {
    for (const vis of this.active.values()) vis.container.destroy(true);
    this.active.clear();
    for (const b of state.buildings.values()) {
      this.createVisual(b);
    }
  }

  private onBuildingAdded(payload: { building: BuildingData }) {
    this.createVisual(payload.building);
  }

  private onBuildingUpdated(payload: { building: BuildingData }) {
    const vis = this.active.get(payload.building.id);
    if (vis) {
      this.updateVisual(vis, payload.building);
    } else {
      this.createVisual(payload.building);
    }
  }

  private onBuildingRemoved(payload: { id: string }) {
    const vis = this.active.get(payload.id);
    if (vis) {
      vis.container.destroy(true);
      this.active.delete(payload.id);
    }
  }

  private createVisual(b: BuildingData) {
    // Clean up if already exists
    const old = this.active.get(b.id);
    if (old) old.container.destroy(true);

    const px = b.position.x * TILE_PX;
    const py = b.position.y * TILE_PX;

    const container = this.scene.add.container(px, py).setDepth(15);

    // Building sprite
    const frameKey = b.type.toLowerCase().replace(/ /g, '_');
    const frameName = `bld_${frameKey}`;
    const atlas = this.scene.textures.get('atlas_buildings');
    const actualFrame = atlas.has(frameName) ? frameName : 'bld_campfire';

    const bodySprite = this.scene.add.sprite(0, 0, 'atlas_buildings', actualFrame)
      .setOrigin(0.5, 0.75); // anchor near bottom

    // Progress/HP bars
    const bars = this.scene.add.graphics();

    container.add([bodySprite, bars]);

    const vis: BuildingVisual = { container, bodySprite, bars };
    this.active.set(b.id, vis);

    this.updateVisual(vis, b);
  }

  private updateVisual(vis: BuildingVisual, b: BuildingData) {
    const alpha = b.build_progress < 1 ? 0.4 + b.build_progress * 0.6 : 1.0;
    vis.bodySprite.setAlpha(alpha);

    vis.bars.clear();
    const barW = 12;
    const barY = -14; // above sprite

    // HP bar (if damaged)
    if (b.hp < b.max_hp) {
      const ratio = b.hp / b.max_hp;
      vis.bars.fillStyle(0x330000, 1);
      vis.bars.fillRect(-barW / 2, barY + 12, barW, 2);
      vis.bars.fillStyle(ratio > 0.5 ? 0x33aa33 : 0xaa3333, 1);
      vis.bars.fillRect(-barW / 2, barY + 12, Math.floor(barW * ratio), 2);
    }

    // Build progress bar
    if (b.build_progress < 1) {
      vis.bars.fillStyle(0x888833, 0.8);
      vis.bars.fillRect(-barW / 2, barY, Math.floor(barW * b.build_progress), 2);
    }

    // Farm progress
    if (b.farm_crop && b.farm_progress !== undefined && b.farm_progress > 0) {
      const green = b.farm_progress >= 1 ? 0x44cc44 : 0x228822;
      vis.bars.fillStyle(green, 0.5);
      vis.bars.fillRect(-barW / 2, barY, Math.floor(barW * b.farm_progress), 2);
    }
  }

  private onVisibilityChanged(payload: { added: string[]; removed: string[]; all: Set<string> }) {
    for (const [id, vis] of this.active) {
      const ck = state.index.getChunk(id);
      if (ck) vis.container.setVisible(payload.all.has(ck));
    }
  }
}
