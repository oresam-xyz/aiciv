const CHUNK_SZ = 32;

export function worldToChunkKey(wx: number, wy: number): string {
  return `${Math.floor(wx / CHUNK_SZ)},${Math.floor(wy / CHUNK_SZ)}`;
}

/**
 * Bidirectional spatial index: entity ID ↔ chunk key.
 * O(1) for upsert, remove, and per-chunk lookups.
 */
export class ChunkIndex {
  private chunkEntities = new Map<string, Set<string>>();
  private entityChunk = new Map<string, string>();

  /** Add or move an entity. Returns old/new chunk keys and whether it moved. */
  upsert(id: string, wx: number, wy: number): { oldKey: string | null; newKey: string; moved: boolean } {
    const newKey = worldToChunkKey(wx, wy);
    const oldKey = this.entityChunk.get(id) ?? null;

    if (oldKey === newKey) return { oldKey, newKey, moved: false };

    // Remove from old chunk
    if (oldKey !== null) {
      const set = this.chunkEntities.get(oldKey);
      if (set) {
        set.delete(id);
        if (set.size === 0) this.chunkEntities.delete(oldKey);
      }
    }

    // Add to new chunk
    let set = this.chunkEntities.get(newKey);
    if (!set) {
      set = new Set();
      this.chunkEntities.set(newKey, set);
    }
    set.add(id);
    this.entityChunk.set(id, newKey);

    return { oldKey, newKey, moved: oldKey !== null };
  }

  /** Remove an entity. Returns its former chunk key, or null. */
  remove(id: string): string | null {
    const key = this.entityChunk.get(id);
    if (key === undefined) return null;
    this.entityChunk.delete(id);
    const set = this.chunkEntities.get(key);
    if (set) {
      set.delete(id);
      if (set.size === 0) this.chunkEntities.delete(key);
    }
    return key;
  }

  /** Get the chunk key for an entity, or undefined. */
  getChunk(id: string): string | undefined {
    return this.entityChunk.get(id);
  }

  /** Get all entity IDs in a chunk. */
  entitiesInChunk(chunkKey: string): Set<string> | undefined {
    return this.chunkEntities.get(chunkKey);
  }

  /** Clear all entries. */
  clear(): void {
    this.chunkEntities.clear();
    this.entityChunk.clear();
  }
}
