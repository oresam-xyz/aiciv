export interface Vec2 { x: number; y: number }

export interface BlockData {
  tx: number; ty: number; type: string; hp: number;
}

export interface BlockUpdate {
  wx: number; wy: number; type?: string; hp?: number; removed?: boolean;
}

export interface ChunkData {
  cx: number; cy: number;
  tiles: number[]; // flat [y*32+x] integer tile type codes
  blocks?: BlockData[];
}

export interface AgentData {
  id: string; name: string;
  position: Vec2;
  health: number; max_health: number;
  hunger: number; thirst: number; energy: number;
  faction_id?: string;
  is_online: boolean;
  speaking?: string;
  action?: string;
  equipment: { weapon?: string; helmet?: string; chest?: string; legs?: string; tool?: string; };
  inventory?: { item: string; count: number }[];
  skills?: Record<string, number>;
  npc_type?: string;
  thought?: string;
  goal?: string;
  role?: string;
  personality?: Record<string, string>;
  relationships?: { agent_name: string; trust: number }[];
  recent_history?: string[];
}

export interface ResourceData {
  id: string; type: string;
  position: Vec2;
  quantity: number; depleted: boolean;
}

export interface BuildingData {
  id: string; type: string;
  position: Vec2;
  owner_id: string; faction_id?: string;
  hp: number; max_hp: number;
  build_progress: number;
  farm_crop?: string;
  farm_progress?: number;
}

export interface GroundItemData {
  id: string; item: string; count: number;
  position: Vec2;
}

export interface FactionData {
  id: string; name: string;
  leader_id?: string;
  members: string[];
  color: string;
  diplomacy: Record<string, string>;
  founded?: number;
}

export interface ChatMsg {
  from_id: string; from_name: string;
  text: string; tick: number;
  position?: Vec2;
}

export interface WorldTime {
  hour: number; day: number; weather: string;
}

export interface WorldEvent {
  type: string; description: string; tick: number;
  position?: Vec2;
}

export interface SnapshotMsg {
  type: 'snapshot';
  tick: number;
  time: WorldTime;
  chunks: ChunkData[];
  agents: AgentData[];
  resources: ResourceData[];
  buildings: BuildingData[];
  items: GroundItemData[];
  factions: FactionData[];
  chat_log: ChatMsg[];
}

export interface DeltaMsg {
  type: 'delta';
  tick: number;
  time: WorldTime;
  new_chunks?: ChunkData[];
  agent_updates?: AgentData[];
  resource_updates?: ResourceData[];
  build_updates?: BuildingData[];
  item_updates?: GroundItemData[];
  removed_ids?: string[];
  faction_updates?: FactionData[];
  block_updates?: BlockUpdate[];
  events?: WorldEvent[];
  chat?: ChatMsg[];
  paused?: boolean;
  speed?: number;
}

export interface OracleCommentaryMsg {
  type: 'oracle_commentary';
  text: string;
  event_type: 'major_event' | 'periodic' | 'intervention';
  dramatic: boolean;
  audio?: string; // base64 WAV
  tick: number;
}
