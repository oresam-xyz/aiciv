package game

import (
	"math"
)

const (
	MaxHealth     = 100.0
	MaxHunger     = 100.0
	MaxThirst     = 100.0
	MaxEnergy     = 100.0
	VisionRadius  = 20.0  // world units
	InteractRadius = 2.5  // world units
	MoveSpeedBase = 0.8   // units per tick at 10 TPS (~0.8 tiles/s walking pace)

	HungerDecayPerTick  = 0.008
	ThirstDecayPerTick  = 0.012
	EnergyDecayPerTick  = 0.004
	RestEnergyGainPerTick = 0.06
	StarvationDamagePerTick = 0.5
	DehydrationDamagePerTick = 0.8
)

// AgentState tracks current activity for the viewer label
type AgentState string

const (
	StateIdle     AgentState = "idle"
	StateMoving   AgentState = "moving"
	StateGathering AgentState = "gathering"
	StateMining   AgentState = "mining"
	StateCrafting AgentState = "crafting"
	StateBuilding AgentState = "building"
	StateFighting AgentState = "fighting"
	StateResting  AgentState = "resting"
	StateTrading  AgentState = "trading"
	StateFarming   AgentState = "farming"
	StateInventing AgentState = "inventing"
)

// PendingAction is an action the agent is currently executing over multiple ticks
type PendingAction struct {
	Kind       string
	TargetID   string
	Position   *Vec2
	Recipe     string
	Quantity   int
	ItemID     string
	TicksLeft  int
	Progress   float64
}

// TradeOffer is a pending trade between two agents
type TradeOffer struct {
	OfferItems   []ItemStack
	RequestItems []ItemStack
	FromID       string
	ToID         string
	Tick         int64
}

type ItemStack struct {
	Item  string
	Count int
}

// Agent is a connected player entity in the world
type Agent struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Position  Vec2           `json:"position"`
	Health    float64        `json:"health"`
	Hunger    float64        `json:"hunger"`
	Thirst    float64        `json:"thirst"`
	Energy    float64        `json:"energy"`
	Inventory map[string]int `json:"inventory"`
	Equipment AgentEquipment `json:"equipment"`
	FactionID string         `json:"faction_id"`
	State     AgentState     `json:"state"`
	Speaking  string         `json:"speaking,omitempty"`
	SpeakTick int64          `json:"speak_tick,omitempty"`
	IsOnline  bool           `json:"is_online"`

	Memory      AgentMemory            `json:"memory"`
	Pending     *PendingAction         `json:"-"` // not persisted
	TradeOffers map[string]*TradeOffer `json:"-"` // not persisted

	TicksSinceAction int `json:"-"`
	AttackCooldown   int `json:"-"`

	Thought string `json:"-"` // last LLM thought (transient, for viewer)
	Goal    string `json:"-"` // current high-level goal (transient, for viewer)

	Role        string            `json:"role,omitempty"`        // current society role (mechanical or social)
	Personality map[string]string `json:"personality,omitempty"` // trait axis → value (e.g. "aggression":"passive")

	Skills  map[string]int     `json:"skills"`
	SkillXP map[string]float64 `json:"skill_xp"`

	NPCType      string         `json:"npc_type,omitempty"`
	NPCLootTable map[string]int `json:"npc_loot_table,omitempty"`
	NPCFleeFrom  string         `json:"-"`
	NPCFleeTicks int            `json:"-"`

	// MemoryVersion increments whenever agent memory changes; used to decide
	// whether to include the full memory section in the perception payload.
	MemoryVersion int `json:"-"`
}

type AgentEquipment struct {
	Weapon string `json:"weapon"`
	Helmet string `json:"helmet"`
	Chest  string `json:"chest"`
	Legs   string `json:"legs"`
	Tool   string `json:"tool"`
}

type AgentMemory struct {
	KnownLocations []LocationMemory    `json:"known_locations"`
	Relationships  []AgentRelationship `json:"relationships"`
	History        []HistoryEntry      `json:"history"`
	HomePosition   *Vec2               `json:"home_position,omitempty"`
	KnownRecipes   []string            `json:"known_recipes,omitempty"`
}

type LocationMemory struct {
	Label    string `json:"label"`
	Position Vec2   `json:"position"`
	Type     string `json:"type"`
	LastSeen int64  `json:"last_seen"`
}

type AgentRelationship struct {
	AgentID   string  `json:"agent_id"`
	AgentName string  `json:"agent_name"`
	Trust     float64 `json:"trust"`
	LastSeen  int64   `json:"last_seen"`
	Notes     string  `json:"notes,omitempty"`
}

type HistoryEntry struct {
	Tick        int64  `json:"tick"`
	Description string `json:"description"`
}

func NewAgent(id, name string, spawnPos Vec2) *Agent {
	return &Agent{
		ID:       id,
		Name:     name,
		Position: spawnPos,
		Health:   MaxHealth,
		Hunger:   MaxHunger * 0.8,
		Thirst:   MaxThirst * 0.8,
		Energy:   MaxEnergy * 0.9,
		Inventory: map[string]int{
			"berries":     3,
			"water_flask": 1,
			"seeds":       3,
		},
		Equipment:   AgentEquipment{},
		State:       StateIdle,
		IsOnline:    true,
		TradeOffers: make(map[string]*TradeOffer),
		Memory:      AgentMemory{},
		Skills:      make(map[string]int),
		SkillXP:     make(map[string]float64),
	}
}

// NewNPC creates a non-player agent with preset stats per type
func NewNPC(id, npcType string, pos Vec2) *Agent {
	a := &Agent{
		ID:          id,
		Position:    pos,
		IsOnline:    false,
		State:       StateIdle,
		Inventory:   make(map[string]int),
		TradeOffers: make(map[string]*TradeOffer),
		Memory:      AgentMemory{},
		Skills:      make(map[string]int),
		SkillXP:     make(map[string]float64),
		NPCType:     npcType,
	}
	switch npcType {
	case "deer":
		a.Name = "Deer"
		a.Health = 40
		a.Hunger, a.Thirst, a.Energy = 100, 100, 100
		a.NPCLootTable = map[string]int{"meat_raw": 2, "leather": 1, "seeds": 2}
	case "rabbit":
		a.Name = "Rabbit"
		a.Health = 15
		a.Hunger, a.Thirst, a.Energy = 100, 100, 100
		a.NPCLootTable = map[string]int{"meat_raw": 1, "seeds": 1}
	case "wolf":
		a.Name = "Wolf"
		a.Health = 60
		a.Hunger, a.Thirst, a.Energy = 100, 100, 100
		a.Equipment = AgentEquipment{Weapon: "flint_knife"}
		a.NPCLootTable = map[string]int{"meat_raw": 1, "bone": 1, "leather": 1}
	case "bandit":
		a.Name = "Bandit"
		a.Health = 80
		a.Hunger, a.Thirst, a.Energy = 100, 100, 100
		a.Equipment = AgentEquipment{Weapon: "flint_knife"}
		a.NPCLootTable = map[string]int{"flint_knife": 1, "berries": 3}
	case "trader":
		a.Name = "Trader"
		a.Health = 100
		a.Hunger, a.Thirst, a.Energy = 100, 100, 100
		a.Inventory = map[string]int{"berries": 10, "stone": 5, "rope": 3, "seeds": 5}
		a.NPCLootTable = map[string]int{}
	default:
		a.Name = npcType
		a.Health = 50
		a.Hunger, a.Thirst, a.Energy = 100, 100, 100
		a.NPCLootTable = map[string]int{}
	}
	return a
}

// IsNPC returns true if this agent is an NPC
func (a *Agent) IsNPC() bool {
	return a.NPCType != ""
}

// Distance between two positions
func (a *Agent) DistanceTo(pos Vec2) float64 {
	dx := a.Position.X - pos.X
	dy := a.Position.Y - pos.Y
	return math.Sqrt(dx*dx + dy*dy)
}

// MoveToward moves agent toward target by up to maxDist units, returns true if arrived
func (a *Agent) MoveToward(target Vec2, maxDist float64) bool {
	dx := target.X - a.Position.X
	dy := target.Y - a.Position.Y
	dist := math.Sqrt(dx*dx + dy*dy)
	if dist <= maxDist {
		a.Position = target
		return true
	}
	ratio := maxDist / dist
	a.Position.X += dx * ratio
	a.Position.Y += dy * ratio
	return false
}

// Speed accounts for energy level and equipment weight
func (a *Agent) MoveSpeed() float64 {
	speed := MoveSpeedBase
	// Exhaustion slows movement
	if a.Energy < 20 {
		speed *= 0.5
	} else if a.Energy < 50 {
		speed *= 0.8
	}
	return speed
}

// EffectiveDefense sums armor values
func (a *Agent) EffectiveDefense() float64 {
	def := 0.0
	for _, slot := range []string{a.Equipment.Helmet, a.Equipment.Chest, a.Equipment.Legs} {
		if slot == "" {
			continue
		}
		if item, ok := Items[slot]; ok {
			def += item.Defense
		}
	}
	return def
}

// EffectiveAttack returns weapon damage
func (a *Agent) EffectiveAttack() float64 {
	weapon := a.Equipment.Weapon
	if weapon == "" {
		weapon = "fists"
	}
	if item, ok := Items[weapon]; ok {
		return item.AttackDamage
	}
	return 3
}

// ToolEfficiency returns efficiency multiplier for the equipped tool
func (a *Agent) ToolEfficiency(toolType string) float64 {
	tool := a.Equipment.Tool
	if tool == "" {
		return 1.0 // bare hands
	}
	if item, ok := Items[tool]; ok && item.ToolType == toolType {
		return item.ToolEfficiency
	}
	return 0.5 // wrong tool / bare hands penalty
}

// roleBonuses maps mechanical role names to their bonus categories and multipliers.
// Social (freeform) roles are not in this map and return 1.0 for all categories.
var roleBonuses = map[string]map[string]float64{
	"gatherer":  {"gathering": 1.25},
	"miner":     {"mining": 1.25},
	"crafter":   {"crafting": 1.20},
	"builder":   {"building": 1.25},
	"hunter":    {"combat": 1.20},
	"farmer":    {"harvesting": 1.30},
	"explorer":  {"vision": 1.20},
	"smith":     {"crafting": 1.25},
	"diplomat":  {"trust": 1.10},
	"sentinel":  {"defense": 1.20},
}

// RoleBonus returns the multiplier for the given bonus category based on the agent's
// current role. Returns 1.0 if the role is social (not in the catalog) or if the
// role doesn't grant a bonus for that category.
func (a *Agent) RoleBonus(category string) float64 {
	if bonuses, ok := roleBonuses[a.Role]; ok {
		if mult, ok := bonuses[category]; ok {
			return mult
		}
	}
	return 1.0
}

// EffectiveVisionRadius returns the vision radius adjusted for role bonuses.
func (a *Agent) EffectiveVisionRadius() float64 {
	return VisionRadius * a.RoleBonus("vision")
}

// HasTool checks if agent has a tool of the given type equipped
func (a *Agent) HasTool(toolType string) bool {
	if toolType == "" {
		return true // no tool required
	}
	if item, ok := Items[a.Equipment.Tool]; ok && item.ToolType == toolType {
		return true
	}
	// Check inventory for any matching tool
	for itemID := range a.Inventory {
		if item, ok := Items[itemID]; ok && item.ToolType == toolType {
			return true
		}
	}
	return false
}

// AutoEquipBestTool equips the best tool of the given type from inventory
func (a *Agent) AutoEquipBestTool(toolType string) {
	bestEff := 0.0
	bestID := ""
	for itemID := range a.Inventory {
		if item, ok := Items[itemID]; ok && item.ToolType == toolType {
			if item.ToolEfficiency > bestEff {
				bestEff = item.ToolEfficiency
				bestID = itemID
			}
		}
	}
	if bestID != "" {
		a.Equipment.Tool = bestID
	}
}

// AddItem adds items to inventory, returns true if added
func (a *Agent) AddItem(itemID string, count int) bool {
	if _, ok := Items[itemID]; !ok {
		return false
	}
	a.Inventory[itemID] += count
	return true
}

// RemoveItem removes items from inventory, returns true if had enough
func (a *Agent) RemoveItem(itemID string, count int) bool {
	if a.Inventory[itemID] < count {
		return false
	}
	a.Inventory[itemID] -= count
	if a.Inventory[itemID] == 0 {
		delete(a.Inventory, itemID)
	}
	return true
}

// HasItems checks if agent has the required items
func (a *Agent) HasItems(required map[string]int) bool {
	for itemID, count := range required {
		if a.Inventory[itemID] < count {
			return false
		}
	}
	return true
}

// ConsumeItems removes all required items at once
func (a *Agent) ConsumeItems(required map[string]int) {
	for itemID, count := range required {
		a.RemoveItem(itemID, count)
	}
}

// AddHistoryEntry adds an event to agent memory (capped at 50 entries)
func (a *Agent) AddHistoryEntry(tick int64, desc string) {
	a.Memory.History = append(a.Memory.History, HistoryEntry{Tick: tick, Description: desc})
	if len(a.Memory.History) > 50 {
		a.Memory.History = a.Memory.History[len(a.Memory.History)-50:]
	}
	a.MemoryVersion++
}

// LearnRecipe adds a recipe to the agent's known recipes (no-op if already known).
func (a *Agent) LearnRecipe(recipeID string) {
	for _, r := range a.Memory.KnownRecipes {
		if r == recipeID {
			return
		}
	}
	a.Memory.KnownRecipes = append(a.Memory.KnownRecipes, recipeID)
	a.MemoryVersion++
}

// UpdateRelationship adjusts trust with another agent
func (a *Agent) UpdateRelationship(otherID, otherName string, trustDelta float64, tick int64) {
	for i, rel := range a.Memory.Relationships {
		if rel.AgentID == otherID {
			a.Memory.Relationships[i].Trust += trustDelta
			if a.Memory.Relationships[i].Trust > 1 {
				a.Memory.Relationships[i].Trust = 1
			}
			if a.Memory.Relationships[i].Trust < -1 {
				a.Memory.Relationships[i].Trust = -1
			}
			a.Memory.Relationships[i].LastSeen = tick
			return
		}
	}
	// New relationship
	trust := trustDelta
	if trust > 1 {
		trust = 1
	}
	if trust < -1 {
		trust = -1
	}
	a.Memory.Relationships = append(a.Memory.Relationships, AgentRelationship{
		AgentID:   otherID,
		AgentName: otherName,
		Trust:     trust,
		LastSeen:  tick,
	})
	a.MemoryVersion++
}

// RememberLocation stores or updates a location in memory
func (a *Agent) RememberLocation(label string, pos Vec2, locType string, tick int64) {
	for i, loc := range a.Memory.KnownLocations {
		if loc.Label == label {
			a.Memory.KnownLocations[i].Position = pos
			a.Memory.KnownLocations[i].LastSeen = tick
			return
		}
	}
	a.Memory.KnownLocations = append(a.Memory.KnownLocations, LocationMemory{
		Label:    label,
		Position: pos,
		Type:     locType,
		LastSeen: tick,
	})
	a.MemoryVersion++
}

// IsAlive returns true if agent has health > 0
func (a *Agent) IsAlive() bool {
	return a.Health > 0
}

// IsDead returns true if agent is dead
func (a *Agent) IsDead() bool {
	return a.Health <= 0
}

// GrantXP adds experience to a skill and levels up if threshold is reached
func (a *Agent) GrantXP(skill string, amount float64) {
	if a.Skills == nil {
		a.Skills = make(map[string]int)
		a.SkillXP = make(map[string]float64)
	}
	level := a.Skills[skill]
	if level >= 99 {
		return
	}
	a.SkillXP[skill] += amount
	threshold := float64(10 + level*5)
	for a.SkillXP[skill] >= threshold && a.Skills[skill] < 99 {
		a.SkillXP[skill] -= threshold
		a.Skills[skill]++
		threshold = float64(10 + a.Skills[skill]*5)
	}
}

// SkillBonus returns the efficiency multiplier for a skill (2% per level)
func (a *Agent) SkillBonus(skill string) float64 {
	if a.Skills == nil {
		return 1.0
	}
	return 1.0 + float64(a.Skills[skill])*0.02
}
