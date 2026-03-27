package game

import "math"

// spatialGridCellSize must be >= max effective vision radius (VisionRadius * max role bonus = 20 * 1.25 = 25).
// Using 32 (= ChunkSize) gives a clean alignment.
const spatialGridCellSize = 32

// SpatialCell is an integer grid coordinate.
type SpatialCell struct{ X, Y int }

func toSpatialCell(pos Vec2) SpatialCell {
	return SpatialCell{
		X: int(math.Floor(pos.X / spatialGridCellSize)),
		Y: int(math.Floor(pos.Y / spatialGridCellSize)),
	}
}

// initSpatialGrid (re)builds the spatial index from w.Agents.
// Must be called with the world lock held (or before concurrent access begins).
func (w *World) initSpatialGrid() {
	w.spatialGrid = make(map[SpatialCell]map[string]struct{})
	w.agentCell = make(map[string]SpatialCell)
	for id, a := range w.Agents {
		w.insertSpatialGrid(id, a.Position)
	}
}

// insertSpatialGrid adds id at pos without checking for an existing entry.
func (w *World) insertSpatialGrid(id string, pos Vec2) {
	cell := toSpatialCell(pos)
	if w.spatialGrid[cell] == nil {
		w.spatialGrid[cell] = make(map[string]struct{})
	}
	w.spatialGrid[cell][id] = struct{}{}
	w.agentCell[id] = cell
}

// updateSpatialGrid moves id to the cell for pos (no-op if cell unchanged).
// Must be called with the world lock held.
func (w *World) updateSpatialGrid(id string, pos Vec2) {
	newCell := toSpatialCell(pos)
	if oldCell, ok := w.agentCell[id]; ok {
		if oldCell == newCell {
			return
		}
		if set := w.spatialGrid[oldCell]; set != nil {
			delete(set, id)
			if len(set) == 0 {
				delete(w.spatialGrid, oldCell)
			}
		}
	}
	if w.spatialGrid[newCell] == nil {
		w.spatialGrid[newCell] = make(map[string]struct{})
	}
	w.spatialGrid[newCell][id] = struct{}{}
	w.agentCell[id] = newCell
}

// removeSpatialGrid removes id from the spatial index.
// Must be called with the world lock held.
func (w *World) removeSpatialGrid(id string) {
	if oldCell, ok := w.agentCell[id]; ok {
		if set := w.spatialGrid[oldCell]; set != nil {
			delete(set, id)
			if len(set) == 0 {
				delete(w.spatialGrid, oldCell)
			}
		}
		delete(w.agentCell, id)
	}
}

// nearbyAgentIDs returns all agent IDs in the 3×3 neighbourhood of cells around pos.
// Must be called with at least an RLock held.
func (w *World) nearbyAgentIDs(pos Vec2) []string {
	cell := toSpatialCell(pos)
	var ids []string
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for id := range w.spatialGrid[SpatialCell{X: cell.X + dx, Y: cell.Y + dy}] {
				ids = append(ids, id)
			}
		}
	}
	return ids
}
