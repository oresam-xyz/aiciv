import Phaser from 'phaser';
import { bus, Evt } from '../events/EventBus';
import { state } from '../state';
import type { AgentData } from '../types';

const TILE_PX = 16;
const AGENT_R = 5;

interface LabelEntry {
  label: Phaser.GameObjects.Text;
  bubble: { bg: Phaser.GameObjects.Graphics; text: Phaser.GameObjects.Text } | null;
  lastSpeaking: string;
  lastName: string;
}

export class LabelManager {
  private active = new Map<string, LabelEntry>();
  private labelPool: Phaser.GameObjects.Text[] = [];
  private bubblePool: { bg: Phaser.GameObjects.Graphics; text: Phaser.GameObjects.Text }[] = [];

  constructor(private scene: Phaser.Scene) {
    bus.on(Evt.AgentAdded, this.onAgentAdded, this);
    bus.on(Evt.AgentMoved, this.onAgentMoved, this);
    bus.on(Evt.AgentState, this.onAgentState, this);
    bus.on(Evt.AgentRemoved, this.onAgentRemoved, this);
    bus.on(Evt.Snapshot, this.onSnapshot, this);
    bus.on(Evt.VisibleChunksChanged, this.onVisibilityChanged, this);
  }

  private onSnapshot() {
    // Return all to pool
    for (const [, entry] of this.active) this.deactivate(entry);
    this.active.clear();

    // Create labels for all agents
    for (const a of state.agents.values()) {
      this.createLabel(a);
    }
  }

  private onAgentAdded(payload: { agent: AgentData }) {
    if (this.active.has(payload.agent.id)) return;
    this.createLabel(payload.agent);
  }

  private onAgentMoved(payload: { agent: AgentData }) {
    const entry = this.active.get(payload.agent.id);
    if (!entry) { this.createLabel(payload.agent); return; }
    this.positionLabel(entry, payload.agent);
  }

  private onAgentState(payload: { agent: AgentData }) {
    const a = payload.agent;
    const entry = this.active.get(a.id);
    if (!entry) { this.createLabel(a); return; }

    // Update name if changed
    if (a.name !== entry.lastName) {
      entry.label.setText(a.name);
      entry.lastName = a.name;
    }
    entry.label.setAlpha(a.is_online ? 1 : 0.4);

    // Update speech bubble
    const speaking = (a.speaking && a.speaking.trim()) ? a.speaking : '';
    if (speaking !== entry.lastSpeaking) {
      if (speaking) {
        this.showBubble(entry, a);
      } else {
        this.hideBubble(entry);
      }
      entry.lastSpeaking = speaking;
    }
  }

  private onAgentRemoved(payload: { id: string }) {
    const entry = this.active.get(payload.id);
    if (!entry) return;
    this.deactivate(entry);
    this.active.delete(payload.id);
  }

  private onVisibilityChanged(payload: { all: Set<string> }) {
    for (const [id, entry] of this.active) {
      const ck = state.index.getChunk(id);
      const vis = ck ? payload.all.has(ck) : false;
      entry.label.setVisible(vis);
      if (entry.bubble) {
        entry.bubble.bg.setVisible(vis);
        entry.bubble.text.setVisible(vis);
      }
    }
  }

  // ─── Internal ──────────────────────────────────────────────────────

  private createLabel(a: AgentData) {
    let label = this.labelPool.pop();
    if (!label) {
      label = this.scene.add.text(0, 0, '', {
        fontSize: '8px',
        fontFamily: 'Courier New',
        color: '#ffffff',
        stroke: '#000000',
        strokeThickness: 2,
        resolution: 2,
      }).setDepth(50);
    }
    label.setText(a.name);
    label.setAlpha(a.is_online ? 1 : 0.4);
    label.setVisible(true);

    const entry: LabelEntry = {
      label,
      bubble: null,
      lastSpeaking: '',
      lastName: a.name,
    };

    this.positionLabel(entry, a);

    // Handle initial speech
    const speaking = (a.speaking && a.speaking.trim()) ? a.speaking : '';
    if (speaking) {
      this.showBubble(entry, a);
      entry.lastSpeaking = speaking;
    }

    this.active.set(a.id, entry);
  }

  private positionLabel(entry: LabelEntry, a: AgentData) {
    const px = a.position.x * TILE_PX;
    const py = a.position.y * TILE_PX;
    entry.label.setPosition(px - entry.label.width / 2, py - AGENT_R - 10);

    if (entry.bubble) {
      this.positionBubble(entry.bubble, px, py);
    }
  }

  private showBubble(entry: LabelEntry, a: AgentData) {
    if (!entry.bubble) {
      entry.bubble = this.bubblePool.pop() ?? {
        bg: this.scene.add.graphics().setDepth(60),
        text: this.scene.add.text(0, 0, '', {
          fontSize: '8px',
          fontFamily: 'Courier New',
          color: '#111111',
          wordWrap: { width: 80 },
          resolution: 2,
        }).setDepth(61),
      };
    }

    const maxLen = 60;
    const speaking = a.speaking ?? '';
    const displayText = speaking.length > maxLen ? speaking.slice(0, maxLen) + '\u2026' : speaking;
    entry.bubble.text.setText(displayText);
    entry.bubble.bg.setVisible(true);
    entry.bubble.text.setVisible(true);

    const px = a.position.x * TILE_PX;
    const py = a.position.y * TILE_PX;
    this.positionBubble(entry.bubble, px, py);
  }

  private positionBubble(bubble: { bg: Phaser.GameObjects.Graphics; text: Phaser.GameObjects.Text }, px: number, py: number) {
    const tw = bubble.text.width + 6;
    const th = bubble.text.height + 4;
    const bx = px - tw / 2;
    const by = py - AGENT_R - 14 - th;
    bubble.text.setPosition(bx + 3, by + 2);
    bubble.bg.clear();
    bubble.bg.fillStyle(0xf0ead0, 0.92);
    bubble.bg.fillRoundedRect(bx, by, tw, th, 3);
    bubble.bg.lineStyle(1, 0x888855, 0.6);
    bubble.bg.strokeRoundedRect(bx, by, tw, th, 3);
  }

  private hideBubble(entry: LabelEntry) {
    if (!entry.bubble) return;
    entry.bubble.bg.clear();
    entry.bubble.bg.setVisible(false);
    entry.bubble.text.setText('');
    entry.bubble.text.setVisible(false);
    this.bubblePool.push(entry.bubble);
    entry.bubble = null;
  }

  private deactivate(entry: LabelEntry) {
    entry.label.setVisible(false);
    entry.label.setText('');
    this.labelPool.push(entry.label);
    if (entry.bubble) {
      this.hideBubble(entry);
    }
  }
}
