package game

import (
	"math/rand"
)

const (
	ChunkSize  = 32  // tiles per chunk side
	TileSize   = 1.0 // world units per tile
)

type ChunkCoord struct {
	CX int `json:"cx"`
	CY int `json:"cy"`
}

func worldToChunk(wx, wy float64) ChunkCoord {
	cx := int(wx) / ChunkSize
	cy := int(wy) / ChunkSize
	if wx < 0 {
		cx = (int(wx) - ChunkSize + 1) / ChunkSize
	}
	if wy < 0 {
		cy = (int(wy) - ChunkSize + 1) / ChunkSize
	}
	return ChunkCoord{cx, cy}
}

func chunkOrigin(cc ChunkCoord) (float64, float64) {
	return float64(cc.CX * ChunkSize), float64(cc.CY * ChunkSize)
}

type Generator struct {
	seed       int64
	elevation  *NoiseGen
	moisture   *NoiseGen
	temperature *NoiseGen
	variation  *NoiseGen
	oreNoise   *NoiseGen
	rng        *rand.Rand
}

func NewGenerator(seed int64) *Generator {
	return &Generator{
		seed:        seed,
		elevation:   NewNoiseGen(seed),
		moisture:    NewNoiseGen(seed + 1),
		temperature: NewNoiseGen(seed + 2),
		variation:   NewNoiseGen(seed + 3),
		oreNoise:    NewNoiseGen(seed + 4),
		rng:         rand.New(rand.NewSource(seed)),
	}
}

func (g *Generator) GenerateChunk(cc ChunkCoord, world *World) *Chunk {
	ox, oy := chunkOrigin(cc)
	chunk := &Chunk{
		Coord:     cc,
		Tiles:     [ChunkSize][ChunkSize]TileType{},
		Resources: make(map[string]*ResourceNode),
	}

	rng := rand.New(rand.NewSource(g.seed + int64(cc.CX)*73856093 + int64(cc.CY)*19349663))

	for ty := 0; ty < ChunkSize; ty++ {
		for tx := 0; tx < ChunkSize; tx++ {
			wx := ox + float64(tx) + 0.5
			wy := oy + float64(ty) + 0.5
			tileType := g.tileAt(wx, wy)
			chunk.Tiles[ty][tx] = tileType
			// Place resources based on tile type
			g.maybeSpawnResource(chunk, tx, ty, wx, wy, tileType, rng, world)
		}
	}

	return chunk
}

func (g *Generator) tileAt(wx, wy float64) TileType {
	scale := 0.003
	elev := g.elevation.OctaveNoise(wx*scale, wy*scale, 6, 0.5, 2.0)
	moist := g.moisture.OctaveNoise(wx*scale*1.3, wy*scale*1.3, 4, 0.6, 2.0)
	temp := g.temperature.OctaveNoise(wx*scale*0.8, wy*scale*0.8, 3, 0.5, 2.0)

	// Normalise to [0,1]
	e := noiseToUnit(elev)
	m := noiseToUnit(moist)
	t := noiseToUnit(temp)

	// Deep water
	if e < 0.25 {
		return TileDeepWater
	}
	// Shallow water / coast
	if e < 0.35 {
		return TileWater
	}
	// Mountain peaks
	if e > 0.80 {
		if t < 0.35 {
			return TileSnow
		}
		return TileMountain
	}
	// High elevation without peaks → rocky/stone
	if e > 0.70 {
		return TileMountain
	}

	// Beach/sand near water
	if e < 0.40 {
		return TileSand
	}

	// Desert: hot and dry
	if t > 0.70 && m < 0.35 {
		return TileDesert
	}
	// Snow: cold
	if t < 0.25 {
		return TileSnow
	}
	// Forest: moderate-high moisture
	if m > 0.55 && e > 0.42 {
		return TileForest
	}
	// Default: grassland
	return TileGrass
}

func (g *Generator) maybeSpawnResource(chunk *Chunk, tx, ty int, wx, wy float64, tile TileType, rng *rand.Rand, world *World) {
	// Ore detection via noise threshold
	oreScale := 0.015
	oreVal := noiseToUnit(g.oreNoise.OctaveNoise(wx*oreScale, wy*oreScale, 2, 0.5, 2.0))

	// Spawn at most one resource per tile, with reduced densities
	switch tile {
	case TileForest:
		r := rng.Float64()
		if r < 0.18 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceTree, rng, world)
		} else if r < 0.26 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceGrass, rng, world)
		}
	case TileGrass:
		r := rng.Float64()
		switch {
		case r < 0.015:
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceBerryBush, rng, world)
		case r < 0.025:
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceMushroom, rng, world)
		case r < 0.030:
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceRock, rng, world)
		case r < 0.033:
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceFlint, rng, world)
		case r < 0.213:
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceGrass, rng, world)
		case oreVal > 0.78:
			g.spawnShallowOre(chunk, tx, ty, wx, wy, oreVal, rng, world)
		}
	case TileSand:
		if rng.Float64() < 0.008 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceClayDeposit, rng, world)
		}
	case TileMountain:
		r := rng.Float64()
		if r < 0.08 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceRock, rng, world)
		} else if oreVal > 0.65 {
			g.spawnMountainOre(chunk, tx, ty, wx, wy, oreVal, rng, world)
		}
	case TileSnow:
		if rng.Float64() < 0.02 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceRock, rng, world)
		}
	case TileWater:
		if rng.Float64() < 0.012 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceFishingSpot, rng, world)
		}
	case TileDesert:
		r := rng.Float64()
		if r < 0.008 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceFlint, rng, world)
		} else if r < 0.012 {
			g.spawnNode(chunk, tx, ty, wx, wy, ResourceClayDeposit, rng, world)
		}
	}

	// Rare water springs
	if (tile == TileGrass || tile == TileSand) && rng.Float64() < 0.002 {
		g.spawnNode(chunk, tx, ty, wx, wy, ResourceWaterSpring, rng, world)
	}
}

func (g *Generator) spawnShallowOre(chunk *Chunk, tx, ty int, wx, wy, oreVal float64, rng *rand.Rand, world *World) {
	var nodeType ResourceNodeType
	switch {
	case oreVal > 0.90:
		nodeType = ResourceIronOre
	case oreVal > 0.85:
		nodeType = ResourceCopperOre
	case oreVal > 0.80:
		nodeType = ResourceCoalSeam
	case oreVal > 0.75:
		nodeType = ResourceTinOre
	default:
		nodeType = ResourceFlint
	}
	g.spawnNode(chunk, tx, ty, wx, wy, nodeType, rng, world)
}

func (g *Generator) spawnMountainOre(chunk *Chunk, tx, ty int, wx, wy, oreVal float64, rng *rand.Rand, world *World) {
	var nodeType ResourceNodeType
	switch {
	case oreVal > 0.95:
		nodeType = ResourceGoldOre
	case oreVal > 0.88:
		nodeType = ResourceObsidian
	case oreVal > 0.80:
		nodeType = ResourceIronOre
	case oreVal > 0.72:
		nodeType = ResourceCopperOre
	default:
		nodeType = ResourceCoalSeam
	}
	g.spawnNode(chunk, tx, ty, wx, wy, nodeType, rng, world)
}

func (g *Generator) spawnNode(chunk *Chunk, tx, ty int, wx, wy float64, nodeType ResourceNodeType, rng *rand.Rand, world *World) {
	id := world.nextID()
	node := &ResourceNode{
		ID:       id,
		Type:     nodeType,
		Position: Vec2{wx, wy},
		Quantity: nodeType.MaxQuantity() * (0.6 + rng.Float64()*0.4),
		MaxQty:   nodeType.MaxQuantity(),
		ChunkKey: chunk.Coord,
	}
	chunk.Resources[id] = node
}
