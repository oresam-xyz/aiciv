package game

import (
	"encoding/json"
	"fmt"
	"os"
)

// SaveData is the top-level save file structure.
type SaveData struct {
	Version        int                                      `json:"version"`
	Tick           int64                                    `json:"tick"`
	Seed           int64                                    `json:"seed"`
	IDSeq          int64                                    `json:"id_seq"`
	Agents         map[string]*Agent                        `json:"agents"`
	Buildings      map[string]*Building                     `json:"buildings"`
	Ground         map[string]*GroundItem                   `json:"ground"`
	Factions       map[string]*Faction                      `json:"factions"`
	ChatLog        []ChatMsg                                `json:"chat_log"`
	ChunkResources map[string]map[string]*ResourceNode      `json:"chunk_resources"`
	ChunkBlocks     map[string]map[string]*Block              `json:"chunk_blocks,omitempty"`
	InventedItems   map[string]ItemDef                       `json:"invented_items,omitempty"`
	InventedRecipes map[string]Recipe                        `json:"invented_recipes,omitempty"`
}

// Save writes the world state to a JSON file.
func (w *World) Save(path string) error {
	w.mu.RLock()
	defer w.mu.RUnlock()

	// Collect resource node state per chunk
	chunkRes := make(map[string]map[string]*ResourceNode)
	for coord, chunk := range w.Chunks {
		key := fmt.Sprintf("%d,%d", coord.CX, coord.CY)
		if len(chunk.Resources) > 0 {
			chunkRes[key] = chunk.Resources
		}
	}

	// Collect block state per chunk
	chunkBlocks := make(map[string]map[string]*Block)
	for coord, chunk := range w.Chunks {
		if len(chunk.Blocks) > 0 {
			key := fmt.Sprintf("%d,%d", coord.CX, coord.CY)
			blocks := make(map[string]*Block, len(chunk.Blocks))
			for tc, b := range chunk.Blocks {
				bk := fmt.Sprintf("%d,%d", tc.TX, tc.TY)
				blocks[bk] = b
			}
			chunkBlocks[key] = blocks
		}
	}

	data := SaveData{
		Version:        1,
		Tick:           w.Tick,
		Seed:           w.Seed,
		IDSeq:          w.idSeq.Load(),
		Agents:         w.Agents,
		Buildings:      w.Buildings,
		Ground:         w.Ground,
		Factions:       w.Factions,
		ChatLog:        w.ChatLog,
		ChunkResources:  chunkRes,
		ChunkBlocks:     chunkBlocks,
		InventedItems:   w.InventedItems,
		InventedRecipes: w.InventedRecipes,
	}

	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal save: %w", err)
	}

	// Write to temp file then rename for atomicity
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0644); err != nil {
		return fmt.Errorf("write save: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("rename save: %w", err)
	}
	return nil
}

// LoadWorld reads a save file and reconstructs the world.
func LoadWorld(path string) (*World, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read save: %w", err)
	}

	var data SaveData
	if err := json.Unmarshal(b, &data); err != nil {
		return nil, fmt.Errorf("unmarshal save: %w", err)
	}

	w := NewWorld(data.Seed)
	w.Tick = data.Tick
	w.idSeq.Store(data.IDSeq)

	// Restore agents (reset transient fields)
	for id, a := range data.Agents {
		if a.TradeOffers == nil {
			a.TradeOffers = make(map[string]*TradeOffer)
		}
		if a.Inventory == nil {
			a.Inventory = make(map[string]int)
		}
		if a.Skills == nil {
			a.Skills = make(map[string]int)
		}
		if a.SkillXP == nil {
			a.SkillXP = make(map[string]float64)
		}
		a.IsOnline = false // all agents start offline; they reconnect
		a.Pending = nil
		w.Agents[id] = a
	}
	// Build spatial agent index from restored agents
	w.initSpatialGrid()

	// Restore buildings
	for id, b := range data.Buildings {
		if b.Inventory == nil {
			b.Inventory = make(map[string]int)
		}
		w.Buildings[id] = b
	}

	// Restore ground items
	for id, gi := range data.Ground {
		w.Ground[id] = gi
	}

	// Restore factions
	for id, f := range data.Factions {
		if f.Members == nil {
			f.Members = make(map[string]bool)
		}
		if f.Diplomacy == nil {
			f.Diplomacy = make(map[string]Stance)
		}
		if f.Treasury == nil {
			f.Treasury = make(map[string]int)
		}
		w.Factions[id] = f
	}

	// Restore chat log
	w.ChatLog = data.ChatLog

	// Restore resource nodes: regenerate chunk tiles from seed, then overlay saved resources
	for coordStr, resources := range data.ChunkResources {
		var cx, cy int
		fmt.Sscanf(coordStr, "%d,%d", &cx, &cy)
		coord := ChunkCoord{CX: cx, CY: cy}
		chunk := w.ensureChunk(coord) // regenerates tiles from seed
		chunk.Resources = resources
	}

	// Restore invented items and recipes
	for id, itemDef := range data.InventedItems {
		Items[id] = itemDef
		w.InventedItems[id] = itemDef
	}
	for id, recipe := range data.InventedRecipes {
		Recipes[id] = recipe
		w.InventedRecipes[id] = recipe
	}
	// Recompute item values with invented items included
	w.ItemValues = ComputeItemValues()

	// Restore blocks
	for coordStr, blocks := range data.ChunkBlocks {
		var cx, cy int
		fmt.Sscanf(coordStr, "%d,%d", &cx, &cy)
		coord := ChunkCoord{CX: cx, CY: cy}
		chunk := w.ensureChunk(coord)
		for tcStr, b := range blocks {
			var tx, ty int
			fmt.Sscanf(tcStr, "%d,%d", &tx, &ty)
			chunk.Blocks[TileCoord{TX: tx, TY: ty}] = b
		}
	}

	return w, nil
}
