package world

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Directions are the exit names MOVE accepts (docs/protocol-decisions.md, P4).
var Directions = []string{"north", "south", "east", "west", "up", "down"}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// validator collects every problem in a world file, so one run reports all of
// them instead of only the first.
type validator struct {
	f    *file
	errs []error
}

func (v *validator) errorf(format string, args ...any) {
	v.errs = append(v.errs, fmt.Errorf(format, args...))
}

// validate checks that the file describes a consistent, playable world: every
// reference resolves, every room can be reached from the start and left back
// to it, and every quest can be completed.
func validate(f *file) error {
	v := &validator{f: f}
	v.meta()
	for _, key := range sortedKeys(f.Locations) {
		v.location(key, f.Locations[key])
	}
	for _, key := range sortedKeys(f.Items) {
		v.item(key, f.Items[key])
	}
	for _, key := range sortedKeys(f.NPCs) {
		v.npc(key, f.NPCs[key])
	}
	for _, key := range sortedKeys(f.Quests) {
		v.quest(key, f.Quests[key])
	}
	v.uniqueNames()
	v.everythingUsed()
	if len(v.errs) == 0 {
		v.connectivity()
	}
	return errors.Join(v.errs...)
}

func (v *validator) meta() {
	if len(v.f.Locations) == 0 {
		v.errorf("locations: the world has no rooms")
	}
	if strings.TrimSpace(v.f.World.Name) == "" {
		v.errorf("world.name: missing")
	}
	v.roomRef("world.start", v.f.World.Start)
	if v.roomRef("world.respawn", v.f.World.Respawn) {
		for _, npc := range v.f.Locations[v.f.World.Respawn].NPCs {
			if def, ok := v.f.NPCs[npc]; ok && def.Role == string(RoleEnemy) {
				v.errorf("world.respawn: the safe room %q holds the enemy %q", v.f.World.Respawn, npc)
			}
		}
	}
}

// roomRef reports whether key names an existing room.
func (v *validator) roomRef(field, key string) bool {
	if key == "" {
		v.errorf("%s: missing", field)
		return false
	}
	if _, ok := v.f.Locations[key]; !ok {
		v.errorf("%s: unknown location %q", field, key)
		return false
	}
	return true
}

func (v *validator) location(key string, l location) {
	field := "locations." + key
	v.key(field, key)
	v.text(field+".name", l.Name)
	v.text(field+".description", l.Description)
	if len(l.Exits) == 0 {
		v.errorf("%s.exits: a room needs at least one exit", field)
	}
	for _, dir := range sortedKeys(l.Exits) {
		target := l.Exits[dir]
		if !slices.Contains(Directions, dir) {
			v.errorf("%s.exits: unknown direction %q (use %s)", field, dir, strings.Join(Directions, ", "))
			continue
		}
		if target == key {
			v.errorf("%s.exits.%s: leads back into the same room", field, dir)
			continue
		}
		v.roomRef(field+".exits."+dir, target)
	}
	for _, item := range l.Items {
		def, ok := v.f.Items[item]
		switch {
		case !ok:
			v.errorf("%s.items: unknown item %q", field, item)
		case !def.Obtainable:
			v.errorf("%s.items: %q is not obtainable, it can only be a quest reward", field, item)
		}
	}
	for _, npc := range l.NPCs {
		if _, ok := v.f.NPCs[npc]; !ok {
			v.errorf("%s.npcs: unknown npc %q", field, npc)
		}
	}
}

func (v *validator) item(key string, it itemDef) {
	field := "items." + key
	v.key(field, key)
	v.text(field+".name", it.Name)
	v.text(field+".description", it.Description)
	if it.AttackBonus < 0 || it.Heal < 0 {
		v.errorf("%s: attack_bonus and heal must not be negative", field)
	}
}

func (v *validator) npc(key string, n npcDef) {
	field := "npcs." + key
	v.key(field, key)
	v.text(field+".name", n.Name)
	v.text(field+".description", n.Description)
	switch Role(n.Role) {
	case RoleDialogue, RoleQuestGiver:
	case RoleEnemy:
		if n.Stats.HP <= 0 {
			v.errorf("%s.stats.hp: an enemy needs hp > 0", field)
		}
		if n.Stats.Attack <= 0 {
			v.errorf("%s.stats.attack: an enemy needs attack > 0", field)
		}
	default:
		v.errorf("%s.role: %q is not one of dialogue, quest_giver, enemy", field, n.Role)
	}
	if n.Stats.HP < 0 || n.Stats.Attack < 0 || n.Stats.Initiative < 0 {
		v.errorf("%s.stats: negative values", field)
	}
	if len(n.Dialogue) == 0 {
		v.errorf("%s.dialogue: at least one line is needed for TALK", field)
	}
	for i, line := range n.Dialogue {
		if strings.TrimSpace(line) == "" || strings.ContainsAny(line, "\r\n") {
			v.errorf("%s.dialogue[%d]: must be one non-empty line", field, i)
		}
	}
	if Role(n.Role) == RoleQuestGiver && !v.givesQuest(key) {
		v.errorf("%s: a quest_giver must give at least one quest", field)
	}
}

func (v *validator) givesQuest(npc string) bool {
	for _, q := range v.f.Quests {
		if q.Giver == npc {
			return true
		}
	}
	return false
}

func (v *validator) quest(key string, q questDef) {
	field := "quests." + key
	v.key(field, key)
	v.text(field+".name", q.Name)
	v.text(field+".description", q.Description)
	if def, ok := v.spawnedNPC(field+".giver", q.Giver); ok && Role(def.Role) != RoleQuestGiver {
		v.errorf("%s.giver: %q has role %s, not quest_giver", field, q.Giver, def.Role)
	}
	if q.Reward == "" {
		v.errorf("%s.reward: missing", field)
	} else if _, ok := v.f.Items[q.Reward]; !ok {
		v.errorf("%s.reward: unknown item %q", field, q.Reward)
	}

	o, of := q.Objective, field+".objective"
	switch ObjectiveType(o.Type) {
	case ObjectiveFetch:
		if o.Count < 0 {
			v.errorf("%s.count: must be positive", of)
		}
		if n, ok := v.spawnedItem(of+".item", o.Item); ok && n < max(o.Count, 1) {
			v.errorf("%s.count: needs %d %q but only %d spawn in the world", of, o.Count, o.Item, n)
		}
		v.unused(of, "npc", o.NPC)
		v.unused(of, "to", o.To)
	case ObjectiveDefeat:
		if def, ok := v.spawnedNPC(of+".npc", o.NPC); ok && Role(def.Role) != RoleEnemy {
			v.errorf("%s.npc: %q is not an enemy", of, o.NPC)
		}
		v.unused(of, "item", o.Item)
		v.unused(of, "to", o.To)
		v.unusedCount(of, o.Count)
	case ObjectiveDeliver:
		v.spawnedItem(of+".item", o.Item)
		v.spawnedNPC(of+".to", o.To)
		v.unused(of, "npc", o.NPC)
		v.unusedCount(of, o.Count)
	default:
		v.errorf("%s.type: %q is not one of fetch, defeat, deliver", of, o.Type)
	}
}

// spawnedItem checks that key is an item type placed in at least one room and
// returns how many instances spawn.
func (v *validator) spawnedItem(field, key string) (int, bool) {
	if key == "" {
		v.errorf("%s: missing", field)
		return 0, false
	}
	if _, ok := v.f.Items[key]; !ok {
		v.errorf("%s: unknown item %q", field, key)
		return 0, false
	}
	n := 0
	for _, l := range v.f.Locations {
		for _, it := range l.Items {
			if it == key {
				n++
			}
		}
	}
	if n == 0 {
		v.errorf("%s: %q does not spawn in any room", field, key)
		return 0, false
	}
	return n, true
}

// spawnedNPC checks that key is an NPC type present in at least one room.
func (v *validator) spawnedNPC(field, key string) (npcDef, bool) {
	if key == "" {
		v.errorf("%s: missing", field)
		return npcDef{}, false
	}
	def, ok := v.f.NPCs[key]
	if !ok {
		v.errorf("%s: unknown npc %q", field, key)
		return npcDef{}, false
	}
	for _, l := range v.f.Locations {
		if slices.Contains(l.NPCs, key) {
			return def, true
		}
	}
	v.errorf("%s: %q does not appear in any room", field, key)
	return npcDef{}, false
}

func (v *validator) unused(field, name, value string) {
	if value != "" {
		v.errorf("%s.%s: not used by this objective type", field, name)
	}
}

func (v *validator) unusedCount(field string, count int) {
	if count != 0 {
		v.errorf("%s.count: only fetch objectives have a count", field)
	}
}

func (v *validator) key(field, key string) {
	if !keyPattern.MatchString(key) {
		v.errorf("%s: key must match %s", field, keyPattern)
	}
}

func (v *validator) text(field, s string) {
	if strings.TrimSpace(s) == "" {
		v.errorf("%s: missing", field)
	}
}

// uniqueNames rejects two item types or two NPC types with the same display
// name: a TAKE or TALK by name would be ambiguous.
func (v *validator) uniqueNames() {
	seen := map[string]string{}
	for _, key := range sortedKeys(v.f.Items) {
		name := normalize(v.f.Items[key].Name)
		if other, ok := seen[name]; ok && name != "" {
			v.errorf("items.%s.name: same display name as items.%s", key, other)
		}
		seen[name] = key
	}
	seen = map[string]string{}
	for _, key := range sortedKeys(v.f.NPCs) {
		name := normalize(v.f.NPCs[key].Name)
		if other, ok := seen[name]; ok && name != "" {
			v.errorf("npcs.%s.name: same display name as npcs.%s", key, other)
		}
		seen[name] = key
	}
}

// everythingUsed flags definitions that never enter the game, which usually
// means a misspelt key somewhere else.
func (v *validator) everythingUsed() {
	used := map[string]bool{}
	npcs := map[string]bool{}
	for _, l := range v.f.Locations {
		for _, it := range l.Items {
			used[it] = true
		}
		for _, n := range l.NPCs {
			npcs[n] = true
		}
	}
	for _, q := range v.f.Quests {
		used[q.Reward] = true
	}
	for _, key := range sortedKeys(v.f.Items) {
		if !used[key] {
			v.errorf("items.%s: never spawns and is no quest reward", key)
		}
	}
	for _, key := range sortedKeys(v.f.NPCs) {
		if !npcs[key] {
			v.errorf("npcs.%s: does not appear in any room", key)
		}
	}
}

// connectivity requires every room to be reachable from the start and the
// start to be reachable from every room: no unreachable rooms and no rooms a
// player can enter but never leave.
func (v *validator) connectivity() {
	start := v.f.World.Start
	forward := reach(start, func(room string) []string {
		return slices.Collect(maps.Values(v.f.Locations[room].Exits))
	})
	backward := reach(start, func(room string) []string {
		var from []string
		for key, l := range v.f.Locations {
			if slices.Contains(slices.Collect(maps.Values(l.Exits)), room) {
				from = append(from, key)
			}
		}
		return from
	})
	for _, key := range sortedKeys(v.f.Locations) {
		if !forward[key] {
			v.errorf("locations.%s: cannot be reached from the start room %q", key, start)
		} else if !backward[key] {
			v.errorf("locations.%s: there is no way back to the start room %q", key, start)
		}
	}
}

// reach returns every node reachable from start.
func reach(start string, next func(string) []string) map[string]bool {
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, n := range next(node) {
			if !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return seen
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// normalize folds case and collapses whitespace, for comparing names.
func normalize(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}
