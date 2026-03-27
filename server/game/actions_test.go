package game

import (
	"math"
	"os"
	"testing"
)

// setupTestWorld creates a world with seed 42, adds an agent with IsOnline=true,
// and returns the world and the agent.
func setupTestWorld(t *testing.T) (*World, *Agent) {
	t.Helper()
	w := NewWorld(42)
	a := w.AddAgent("TestAgent")
	a.IsOnline = true
	return w, a
}

// findResourceOfType searches all chunks for a resource node of the given type
// and returns the first match found. If none exists, it injects one into the
// chunk nearest to the origin and returns it.
func findResourceOfType(t *testing.T, w *World, rt ResourceNodeType) *ResourceNode {
	t.Helper()
	for _, chunk := range w.Chunks {
		for _, node := range chunk.Resources {
			if node.Type == rt && !node.Depleted {
				return node
			}
		}
	}
	// No natural node found; inject one into the (0,0) chunk.
	cc := ChunkCoord{0, 0}
	chunk := w.ensureChunk(cc)
	nodeID := w.nextID()
	pos := Vec2{X: 5, Y: 5}
	node := &ResourceNode{
		ID:       nodeID,
		Type:     rt,
		Position: pos,
		Quantity: rt.MaxQuantity(),
		MaxQty:   rt.MaxQuantity(),
		ChunkKey: cc,
	}
	chunk.Resources[nodeID] = node
	w.ResourceIndex[nodeID] = cc
	return node
}

// placeAgentNear moves an agent to within InteractRadius of a position.
func placeAgentNear(t *testing.T, a *Agent, pos Vec2) {
	t.Helper()
	a.Position = Vec2{X: pos.X + 1.0, Y: pos.Y}
}

// tickN ticks the world n times.
func tickN(w *World, n int) {
	for i := 0; i < n; i++ {
		w.Tick_()
	}
}

// ─── Action Tests ────────────────────────────────────────────────────────────

func TestGatherAction(t *testing.T) {
	w, a := setupTestWorld(t)

	// Find a tree resource node
	node := findResourceOfType(t, w, ResourceTree)
	placeAgentNear(t, a, node.Position)

	startWood := a.Inventory["wood_log"]

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "gather", TargetID: node.ID},
	})

	// Tick enough to complete the gathering (30 ticks at base efficiency should be plenty)
	tickN(w, 50)

	if a.Inventory["wood_log"] <= startWood {
		t.Errorf("expected wood_log to increase after gather; start=%d, now=%d", startWood, a.Inventory["wood_log"])
	}
}

func TestMineAction(t *testing.T) {
	w, a := setupTestWorld(t)

	// Give the agent a pickaxe (required for mining)
	a.AddItem("stone_pickaxe", 1)
	a.Equipment.Tool = "stone_pickaxe"

	// Find an iron ore node
	node := findResourceOfType(t, w, ResourceIronOre)
	placeAgentNear(t, a, node.Position)

	startOre := a.Inventory["iron_ore"]

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "mine", TargetID: node.ID},
	})

	// Mining at 1.5 efficiency: ticks = max(10, 60/(1.5*1.0)) = 40
	tickN(w, 60)

	if a.Inventory["iron_ore"] <= startOre {
		t.Errorf("expected iron_ore to increase after mining; start=%d, now=%d", startOre, a.Inventory["iron_ore"])
	}
}

func TestCraftAction(t *testing.T) {
	w, a := setupTestWorld(t)

	// Clear inventory and give exactly 1 wood_log for stick recipe
	a.Inventory = make(map[string]int)
	a.AddItem("wood_log", 1)

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "craft", Recipe: "stick", Quantity: 1},
	})

	// Stick recipe: 5 work ticks at base skill
	tickN(w, 10)

	if a.Inventory["stick"] != 4 {
		t.Errorf("expected 4 sticks after crafting; got %d", a.Inventory["stick"])
	}
	if a.Inventory["wood_log"] != 0 {
		t.Errorf("expected wood_log consumed; got %d remaining", a.Inventory["wood_log"])
	}
}

func TestBuildAction(t *testing.T) {
	w, a := setupTestWorld(t)

	// Give materials for campfire: 3 wood_log, 2 stone
	a.Inventory = make(map[string]int)
	a.AddItem("wood_log", 3)
	a.AddItem("stone", 2)

	buildPos := Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}
	// Ensure the build position is walkable by checking; if not, use agent position
	if !w.IsWalkable(buildPos) {
		buildPos = a.Position
	}

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "build", BuildingType: "campfire", Position: &buildPos},
	})

	// Campfire: 20 work ticks at base skill
	tickN(w, 30)

	// Verify a completed campfire building exists
	found := false
	for _, b := range w.Buildings {
		if b.Type == BuildingCampfire && b.IsComplete() {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected a completed campfire building in the world after build action")
	}
}

func TestAttackAction(t *testing.T) {
	w, a := setupTestWorld(t)

	// Create a second agent near the first
	a2 := w.AddAgent("Victim")
	a2.IsOnline = true
	a2.Position = Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}

	startHealth := a2.Health

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "attack", TargetID: a2.ID},
	})

	if a2.Health >= startHealth {
		t.Errorf("expected victim health to decrease; start=%.1f, now=%.1f", startHealth, a2.Health)
	}
}

func TestTradeAction(t *testing.T) {
	w, a1 := setupTestWorld(t)

	a2 := w.AddAgent("Trader")
	a2.IsOnline = true
	a2.Position = Vec2{X: a1.Position.X + 1.0, Y: a1.Position.Y}

	// Setup inventories
	a1.Inventory = make(map[string]int)
	a1.AddItem("berries", 5)
	a2.Inventory = make(map[string]int)
	a2.AddItem("stone", 3)

	// Agent1 offers 3 berries for 2 stone
	w.ProcessAction(a1.ID, ActionRequest{
		Action: ActionBody{
			Kind:         "trade_offer",
			TargetID:     a2.ID,
			OfferItems:   []ItemStack{{Item: "berries", Count: 3}},
			RequestItems: []ItemStack{{Item: "stone", Count: 2}},
		},
	})

	// Agent2 accepts the trade
	w.ProcessAction(a2.ID, ActionRequest{
		Action: ActionBody{
			Kind:     "trade_accept",
			TargetID: a1.ID,
		},
	})

	// Verify items were swapped
	if a1.Inventory["berries"] != 2 {
		t.Errorf("expected a1 to have 2 berries remaining; got %d", a1.Inventory["berries"])
	}
	if a1.Inventory["stone"] != 2 {
		t.Errorf("expected a1 to have 2 stone; got %d", a1.Inventory["stone"])
	}
	if a2.Inventory["stone"] != 1 {
		t.Errorf("expected a2 to have 1 stone remaining; got %d", a2.Inventory["stone"])
	}
	if a2.Inventory["berries"] != 3 {
		t.Errorf("expected a2 to have 3 berries; got %d", a2.Inventory["berries"])
	}
}

func TestEatAction(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("berries", 5)
	a.Hunger = 50

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "eat", ItemID: "berries"},
	})

	// Berries restore 5 hunger
	expected := math.Min(MaxHunger, 50+5)
	if a.Hunger != expected {
		t.Errorf("expected hunger=%.1f after eating berries; got %.1f", expected, a.Hunger)
	}
	if a.Inventory["berries"] != 4 {
		t.Errorf("expected 4 berries remaining; got %d", a.Inventory["berries"])
	}
}

func TestDrinkAction(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("water_flask", 2)
	a.Thirst = 50

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "drink", ItemID: "water_flask"},
	})

	// Water flask restores 40 thirst
	expected := math.Min(MaxThirst, 50+40)
	if a.Thirst != expected {
		t.Errorf("expected thirst=%.1f after drinking; got %.1f", expected, a.Thirst)
	}
	if a.Inventory["water_flask"] != 1 {
		t.Errorf("expected 1 water_flask remaining; got %d", a.Inventory["water_flask"])
	}
}

func TestEquipAction(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("flint_knife", 1)

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "equip", ItemID: "flint_knife"},
	})

	if a.Equipment.Weapon != "flint_knife" {
		t.Errorf("expected equipped weapon to be flint_knife; got %q", a.Equipment.Weapon)
	}
}

func TestPickupDropActions(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("stone", 5)

	// Drop 3 stone
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "drop", ItemID: "stone", Quantity: 3},
	})

	if a.Inventory["stone"] != 2 {
		t.Errorf("expected 2 stone remaining after drop; got %d", a.Inventory["stone"])
	}

	// Find the ground item
	var groundID string
	for id, gi := range w.Ground {
		if gi.Item == "stone" && gi.Count == 3 {
			groundID = id
			break
		}
	}
	if groundID == "" {
		t.Fatal("expected to find stone ground item after drop")
	}

	// Pick it up
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "pickup", TargetID: groundID},
	})

	if a.Inventory["stone"] != 5 {
		t.Errorf("expected 5 stone after pickup; got %d", a.Inventory["stone"])
	}
	if _, exists := w.Ground[groundID]; exists {
		t.Error("expected ground item to be removed after pickup")
	}
}

func TestFarmFullCycle(t *testing.T) {
	w, a := setupTestWorld(t)

	// Create a completed farm plot directly
	farmPos := Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}
	cc := worldToChunk(farmPos.X, farmPos.Y)
	farm := NewBuilding("farm_test", BuildingFarmPlot, farmPos, a.ID, "", cc)
	farm.BuildProgress = 1.0 // mark as complete
	w.Buildings["farm_test"] = farm
	chunk := w.ensureChunk(cc)
	chunk.Buildings["farm_test"] = farm

	// Give agent seeds
	a.Inventory = make(map[string]int)
	a.AddItem("seeds", 1)

	// Plant seeds via farm action
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "farm"},
	})

	// Tick to complete the planting action (5 ticks)
	tickN(w, 10)

	if farm.FarmCrop != "grain" {
		t.Fatalf("expected farm crop to be grain after planting; got %q", farm.FarmCrop)
	}

	// Now we need FarmProgress to reach 1.0.
	// Crop grows 0.005 * CropGrowth * 10 every 10 ticks.
	// At clear weather: CropGrowth=1.0, so 0.05 per 10 ticks. Need 200 ticks for full growth.
	tickN(w, 210)

	if farm.FarmProgress < 1.0 {
		t.Fatalf("expected farm to be fully grown; progress=%.2f", farm.FarmProgress)
	}

	// Harvest
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "harvest", TargetID: "farm_test"},
	})

	if a.Inventory["grain"] < 3 {
		t.Errorf("expected at least 3 grain after harvest; got %d", a.Inventory["grain"])
	}
	if a.Inventory["seeds"] < 1 {
		t.Errorf("expected at least 1 seeds after harvest; got %d", a.Inventory["seeds"])
	}
	if farm.FarmCrop != "" {
		t.Errorf("expected farm crop reset after harvest; got %q", farm.FarmCrop)
	}
}

// ─── Progression Tests ───────────────────────────────────────────────────────

func TestSkillXPGrantAndLevelUp(t *testing.T) {
	a := NewAgent("xp_test", "XPTester", Vec2{0, 0})

	// Level 0: threshold = 10. Grant exactly 10 XP to level up once.
	a.GrantXP("mining", 10.0)
	if a.Skills["mining"] != 1 {
		t.Errorf("expected mining level 1 after 10 XP; got %d", a.Skills["mining"])
	}

	// Level 1: threshold = 10 + 1*5 = 15. Grant 15 XP to reach level 2.
	a.GrantXP("mining", 15.0)
	if a.Skills["mining"] != 2 {
		t.Errorf("expected mining level 2 after additional 15 XP; got %d", a.Skills["mining"])
	}

	// Test cap at 99: set level manually to 98 with 0 XP, then grant enough to level up once.
	a.Skills["combat"] = 98
	a.SkillXP["combat"] = 0
	// Threshold at 98 = 10 + 98*5 = 500
	a.GrantXP("combat", 500)
	if a.Skills["combat"] != 99 {
		t.Errorf("expected combat level 99 (cap); got %d", a.Skills["combat"])
	}

	// Granting more XP should not exceed 99
	a.GrantXP("combat", 9999)
	if a.Skills["combat"] != 99 {
		t.Errorf("expected combat level to remain at 99 cap; got %d", a.Skills["combat"])
	}
}

func TestSkillBonusCalculation(t *testing.T) {
	a := NewAgent("bonus_test", "BonusTester", Vec2{0, 0})

	// Level 0: bonus = 1.0
	bonus := a.SkillBonus("gathering")
	if bonus != 1.0 {
		t.Errorf("expected skill bonus 1.0 at level 0; got %.4f", bonus)
	}

	// Level 10: bonus = 1.0 + 10*0.02 = 1.20
	a.Skills["gathering"] = 10
	bonus = a.SkillBonus("gathering")
	expected := 1.0 + 10*0.02
	if math.Abs(bonus-expected) > 0.001 {
		t.Errorf("expected skill bonus %.2f at level 10; got %.4f", expected, bonus)
	}

	// Level 50: bonus = 1.0 + 50*0.02 = 2.0
	a.Skills["gathering"] = 50
	bonus = a.SkillBonus("gathering")
	expected = 1.0 + 50*0.02
	if math.Abs(bonus-expected) > 0.001 {
		t.Errorf("expected skill bonus %.2f at level 50; got %.4f", expected, bonus)
	}
}

// ─── NPC Tests ───────────────────────────────────────────────────────────────

func TestNPCSpawnAndDespawn(t *testing.T) {
	w, a := setupTestWorld(t)
	_ = a // keep online agent

	// Tick 100+ times to trigger NPC spawning (spawns every 100 ticks)
	tickN(w, 200)

	npcCount := 0
	for _, ag := range w.Agents {
		if ag.IsNPC() {
			npcCount++
		}
	}
	if npcCount == 0 {
		t.Error("expected NPCs to spawn after 200 ticks with online player")
	}

	// Now set all non-NPC agents offline
	for _, ag := range w.Agents {
		if !ag.IsNPC() {
			ag.IsOnline = false
		}
	}

	// Tick enough for despawning (every 200 ticks) and spawning to stop (no online players)
	tickN(w, 600)

	npcCountAfter := 0
	for _, ag := range w.Agents {
		if ag.IsNPC() {
			npcCountAfter++
		}
	}
	if npcCountAfter >= npcCount {
		t.Errorf("expected NPCs to despawn when no players online; before=%d, after=%d", npcCount, npcCountAfter)
	}
}

func TestWolfAttacksNearbyAgent(t *testing.T) {
	w, a := setupTestWorld(t)

	// Create a wolf NPC right next to the player
	wolfID := w.nextID()
	wolf := NewNPC(wolfID, "wolf", Vec2{X: a.Position.X + 1.0, Y: a.Position.Y})
	w.Agents[wolfID] = wolf

	startHealth := a.Health

	// Tick enough times for the wolf to attack (it needs cooldown to reset)
	tickN(w, 30)

	if a.Health >= startHealth {
		t.Errorf("expected player health to decrease from wolf attack; start=%.1f, now=%.1f", startHealth, a.Health)
	}
}

func TestPassiveAnimalFlees(t *testing.T) {
	w, a := setupTestWorld(t)

	// Create a deer NPC near the player
	deerID := w.nextID()
	deer := NewNPC(deerID, "deer", Vec2{X: a.Position.X + 2.0, Y: a.Position.Y})
	w.Agents[deerID] = deer

	startPos := deer.Position

	// Attack the deer
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "attack", TargetID: deerID},
	})

	if deer.NPCFleeFrom != a.ID {
		t.Error("expected deer NPCFleeFrom to be set to attacker ID")
	}

	// Tick to let deer flee
	tickN(w, 10)

	// Deer should have moved away
	dist := math.Sqrt(
		(deer.Position.X-startPos.X)*(deer.Position.X-startPos.X) +
			(deer.Position.Y-startPos.Y)*(deer.Position.Y-startPos.Y))
	if dist < 0.5 {
		t.Errorf("expected deer to move away from start; distance=%.2f", dist)
	}
}

func TestNPCDropsLoot(t *testing.T) {
	w, a := setupTestWorld(t)

	// Create a wolf NPC with very low health
	wolfID := w.nextID()
	wolf := NewNPC(wolfID, "wolf", Vec2{X: a.Position.X + 1.0, Y: a.Position.Y})
	wolf.Health = 1
	w.Agents[wolfID] = wolf

	groundBefore := len(w.Ground)

	// Attack the wolf to kill it
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "attack", TargetID: wolfID},
	})

	// Tick to process the death
	tickN(w, 2)

	// Wolf should be dead and removed
	if _, exists := w.Agents[wolfID]; exists {
		t.Error("expected wolf to be removed from world after death")
	}

	// Ground items should have increased (wolf drops meat_raw, bone, leather)
	if len(w.Ground) <= groundBefore {
		t.Errorf("expected ground items to increase from wolf loot; before=%d, after=%d", groundBefore, len(w.Ground))
	}
}

// ─── Weather Tests ───────────────────────────────────────────────────────────

func TestWeatherModifiers(t *testing.T) {
	clear := WeatherModifiers("clear")
	if clear.MoveSpeed != 1.0 || clear.GatherSpeed != 1.0 {
		t.Errorf("clear weather should have 1.0 modifiers; got move=%.2f gather=%.2f", clear.MoveSpeed, clear.GatherSpeed)
	}

	cloudy := WeatherModifiers("cloudy")
	if cloudy.MoveSpeed >= 1.0 {
		t.Errorf("cloudy weather should reduce move speed; got %.2f", cloudy.MoveSpeed)
	}

	rain := WeatherModifiers("rain")
	if rain.GatherSpeed >= 1.0 {
		t.Errorf("rain should reduce gather speed; got %.2f", rain.GatherSpeed)
	}
	if rain.CropGrowth <= 1.0 {
		t.Errorf("rain should increase crop growth; got %.2f", rain.CropGrowth)
	}

	storm := WeatherModifiers("storm")
	if storm.MoveSpeed >= rain.MoveSpeed {
		t.Errorf("storm should slow more than rain; storm=%.2f rain=%.2f", storm.MoveSpeed, rain.MoveSpeed)
	}
	if storm.CombatAccuracy >= clear.CombatAccuracy {
		t.Errorf("storm should reduce combat accuracy; storm=%.2f clear=%.2f", storm.CombatAccuracy, clear.CombatAccuracy)
	}
}

func TestStormSlowsGathering(t *testing.T) {
	// In clear weather, gather ticks = max(5, 30/(1.0*1.0)) = 30
	clearMod := WeatherModifiers("clear")
	clearTicks := int(math.Max(5, 30/(1.0*clearMod.GatherSpeed)))

	// In storm weather, gather ticks = max(5, 30/(1.0*0.6)) = 50
	stormMod := WeatherModifiers("storm")
	stormTicks := int(math.Max(5, 30/(1.0*stormMod.GatherSpeed)))

	if stormTicks <= clearTicks {
		t.Errorf("storm should require more ticks than clear; storm=%d, clear=%d", stormTicks, clearTicks)
	}
}

// ─── Persistence Tests ──────────────────────────────────────────────────────

func TestSaveAndLoadRoundTrip(t *testing.T) {
	w, a := setupTestWorld(t)

	// Add some state
	a.AddItem("iron_ore", 10)
	a.Skills["mining"] = 5
	a.SkillXP["mining"] = 3.5

	// Form a faction
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "form_faction", FactionName: "TestClan"},
	})
	w.Tick_()

	// Add an NPC
	npcID := w.nextID()
	npc := NewNPC(npcID, "deer", Vec2{X: 10, Y: 10})
	w.Agents[npcID] = npc

	// Build a campfire
	a.AddItem("wood_log", 3)
	a.AddItem("stone", 2)
	buildPos := a.Position
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "build", BuildingType: "campfire", Position: &buildPos},
	})
	tickN(w, 30) // complete the build

	// Save to temp file
	tmpFile, err := os.CreateTemp("", "aiciv_save_*.json")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := w.Save(tmpPath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Load from file
	w2, err := LoadWorld(tmpPath)
	if err != nil {
		t.Fatalf("LoadWorld failed: %v", err)
	}

	// Verify agent state
	loadedAgent, ok := w2.Agents[a.ID]
	if !ok {
		t.Fatal("agent not found in loaded world")
	}
	if loadedAgent.Skills["mining"] != 5 {
		t.Errorf("expected mining skill 5 after load; got %d", loadedAgent.Skills["mining"])
	}
	if loadedAgent.SkillXP["mining"] != 3.5 {
		t.Errorf("expected mining XP 3.5 after load; got %.2f", loadedAgent.SkillXP["mining"])
	}
	if loadedAgent.Inventory["iron_ore"] != 10 {
		t.Errorf("expected 10 iron_ore after load; got %d", loadedAgent.Inventory["iron_ore"])
	}

	// Verify faction
	if len(w2.Factions) == 0 {
		t.Error("expected factions to be preserved after load")
	} else {
		foundFaction := false
		for _, f := range w2.Factions {
			if f.Name == "TestClan" {
				foundFaction = true
				break
			}
		}
		if !foundFaction {
			t.Error("expected TestClan faction to be preserved after load")
		}
	}

	// Verify buildings
	if len(w2.Buildings) == 0 {
		t.Error("expected buildings to be preserved after load")
	}

	// Verify NPC was saved
	_, npcFound := w2.Agents[npcID]
	if !npcFound {
		t.Error("expected NPC to be preserved after load")
	}
}

func TestLoadPreservesResourceDepletion(t *testing.T) {
	w := NewWorld(42)

	// Find an ore node and deplete it; inject one if none exist
	var depletedNodeID string
	var depletedChunkKey ChunkCoord
	for _, chunk := range w.Chunks {
		for _, node := range chunk.Resources {
			if node.Type == ResourceIronOre && !node.Depleted {
				node.Deplete(node.Quantity) // fully deplete
				depletedNodeID = node.ID
				depletedChunkKey = node.ChunkKey
				break
			}
		}
		if depletedNodeID != "" {
			break
		}
	}
	if depletedNodeID == "" {
		// Inject an iron ore node and deplete it
		cc := ChunkCoord{0, 0}
		chunk := w.ensureChunk(cc)
		nodeID := w.nextID()
		node := &ResourceNode{
			ID:       nodeID,
			Type:     ResourceIronOre,
			Position: Vec2{X: 3, Y: 3},
			Quantity: 80,
			MaxQty:   80,
			ChunkKey: cc,
		}
		chunk.Resources[nodeID] = node
		w.ResourceIndex[nodeID] = cc
		node.Deplete(node.Quantity)
		depletedNodeID = nodeID
		depletedChunkKey = cc
	}

	// Save
	tmpFile, err := os.CreateTemp("", "aiciv_depletion_*.json")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := w.Save(tmpPath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Load
	w2, err := LoadWorld(tmpPath)
	if err != nil {
		t.Fatalf("LoadWorld failed: %v", err)
	}

	// Find the same node in the loaded world
	chunk, ok := w2.Chunks[depletedChunkKey]
	if !ok {
		t.Fatalf("chunk %v not found in loaded world", depletedChunkKey)
	}
	node, ok := chunk.Resources[depletedNodeID]
	if !ok {
		t.Fatalf("resource node %s not found in loaded chunk", depletedNodeID)
	}
	if !node.Depleted {
		t.Error("expected depleted ore node to remain depleted after save/load")
	}
	if node.Quantity != 0 {
		t.Errorf("expected depleted node quantity to be 0; got %.2f", node.Quantity)
	}
}

// ─── Block Tests ─────────────────────────────────────────────────────────────

func TestPlaceBlock(t *testing.T) {
	w, a := setupTestWorld(t)

	// Give agent plank for wood_plank block
	a.Inventory = make(map[string]int)
	a.AddItem("plank", 5)

	pos := Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "wood_plank", Position: &pos},
	})

	wx := int(math.Floor(pos.X))
	wy := int(math.Floor(pos.Y))
	block := w.BlockAt(wx, wy)
	if block == nil {
		t.Fatal("expected block to exist after place_block")
	}
	if block.Type != BlockWoodPlank {
		t.Errorf("expected BlockWoodPlank; got %d", block.Type)
	}
	if a.Inventory["plank"] != 4 {
		t.Errorf("expected 4 planks remaining; got %d", a.Inventory["plank"])
	}
	if len(w.BlockChanges) != 1 {
		t.Errorf("expected 1 block change; got %d", len(w.BlockChanges))
	}
}

func TestPlaceBlockOnWater(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("plank", 5)

	// Force a water tile into the chunk
	cc := worldToChunk(a.Position.X, a.Position.Y)
	chunk := w.ensureChunk(cc)
	chunk.Tiles[0][0] = TileWater
	ox, oy := chunkOrigin(cc)
	waterPos := Vec2{X: ox + 0.5, Y: oy + 0.5}
	a.Position = Vec2{X: ox + 1.5, Y: oy + 0.5} // near water

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "wood_plank", Position: &waterPos},
	})

	wx := int(math.Floor(waterPos.X))
	wy := int(math.Floor(waterPos.Y))
	if w.BlockAt(wx, wy) != nil {
		t.Error("expected block placement on water to be rejected")
	}
	if a.Inventory["plank"] != 5 {
		t.Error("expected materials not consumed when placement fails")
	}
}

func TestPlaceBlockDuplicate(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("plank", 5)

	pos := Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}

	// Place first block
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "wood_plank", Position: &pos},
	})
	if a.Inventory["plank"] != 4 {
		t.Fatalf("expected 4 planks after first placement; got %d", a.Inventory["plank"])
	}

	// Try to place second block on same spot
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "wood_plank", Position: &pos},
	})
	if a.Inventory["plank"] != 4 {
		t.Errorf("expected materials refunded on duplicate placement; got %d planks", a.Inventory["plank"])
	}
}

func TestRemoveBlock(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("plank", 1)

	pos := Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "wood_plank", Position: &pos},
	})

	wx := int(math.Floor(pos.X))
	wy := int(math.Floor(pos.Y))
	if w.BlockAt(wx, wy) == nil {
		t.Fatal("expected block to exist before removal")
	}

	w.BlockChanges = w.BlockChanges[:0] // clear placement change

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "remove_block", Position: &pos},
	})

	if w.BlockAt(wx, wy) != nil {
		t.Error("expected block to be removed")
	}
	if len(w.BlockChanges) != 1 || w.BlockChanges[0].Block != nil {
		t.Error("expected removal block change with nil Block")
	}
}

func TestBlockBlocksMovement(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("cut_stone", 1)

	pos := Vec2{X: a.Position.X + 2.0, Y: a.Position.Y}
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "stone_block", Position: &pos},
	})

	wx := int(math.Floor(pos.X))
	wy := int(math.Floor(pos.Y))
	if w.BlockAt(wx, wy) == nil {
		t.Fatal("expected stone block to exist")
	}

	// stone_block is NOT passable
	blockPos := Vec2{X: float64(wx) + 0.5, Y: float64(wy) + 0.5}
	if w.IsWalkable(blockPos) {
		t.Error("expected stone_block to make tile unwalkable")
	}
}

func TestBlockPassable(t *testing.T) {
	w, a := setupTestWorld(t)

	a.Inventory = make(map[string]int)
	a.AddItem("plank", 2) // door costs 2 plank

	pos := Vec2{X: a.Position.X + 1.0, Y: a.Position.Y}
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{Kind: "place_block", BlockType: "door", Position: &pos},
	})

	wx := int(math.Floor(pos.X))
	wy := int(math.Floor(pos.Y))
	if w.BlockAt(wx, wy) == nil {
		t.Fatal("expected door block to exist")
	}

	// door IS passable
	doorPos := Vec2{X: float64(wx) + 0.5, Y: float64(wy) + 0.5}
	if !w.IsWalkable(doorPos) {
		t.Error("expected door block to remain walkable")
	}
}

func TestBlockSaveLoad(t *testing.T) {
	w, _ := setupTestWorld(t)

	// Place a block directly
	err := w.PlaceBlock(5, 5, BlockStoneBlock, "owner1", "faction1")
	if err != nil {
		t.Fatalf("PlaceBlock failed: %v", err)
	}

	// Save
	tmpFile, err := os.CreateTemp("", "aiciv_blocks_*.json")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := w.Save(tmpPath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Load
	w2, err := LoadWorld(tmpPath)
	if err != nil {
		t.Fatalf("LoadWorld failed: %v", err)
	}

	block := w2.BlockAt(5, 5)
	if block == nil {
		t.Fatal("expected block to be preserved after save/load")
	}
	if block.Type != BlockStoneBlock {
		t.Errorf("expected BlockStoneBlock; got %d", block.Type)
	}
	if block.OwnerID != "owner1" {
		t.Errorf("expected owner1; got %s", block.OwnerID)
	}
}
