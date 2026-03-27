package game

import (
	"fmt"
	"math/rand"
)

// Stance represents the diplomatic relationship between two factions.
type Stance string

const (
	StanceNeutral  Stance = "neutral"
	StanceAlly     Stance = "ally"
	StanceHostile  Stance = "hostile"
	StanceWar      Stance = "war"
)

// Faction is an emergent group of agents who have chosen to associate.
type Faction struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	LeaderID  string            `json:"leader_id"`
	Members   map[string]bool   `json:"members"`
	Diplomacy map[string]Stance `json:"diplomacy"`
	Color     string            `json:"color"`
	Treasury  map[string]int    `json:"treasury"`
	Founded   int64             `json:"founded"`
}

var factionColors = []string{
	"#e74c3c", "#3498db", "#2ecc71", "#f39c12", "#9b59b6",
	"#1abc9c", "#e67e22", "#34495e", "#e91e63", "#00bcd4",
}

var colorIdx int

func newFactionColor() string {
	c := factionColors[colorIdx%len(factionColors)]
	colorIdx++
	return c
}

func NewFaction(id, name, leaderID string, tick int64) *Faction {
	return &Faction{
		ID:        id,
		Name:      name,
		LeaderID:  leaderID,
		Members:   map[string]bool{leaderID: true},
		Diplomacy: make(map[string]Stance),
		Color:     newFactionColor(),
		Treasury:  make(map[string]int),
		Founded:   tick,
	}
}

func (f *Faction) AddMember(agentID string) {
	f.Members[agentID] = true
}

func (f *Faction) RemoveMember(agentID string) {
	delete(f.Members, agentID)
	// If leader left, promote someone
	if agentID == f.LeaderID && len(f.Members) > 0 {
		for id := range f.Members {
			f.LeaderID = id
			break
		}
	}
}

func (f *Faction) MemberCount() int {
	return len(f.Members)
}

func (f *Faction) GetStance(otherID string) Stance {
	if s, ok := f.Diplomacy[otherID]; ok {
		return s
	}
	return StanceNeutral
}

func (f *Faction) SetStance(otherID string, s Stance) {
	f.Diplomacy[otherID] = s
}

// GenerateFactionName creates a procedural faction name
func GenerateFactionName(rng *rand.Rand) string {
	prefixes := []string{
		"Iron", "Stone", "Silver", "Golden", "Dark", "North", "Storm",
		"River", "Ember", "Ash", "Crimson", "Grey", "Swift", "Wild",
		"Frost", "Forge", "Deep", "High", "Lost", "Ancient",
	}
	suffixes := []string{
		"veil", "hand", "cloak", "pact", "hold", "keep", "mark",
		"forge", "band", "kin", "sons", "watch", "tide", "blade",
		"fist", "born", "peak", "fire", "crest", "dawn",
	}
	return fmt.Sprintf("%s%s",
		prefixes[rng.Intn(len(prefixes))],
		suffixes[rng.Intn(len(suffixes))])
}
