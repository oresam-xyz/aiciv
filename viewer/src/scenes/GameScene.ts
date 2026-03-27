import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import { CameraController } from '../input/CameraController';
import { generateAllTextures } from '../rendering/SpriteFactory';
import { TerrainRenderer } from '../rendering/TerrainRenderer';
import { BlockRenderer } from '../rendering/BlockRenderer';
import { ResourceRenderer } from '../rendering/ResourceRenderer';
import { AgentRenderer } from '../rendering/AgentRenderer';
import { BuildingRenderer } from '../rendering/BuildingRenderer';
import { OverlayRenderer } from '../rendering/OverlayRenderer';
import { MinimapRenderer } from '../rendering/MinimapRenderer';
import { LabelManager } from '../rendering/LabelManager';

export class GameScene extends Phaser.Scene {
  private cameraCtrl!: CameraController;

  constructor() { super('GameScene'); }

  create() {
    // Generate all pixel art texture atlases before renderers
    generateAllTextures(this);

    // Modules self-register via bus listeners
    this.cameraCtrl = new CameraController(this);
    new TerrainRenderer(this);
    new BlockRenderer(this);
    new ResourceRenderer(this);
    new AgentRenderer(this);
    new BuildingRenderer(this);
    new OverlayRenderer(this);
    new MinimapRenderer(this);
    new LabelManager(this);

    // If snapshot already arrived before scene was ready
    if (state.chunks.size > 0) {
      bus.emit(Evt.Snapshot);
    }
  }

  update(_time: number, delta: number) {
    // Camera panning + visible chunk tracking — the only per-frame work
    this.cameraCtrl.update(delta / 16.67);
  }

  // ─── Public API for main.ts ──────────────────────────────────────

  followAgent(id: string) {
    this.cameraCtrl.follow(id);
  }

  setSelectedId(id: string) {
    bus.emit(Evt.SelectionChanged, { id });
  }
}
