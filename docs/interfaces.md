# Interface contracts

Implements `DEVELOPMENT_PLAN.md` §5. Code against these; announce a change
before making it.

## World

`server/world.World` is the game world: `Room`, `Take`, `Drop`, `Inventory`,
`Talk`, `RemovePlayer` for the basic commands, and `FindNPC`,
`SetNPCDefeated`, `AttackBonus`, `UseItem`, `Count`, `Give`, `Consume`, `Quest`, `QuestsFrom` for
combat and quests. Its sentinel errors live in `server/game`.
`server/demoworld` is a small world of the same type for the integration tests.

`server/combat.Engine` holds HP and fights: `Attack`, `Defend`, `Flee`, `Rest`,
`Use`, `Restore`, `Status`, `InCombat`, `Remove`; see `docs/combat.md`. It is safe
for concurrent use. Kills reach the dispatcher as `combat.EventVictory` in
`Router.onCombat`. `server/quest.System` holds quest progress and is not safe for
concurrent use: the router runs one command at a time.

## Event hub (provided by Ivan)

`server/events.Hub` tracks every player's room and group and delivers events.
Game logic notifies players through `Hub.Send`, `Hub.SendRoom` and
`Hub.Companions`, so that audiences stay consistent. Delivery never blocks.

## Logger (provided by Ivan)

`server/logging.Logger`: `Info`, `Warn`, `Error(event string, keyvals...)`.
One JSON object per line with `time`, `level`, `event` and the given fields.
Use `player` as the key for the acting player. Events already used:
see README "Server Logging".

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
