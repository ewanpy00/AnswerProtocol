// Package world holds the world model, its YAML loader and its validator.
//
// Load reads a world file such as world/world.yaml, checks every reference,
// exit and quest, and returns a World that implements game.World. Items and
// NPCs are unique instances: "item.herb", then "item.herb.2" for a second herb.
// Extra methods (FindNPC, Give, Consume, Quests, SafeRoom) serve the combat and
// quest systems.
//
// Owner: mohhammo.
package world
