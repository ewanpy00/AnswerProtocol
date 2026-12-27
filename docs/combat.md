# Combat system

Implemented in `server/combat`; wire format in `docs/protocol-decisions.md`
(P6).

## Turns

Combat is turn-based and driven by the player: **each combat command is one
round** against one enemy. Nothing happens between commands, so a slow typist
is not punished and there are no timers to synchronise between clients.

- A fight starts with `ATTACK <enemy>`. Enemies never attack first.
- A player fights one enemy at a time, and cannot `MOVE` while fighting. The
  ways out are winning, `FLEE`, dying and disconnecting.

## Initiative

Rolled once, when the fight starts, and kept until it ends:

| Side | Roll |
|------|------|
| Player | 1–20, +2 |
| Enemy | 1–20, + its `initiative` |

The higher total strikes first in every `ATTACK` round; the player wins ties.
An enemy that strikes first can defeat the player before the player's blow.

## Damage

```
damage = max(1, attack - 2 + random(0..4))     # attack ± 2
damage × 2 with a 10% chance (critical hit)
```

- Player attack: 10, plus the best weapon bonus carried (Iron Sword: +5).
  Weapons do not add up.
- Enemy attack, HP and initiative come from the world file:

| Enemy | HP | Attack | Initiative |
|-------|----|--------|------------|
| Giant Rat | 12 | 3 | 4 |
| Grey Wolf | 30 | 6 | 3 |
| Restless Skeleton | 45 | 9 | 0 |

The three enemies are steps of difficulty: the rat falls in one or two hits,
the wolf in about three, the skeleton in about five and takes back close to
half of a full health bar.

## Commands

| Command | Effect |
|---------|--------|
| `ATTACK <enemy>` | One round: both sides hit, in initiative order |
| `STATUS` | HP, maximum HP, `healthy` / `wounded` / `combat` |
| `DEFEND` | No attack; the enemy does half damage (at least 1) and your next attack does half as much again |
| `FLEE` | 70% chance to end the fight; otherwise the enemy gets a free hit |
| `REST` | In the safe room (the chapel) and out of combat: back to full HP |
| `USE <item>` | Consumes a healing item (Healing Potion: +50 HP). In a fight it takes the round and the enemy hits afterwards |

`ATTACK` and `STATUS` are RFC commands; the others are extensions.

Why these: `DEFEND` gives a choice other than attacking again (less damage now,
a stronger blow next), `FLEE` makes a bad fight escapable at a risk, `REST`
guarantees recovery without any item (talking to
Brother Aldric in the chapel does the same), and `USE` gives the potion quest reward a
purpose.

## Death and respawn

At 0 HP the player is moved to the safe room with **50 HP**. They keep their
inventory. The validator guarantees that the safe room holds no enemy.

## Enemies

- Its HP is shared by everyone fighting it, so players can gang up. It
  counter-attacks only the player who acted.
- When nobody is fighting it any more (all fled, died or left) it recovers
  fully.
- A defeated enemy disappears from the room and respawns after **60 seconds**.
  Everyone who was fighting it is listed as a participant of the victory.

Player HP is not persisted: a player who reconnects starts at 100.

## Quests

`Router.onCombat` receives `combat.EventVictory` with `NPCType` (the key used
by quest objectives) and `Participants`. Everyone who fought the enemy, and the
acting player's group members in the room, get the "defeat" credit. That
function runs with the engine locked, so it must not call the engine or block.
