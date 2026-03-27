package game

import (
	"fmt"
	"log"
	"math"
	"math/rand"
	"sort"
	"sync"
	"sync/atomic"
)

const (
	TicksPerDay    = 2400 // at 10 TPS: 4-minute days
	DayNightHours  = 24.0
	SpeechFadeTicks = 50
)

type World struct {
	mu sync.RWMutex

	Tick    int64
	Seed    int64

	Chunks    map[ChunkCoord]*Chunk
	Agents    map[string]*Agent
	Buildings map[string]*Building
	Ground    map[string]*GroundItem
	Factions  map[string]*Faction

	// Chat log (last 200 messages)
	ChatLog []ChatMsg

	// Events generated this tick (sent to viewer)
	TickEvents []Event

	// IDs of entities removed this tick (sent to viewer)
	RemovedIDs []string

	// Block changes this tick (for viewer deltas)
	BlockChanges []BlockChange

	// Last tick at which a viewer delta was broadcast (for chat dedup)
	LastViewerDeltaTick int64

	// Pending broadcasts to agents (agentID → messages)
	AgentMessages map[string][]interface{}

	// Spatial index: resource ID → chunk coordinate (O(1) lookup)
	ResourceIndex map[string]ChunkCoord

	// Spatial agent index for O(N×k) perception lookups
	spatialGrid map[SpatialCell]map[string]struct{} // cell → agentID set
	agentCell   map[string]SpatialCell              // agentID → current cell

	// Invention system: runtime-added items and recipes
	InventedItems   map[string]ItemDef
	InventedRecipes map[string]Recipe
	ItemValues      map[string]float64

	// Oracle override: if non-empty, overrides computed weather in WorldTime().
	WeatherOverride string

	gen     *Generator
	idSeq   atomic.Int64
	rng     *rand.Rand
}

type ChatMsg struct {
	FromID   string `json:"from_id"`
	FromName string `json:"from_name"`
	Text     string `json:"text"`
	Tick     int64  `json:"tick"`
	IsGlobal bool   `json:"is_global,omitempty"`
	NearPos  *Vec2  `json:"near_pos,omitempty"`
}

type Event struct {
	Type        string
	Description string
	Tick        int64
	Position    *Vec2
}

func NewWorld(seed int64) *World {
	w := &World{
		Seed:          seed,
		Chunks:        make(map[ChunkCoord]*Chunk),
		Agents:        make(map[string]*Agent),
		Buildings:     make(map[string]*Building),
		Ground:        make(map[string]*GroundItem),
		Factions:      make(map[string]*Faction),
		AgentMessages:   make(map[string][]interface{}),
		ResourceIndex:   make(map[string]ChunkCoord),
		spatialGrid:     make(map[SpatialCell]map[string]struct{}),
		agentCell:       make(map[string]SpatialCell),
		InventedItems:   make(map[string]ItemDef),
		InventedRecipes: make(map[string]Recipe),
		ItemValues:      ComputeItemValues(),
		gen:             NewGenerator(seed),
		rng:             rand.New(rand.NewSource(seed + 99)),
	}
	// Pre-generate spawn area chunks
	for cx := -2; cx <= 2; cx++ {
		for cy := -2; cy <= 2; cy++ {
			w.ensureChunk(ChunkCoord{cx, cy})
		}
	}
	return w
}

func (w *World) nextID() string {
	return fmt.Sprintf("%d", w.idSeq.Add(1))
}

// ─── Chunk management ─────────────────────────────────────────────────────────

func (w *World) ensureChunk(cc ChunkCoord) *Chunk {
	if c, ok := w.Chunks[cc]; ok {
		return c
	}
	c := w.gen.GenerateChunk(cc, w)
	c.Buildings = make(map[string]*Building)
	c.Blocks = make(map[TileCoord]*Block)
	w.Chunks[cc] = c
	// Index all resources in the new chunk
	for id := range c.Resources {
		w.ResourceIndex[id] = cc
	}
	return c
}

func (w *World) ChunkAt(pos Vec2) *Chunk {
	cc := worldToChunk(pos.X, pos.Y)
	return w.ensureChunk(cc)
}

func (w *World) TileAt(wx, wy float64) TileType {
	cc := worldToChunk(wx, wy)
	c := w.ensureChunk(cc)
	ox, oy := chunkOrigin(cc)
	tx := int(wx - ox)
	ty := int(wy - oy)
	return c.TileAt(tx, ty)
}

func (w *World) IsWalkable(pos Vec2) bool {
	if !w.TileAt(pos.X, pos.Y).IsWalkable() {
		return false
	}
	block := w.BlockAt(int(math.Floor(pos.X)), int(math.Floor(pos.Y)))
	if block != nil && !BlockDefs[block.Type].IsPassable {
		return false
	}
	return true
}

// ─── Block placement ─────────────────────────────────────────────────────────

func (w *World) BlockAt(wx, wy int) *Block {
	cc := worldToChunk(float64(wx), float64(wy))
	chunk, ok := w.Chunks[cc]
	if !ok {
		return nil
	}
	ox, oy := chunkOrigin(cc)
	tc := TileCoord{TX: wx - int(ox), TY: wy - int(oy)}
	return chunk.Blocks[tc]
}

func (w *World) PlaceBlock(wx, wy int, bt BlockType, ownerID, factionID string) error {
	tile := w.TileAt(float64(wx), float64(wy))
	if !tile.IsWalkable() {
		return fmt.Errorf("cannot place block on %s", tile.String())
	}

	cc := worldToChunk(float64(wx), float64(wy))
	chunk := w.ensureChunk(cc)
	ox, oy := chunkOrigin(cc)
	tc := TileCoord{TX: wx - int(ox), TY: wy - int(oy)}

	if _, exists := chunk.Blocks[tc]; exists {
		return fmt.Errorf("block already exists at (%d, %d)", wx, wy)
	}

	def := BlockDefs[bt]
	block := &Block{
		Type:      bt,
		OwnerID:   ownerID,
		FactionID: factionID,
		HP:        def.HP,
		PlacedAt:  w.Tick,
	}
	chunk.Blocks[tc] = block

	w.BlockChanges = append(w.BlockChanges, BlockChange{
		WX: wx, WY: wy, Block: block,
	})
	return nil
}

func (w *World) RemoveBlock(wx, wy int) error {
	cc := worldToChunk(float64(wx), float64(wy))
	chunk, ok := w.Chunks[cc]
	if !ok {
		return fmt.Errorf("no chunk at (%d, %d)", wx, wy)
	}
	ox, oy := chunkOrigin(cc)
	tc := TileCoord{TX: wx - int(ox), TY: wy - int(oy)}

	if _, exists := chunk.Blocks[tc]; !exists {
		return fmt.Errorf("no block at (%d, %d)", wx, wy)
	}
	delete(chunk.Blocks, tc)

	w.BlockChanges = append(w.BlockChanges, BlockChange{
		WX: wx, WY: wy, Block: nil,
	})
	return nil
}

// ─── Agent management ─────────────────────────────────────────────────────────

func (w *World) AddAgent(name string) *Agent {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Make name unique by appending _2, _3, etc. if taken
	finalName := name
	for i := 2; ; i++ {
		taken := false
		for _, a := range w.Agents {
			if a.Name == finalName {
				taken = true
				break
			}
		}
		if !taken {
			break
		}
		finalName = fmt.Sprintf("%s_%d", name, i)
	}
	id := w.nextID()
	spawn := w.findSpawnPoint()
	agent := NewAgent(id, finalName, spawn)
	w.Agents[id] = agent
	w.updateSpatialGrid(id, agent.Position)
	// Ensure chunks around agent are generated
	w.ensureChunksAround(spawn, 3)
	return agent
}

// ReconnectAgent finds an existing offline non-NPC agent by name and marks it online.
// Returns nil if no matching agent is found.
func (w *World) ReconnectAgent(name string) *Agent {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, a := range w.Agents {
		if a.Name == name && !a.IsOnline && a.NPCType == "" {
			a.IsOnline = true
			a.Pending = nil
			if a.TradeOffers == nil {
				a.TradeOffers = make(map[string]*TradeOffer)
			}
			return a
		}
	}
	return nil
}

// SavedAgentNames returns the names of all non-NPC agents in the world.
func (w *World) SavedAgentNames() []string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var names []string
	for _, a := range w.Agents {
		if a.NPCType == "" {
			names = append(names, a.Name)
		}
	}
	return names
}

func (w *World) AddNPC(npc *Agent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Agents[npc.ID] = npc
	w.updateSpatialGrid(npc.ID, npc.Position)
	w.ensureChunksAround(npc.Position, 1)
}

func (w *World) RemoveAgent(id string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if a, ok := w.Agents[id]; ok {
		a.IsOnline = false
	}
}

func (w *World) findSpawnPoint() Vec2 {
	// Prefer spawning near an existing online agent
	var online []*Agent
	for _, a := range w.Agents {
		if a.IsOnline {
			online = append(online, a)
		}
	}
	if len(online) > 0 {
		for i := 0; i < 200; i++ {
			ref := online[w.rng.Intn(len(online))]
			angle := w.rng.Float64() * 2 * math.Pi
			r := w.rng.Float64() * 30
			x := ref.Position.X + math.Cos(angle)*r
			y := ref.Position.Y + math.Sin(angle)*r
			if w.TileAt(x, y).IsWalkable() {
				return Vec2{x, y}
			}
		}
	}
	// Fallback: random ±50 spawn
	for i := 0; i < 200; i++ {
		x := (w.rng.Float64() - 0.5) * 100
		y := (w.rng.Float64() - 0.5) * 100
		if w.TileAt(x, y).IsWalkable() {
			return Vec2{x, y}
		}
	}
	return Vec2{0, 0}
}

func (w *World) ensureChunksAround(pos Vec2, radius int) {
	cc := worldToChunk(pos.X, pos.Y)
	for dx := -radius; dx <= radius; dx++ {
		for dy := -radius; dy <= radius; dy++ {
			w.ensureChunk(ChunkCoord{cc.CX + dx, cc.CY + dy})
		}
	}
}

// ─── Weather modifiers ───────────────────────────────────────────────────────

type WeatherMod struct {
	MoveSpeed      float64
	GatherSpeed    float64
	VitalDecay     float64
	CropGrowth     float64
	CombatAccuracy float64
}

func WeatherModifiers(weather string) WeatherMod {
	switch weather {
	case "cloudy":
		return WeatherMod{0.95, 0.95, 1.0, 1.1, 0.95}
	case "rain":
		return WeatherMod{0.75, 0.8, 1.1, 1.3, 0.85}
	case "storm":
		return WeatherMod{0.5, 0.6, 1.3, 0.7, 0.7}
	default: // "clear"
		return WeatherMod{1.0, 1.0, 1.0, 1.0, 1.0}
	}
}

// ─── World time ───────────────────────────────────────────────────────────────

func (w *World) WorldTime() (hour float64, day int, weather string) {
	dayTick := w.Tick % TicksPerDay
	hour = (float64(dayTick) / float64(TicksPerDay)) * DayNightHours
	day = int(w.Tick / TicksPerDay)
	if w.WeatherOverride != "" {
		weather = w.WeatherOverride
		return
	}
	// Simple weather cycle
	weatherSeed := (day / 3) // changes every 3 days
	switch weatherSeed % 4 {
	case 0:
		weather = "clear"
	case 1:
		weather = "cloudy"
	case 2:
		weather = "rain"
	case 3:
		weather = "storm"
	}
	return
}

// ─── Main tick ────────────────────────────────────────────────────────────────

func (w *World) Tick_() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.Tick++
	w.TickEvents = nil
	w.RemovedIDs = nil

	hour, _, _ := w.WorldTime()
	isNight := hour < 6 || hour > 20

	// Process each agent
	for _, agent := range w.Agents {
		if agent.IsNPC() {
			// NPCs are always ticked (removed on death in killAgent)
			w.tickAgent(agent, isNight)
			continue
		}
		if !agent.IsOnline && agent.TicksSinceAction > 300 {
			continue // skip long-offline agents
		}
		w.tickAgent(agent, isNight)
	}

	// NPC spawning every 100 ticks
	if w.Tick%100 == 0 {
		w.spawnNPCs(isNight)
	}

	// NPC despawning: remove NPCs far from all players
	if w.Tick%200 == 0 {
		w.despawnNPCs()
	}

	// Regrow resources every 10 ticks
	if w.Tick%10 == 0 {
		for _, chunk := range w.Chunks {
			for _, node := range chunk.Resources {
				node.Regrow(10)
			}
		}
	}

	// Farm crop growth every 10 ticks
	if w.Tick%10 == 0 {
		_, _, weather := w.WorldTime()
		cropMod := WeatherModifiers(weather)
		for _, b := range w.Buildings {
			if b.Type == BuildingFarmPlot && b.IsComplete() && b.FarmCrop != "" && b.FarmProgress < 1.0 {
				b.FarmProgress += 0.005 * cropMod.CropGrowth * 10
				if b.FarmProgress > 1.0 {
					b.FarmProgress = 1.0
				}
			}
		}
	}

	// Clean up old ground items (> 5 minutes = 3000 ticks)
	for id, item := range w.Ground {
		if w.Tick-item.DroppedAt > 3000 {
			delete(w.Ground, id)
		}
	}

	// Expire old speech bubbles
	for _, agent := range w.Agents {
		if agent.Speaking != "" && w.Tick-agent.SpeakTick > SpeechFadeTicks {
			agent.Speaking = ""
		}
	}

	// Update proximity relationships every 30 ticks (~3s)
	if w.Tick%30 == 0 {
		w.updateProximityRelationships()
	}
}

// updateProximityRelationships slowly builds trust between online agents that are near
// each other, so the relationship list populates without requiring combat or trade.
// Called under w.mu.Lock().
func (w *World) updateProximityRelationships() {
	for _, a := range w.Agents {
		if a.IsNPC() || !a.IsOnline {
			continue
		}
		vis := a.EffectiveVisionRadius()
		for _, otherID := range w.nearbyAgentIDs(a.Position) {
			other := w.Agents[otherID]
			if other == nil || other.ID == a.ID || other.IsNPC() {
				continue
			}
			if a.DistanceTo(other.Position) <= vis {
				// Small positive nudge for proximity; capped at 1.0 by UpdateRelationship
				a.UpdateRelationship(other.ID, other.Name, 0.01, w.Tick)
			}
		}
	}
}

func (w *World) spawnNPCs(isNight bool) {
	// Count existing NPCs
	npcCount := 0
	playerCount := 0
	for _, a := range w.Agents {
		if a.IsNPC() {
			npcCount++
		} else if a.IsOnline {
			playerCount++
		}
	}
	if playerCount == 0 {
		return
	}

	// At night: larger cap and more hostile spawns
	npcPerPlayer := 2
	maxNPCsCap := 20
	spawnChance := 0.3
	npcTypes := []string{"deer", "deer", "rabbit", "rabbit", "wolf", "trader"}
	if isNight {
		npcPerPlayer = 4
		maxNPCsCap = 40
		spawnChance = 0.5
		npcTypes = []string{"wolf", "wolf", "wolf", "bandit", "bandit", "deer"}
	}
	maxNPCs := playerCount * npcPerPlayer
	if maxNPCs > maxNPCsCap {
		maxNPCs = maxNPCsCap
	}
	if npcCount >= maxNPCs {
		return
	}

	// Spawn near random online players
	for _, a := range w.Agents {
		if !a.IsOnline || a.IsNPC() {
			continue
		}
		if npcCount >= maxNPCs {
			break
		}
		if w.rng.Float64() > spawnChance {
			continue
		}
		// Random position 8-15 units away
		angle := w.rng.Float64() * 2 * math.Pi
		dist := 8.0 + w.rng.Float64()*7.0
		pos := Vec2{
			X: a.Position.X + math.Cos(angle)*dist,
			Y: a.Position.Y + math.Sin(angle)*dist,
		}
		if !w.IsWalkable(pos) {
			continue
		}
		npcType := npcTypes[w.rng.Intn(len(npcTypes))]
		npc := NewNPC(w.nextID(), npcType, pos)
		w.Agents[npc.ID] = npc
		npcCount++
	}
}

func (w *World) despawnNPCs() {
	for id, npc := range w.Agents {
		if !npc.IsNPC() {
			continue
		}
		// Check if any player is within 6 chunks (~192 units)
		nearPlayer := false
		for _, a := range w.Agents {
			if a.IsOnline && !a.IsNPC() && a.DistanceTo(npc.Position) < 192 {
				nearPlayer = true
				break
			}
		}
		if !nearPlayer {
			delete(w.Agents, id)
		}
	}
}

func (w *World) tickAgent(a *Agent, isNight bool) {
	a.TicksSinceAction++

	// NPC agents run autonomous AI instead of normal vital decay
	if a.IsNPC() {
		if a.AttackCooldown > 0 {
			a.AttackCooldown--
		}
		w.tickNPC(a, isNight)
		if a.IsDead() {
			w.killAgent(a)
		}
		return
	}

	// Vital decay (weather affects hunger/thirst rate)
	_, _, weather := w.WorldTime()
	wmod := WeatherModifiers(weather)
	a.Hunger -= HungerDecayPerTick * wmod.VitalDecay
	a.Thirst -= ThirstDecayPerTick * wmod.VitalDecay

	if a.State == StateResting {
		a.Energy += RestEnergyGainPerTick
		if a.Energy > MaxEnergy {
			a.Energy = MaxEnergy
		}
	} else {
		a.Energy -= EnergyDecayPerTick
		if isNight {
			a.Energy -= EnergyDecayPerTick * 0.5 // tireder at night
		}
	}

	// Clamp
	a.Hunger = clamp(a.Hunger, 0, MaxHunger)
	a.Thirst = clamp(a.Thirst, 0, MaxThirst)
	a.Energy = clamp(a.Energy, 0, MaxEnergy)

	// Starvation/dehydration damage
	if a.Hunger <= 0 {
		a.Health -= StarvationDamagePerTick
		w.appendAgentMsg(a.ID, eventMsg("You are starving!"))
	}
	if a.Thirst <= 0 {
		a.Health -= DehydrationDamagePerTick
		w.appendAgentMsg(a.ID, eventMsg("You are dehydrated!"))
	}

	if a.AttackCooldown > 0 {
		a.AttackCooldown--
	}

	// Continue in-progress action
	if a.Pending != nil {
		w.continuePending(a)
	}

	// Check if agent died
	if a.Health <= 0 {
		w.killAgent(a)
	}
}

func (w *World) killAgent(a *Agent) {
	a.Health = 0
	a.State = StateIdle
	a.Pending = nil

	if a.IsNPC() {
		// Drop loot table items
		for itemID, count := range a.NPCLootTable {
			w.dropItem(a.Position, itemID, count)
		}
		w.addEvent("death", fmt.Sprintf("%s has been killed", a.Name), &a.Position)
		// Remove NPC from world
		w.RemovedIDs = append(w.RemovedIDs, a.ID)
		w.removeSpatialGrid(a.ID)
		delete(w.Agents, a.ID)
		return
	}

	a.IsOnline = false
	// Drop all inventory on death
	for itemID, count := range a.Inventory {
		w.dropItem(a.Position, itemID, count)
	}
	a.Inventory = make(map[string]int)
	a.Equipment = AgentEquipment{}
	w.cleanupAgentFaction(a)
	w.addEvent("death", fmt.Sprintf("%s has died", a.Name), &a.Position)
	w.appendAgentMsg(a.ID, struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{"death", "You have died."})
	w.RemovedIDs = append(w.RemovedIDs, a.ID)
	w.removeSpatialGrid(a.ID)
	delete(w.Agents, a.ID)
}

func (w *World) cleanupAgentFaction(a *Agent) {
	if a.FactionID == "" {
		return
	}
	f, ok := w.Factions[a.FactionID]
	if !ok {
		a.FactionID = ""
		return
	}

	factionName := f.Name
	wasLeader := f.LeaderID == a.ID

	f.RemoveMember(a.ID)
	a.FactionID = ""

	if f.MemberCount() == 0 {
		delete(w.Factions, f.ID)
		w.addEvent("faction_dissolved", fmt.Sprintf("Faction %s has been dissolved", factionName), &a.Position)
		for _, other := range w.Factions {
			delete(other.Diplomacy, f.ID)
		}
		return
	}

	// Notify surviving members
	for memberID := range f.Members {
		w.appendAgentMsg(memberID, eventMsg(fmt.Sprintf("%s has died and left faction %s", a.Name, factionName)))
	}

	if wasLeader {
		if newLeader, ok := w.Agents[f.LeaderID]; ok {
			w.appendAgentMsg(f.LeaderID, eventMsg(fmt.Sprintf("You are now the leader of %s", factionName)))
			for memberID := range f.Members {
				if memberID != f.LeaderID {
					w.appendAgentMsg(memberID, eventMsg(fmt.Sprintf("%s is now the leader of %s", newLeader.Name, factionName)))
				}
			}
		}
	}
}

func (w *World) dropItem(pos Vec2, itemID string, count int) {
	id := w.nextID()
	w.Ground[id] = &GroundItem{
		ID:        id,
		Item:      itemID,
		Count:     count,
		Position:  pos,
		ChunkKey:  worldToChunk(pos.X, pos.Y),
		DroppedAt: w.Tick,
	}
}

func (w *World) addEvent(evType, desc string, pos *Vec2) {
	w.TickEvents = append(w.TickEvents, Event{
		Type:        evType,
		Description: desc,
		Tick:        w.Tick,
		Position:    pos,
	})
}

// ─── In-progress actions ──────────────────────────────────────────────────────

func (w *World) continuePending(a *Agent) {
	p := a.Pending
	p.TicksLeft--

	if p.Kind == "move" {
		if p.Position != nil {
			_, _, weather := w.WorldTime()
			wmod := WeatherModifiers(weather)
			arrived := a.MoveToward(*p.Position, a.MoveSpeed()*wmod.MoveSpeed)
			w.updateSpatialGrid(a.ID, a.Position)
			if arrived {
				a.Pending = nil
				a.State = StateIdle
				// Ensure chunks around new position are loaded
				w.ensureChunksAround(a.Position, 2)
				w.appendAgentMsg(a.ID, map[string]interface{}{
					"type":   "action_complete",
					"action": "move",
					"tick":   w.Tick,
				})
			}
		}
		return
	}

	if p.TicksLeft <= 0 {
		w.completePending(a, p)
		a.Pending = nil
		a.State = StateIdle
	}
}

func (w *World) completePending(a *Agent, p *PendingAction) {
	switch p.Kind {
	case "gather":
		w.completeGather(a, p)
	case "mine":
		w.completeMine(a, p)
	case "craft":
		w.completeCraft(a, p)
	case "build":
		w.completeBuild(a, p)
	case "farm":
		w.completeFarm(a, p)
	case "rest":
		// resting is handled tick by tick
	case "invent":
		w.completeInvent(a, p)
	}
	// Notify agent that the action finished so it can decide its next action
	// without waiting for the next scheduled perception.
	w.appendAgentMsg(a.ID, map[string]interface{}{
		"type":   "action_complete",
		"action": p.Kind,
		"tick":   w.Tick,
	})
}

// ─── Action processing ────────────────────────────────────────────────────────

// ProcessAction is called from the network hub with the decoded action
func (w *World) ProcessAction(agentID string, action ActionRequest) {
	w.mu.Lock()
	defer w.mu.Unlock()

	a, ok := w.Agents[agentID]
	if !ok || !a.IsOnline {
		return
	}
	a.TicksSinceAction = 0

	// Store thought and goal for viewer
	a.Thought = action.Thought
	a.Goal = action.Goal

	if action.Speak != "" {
		w.processSpeech(a, action.Speak)
	}

	w.processAction(a, action.Action)
}

type ActionRequest struct {
	Thought string
	Goal    string
	Action  ActionBody
	Speak   string
}

type ActionBody struct {
	Kind          string
	TargetID      string
	Position      *Vec2
	Recipe        string
	Quantity      int
	ItemID        string
	OfferItems    []ItemStack
	RequestItems  []ItemStack
	FactionName   string
	FactionID     string
	Stance        string
	BuildingType  string
	BlockType     string
	Role          string
	Invention     *InventionProposal
}

func (w *World) processAction(a *Agent, ab ActionBody) {
	// Idempotency: ignore re-sends of the same in-progress action so the agent
	// can safely resend without resetting the server-side tick countdown.
	if p := a.Pending; p != nil {
		switch ab.Kind {
		case "gather", "mine":
			if p.Kind == ab.Kind && p.TargetID == ab.TargetID {
				return
			}
		case "craft":
			if p.Kind == "craft" && p.Recipe == ab.Recipe {
				return
			}
		case "build":
			if p.Kind == "build" {
				return
			}
		}
	}

	switch ab.Kind {
	case "move":
		w.actionMove(a, ab)
	case "gather":
		w.actionGather(a, ab)
	case "mine":
		w.actionMine(a, ab)
	case "attack":
		w.actionAttack(a, ab)
	case "craft":
		w.actionCraft(a, ab)
	case "build":
		w.actionBuild(a, ab)
	case "eat":
		w.actionEat(a, ab)
	case "drink":
		w.actionDrink(a, ab)
	case "rest":
		w.actionRest(a)
	case "wait":
		a.State = StateIdle
		a.Pending = nil
	case "trade_offer":
		w.actionTradeOffer(a, ab)
	case "trade_accept":
		w.actionTradeAccept(a, ab)
	case "trade_reject":
		w.actionTradeReject(a, ab)
	case "form_faction":
		w.actionFormFaction(a, ab)
	case "invite_faction":
		w.actionInviteFaction(a, ab)
	case "join_faction":
		w.actionJoinFaction(a, ab)
	case "leave_faction":
		w.actionLeaveFaction(a)
	case "diplomacy":
		w.actionDiplomacy(a, ab)
	case "equip":
		w.actionEquip(a, ab)
	case "pickup":
		w.actionPickup(a, ab)
	case "drop":
		w.actionDrop(a, ab)
	case "farm":
		w.actionFarm(a, ab)
	case "harvest":
		w.actionHarvest(a, ab)
	case "place_block":
		w.actionPlaceBlock(a, ab)
	case "remove_block":
		w.actionRemoveBlock(a, ab)
	case "invent":
		w.actionInvent(a, ab)
	case "set_role":
		w.actionSetRole(a, ab)
	}
}

func (w *World) processSpeech(a *Agent, text string) {
	if len(text) > 300 {
		text = text[:300]
	}
	a.Speaking = text
	a.SpeakTick = w.Tick
	msg := ChatMsg{
		FromID:   a.ID,
		FromName: a.Name,
		Text:     text,
		Tick:     w.Tick,
		NearPos:  &a.Position,
	}
	w.ChatLog = append(w.ChatLog, msg)
	if len(w.ChatLog) > 200 {
		w.ChatLog = w.ChatLog[len(w.ChatLog)-200:]
	}
	// Deliver to nearby agents
	for _, other := range w.Agents {
		if other.ID != a.ID && other.IsOnline {
			dist := distVec(a.Position, other.Position)
			if dist <= VisionRadius*2 {
				w.appendAgentMsg(other.ID, msg)
			}
		}
	}
}

func (w *World) actionSetRole(a *Agent, ab ActionBody) {
	role := ab.Role
	if len(role) > 40 {
		role = role[:40]
	}
	if role == "" {
		a.Role = ""
		w.sendResult(a.ID, true, "Role cleared")
		return
	}
	a.Role = role
	log.Printf("[role] tick=%d agent=%s role=%s", w.Tick, a.Name, role)
	w.sendResult(a.ID, true, fmt.Sprintf("Role set to %s", role))
}

// ─── Individual action handlers ───────────────────────────────────────────────

const maxMoveRange = 30.0

func (w *World) actionMove(a *Agent, ab ActionBody) {
	if ab.Position == nil {
		w.sendResult(a.ID, false, "move requires a position")
		return
	}
	target := *ab.Position
	// Clamp target within maxMoveRange tiles of current position
	dx := target.X - a.Position.X
	dy := target.Y - a.Position.Y
	dist := math.Sqrt(dx*dx + dy*dy)
	if dist > maxMoveRange {
		ratio := maxMoveRange / dist
		target.X = a.Position.X + dx*ratio
		target.Y = a.Position.Y + dy*ratio
	}
	if !w.IsWalkable(target) {
		w.sendResult(a.ID, false, "target position is not walkable")
		return
	}
	a.State = StateMoving
	a.Pending = &PendingAction{
		Kind:      "move",
		Position:  &target,
		TicksLeft: 9999,
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Moving to (%.1f, %.1f)", target.X, target.Y))
}

func (w *World) actionGather(a *Agent, ab ActionBody) {
	node := w.findResourceNode(ab.TargetID)
	if node == nil {
		w.sendResult(a.ID, false, "resource node not found")
		return
	}
	if node.Depleted {
		w.sendResult(a.ID, false, "resource node is depleted")
		return
	}
	if a.DistanceTo(node.Position) > InteractRadius {
		w.sendResult(a.ID, false, "too far away to gather")
		return
	}
	required := node.Type.RequiredTool()
	if !a.HasTool(required) {
		w.sendResult(a.ID, false, fmt.Sprintf("requires a %s to gather this", required))
		return
	}
	a.AutoEquipBestTool(required)
	efficiency := a.ToolEfficiency(required) * a.SkillBonus("gathering") * a.RoleBonus("gathering")
	_, _, gatherWeather := w.WorldTime()
	gatherMod := WeatherModifiers(gatherWeather)
	ticksNeeded := int(math.Max(5, 30/(efficiency*gatherMod.GatherSpeed)))
	a.State = StateGathering
	a.Pending = &PendingAction{
		Kind:      "gather",
		TargetID:  node.ID,
		TicksLeft: ticksNeeded,
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Gathering %s", node.Type.String()))
}

func (w *World) completeGather(a *Agent, p *PendingAction) {
	node := w.findResourceNode(p.TargetID)
	if node == nil || node.Depleted {
		return
	}
	required := node.Type.RequiredTool()
	efficiency := a.ToolEfficiency(required)
	amount := math.Min(node.Quantity, (1.0+efficiency*0.5)*a.RoleBonus("gathering"))
	node.Deplete(amount)
	item := node.Type.YieldItem()
	count := int(math.Max(1, amount))
	a.AddItem(item, count)
	a.GrantXP("gathering", 1.0)
	// Chance to find seeds when gathering plant-based resources
	switch node.Type {
	case ResourceGrass:
		if w.rng.Float64() < 0.25 {
			a.AddItem("seeds", 1)
		}
	case ResourceBerryBush:
		if w.rng.Float64() < 0.15 {
			a.AddItem("seeds", 1)
		}
	case ResourceMushroom:
		if w.rng.Float64() < 0.10 {
			a.AddItem("seeds", 1)
		}
	}
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Gathered %d %s", count, item))
	// Remember location
	a.RememberLocation(fmt.Sprintf("%s at (%.0f,%.0f)", node.Type.String(), node.Position.X, node.Position.Y),
		node.Position, node.Type.String(), w.Tick)
	w.sendResult(a.ID, true, fmt.Sprintf("Gathered %d %s", count, item))
}

func (w *World) actionMine(a *Agent, ab ActionBody) {
	// Mining works like gather but only for ore/stone/coal nodes
	node := w.findResourceNode(ab.TargetID)
	if node == nil {
		w.sendResult(a.ID, false, "resource node not found")
		return
	}
	if node.Depleted {
		w.sendResult(a.ID, false, "ore vein is exhausted")
		return
	}
	if a.DistanceTo(node.Position) > InteractRadius {
		w.sendResult(a.ID, false, "too far away to mine")
		return
	}
	required := node.Type.RequiredTool()
	if required != "pickaxe" && required != "shovel" {
		w.sendResult(a.ID, false, "this node cannot be mined")
		return
	}
	if !a.HasTool(required) {
		w.sendResult(a.ID, false, fmt.Sprintf("requires a %s", required))
		return
	}
	a.AutoEquipBestTool(required)
	efficiency := a.ToolEfficiency(required) * a.SkillBonus("mining") * a.RoleBonus("mining")
	_, _, mineWeather := w.WorldTime()
	mineMod := WeatherModifiers(mineWeather)
	ticksNeeded := int(math.Max(10, 60/(efficiency*mineMod.GatherSpeed)))
	a.State = StateMining
	a.Pending = &PendingAction{
		Kind:      "mine",
		TargetID:  node.ID,
		TicksLeft: ticksNeeded,
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Mining %s", node.Type.String()))
}

func (w *World) completeMine(a *Agent, p *PendingAction) {
	node := w.findResourceNode(p.TargetID)
	if node == nil || node.Depleted {
		return
	}
	required := node.Type.RequiredTool()
	efficiency := a.ToolEfficiency(required)
	amount := math.Min(node.Quantity, (0.5+efficiency*0.8)*a.RoleBonus("mining"))
	node.Deplete(amount)
	item := node.Type.YieldItem()
	count := int(math.Max(1, amount))
	a.AddItem(item, count)
	a.GrantXP("mining", 1.0)
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Mined %d %s", count, item))
	a.RememberLocation(fmt.Sprintf("%s vein at (%.0f,%.0f)", item, node.Position.X, node.Position.Y),
		node.Position, node.Type.String(), w.Tick)
	w.sendResult(a.ID, true, fmt.Sprintf("Mined %d %s", count, item))
	if node.Depleted {
		w.addEvent("ore_depleted", fmt.Sprintf("%s vein depleted", node.Type.String()), &node.Position)
	}
}

func (w *World) actionAttack(a *Agent, ab ActionBody) {
	if a.AttackCooldown > 0 {
		w.sendResult(a.ID, false, "attack is on cooldown")
		return
	}
	target, ok := w.Agents[ab.TargetID]
	if !ok || (!target.IsOnline && !target.IsNPC()) {
		w.sendResult(a.ID, false, "target not found")
		return
	}
	if a.DistanceTo(target.Position) > InteractRadius*1.5 {
		w.sendResult(a.ID, false, "target is out of attack range")
		return
	}
	damage := a.EffectiveAttack() * a.RoleBonus("combat")
	defense := target.EffectiveDefense() * target.RoleBonus("defense")
	_, _, combatWeather := w.WorldTime()
	combatMod := WeatherModifiers(combatWeather)
	netDamage := math.Max(1, (damage-defense*0.4)*combatMod.CombatAccuracy)
	target.Health -= netDamage
	if target.Health < 0 {
		target.Health = 0
	}
	a.AttackCooldown = 15
	a.State = StateFighting
	target.State = StateFighting
	a.GrantXP("combat", 0.5)

	// Passive NPCs flee when attacked
	if target.IsNPC() && (target.NPCType == "deer" || target.NPCType == "rabbit") {
		target.NPCFleeFrom = a.ID
		target.NPCFleeTicks = 30
	}

	// Update relationships
	a.UpdateRelationship(target.ID, target.Name, -0.2, w.Tick)
	target.UpdateRelationship(a.ID, a.Name, -0.3, w.Tick)

	w.addEvent("combat", fmt.Sprintf("%s attacked %s for %.0f damage", a.Name, target.Name, netDamage), &a.Position)
	w.sendResult(a.ID, true, fmt.Sprintf("Attacked %s for %.0f damage (%.0f HP remaining)", target.Name, netDamage, target.Health))
	w.appendAgentMsg(target.ID, eventMsg(fmt.Sprintf("You were attacked by %s for %.0f damage!", a.Name, netDamage)))

	if target.IsDead() {
		w.killAgent(target)
	}
}

func (w *World) actionCraft(a *Agent, ab ActionBody) {
	recipe, ok := Recipes[ab.Recipe]
	if !ok {
		w.sendResult(a.ID, false, fmt.Sprintf("unknown recipe: %s", ab.Recipe))
		return
	}
	qty := ab.Quantity
	if qty <= 0 {
		qty = 1
	}

	// Check for required building nearby
	if recipe.RequiresBuildingType != "" {
		if !w.hasBuildingNearby(a.Position, recipe.RequiresBuildingType, InteractRadius*2) {
			w.sendResult(a.ID, false, fmt.Sprintf("requires nearby %s", recipe.RequiresBuildingType))
			return
		}
	}

	// Scale inputs by quantity
	required := make(map[string]int, len(recipe.Inputs))
	for item, count := range recipe.Inputs {
		required[item] = count * qty
	}
	if !a.HasItems(required) {
		w.sendResult(a.ID, false, "insufficient materials")
		return
	}
	a.ConsumeItems(required)
	ticksNeeded := int(float64(recipe.WorkTicks*qty) / (a.SkillBonus("crafting") * a.RoleBonus("crafting")))

	a.State = StateCrafting
	a.Pending = &PendingAction{
		Kind:      "craft",
		Recipe:    ab.Recipe,
		Quantity:  qty,
		TicksLeft: ticksNeeded,
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Crafting %dx %s", qty, ab.Recipe))
}

func (w *World) completeCraft(a *Agent, p *PendingAction) {
	recipe := Recipes[p.Recipe]
	count := recipe.OutputCount * p.Quantity
	a.AddItem(recipe.Output, count)
	a.GrantXP("crafting", 1.5*float64(p.Quantity))
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Crafted %d %s", count, recipe.Output))
	w.sendResult(a.ID, true, fmt.Sprintf("Crafted %d %s", count, recipe.Output))

	// Knowledge propagation: nearby agents learn invented recipes by observation
	if _, isInvented := w.InventedRecipes[p.Recipe]; isInvented {
		w.spreadRecipeKnowledge(a.Position, p.Recipe)
	}
}

// ─── Invention action ────────────────────────────────────────────────────────

func (w *World) actionInvent(a *Agent, ab ActionBody) {
	if ab.Invention == nil {
		w.sendResult(a.ID, false, "invent action requires an invention proposal")
		return
	}
	p := ab.Invention

	// Validate the proposal
	itemDef, recipe, err := ValidateInvention(*p, w.ItemValues)
	if err != nil {
		w.sendResult(a.ID, false, fmt.Sprintf("invention rejected: %s", err))
		return
	}

	// Check agent has the required inputs
	if !a.HasItems(p.Inputs) {
		w.sendResult(a.ID, false, "insufficient materials for invention")
		return
	}
	a.ConsumeItems(p.Inputs)

	ticksNeeded := int(float64(InventionWorkTicks(recipe)) / a.SkillBonus("crafting"))

	a.State = StateInventing
	a.Pending = &PendingAction{
		Kind:      "invent",
		Recipe:    itemDef.ID,
		TicksLeft: ticksNeeded,
	}

	// Stash the validated definitions on the world so completeInvent can retrieve them.
	// Use a temporary key to avoid polluting the global maps before completion.
	w.InventedItems["_pending_"+itemDef.ID] = itemDef
	w.InventedRecipes["_pending_"+itemDef.ID] = recipe

	w.sendResult(a.ID, true, fmt.Sprintf("Inventing %s (%s)", p.Name, p.Category))
}

func (w *World) completeInvent(a *Agent, p *PendingAction) {
	pendingKey := "_pending_" + p.Recipe
	itemDef, ok := w.InventedItems[pendingKey]
	if !ok {
		return
	}
	recipe := w.InventedRecipes[pendingKey]

	// Clean up pending keys
	delete(w.InventedItems, pendingKey)
	delete(w.InventedRecipes, pendingKey)

	// Register in global maps so all existing code paths (craft, equip, eat, etc.) work
	Items[itemDef.ID] = itemDef
	Recipes[itemDef.ID] = recipe

	// Track as invented
	w.InventedItems[itemDef.ID] = itemDef
	w.InventedRecipes[itemDef.ID] = recipe

	// Update item values with the new item
	w.ItemValues[itemDef.ID] = 0
	for inputID, count := range recipe.Inputs {
		if v, ok := w.ItemValues[inputID]; ok {
			w.ItemValues[itemDef.ID] += v * float64(count)
		}
	}

	// Give the inventor the item
	a.AddItem(itemDef.ID, recipe.OutputCount)
	a.GrantXP("crafting", 2.0)
	a.GrantXP("invention", 3.0)

	// Inventor learns the recipe
	a.LearnRecipe(itemDef.ID)

	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Invented %s (%s)", itemDef.Name, itemDef.Category.String()))
	w.addEvent("invention", fmt.Sprintf("%s invented %s", a.Name, itemDef.Name), &a.Position)
	w.sendResult(a.ID, true, fmt.Sprintf("Invented %s! Recipe now available.", itemDef.Name))

	// Spread knowledge to nearby agents
	w.spreadRecipeKnowledge(a.Position, itemDef.ID)
}

// spreadRecipeKnowledge teaches nearby agents about an invented recipe.
func (w *World) spreadRecipeKnowledge(pos Vec2, recipeID string) {
	for _, other := range w.Agents {
		if other.DistanceTo(pos) <= VisionRadius && other.IsOnline {
			other.LearnRecipe(recipeID)
		}
	}
}

func (w *World) actionBuild(a *Agent, ab ActionBody) {
	btStr := ab.BuildingType
	bt, ok := BuildingNameToType[btStr]
	if !ok {
		w.sendResult(a.ID, false, fmt.Sprintf("unknown building type: %s", btStr))
		return
	}
	def := Buildings[bt]
	if ab.Position == nil {
		w.sendResult(a.ID, false, "build requires a position")
		return
	}
	pos := *ab.Position
	if !w.IsWalkable(pos) && !def.IsPassable {
		w.sendResult(a.ID, false, "cannot place building here")
		return
	}
	if !a.HasItems(def.Cost) {
		w.sendResult(a.ID, false, fmt.Sprintf("need: %v", def.Cost))
		return
	}
	a.ConsumeItems(def.Cost)

	bID := w.nextID()
	factionID := a.FactionID
	cc := worldToChunk(pos.X, pos.Y)
	building := NewBuilding(bID, bt, pos, a.ID, factionID, cc)
	building.BuildProgress = 0

	w.Buildings[bID] = building
	chunk := w.ensureChunk(cc)
	chunk.Buildings[bID] = building

	a.State = StateBuilding
	a.Pending = &PendingAction{
		Kind:      "build",
		TargetID:  bID,
		TicksLeft: int(float64(def.WorkTicks) / (a.SkillBonus("building") * a.RoleBonus("building"))),
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Building %s at (%.1f, %.1f)", def.Name, pos.X, pos.Y))
}

func (w *World) completeBuild(a *Agent, p *PendingAction) {
	b, ok := w.Buildings[p.TargetID]
	if !ok {
		return
	}
	b.BuildProgress = 1.0
	a.GrantXP("building", 2.0)
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Built %s at (%.0f, %.0f)", b.Name(), b.Position.X, b.Position.Y))
	a.RememberLocation(fmt.Sprintf("%s at (%.0f,%.0f)", b.Name(), b.Position.X, b.Position.Y),
		b.Position, "building", w.Tick)
	w.addEvent("building_complete", fmt.Sprintf("%s built %s", a.Name, b.Name()), &b.Position)
	w.sendResult(a.ID, true, fmt.Sprintf("Completed %s", b.Name()))
}

func (w *World) actionPlaceBlock(a *Agent, ab ActionBody) {
	btStr := ab.BlockType
	bt, ok := BlockNameToType[btStr]
	if !ok {
		w.sendResult(a.ID, false, fmt.Sprintf("unknown block type: %s", btStr))
		return
	}
	if ab.Position == nil {
		w.sendResult(a.ID, false, "place_block requires a position")
		return
	}

	wx := int(math.Floor(ab.Position.X))
	wy := int(math.Floor(ab.Position.Y))

	blockCenter := Vec2{X: float64(wx) + 0.5, Y: float64(wy) + 0.5}
	if a.DistanceTo(blockCenter) > InteractRadius+1 {
		w.sendResult(a.ID, false, "too far away")
		return
	}

	def := BlockDefs[bt]
	if !a.HasItems(def.Cost) {
		w.sendResult(a.ID, false, fmt.Sprintf("need: %v", def.Cost))
		return
	}

	a.ConsumeItems(def.Cost)
	err := w.PlaceBlock(wx, wy, bt, a.ID, a.FactionID)
	if err != nil {
		// Refund on failure
		for item, count := range def.Cost {
			a.AddItem(item, count)
		}
		w.sendResult(a.ID, false, err.Error())
		return
	}

	a.GrantXP("building", 0.5)
	w.sendResult(a.ID, true, fmt.Sprintf("Placed %s at (%d, %d)", def.Name, wx, wy))
}

func (w *World) actionRemoveBlock(a *Agent, ab ActionBody) {
	if ab.Position == nil {
		w.sendResult(a.ID, false, "remove_block requires a position")
		return
	}

	wx := int(math.Floor(ab.Position.X))
	wy := int(math.Floor(ab.Position.Y))

	blockCenter := Vec2{X: float64(wx) + 0.5, Y: float64(wy) + 0.5}
	if a.DistanceTo(blockCenter) > InteractRadius+1 {
		w.sendResult(a.ID, false, "too far away")
		return
	}

	err := w.RemoveBlock(wx, wy)
	if err != nil {
		w.sendResult(a.ID, false, err.Error())
		return
	}

	w.sendResult(a.ID, true, fmt.Sprintf("Removed block at (%d, %d)", wx, wy))
}

func (w *World) actionFarm(a *Agent, ab ActionBody) {
	// Find a nearby completed farm plot
	var farm *Building
	for _, b := range w.Buildings {
		if b.Type == BuildingFarmPlot && b.IsComplete() && a.DistanceTo(b.Position) <= InteractRadius*2 {
			if b.FarmCrop == "" { // not already planted
				farm = b
				break
			}
		}
	}
	if farm == nil {
		w.sendResult(a.ID, false, "no available farm plot nearby")
		return
	}
	if !a.RemoveItem("seeds", 1) {
		w.sendResult(a.ID, false, "need seeds to plant")
		return
	}
	farm.FarmCrop = "grain"
	farm.FarmProgress = 0
	a.State = StateFarming
	a.Pending = &PendingAction{
		Kind:      "farm",
		TargetID:  farm.ID,
		TicksLeft: 5,
	}
	w.sendResult(a.ID, true, "Planting seeds at farm plot")
}

func (w *World) completeFarm(a *Agent, p *PendingAction) {
	b, ok := w.Buildings[p.TargetID]
	if !ok {
		return
	}
	a.GrantXP("farming", 1.5)
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Planted %s at (%.0f, %.0f)", b.FarmCrop, b.Position.X, b.Position.Y))
	w.sendResult(a.ID, true, fmt.Sprintf("Planted %s — it will grow over time", b.FarmCrop))
}

func (w *World) actionHarvest(a *Agent, ab ActionBody) {
	b, ok := w.Buildings[ab.TargetID]
	if !ok || b.Type != BuildingFarmPlot {
		w.sendResult(a.ID, false, "not a farm plot")
		return
	}
	if a.DistanceTo(b.Position) > InteractRadius*2 {
		w.sendResult(a.ID, false, "too far away to harvest")
		return
	}
	if b.FarmCrop == "" {
		w.sendResult(a.ID, false, "nothing is planted here")
		return
	}
	if b.FarmProgress < 1.0 {
		w.sendResult(a.ID, false, fmt.Sprintf("crop is still growing (%.0f%%)", b.FarmProgress*100))
		return
	}
	// Harvest yields 3-5 grain + 1 seeds (for replanting), boosted by role
	yield := int(float64(3+w.rng.Intn(3)) * a.RoleBonus("harvesting"))
	a.AddItem(b.FarmCrop, yield)
	a.AddItem("seeds", 1)
	b.FarmCrop = ""
	b.FarmProgress = 0
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Harvested %d grain", yield))
	w.sendResult(a.ID, true, fmt.Sprintf("Harvested %d grain and 1 seeds", yield))
}

func (w *World) actionEat(a *Agent, ab ActionBody) {
	itemID := ab.ItemID
	def, ok := Items[itemID]
	if !ok || def.HungerRestore == 0 {
		w.sendResult(a.ID, false, "not a food item")
		return
	}
	if !a.RemoveItem(itemID, 1) {
		w.sendResult(a.ID, false, "don't have that item")
		return
	}
	a.Hunger = math.Min(MaxHunger, a.Hunger+def.HungerRestore)
	a.Thirst = math.Min(MaxThirst, a.Thirst+def.ThirstRestore)
	w.sendResult(a.ID, true, fmt.Sprintf("Ate %s (+%.0f hunger)", def.Name, def.HungerRestore))
}

func (w *World) actionDrink(a *Agent, ab ActionBody) {
	// Try to drink from a nearby water source first
	if ab.ItemID == "" {
		// Look for water source
		node := w.findNearbyWaterSource(a.Position)
		if node != nil {
			a.Thirst = math.Min(MaxThirst, a.Thirst+40)
			w.sendResult(a.ID, true, "Drank from water source (+40 thirst)")
			return
		}
	}
	itemID := ab.ItemID
	if itemID == "" {
		itemID = "water_flask"
	}
	def, ok := Items[itemID]
	if !ok || def.ThirstRestore == 0 {
		w.sendResult(a.ID, false, "not a drink item")
		return
	}
	if !a.RemoveItem(itemID, 1) {
		w.sendResult(a.ID, false, "don't have that item")
		return
	}
	a.Thirst = math.Min(MaxThirst, a.Thirst+def.ThirstRestore)
	w.sendResult(a.ID, true, fmt.Sprintf("Drank %s (+%.0f thirst)", def.Name, def.ThirstRestore))
}

func (w *World) actionRest(a *Agent) {
	a.State = StateResting
	a.Pending = &PendingAction{Kind: "rest", TicksLeft: 9999}
	w.sendResult(a.ID, true, "Resting...")
}

func (w *World) actionEquip(a *Agent, ab ActionBody) {
	itemID := ab.ItemID
	if _, ok := a.Inventory[itemID]; !ok {
		w.sendResult(a.ID, false, "item not in inventory")
		return
	}
	def, ok := Items[itemID]
	if !ok {
		return
	}
	switch def.Category {
	case ItemCategoryWeapon:
		a.Equipment.Weapon = itemID
	case ItemCategoryTool:
		a.Equipment.Tool = itemID
	case ItemCategoryArmor:
		switch {
		case len(itemID) >= 5 && itemID[len(itemID)-4:] == "helm":
			a.Equipment.Helmet = itemID
		case len(itemID) >= 6 && itemID[len(itemID)-5:] == "chest":
			a.Equipment.Chest = itemID
		case len(itemID) >= 5 && itemID[len(itemID)-4:] == "legs":
			a.Equipment.Legs = itemID
		}
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Equipped %s", def.Name))
}

func (w *World) actionPickup(a *Agent, ab ActionBody) {
	item, ok := w.Ground[ab.TargetID]
	if !ok {
		w.sendResult(a.ID, false, "item not found")
		return
	}
	if a.DistanceTo(item.Position) > InteractRadius {
		w.sendResult(a.ID, false, "too far away")
		return
	}
	a.AddItem(item.Item, item.Count)
	delete(w.Ground, ab.TargetID)
	// Remove from chunk too
	cc := worldToChunk(item.Position.X, item.Position.Y)
	if chunk, ok := w.Chunks[cc]; ok {
		_ = chunk
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Picked up %d %s", item.Count, item.Item))
}

func (w *World) actionDrop(a *Agent, ab ActionBody) {
	count := ab.Quantity
	if count <= 0 {
		count = 1
	}
	if !a.RemoveItem(ab.ItemID, count) {
		w.sendResult(a.ID, false, "insufficient items to drop")
		return
	}
	w.dropItem(a.Position, ab.ItemID, count)
	w.sendResult(a.ID, true, fmt.Sprintf("Dropped %d %s", count, ab.ItemID))
}

// ─── Trade ────────────────────────────────────────────────────────────────────

func (w *World) actionTradeOffer(a *Agent, ab ActionBody) {
	target, ok := w.Agents[ab.TargetID]
	if !ok || !target.IsOnline {
		w.sendResult(a.ID, false, "agent not found")
		return
	}
	if a.DistanceTo(target.Position) > InteractRadius*2 {
		w.sendResult(a.ID, false, "too far away to trade")
		return
	}
	// Validate agent has offer items
	required := make(map[string]int)
	for _, is := range ab.OfferItems {
		required[is.Item] += is.Count
	}
	if !a.HasItems(required) {
		w.sendResult(a.ID, false, "insufficient items to offer")
		return
	}
	offer := &TradeOffer{
		OfferItems:   ab.OfferItems,
		RequestItems: ab.RequestItems,
		FromID:       a.ID,
		ToID:         target.ID,
		Tick:         w.Tick,
	}
	target.TradeOffers[a.ID] = offer
	a.State = StateTrading

	w.appendAgentMsg(target.ID, tradeOfferMsg(a.Name, ab.OfferItems, ab.RequestItems, a.ID))
	w.sendResult(a.ID, true, fmt.Sprintf("Trade offer sent to %s", target.Name))
	a.UpdateRelationship(target.ID, target.Name, 0.05*a.RoleBonus("trust"), w.Tick)
}

func (w *World) actionTradeAccept(a *Agent, ab ActionBody) {
	offer, ok := a.TradeOffers[ab.TargetID]
	if !ok {
		w.sendResult(a.ID, false, "no trade offer from that agent")
		return
	}
	from, ok := w.Agents[offer.FromID]
	if !ok {
		w.sendResult(a.ID, false, "offering agent not found")
		return
	}
	// Validate both have items
	offerMap := make(map[string]int)
	for _, is := range offer.OfferItems {
		offerMap[is.Item] += is.Count
	}
	requestMap := make(map[string]int)
	for _, is := range offer.RequestItems {
		requestMap[is.Item] += is.Count
	}
	if !from.HasItems(offerMap) {
		w.sendResult(a.ID, false, "offering agent no longer has those items")
		return
	}
	if !a.HasItems(requestMap) {
		w.sendResult(a.ID, false, "you don't have the requested items")
		return
	}
	from.ConsumeItems(offerMap)
	a.ConsumeItems(requestMap)
	for item, count := range offerMap {
		a.AddItem(item, count)
	}
	for item, count := range requestMap {
		from.AddItem(item, count)
	}
	delete(a.TradeOffers, ab.TargetID)
	a.State = StateIdle
	from.State = StateIdle

	a.GrantXP("trading", 1.0)
	from.GrantXP("trading", 1.0)
	a.UpdateRelationship(from.ID, from.Name, 0.1*a.RoleBonus("trust"), w.Tick)
	from.UpdateRelationship(a.ID, a.Name, 0.1*from.RoleBonus("trust"), w.Tick)

	w.addEvent("trade", fmt.Sprintf("%s and %s completed a trade", a.Name, from.Name), &a.Position)
	w.sendResult(a.ID, true, "Trade completed")
	w.appendAgentMsg(from.ID, eventMsg(fmt.Sprintf("%s accepted your trade", a.Name)))
}

func (w *World) actionTradeReject(a *Agent, ab ActionBody) {
	delete(a.TradeOffers, ab.TargetID)
	if from, ok := w.Agents[ab.TargetID]; ok {
		w.appendAgentMsg(from.ID, eventMsg(fmt.Sprintf("%s rejected your trade offer", a.Name)))
	}
	w.sendResult(a.ID, true, "Trade rejected")
}

// ─── Factions ─────────────────────────────────────────────────────────────────

func (w *World) actionFormFaction(a *Agent, ab ActionBody) {
	if a.FactionID != "" {
		w.sendResult(a.ID, false, "already in a faction")
		return
	}
	name := ab.FactionName
	if name == "" {
		name = GenerateFactionName(w.rng)
	}
	fID := w.nextID()
	f := NewFaction(fID, name, a.ID, w.Tick)
	w.Factions[fID] = f
	a.FactionID = fID
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Founded faction %s", name))
	w.addEvent("faction_formed", fmt.Sprintf("%s founded faction %s", a.Name, name), &a.Position)
	w.sendResult(a.ID, true, fmt.Sprintf("Founded faction: %s", name))
}

func (w *World) actionInviteFaction(a *Agent, ab ActionBody) {
	f, ok := w.Factions[a.FactionID]
	if !ok {
		w.sendResult(a.ID, false, "you are not in a faction")
		return
	}
	if f.LeaderID != a.ID {
		w.sendResult(a.ID, false, "only the faction leader can invite")
		return
	}
	target, ok := w.Agents[ab.TargetID]
	if !ok {
		w.sendResult(a.ID, false, "agent not found")
		return
	}
	w.appendAgentMsg(target.ID, factionInviteMsg(f.Name, f.ID, a.Name))
	w.sendResult(a.ID, true, fmt.Sprintf("Invited %s to %s", target.Name, f.Name))
}

func (w *World) actionJoinFaction(a *Agent, ab ActionBody) {
	if a.FactionID != "" {
		w.sendResult(a.ID, false, "already in a faction, leave first")
		return
	}
	f, ok := w.Factions[ab.FactionID]
	if !ok {
		w.sendResult(a.ID, false, "faction not found")
		return
	}
	f.AddMember(a.ID)
	a.FactionID = f.ID
	a.AddHistoryEntry(w.Tick, fmt.Sprintf("Joined faction %s", f.Name))
	w.addEvent("faction_join", fmt.Sprintf("%s joined %s", a.Name, f.Name), &a.Position)
	// Notify all faction members
	for memberID := range f.Members {
		if memberID != a.ID {
			w.appendAgentMsg(memberID, eventMsg(fmt.Sprintf("%s joined your faction", a.Name)))
		}
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Joined faction: %s", f.Name))
}

func (w *World) actionLeaveFaction(a *Agent) {
	if a.FactionID == "" {
		w.sendResult(a.ID, false, "not in a faction")
		return
	}
	f, ok := w.Factions[a.FactionID]
	if !ok {
		a.FactionID = ""
		return
	}
	f.RemoveMember(a.ID)
	a.FactionID = ""
	if f.MemberCount() == 0 {
		delete(w.Factions, f.ID)
	}
	w.sendResult(a.ID, true, fmt.Sprintf("Left faction %s", f.Name))
}

func (w *World) actionDiplomacy(a *Agent, ab ActionBody) {
	if a.FactionID == "" {
		w.sendResult(a.ID, false, "not in a faction")
		return
	}
	myFaction, ok := w.Factions[a.FactionID]
	if !ok || myFaction.LeaderID != a.ID {
		w.sendResult(a.ID, false, "only faction leaders can set diplomacy")
		return
	}
	targetFaction, ok := w.Factions[ab.FactionID]
	if !ok {
		w.sendResult(a.ID, false, "target faction not found")
		return
	}
	stance := Stance(ab.Stance)
	myFaction.SetStance(targetFaction.ID, stance)
	// Notify target faction leader
	if targetFaction.LeaderID != "" {
		w.appendAgentMsg(targetFaction.LeaderID, eventMsg(
			fmt.Sprintf("Faction %s has declared %s towards your faction. Message: %s",
				myFaction.Name, stance, ab.FactionID)))
	}
	w.addEvent("diplomacy", fmt.Sprintf("%s declared %s to %s", myFaction.Name, stance, targetFaction.Name), &a.Position)
	w.sendResult(a.ID, true, fmt.Sprintf("Declared %s towards %s", stance, targetFaction.Name))
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func (w *World) findResourceNode(id string) *ResourceNode {
	cc, ok := w.ResourceIndex[id]
	if !ok {
		return nil
	}
	chunk, ok := w.Chunks[cc]
	if !ok {
		return nil
	}
	return chunk.Resources[id]
}

func (w *World) findNearbyWaterSource(pos Vec2) *ResourceNode {
	// Only scan nearby chunks (InteractRadius << ChunkSize)
	cc := worldToChunk(pos.X, pos.Y)
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			chunk, ok := w.Chunks[ChunkCoord{cc.CX + dx, cc.CY + dy}]
			if !ok {
				continue
			}
			for _, node := range chunk.Resources {
				if node.Type == ResourceWaterSpring && !node.Depleted {
					if distVec(pos, node.Position) <= InteractRadius {
						return node
					}
				}
			}
		}
	}
	// Also check if standing on water tile
	tile := w.TileAt(pos.X, pos.Y)
	if tile == TileWater {
		return &ResourceNode{Type: ResourceWaterSpring}
	}
	return nil
}

func (w *World) hasBuildingNearby(pos Vec2, provides string, radius float64) bool {
	for _, b := range w.Buildings {
		if b.IsComplete() && b.Provides() == provides && distVec(pos, b.Position) <= radius {
			return true
		}
	}
	return false
}

func distVec(a, b Vec2) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	return math.Sqrt(dx*dx + dy*dy)
}

func clamp(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func (w *World) sendResult(agentID string, ok bool, msg string) {
	w.appendAgentMsg(agentID, struct {
		Type    string `json:"type"`
		Success bool   `json:"success"`
		Message string `json:"message"`
	}{"action_result", ok, msg})
}

func (w *World) appendAgentMsg(agentID string, msg interface{}) {
	w.AgentMessages[agentID] = append(w.AgentMessages[agentID], msg)
}

func eventMsg(text string) interface{} {
	return struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}{"event", text}
}

func tradeOfferMsg(fromName string, offer, request []ItemStack, fromID string) interface{} {
	return struct {
		Type         string      `json:"type"`
		FromID       string      `json:"from_id"`
		FromName     string      `json:"from_name"`
		OfferItems   []ItemStack `json:"offer_items"`
		RequestItems []ItemStack `json:"request_items"`
	}{"trade_offer", fromID, fromName, offer, request}
}

func factionInviteMsg(factionName, factionID, fromName string) interface{} {
	return struct {
		Type        string `json:"type"`
		FactionID   string `json:"faction_id"`
		FactionName string `json:"faction_name"`
		FromName    string `json:"from_name"`
	}{"faction_invite", factionID, factionName, fromName}
}

// ─── Perception generation ────────────────────────────────────────────────────

// BuildPerception generates the perception packet for an agent
// roundVec2 rounds Vec2 coordinates to 1 decimal place to reduce JSON size.
func roundVec2(v Vec2) Vec2 {
	return Vec2{X: math.Round(v.X*10) / 10, Y: math.Round(v.Y*10) / 10}
}

// AgentMemoryVersion returns the current memory version for an agent (0 if not found).
func (w *World) AgentMemoryVersion(agentID string) int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if a, ok := w.Agents[agentID]; ok {
		return a.MemoryVersion
	}
	return 0
}

func (w *World) BuildPerception(agentID string, includeMemory bool) *Perception {
	w.mu.RLock()
	defer w.mu.RUnlock()

	a, ok := w.Agents[agentID]
	if !ok {
		return nil
	}

	hour, day, weather := w.WorldTime()

	vis := a.EffectiveVisionRadius()

	// Build lightweight biome summary instead of sending all ~1256 tiles
	surroundings := w.buildSurroundings(a.Position)

	// Visible agents — use spatial grid to avoid O(N²) scan
	var visAgents []AgentInfo
	for _, otherID := range w.nearbyAgentIDs(a.Position) {
		other := w.Agents[otherID]
		if other == nil || other.ID == agentID {
			continue
		}
		if a.DistanceTo(other.Position) <= vis {
			stance := "neutral"
			rel := w.getRelativeStance(a, other)
			stance = rel
			var fRef *FactionRef
			if other.FactionID != "" {
				if f, ok := w.Factions[other.FactionID]; ok {
					role := "member"
					if f.LeaderID == other.ID {
						role = "leader"
					}
					fRef = &FactionRef{ID: f.ID, Name: f.Name, Role: role}
				}
			}
			visAgents = append(visAgents, AgentInfo{
				ID:       other.ID,
				Name:     other.Name,
				Position: roundVec2(other.Position),
				Health:   math.Round(other.Health*10) / 10,
				Faction:  fRef,
				Stance:   stance,
				IsOnline: other.IsOnline,
				NPCType:  other.NPCType,
				Role:     other.Role,
			})
		}
	}

	// Visible resources — only scan nearby chunks (VisionRadius < ChunkSize)
	var visRes []ResourceInfo
	agentCC := worldToChunk(a.Position.X, a.Position.Y)
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			chunk, ok := w.Chunks[ChunkCoord{agentCC.CX + dx, agentCC.CY + dy}]
			if !ok {
				continue
			}
			for _, node := range chunk.Resources {
				if a.DistanceTo(node.Position) <= vis {
					visRes = append(visRes, ResourceInfo{
						ID:       node.ID,
						Type:     node.Type.String(),
						Position: roundVec2(node.Position),
						Quantity: math.Round(node.Quantity / node.MaxQty * 100),
						Depleted: node.Depleted,
					})
				}
			}
		}
	}

	// Visible buildings
	var visBuildings []BuildingInfo
	for _, b := range w.Buildings {
		if a.DistanceTo(b.Position) <= vis {
			visBuildings = append(visBuildings, BuildingInfo{
				ID:        b.ID,
				Type:      b.Name(),
				Position:  roundVec2(b.Position),
				OwnerID:   b.OwnerID,
				FactionID: b.FactionID,
				HP:        math.Round(b.HP*10) / 10,
				MaxHP:     b.MaxHP,
			})
		}
	}

	// Visible ground items
	var visItems []GroundItemInfo
	for _, gi := range w.Ground {
		if a.DistanceTo(gi.Position) <= vis {
			visItems = append(visItems, GroundItemInfo{
				ID:       gi.ID,
				Item:     gi.Item,
				Count:    gi.Count,
				Position: roundVec2(gi.Position),
			})
		}
	}

	// Nearby messages (last 100 ticks, within range; capped at 5)
	var msgs []ChatMsgInfo
	for _, msg := range w.ChatLog {
		if w.Tick-msg.Tick > 100 {
			continue
		}
		if msg.NearPos != nil && a.DistanceTo(*msg.NearPos) > VisionRadius*2 {
			continue
		}
		msgs = append(msgs, ChatMsgInfo{
			FromID:   msg.FromID,
			FromName: msg.FromName,
			Text:     msg.Text,
			Tick:     msg.Tick,
		})
	}
	if len(msgs) > 5 {
		msgs = msgs[len(msgs)-5:]
	}

	// Self info
	var fRef *FactionRef
	if a.FactionID != "" {
		if f, ok := w.Factions[a.FactionID]; ok {
			role := "member"
			if f.LeaderID == a.ID {
				role = "leader"
			}
			fRef = &FactionRef{ID: f.ID, Name: f.Name, Role: role}
		}
	}

	inv := make([]ItemStackInfo, 0, len(a.Inventory))
	for item, count := range a.Inventory {
		inv = append(inv, ItemStackInfo{Item: item, Count: count})
	}

	// Recent events for this agent
	var events []EventInfo
	for _, e := range w.TickEvents {
		if e.Position != nil && a.DistanceTo(*e.Position) <= VisionRadius {
			events = append(events, EventInfo{Type: e.Type, Description: e.Description, Tick: e.Tick})
		}
	}

	// Recent history (last 5)
	hist := a.Memory.History
	if len(hist) > 5 {
		hist = hist[len(hist)-5:]
	}
	var histInfo []HistoryEntryInfo
	for _, h := range hist {
		histInfo = append(histInfo, HistoryEntryInfo{Tick: h.Tick, Description: h.Description})
	}

	// Build memory section only when requested (Opt 3: delta perception)
	var memInfo *AgentMemoryInfo
	if includeMemory {
		// Convert LocationMemory to PerceptionLocationMemory; cap to nearest 10
		allLocs := a.Memory.KnownLocations
		type locWithDist struct {
			loc  LocationMemory
			dist float64
		}
		locsWithDist := make([]locWithDist, len(allLocs))
		for i, l := range allLocs {
			locsWithDist[i] = locWithDist{l, a.DistanceTo(l.Position)}
		}
		sort.Slice(locsWithDist, func(i, j int) bool {
			return locsWithDist[i].dist < locsWithDist[j].dist
		})
		maxLocs := 10
		if len(locsWithDist) < maxLocs {
			maxLocs = len(locsWithDist)
		}
		locs := make([]PerceptionLocationMemory, maxLocs)
		for i := 0; i < maxLocs; i++ {
			l := locsWithDist[i].loc
			locs[i] = PerceptionLocationMemory{
				Label:        l.Label,
				Position:     roundVec2(l.Position),
				Type:         l.Type,
				LastSeenTick: l.LastSeen,
			}
		}
		recipes := a.Memory.KnownRecipes
		if len(recipes) > 20 {
			recipes = recipes[len(recipes)-20:]
		}
		memInfo = &AgentMemoryInfo{
			KnownLocations: locs,
			Relationships:  a.Memory.Relationships,
			RecentHistory:  histInfo,
			KnownRecipes:   recipes,
		}
	}

	return &Perception{
		Type: "perception",
		Tick: w.Tick,
		Time: WorldTimeInfo{Hour: hour, Day: day, Weather: weather},
		Self: SelfInfo{
			ID:        a.ID,
			Name:      a.Name,
			Position:  roundVec2(a.Position),
			Health:    math.Round(a.Health*10) / 10,
			Hunger:    math.Round(a.Hunger*10) / 10,
			Thirst:    math.Round(a.Thirst*10) / 10,
			Energy:    math.Round(a.Energy*10) / 10,
			Inventory: inv,
			Equipment: a.Equipment,
			Faction:   fRef,
			Skills:    a.Skills,
			Role:      a.Role,
		},
		Surroundings: surroundings,
		Visible: VisibleArea{
			Agents:    visAgents,
			Resources: visRes,
			Buildings: visBuildings,
			Items:     visItems,
		},
		Messages: msgs,
		Events:   events,
		Memory:   memInfo,
	}
}

// buildSurroundings samples the 8 compass directions at ~10u to build a biome summary.
// This replaces the 1,256-tile perception loop with at most 9 tile lookups.
func (w *World) buildSurroundings(pos Vec2) SurroundingsInfo {
	current := w.TileAt(pos.X, pos.Y).String()
	seen := map[string]bool{current: true}
	const sampleDist = 10.0
	offsets := [][2]float64{
		{0, -sampleDist}, {sampleDist, -sampleDist}, {sampleDist, 0}, {sampleDist, sampleDist},
		{0, sampleDist}, {-sampleDist, sampleDist}, {-sampleDist, 0}, {-sampleDist, -sampleDist},
	}
	var nearby []string
	for _, off := range offsets {
		t := w.TileAt(pos.X+off[0], pos.Y+off[1]).String()
		if !seen[t] {
			seen[t] = true
			nearby = append(nearby, t)
		}
	}
	return SurroundingsInfo{CurrentBiome: current, NearbyBiomes: nearby}
}

func (w *World) getRelativeStance(a, other *Agent) string {
	// Aggressive NPCs are always hostile to players (and vice versa)
	if other.IsNPC() && (other.NPCType == "wolf" || other.NPCType == "bandit") {
		return "hostile"
	}
	if a.IsNPC() && (a.NPCType == "wolf" || a.NPCType == "bandit") {
		return "hostile"
	}

	if a.FactionID == "" || other.FactionID == "" {
		// No factions: base on relationship trust
		for _, rel := range a.Memory.Relationships {
			if rel.AgentID == other.ID {
				if rel.Trust > 0.3 {
					return "friendly"
				} else if rel.Trust < -0.3 {
					return "hostile"
				}
				return "neutral"
			}
		}
		return "neutral"
	}
	if a.FactionID == other.FactionID {
		return "friendly"
	}
	if af, ok := w.Factions[a.FactionID]; ok {
		stance := af.GetStance(other.FactionID)
		switch stance {
		case StanceAlly:
			return "friendly"
		case StanceHostile, StanceWar:
			return "hostile"
		}
	}
	return "neutral"
}

// Perception types (internal, separate from protocol package)
type Perception struct {
	Type         string           `json:"type"`
	Tick         int64            `json:"tick"`
	Time         WorldTimeInfo    `json:"time"`
	Self         SelfInfo         `json:"self"`
	Surroundings SurroundingsInfo `json:"surroundings"`
	Visible      VisibleArea      `json:"visible"`
	Messages     []ChatMsgInfo    `json:"messages,omitempty"`
	Events       []EventInfo      `json:"events,omitempty"`
	Memory       *AgentMemoryInfo `json:"memory,omitempty"`
}

type WorldTimeInfo struct {
	Hour    float64 `json:"hour"`
	Day     int     `json:"day"`
	Weather string  `json:"weather"`
}

type SelfInfo struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Position  Vec2           `json:"position"`
	Health    float64        `json:"health"`
	Hunger    float64        `json:"hunger"`
	Thirst    float64        `json:"thirst"`
	Energy    float64        `json:"energy"`
	Inventory []ItemStackInfo `json:"inventory"`
	Equipment AgentEquipment `json:"equipment"`
	Faction   *FactionRef    `json:"faction,omitempty"`
	Skills    map[string]int `json:"skills,omitempty"`
	Role      string         `json:"role,omitempty"`
}

type FactionRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type SurroundingsInfo struct {
	CurrentBiome string   `json:"current_biome"`
	NearbyBiomes []string `json:"nearby_biomes"` // unique tile types within vision radius
}

type VisibleArea struct {
	Agents    []AgentInfo      `json:"agents,omitempty"`
	Resources []ResourceInfo   `json:"resources,omitempty"`
	Buildings []BuildingInfo   `json:"buildings,omitempty"`
	Items     []GroundItemInfo `json:"items,omitempty"`
}

type AgentInfo struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Position Vec2        `json:"position"`
	Health   float64     `json:"health"`
	Faction  *FactionRef `json:"faction,omitempty"`
	Stance   string      `json:"stance"`
	IsOnline bool        `json:"is_online"`
	NPCType  string      `json:"npc_type,omitempty"`
	Role     string      `json:"role,omitempty"`
}

type ResourceInfo struct {
	ID       string  `json:"id"`
	Type     string  `json:"type"`
	Position Vec2    `json:"position"`
	Quantity float64 `json:"quantity"`
	Depleted bool    `json:"depleted"`
}

type BuildingInfo struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Position  Vec2    `json:"position"`
	OwnerID   string  `json:"owner_id"`
	FactionID string  `json:"faction_id"`
	HP        float64 `json:"hp"`
	MaxHP     float64 `json:"max_hp"`
}

type GroundItemInfo struct {
	ID       string `json:"id"`
	Item     string `json:"item"`
	Count    int    `json:"count"`
	Position Vec2   `json:"position"`
}

type ChatMsgInfo struct {
	FromID   string `json:"from_id"`
	FromName string `json:"from_name"`
	Text     string `json:"text"`
	Tick     int64  `json:"tick"`
}

type EventInfo struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Tick        int64  `json:"tick"`
}

type ItemStackInfo struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

type AgentMemoryInfo struct {
	KnownLocations []PerceptionLocationMemory `json:"known_locations"`
	Relationships  []AgentRelationship        `json:"relationships"`
	RecentHistory  []HistoryEntryInfo         `json:"recent_history"`
	KnownRecipes   []string                   `json:"known_recipes,omitempty"`
}

// PerceptionLocationMemory is used for perception serialization.
// Differs from LocationMemory in that it uses "last_seen_tick" (matching the Python protocol)
// instead of "last_seen".
type PerceptionLocationMemory struct {
	Label        string `json:"label"`
	Position     Vec2   `json:"position"`
	Type         string `json:"type"`
	LastSeenTick int64  `json:"last_seen_tick"`
}

type HistoryEntryInfo struct {
	Tick        int64  `json:"tick"`
	Description string `json:"description"`
}

// ─── Oracle god-command methods ────────────────────────────────────────────────

// SetWeatherOverride overrides computed weather. Pass "" to resume the natural cycle.
func (w *World) SetWeatherOverride(weather string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.WeatherOverride = weather
}

// GrantItem adds count of itemID to the agent's inventory.
func (w *World) GrantItem(agentID, itemID string, count int) {
	if count <= 0 {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	a, ok := w.Agents[agentID]
	if !ok {
		return
	}
	a.Inventory[itemID] += count
}

// TeleportAgent moves an agent to a new position immediately.
func (w *World) TeleportAgent(agentID string, pos Vec2) {
	w.mu.Lock()
	defer w.mu.Unlock()
	a, ok := w.Agents[agentID]
	if !ok {
		return
	}
	w.updateSpatialGrid(agentID, pos)
	a.Position = pos
	w.ensureChunksAround(pos, 3)
}

// SendMessageToAgent injects a server event message into the agent's message queue.
func (w *World) SendMessageToAgent(agentID, text string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.Agents[agentID]; !ok {
		return
	}
	w.appendAgentMsg(agentID, eventMsg(text))
}
