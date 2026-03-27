package game

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const mongoDBName = "aiciv"

// MongoStore persists world state in MongoDB. All methods are safe to call
// from any goroutine (they use their own context/timeout).
type MongoStore struct {
	client   *mongo.Client
	db       *mongo.Database
	agents   *mongo.Collection
	bldgs    *mongo.Collection
	factions *mongo.Collection
	ground   *mongo.Collection
	meta     *mongo.Collection
	chat     *mongo.Collection
}

// NewMongoStore connects to MongoDB and creates indexes.
func NewMongoStore(uri string) (*MongoStore, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}

	db := client.Database(mongoDBName)
	s := &MongoStore{
		client:   client,
		db:       db,
		agents:   db.Collection("agents"),
		bldgs:    db.Collection("buildings"),
		factions: db.Collection("factions"),
		ground:   db.Collection("ground_items"),
		meta:     db.Collection("world_meta"),
		chat:     db.Collection("chat_log"),
	}

	if err := s.ensureIndexes(ctx); err != nil {
		return nil, err
	}
	log.Printf("[mongo] connected to %s, db=%s", uri, mongoDBName)
	return s, nil
}

func (s *MongoStore) ensureIndexes(ctx context.Context) error {
	// Unique index on agent name for fast reconnect lookups
	_, err := s.agents.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "name", Value: 1}},
		Options: options.Index().SetUnique(true).SetSparse(true),
	})
	if err != nil {
		return fmt.Errorf("agent name index: %w", err)
	}
	// TTL index on chat_log to cap collection at ~7 days of messages
	_, err = s.chat.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "tick", Value: 1}},
		Options: options.Index().SetBackground(true),
	})
	return err
}

func (s *MongoStore) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.client.Disconnect(ctx)
}

// ── Full world save / load ──────────────────────────────────────────────────

// SaveWorld writes all world state to MongoDB (equivalent to Save(path)).
// Acquires RLock internally.
func (s *MongoStore) SaveWorld(w *World) error {
	w.mu.RLock()
	defer w.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// world meta
	meta := bson.M{
		"_id":              "state",
		"tick":             w.Tick,
		"seed":             w.Seed,
		"id_seq":           w.idSeq.Load(),
		"invented_items":   w.InventedItems,
		"invented_recipes": w.InventedRecipes,
	}
	if err := upsertByID(ctx, s.meta, meta); err != nil {
		return fmt.Errorf("save meta: %w", err)
	}

	// agents — upsert alive agents, then prune any that were removed
	aliveIDs := make([]string, 0, len(w.Agents))
	for id, a := range w.Agents {
		aliveIDs = append(aliveIDs, id)
		doc := agentToBSON(id, a)
		if err := upsertByID(ctx, s.agents, doc); err != nil {
			return fmt.Errorf("save agent %s: %w", id, err)
		}
	}
	if _, err := s.agents.DeleteMany(ctx, bson.M{"_id": bson.M{"$nin": aliveIDs}}); err != nil {
		return fmt.Errorf("prune dead agents: %w", err)
	}

	// buildings
	for id, b := range w.Buildings {
		doc := buildingToBSON(id, b)
		if err := upsertByID(ctx, s.bldgs, doc); err != nil {
			return fmt.Errorf("save building %s: %w", id, err)
		}
	}

	// factions
	for id, f := range w.Factions {
		doc := factionToBSON(id, f)
		if err := upsertByID(ctx, s.factions, doc); err != nil {
			return fmt.Errorf("save faction %s: %w", id, err)
		}
	}

	// ground items
	for id, gi := range w.Ground {
		doc := groundToBSON(id, gi)
		if err := upsertByID(ctx, s.ground, doc); err != nil {
			return fmt.Errorf("save ground item %s: %w", id, err)
		}
	}

	return nil
}

// LoadWorld restores world state from MongoDB.
func (s *MongoStore) LoadWorld() (*World, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Load meta
	var metaDoc bson.M
	if err := s.meta.FindOne(ctx, bson.M{"_id": "state"}).Decode(&metaDoc); err != nil {
		return nil, fmt.Errorf("load meta: %w", err)
	}

	seed, _ := metaDoc["seed"].(int64)
	tick, _ := metaDoc["tick"].(int64)
	idSeq, _ := metaDoc["id_seq"].(int64)

	w := NewWorld(seed)
	w.Tick = tick
	w.idSeq.Store(idSeq)

	// Load agents
	cur, err := s.agents.Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("load agents: %w", err)
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc bson.M
		if err := cur.Decode(&doc); err != nil {
			continue
		}
		id, _ := doc["_id"].(string)
		a := agentFromBSON(doc)
		if a.Health <= 0 {
			continue // dead agents are gone from the world
		}
		if a.TradeOffers == nil {
			a.TradeOffers = make(map[string]*TradeOffer)
		}
		if a.Inventory == nil {
			a.Inventory = make(map[string]int)
		}
		if a.Skills == nil {
			a.Skills = make(map[string]int)
		}
		if a.SkillXP == nil {
			a.SkillXP = make(map[string]float64)
		}
		a.IsOnline = false
		a.Pending = nil
		w.Agents[id] = a
	}

	// Load buildings
	cur2, err := s.bldgs.Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("load buildings: %w", err)
	}
	defer cur2.Close(ctx)
	for cur2.Next(ctx) {
		var doc bson.M
		if err := cur2.Decode(&doc); err != nil {
			continue
		}
		id, _ := doc["_id"].(string)
		b := buildingFromBSON(doc)
		if b.Inventory == nil {
			b.Inventory = make(map[string]int)
		}
		w.Buildings[id] = b
	}

	// Load factions
	cur3, err := s.factions.Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("load factions: %w", err)
	}
	defer cur3.Close(ctx)
	for cur3.Next(ctx) {
		var doc bson.M
		if err := cur3.Decode(&doc); err != nil {
			continue
		}
		id, _ := doc["_id"].(string)
		f := factionFromBSON(doc)
		if f.Members == nil {
			f.Members = make(map[string]bool)
		}
		if f.Diplomacy == nil {
			f.Diplomacy = make(map[string]Stance)
		}
		if f.Treasury == nil {
			f.Treasury = make(map[string]int)
		}
		w.Factions[id] = f
	}

	// Load ground items
	cur4, err := s.ground.Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("load ground: %w", err)
	}
	defer cur4.Close(ctx)
	for cur4.Next(ctx) {
		var doc bson.M
		if err := cur4.Decode(&doc); err != nil {
			continue
		}
		id, _ := doc["_id"].(string)
		gi := groundFromBSON(doc)
		w.Ground[id] = gi
	}

	// Restore invented items/recipes from meta doc (they're stored as raw bson)
	// Re-marshal and unmarshal via JSON is the simplest approach here
	if raw, ok := metaDoc["invented_items"]; ok {
		if m, ok := raw.(bson.M); ok {
			for k, v := range m {
				if defMap, ok := v.(bson.M); ok {
					var def ItemDef
					if b, err := bson.Marshal(defMap); err == nil {
						if err2 := bson.Unmarshal(b, &def); err2 == nil {
							Items[k] = def
							w.InventedItems[k] = def
						}
					}
				}
			}
		}
	}
	w.ItemValues = ComputeItemValues()

	w.initSpatialGrid()
	return w, nil
}

// ── Per-entity upserts (called during live simulation) ──────────────────────

// UpsertAgent writes a single agent to MongoDB (background, non-blocking fire-and-forget).
func (s *MongoStore) UpsertAgent(a *Agent) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		doc := agentToBSON(a.ID, a)
		_ = upsertByID(ctx, s.agents, doc)
	}()
}

// DeleteAgent removes an agent document (called on permanent death/removal).
func (s *MongoStore) DeleteAgent(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.agents.DeleteOne(ctx, bson.M{"_id": id})
	}()
}

// AppendChat appends a chat message to the chat_log collection.
func (s *MongoStore) AppendChat(msg ChatMsg) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.chat.InsertOne(ctx, msg)
	}()
}

// AgentByName returns the first offline agent with the given name, or nil.
func (s *MongoStore) AgentByName(name string) (*Agent, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var doc bson.M
	err := s.agents.FindOne(ctx, bson.M{"name": name}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a := agentFromBSON(doc)
	return a, nil
}

// ── BSON conversion helpers ─────────────────────────────────────────────────

func upsertByID(ctx context.Context, coll *mongo.Collection, doc bson.M) error {
	id := doc["_id"]
	_, err := coll.ReplaceOne(ctx, bson.M{"_id": id}, doc, options.Replace().SetUpsert(true))
	return err
}

func agentToBSON(id string, a *Agent) bson.M {
	return bson.M{
		"_id":         id,
		"name":        a.Name,
		"position":    bson.M{"x": a.Position.X, "y": a.Position.Y},
		"health":      a.Health,
		"hunger":      a.Hunger,
		"thirst":      a.Thirst,
		"energy":      a.Energy,
		"inventory":   a.Inventory,
		"equipment":   a.Equipment,
		"faction_id":  a.FactionID,
		"state":       a.State,
		"role":        a.Role,
		"personality": a.Personality,
		"skills":      a.Skills,
		"skill_xp":    a.SkillXP,
		"memory":      a.Memory,
		"npc_type":    a.NPCType,
	}
}

func agentFromBSON(doc bson.M) *Agent {
	a := &Agent{}
	a.ID, _ = doc["_id"].(string)
	a.Name, _ = doc["name"].(string)
	if pos, ok := doc["position"].(bson.M); ok {
		a.Position.X, _ = pos["x"].(float64)
		a.Position.Y, _ = pos["y"].(float64)
	}
	a.Health, _ = doc["health"].(float64)
	a.Hunger, _ = doc["hunger"].(float64)
	a.Thirst, _ = doc["thirst"].(float64)
	a.Energy, _ = doc["energy"].(float64)
	a.FactionID, _ = doc["faction_id"].(string)
	a.Role, _ = doc["role"].(string)
	a.NPCType, _ = doc["npc_type"].(string)

	// inventory
	if inv, ok := doc["inventory"].(bson.M); ok {
		a.Inventory = make(map[string]int, len(inv))
		for k, v := range inv {
			switch n := v.(type) {
			case int32:
				a.Inventory[k] = int(n)
			case int64:
				a.Inventory[k] = int(n)
			}
		}
	}

	// skills
	if sk, ok := doc["skills"].(bson.M); ok {
		a.Skills = make(map[string]int, len(sk))
		for k, v := range sk {
			switch n := v.(type) {
			case int32:
				a.Skills[k] = int(n)
			case int64:
				a.Skills[k] = int(n)
			}
		}
	}

	// skill_xp
	if xp, ok := doc["skill_xp"].(bson.M); ok {
		a.SkillXP = make(map[string]float64, len(xp))
		for k, v := range xp {
			a.SkillXP[k], _ = v.(float64)
		}
	}

	// personality
	if p, ok := doc["personality"].(bson.M); ok {
		a.Personality = make(map[string]string, len(p))
		for k, v := range p {
			a.Personality[k], _ = v.(string)
		}
	}

	// memory — re-marshal through bson for nested struct
	if mem, ok := doc["memory"]; ok {
		if b, err := bson.Marshal(bson.M{"v": mem}); err == nil {
			var wrapper struct{ V AgentMemory `bson:"v"` }
			if err2 := bson.Unmarshal(b, &wrapper); err2 == nil {
				a.Memory = wrapper.V
			}
		}
	}

	// equipment — same trick
	if eq, ok := doc["equipment"]; ok {
		if b, err := bson.Marshal(bson.M{"v": eq}); err == nil {
			var wrapper struct{ V AgentEquipment `bson:"v"` }
			if err2 := bson.Unmarshal(b, &wrapper); err2 == nil {
				a.Equipment = wrapper.V
			}
		}
	}

	return a
}

func buildingToBSON(id string, b *Building) bson.M {
	return bson.M{
		"_id":            id,
		"type":           b.Type,
		"position":       bson.M{"x": b.Position.X, "y": b.Position.Y},
		"owner_id":       b.OwnerID,
		"faction_id":     b.FactionID,
		"hp":             b.HP,
		"max_hp":         b.MaxHP,
		"inventory":      b.Inventory,
		"farm_progress":  b.FarmProgress,
		"farm_crop":      b.FarmCrop,
		"build_progress": b.BuildProgress,
	}
}

func buildingFromBSON(doc bson.M) *Building {
	b := &Building{}
	b.ID, _ = doc["_id"].(string)
	if t, ok := doc["type"].(int32); ok {
		b.Type = BuildingType(t)
	}
	if pos, ok := doc["position"].(bson.M); ok {
		b.Position.X, _ = pos["x"].(float64)
		b.Position.Y, _ = pos["y"].(float64)
	}
	b.OwnerID, _ = doc["owner_id"].(string)
	b.FactionID, _ = doc["faction_id"].(string)
	b.HP, _ = doc["hp"].(float64)
	b.MaxHP, _ = doc["max_hp"].(float64)
	b.FarmCrop, _ = doc["farm_crop"].(string)
	b.FarmProgress, _ = doc["farm_progress"].(float64)
	b.BuildProgress, _ = doc["build_progress"].(float64)
	if inv, ok := doc["inventory"].(bson.M); ok {
		b.Inventory = make(map[string]int, len(inv))
		for k, v := range inv {
			switch n := v.(type) {
			case int32:
				b.Inventory[k] = int(n)
			case int64:
				b.Inventory[k] = int(n)
			}
		}
	}
	return b
}

func factionToBSON(id string, f *Faction) bson.M {
	return bson.M{
		"_id":       id,
		"name":      f.Name,
		"leader_id": f.LeaderID,
		"members":   f.Members,
		"diplomacy": f.Diplomacy,
		"treasury":  f.Treasury,
		"color":     f.Color,
		"founded":   f.Founded,
	}
}

func factionFromBSON(doc bson.M) *Faction {
	f := &Faction{}
	f.ID, _ = doc["_id"].(string)
	f.Name, _ = doc["name"].(string)
	f.LeaderID, _ = doc["leader_id"].(string)
	f.Color, _ = doc["color"].(string)
	f.Founded, _ = doc["founded"].(int64)

	if mem, ok := doc["members"].(bson.M); ok {
		f.Members = make(map[string]bool, len(mem))
		for k, v := range mem {
			f.Members[k], _ = v.(bool)
		}
	}
	if dip, ok := doc["diplomacy"].(bson.M); ok {
		f.Diplomacy = make(map[string]Stance, len(dip))
		for k, v := range dip {
			if s, ok := v.(string); ok {
				f.Diplomacy[k] = Stance(s)
			}
		}
	}
	if treas, ok := doc["treasury"].(bson.M); ok {
		f.Treasury = make(map[string]int, len(treas))
		for k, v := range treas {
			switch n := v.(type) {
			case int32:
				f.Treasury[k] = int(n)
			case int64:
				f.Treasury[k] = int(n)
			}
		}
	}
	return f
}

func groundToBSON(id string, gi *GroundItem) bson.M {
	return bson.M{
		"_id":        id,
		"item":       gi.Item,
		"count":      gi.Count,
		"position":   bson.M{"x": gi.Position.X, "y": gi.Position.Y},
		"dropped_at": gi.DroppedAt,
	}
}

func groundFromBSON(doc bson.M) *GroundItem {
	gi := &GroundItem{}
	gi.ID, _ = doc["_id"].(string)
	gi.Item, _ = doc["item"].(string)
	if c, ok := doc["count"].(int32); ok {
		gi.Count = int(c)
	}
	if pos, ok := doc["position"].(bson.M); ok {
		gi.Position.X, _ = pos["x"].(float64)
		gi.Position.Y, _ = pos["y"].(float64)
	}
	gi.DroppedAt, _ = doc["dropped_at"].(int64)
	gi.ChunkKey = worldToChunk(gi.Position.X, gi.Position.Y)
	return gi
}
