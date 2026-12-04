package world

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Minimum world size required by the subject (chapter V.1).
const (
	minRooms      = 8
	minRoles      = 3
	minItemTypes  = 4
	minObtainable = 2
	minQuests     = 2
)

// CheckRequirements reports where the world is smaller than the subject asks:
// at least 8 rooms forming a loop plus an optional branch, 3 NPC roles, 4 item
// types of which 2 can be found in the world, and 2 quests. A full circuit
// (every room reachable and left again) is already guaranteed by Parse.
//
// Load does not call it, so small worlds can still be used in tests.
func (w *World) CheckRequirements() error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if len(w.rooms) < minRooms {
		fail("%d rooms, at least %d required", len(w.rooms), minRooms)
	}
	links := w.links()
	edges := 0
	for _, n := range links {
		edges += len(n)
	}
	edges /= 2
	// The map is connected (Parse checks it), so it has a cycle exactly when
	// it has at least as many corridors as rooms.
	if edges < len(w.rooms) {
		fail("the map has no loop")
	}
	if !slices.ContainsFunc(slices.Collect(maps.Values(links)), func(n map[string]bool) bool { return len(n) == 1 }) {
		fail("the map has no optional branch (a dead-end side room)")
	}

	roles := map[Role]bool{}
	for _, def := range w.npcDefs {
		roles[Role(def.Role)] = true
	}
	if len(roles) < minRoles {
		fail("%d NPC roles, at least %d required", len(roles), minRoles)
	}

	if len(w.types) < minItemTypes {
		fail("%d item types, at least %d required", len(w.types), minItemTypes)
	}
	found := map[string]bool{}
	w.mu.Lock()
	for _, it := range w.items {
		found[it.kind] = true
	}
	w.mu.Unlock()
	if len(found) < minObtainable {
		fail("%d item types can be found in the world, at least %d required", len(found), minObtainable)
	}

	if len(w.quests) < minQuests {
		fail("%d quests, at least %d required", len(w.quests), minQuests)
	}
	return errors.Join(errs...)
}

// links returns, for every room, the rooms it shares a corridor with in either
// direction.
func (w *World) links() map[string]map[string]bool {
	links := map[string]map[string]bool{}
	for id := range w.rooms {
		links[id] = map[string]bool{}
	}
	for id, r := range w.rooms {
		for _, target := range r.exits {
			links[id][target] = true
			links[target][id] = true
		}
	}
	return links
}
