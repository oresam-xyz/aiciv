package game

import (
	"testing"
)

func TestTileAtBiomes(t *testing.T) {
	g := NewGenerator(42)

	// Sample many world positions and verify tile types are within valid range.
	positions := [][2]float64{
		{0, 0}, {100, 100}, {-50, 200}, {500, -300}, {1000, 1000},
	}
	for _, p := range positions {
		tile := g.tileAt(p[0], p[1])
		if int(tile) < 0 || int(tile) > int(TileFarmPlot) {
			t.Errorf("tileAt(%v,%v) = %d, out of valid range", p[0], p[1], tile)
		}
	}
}

func TestWorldToChunk(t *testing.T) {
	tests := []struct {
		wx, wy   float64
		wantCX int
		wantCY int
	}{
		{0, 0, 0, 0},
		{31, 31, 0, 0},
		{32, 0, 1, 0},
		{63, 63, 1, 1},
		{64, 64, 2, 2},
		{-1, -1, -1, -1},
		{-32, -32, -1, -1},
		{-33, 0, -2, 0},
	}
	for _, tt := range tests {
		cc := worldToChunk(tt.wx, tt.wy)
		if cc.CX != tt.wantCX || cc.CY != tt.wantCY {
			t.Errorf("worldToChunk(%v,%v) = {%d,%d}, want {%d,%d}",
				tt.wx, tt.wy, cc.CX, cc.CY, tt.wantCX, tt.wantCY)
		}
	}
}

func TestChunkOriginRoundtrip(t *testing.T) {
	coords := []ChunkCoord{{0, 0}, {1, 2}, {-1, -3}, {10, -5}}
	for _, cc := range coords {
		ox, oy := chunkOrigin(cc)
		back := worldToChunk(ox, oy)
		if back != cc {
			t.Errorf("chunkOrigin(%v) -> worldToChunk -> %v, want %v", cc, back, cc)
		}
	}
}

func TestGenerateChunkSize(t *testing.T) {
	g := NewGenerator(42)
	w := NewWorld(42)
	cc := ChunkCoord{5, 5}
	chunk := g.GenerateChunk(cc, w)

	if chunk.Coord != cc {
		t.Errorf("chunk coord = %v, want %v", chunk.Coord, cc)
	}

	// All tiles must be valid
	for ty := 0; ty < ChunkSize; ty++ {
		for tx := 0; tx < ChunkSize; tx++ {
			tile := chunk.Tiles[ty][tx]
			if int(tile) < 0 || int(tile) > int(TileFarmPlot) {
				t.Errorf("tile[%d][%d] = %d, out of valid range", ty, tx, tile)
			}
		}
	}

	if chunk.Resources == nil {
		t.Error("chunk.Resources is nil")
	}
}

func TestGenerateChunkDeterminism(t *testing.T) {
	// Same seed must produce identical chunks.
	g1 := NewGenerator(99)
	g2 := NewGenerator(99)
	w := NewWorld(99)

	cc := ChunkCoord{3, -2}
	c1 := g1.GenerateChunk(cc, w)
	c2 := g2.GenerateChunk(cc, w)

	for ty := 0; ty < ChunkSize; ty++ {
		for tx := 0; tx < ChunkSize; tx++ {
			if c1.Tiles[ty][tx] != c2.Tiles[ty][tx] {
				t.Fatalf("tiles differ at [%d][%d]: %v vs %v", ty, tx, c1.Tiles[ty][tx], c2.Tiles[ty][tx])
			}
		}
	}
}

func TestResourceDensityReasonable(t *testing.T) {
	g := NewGenerator(42)
	w := NewWorld(42)

	totalTiles := 0
	totalResources := 0

	// Sample several chunks
	for cx := -3; cx <= 3; cx++ {
		for cy := -3; cy <= 3; cy++ {
			chunk := g.GenerateChunk(ChunkCoord{cx, cy}, w)
			totalTiles += ChunkSize * ChunkSize
			totalResources += len(chunk.Resources)
		}
	}

	density := float64(totalResources) / float64(totalTiles)
	// Expect between 1% and 30% resource density
	if density < 0.01 {
		t.Errorf("resource density %.3f too low (< 1%%)", density)
	}
	if density > 0.30 {
		t.Errorf("resource density %.3f too high (> 30%%)", density)
	}
}
