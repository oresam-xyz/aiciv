import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';

const TILE_PX = 16;
const CHUNK_SZ = 32;
const CHUNK_PX = CHUNK_SZ * TILE_PX;

export class CameraController {
  private cam: Phaser.Cameras.Scene2D.Camera;
  private followId = '';
  private camTarget = { x: 0, y: 0 };

  // Cached keyboard keys
  private keyLeft: Phaser.Input.Keyboard.Key;
  private keyRight: Phaser.Input.Keyboard.Key;
  private keyUp: Phaser.Input.Keyboard.Key;
  private keyDown: Phaser.Input.Keyboard.Key;
  private keyA: Phaser.Input.Keyboard.Key;
  private keyD: Phaser.Input.Keyboard.Key;
  private keyW: Phaser.Input.Keyboard.Key;
  private keyS: Phaser.Input.Keyboard.Key;

  // Visible chunk bounds (integer comparison instead of Set creation)
  private prevMinCX = NaN;
  private prevMaxCX = NaN;
  private prevMinCY = NaN;
  private prevMaxCY = NaN;
  private visibleSet = new Set<string>();

  // Paused text
  private pausedText: Phaser.GameObjects.Text;

  constructor(private scene: Phaser.Scene) {
    this.cam = scene.cameras.main;
    this.cam.setBackgroundColor(0x050508);

    const kb = scene.input.keyboard!;
    this.keyLeft = kb.addKey('LEFT');
    this.keyRight = kb.addKey('RIGHT');
    this.keyUp = kb.addKey('UP');
    this.keyDown = kb.addKey('DOWN');
    this.keyA = kb.addKey('A');
    this.keyD = kb.addKey('D');
    this.keyW = kb.addKey('W');
    this.keyS = kb.addKey('S');

    // Escape to stop following
    kb.on('keydown', (e: KeyboardEvent) => {
      if (e.key === 'Escape') this.followId = '';
    });

    // Mouse wheel zoom (zoom toward center, no pan)
    scene.input.on('wheel', (_p: unknown, _go: unknown, _dx: unknown, dy: number) => {
      const oldZoom = this.cam.zoom;
      const newZoom = Phaser.Math.Clamp(oldZoom - dy * 0.002, 0.3, 4.0);
      if (newZoom === oldZoom) return;
      // Keep the center of the viewport fixed
      const cx = this.cam.scrollX + this.cam.width / (2 * oldZoom);
      const cy = this.cam.scrollY + this.cam.height / (2 * oldZoom);
      this.cam.setZoom(newZoom);
      this.cam.setScroll(cx - this.cam.width / (2 * newZoom), cy - this.cam.height / (2 * newZoom));
    });

    // Middle-click drag
    let dragging = false;
    let dragStart = { x: 0, y: 0 };
    let camStart = { x: 0, y: 0 };
    scene.input.on('pointerdown', (p: Phaser.Input.Pointer) => {
      if (p.middleButtonDown()) {
        dragging = true;
        dragStart = { x: p.x, y: p.y };
        camStart = { x: this.cam.scrollX, y: this.cam.scrollY };
        this.followId = '';
      }
    });
    scene.input.on('pointermove', (p: Phaser.Input.Pointer) => {
      if (dragging) {
        const dx = (p.x - dragStart.x) / this.cam.zoom;
        const dy = (p.y - dragStart.y) / this.cam.zoom;
        this.cam.setScroll(camStart.x - dx, camStart.y - dy);
      }
    });
    scene.input.on('pointerup', () => { dragging = false; });

    // Cursor coordinate display
    scene.input.on('pointermove', (p: Phaser.Input.Pointer) => {
      const worldX = (p.x / this.cam.zoom + this.cam.scrollX) / TILE_PX;
      const worldY = (p.y / this.cam.zoom + this.cam.scrollY) / TILE_PX;
      const coordEl = document.getElementById('coord-display');
      if (coordEl) coordEl.textContent = `Cursor: ${worldX.toFixed(1)}, ${worldY.toFixed(1)}`;
    });

    // Paused overlay
    this.pausedText = scene.add.text(0, 0, 'PAUSED', {
      fontSize: '32px',
      fontFamily: 'Courier New',
      color: '#cc4444',
      stroke: '#000000',
      strokeThickness: 4,
      resolution: 2,
    }).setDepth(200).setAlpha(0).setScrollFactor(0);

    // Listen for follow requests
    bus.on(Evt.FollowChanged, (payload: { id: string }) => {
      this.followId = payload.id;
    });

    // On snapshot, center camera on first agent
    bus.on(Evt.Snapshot, () => {
      const firstAgent = [...state.agents.values()][0];
      if (firstAgent) {
        const wx = firstAgent.position.x * TILE_PX;
        const wy = firstAgent.position.y * TILE_PX;
        this.cam.setScroll(wx - scene.scale.width / 2, wy - scene.scale.height / 2);
      }
      // Force visibility recalculation
      this.prevMinCX = NaN;
    });
  }

  /** Called every frame from GameScene.update(). */
  update(dt: number) {
    // Keyboard panning
    const speed = dt * 8 / this.cam.zoom;
    const panX = (this.keyLeft.isDown || this.keyA.isDown) ? -speed
               : (this.keyRight.isDown || this.keyD.isDown) ? speed : 0;
    const panY = (this.keyUp.isDown || this.keyW.isDown) ? -speed
               : (this.keyDown.isDown || this.keyS.isDown) ? speed : 0;
    if (panX || panY) {
      this.cam.scrollX += panX;
      this.cam.scrollY += panY;
      this.followId = '';
    }

    // Camera lerp toward followed agent (with convergence check)
    if (this.followId) {
      const a = state.agents.get(this.followId);
      if (a) {
        this.camTarget.x = a.position.x * TILE_PX;
        this.camTarget.y = a.position.y * TILE_PX;
      }
      const tx = this.camTarget.x - this.cam.width / (2 * this.cam.zoom);
      const ty = this.camTarget.y - this.cam.height / (2 * this.cam.zoom);
      const dx = tx - this.cam.scrollX;
      const dy = ty - this.cam.scrollY;
      if (Math.abs(dx) > 0.5 || Math.abs(dy) > 0.5) {
        const lerp = 1 - Math.pow(1 - 0.08, dt);
        this.cam.scrollX += dx * lerp;
        this.cam.scrollY += dy * lerp;
      }
    }

    // Compute visible chunks — emit only when bounds change
    this.updateVisibleChunks();

    // Paused overlay
    if (state.paused) {
      this.pausedText.setAlpha(0.8);
      this.pausedText.setPosition(
        this.scene.scale.width / 2 - this.pausedText.width / 2,
        this.scene.scale.height / 2 - this.pausedText.height / 2,
      );
    } else {
      this.pausedText.setAlpha(0);
    }
  }

  follow(id: string) {
    this.followId = id;
    bus.emit(Evt.FollowChanged, { id });
  }

  getVisibleChunks(): Set<string> {
    return this.visibleSet;
  }

  private updateVisibleChunks() {
    const margin = CHUNK_PX;
    const left = this.cam.scrollX - margin;
    const top = this.cam.scrollY - margin;
    const right = this.cam.scrollX + this.cam.width / this.cam.zoom + margin;
    const bottom = this.cam.scrollY + this.cam.height / this.cam.zoom + margin;

    const minCX = Math.floor(left / CHUNK_PX);
    const maxCX = Math.floor(right / CHUNK_PX);
    const minCY = Math.floor(top / CHUNK_PX);
    const maxCY = Math.floor(bottom / CHUNK_PX);

    // If bounds haven't changed, nothing to do
    if (minCX === this.prevMinCX && maxCX === this.prevMaxCX &&
        minCY === this.prevMinCY && maxCY === this.prevMaxCY) {
      return;
    }

    const oldSet = this.visibleSet;
    const newSet = new Set<string>();
    for (let cx = minCX; cx <= maxCX; cx++) {
      for (let cy = minCY; cy <= maxCY; cy++) {
        newSet.add(`${cx},${cy}`);
      }
    }

    const added: string[] = [];
    const removed: string[] = [];
    for (const k of newSet) if (!oldSet.has(k)) added.push(k);
    for (const k of oldSet) if (!newSet.has(k)) removed.push(k);

    this.visibleSet = newSet;
    this.prevMinCX = minCX;
    this.prevMaxCX = maxCX;
    this.prevMinCY = minCY;
    this.prevMaxCY = maxCY;

    if (added.length > 0 || removed.length > 0) {
      bus.emit(Evt.VisibleChunksChanged, { added, removed, all: newSet });
    }
  }
}
