package game

import (
	"fmt"
	"sort"
)

// DrainAgentMessages pops all queued messages for each agent and delivers them via the callback.
func (w *World) DrainAgentMessages(deliver func(agentID string, msgs []interface{})) {
	w.mu.Lock()
	all := w.AgentMessages
	w.AgentMessages = make(map[string][]interface{})
	w.mu.Unlock()

	for agentID, msgs := range all {
		deliver(agentID, msgs)
	}
}

// BuildViewerSnapshot builds a full world snapshot for a newly connected viewer.
func (w *World) BuildViewerSnapshot() *ViewerSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()

	hour, day, weather := w.WorldTime()

	activeChunks := w.chunksNearAgents(6)
	chunks := make([]ViewerChunk, 0, len(activeChunks))
	for _, chunk := range activeChunks {
		chunks = append(chunks, toViewerChunk(chunk))
	}

	nearChunkMap := make(map[ChunkCoord]*Chunk, len(activeChunks))
	for _, c := range activeChunks {
		nearChunkMap[c.Coord] = c
	}

	return &ViewerSnapshot{
		Type:      "snapshot",
		Tick:      w.Tick,
		Time:      ViewerTimeInfo{Hour: hour, Day: day, Weather: weather},
		Chunks:    chunks,
		Agents:    toViewerAgents(w.Agents),
		Resources: toViewerResources(nearChunkMap),
		Buildings: toViewerBuildings(w.Buildings),
		Items:     toViewerItems(w.Ground),
		Factions:  toViewerFactions(w.Factions),
		ChatLog:   toViewerChatMsgs(w.ChatLog),
	}
}

// BuildOracleSnapshot builds a lightweight snapshot for the Oracle narrator.
// Omits chunk/tile/resource/building data since the oracle only needs agent and faction state.
func (w *World) BuildOracleSnapshot() *ViewerSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()

	hour, day, weather := w.WorldTime()
	return &ViewerSnapshot{
		Type:    "snapshot",
		Tick:    w.Tick,
		Time:    ViewerTimeInfo{Hour: hour, Day: day, Weather: weather},
		Agents:  toViewerAgents(w.Agents),
		Factions: toViewerFactions(w.Factions),
		ChatLog: toViewerChatMsgs(w.ChatLog),
	}
}

// BuildViewerDelta builds a diff since the last tick for connected viewers.
func (w *World) BuildViewerDelta() *ViewerDelta {
	w.mu.RLock()
	defer w.mu.RUnlock()

	hour, day, weather := w.WorldTime()

	nearChunks := w.chunksNearAgents(4)
	newChunks := make([]ViewerChunk, 0, len(nearChunks))
	for _, chunk := range nearChunks {
		newChunks = append(newChunks, toViewerChunk(chunk))
	}

	events := make([]ViewerEvent, 0, len(w.TickEvents))
	for _, e := range w.TickEvents {
		events = append(events, ViewerEvent{
			Type:        e.Type,
			Description: e.Description,
			Tick:        e.Tick,
			Position:    e.Position,
		})
	}

	var recentChat []ViewerChatMsg
	for _, m := range w.ChatLog {
		if m.Tick > w.LastViewerDeltaTick {
			recentChat = append(recentChat, toViewerChatMsg(m))
		}
	}

	var blockUpdates []ViewerBlockUpdate
	for _, bc := range w.BlockChanges {
		if bc.Block == nil {
			blockUpdates = append(blockUpdates, ViewerBlockUpdate{
				WX:      bc.WX,
				WY:      bc.WY,
				Removed: true,
			})
		} else {
			blockUpdates = append(blockUpdates, ViewerBlockUpdate{
				WX:   bc.WX,
				WY:   bc.WY,
				Type: BlockDefs[bc.Block.Type].Name,
				HP:   bc.Block.HP,
			})
		}
	}
	w.BlockChanges = w.BlockChanges[:0]

	delta := &ViewerDelta{
		Type:           "delta",
		Tick:           w.Tick,
		Time:           ViewerTimeInfo{Hour: hour, Day: day, Weather: weather},
		NewChunks:      newChunks,
		AgentUpdates:   toViewerAgents(w.Agents),
		Events:         events,
		Chat:           recentChat,
		FactionUpdates: toViewerFactions(w.Factions),
		BlockUpdates:   blockUpdates,
	}
	if len(w.RemovedIDs) > 0 {
		delta.RemovedIDs = w.RemovedIDs
	}
	return delta
}

// BuildOracleDelta builds a lightweight delta for the Oracle narrator.
// Omits NewChunks and BlockUpdates since the oracle only needs agent/faction/event data.
func (w *World) BuildOracleDelta() *ViewerDelta {
	w.mu.RLock()
	defer w.mu.RUnlock()

	hour, day, weather := w.WorldTime()

	events := make([]ViewerEvent, 0, len(w.TickEvents))
	for _, e := range w.TickEvents {
		events = append(events, ViewerEvent{
			Type:        e.Type,
			Description: e.Description,
			Tick:        e.Tick,
			Position:    e.Position,
		})
	}

	var recentChat []ViewerChatMsg
	for _, m := range w.ChatLog {
		if m.Tick > w.LastViewerDeltaTick {
			recentChat = append(recentChat, toViewerChatMsg(m))
		}
	}

	delta := &ViewerDelta{
		Type:           "delta",
		Tick:           w.Tick,
		Time:           ViewerTimeInfo{Hour: hour, Day: day, Weather: weather},
		AgentUpdates:   toViewerAgents(w.Agents),
		Events:         events,
		Chat:           recentChat,
		FactionUpdates: toViewerFactions(w.Factions),
	}
	if len(w.RemovedIDs) > 0 {
		delta.RemovedIDs = w.RemovedIDs
	}
	return delta
}

// ─── Struct conversion helpers ───────────────────────────────────────────────

func toViewerChunk(c *Chunk) ViewerChunk {
	tiles := make([]int, ChunkSize*ChunkSize)
	for ty := 0; ty < ChunkSize; ty++ {
		for tx := 0; tx < ChunkSize; tx++ {
			tiles[ty*ChunkSize+tx] = int(c.Tiles[ty][tx])
		}
	}
	vc := ViewerChunk{CX: c.Coord.CX, CY: c.Coord.CY, Tiles: tiles}
	if len(c.Blocks) > 0 {
		blocks := make([]ViewerBlock, 0, len(c.Blocks))
		for coord, b := range c.Blocks {
			blocks = append(blocks, ViewerBlock{
				TX:   coord.TX,
				TY:   coord.TY,
				Type: BlockDefs[b.Type].Name,
				HP:   b.HP,
			})
		}
		vc.Blocks = blocks
	}
	return vc
}

func toViewerAgents(agents map[string]*Agent) []ViewerAgent {
	result := make([]ViewerAgent, 0, len(agents))
	for _, a := range agents {
		inv := make([]ViewerInventoryItem, 0, len(a.Inventory))
		for itemID, count := range a.Inventory {
			inv = append(inv, ViewerInventoryItem{Item: itemID, Count: count})
		}
		sort.Slice(inv, func(i, j int) bool { return inv[i].Item < inv[j].Item })

		// Compact relationships (name + trust only)
		var rels []ViewerRelationship
		for _, r := range a.Memory.Relationships {
			rels = append(rels, ViewerRelationship{AgentName: r.AgentName, Trust: r.Trust})
		}

		// Last 5 history entries
		var history []string
		hist := a.Memory.History
		start := len(hist) - 5
		if start < 0 {
			start = 0
		}
		for _, h := range hist[start:] {
			history = append(history, h.Description)
		}

		result = append(result, ViewerAgent{
			ID:            a.ID,
			Name:          a.Name,
			Position:      a.Position,
			Health:        a.Health,
			MaxHealth:     MaxHealth,
			Hunger:        a.Hunger,
			Thirst:        a.Thirst,
			Energy:        a.Energy,
			IsOnline:      a.IsOnline,
			Speaking:      a.Speaking,
			Action:        string(a.State),
			Inventory:     inv,
			Equipment:     a.Equipment,
			FactionID:     a.FactionID,
			Skills:        a.Skills,
			NPCType:       a.NPCType,
			Thought:       a.Thought,
			Goal:          a.Goal,
			Role:          a.Role,
			Personality:   a.Personality,
			Relationships: rels,
			RecentHistory: history,
		})
	}
	return result
}

func toViewerResources(chunks map[ChunkCoord]*Chunk) []ViewerResource {
	total := 0
	for _, chunk := range chunks {
		total += len(chunk.Resources)
	}
	result := make([]ViewerResource, 0, total)
	for _, chunk := range chunks {
		for _, node := range chunk.Resources {
			result = append(result, ViewerResource{
				ID:       node.ID,
				Type:     node.Type.String(),
				Position: node.Position,
				Quantity: node.Quantity / node.MaxQty * 100,
				Depleted: node.Depleted,
			})
		}
	}
	return result
}

func toViewerBuildings(buildings map[string]*Building) []ViewerBuilding {
	result := make([]ViewerBuilding, 0, len(buildings))
	for _, b := range buildings {
		result = append(result, ViewerBuilding{
			ID:            b.ID,
			Type:          b.Name(),
			Position:      b.Position,
			OwnerID:       b.OwnerID,
			FactionID:     b.FactionID,
			HP:            b.HP,
			MaxHP:         b.MaxHP,
			BuildProgress: b.BuildProgress,
			FarmCrop:      b.FarmCrop,
			FarmProgress:  b.FarmProgress,
		})
	}
	return result
}

func toViewerItems(ground map[string]*GroundItem) []ViewerItem {
	result := make([]ViewerItem, 0, len(ground))
	for _, gi := range ground {
		result = append(result, ViewerItem{
			ID:       gi.ID,
			Item:     gi.Item,
			Count:    gi.Count,
			Position: gi.Position,
		})
	}
	return result
}

func toViewerFactions(factions map[string]*Faction) []ViewerFaction {
	result := make([]ViewerFaction, 0, len(factions))
	for _, f := range factions {
		members := make([]string, 0, len(f.Members))
		for id := range f.Members {
			members = append(members, id)
		}
		diplo := make(map[string]string, len(f.Diplomacy))
		for fid, stance := range f.Diplomacy {
			diplo[fid] = string(stance)
		}
		result = append(result, ViewerFaction{
			ID:        f.ID,
			Name:      f.Name,
			LeaderID:  f.LeaderID,
			Members:   members,
			Color:     f.Color,
			Diplomacy: diplo,
			Founded:   f.Founded,
		})
	}
	return result
}

func toViewerChatMsgs(msgs []ChatMsg) []ViewerChatMsg {
	result := make([]ViewerChatMsg, 0, len(msgs))
	for _, m := range msgs {
		result = append(result, toViewerChatMsg(m))
	}
	return result
}

func toViewerChatMsg(m ChatMsg) ViewerChatMsg {
	return ViewerChatMsg{
		FromID:   m.FromID,
		FromName: m.FromName,
		Text:     m.Text,
		Tick:     m.Tick,
		Position: m.NearPos,
	}
}

// chunksNearAgents returns all chunks within `radius` chunks of any online agent.
// Falls back to the spawn area if no agents are online so the viewer still has content.
func (w *World) chunksNearAgents(radius int) []*Chunk {
	seen := make(map[ChunkCoord]bool)
	var result []*Chunk
	hasOnline := false
	for _, a := range w.Agents {
		if !a.IsOnline {
			continue
		}
		hasOnline = true
		cc := worldToChunk(a.Position.X, a.Position.Y)
		for dx := -radius; dx <= radius; dx++ {
			for dy := -radius; dy <= radius; dy++ {
				coord := ChunkCoord{cc.CX + dx, cc.CY + dy}
				if seen[coord] {
					continue
				}
				seen[coord] = true
				if chunk, ok := w.Chunks[coord]; ok {
					result = append(result, chunk)
				}
			}
		}
	}
	// Fallback: send spawn-area chunks when no agents are online
	if !hasOnline {
		for dx := -2; dx <= 2; dx++ {
			for dy := -2; dy <= 2; dy++ {
				coord := ChunkCoord{dx, dy}
				if chunk, ok := w.Chunks[coord]; ok {
					result = append(result, chunk)
				}
			}
		}
	}
	return result
}

// NewChunksForViewer is a placeholder — new chunks are sent in delta.
func (w *World) NewChunksForViewer() []map[string]interface{} {
	_ = fmt.Sprintf // keep import
	return nil
}
