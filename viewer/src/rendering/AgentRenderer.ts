import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import type { AgentData } from '../types';

const TILE_PX = 16;
const AGENT_R = 8; // selection ring radius (slightly larger than sprite half-width)

interface AgentVisual {
  container: Phaser.GameObjects.Container;
  bodySprite: Phaser.GameObjects.Sprite;
  hpBar: Phaser.GameObjects.Graphics;
  selRing: Phaser.GameObjects.Graphics;
  /** Cached state for diffing. */
  lastHealth: number;
  lastFactionId: string;
  lastOnline: boolean;
  lastNpcType: string;
  lastWeapon: string;
  lastAction: string;
  lastDirection: string;
  lastPosX: number;
  lastPosY: number;
}

export class AgentRenderer {
  private active = new Map<string, AgentVisual>();
  private pool: AgentVisual[] = [];
  private selectedId = '';
  private visibleChunks = new Set<string>();

  constructor(private scene: Phaser.Scene) {
    bus.on(Evt.AgentAdded, this.onAgentAdded, this);
    bus.on(Evt.AgentMoved, this.onAgentMoved, this);
    bus.on(Evt.AgentState, this.onAgentState, this);
    bus.on(Evt.AgentRemoved, this.onAgentRemoved, this);
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.SelectionChanged, this.onSelectionChanged, this);
    bus.on(Evt.VisibleChunksChanged, this.onVisibilityChanged, this);
  }

  private onSnapshot() {
    // Return all active to pool
    for (const [, vis] of this.active) {
      this.deactivate(vis);
    }
    this.active.clear();

    // Create visuals for all agents
    for (const a of state.agents.values()) {
      this.createVisual(a);
    }
  }

  private onAgentAdded(payload: { agent: AgentData; chunkKey: string }) {
    if (this.active.has(payload.agent.id)) return;
    this.createVisual(payload.agent);
  }

  private onAgentMoved(payload: { agent: AgentData; oldChunkKey: string | null; newChunkKey: string }) {
    const vis = this.active.get(payload.agent.id);
    if (!vis) {
      this.createVisual(payload.agent);
      return;
    }

    const a = payload.agent;
    const px = a.position.x * TILE_PX;
    const py = a.position.y * TILE_PX;

    // Compute direction from movement
    const dx = a.position.x - vis.lastPosX;
    const dy = a.position.y - vis.lastPosY;
    if (Math.abs(dx) > 0.01 || Math.abs(dy) > 0.01) {
      let dir: string;
      if (Math.abs(dx) > Math.abs(dy)) {
        dir = dx > 0 ? 'right' : 'left';
      } else {
        dir = dy > 0 ? 'down' : 'up';
      }
      if (dir !== vis.lastDirection) {
        vis.lastDirection = dir;
        this.updateSpriteDirection(vis, a);
      }
    }

    vis.lastPosX = a.position.x;
    vis.lastPosY = a.position.y;
    vis.container.setPosition(px, py);
    vis.container.setVisible(this.visibleChunks.has(payload.newChunkKey));
  }

  private onAgentState(payload: { agent: AgentData; chunkKey: string }) {
    const a = payload.agent;
    const vis = this.active.get(a.id);
    if (!vis) {
      this.createVisual(a);
      return;
    }

    // Only redraw parts that changed
    const factionId = a.faction_id ?? '';
    const npcType = a.npc_type ?? '';
    const weapon = a.equipment?.weapon ?? '';
    const action = a.action ?? '';

    const bodyDirty =
      factionId !== vis.lastFactionId ||
      npcType !== vis.lastNpcType ||
      a.is_online !== vis.lastOnline ||
      weapon !== vis.lastWeapon ||
      action !== vis.lastAction;

    if (bodyDirty) {
      this.updateBody(vis, a);
      vis.lastFactionId = factionId;
      vis.lastNpcType = npcType;
      vis.lastOnline = a.is_online;
      vis.lastWeapon = weapon;
      vis.lastAction = action;
    }

    if (a.health !== vis.lastHealth) {
      this.drawHpBar(vis, a);
      vis.lastHealth = a.health;
    }
  }

  private onAgentRemoved(payload: { id: string; chunkKey: string | null }) {
    const vis = this.active.get(payload.id);
    if (!vis) return;
    this.deactivate(vis);
    this.active.delete(payload.id);
  }

  private onSelectionChanged(payload: { id: string }) {
    const oldId = this.selectedId;
    this.selectedId = payload.id;

    // Hide old selection ring
    if (oldId) {
      const oldVis = this.active.get(oldId);
      if (oldVis) oldVis.selRing.setVisible(false);
    }

    // Show new selection ring
    if (payload.id) {
      const vis = this.active.get(payload.id);
      if (vis) {
        vis.selRing.clear();
        vis.selRing.lineStyle(1, 0xffffff, 0.9);
        vis.selRing.strokeCircle(0, 0, AGENT_R + 4);
        vis.selRing.setVisible(true);
      }
    }
  }

  private onVisibilityChanged(payload: { added: string[]; removed: string[]; all: Set<string> }) {
    this.visibleChunks = payload.all;
    for (const [id, vis] of this.active) {
      const ck = state.index.getChunk(id);
      if (ck) vis.container.setVisible(payload.all.has(ck));
    }
  }

  // ─── Internal ──────────────────────────────────────────────────────

  private createVisual(a: AgentData) {
    let vis = this.pool.pop();
    if (!vis) {
      vis = this.allocate();
    }

    const px = a.position.x * TILE_PX;
    const py = a.position.y * TILE_PX;
    vis.container.setPosition(px, py);
    vis.container.setVisible(true);
    vis.container.setAlpha(1);
    vis.selRing.setVisible(a.id === this.selectedId);

    vis.lastHealth = a.health;
    vis.lastFactionId = a.faction_id ?? '';
    vis.lastNpcType = a.npc_type ?? '';
    vis.lastOnline = a.is_online;
    vis.lastWeapon = a.equipment?.weapon ?? '';
    vis.lastAction = a.action ?? '';
    vis.lastDirection = 'down';
    vis.lastPosX = a.position.x;
    vis.lastPosY = a.position.y;

    this.updateBody(vis, a);
    this.drawHpBar(vis, a);

    if (a.id === this.selectedId) {
      vis.selRing.clear();
      vis.selRing.lineStyle(1, 0xffffff, 0.9);
      vis.selRing.strokeCircle(0, 0, AGENT_R + 4);
      vis.selRing.setVisible(true);
    }

    this.active.set(a.id, vis);
  }

  private allocate(): AgentVisual {
    const container = this.scene.add.container(0, 0).setDepth(25);
    const bodySprite = this.scene.add.sprite(0, 0, 'atlas_agents', 'human_down')
      .setOrigin(0.5, 0.75); // anchor at feet area
    const hpBar = this.scene.add.graphics();
    const selRing = this.scene.add.graphics().setVisible(false);
    container.add([bodySprite, hpBar, selRing]);

    return {
      container, bodySprite, hpBar, selRing,
      lastHealth: 0, lastFactionId: '', lastOnline: true,
      lastNpcType: '', lastWeapon: '', lastAction: '',
      lastDirection: 'down', lastPosX: 0, lastPosY: 0,
    };
  }

  private deactivate(vis: AgentVisual) {
    vis.container.setVisible(false);
    vis.hpBar.clear();
    vis.selRing.clear();
    vis.selRing.setVisible(false);
    vis.bodySprite.clearTint();
    this.pool.push(vis);
  }

  private getAgentType(a: AgentData): string {
    return a.npc_type || 'human';
  }

  private updateSpriteDirection(vis: AgentVisual, a: AgentData) {
    const type = this.getAgentType(a);
    const dir = vis.lastDirection;

    // Left = flipX of right
    const frameDir = dir === 'left' ? 'right' : dir;
    const frameName = `${type}_${frameDir}`;

    const atlas = this.scene.textures.get('atlas_agents');
    const actualFrame = atlas.has(frameName) ? frameName : 'human_down';

    vis.bodySprite.setTexture('atlas_agents', actualFrame);
    vis.bodySprite.setFlipX(dir === 'left');
  }

  private updateBody(vis: AgentVisual, a: AgentData) {
    const type = this.getAgentType(a);
    const dir = vis.lastDirection || 'down';
    const frameDir = dir === 'left' ? 'right' : dir;
    const frameName = `${type}_${frameDir}`;

    const atlas = this.scene.textures.get('atlas_agents');
    const actualFrame = atlas.has(frameName) ? frameName : 'human_down';

    vis.bodySprite.setTexture('atlas_agents', actualFrame);
    vis.bodySprite.setFlipX(dir === 'left');

    // Faction color tinting for human agents
    const npc = a.npc_type;
    if (!npc) {
      const faction = a.faction_id ? state.factions.get(a.faction_id) : null;
      const color = faction
        ? Phaser.Display.Color.HexStringToColor(faction.color).color
        : 0xcccccc;
      vis.bodySprite.setTint(color);
    } else {
      vis.bodySprite.clearTint();
    }

    // Alpha for offline
    vis.bodySprite.setAlpha((a.is_online || npc) ? 1.0 : 0.35);

    // Fighting ring (still procedural)
    // We draw it on hpBar graphics to avoid needing a separate object
    // Actually, let's keep fighting ring on the selection ring graphics area
    // but only when fighting. We'll use a secondary approach.
  }

  private drawHpBar(vis: AgentVisual, a: AgentData) {
    const g = vis.hpBar;
    g.clear();
    const hpRatio = a.health / (a.max_health ?? 100);
    const alpha = (a.is_online || a.npc_type) ? 1.0 : 0.35;

    // Background
    g.fillStyle(0x330000, 0.8 * alpha);
    g.fillRect(-AGENT_R, AGENT_R + 2, AGENT_R * 2, 2);

    // Fill
    const hpColor = hpRatio > 0.6 ? 0x44cc44 : hpRatio > 0.3 ? 0xccaa22 : 0xcc2222;
    g.fillStyle(hpColor, alpha);
    g.fillRect(-AGENT_R, AGENT_R + 2, Math.floor(AGENT_R * 2 * hpRatio), 2);

    // Fighting ring
    if (a.action === 'fighting') {
      g.lineStyle(2, 0xff3300, 0.8);
      g.strokeCircle(0, 0, AGENT_R + 3);
    }
  }
}
