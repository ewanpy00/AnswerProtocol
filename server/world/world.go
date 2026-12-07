package world

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ewanpy00/AnswerProtocol/server/game"
)

// Prefixes of canonical IDs on the wire.
const (
	roomPrefix = "loc."
	itemPrefix = "item."
	npcPrefix  = "npc."
)

// Role is what an NPC does in the game.
type Role string

// NPC roles.
const (
	RoleDialogue   Role = "dialogue"
	RoleQuestGiver Role = "quest_giver"
	RoleEnemy      Role = "enemy"
)

// ObjectiveType is the kind of task a quest sets.
type ObjectiveType string

// Quest objective types.
const (
	ObjectiveFetch   ObjectiveType = "fetch"   // bring Count items of type Item to the giver
	ObjectiveDefeat  ObjectiveType = "defeat"  // defeat an NPC of type NPC
	ObjectiveDeliver ObjectiveType = "deliver" // bring an item of type Item to the NPC type To
)

// ItemType describes a kind of item. Every item in the game is an instance of
// one.
type ItemType struct {
	Key         string // "herb"
	Name        string // "Healing Herb"
	Description string
	Obtainable  bool
	AttackBonus int
	Heal        int
}

// NPC is an NPC instance with the data of its type.
type NPC struct {
	ID          string // "npc.wolf", "npc.wolf.2"
	Type        string // "wolf"
	Room        string // "loc.den"
	Name        string
	Description string
	Role        Role
	HP          int // current HP; enemies only
	MaxHP       int // enemies only
	Attack      int // enemies only
	Heals       bool
}

// Quest is a quest definition. Giver, Objective.NPC and Objective.To are NPC
// type keys; Objective.Item and Reward are item type keys.
type Quest struct {
	ID          string // "fetch_herbs", the quest_id of the RFC
	Name        string
	Description string
	Giver       string
	Objective   Objective
	Reward      string
}

// Objective is what a quest asks the player to do.
type Objective struct {
	Type  ObjectiveType
	Item  string
	Count int // fetch only; at least 1
	NPC   string
	To    string
}

type room struct {
	name, description string
	exits             map[string]string // direction → room ID
}

// item is one unique item instance. Exactly one of room and holder is set.
type item struct {
	kind   string
	room   string
	holder string
	home   string    // spawn room; empty for quest rewards
	away   time.Time // a used or handed-in item is hidden until then
}

type npc struct {
	kind string
	room string
	line int // next dialogue line
	hp   int
	away time.Time // a defeated enemy is gone until then
}

// World is the game world loaded from a YAML file. It implements game.World;
// all methods are safe for concurrent use.
type World struct {
	// Static data, never changed after build.
	name    string
	start   string
	respawn string
	rooms   map[string]room
	types   map[string]ItemType
	npcDefs map[string]npcDef
	quests  map[string]Quest

	mu    sync.Mutex
	now   func() time.Time
	items map[string]*item // by instance ID
	npcs  map[string]*npc  // by instance ID
}

// Delays before something that left the game comes back.
const (
	itemRespawn         = 30 * time.Second
	defaultEnemyRespawn = 30 * time.Second
)

// build turns a validated file into a world.
func build(f *file) *World {
	w := &World{
		name:    f.World.Name,
		start:   roomPrefix + f.World.Start,
		respawn: roomPrefix + f.World.Respawn,
		rooms:   map[string]room{},
		types:   map[string]ItemType{},
		npcDefs: f.NPCs,
		quests:  map[string]Quest{},
		items:   map[string]*item{},
		npcs:    map[string]*npc{},
		now:     time.Now,
	}
	for key, it := range f.Items {
		w.types[key] = ItemType{
			Key: key, Name: it.Name, Description: it.Description, Obtainable: it.Obtainable,
			AttackBonus: it.AttackBonus, Heal: it.Heal,
		}
	}
	// Rooms in key order, so instance numbers do not depend on map order.
	for _, key := range sortedKeys(f.Locations) {
		l := f.Locations[key]
		id := roomPrefix + key
		exits := map[string]string{}
		for dir, target := range l.Exits {
			exits[dir] = roomPrefix + target
		}
		w.rooms[id] = room{name: l.Name, description: l.Description, exits: exits}
		for _, kind := range l.Items {
			w.items[newID(itemPrefix+kind, w.items)] = &item{kind: kind, room: id, home: id}
		}
		for _, kind := range l.NPCs {
			w.npcs[newID(npcPrefix+kind, w.npcs)] = &npc{kind: kind, room: id, hp: f.NPCs[kind].Stats.HP}
		}
	}
	for key, q := range f.Quests {
		o := q.Objective
		count := 0
		if ObjectiveType(o.Type) == ObjectiveFetch {
			count = max(o.Count, 1)
		}
		w.quests[key] = Quest{
			ID: key, Name: q.Name, Description: q.Description, Giver: q.Giver, Reward: q.Reward,
			Objective: Objective{Type: ObjectiveType(o.Type), Item: o.Item, Count: count, NPC: o.NPC, To: o.To},
		}
	}
	return w
}

// newID returns base if it is free, otherwise base.2, base.3 and so on.
func newID[V any](base string, taken map[string]V) string {
	if _, ok := taken[base]; !ok {
		return base
	}
	for n := 2; ; n++ {
		id := base + "." + strconv.Itoa(n)
		if _, ok := taken[id]; !ok {
			return id
		}
	}
}

// Name returns the name of the world.
func (w *World) Name() string { return w.name }

// SpawnRoom implements game.World.
func (w *World) SpawnRoom() string { return w.start }

// SafeRoom returns the room where defeated players respawn. No enemy is there.
func (w *World) SafeRoom() string { return w.respawn }

// Room implements game.World.
func (w *World) Room(id string) (game.RoomView, bool) {
	r, ok := w.rooms[id]
	if !ok {
		return game.RoomView{}, false
	}
	v := game.RoomView{
		ID: id, Name: r.name, Description: r.description,
		Exits: maps.Clone(r.exits), Items: []string{}, NPCs: []string{},
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for itemID, it := range w.items {
		if it.room == id && w.present(it.away) {
			v.Items = append(v.Items, itemID)
		}
	}
	for npcID, n := range w.npcs {
		if n.room == id && w.present(n.away) {
			v.NPCs = append(v.NPCs, npcID)
		}
	}
	slices.Sort(v.Items)
	slices.Sort(v.NPCs)
	return v, true
}

// Take implements game.World. The lock makes the move atomic, so of several
// players taking the same item only one succeeds.
func (w *World) Take(player, roomID, ref string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.findItem(ref, func(it *item) bool { return it.room == roomID && w.present(it.away) })
	if !ok {
		return "", game.ErrItemNotFound
	}
	it := w.items[id]
	it.room, it.holder = "", player
	return id, nil
}

// Drop implements game.World.
func (w *World) Drop(player, roomID, ref string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.findItem(ref, func(it *item) bool { return it.holder == player })
	if !ok {
		return "", game.ErrNotInInventory
	}
	it := w.items[id]
	it.room, it.holder = roomID, ""
	return id, nil
}

// Inventory implements game.World.
func (w *World) Inventory(player string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.heldBy(player, "")
}

// Talk implements game.World. Each call returns the NPC's next dialogue line,
// starting again after the last one.
func (w *World) Talk(roomID, ref string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.findNPC(roomID, ref)
	if !ok {
		return "", game.ErrNPCNotFound
	}
	n := w.npcs[id]
	lines := w.npcDefs[n.kind].Dialogue
	line := lines[n.line%len(lines)]
	n.line = (n.line + 1) % len(lines)
	return line, nil
}

// RemovePlayer implements game.World.
func (w *World) RemovePlayer(player, roomID string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	released := w.heldBy(player, "")
	for _, id := range released {
		it := w.items[id]
		it.room, it.holder = roomID, ""
	}
	return released
}

// FindNPC returns the NPC in the room that ref names, for ATTACK and QUEST.
func (w *World) FindNPC(roomID, ref string) (NPC, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.findNPC(roomID, ref)
	if !ok {
		return NPC{}, game.ErrNPCNotFound
	}
	return w.snapshot(id), nil
}

// NPCAt returns the NPC with the instance ID if it is alive in the room.
func (w *World) NPCAt(roomID, npcID string) (NPC, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, ok := w.npcs[npcID]
	if !ok || n.room != roomID || !w.present(n.away) {
		return NPC{}, false
	}
	return w.snapshot(npcID), true
}

// snapshot copies the state of an NPC. The caller holds the lock.
func (w *World) snapshot(id string) NPC {
	n := w.npcs[id]
	def := w.npcDefs[n.kind]
	return NPC{
		ID: id, Type: n.kind, Room: n.room, Name: def.Name, Description: def.Description,
		Role: Role(def.Role), HP: n.hp, MaxHP: def.Stats.HP, Attack: def.Stats.Attack, Heals: def.Heals,
	}
}

// Damage takes HP from an enemy and returns what is left. At 0 the enemy
// leaves the world; it returns with full HP after its respawn delay.
func (w *World) Damage(npcID string, damage int) (left int, killed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, ok := w.npcs[npcID]
	if !ok || !w.present(n.away) {
		return 0, false
	}
	n.hp -= damage
	if n.hp > 0 {
		return n.hp, false
	}
	def := w.npcDefs[n.kind]
	delay := defaultEnemyRespawn
	if def.Stats.Respawn > 0 {
		delay = time.Duration(def.Stats.Respawn) * time.Second
	}
	n.hp, n.away = def.Stats.HP, w.now().Add(delay)
	return 0, true
}

// AttackBonus returns the best attack bonus among the items the player holds.
func (w *World) AttackBonus(player string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	best := 0
	for _, id := range w.heldBy(player, "") {
		best = max(best, w.types[w.items[id].kind].AttackBonus)
	}
	return best
}

// Use consumes a held item that heals and returns its ID and healing power.
// The error is game.ErrNotInInventory or game.ErrNotUsable.
func (w *World) Use(player, ref string) (string, int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, ok := w.findItem(ref, func(it *item) bool { return it.holder == player })
	if !ok {
		return "", 0, game.ErrNotInInventory
	}
	heal := w.types[w.items[id].kind].Heal
	if heal == 0 {
		return "", 0, game.ErrNotUsable
	}
	w.retire(id)
	return id, heal, nil
}

// SetClock replaces the clock that drives respawns, for tests.
func (w *World) SetClock(now func() time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = now
}

// present reports whether something hidden until away is back. The caller
// holds the lock.
func (w *World) present(away time.Time) bool { return !w.now().Before(away) }

// retire takes an item out of a player's hands for good. An item that spawned
// in a room returns there later, so quests stay completable for everyone.
// The caller holds the lock.
func (w *World) retire(id string) {
	it := w.items[id]
	if it.home == "" {
		delete(w.items, id)
		return
	}
	it.room, it.holder, it.away = it.home, "", w.now().Add(itemRespawn)
}

// ItemType returns the type of an item instance.
func (w *World) ItemType(itemID string) (ItemType, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	it, ok := w.items[itemID]
	if !ok {
		return ItemType{}, false
	}
	return w.types[it.kind], true
}

// Count returns how many items of the type the player holds.
func (w *World) Count(player, kind string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.heldBy(player, kind))
}

// Give creates a new instance of the item type in the player's inventory, for
// quest rewards, and returns its ID.
func (w *World) Give(player, kind string) (string, error) {
	if _, ok := w.types[kind]; !ok {
		return "", fmt.Errorf("unknown item type %q", kind)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	id := newID(itemPrefix+kind, w.items)
	w.items[id] = &item{kind: kind, holder: player}
	return id, nil
}

// Consume removes n items of the type from the player's inventory, for quest
// hand-ins. Either all n are removed or, if the player holds fewer, none and
// the error wraps game.ErrNotInInventory.
func (w *World) Consume(player, kind string, n int) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	held := w.heldBy(player, kind)
	if len(held) < n {
		return nil, fmt.Errorf("%w: %d of %d %s", game.ErrNotInInventory, len(held), n, kind)
	}
	for _, id := range held[:n] {
		w.retire(id)
	}
	return held[:n], nil
}

// Quest returns the quest with the ID.
func (w *World) Quest(id string) (Quest, bool) {
	q, ok := w.quests[id]
	return q, ok
}

// Quests returns every quest, ordered by ID.
func (w *World) Quests() []Quest {
	out := make([]Quest, 0, len(w.quests))
	for _, id := range sortedKeys(w.quests) {
		out = append(out, w.quests[id])
	}
	return out
}

// QuestsFrom returns the quests the NPC type gives, ordered by ID.
func (w *World) QuestsFrom(npcType string) []Quest {
	var out []Quest
	for _, q := range w.Quests() {
		if q.Giver == npcType {
			out = append(out, q)
		}
	}
	return out
}

// Summary is the size of the world, for the start-up log.
type Summary struct {
	Rooms, ItemTypes, Items, NPCs, Quests int
}

// Summary returns the size of the world.
func (w *World) Summary() Summary {
	w.mu.Lock()
	defer w.mu.Unlock()
	return Summary{
		Rooms: len(w.rooms), ItemTypes: len(w.types), Items: len(w.items),
		NPCs: len(w.npcs), Quests: len(w.quests),
	}
}

// heldBy returns the sorted IDs of the player's items, of one type if kind is
// not empty. The caller holds the lock.
func (w *World) heldBy(player, kind string) []string {
	ids := []string{}
	for id, it := range w.items {
		if it.holder == player && (kind == "" || it.kind == kind) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, compareIDs)
	return ids
}

// findItem returns the item that ref names among those where ok holds. The
// caller holds the lock.
func (w *World) findItem(ref string, ok func(*item) bool) (string, bool) {
	var ids []string
	for id, it := range w.items {
		if ok(it) && refers(ref, id, itemPrefix, it.kind, w.types[it.kind].Name) {
			ids = append(ids, id)
		}
	}
	return pick(ref, ids)
}

// findNPC returns the NPC in the room that ref names. The caller holds the
// lock.
func (w *World) findNPC(roomID, ref string) (string, bool) {
	var ids []string
	for id, n := range w.npcs {
		if n.room == roomID && w.present(n.away) && refers(ref, id, npcPrefix, n.kind, w.npcDefs[n.kind].Name) {
			ids = append(ids, id)
		}
	}
	return pick(ref, ids)
}

// refers reports whether ref names an instance: by its own ID
// ("item.herb.2"), its type ID ("item.herb"), its type key ("herb") or its
// display name ("Healing Herb"). Case and repeated spaces are ignored.
func refers(ref, id, prefix, kind, name string) bool {
	ref = normalize(ref)
	return ref != "" && (ref == strings.ToLower(id) || ref == prefix+kind || ref == kind || ref == normalize(name))
}

// pick chooses among matching instances: the one whose ID was given exactly,
// otherwise the lowest-numbered one.
func pick(ref string, ids []string) (string, bool) {
	if len(ids) == 0 {
		return "", false
	}
	ref = normalize(ref)
	for _, id := range ids {
		if strings.ToLower(id) == ref {
			return id, true
		}
	}
	return slices.MinFunc(ids, compareIDs), true
}

// compareIDs orders "item.herb" before "item.herb.2" before "item.herb.10".
func compareIDs(a, b string) int {
	baseA, numA := splitID(a)
	baseB, numB := splitID(b)
	if c := strings.Compare(baseA, baseB); c != 0 {
		return c
	}
	return numA - numB
}

// splitID splits "item.herb.2" into "item.herb" and 2; "item.herb" is number 1.
func splitID(id string) (string, int) {
	i := strings.LastIndexByte(id, '.')
	if i > 0 {
		if n, err := strconv.Atoi(id[i+1:]); err == nil {
			return id[:i], n
		}
	}
	return id, 1
}
