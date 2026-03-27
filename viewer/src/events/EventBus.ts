import Phaser from 'phaser';

/** Global event bus — all modules communicate through this singleton. */
export const bus = new Phaser.Events.EventEmitter();

/** Event name constants. */
export const Evt = {
  // Full state reset
  Snapshot: 'snapshot',

  // Chunks
  ChunkAdded: 'chunk:added',

  // Agents
  AgentAdded: 'agent:added',
  AgentMoved: 'agent:moved',
  AgentState: 'agent:state',
  AgentRemoved: 'agent:removed',

  // Resources
  ResourceAdded: 'resource:added',
  ResourceRemoved: 'resource:removed',

  // Buildings
  BuildingAdded: 'building:added',
  BuildingUpdated: 'building:updated',
  BuildingRemoved: 'building:removed',

  // Ground items
  ItemAdded: 'item:added',
  ItemRemoved: 'item:removed',

  // Blocks
  BlockChanged: 'block:changed',
  BlockRemoved: 'block:removed',

  // World state
  TimeChanged: 'time:changed',
  FactionUpdated: 'faction:updated',

  // Camera / visibility
  VisibleChunksChanged: 'visible:changed',
  SelectionChanged: 'selection:changed',
  FollowChanged: 'follow:changed',
} as const;
