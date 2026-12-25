// Package combat implements the combat system.
//
// Combat is turn-based: every combat command of a player is one round against
// the enemy they are engaged with. Initiative is rolled once, when the fight
// starts, and decides who strikes first in every round. Enemies only fight
// back; they never attack first.
//
// Several players may fight the same enemy. Its HP is shared, each player has
// their own engagement, and it counter-attacks only the player who acted.
//
// Owner: Ivan.
package combat
