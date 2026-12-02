// Package demoworld is a small hard-coded world that implements game.World. It
// lets the server, the clients and the tests run before the real YAML loader
// (User2) exists. It is not the deliverable world.
package demoworld

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/ewanpy00/AnswerProtocol/server/game"
)

type room struct {
	name, description string
	exits             map[string]string
}

type item struct {
	name string
	room string // where the item lies; empty while held
	held string // holder; empty while lying in a room
}

type npc struct {
	name, dialogue, room string
}

// World is a four-room loop with two items and one NPC.
type World struct {
	mu    sync.Mutex
	rooms map[string]room
	items map[string]*item
	npcs  map[string]npc
}

// New returns a fresh demo world.
func New() *World {
	return &World{
		rooms: map[string]room{
			"loc.square": {"Village Square", "A bustling square with cobblestone paths.",
				map[string]string{"north": "loc.tavern", "east": "loc.market"}},
			"loc.tavern": {"The Prancing Pony", "A cozy tavern filled with warmth.",
				map[string]string{"south": "loc.square", "east": "loc.garden"}},
			"loc.garden": {"Herb Garden", "Rows of fragrant herbs behind the tavern.",
				map[string]string{"west": "loc.tavern", "south": "loc.market"}},
			"loc.market": {"Market", "Stalls piled with goods.",
				map[string]string{"north": "loc.garden", "west": "loc.square"}},
		},
		items: map[string]*item{
			"item.herbs": {name: "Healing Herbs", room: "loc.garden"},
			"item.bread": {name: "Loaf of Bread", room: "loc.market"},
		},
		npcs: map[string]npc{
			"npc.guard": {"Village Guard", "Stay safe, traveler.", "loc.square"},
		},
	}
}

// SpawnRoom implements game.World.
func (w *World) SpawnRoom() string { return "loc.square" }

// Room implements game.World.
func (w *World) Room(id string) (game.RoomView, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	r, ok := w.rooms[id]
	if !ok {
		return game.RoomView{}, false
	}
	v := game.RoomView{
		ID: id, Name: r.name, Description: r.description,
		Exits: maps.Clone(r.exits), Items: []string{}, NPCs: []string{},
	}
	for itemID, it := range w.items {
		if it.room == id {
			v.Items = append(v.Items, itemID)
		}
	}
	for npcID, n := range w.npcs {
		if n.room == id {
			v.NPCs = append(v.NPCs, npcID)
		}
	}
	slices.Sort(v.Items)
	slices.Sort(v.NPCs)
	return v, true
}

// Take implements game.World.
func (w *World) Take(player, roomID, ref string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, it := range w.items {
		if it.room == roomID && matches(ref, id, it.name) {
			it.room, it.held = "", player
			return id, nil
		}
	}
	return "", game.ErrItemNotFound
}

// Drop implements game.World.
func (w *World) Drop(player, roomID, ref string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, it := range w.items {
		if it.held == player && matches(ref, id, it.name) {
			it.room, it.held = roomID, ""
			return id, nil
		}
	}
	return "", game.ErrNotInInventory
}

// Inventory implements game.World.
func (w *World) Inventory(player string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	ids := []string{}
	for id, it := range w.items {
		if it.held == player {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// Talk implements game.World.
func (w *World) Talk(roomID, ref string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, n := range w.npcs {
		if n.room == roomID && matches(ref, id, n.name) {
			return n.dialogue, nil
		}
	}
	return "", game.ErrNPCNotFound
}

// RemovePlayer implements game.World.
func (w *World) RemovePlayer(player, roomID string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	released := []string{}
	for id, it := range w.items {
		if it.held == player {
			it.room, it.held = roomID, ""
			released = append(released, id)
		}
	}
	slices.Sort(released)
	return released
}

// matches compares a reference with an ID ("item.herbs"), the ID without its
// prefix ("herbs") and the display name ("Healing Herbs"), ignoring case and
// repeated spaces.
func matches(ref, id, name string) bool {
	ref = strings.Join(strings.Fields(ref), " ")
	_, short, _ := strings.Cut(id, ".")
	return strings.EqualFold(ref, id) || strings.EqualFold(ref, short) || strings.EqualFold(ref, name)
}
