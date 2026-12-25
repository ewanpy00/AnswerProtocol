// Package game defines the contract between the server core and the world
// model. The dispatcher only talks to the world through World, so
// the real loader and the demo world are interchangeable.
package game

import "errors"

// Errors a World returns. The dispatcher maps them to protocol errors.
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

// World is the dynamic game world. All methods must be safe for concurrent use.
// References (ref) are either a canonical ID or a display name, compared
// without regard to case; display names may contain spaces.
type World interface {
	// SpawnRoom returns the room where new players start.
	SpawnRoom() string
	// Room returns a snapshot of the room, or false if it does not exist.
	Room(id string) (RoomView, bool)
	// Take moves an item from the room to the player. Two players can never
	// obtain the same item. It returns the item ID.
	Take(player, room, ref string) (string, error)
	// Drop moves an item from the player to the room. It returns the item ID.
	Drop(player, room, ref string) (string, error)
	// Inventory returns the IDs of the items held by the player.
	Inventory(player string) []string
	// Talk returns what the NPC in the room says.
	Talk(room, ref string) (string, error)
	// RemovePlayer puts everything the player holds into the room, for a player
	// who disconnects. It returns the IDs of the items released.
	RemovePlayer(player, room string) []string
}
