package network

import (
	"aiciv/server/game"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log"
	"sync"
	"time"
)

const (
	TickRate       = 10           // ticks per second
	TickDuration   = time.Second / TickRate
	ViewerDeltaEvery = 2          // send viewer delta every N ticks
)

// Hub manages all connections and the game loop.
type Hub struct {
	world   *game.World
	agents  map[string]*AgentConn // agentID → conn
	viewers map[*ViewerConn]bool
	mu      sync.RWMutex

	register   chan *AgentConn
	unregister chan *AgentConn
	addViewer  chan *ViewerConn
	rmViewer   chan *ViewerConn

	// Queued actions from agent connections
	actions chan agentAction

	// Queued commands from viewer connections
	viewerCmds chan []byte

	// Simulation state
	paused   bool
	speedMul int // 1, 2, 5, 10
}

type agentAction struct {
	agentID string
	payload []byte
}

func NewHub(world *game.World) *Hub {
	return &Hub{
		world:      world,
		agents:     make(map[string]*AgentConn),
		viewers:    make(map[*ViewerConn]bool),
		register:   make(chan *AgentConn, 32),
		unregister: make(chan *AgentConn, 32),
		addViewer:  make(chan *ViewerConn, 32),
		rmViewer:   make(chan *ViewerConn, 32),
		actions:    make(chan agentAction, 512),
		viewerCmds: make(chan []byte, 64),
		speedMul:   1,
	}
}

func (h *Hub) Run() {
	ticker := time.NewTicker(TickDuration)
	defer ticker.Stop()

	for {
		select {
		case conn := <-h.register:
			h.mu.Lock()
			h.agents[conn.agentID] = conn
			h.mu.Unlock()
			log.Printf("[hub] agent connected: %s (%s)", conn.agentID, conn.name)
			// Send initial snapshot to this agent
			h.sendInitialPerception(conn)

		case conn := <-h.unregister:
			h.mu.Lock()
			delete(h.agents, conn.agentID)
			h.mu.Unlock()
			h.world.RemoveAgent(conn.agentID)
			log.Printf("[hub] agent disconnected: %s", conn.agentID)

		case vc := <-h.addViewer:
			h.mu.Lock()
			h.viewers[vc] = true
			h.mu.Unlock()
			log.Printf("[hub] viewer connected")
			h.sendViewerSnapshot(vc)

		case vc := <-h.rmViewer:
			h.mu.Lock()
			delete(h.viewers, vc)
			h.mu.Unlock()
			log.Printf("[hub] viewer disconnected")

		case act := <-h.actions:
			h.processAgentAction(act)

		case cmd := <-h.viewerCmds:
			h.processViewerCommand(cmd)

		case <-ticker.C:
			if !h.paused {
				for i := 0; i < h.speedMul; i++ {
					h.world.Tick_()
					h.flushAgentMessages()
				}
			}
			if h.paused || h.world.Tick%ViewerDeltaEvery == 0 {
				h.broadcastViewerDelta()
				h.world.LastViewerDeltaTick = h.world.Tick
			}
		}
	}
}

func (h *Hub) RegisterAgent(conn *AgentConn) {
	h.register <- conn
}

func (h *Hub) UnregisterAgent(conn *AgentConn) {
	h.unregister <- conn
}

func (h *Hub) RegisterViewer(vc *ViewerConn) {
	h.addViewer <- vc
}

func (h *Hub) UnregisterViewer(vc *ViewerConn) {
	h.rmViewer <- vc
}

func (h *Hub) QueueAction(agentID string, payload []byte) {
	select {
	case h.actions <- agentAction{agentID, payload}:
	default:
		log.Printf("[hub] action queue full, dropping action from %s", agentID)
	}
}

func (h *Hub) QueueViewerCommand(payload []byte) {
	select {
	case h.viewerCmds <- payload:
	default:
		log.Printf("[hub] viewer command queue full, dropping")
	}
}

func (h *Hub) processViewerCommand(payload []byte) {
	var cmd struct {
		Command string  `json:"command"`
		Value   int     `json:"value,omitempty"`
		Name    string  `json:"name,omitempty"`
		Type    string  `json:"type,omitempty"`
		X       float64 `json:"x,omitempty"`
		Y       float64 `json:"y,omitempty"`
	}
	if err := json.Unmarshal(payload, &cmd); err != nil {
		return
	}
	switch cmd.Command {
	case "pause":
		h.paused = true
		log.Printf("[hub] simulation paused by viewer")
	case "resume":
		h.paused = false
		log.Printf("[hub] simulation resumed by viewer")
	case "speed":
		switch cmd.Value {
		case 1, 2, 5, 10:
			h.speedMul = cmd.Value
			log.Printf("[hub] speed set to %dx", cmd.Value)
		default:
			log.Printf("[hub] invalid speed value: %d", cmd.Value)
			return
		}
	case "spawn_agent":
		name := cmd.Name
		if name == "" {
			name = "Agent"
		}
		agent := h.world.AddAgent(name)
		log.Printf("[hub] viewer spawned agent: %s (%s)", agent.ID, agent.Name)
	case "spawn_npc":
		npcType := cmd.Type
		if npcType == "" {
			npcType = "deer"
		}
		pos := game.Vec2{X: cmd.X, Y: cmd.Y}
		id := fmt.Sprintf("npc_%d", time.Now().UnixNano())
		npc := game.NewNPC(id, npcType, pos)
		h.world.AddNPC(npc)
		log.Printf("[hub] viewer spawned NPC: %s (%s) at (%.0f, %.0f)", npc.ID, npc.NPCType, cmd.X, cmd.Y)
	}
}

func (h *Hub) processAgentAction(act agentAction) {
	var msg struct {
		Type    string          `json:"type"`
		Thought string          `json:"thought,omitempty"`
		Goal    string          `json:"goal,omitempty"`
		Action  json.RawMessage `json:"action"`
		Speak   string          `json:"speak,omitempty"`
	}
	if err := json.Unmarshal(act.payload, &msg); err != nil {
		return
	}

	var ab actionBodyJSON
	if err := json.Unmarshal(msg.Action, &ab); err != nil {
		return
	}

	req := game.ActionRequest{
		Thought: msg.Thought,
		Goal:    msg.Goal,
		Speak:   msg.Speak,
		Action:  game.ActionBody{
			Kind:         ab.Kind,
			TargetID:     ab.TargetID,
			Recipe:       ab.Recipe,
			Quantity:     ab.Quantity,
			ItemID:       ab.ItemID,
			FactionName:  ab.FactionName,
			FactionID:    ab.FactionID,
			Stance:       ab.Stance,
			BuildingType: ab.BuildingType,
			BlockType:    ab.BlockType,
			Role:         ab.Role,
			Invention:    ab.Invention,
		},
	}
	if ab.Position != nil {
		pos := game.Vec2{X: ab.Position.X, Y: ab.Position.Y}
		req.Action.Position = &pos
	}
	for _, is := range ab.OfferItems {
		req.Action.OfferItems = append(req.Action.OfferItems, game.ItemStack{Item: is.Item, Count: is.Count})
	}
	for _, is := range ab.RequestItems {
		req.Action.RequestItems = append(req.Action.RequestItems, game.ItemStack{Item: is.Item, Count: is.Count})
	}

	h.world.ProcessAction(act.agentID, req)
}

type actionBodyJSON struct {
	Kind         string     `json:"kind"`
	TargetID     string     `json:"target_id,omitempty"`
	Position     *vec2JSON  `json:"position,omitempty"`
	Recipe       string     `json:"recipe,omitempty"`
	Quantity     int        `json:"quantity,omitempty"`
	ItemID       string     `json:"item_id,omitempty"`
	OfferItems   []itemStackJSON `json:"offer_items,omitempty"`
	RequestItems []itemStackJSON `json:"request_items,omitempty"`
	FactionName  string     `json:"faction_name,omitempty"`
	FactionID    string     `json:"faction_id,omitempty"`
	Stance       string     `json:"stance,omitempty"`
	BuildingType string                  `json:"building_type,omitempty"`
	BlockType    string                  `json:"block_type,omitempty"`
	Role         string                  `json:"role,omitempty"`
	Invention    *game.InventionProposal `json:"invention,omitempty"`
}

type vec2JSON struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type itemStackJSON struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

func (h *Hub) flushAgentMessages() {
	// 1. Deliver notification messages (action results, events, trade offers)
	h.world.DrainAgentMessages(func(agentID string, msgs []interface{}) {
		h.mu.RLock()
		conn, ok := h.agents[agentID]
		h.mu.RUnlock()
		if !ok {
			return
		}
		for _, msg := range msgs {
			data, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			conn.Send(data)
		}
	})

	// 2. Send perception every 3 ticks, staggered across buckets so the load
	//    is spread evenly instead of spiking for all agents at once.
	h.mu.RLock()
	agentIDs := make([]string, 0, len(h.agents))
	for id := range h.agents {
		agentIDs = append(agentIDs, id)
	}
	h.mu.RUnlock()

	bucket := h.world.Tick % 3
	for _, id := range agentIDs {
		if agentBucket(id) != bucket {
			continue // only process this agent's assigned tick
		}
		perc := h.world.BuildPerception(id)
		if perc == nil {
			continue
		}
		data, err := json.Marshal(perc)
		if err != nil {
			continue
		}
		h.mu.RLock()
		conn, ok := h.agents[id]
		h.mu.RUnlock()
		if ok {
			conn.Send(data)
		}
	}
}

// agentBucket returns a stable bucket (0, 1, or 2) for an agent ID using FNV hash.
func agentBucket(id string) int64 {
	h := fnv.New32a()
	h.Write([]byte(id))
	return int64(h.Sum32() % 3)
}

func (h *Hub) sendInitialPerception(conn *AgentConn) {
	perc := h.world.BuildPerception(conn.agentID)
	if perc == nil {
		return
	}
	data, err := json.Marshal(perc)
	if err != nil {
		return
	}
	conn.Send(data)
}

func (h *Hub) broadcastViewerDelta() {
	delta := h.world.BuildViewerDelta()
	delta.Paused = h.paused
	delta.Speed = h.speedMul
	data, err := json.Marshal(delta)
	if err != nil {
		return
	}
	h.mu.RLock()
	viewers := make([]*ViewerConn, 0, len(h.viewers))
	for vc := range h.viewers {
		viewers = append(viewers, vc)
	}
	h.mu.RUnlock()
	for _, vc := range viewers {
		vc.Send(data)
	}
}

func (h *Hub) sendViewerSnapshot(vc *ViewerConn) {
	snap := h.world.BuildViewerSnapshot()
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	vc.Send(data)
}

