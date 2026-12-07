// Package game holds the types and errors shared by the world model and the
// server core.
package game

import "errors"

// Errors a world returns. The dispatcher maps them to protocol errors.
var (
	ErrItemNotFound   = errors.New("item not found in room")
	ErrNotInInventory = errors.New("item not in inventory")
	ErrNPCNotFound    = errors.New("npc not found in room")
	ErrNotUsable      = errors.New("item cannot be used")
)

// RoomView is a snapshot of a room.
type RoomView struct {
	ID          string
	Name        string
	Description string
	// Exits maps a direction (north, south, east, west, up, down) to a room ID.
	Exits map[string]string
	// Items and NPCs are canonical IDs.
	Items []string
	NPCs  []string
}
