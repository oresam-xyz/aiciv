package game

// Building is a placed structure in the world
type Building struct {
	ID            string         `json:"id"`
	Type          BuildingType   `json:"type"`
	Position      Vec2           `json:"position"`
	OwnerID       string         `json:"owner_id"`
	FactionID     string         `json:"faction_id"`
	HP            float64        `json:"hp"`
	MaxHP         float64        `json:"max_hp"`
	ChunkKey      ChunkCoord     `json:"chunk_key"`
	Inventory     map[string]int `json:"inventory,omitempty"`
	FarmProgress  float64        `json:"farm_progress,omitempty"`
	FarmCrop      string         `json:"farm_crop,omitempty"`
	BuildProgress float64        `json:"build_progress"`
}

func NewBuilding(id string, bt BuildingType, pos Vec2, ownerID, factionID string, chunkKey ChunkCoord) *Building {
	def := Buildings[bt]
	return &Building{
		ID:            id,
		Type:          bt,
		Position:      pos,
		OwnerID:       ownerID,
		FactionID:     factionID,
		HP:            def.HP,
		MaxHP:         def.HP,
		ChunkKey:      chunkKey,
		Inventory:     make(map[string]int),
		BuildProgress: 0,
	}
}

func (b *Building) IsComplete() bool {
	return b.BuildProgress >= 1.0
}

func (b *Building) Name() string {
	return Buildings[b.Type].Name
}

func (b *Building) Provides() string {
	return Buildings[b.Type].Provides
}

func (b *Building) IsPassable() bool {
	return Buildings[b.Type].IsPassable
}

// GroundItem is an item dropped on the world floor
type GroundItem struct {
	ID        string     `json:"id"`
	Item      string     `json:"item"`
	Count     int        `json:"count"`
	Position  Vec2       `json:"position"`
	ChunkKey  ChunkCoord `json:"chunk_key"`
	DroppedAt int64      `json:"dropped_at"`
}
