package game

import (
	"os"
	"testing"
)

func TestComputeItemValues(t *testing.T) {
	values := ComputeItemValues()

	// Raw materials should have base values
	tests := []struct {
		item string
		min  float64
		max  float64
	}{
		{"fiber", 1, 1},
		{"wood_log", 2, 2},
		{"stone", 2, 2},
		{"iron_ore", 4, 4},
		{"gold_ore", 6, 6},
		// Processed: rope = 3×fiber(1) = 3
		{"rope", 2.5, 3.5},
		// stick = 1×wood_log(2) = 2, /4 output = 0.5
		{"stick", 0.3, 0.7},
		// stone_axe = 3×stone(2) + 2×stick(0.5) + 1×rope(3) = 10
		{"stone_axe", 8, 12},
	}

	for _, tt := range tests {
		v, ok := values[tt.item]
		if !ok {
			t.Errorf("item %q not in values map", tt.item)
			continue
		}
		if v < tt.min || v > tt.max {
			t.Errorf("value(%q) = %.2f, want [%.1f, %.1f]", tt.item, v, tt.min, tt.max)
		}
	}
}

func TestSanitizeToSnakeCase(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Obsidian Blade", "obsidian_blade"},
		{"  Fire Stew  ", "fire_stew"},
		{"iron--sword++", "iron_sword"},
		{"MEGA WEAPON", "mega_weapon"},
	}
	for _, tt := range tests {
		got := sanitizeToSnakeCase(tt.input)
		if got != tt.want {
			t.Errorf("sanitizeToSnakeCase(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestValidateInvention_ValidWeapon(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:         "Obsidian Blade",
		Category:     "weapon",
		Inputs:       map[string]int{"obsidian": 3, "stick": 2},
		Description:  "A sharp blade made of volcanic glass",
		AttackDamage: 15,
		AttackSpeed:  1.0,
	}

	item, recipe, err := ValidateInvention(p, values)
	if err != nil {
		t.Fatalf("expected valid, got error: %v", err)
	}
	if item.ID != "obsidian_blade" {
		t.Errorf("item.ID = %q, want %q", item.ID, "obsidian_blade")
	}
	if item.AttackDamage != 15 {
		t.Errorf("item.AttackDamage = %.1f, want 15", item.AttackDamage)
	}
	if item.Category != ItemCategoryWeapon {
		t.Errorf("item.Category = %v, want weapon", item.Category)
	}
	if recipe.Output != "obsidian_blade" {
		t.Errorf("recipe.Output = %q, want %q", recipe.Output, "obsidian_blade")
	}
	if len(recipe.Inputs) != 2 {
		t.Errorf("recipe should have 2 inputs, got %d", len(recipe.Inputs))
	}
}

func TestValidateInvention_Overpowered(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:         "God Sword",
		Category:     "weapon",
		Inputs:       map[string]int{"stick": 1},
		AttackDamage: 30,
		AttackSpeed:  1.5,
	}

	_, _, err := ValidateInvention(p, values)
	if err == nil {
		t.Fatal("expected overpowered weapon to be rejected")
	}
}

func TestValidateInvention_InvalidInputs(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:         "Mystery Item",
		Category:     "misc",
		Inputs:       map[string]int{"unobtanium": 5},
	}

	_, _, err := ValidateInvention(p, values)
	if err == nil {
		t.Fatal("expected unknown input to be rejected")
	}
}

func TestValidateInvention_DuplicateName(t *testing.T) {
	values := ComputeItemValues()
	// "stone" already exists
	p := InventionProposal{
		Name:     "Stone",
		Category: "misc",
		Inputs:   map[string]int{"flint": 1},
	}

	_, _, err := ValidateInvention(p, values)
	if err == nil {
		t.Fatal("expected duplicate name to be rejected")
	}
}

func TestValidateInvention_CategoryMismatch(t *testing.T) {
	values := ComputeItemValues()
	// Weapon with defense stat should be rejected
	p := InventionProposal{
		Name:         "Shield Sword",
		Category:     "weapon",
		Inputs:       map[string]int{"iron_ingot": 5},
		AttackDamage: 10,
		Defense:      5,
	}

	_, _, err := ValidateInvention(p, values)
	if err == nil {
		t.Fatal("expected weapon with defense to be rejected")
	}
}

func TestValidateInvention_ValidFood(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:          "Trail Mix",
		Category:      "food",
		Inputs:        map[string]int{"berries": 3, "mushroom": 2},
		HungerRestore: 15,
		ThirstRestore: 5,
	}

	item, _, err := ValidateInvention(p, values)
	if err != nil {
		t.Fatalf("expected valid food, got error: %v", err)
	}
	if item.HungerRestore != 15 {
		t.Errorf("item.HungerRestore = %.1f, want 15", item.HungerRestore)
	}
	if item.Category != ItemCategoryFood {
		t.Errorf("item.Category = %v, want food", item.Category)
	}
}

func TestValidateInvention_ValidArmor(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:      "Obsidian Helm",
		Category:  "armor",
		Inputs:    map[string]int{"obsidian": 3, "leather": 2},
		Defense:   10,
		EquipSlot: "helm",
	}

	item, _, err := ValidateInvention(p, values)
	if err != nil {
		t.Fatalf("expected valid armor, got error: %v", err)
	}
	if item.Defense != 10 {
		t.Errorf("item.Defense = %.1f, want 10", item.Defense)
	}
}

func TestValidateInvention_ArmorMissingSlot(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:     "Mystery Armor",
		Category: "armor",
		Inputs:   map[string]int{"iron_ingot": 5},
		Defense:  8,
		// Missing EquipSlot
	}

	_, _, err := ValidateInvention(p, values)
	if err == nil {
		t.Fatal("expected armor without equip_slot to be rejected")
	}
}

func TestValidateInvention_ValidTool(t *testing.T) {
	values := ComputeItemValues()
	p := InventionProposal{
		Name:           "Obsidian Pickaxe",
		Category:       "tool",
		Inputs:         map[string]int{"obsidian": 4, "stick": 2},
		ToolEfficiency: 3.0,
		ToolType:       "pickaxe",
	}

	item, _, err := ValidateInvention(p, values)
	if err != nil {
		t.Fatalf("expected valid tool, got error: %v", err)
	}
	if item.ToolEfficiency != 3.0 {
		t.Errorf("item.ToolEfficiency = %.1f, want 3.0", item.ToolEfficiency)
	}
	if item.ToolType != "pickaxe" {
		t.Errorf("item.ToolType = %q, want %q", item.ToolType, "pickaxe")
	}
}

// ─── Integration tests ──────────────────────────────────────────────────────

func TestInventAction_FullCycle(t *testing.T) {
	w, a := setupTestWorld(t)

	// Give agent materials
	a.AddItem("obsidian", 5)
	a.AddItem("stick", 3)

	// Submit invention action
	proposal := &InventionProposal{
		Name:         "Obsidian Spear",
		Category:     "weapon",
		Inputs:       map[string]int{"obsidian": 3, "stick": 2},
		AttackDamage: 14,
		AttackSpeed:  1.0,
	}

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{
			Kind:      "invent",
			Invention: proposal,
		},
	})

	// Agent should be inventing
	if a.State != StateInventing {
		t.Errorf("agent state = %q, want %q", a.State, StateInventing)
	}
	if a.Pending == nil || a.Pending.Kind != "invent" {
		t.Fatal("expected pending invent action")
	}

	// Materials should be consumed
	if a.Inventory["obsidian"] != 2 { // 5 - 3
		t.Errorf("obsidian = %d, want 2", a.Inventory["obsidian"])
	}
	if a.Inventory["stick"] != 1 { // 3 - 2
		t.Errorf("stick = %d, want 1", a.Inventory["stick"])
	}

	// Tick until complete
	for a.Pending != nil {
		w.Tick_()
	}

	// Item should be in inventory
	if a.Inventory["obsidian_spear"] < 1 {
		t.Errorf("agent should have obsidian_spear, inventory: %v", a.Inventory)
	}

	// ItemDef should be in global Items map
	if _, ok := Items["obsidian_spear"]; !ok {
		t.Error("obsidian_spear not found in global Items map")
	}

	// Recipe should be in global Recipes map
	if _, ok := Recipes["obsidian_spear"]; !ok {
		t.Error("obsidian_spear not found in global Recipes map")
	}

	// Should be in world's invented maps
	if _, ok := w.InventedItems["obsidian_spear"]; !ok {
		t.Error("obsidian_spear not found in InventedItems")
	}

	// Agent should know the recipe
	found := false
	for _, r := range a.Memory.KnownRecipes {
		if r == "obsidian_spear" {
			found = true
			break
		}
	}
	if !found {
		t.Error("agent should know obsidian_spear recipe")
	}

	// Clean up: remove from global maps so we don't pollute other tests
	delete(Items, "obsidian_spear")
	delete(Recipes, "obsidian_spear")
}

func TestInventedItemCanBeCrafted(t *testing.T) {
	w, a := setupTestWorld(t)

	// First, invent something
	a.AddItem("obsidian", 5)
	a.AddItem("stick", 5)

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{
			Kind: "invent",
			Invention: &InventionProposal{
				Name:         "Obsidian Dagger",
				Category:     "weapon",
				Inputs:       map[string]int{"obsidian": 2, "stick": 1},
				AttackDamage: 10,
			},
		},
	})

	// Complete the invention
	for a.Pending != nil {
		w.Tick_()
	}

	// Now a second agent should be able to craft it
	b := w.AddAgent("TestAgent2")
	b.IsOnline = true
	b.AddItem("obsidian", 2)
	b.AddItem("stick", 1)

	w.ProcessAction(b.ID, ActionRequest{
		Action: ActionBody{
			Kind:   "craft",
			Recipe: "obsidian_dagger",
		},
	})

	if b.Pending == nil || b.Pending.Kind != "craft" {
		t.Fatal("second agent should be crafting the invented recipe")
	}

	// Complete crafting
	for b.Pending != nil {
		w.Tick_()
	}

	if b.Inventory["obsidian_dagger"] < 1 {
		t.Errorf("agent2 should have obsidian_dagger, inventory: %v", b.Inventory)
	}

	// Clean up
	delete(Items, "obsidian_dagger")
	delete(Recipes, "obsidian_dagger")
}

func TestInventionPersistence(t *testing.T) {
	w, a := setupTestWorld(t)

	// Invent something
	a.AddItem("iron_ingot", 5)
	a.AddItem("stick", 3)

	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{
			Kind: "invent",
			Invention: &InventionProposal{
				Name:         "Iron Lance",
				Category:     "weapon",
				Inputs:       map[string]int{"iron_ingot": 3, "stick": 2},
				AttackDamage: 18,
			},
		},
	})

	for a.Pending != nil {
		w.Tick_()
	}

	// Save
	tmpFile := t.TempDir() + "/test_save.json"
	if err := w.Save(tmpFile); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	// Clean up global maps before loading
	delete(Items, "iron_lance")
	delete(Recipes, "iron_lance")

	// Load
	w2, err := LoadWorld(tmpFile)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}

	// Invented items should be restored
	if _, ok := w2.InventedItems["iron_lance"]; !ok {
		t.Error("iron_lance not in loaded world's InventedItems")
	}
	if _, ok := Items["iron_lance"]; !ok {
		t.Error("iron_lance not in global Items after load")
	}
	if _, ok := Recipes["iron_lance"]; !ok {
		t.Error("iron_lance not in global Recipes after load")
	}

	// Clean up
	delete(Items, "iron_lance")
	delete(Recipes, "iron_lance")
	os.Remove(tmpFile)
}

func TestInventAction_RejectedOverbudget(t *testing.T) {
	w, a := setupTestWorld(t)
	a.AddItem("stick", 2)

	// Try to invent a super weapon with cheap inputs
	w.ProcessAction(a.ID, ActionRequest{
		Action: ActionBody{
			Kind: "invent",
			Invention: &InventionProposal{
				Name:         "Mega Sword",
				Category:     "weapon",
				Inputs:       map[string]int{"stick": 1},
				AttackDamage: 30,
				AttackSpeed:  1.5,
			},
		},
	})

	// Should NOT have a pending action (rejected immediately)
	if a.Pending != nil {
		t.Error("overpowered invention should be rejected, not pending")
	}
}
