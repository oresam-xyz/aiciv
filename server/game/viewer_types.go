package game

// Viewer protocol types — struct-based JSON serialization for viewer WebSocket messages.
// These mirror the TypeScript interfaces in viewer/src/types.ts.

type ViewerSnapshot struct {
	Type      string           `json:"type"`
	Tick      int64            `json:"tick"`
	Time      ViewerTimeInfo   `json:"time"`
	Chunks    []ViewerChunk    `json:"chunks"`
	Agents    []ViewerAgent    `json:"agents"`
	Resources []ViewerResource `json:"resources"`
	Buildings []ViewerBuilding `json:"buildings"`
	Items     []ViewerItem     `json:"items"`
	Factions  []ViewerFaction  `json:"factions"`
	ChatLog   []ViewerChatMsg  `json:"chat_log"`
}

type ViewerDelta struct {
	Type           string           `json:"type"`
	Tick           int64            `json:"tick"`
	Time           ViewerTimeInfo   `json:"time"`
	NewChunks      []ViewerChunk    `json:"new_chunks,omitempty"`
	AgentUpdates   []ViewerAgent    `json:"agent_updates,omitempty"`
	Events         []ViewerEvent    `json:"events,omitempty"`
	Chat           []ViewerChatMsg  `json:"chat,omitempty"`
	FactionUpdates []ViewerFaction      `json:"faction_updates,omitempty"`
	BlockUpdates   []ViewerBlockUpdate `json:"block_updates,omitempty"`
	RemovedIDs     []string            `json:"removed_ids,omitempty"`
	Paused         bool                `json:"paused"`
	Speed          int                 `json:"speed"`
}

type ViewerTimeInfo struct {
	Hour    float64 `json:"hour"`
	Day     int     `json:"day"`
	Weather string  `json:"weather"`
}

type ViewerChunk struct {
	CX     int           `json:"cx"`
	CY     int           `json:"cy"`
	Tiles  []int         `json:"tiles"`
	Blocks []ViewerBlock `json:"blocks,omitempty"`
}

type ViewerBlock struct {
	TX   int     `json:"tx"`
	TY   int     `json:"ty"`
	Type string  `json:"type"`
	HP   float64 `json:"hp"`
}

type ViewerBlockUpdate struct {
	WX      int     `json:"wx"`
	WY      int     `json:"wy"`
	Type    string  `json:"type,omitempty"`
	HP      float64 `json:"hp,omitempty"`
	Removed bool    `json:"removed,omitempty"`
}

type ViewerAgent struct {
	ID        string                  `json:"id"`
	Name      string                  `json:"name"`
	Position  Vec2                    `json:"position"`
	Health    float64                 `json:"health"`
	MaxHealth float64                 `json:"max_health"`
	Hunger    float64                 `json:"hunger"`
	Thirst    float64                 `json:"thirst"`
	Energy    float64                 `json:"energy"`
	IsOnline  bool                    `json:"is_online"`
	Speaking  string                  `json:"speaking,omitempty"`
	Action    string                  `json:"action,omitempty"`
	Inventory []ViewerInventoryItem   `json:"inventory,omitempty"`
	Equipment AgentEquipment          `json:"equipment"`
	FactionID string                  `json:"faction_id,omitempty"`
	Skills    map[string]int          `json:"skills,omitempty"`
	NPCType       string               `json:"npc_type,omitempty"`
	Thought       string               `json:"thought,omitempty"`
	Goal          string               `json:"goal,omitempty"`
	Role          string               `json:"role,omitempty"`
	Personality   map[string]string    `json:"personality,omitempty"`
	Relationships []ViewerRelationship `json:"relationships,omitempty"`
	RecentHistory []string             `json:"recent_history,omitempty"`
}

type ViewerRelationship struct {
	AgentName string  `json:"agent_name"`
	Trust     float64 `json:"trust"`
}

type ViewerInventoryItem struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

type ViewerResource struct {
	ID       string  `json:"id"`
	Type     string  `json:"type"`
	Position Vec2    `json:"position"`
	Quantity float64 `json:"quantity"`
	Depleted bool    `json:"depleted"`
}

type ViewerBuilding struct {
	ID            string  `json:"id"`
	Type          string  `json:"type"`
	Position      Vec2    `json:"position"`
	OwnerID       string  `json:"owner_id"`
	FactionID     string  `json:"faction_id,omitempty"`
	HP            float64 `json:"hp"`
	MaxHP         float64 `json:"max_hp"`
	BuildProgress float64 `json:"build_progress"`
	FarmCrop      string  `json:"farm_crop,omitempty"`
	FarmProgress  float64 `json:"farm_progress,omitempty"`
}

type ViewerItem struct {
	ID       string `json:"id"`
	Item     string `json:"item"`
	Count    int    `json:"count"`
	Position Vec2   `json:"position"`
}

type ViewerFaction struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	LeaderID  string            `json:"leader_id"`
	Members   []string          `json:"members"`
	Color     string            `json:"color"`
	Diplomacy map[string]string `json:"diplomacy"`
	Founded   int64             `json:"founded"`
}

type ViewerChatMsg struct {
	FromID   string `json:"from_id"`
	FromName string `json:"from_name"`
	Text     string `json:"text"`
	Tick     int64  `json:"tick"`
	Position *Vec2  `json:"position,omitempty"`
}

type ViewerEvent struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Tick        int64  `json:"tick"`
	Position    *Vec2  `json:"position,omitempty"`
}

// OracleCommentary is sent by the oracle and broadcast to all viewers.
type OracleCommentary struct {
	Type      string `json:"type"`            // "oracle_commentary"
	Text      string `json:"text"`
	EventType string `json:"event_type"`      // "major_event" | "periodic" | "intervention"
	Dramatic  bool   `json:"dramatic"`
	Audio     string `json:"audio,omitempty"` // base64 WAV, optional
	Tick      int64  `json:"tick"`
}
