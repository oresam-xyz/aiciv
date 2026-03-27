package game

// TileCoord identifies a tile within a chunk (0-31, 0-31).
type TileCoord struct {
	TX int `json:"tx"`
	TY int `json:"ty"`
}

// Block is a player-placed block on the world grid.
type Block struct {
	Type      BlockType `json:"type"`
	OwnerID   string    `json:"owner_id"`
	FactionID string    `json:"faction_id"`
	HP        float64   `json:"hp"`
	PlacedAt  int64     `json:"placed_at"`
}

// BlockChange records a block placement or removal for viewer deltas.
type BlockChange struct {
	WX    int    `json:"wx"`
	WY    int    `json:"wy"`
	Block *Block `json:"block,omitempty"` // nil = removed
}
