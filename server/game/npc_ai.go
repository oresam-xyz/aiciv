package game

import "math"

// tickNPC runs autonomous NPC behavior. Called from tickAgent when the agent is an NPC.
func (w *World) tickNPC(a *Agent, isNight bool) {
	if a.IsDead() {
		return
	}

	// Decrement flee timer
	if a.NPCFleeTicks > 0 {
		a.NPCFleeTicks--
		if a.NPCFleeTicks <= 0 {
			a.NPCFleeFrom = ""
		}
	}

	// Skip if already doing something
	if a.Pending != nil {
		w.continuePending(a)
		return
	}

	switch a.NPCType {
	case "deer", "rabbit":
		w.tickPassiveNPC(a)
	case "wolf", "bandit":
		w.tickAggressiveNPC(a, isNight)
	case "trader":
		w.tickTraderNPC(a)
	default:
		w.tickPassiveNPC(a)
	}
}

// tickPassiveNPC: wander randomly, flee when attacked
func (w *World) tickPassiveNPC(a *Agent) {
	// Flee if recently attacked
	if a.NPCFleeFrom != "" {
		attacker, ok := w.Agents[a.NPCFleeFrom]
		if ok && attacker.IsAlive() {
			w.npcMoveAway(a, attacker.Position, 1.5)
			return
		}
		a.NPCFleeFrom = ""
	}

	// Random wander (10% chance per tick when idle)
	if w.rng.Float64() < 0.1 {
		w.npcWander(a, 5.0)
	}
}

// tickAggressiveNPC: hunt nearby players, flee when low HP
func (w *World) tickAggressiveNPC(a *Agent, isNight bool) {
	// Night bonuses: wider vision, faster movement, more active hunting
	aggroRange := 10.0
	moveSpeed := 0.7
	wanderChance := 0.05
	if isNight {
		aggroRange = 20.0
		moveSpeed = 1.1
		wanderChance = 0.15
	}

	// Flee if low health (braver at night — only flee below 10%)
	fleeThreshold := 0.2
	if isNight {
		fleeThreshold = 0.1
	}
	if a.Health < float64(a.maxHP())*fleeThreshold {
		nearest := w.nearestPlayer(a, 15.0)
		if nearest != nil {
			w.npcMoveAway(a, nearest.Position, 1.5)
			return
		}
	}

	// Look for nearby player to attack (skip players inside a shelter)
	target := w.nearestUnsheltered(a, aggroRange)
	if target == nil {
		// Wander more actively at night
		if w.rng.Float64() < wanderChance {
			w.npcWander(a, 4.0)
		}
		return
	}

	dist := a.DistanceTo(target.Position)
	if dist <= InteractRadius*1.5 {
		// Attack
		if a.AttackCooldown <= 0 {
			w.npcAttack(a, target, isNight)
		}
	} else {
		// Move toward target
		w.npcMoveToward(a, target.Position, moveSpeed)
	}
}

// tickTraderNPC: wander slowly
func (w *World) tickTraderNPC(a *Agent) {
	if w.rng.Float64() < 0.03 {
		w.npcWander(a, 2.0)
	}
}

// npcAttack performs a direct attack from an NPC to a target (no mutex re-lock needed)
func (w *World) npcAttack(attacker, target *Agent, isNight bool) {
	damage := attacker.EffectiveAttack()
	if isNight {
		damage *= 1.5
	}
	defense := target.EffectiveDefense()
	netDamage := math.Max(1, damage-defense*0.4)
	target.Health -= netDamage
	if target.Health < 0 {
		target.Health = 0
	}
	attacker.AttackCooldown = 20
	attacker.State = StateFighting
	target.State = StateFighting

	w.addEvent("combat", attacker.Name+" attacked "+target.Name, &attacker.Position)
	w.appendAgentMsg(target.ID, eventMsg("You were attacked by "+attacker.Name+"!"))

	if target.IsDead() {
		w.killAgent(target)
	}
}

// npcMoveToward sets a pending move toward a position
func (w *World) npcMoveToward(a *Agent, target Vec2, dist float64) {
	dx := target.X - a.Position.X
	dy := target.Y - a.Position.Y
	d := math.Sqrt(dx*dx + dy*dy)
	if d < 0.1 {
		return
	}
	// Move up to dist units toward target
	ratio := math.Min(dist, d) / d
	dest := Vec2{X: a.Position.X + dx*ratio, Y: a.Position.Y + dy*ratio}
	if !w.IsWalkable(dest) {
		return
	}
	a.State = StateMoving
	a.Pending = &PendingAction{Kind: "move", Position: &dest, TicksLeft: 9999}
}

// npcMoveAway moves away from a position
func (w *World) npcMoveAway(a *Agent, from Vec2, dist float64) {
	dx := a.Position.X - from.X
	dy := a.Position.Y - from.Y
	d := math.Sqrt(dx*dx + dy*dy)
	if d < 0.1 {
		dx, dy = 1, 0
		d = 1
	}
	ratio := dist / d
	dest := Vec2{X: a.Position.X + dx*ratio, Y: a.Position.Y + dy*ratio}
	if !w.IsWalkable(dest) {
		// Try a perpendicular direction
		dest = Vec2{X: a.Position.X + dy*ratio, Y: a.Position.Y - dx*ratio}
		if !w.IsWalkable(dest) {
			return
		}
	}
	a.State = StateMoving
	a.Pending = &PendingAction{Kind: "move", Position: &dest, TicksLeft: 9999}
}

// npcWander picks a random walkable position nearby
func (w *World) npcWander(a *Agent, maxDist float64) {
	angle := w.rng.Float64() * 2 * math.Pi
	dist := w.rng.Float64() * maxDist
	dest := Vec2{
		X: a.Position.X + math.Cos(angle)*dist,
		Y: a.Position.Y + math.Sin(angle)*dist,
	}
	if !w.IsWalkable(dest) {
		return
	}
	a.State = StateMoving
	a.Pending = &PendingAction{Kind: "move", Position: &dest, TicksLeft: 9999}
}

// nearestPlayer finds the closest online player agent within radius
func (w *World) nearestPlayer(npc *Agent, radius float64) *Agent {
	var nearest *Agent
	bestDist := radius + 1
	for _, other := range w.Agents {
		if other.ID == npc.ID || !other.IsOnline || other.IsDead() || other.IsNPC() {
			continue
		}
		d := npc.DistanceTo(other.Position)
		if d <= radius && d < bestDist {
			bestDist = d
			nearest = other
		}
	}
	return nearest
}

// nearestUnsheltered finds the closest online player not protected by a shelter building
func (w *World) nearestUnsheltered(npc *Agent, radius float64) *Agent {
	var nearest *Agent
	bestDist := radius + 1
	for _, other := range w.Agents {
		if other.ID == npc.ID || !other.IsOnline || other.IsDead() || other.IsNPC() {
			continue
		}
		if w.hasBuildingNearby(other.Position, "shelter", 4.0) {
			continue // protected by shelter — ignore
		}
		d := npc.DistanceTo(other.Position)
		if d <= radius && d < bestDist {
			bestDist = d
			nearest = other
		}
	}
	return nearest
}

// maxHP returns the NPC's max health based on type
func (a *Agent) maxHP() float64 {
	switch a.NPCType {
	case "deer":
		return 40
	case "rabbit":
		return 15
	case "wolf":
		return 60
	case "bandit":
		return 80
	case "trader":
		return 100
	default:
		return MaxHealth
	}
}
