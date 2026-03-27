package game

// Recipe defines what's needed and what's produced
type Recipe struct {
	ID          string
	Inputs      map[string]int
	Output      string
	OutputCount int
	RequiresBuildingType string // "smelting", "forging", "bloomery", "crafting", "cooking", ""
	WorkTicks   int
}

var Recipes = map[string]Recipe{
	// Basic hand-crafting (no building required)
	"stick":           {ID: "stick", Inputs: map[string]int{"wood_log": 1}, Output: "stick", OutputCount: 4, WorkTicks: 5},
	"plank":           {ID: "plank", Inputs: map[string]int{"wood_log": 1}, Output: "plank", OutputCount: 2, WorkTicks: 10},
	"rope":            {ID: "rope", Inputs: map[string]int{"fiber": 3}, Output: "rope", OutputCount: 1, WorkTicks: 15},
	"flint_knife":     {ID: "flint_knife", Inputs: map[string]int{"flint": 2, "stick": 1}, Output: "flint_knife", OutputCount: 1, WorkTicks: 20},
	"stone_axe":       {ID: "stone_axe", Inputs: map[string]int{"stone": 3, "stick": 2, "rope": 1}, Output: "stone_axe", OutputCount: 1, WorkTicks: 30},
	"stone_pickaxe":   {ID: "stone_pickaxe", Inputs: map[string]int{"stone": 4, "stick": 2, "rope": 1}, Output: "stone_pickaxe", OutputCount: 1, WorkTicks: 30},
	"stone_sword":     {ID: "stone_sword", Inputs: map[string]int{"stone": 4, "stick": 2}, Output: "stone_sword", OutputCount: 1, WorkTicks: 40},
	"torch":           {ID: "torch", Inputs: map[string]int{"stick": 1, "fiber": 1}, Output: "torch", OutputCount: 2, WorkTicks: 5},
	"water_flask":     {ID: "water_flask", Inputs: map[string]int{"clay": 3}, Output: "water_flask", OutputCount: 1, WorkTicks: 20},
	"arrow":           {ID: "arrow", Inputs: map[string]int{"stick": 1, "flint": 1, "feather": 1}, Output: "arrow", OutputCount: 4, WorkTicks: 15},

	// Requires crafting table
	"bow":             {ID: "bow", Inputs: map[string]int{"plank": 3, "rope": 2}, Output: "bow", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 50},
	"shovel":          {ID: "shovel", Inputs: map[string]int{"plank": 2, "iron_ingot": 1}, Output: "shovel", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 40},
	"fishing_rod":     {ID: "fishing_rod", Inputs: map[string]int{"stick": 3, "rope": 2}, Output: "fishing_rod", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 30},
	"cloth":           {ID: "cloth", Inputs: map[string]int{"fiber": 5}, Output: "cloth", OutputCount: 2, RequiresBuildingType: "crafting", WorkTicks: 20},
	"leather":         {ID: "leather", Inputs: map[string]int{"meat_raw": 2}, Output: "leather", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 30},
	"brick":           {ID: "brick", Inputs: map[string]int{"clay": 3}, Output: "brick", OutputCount: 2, RequiresBuildingType: "crafting", WorkTicks: 25},
	"cut_stone":       {ID: "cut_stone", Inputs: map[string]int{"stone": 3}, Output: "cut_stone", OutputCount: 2, RequiresBuildingType: "crafting", WorkTicks: 25},
	"leather_helm":    {ID: "leather_helm", Inputs: map[string]int{"leather": 3}, Output: "leather_helm", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 50},
	"leather_chest":   {ID: "leather_chest", Inputs: map[string]int{"leather": 6}, Output: "leather_chest", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 70},
	"leather_legs":    {ID: "leather_legs", Inputs: map[string]int{"leather": 5}, Output: "leather_legs", OutputCount: 1, RequiresBuildingType: "crafting", WorkTicks: 60},

	// Requires cooking (campfire)
	"fish_cooked":     {ID: "fish_cooked", Inputs: map[string]int{"fish_raw": 1}, Output: "fish_cooked", OutputCount: 1, RequiresBuildingType: "cooking", WorkTicks: 20},
	"meat_cooked":     {ID: "meat_cooked", Inputs: map[string]int{"meat_raw": 1}, Output: "meat_cooked", OutputCount: 1, RequiresBuildingType: "cooking", WorkTicks: 25},
	"bread":           {ID: "bread", Inputs: map[string]int{"grain": 3}, Output: "bread", OutputCount: 1, RequiresBuildingType: "cooking", WorkTicks: 30},
	"charcoal":        {ID: "charcoal", Inputs: map[string]int{"wood_log": 2}, Output: "charcoal", OutputCount: 3, RequiresBuildingType: "cooking", WorkTicks: 40},

	// Requires smelting (furnace)
	"iron_ingot":      {ID: "iron_ingot", Inputs: map[string]int{"iron_ore": 2, "coal": 1}, Output: "iron_ingot", OutputCount: 1, RequiresBuildingType: "smelting", WorkTicks: 60},
	"copper_ingot":    {ID: "copper_ingot", Inputs: map[string]int{"copper_ore": 2, "coal": 1}, Output: "copper_ingot", OutputCount: 1, RequiresBuildingType: "smelting", WorkTicks: 50},
	"tin_ingot":       {ID: "tin_ingot", Inputs: map[string]int{"tin_ore": 2, "coal": 1}, Output: "tin_ingot", OutputCount: 1, RequiresBuildingType: "smelting", WorkTicks: 50},
	"bronze_ingot":    {ID: "bronze_ingot", Inputs: map[string]int{"copper_ingot": 2, "tin_ingot": 1}, Output: "bronze_ingot", OutputCount: 3, RequiresBuildingType: "smelting", WorkTicks: 40},
	"gold_ingot":      {ID: "gold_ingot", Inputs: map[string]int{"gold_ore": 2, "coal": 1}, Output: "gold_ingot", OutputCount: 1, RequiresBuildingType: "smelting", WorkTicks: 80},
	"gold_coin":       {ID: "gold_coin", Inputs: map[string]int{"gold_ingot": 1}, Output: "gold_coin", OutputCount: 10, RequiresBuildingType: "smelting", WorkTicks: 30},

	// Requires forging (forge/bloomery)
	"iron_axe":        {ID: "iron_axe", Inputs: map[string]int{"iron_ingot": 3, "stick": 2}, Output: "iron_axe", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 80},
	"iron_pickaxe":    {ID: "iron_pickaxe", Inputs: map[string]int{"iron_ingot": 3, "stick": 2}, Output: "iron_pickaxe", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 80},
	"iron_sword":      {ID: "iron_sword", Inputs: map[string]int{"iron_ingot": 3, "plank": 1}, Output: "iron_sword", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 100},
	"iron_helm":       {ID: "iron_helm", Inputs: map[string]int{"iron_ingot": 4}, Output: "iron_helm", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 100},
	"iron_chest":      {ID: "iron_chest", Inputs: map[string]int{"iron_ingot": 8}, Output: "iron_chest", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 150},
	"iron_legs":       {ID: "iron_legs", Inputs: map[string]int{"iron_ingot": 6}, Output: "iron_legs", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 120},
	"bronze_sword":    {ID: "bronze_sword", Inputs: map[string]int{"bronze_ingot": 3, "plank": 1}, Output: "bronze_sword", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 90},
	"bronze_pickaxe":  {ID: "bronze_pickaxe", Inputs: map[string]int{"bronze_ingot": 3, "stick": 2}, Output: "bronze_pickaxe", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 75},
	"bronze_helm":     {ID: "bronze_helm", Inputs: map[string]int{"bronze_ingot": 3}, Output: "bronze_helm", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 90},
	"bronze_chest":    {ID: "bronze_chest", Inputs: map[string]int{"bronze_ingot": 6}, Output: "bronze_chest", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 130},
	"bronze_legs":     {ID: "bronze_legs", Inputs: map[string]int{"bronze_ingot": 5}, Output: "bronze_legs", OutputCount: 1, RequiresBuildingType: "forging", WorkTicks: 110},
}
