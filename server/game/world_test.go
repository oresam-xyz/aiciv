package game

import (
	"encoding/json"
	"math/rand"
	"strings"
	"testing"
)

func TestNewWorld(t *testing.T) {
	w := NewWorld(42)
	if w == nil {
		t.Fatal("NewWorld returned nil")
	}
	// 5x5 pre-generated spawn area
	if len(w.Chunks) < 25 {
		t.Errorf("expected at least 25 pre-generated chunks, got %d", len(w.Chunks))
	}
}

func TestAddRemoveAgent(t *testing.T) {
	w := NewWorld(42)

	a := w.AddAgent("TestAgent")
	if a == nil {
		t.Fatal("AddAgent returned nil")
	}
	if a.Name != "TestAgent" {
		t.Errorf("agent name = %q, want %q", a.Name, "TestAgent")
	}
	if _, ok := w.Agents[a.ID]; !ok {
		t.Error("agent not found in world.Agents after AddAgent")
	}

	w.RemoveAgent(a.ID)
	agent, ok := w.Agents[a.ID]
	if !ok {
		t.Error("agent was removed from map; should remain with IsOnline=false")
	} else if agent.IsOnline {
		t.Error("agent.IsOnline should be false after RemoveAgent")
	}
}

func TestWorldTime(t *testing.T) {
	w := NewWorld(1)

	hour, day, weather := w.WorldTime()
	if hour != 0 {
		t.Errorf("hour = %v, want 0 at tick 0", hour)
	}
	if day != 0 {
		t.Errorf("day = %d, want 0 at tick 0", day)
	}
	if weather == "" {
		t.Error("weather is empty at tick 0")
	}

	w.Tick = TicksPerDay / 2
	hour, _, _ = w.WorldTime()
	if hour < 11 || hour > 13 {
		t.Errorf("midday hour = %v, want ~12", hour)
	}

	w.Tick = TicksPerDay
	_, day, _ = w.WorldTime()
	if day != 1 {
		t.Errorf("day = %d, want 1 after one full day", day)
	}
}

func TestTickIncrementsCount(t *testing.T) {
	w := NewWorld(1)
	if w.Tick != 0 {
		t.Errorf("initial tick = %d, want 0", w.Tick)
	}
	for i := 0; i < 5; i++ {
		w.Tick_()
	}
	if w.Tick != 5 {
		t.Errorf("tick count = %d, want 5", w.Tick)
	}
}

func TestTickVitalsDecay(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Hungry")
	a.IsOnline = true

	startHunger := a.Hunger
	startThirst := a.Thirst

	for i := 0; i < 10; i++ {
		w.Tick_()
	}

	if a.Hunger >= startHunger {
		t.Errorf("hunger did not decay: was %.2f, now %.2f", startHunger, a.Hunger)
	}
	if a.Thirst >= startThirst {
		t.Errorf("thirst did not decay: was %.2f, now %.2f", startThirst, a.Thirst)
	}
}

func TestFindSpawnPointWalkable(t *testing.T) {
	w := NewWorld(42)
	for i := 0; i < 10; i++ {
		a := w.AddAgent("Spawner")
		if !w.IsWalkable(a.Position) {
			t.Errorf("agent %d spawned on non-walkable tile at %v", i, a.Position)
		}
	}
}

func TestNextIDUnique(t *testing.T) {
	w := NewWorld(1)
	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := w.nextID()
		if seen[id] {
			t.Fatalf("duplicate ID %q at iteration %d", id, i)
		}
		seen[id] = true
	}
}

func TestBuildPerception(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Observer")
	a.IsOnline = true

	p := w.BuildPerception(a.ID, true)
	if p == nil {
		t.Fatal("BuildPerception returned nil")
	}
	if p.Self.ID != a.ID {
		t.Errorf("perception self id = %q, want %q", p.Self.ID, a.ID)
	}
	if p.Self.Health <= 0 {
		t.Errorf("perception self health = %v, should be > 0", p.Self.Health)
	}
}

func TestProcessMoveAction(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Mover")
	a.IsOnline = true

	target := Vec2{a.Position.X + 5, a.Position.Y}
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "move", Position: &target},
	})

	// Action should have been consumed without panic
	w.Tick_()
}

func TestProcessFormFaction(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Leader")
	a.IsOnline = true

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "form_faction", FactionName: "TestOrder"},
	})
	w.Tick_()

	if a.FactionID == "" {
		t.Error("agent should have a faction after form_faction action")
	}
	if _, ok := w.Factions[a.FactionID]; !ok {
		t.Error("faction not found in world.Factions")
	}
}

func TestViewerSnapshot(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Watcher")
	a.IsOnline = true

	snap := w.BuildViewerSnapshot()
	if snap.Type != "snapshot" {
		t.Errorf("snapshot type = %v, want 'snapshot'", snap.Type)
	}
	if len(snap.Chunks) == 0 {
		t.Fatal("snapshot missing chunks")
	}
	if len(snap.Agents) == 0 {
		t.Error("snapshot has no agents")
	}
}

func TestChunkTileEncoding(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("TileTest")
	a.IsOnline = true

	snap := w.BuildViewerSnapshot()
	if len(snap.Chunks) == 0 {
		t.Fatal("no chunks in snapshot")
	}
	c := snap.Chunks[0]
	if len(c.Tiles) != ChunkSize*ChunkSize {
		t.Errorf("chunk tiles len = %d, want %d", len(c.Tiles), ChunkSize*ChunkSize)
	}
	for i, v := range c.Tiles {
		if v < 0 || v > int(TileFarmPlot) {
			t.Errorf("tiles[%d] = %d, out of valid range [0, %d]", i, v, int(TileFarmPlot))
		}
	}
}

func TestViewerDelta(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Watcher")
	a.IsOnline = true

	w.Tick_()
	delta := w.BuildViewerDelta()

	if delta.Type != "delta" {
		t.Errorf("delta type = %v, want 'delta'", delta.Type)
	}
	if delta.Tick == 0 {
		t.Error("delta tick should be > 0 after Tick_()")
	}
}

func TestWeatherCycle(t *testing.T) {
	w := NewWorld(1)
	weathers := map[string]bool{}
	for day := 0; day < 12; day++ {
		w.Tick = int64(day) * TicksPerDay
		_, _, weather := w.WorldTime()
		weathers[weather] = true
	}
	if len(weathers) < 2 {
		t.Errorf("only %d distinct weather types over 12 days, want variety", len(weathers))
	}
}

func TestTileWalkability(t *testing.T) {
	walkable := []TileType{TileGrass, TileForest, TileSand, TileDesert, TileSnow, TileDirt, TileStoneFloor, TileFarmPlot}
	notWalkable := []TileType{TileWater, TileDeepWater, TileMountain}

	for _, tt := range walkable {
		if !tt.IsWalkable() {
			t.Errorf("TileType %d should be walkable", tt)
		}
	}
	for _, tt := range notWalkable {
		if tt.IsWalkable() {
			t.Errorf("TileType %d should not be walkable", tt)
		}
	}
}

func TestResourceNodeDepletion(t *testing.T) {
	// Trees regrow so Depleted stays false; use an ore (no regrowth) to test full depletion.
	treeNode := &ResourceNode{Type: ResourceTree, Quantity: 100, MaxQty: 100}
	treeNode.Deplete(30)
	if treeNode.Quantity != 70 {
		t.Errorf("quantity = %v, want 70 after depleting 30", treeNode.Quantity)
	}
	if treeNode.Depleted {
		t.Error("tree node should not be marked depleted (regrows)")
	}

	// Ore: permanently depleted when quantity hits 0
	oreNode := &ResourceNode{Type: ResourceIronOre, Quantity: 100, MaxQty: 100}
	oreNode.Deplete(100)
	if oreNode.Quantity != 0 {
		t.Errorf("ore quantity = %v, want 0 after full depletion", oreNode.Quantity)
	}
	if !oreNode.Depleted {
		t.Error("ore node should be marked depleted when quantity reaches 0")
	}
}

func TestGenerateFactionName(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		name := GenerateFactionName(rng)
		if name == "" {
			t.Fatal("GenerateFactionName returned empty string")
		}
		seen[name] = true
	}
	if len(seen) < 5 {
		t.Errorf("only %d unique faction names from 20 calls, want variety", len(seen))
	}
}

func TestMultipleAgentsPerception(t *testing.T) {
	w := NewWorld(42)
	agents := make([]*Agent, 5)
	for i := range agents {
		agents[i] = w.AddAgent("Agent")
		agents[i].IsOnline = true
	}

	// All agents should get distinct perceptions without panic
	for _, a := range agents {
		p := w.BuildPerception(a.ID, true)
		if p == nil {
			t.Fatalf("BuildPerception returned nil for agent %s", a.ID)
		}
		if p.Self.ID != a.ID {
			t.Errorf("perception self id mismatch: got %s want %s", p.Self.ID, a.ID)
		}
	}
}

func TestStarvationDamage(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Starving")
	a.IsOnline = true
	a.Hunger = 0
	a.Thirst = 100
	startHealth := a.Health

	for i := 0; i < 10; i++ {
		w.Tick_()
		if !a.IsOnline {
			break // died
		}
	}

	if a.IsAlive() && a.Health >= startHealth {
		t.Error("health should decrease when hunger is 0")
	}
}

func TestKillAgentRemovesFactionMembership(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Leader")
	b := w.AddAgent("Member")
	a.IsOnline = true
	b.IsOnline = true

	fID := w.nextID()
	f := NewFaction(fID, "TestClan", a.ID, w.Tick)
	f.AddMember(b.ID)
	w.Factions[fID] = f
	a.FactionID = fID
	b.FactionID = fID

	b.Health = 0
	w.killAgent(b)

	if b.FactionID != "" {
		t.Error("dead agent should have FactionID cleared")
	}
	if f.Members[b.ID] {
		t.Error("dead agent should be removed from faction members")
	}
	if _, ok := w.Factions[fID]; !ok {
		t.Error("faction should still exist with one surviving member")
	}
	if f.MemberCount() != 1 {
		t.Errorf("expected 1 faction member, got %d", f.MemberCount())
	}
}

func TestKillAgentDissolvesEmptyFaction(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Solo")
	a.IsOnline = true

	fID := w.nextID()
	f := NewFaction(fID, "LoneClan", a.ID, w.Tick)
	w.Factions[fID] = f
	a.FactionID = fID

	// Set up diplomacy from another faction to test cleanup
	otherFID := w.nextID()
	otherF := NewFaction(otherFID, "OtherClan", "nobody", w.Tick)
	otherF.SetStance(fID, StanceAlly)
	w.Factions[otherFID] = otherF

	a.Health = 0
	w.killAgent(a)

	if _, ok := w.Factions[fID]; ok {
		t.Error("faction should be dissolved when last member dies")
	}

	found := false
	for _, e := range w.TickEvents {
		if e.Type == "faction_dissolved" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected faction_dissolved event")
	}

	if _, ok := otherF.Diplomacy[fID]; ok {
		t.Error("stale diplomacy reference to dissolved faction should be cleaned up")
	}
}

func TestKillAgentPromotesNewLeader(t *testing.T) {
	w := NewWorld(42)
	a := w.AddAgent("Leader")
	b := w.AddAgent("Successor")
	a.IsOnline = true
	b.IsOnline = true

	fID := w.nextID()
	f := NewFaction(fID, "TestClan", a.ID, w.Tick)
	f.AddMember(b.ID)
	w.Factions[fID] = f
	a.FactionID = fID
	b.FactionID = fID

	a.Health = 0
	w.killAgent(a)

	if f.LeaderID != b.ID {
		t.Errorf("expected new leader to be %s, got %s", b.ID, f.LeaderID)
	}

	msgs := w.AgentMessages[b.ID]
	foundLeaderMsg := false
	for _, msg := range msgs {
		// eventMsg returns an anonymous struct with Type and Text fields
		b, _ := json.Marshal(msg)
		if strings.Contains(string(b), "You are now the leader of TestClan") {
			foundLeaderMsg = true
		}
	}
	if !foundLeaderMsg {
		t.Error("new leader should receive notification about promotion")
	}
}
