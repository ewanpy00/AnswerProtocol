# Interface contracts

Implements `DEVELOPMENT_PLAN.md` §5. Code against these; announce a change
before making it.

## World API (provided by Ivan, used by the dispatcher and the quest system)

Defined in `server/game/world.go` as the `game.World` interface:

| Method | Purpose |
|--------|---------|
| `SpawnRoom() string` | Start room of new players |
| `Room(id) (RoomView, bool)` | Snapshot: name, description, exits, item IDs, NPC IDs |
| `Take(player, room, ref) (itemID, error)` | Atomic move room → player; `game.ErrItemNotFound` |
| `Drop(player, room, ref) (itemID, error)` | Move player → room; `game.ErrNotInInventory` |
| `Inventory(player) []string` | Item IDs held by the player |
| `Talk(room, ref) (string, error)` | NPC dialogue; `game.ErrNPCNotFound` |
| `RemovePlayer(player, room) []string` | Put the player's items into the room on disconnect |

`ref` is an ID or a display name, case-insensitive, multi-word. Every method
must be safe for concurrent use. The dispatcher turns the sentinel errors into
protocol errors, so the world never formats wire text.

The implementation is `server/world`: `world.Load(path)` reads and validates
a YAML file (default `world/world.yaml`) and returns a `*world.World`. The server
refuses to start if validation fails. `-world demo` still selects
`server/demoworld`, the small hard-coded world the integration tests in `tests/`
are written against.

`*world.World` has extra methods for the combat and quest systems:

| Method | Purpose |
|--------|---------|
| `SafeRoom() string` | Respawn room; the validator guarantees no enemy is there |
| `FindNPC(room, ref) (NPC, error)` | NPC instance with type, role, HP and attack; `game.ErrNPCNotFound` |
| `ItemType(itemID) (ItemType, bool)` | Type of an item instance |
| `Count(player, type) int` | How many items of a type the player holds |
| `Give(player, type) (itemID, error)` | New instance in the inventory (quest reward) |
| `Consume(player, type, n) ([]itemID, error)` | Remove n items atomically, or none (quest hand-in) |
| `Quest(id)`, `Quests()`, `QuestsFrom(npcType)` | Quest definitions from the world file |
| `CheckRequirements() error` | Subject minimums (rooms, loop, branch, roles, items, quests) |

Not yet in the interface: `ATTACK` and `STATUS` (combat, Ivan) and `QUEST` and
`QUESTS` (quests, User2) currently answer `ERR 501 NOT_IMPLEMENTED`, and the
quest hooks (`Quest.OnEvent` on take, drop, kill, talk) still have to be called
from the handlers in `server/dispatch/handlers.go`.

## Event hub (provided by Ivan)

`server/events.Hub` tracks every player's room and group and delivers events.
Game logic that needs to notify players (combat results, quest completion)
adds a method there, for example `Hub.Room(name)` plus a send to the room, so
that audiences stay consistent. Delivery never blocks.

## Logger (provided by Ivan)

`server/logging.Logger`: `Info`, `Warn`, `Error(event string, keyvals...)`.
One JSON object per line with `time`, `level`, `event` and the given fields.
Use `player` as the key for the acting player. Events already used:
`item_taken`, `item_dropped`, `player_moved`, `group_*`, `npc_talk`. Ivan adds
`combat_*`, User2 adds `quest_*`.

## Client protocol library (provided by Ivan, used by both clients)

`client/protocol`:

```go
c, err := protocol.Connect("localhost:4242", "alice") // dial, greeting, CONNECT
resp, err := c.Send("LOOK")                            // waits for the response
ch, err := c.SendAsync("MOVE north")                   // does not wait
for ev := range c.Events() { /* ROOM / GLOBAL / GROUP / STATS events */ }
```

- `Response{OK, Data, Code, Message}`, `resp.JSON(&v)`, `resp.Err()`.
- `Event{Category, Type, Data, Raw}`; unknown lines arrive as category
  `UNKNOWN` so nothing is lost.
- Responses are paired with commands in order. `Events()` must be drained
  continuously (in the GUI: from a goroutine that hands updates to the UI
  thread), otherwise the connection stalls.
