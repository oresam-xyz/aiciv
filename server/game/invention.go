package game

import (
	"fmt"
	"regexp"
	"strings"
)

// ─── Invention proposal (parsed from agent action) ───────────────────────────

type InventionProposal struct {
	Name            string         `json:"name"`
	Category        string         `json:"category"` // weapon, armor, tool, food, misc
	Inputs          map[string]int `json:"inputs"`
	Description     string         `json:"description"`
	AttackDamage    float64        `json:"attack_damage,omitempty"`
	AttackSpeed     float64        `json:"attack_speed,omitempty"`
	Defense         float64        `json:"defense,omitempty"`
	HungerRestore   float64        `json:"hunger_restore,omitempty"`
	ThirstRestore   float64        `json:"thirst_restore,omitempty"`
	ToolEfficiency  float64        `json:"tool_efficiency,omitempty"`
	ToolType        string         `json:"tool_type,omitempty"`
	EquipSlot       string         `json:"equip_slot,omitempty"`
	RequiresBuilding string        `json:"requires_building,omitempty"`
}

// ─── Base item values (hand-gathered raw materials) ──────────────────────────

var baseItemValues = map[string]float64{
	"fiber": 1, "berries": 1, "mushroom": 1, "seeds": 1, "grain": 1,
	"wood_log": 2, "stone": 2, "clay": 2, "flint": 2, "bone": 2, "feather": 2,
	"meat_raw": 2, "fish_raw": 2,
	"iron_ore": 4, "copper_ore": 4, "tin_ore": 4, "coal": 4,
	"gold_ore": 6, "obsidian": 6,
	"water_flask": 3,
}

// ─── Stat cost constants ─────────────────────────────────────────────────────

const (
	costPerDamage2       = 1.0  // 1 value per 2 damage
	costPerSpeed01       = 5.0  // 5 value per 0.1 attack speed above base 1.0
	costPerDefense15     = 1.0  // 1 value per 1.5 defense
	costPerHunger5       = 1.0  // 1 value per 5 hunger
	costPerThirst5       = 1.0  // 1 value per 5 thirst
	costPerToolEff05     = 3.0  // 3 value per 0.5 tool efficiency above 1.0
	inventionBudgetRatio = 0.8  // 80% of input value available for stats
	inventionTicksMin    = 30
	inventionTicksPerVal = 5
	inventionOverhead    = 1.5  // 50% extra ticks for inventing vs crafting

	// Hard caps
	maxAttackDamage    = 30.0
	maxAttackSpeed     = 1.8
	minAttackSpeed     = 0.5
	maxDefense         = 18.0
	maxToolEfficiency   = 4.0
	maxHungerRestore   = 50.0
	maxThirstRestore   = 50.0
)

// ─── Value computation ───────────────────────────────────────────────────────

// ComputeItemValues calculates a numeric value for every known item based on
// raw material base values and recipe input costs.
func ComputeItemValues() map[string]float64 {
	values := make(map[string]float64)

	// Seed with base values for raw materials
	for id, v := range baseItemValues {
		values[id] = v
	}

	// Iteratively resolve recipe-derived values until stable.
	// Most items resolve in 2-3 passes (raw → processed → advanced).
	changed := true
	for i := 0; i < 20 && changed; i++ {
		changed = false
		for _, recipe := range Recipes {
			if _, have := values[recipe.Output]; have {
				continue
			}
			total := 0.0
			allResolved := true
			for input, count := range recipe.Inputs {
				v, ok := values[input]
				if !ok {
					allResolved = false
					break
				}
				total += v * float64(count)
			}
			if allResolved {
				// Value per unit of output
				values[recipe.Output] = total / float64(recipe.OutputCount)
				changed = true
			}
		}
	}

	// Any items still without a value (shouldn't happen with correct data)
	// get a default of 1.
	for id := range Items {
		if _, ok := values[id]; !ok {
			values[id] = 1
		}
	}

	return values
}

// ─── Validation ──────────────────────────────────────────────────────────────

var nonAlphaNum = regexp.MustCompile(`[^a-z0-9]+`)

func sanitizeToSnakeCase(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonAlphaNum.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_")
	return s
}

// ValidateInvention checks an invention proposal against balance rules.
// Returns the generated ItemDef and Recipe on success, or an error.
func ValidateInvention(p InventionProposal, values map[string]float64) (ItemDef, Recipe, error) {
	// --- Name / ID ---
	if p.Name == "" {
		return ItemDef{}, Recipe{}, fmt.Errorf("invention must have a name")
	}
	itemID := sanitizeToSnakeCase(p.Name)
	if len(itemID) < 2 || len(itemID) > 40 {
		return ItemDef{}, Recipe{}, fmt.Errorf("item name must be 2-40 characters after sanitizing (got %q)", itemID)
	}
	if _, exists := Items[itemID]; exists {
		return ItemDef{}, Recipe{}, fmt.Errorf("item %q already exists", itemID)
	}

	// --- Category ---
	validCats := map[string]ItemCategory{
		"weapon": ItemCategoryWeapon,
		"armor":  ItemCategoryArmor,
		"tool":   ItemCategoryTool,
		"food":   ItemCategoryFood,
		"misc":   ItemCategoryMisc,
	}
	cat, ok := validCats[p.Category]
	if !ok {
		return ItemDef{}, Recipe{}, fmt.Errorf("invalid category %q (must be weapon/armor/tool/food/misc)", p.Category)
	}

	// --- Inputs ---
	if len(p.Inputs) == 0 {
		return ItemDef{}, Recipe{}, fmt.Errorf("invention must have at least one input")
	}
	totalValue := 0.0
	totalWeight := 0.0
	for inputID, count := range p.Inputs {
		if count <= 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("input %q must have count > 0", inputID)
		}
		v, ok := values[inputID]
		if !ok {
			return ItemDef{}, Recipe{}, fmt.Errorf("unknown input item %q", inputID)
		}
		totalValue += v * float64(count)
		if def, ok := Items[inputID]; ok {
			totalWeight += def.Weight * float64(count)
		}
	}

	// --- Budget ---
	budget := totalValue * inventionBudgetRatio

	// --- Category-specific validation ---
	switch p.Category {
	case "weapon":
		if p.AttackDamage <= 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("weapon must have attack_damage > 0")
		}
		if p.Defense > 0 || p.HungerRestore > 0 || p.ThirstRestore > 0 || p.ToolEfficiency > 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("weapon cannot have defense/hunger/thirst/tool stats")
		}
	case "armor":
		if p.Defense <= 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("armor must have defense > 0")
		}
		validSlots := map[string]bool{"helm": true, "chest": true, "legs": true}
		if !validSlots[p.EquipSlot] {
			return ItemDef{}, Recipe{}, fmt.Errorf("armor must have equip_slot (helm/chest/legs), got %q", p.EquipSlot)
		}
		if p.AttackDamage > 0 || p.HungerRestore > 0 || p.ThirstRestore > 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("armor cannot have attack/hunger/thirst stats")
		}
	case "tool":
		if p.ToolEfficiency <= 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("tool must have tool_efficiency > 0")
		}
		validTools := map[string]bool{"axe": true, "pickaxe": true, "shovel": true, "fishing_rod": true}
		if !validTools[p.ToolType] {
			return ItemDef{}, Recipe{}, fmt.Errorf("tool must have tool_type (axe/pickaxe/shovel/fishing_rod), got %q", p.ToolType)
		}
		if p.AttackDamage > 0 || p.Defense > 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("tool cannot have attack/defense stats")
		}
	case "food":
		if p.HungerRestore <= 0 && p.ThirstRestore <= 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("food must have hunger_restore or thirst_restore > 0")
		}
		if p.AttackDamage > 0 || p.Defense > 0 || p.ToolEfficiency > 0 {
			return ItemDef{}, Recipe{}, fmt.Errorf("food cannot have attack/defense/tool stats")
		}
	}

	// --- Hard caps ---
	if p.AttackDamage > maxAttackDamage {
		return ItemDef{}, Recipe{}, fmt.Errorf("attack_damage %.1f exceeds max %.1f", p.AttackDamage, maxAttackDamage)
	}
	if p.AttackSpeed > maxAttackSpeed {
		return ItemDef{}, Recipe{}, fmt.Errorf("attack_speed %.1f exceeds max %.1f", p.AttackSpeed, maxAttackSpeed)
	}
	if p.AttackSpeed != 0 && p.AttackSpeed < minAttackSpeed {
		return ItemDef{}, Recipe{}, fmt.Errorf("attack_speed %.1f below min %.1f", p.AttackSpeed, minAttackSpeed)
	}
	if p.Defense > maxDefense {
		return ItemDef{}, Recipe{}, fmt.Errorf("defense %.1f exceeds max %.1f", p.Defense, maxDefense)
	}
	if p.ToolEfficiency > maxToolEfficiency {
		return ItemDef{}, Recipe{}, fmt.Errorf("tool_efficiency %.1f exceeds max %.1f", p.ToolEfficiency, maxToolEfficiency)
	}
	if p.HungerRestore > maxHungerRestore {
		return ItemDef{}, Recipe{}, fmt.Errorf("hunger_restore %.1f exceeds max %.1f", p.HungerRestore, maxHungerRestore)
	}
	if p.ThirstRestore > maxThirstRestore {
		return ItemDef{}, Recipe{}, fmt.Errorf("thirst_restore %.1f exceeds max %.1f", p.ThirstRestore, maxThirstRestore)
	}

	// --- Stat cost calculation ---
	statCost := 0.0
	if p.AttackDamage > 0 {
		statCost += (p.AttackDamage / 2.0) * costPerDamage2
	}
	// Attack speed above the default 1.0 costs extra; below 1.0 is a penalty (free)
	baseSpeed := 1.0
	if p.AttackSpeed > baseSpeed {
		statCost += ((p.AttackSpeed - baseSpeed) / 0.1) * costPerSpeed01
	}
	if p.Defense > 0 {
		statCost += (p.Defense / 1.5) * costPerDefense15
	}
	if p.HungerRestore > 0 {
		statCost += (p.HungerRestore / 5.0) * costPerHunger5
	}
	if p.ThirstRestore > 0 {
		statCost += (p.ThirstRestore / 5.0) * costPerThirst5
	}
	if p.ToolEfficiency > 1.0 {
		statCost += ((p.ToolEfficiency - 1.0) / 0.5) * costPerToolEff05
	}

	if statCost > budget {
		return ItemDef{}, Recipe{}, fmt.Errorf("stats cost %.1f exceeds budget %.1f (input value %.1f * %.0f%%)", statCost, budget, totalValue, inventionBudgetRatio*100)
	}

	// --- RequiresBuilding validation ---
	validBuildings := map[string]bool{"": true, "crafting": true, "forging": true, "smelting": true, "cooking": true}
	if !validBuildings[p.RequiresBuilding] {
		return ItemDef{}, Recipe{}, fmt.Errorf("invalid requires_building %q", p.RequiresBuilding)
	}

	// --- Build ItemDef ---
	stackSize := 1
	switch cat {
	case ItemCategoryFood:
		stackSize = 10
	case ItemCategoryMisc:
		stackSize = 20
	}

	weight := totalWeight * 0.3 // invented item weighs ~30% of inputs
	if weight < 0.1 {
		weight = 0.1
	}

	attackSpeed := p.AttackSpeed
	if p.Category == "weapon" && attackSpeed == 0 {
		attackSpeed = 1.0 // default
	}

	item := ItemDef{
		ID:             itemID,
		Name:           p.Name,
		Category:       cat,
		Weight:         weight,
		StackSize:      stackSize,
		HungerRestore:  p.HungerRestore,
		ThirstRestore:  p.ThirstRestore,
		AttackDamage:   p.AttackDamage,
		AttackSpeed:    attackSpeed,
		Defense:        p.Defense,
		ToolEfficiency: p.ToolEfficiency,
		ToolType:       p.ToolType,
	}

	// --- Build Recipe ---
	workTicks := int(totalValue * inventionTicksPerVal)
	if workTicks < inventionTicksMin {
		workTicks = inventionTicksMin
	}

	recipe := Recipe{
		ID:                   itemID,
		Inputs:               p.Inputs,
		Output:               itemID,
		OutputCount:          1,
		RequiresBuildingType: p.RequiresBuilding,
		WorkTicks:            workTicks,
	}

	return item, recipe, nil
}

// InventionWorkTicks returns the ticks for the initial invention action
// (includes the overhead multiplier).
func InventionWorkTicks(recipe Recipe) int {
	return int(float64(recipe.WorkTicks) * inventionOverhead)
}
