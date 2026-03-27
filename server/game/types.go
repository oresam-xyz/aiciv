package game

// ─── Tile types ───────────────────────────────────────────────────────────────

type TileType int

const (
	TileGrass TileType = iota
	TileForest
	TileWater
	TileDeepWater
	TileSand
	TileDesert
	TileSnow
	TileMountain
	TileDirt
	TileStoneFloor
	TileFarmPlot
)

var TileNames = map[TileType]string{
	TileGrass:      "grass",
	TileForest:     "forest",
	TileWater:      "water",
	TileDeepWater:  "deep_water",
	TileSand:       "sand",
	TileDesert:     "desert",
	TileSnow:       "snow",
	TileMountain:   "mountain",
	TileDirt:       "dirt",
	TileStoneFloor: "stone_floor",
	TileFarmPlot:   "farm_plot",
}

func (t TileType) String() string {
	if s, ok := TileNames[t]; ok {
		return s
	}
	return "unknown"
}

func (t TileType) IsWalkable() bool {
	return t != TileWater && t != TileDeepWater && t != TileMountain
}

func (t TileType) MovementCost() float64 {
	switch t {
	case TileForest:
		return 1.5
	case TileSand, TileDesert:
		return 1.3
	case TileSnow:
		return 1.4
	case TileDirt, TileStoneFloor, TileFarmPlot:
		return 0.9
	default:
		return 1.0
	}
}

// ─── Resource node types ──────────────────────────────────────────────────────

type ResourceNodeType int

const (
	ResourceTree ResourceNodeType = iota
	ResourceBerryBush
	ResourceMushroom
	ResourceRock
	ResourceIronOre
	ResourceCopperOre
	ResourceTinOre
	ResourceGoldOre
	ResourceCoalSeam
	ResourceClayDeposit
	ResourceFishingSpot
	ResourceObsidian
	ResourceWaterSpring
	ResourceFlint
	ResourceGrass
)

var ResourceNodeNames = map[ResourceNodeType]string{
	ResourceTree:        "tree",
	ResourceBerryBush:   "berry_bush",
	ResourceMushroom:    "mushroom",
	ResourceRock:        "rock",
	ResourceIronOre:     "iron_ore_vein",
	ResourceCopperOre:   "copper_ore_vein",
	ResourceTinOre:      "tin_ore_vein",
	ResourceGoldOre:     "gold_ore_vein",
	ResourceCoalSeam:    "coal_seam",
	ResourceClayDeposit: "clay_deposit",
	ResourceFishingSpot: "fishing_spot",
	ResourceObsidian:    "obsidian_vein",
	ResourceWaterSpring: "water_spring",
	ResourceFlint:       "flint_deposit",
	ResourceGrass:       "grass",
}

func (r ResourceNodeType) String() string {
	if s, ok := ResourceNodeNames[r]; ok {
		return s
	}
	return "unknown"
}

// What tool is required to gather this resource
func (r ResourceNodeType) RequiredTool() string {
	switch r {
	case ResourceRock, ResourceIronOre, ResourceCopperOre, ResourceTinOre,
		ResourceGoldOre, ResourceCoalSeam, ResourceObsidian, ResourceFlint:
		return "pickaxe"
	case ResourceClayDeposit:
		return "shovel"
	case ResourceFishingSpot:
		return "fishing_rod"
	default:
		return "" // hand-gatherable
	}
}

// Primary yield item
func (r ResourceNodeType) YieldItem() string {
	switch r {
	case ResourceTree:
		return "wood_log"
	case ResourceBerryBush:
		return "berries"
	case ResourceMushroom:
		return "mushroom"
	case ResourceRock:
		return "stone"
	case ResourceIronOre:
		return "iron_ore"
	case ResourceCopperOre:
		return "copper_ore"
	case ResourceTinOre:
		return "tin_ore"
	case ResourceGoldOre:
		return "gold_ore"
	case ResourceCoalSeam:
		return "coal"
	case ResourceClayDeposit:
		return "clay"
	case ResourceFishingSpot:
		return "fish_raw"
	case ResourceObsidian:
		return "obsidian"
	case ResourceWaterSpring:
		return "water_flask"
	case ResourceFlint:
		return "flint"
	case ResourceGrass:
		return "fiber"
	default:
		return ""
	}
}

// Max quantity at full spawn
func (r ResourceNodeType) MaxQuantity() float64 {
	switch r {
	case ResourceTree:
		return 100
	case ResourceBerryBush, ResourceMushroom:
		return 20
	case ResourceRock, ResourceFlint:
		return 50
	case ResourceIronOre, ResourceCopperOre, ResourceTinOre:
		return 80
	case ResourceGoldOre:
		return 30
	case ResourceCoalSeam:
		return 70
	case ResourceClayDeposit:
		return 60
	case ResourceFishingSpot:
		return 40
	case ResourceObsidian:
		return 25
	case ResourceWaterSpring:
		return 200 // nearly infinite
	case ResourceGrass:
		return 30
	default:
		return 50
	}
}

// RegrowthRate per tick
func (r ResourceNodeType) RegrowthRate() float64 {
	switch r {
	case ResourceTree:
		return 0.002
	case ResourceBerryBush, ResourceMushroom:
		return 0.05
	case ResourceFishingSpot:
		return 0.03
	case ResourceWaterSpring:
		return 0.5
	case ResourceGrass:
		return 0.03
	default:
		return 0 // ores don't regrow
	}
}

// ─── Item definitions ─────────────────────────────────────────────────────────

type ItemCategory int

const (
	ItemCategoryRaw ItemCategory = iota
	ItemCategoryProcessed
	ItemCategoryFood
	ItemCategoryDrink
	ItemCategoryTool
	ItemCategoryWeapon
	ItemCategoryArmor
	ItemCategoryBuilding
	ItemCategoryMisc
)

var itemCategoryNames = map[ItemCategory]string{
	ItemCategoryRaw:       "raw",
	ItemCategoryProcessed: "processed",
	ItemCategoryFood:      "food",
	ItemCategoryDrink:     "drink",
	ItemCategoryTool:      "tool",
	ItemCategoryWeapon:    "weapon",
	ItemCategoryArmor:     "armor",
	ItemCategoryBuilding:  "building",
	ItemCategoryMisc:      "misc",
}

func (c ItemCategory) String() string {
	if s, ok := itemCategoryNames[c]; ok {
		return s
	}
	return "unknown"
}

type ItemDef struct {
	ID          string
	Name        string
	Category    ItemCategory
	Weight      float64
	StackSize   int
	// Food/drink
	HungerRestore float64
	ThirstRestore float64
	// Weapon stats
	AttackDamage float64
	AttackSpeed  float64
	// Armor stats
	Defense      float64
	// Tool efficiency multiplier for gathering
	ToolEfficiency float64
	ToolType       string // axe, pickaxe, shovel, fishing_rod
}

var Items = map[string]ItemDef{
	// Raw materials
	"wood_log":     {ID: "wood_log", Name: "Wood Log", Category: ItemCategoryRaw, Weight: 2.0, StackSize: 20},
	"stone":        {ID: "stone", Name: "Stone", Category: ItemCategoryRaw, Weight: 1.5, StackSize: 30},
	"clay":         {ID: "clay", Name: "Clay", Category: ItemCategoryRaw, Weight: 1.0, StackSize: 30},
	"iron_ore":     {ID: "iron_ore", Name: "Iron Ore", Category: ItemCategoryRaw, Weight: 2.0, StackSize: 20},
	"copper_ore":   {ID: "copper_ore", Name: "Copper Ore", Category: ItemCategoryRaw, Weight: 2.0, StackSize: 20},
	"tin_ore":      {ID: "tin_ore", Name: "Tin Ore", Category: ItemCategoryRaw, Weight: 2.0, StackSize: 20},
	"gold_ore":     {ID: "gold_ore", Name: "Gold Ore", Category: ItemCategoryRaw, Weight: 2.5, StackSize: 10},
	"coal":         {ID: "coal", Name: "Coal", Category: ItemCategoryRaw, Weight: 1.0, StackSize: 30},
	"obsidian":     {ID: "obsidian", Name: "Obsidian", Category: ItemCategoryRaw, Weight: 3.0, StackSize: 10},
	"flint":        {ID: "flint", Name: "Flint", Category: ItemCategoryRaw, Weight: 0.5, StackSize: 20},
	"fiber":        {ID: "fiber", Name: "Fiber", Category: ItemCategoryRaw, Weight: 0.2, StackSize: 50},
	"leather":      {ID: "leather", Name: "Leather", Category: ItemCategoryRaw, Weight: 0.5, StackSize: 20},
	"bone":         {ID: "bone", Name: "Bone", Category: ItemCategoryRaw, Weight: 0.3, StackSize: 20},
	"feather":      {ID: "feather", Name: "Feather", Category: ItemCategoryRaw, Weight: 0.1, StackSize: 50},
	// Food
	"berries":      {ID: "berries", Name: "Berries", Category: ItemCategoryFood, Weight: 0.1, StackSize: 30, HungerRestore: 5, ThirstRestore: 2},
	"mushroom":     {ID: "mushroom", Name: "Mushroom", Category: ItemCategoryFood, Weight: 0.2, StackSize: 20, HungerRestore: 8},
	"fish_raw":     {ID: "fish_raw", Name: "Raw Fish", Category: ItemCategoryFood, Weight: 0.5, StackSize: 10, HungerRestore: 5},
	"fish_cooked":  {ID: "fish_cooked", Name: "Cooked Fish", Category: ItemCategoryFood, Weight: 0.4, StackSize: 10, HungerRestore: 25},
	"meat_raw":     {ID: "meat_raw", Name: "Raw Meat", Category: ItemCategoryFood, Weight: 0.8, StackSize: 10, HungerRestore: 8},
	"meat_cooked":  {ID: "meat_cooked", Name: "Cooked Meat", Category: ItemCategoryFood, Weight: 0.7, StackSize: 10, HungerRestore: 35},
	"bread":        {ID: "bread", Name: "Bread", Category: ItemCategoryFood, Weight: 0.3, StackSize: 10, HungerRestore: 30},
	"grain":        {ID: "grain", Name: "Grain", Category: ItemCategoryRaw, Weight: 0.2, StackSize: 50},
	"seeds":        {ID: "seeds", Name: "Seeds", Category: ItemCategoryRaw, Weight: 0.1, StackSize: 50},
	// Drink
	"water_flask":  {ID: "water_flask", Name: "Water Flask", Category: ItemCategoryDrink, Weight: 0.5, StackSize: 5, ThirstRestore: 40},
	// Processed materials
	"plank":        {ID: "plank", Name: "Plank", Category: ItemCategoryProcessed, Weight: 1.0, StackSize: 20},
	"brick":        {ID: "brick", Name: "Brick", Category: ItemCategoryProcessed, Weight: 2.0, StackSize: 20},
	"cut_stone":    {ID: "cut_stone", Name: "Cut Stone", Category: ItemCategoryProcessed, Weight: 2.5, StackSize: 20},
	"charcoal":     {ID: "charcoal", Name: "Charcoal", Category: ItemCategoryProcessed, Weight: 0.5, StackSize: 30},
	"iron_ingot":   {ID: "iron_ingot", Name: "Iron Ingot", Category: ItemCategoryProcessed, Weight: 1.5, StackSize: 20},
	"copper_ingot": {ID: "copper_ingot", Name: "Copper Ingot", Category: ItemCategoryProcessed, Weight: 1.5, StackSize: 20},
	"tin_ingot":    {ID: "tin_ingot", Name: "Tin Ingot", Category: ItemCategoryProcessed, Weight: 1.5, StackSize: 20},
	"bronze_ingot": {ID: "bronze_ingot", Name: "Bronze Ingot", Category: ItemCategoryProcessed, Weight: 1.5, StackSize: 20},
	"gold_ingot":   {ID: "gold_ingot", Name: "Gold Ingot", Category: ItemCategoryProcessed, Weight: 2.0, StackSize: 10},
	"rope":         {ID: "rope", Name: "Rope", Category: ItemCategoryProcessed, Weight: 0.3, StackSize: 20},
	"cloth":        {ID: "cloth", Name: "Cloth", Category: ItemCategoryProcessed, Weight: 0.2, StackSize: 20},
	"stick":        {ID: "stick", Name: "Stick", Category: ItemCategoryProcessed, Weight: 0.2, StackSize: 30},
	// Tools
	"stone_axe":    {ID: "stone_axe", Name: "Stone Axe", Category: ItemCategoryTool, Weight: 1.5, StackSize: 1, ToolEfficiency: 1.5, ToolType: "axe"},
	"iron_axe":     {ID: "iron_axe", Name: "Iron Axe", Category: ItemCategoryTool, Weight: 1.8, StackSize: 1, ToolEfficiency: 3.0, ToolType: "axe"},
	"stone_pickaxe":{ID: "stone_pickaxe", Name: "Stone Pickaxe", Category: ItemCategoryTool, Weight: 1.5, StackSize: 1, ToolEfficiency: 1.5, ToolType: "pickaxe"},
	"iron_pickaxe": {ID: "iron_pickaxe", Name: "Iron Pickaxe", Category: ItemCategoryTool, Weight: 1.8, StackSize: 1, ToolEfficiency: 3.0, ToolType: "pickaxe"},
	"bronze_pickaxe":{ID: "bronze_pickaxe", Name: "Bronze Pickaxe", Category: ItemCategoryTool, Weight: 1.7, StackSize: 1, ToolEfficiency: 2.5, ToolType: "pickaxe"},
	"shovel":       {ID: "shovel", Name: "Shovel", Category: ItemCategoryTool, Weight: 1.2, StackSize: 1, ToolEfficiency: 2.0, ToolType: "shovel"},
	"fishing_rod":  {ID: "fishing_rod", Name: "Fishing Rod", Category: ItemCategoryTool, Weight: 0.5, StackSize: 1, ToolEfficiency: 1.0, ToolType: "fishing_rod"},
	// Weapons
	"fists":        {ID: "fists", Name: "Fists", Category: ItemCategoryWeapon, Weight: 0, StackSize: 1, AttackDamage: 3, AttackSpeed: 1.2},
	"flint_knife":  {ID: "flint_knife", Name: "Flint Knife", Category: ItemCategoryWeapon, Weight: 0.3, StackSize: 1, AttackDamage: 8, AttackSpeed: 1.5},
	"stone_sword":  {ID: "stone_sword", Name: "Stone Sword", Category: ItemCategoryWeapon, Weight: 1.2, StackSize: 1, AttackDamage: 12, AttackSpeed: 1.0},
	"bronze_sword": {ID: "bronze_sword", Name: "Bronze Sword", Category: ItemCategoryWeapon, Weight: 1.5, StackSize: 1, AttackDamage: 18, AttackSpeed: 1.1},
	"iron_sword":   {ID: "iron_sword", Name: "Iron Sword", Category: ItemCategoryWeapon, Weight: 1.8, StackSize: 1, AttackDamage: 25, AttackSpeed: 1.0},
	"bow":          {ID: "bow", Name: "Bow", Category: ItemCategoryWeapon, Weight: 0.8, StackSize: 1, AttackDamage: 15, AttackSpeed: 0.7},
	"arrow":        {ID: "arrow", Name: "Arrow", Category: ItemCategoryMisc, Weight: 0.1, StackSize: 50},
	// Armor
	"leather_helm":  {ID: "leather_helm", Name: "Leather Helm", Category: ItemCategoryArmor, Weight: 0.5, StackSize: 1, Defense: 3},
	"leather_chest": {ID: "leather_chest", Name: "Leather Chest", Category: ItemCategoryArmor, Weight: 1.5, StackSize: 1, Defense: 7},
	"leather_legs":  {ID: "leather_legs", Name: "Leather Legs", Category: ItemCategoryArmor, Weight: 1.0, StackSize: 1, Defense: 5},
	"iron_helm":     {ID: "iron_helm", Name: "Iron Helm", Category: ItemCategoryArmor, Weight: 1.5, StackSize: 1, Defense: 8},
	"iron_chest":    {ID: "iron_chest", Name: "Iron Chest", Category: ItemCategoryArmor, Weight: 3.0, StackSize: 1, Defense: 15},
	"iron_legs":     {ID: "iron_legs", Name: "Iron Legs", Category: ItemCategoryArmor, Weight: 2.0, StackSize: 1, Defense: 10},
	"bronze_helm":   {ID: "bronze_helm", Name: "Bronze Helm", Category: ItemCategoryArmor, Weight: 1.3, StackSize: 1, Defense: 6},
	"bronze_chest":  {ID: "bronze_chest", Name: "Bronze Chest", Category: ItemCategoryArmor, Weight: 2.5, StackSize: 1, Defense: 12},
	"bronze_legs":   {ID: "bronze_legs", Name: "Bronze Legs", Category: ItemCategoryArmor, Weight: 1.8, StackSize: 1, Defense: 8},
	// Misc
	"torch":        {ID: "torch", Name: "Torch", Category: ItemCategoryMisc, Weight: 0.3, StackSize: 10},
	"gold_coin":    {ID: "gold_coin", Name: "Gold Coin", Category: ItemCategoryMisc, Weight: 0.05, StackSize: 100},
}

// ─── Building types ───────────────────────────────────────────────────────────

type BuildingType int

const (
	BuildingCampfire BuildingType = iota
	BuildingShelter
	BuildingHouseWood
	BuildingHouseStone
	BuildingFurnace
	BuildingForge
	BuildingBloomery
	BuildingCraftingTable
	BuildingFarmPlot
	BuildingWell
	BuildingWatchtower
	BuildingWall
	BuildingGate
	BuildingChest
	BuildingQuarry
	BuildingMineEntrance
	BuildingBed
)

type BuildingDef struct {
	ID          BuildingType
	Name        string
	Cost        map[string]int // item → count
	HP          float64
	WorkTicks   int            // ticks to build
	Size        Vec2           // footprint in world units
	Provides    string         // "smelting", "forging", "crafting", "farming", "storage"
	IsPassable  bool
}

type Vec2 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

var Buildings = map[BuildingType]BuildingDef{
	BuildingCampfire:     {ID: BuildingCampfire, Name: "Campfire", Cost: map[string]int{"wood_log": 3, "stone": 2}, HP: 50, WorkTicks: 20, Size: Vec2{1, 1}, Provides: "cooking", IsPassable: false},
	BuildingShelter:      {ID: BuildingShelter, Name: "Shelter", Cost: map[string]int{"wood_log": 10, "fiber": 5}, HP: 80, WorkTicks: 60, Size: Vec2{2, 2}, Provides: "shelter", IsPassable: true},
	BuildingHouseWood:    {ID: BuildingHouseWood, Name: "Wooden House", Cost: map[string]int{"plank": 20, "rope": 5}, HP: 150, WorkTicks: 120, Size: Vec2{3, 3}, Provides: "shelter", IsPassable: true},
	BuildingHouseStone:   {ID: BuildingHouseStone, Name: "Stone House", Cost: map[string]int{"cut_stone": 30, "plank": 10}, HP: 300, WorkTicks: 200, Size: Vec2{3, 3}, Provides: "shelter", IsPassable: true},
	BuildingFurnace:      {ID: BuildingFurnace, Name: "Furnace", Cost: map[string]int{"stone": 12, "clay": 6}, HP: 120, WorkTicks: 80, Size: Vec2{1, 1}, Provides: "smelting", IsPassable: false},
	BuildingForge:        {ID: BuildingForge, Name: "Forge", Cost: map[string]int{"iron_ingot": 8, "stone": 20, "brick": 10}, HP: 200, WorkTicks: 150, Size: Vec2{2, 2}, Provides: "forging", IsPassable: false},
	BuildingBloomery:     {ID: BuildingBloomery, Name: "Bloomery", Cost: map[string]int{"stone": 30, "clay": 15, "iron_ingot": 5}, HP: 180, WorkTicks: 180, Size: Vec2{2, 2}, Provides: "bloomery", IsPassable: false},
	BuildingCraftingTable:{ID: BuildingCraftingTable, Name: "Crafting Table", Cost: map[string]int{"plank": 8, "iron_ingot": 2}, HP: 80, WorkTicks: 40, Size: Vec2{1, 1}, Provides: "crafting", IsPassable: false},
	BuildingFarmPlot:     {ID: BuildingFarmPlot, Name: "Farm Plot", Cost: map[string]int{"wood_log": 4, "stone": 2}, HP: 60, WorkTicks: 30, Size: Vec2{2, 2}, Provides: "farming", IsPassable: true},
	BuildingWell:         {ID: BuildingWell, Name: "Well", Cost: map[string]int{"stone": 20, "rope": 3}, HP: 150, WorkTicks: 100, Size: Vec2{1, 1}, Provides: "water", IsPassable: false},
	BuildingWatchtower:   {ID: BuildingWatchtower, Name: "Watchtower", Cost: map[string]int{"plank": 15, "rope": 5}, HP: 120, WorkTicks: 80, Size: Vec2{2, 2}, Provides: "vision", IsPassable: false},
	BuildingWall:         {ID: BuildingWall, Name: "Wall", Cost: map[string]int{"stone": 5}, HP: 200, WorkTicks: 30, Size: Vec2{1, 1}, Provides: "", IsPassable: false},
	BuildingGate:         {ID: BuildingGate, Name: "Gate", Cost: map[string]int{"plank": 8, "iron_ingot": 2}, HP: 150, WorkTicks: 50, Size: Vec2{1, 2}, Provides: "", IsPassable: true},
	BuildingChest:        {ID: BuildingChest, Name: "Storage Chest", Cost: map[string]int{"plank": 6, "iron_ingot": 1}, HP: 80, WorkTicks: 30, Size: Vec2{1, 1}, Provides: "storage", IsPassable: false},
	BuildingQuarry:       {ID: BuildingQuarry, Name: "Quarry", Cost: map[string]int{"plank": 10, "rope": 4, "iron_pickaxe": 1}, HP: 200, WorkTicks: 200, Size: Vec2{3, 3}, Provides: "quarrying", IsPassable: false},
	BuildingMineEntrance: {ID: BuildingMineEntrance, Name: "Mine Entrance", Cost: map[string]int{"plank": 20, "rope": 8, "iron_pickaxe": 2}, HP: 250, WorkTicks: 300, Size: Vec2{2, 2}, Provides: "mining", IsPassable: true},
	BuildingBed:          {ID: BuildingBed, Name: "Bed", Cost: map[string]int{"plank": 3, "cloth": 4}, HP: 50, WorkTicks: 20, Size: Vec2{1, 2}, Provides: "rest", IsPassable: false},
}

// ─── Block types (freeform grid placement) ──────────────────────────────────

type BlockType int

const (
	BlockWoodPlank BlockType = iota
	BlockStoneBlock
	BlockBrickBlock
	BlockLogBlock
	BlockThatch
	BlockDoor
	BlockTorch
	BlockFence
	BlockPath
	BlockCobblestone
)

type BlockDef struct {
	ID         BlockType
	Name       string
	Cost       map[string]int
	HP         float64
	IsPassable bool
}

var BlockDefs = map[BlockType]BlockDef{
	BlockWoodPlank:   {ID: BlockWoodPlank, Name: "wood_plank", Cost: map[string]int{"plank": 1}, HP: 30, IsPassable: false},
	BlockStoneBlock:  {ID: BlockStoneBlock, Name: "stone_block", Cost: map[string]int{"cut_stone": 1}, HP: 80, IsPassable: false},
	BlockBrickBlock:  {ID: BlockBrickBlock, Name: "brick_block", Cost: map[string]int{"brick": 1}, HP: 60, IsPassable: false},
	BlockLogBlock:    {ID: BlockLogBlock, Name: "log_block", Cost: map[string]int{"wood_log": 1}, HP: 40, IsPassable: false},
	BlockThatch:      {ID: BlockThatch, Name: "thatch", Cost: map[string]int{"fiber": 2}, HP: 15, IsPassable: false},
	BlockDoor:        {ID: BlockDoor, Name: "door", Cost: map[string]int{"plank": 2}, HP: 25, IsPassable: true},
	BlockTorch:       {ID: BlockTorch, Name: "torch", Cost: map[string]int{"torch": 1}, HP: 10, IsPassable: true},
	BlockFence:       {ID: BlockFence, Name: "fence", Cost: map[string]int{"stick": 2}, HP: 20, IsPassable: false},
	BlockPath:        {ID: BlockPath, Name: "path", Cost: map[string]int{}, HP: 999, IsPassable: true},
	BlockCobblestone: {ID: BlockCobblestone, Name: "cobblestone", Cost: map[string]int{"stone": 1}, HP: 999, IsPassable: true},
}

var BlockNameToType = func() map[string]BlockType {
	m := make(map[string]BlockType)
	for bt, def := range BlockDefs {
		m[def.Name] = bt
	}
	return m
}()

var BuildingNameToType = func() map[string]BuildingType {
	m := make(map[string]BuildingType)
	for bt, def := range Buildings {
		m[def.Name] = bt
		// also map snake_case
		switch bt {
		case BuildingCampfire:
			m["campfire"] = bt
		case BuildingShelter:
			m["shelter"] = bt
		case BuildingHouseWood:
			m["house_wood"] = bt
		case BuildingHouseStone:
			m["house_stone"] = bt
		case BuildingFurnace:
			m["furnace"] = bt
		case BuildingForge:
			m["forge"] = bt
		case BuildingBloomery:
			m["bloomery"] = bt
		case BuildingCraftingTable:
			m["crafting_table"] = bt
		case BuildingFarmPlot:
			m["farm_plot"] = bt
		case BuildingWell:
			m["well"] = bt
		case BuildingWatchtower:
			m["watchtower"] = bt
		case BuildingWall:
			m["wall"] = bt
		case BuildingGate:
			m["gate"] = bt
		case BuildingChest:
			m["chest"] = bt
		case BuildingQuarry:
			m["quarry"] = bt
		case BuildingMineEntrance:
			m["mine_entrance"] = bt
		case BuildingBed:
			m["bed"] = bt
		}
	}
	return m
}()
