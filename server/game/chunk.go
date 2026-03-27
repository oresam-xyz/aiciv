package game

// Chunk holds the static tile grid and resource nodes for a 32x32 section of the world.
type Chunk struct {
	Coord     ChunkCoord
	Tiles     [ChunkSize][ChunkSize]TileType
	Resources map[string]*ResourceNode // nodeID → node
	Buildings map[string]*Building     // buildingID → building (populated separately)
	Blocks    map[TileCoord]*Block     // placed blocks (freeform grid)
}

func (c *Chunk) TileAt(tx, ty int) TileType {
	if tx < 0 || tx >= ChunkSize || ty < 0 || ty >= ChunkSize {
		return TileGrass
	}
	return c.Tiles[ty][tx]
}

// ResourceNode is a harvestable/minable node in the world.
type ResourceNode struct {
	ID       string           `json:"id"`
	Type     ResourceNodeType `json:"type"`
	Position Vec2             `json:"position"`
	Quantity float64          `json:"quantity"`
	MaxQty   float64          `json:"max_qty"`
	ChunkKey ChunkCoord       `json:"chunk_key"`
	Depleted bool             `json:"depleted"`
}

func (r *ResourceNode) Deplete(amount float64) float64 {
	if amount > r.Quantity {
		amount = r.Quantity
	}
	r.Quantity -= amount
	if r.Quantity <= 0 {
		r.Quantity = 0
		r.Depleted = r.Type.RegrowthRate() == 0 // ores are permanently depleted
	}
	return amount
}

func (r *ResourceNode) Regrow(ticks int) {
	rate := r.Type.RegrowthRate()
	if rate <= 0 || r.Depleted {
		return
	}
	r.Quantity += rate * float64(ticks)
	if r.Quantity > r.MaxQty {
		r.Quantity = r.MaxQty
	}
}
