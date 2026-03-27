import type {
  AgentData, BuildingData, ChunkData, FactionData,
  GroundItemData, ResourceData, ChatMsg, WorldTime, DeltaMsg, SnapshotMsg
} from './types';
import { bus, Evt } from './events/EventBus';
import { ChunkIndex, worldToChunkKey } from './spatial/ChunkIndex';

export class WorldState {
  tick = 0;
  time: WorldTime = { hour: 0, day: 0, weather: 'clear' };
  paused = false;
  speed = 1;

  chunks = new Map<string, ChunkData>();
  agents = new Map<string, AgentData>();
  resources = new Map<string, ResourceData>();
  buildings = new Map<string, BuildingData>();
  items = new Map<string, GroundItemData>();
  factions = new Map<string, FactionData>();
  blocks = new Map<string, { type: string; hp: number }>();
  chatLog: ChatMsg[] = [];

  /** Spatial index for all positioned entities. */
  index = new ChunkIndex();

  // Chat callback kept for main.ts HUD (simple, no need to route through bus)
  onChat?: (msg: ChatMsg) => void;

  applySnapshot(snap: SnapshotMsg) {
    this.tick = snap.tick;
    this.time = snap.time;

    // Clear everything
    this.chunks.clear();
    this.blocks.clear();
    this.agents.clear();
    this.resources.clear();
    this.buildings.clear();
    this.items.clear();
    this.factions.clear();
    this.index.clear();

    // Chunks
    for (const c of snap.chunks) {
      this.chunks.set(chunkKey(c.cx, c.cy), c);
      if (c.blocks) {
        for (const b of c.blocks) {
          const wx = c.cx * 32 + b.tx;
          const wy = c.cy * 32 + b.ty;
          this.blocks.set(blockKey(wx, wy), { type: b.type, hp: b.hp });
        }
      }
    }

    // Agents
    for (const a of snap.agents) {
      this.agents.set(a.id, a);
      this.index.upsert(a.id, a.position.x, a.position.y);
    }

    // Resources
    for (const r of snap.resources) {
      this.resources.set(r.id, r);
      this.index.upsert(r.id, r.position.x, r.position.y);
    }

    // Buildings
    for (const b of snap.buildings) {
      this.buildings.set(b.id, b);
      this.index.upsert(b.id, b.position.x, b.position.y);
    }

    // Items
    for (const it of snap.items) {
      this.items.set(it.id, it);
      this.index.upsert(it.id, it.position.x, it.position.y);
    }

    // Factions
    for (const f of snap.factions) {
      this.factions.set(f.id, f);
    }

    this.chatLog = snap.chat_log.slice(-100);

    // Single event — renderers rebuild from state maps
    bus.emit(Evt.Snapshot);
  }

  applyDelta(delta: DeltaMsg) {
    this.tick = delta.tick;
    if (delta.paused !== undefined) this.paused = delta.paused;
    if (delta.speed !== undefined) this.speed = delta.speed;

    // ── Time diffing ──────────────────────────────────────────────────
    const prevHour = Math.floor(this.time.hour);
    const prevWeather = this.time.weather;
    this.time = delta.time;
    const hourChanged = Math.floor(delta.time.hour) !== prevHour;
    const weatherChanged = delta.time.weather !== prevWeather;
    if (hourChanged || weatherChanged) {
      bus.emit(Evt.TimeChanged, {
        hour: delta.time.hour, day: delta.time.day, weather: delta.time.weather,
        hourChanged, weatherChanged,
      });
    }

    // ── Chunks (deduplicate — server sends ALL near-agent chunks) ────
    if (delta.new_chunks) {
      for (const c of delta.new_chunks) {
        const key = chunkKey(c.cx, c.cy);
        if (this.chunks.has(key)) continue; // already loaded, skip
        this.chunks.set(key, c);
        if (c.blocks) {
          for (const b of c.blocks) {
            const wx = c.cx * 32 + b.tx;
            const wy = c.cy * 32 + b.ty;
            this.blocks.set(blockKey(wx, wy), { type: b.type, hp: b.hp });
          }
        }
        bus.emit(Evt.ChunkAdded, c);
      }
    }

    // ── Block updates (per-block events with chunk key) ──────────────
    if (delta.block_updates) {
      for (const bu of delta.block_updates) {
        const key = blockKey(bu.wx, bu.wy);
        const ck = worldToChunkKey(bu.wx, bu.wy);
        if (bu.removed) {
          this.blocks.delete(key);
          bus.emit(Evt.BlockRemoved, { wx: bu.wx, wy: bu.wy, chunkKey: ck });
        } else if (bu.type) {
          this.blocks.set(key, { type: bu.type, hp: bu.hp ?? 0 });
          bus.emit(Evt.BlockChanged, { wx: bu.wx, wy: bu.wy, chunkKey: ck, type: bu.type, hp: bu.hp ?? 0 });
        }
      }
    }

    // ── Agent updates (diff against previous state) ──────────────────
    if (delta.agent_updates) {
      const seenIds = new Set<string>();
      for (const a of delta.agent_updates) {
        seenIds.add(a.id);
        const prev = this.agents.get(a.id);
        this.agents.set(a.id, a);
        const { oldKey, newKey } = this.index.upsert(a.id, a.position.x, a.position.y);

        if (!prev) {
          bus.emit(Evt.AgentAdded, { agent: a, chunkKey: newKey });
        } else if (
          prev.position.x !== a.position.x ||
          prev.position.y !== a.position.y
        ) {
          bus.emit(Evt.AgentMoved, { agent: a, oldChunkKey: oldKey, newChunkKey: newKey });
        } else if (agentRenderChanged(prev, a)) {
          bus.emit(Evt.AgentState, { agent: a, chunkKey: newKey });
        }
        // else: identical — no event, no render work
      }
    }

    // ── Resource updates (server rarely sends these but handle anyway) ─
    if (delta.resource_updates) {
      for (const r of delta.resource_updates) {
        const isNew = !this.resources.has(r.id);
        this.resources.set(r.id, r);
        this.index.upsert(r.id, r.position.x, r.position.y);
        bus.emit(isNew ? Evt.ResourceAdded : Evt.ResourceAdded, { resource: r, chunkKey: worldToChunkKey(r.position.x, r.position.y) });
      }
    }

    // ── Building updates ──────────────────────────────────────────────
    if (delta.build_updates) {
      for (const b of delta.build_updates) {
        const isNew = !this.buildings.has(b.id);
        this.buildings.set(b.id, b);
        this.index.upsert(b.id, b.position.x, b.position.y);
        bus.emit(isNew ? Evt.BuildingAdded : Evt.BuildingUpdated, { building: b, chunkKey: worldToChunkKey(b.position.x, b.position.y) });
      }
    }

    // ── Item updates ──────────────────────────────────────────────────
    if (delta.item_updates) {
      for (const it of delta.item_updates) {
        const isNew = !this.items.has(it.id);
        this.items.set(it.id, it);
        this.index.upsert(it.id, it.position.x, it.position.y);
        bus.emit(isNew ? Evt.ItemAdded : Evt.ItemAdded, { item: it, chunkKey: worldToChunkKey(it.position.x, it.position.y) });
      }
    }

    // ── Removals ──────────────────────────────────────────────────────
    if (delta.removed_ids) {
      for (const id of delta.removed_ids) {
        const ck = this.index.remove(id);
        if (this.agents.has(id)) {
          this.agents.delete(id);
          bus.emit(Evt.AgentRemoved, { id, chunkKey: ck });
        } else if (this.resources.has(id)) {
          this.resources.delete(id);
          bus.emit(Evt.ResourceRemoved, { id, chunkKey: ck });
        } else if (this.buildings.has(id)) {
          this.buildings.delete(id);
          bus.emit(Evt.BuildingRemoved, { id, chunkKey: ck });
        } else if (this.items.has(id)) {
          this.items.delete(id);
          bus.emit(Evt.ItemRemoved, { id, chunkKey: ck });
        }
      }
    }

    // ── Factions ──────────────────────────────────────────────────────
    if (delta.faction_updates) {
      for (const f of delta.faction_updates) {
        this.factions.set(f.id, f);
      }
    }

    // ── Chat ──────────────────────────────────────────────────────────
    if (delta.chat) {
      for (const m of delta.chat) {
        this.chatLog.push(m);
        this.onChat?.(m);
      }
      if (this.chatLog.length > 200) this.chatLog = this.chatLog.slice(-200);
    }
  }

  getTileAt(wx: number, wy: number): number {
    const cx = Math.floor(wx / 32);
    const cy = Math.floor(wy / 32);
    const chunk = this.chunks.get(chunkKey(cx, cy));
    if (!chunk) return -1;
    const tx = ((wx % 32) + 32) % 32;
    const ty = ((wy % 32) + 32) % 32;
    return chunk.tiles[ty * 32 + tx] ?? -1;
  }
}

/** Check if render-relevant agent fields changed (excluding position). */
function agentRenderChanged(prev: AgentData, next: AgentData): boolean {
  return (
    prev.health !== next.health ||
    prev.is_online !== next.is_online ||
    prev.speaking !== next.speaking ||
    prev.action !== next.action ||
    prev.faction_id !== next.faction_id ||
    prev.npc_type !== next.npc_type ||
    prev.equipment?.weapon !== next.equipment?.weapon ||
    prev.equipment?.tool !== next.equipment?.tool
  );
}

function chunkKey(cx: number, cy: number): string {
  return `${cx},${cy}`;
}

function blockKey(wx: number, wy: number): string {
  return `${wx},${wy}`;
}
