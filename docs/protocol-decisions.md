# Protocol decision log

Decisions for the points where RFC 42TAP is incomplete or inconsistent.
Numbering follows `DEVELOPMENT_PLAN.md` §4. A decision becomes **Accepted**
once both team members approve it; accepted ones go to README → "Protocol
Implementation".

Compatibility rule: our clients parse the strict RFC form first and treat every
extension below as optional, so they keep working with other groups' servers.

## P1 — `WHO` response (Accepted, Ivan)

The RFC says `OK players=<count>`; the subject example shows
`OK {"room":[...],"server":N}`.

**Decision:** the server follows the RFC: `OK players=<count>`. The GUI gets the
room counter from `LOOK` and `PRESENCE` events, the server counter from `WHO`
and `EVT STATS`. Our clients also accept the JSON form from other servers.

## P2 — Missing error codes (Accepted, Ivan)

The RFC has no errors for invalid input. **Extension:**

| Line | When |
|------|------|
| `ERR 202 INVALID_NAME` | Bad username |
| `ERR 400 UNKNOWN_COMMAND` | Command does not exist |
| `ERR 400 BAD_SYNTAX` | Missing or extra arguments, invalid UTF-8, control characters, line too long |
| `ERR 403 NOT_AUTHENTICATED` | Any command except `CONNECT` and `QUIT` before `CONNECT` |
| `ERR 403 ALREADY_AUTHENTICATED` | Second `CONNECT` |
| `ERR 403 NOT_INVITED` | `GROUP JOIN` without an invitation (also when the named player has no group, so group membership is not revealed) |
| `ERR 403 NOT_GROUP_LEADER` | `GROUP INVITE` by a non-leader |
| `ERR 404 PLAYER_NOT_FOUND` | `GROUP INVITE` of an unknown player |
| `ERR 409 IN_COMBAT` | `MOVE`, `REST` or `ATTACK` of another enemy while fighting |
| `ERR 409 NOT_IN_COMBAT` | `DEFEND` or `FLEE` outside a fight |
| `ERR 409 NOT_SAFE_ROOM` | `REST` outside the safe room |
| `ERR 409 ITEM_NOT_USABLE` | `USE` of an item that does nothing |
| `ERR 429 RATE_LIMITED` | Command or chat limit exceeded |
| `ERR 500 INTERNAL_ERROR` | Unexpected server failure |

An empty line is answered with `ERR 400 BAD_SYNTAX`, so every line gets exactly
one response.

Clients must read the message text, not only the code.

Username rule: 1–32 characters, Unicode letters and digits, `_` and `-`
(combining marks allowed after the first character). Names are unique without
regard to case: `alice` and `Alice` cannot both be connected.

A trailing `\r` is stripped, so telnet clients work. An unterminated line at
disconnect is discarded.

## P3 — Code `404` is shared (Accepted, Ivan)

Kept as in the RFC. Clients distinguish the cases by message text.

## P4 — `MOVE` directions (Accepted, Ivan + mohhammo)

`north`, `south`, `east`, `west`, `up`, `down`, case-insensitive. World data
uses the same keys. Short forms (`n`, `s`, …) exist only in the CLI client and
are expanded before sending. Anything else returns `ERR 301 NO_EXIT`.

## P5 — Group semantics (Implemented, Ivan)

- `GROUP CREATE` makes the sender the leader. Group IDs are `g1`, `g2`, …
- Only the leader can invite. The target receives `EVT GROUP INVITE <leader>`.
- `GROUP JOIN <leader-name>` (RFC syntax) requires a pending invitation to the
  group of the named player. The name of any current member works, so an
  invitation survives a change of leader only if the new leader re-invites (see
  below).
- Existing members receive `EVT GROUP JOIN <name>`. The newcomer receives the
  same event after the `OK group=<id>` response.
- `GROUP LEAVE` and a disconnect send `EVT GROUP LEAVE <name>` to the remaining
  members. The leaver gets no event, only `OK`.
- If the leader leaves or disconnects, the longest-standing member becomes
  leader and pending invitations are cancelled. There is no event for the
  change; a non-leader who tries to invite gets `ERR 403 NOT_GROUP_LEADER`.
- A group with no members is deleted.
- A player belongs to at most one group (`ERR 402 ALREADY_IN_GROUP`).
- `GROUP INVITE` of oneself is `ERR 400 BAD_SYNTAX`.

## Event delivery rules (Implemented, Ivan)

The RFC does not say who receives what. We do this:

- `CHAT`: the event goes to every member of the scope, **the sender included**
  (as in the subject's example), after the `OK`.
- `EVT ROOM PRESENCE ENTER/LEAVE` is never sent to the player it is about.
  `MOVE` sends `LEAVE` to the old room and `ENTER` to the new one.
- `EVT STATS players=<n>` goes to everyone when a player connects or
  disconnects. A new player gets it right after the `OK connected`.
- On disconnect the player's state is removed first (name, held items, group
  membership); only then are the leave events sent.
- Items held by a player who disconnects are put back into the room where they
  disconnected.
- A response always comes before the events that the same command causes for
  the sender.
- When a player dies or flees, the others in the room receive the
  `EVT ROOM COMBAT` lines (`COUNTER` and `DEATH`) first and
  `EVT ROOM PRESENCE LEAVE` after, so they see why the player left. A player who
  flees stays in the room.

## P6 — Combat (Implemented, Ivan)

Rules are in `docs/combat.md`. `ATTACK` and `STATUS` follow the RFC; the
fields after `status` and everything else below are extensions.

`ATTACK`, `DEFEND` and `FLEE` answer with one line of JSON:

```
OK {"attacker_hp":97,"target_hp":5,"damage":10,"status":"combat","target":"npc.rat","counter_damage":3,"critical":false,"first":"player"}
```

- `status`: `combat`, `victory`, `defeated` or `fled`.
- `damage` and `counter_damage`: dealt and received this round, 0 if none.
- `first`: who won initiative, `player` or `enemy`.
- `room`: only with `defeated`, where the player respawned. `attacker_hp` is 0
  there; `STATUS` then shows the respawn HP.

`STATUS` and `REST` answer `OK {"hp":80,"max_hp":100,"status":"healthy"}`, with
`status` one of `healthy`, `wounded`, `combat`, and `target` during a fight.

`USE` answers
`OK {"used":"item.potion","hp":70,"max_hp":100,"status":"wounded","counter_damage":0}`,
with `room` if the enemy's hit defeated the player.

Events go to everyone in the room **except the player who acted**, who has the
response. Clients that do not know them can ignore them.

| Event | Meaning |
|-------|---------|
| `EVT ROOM COMBAT ATTACK <player> <npc> <damage> <npc_hp>` | A player hit an enemy |
| `EVT ROOM COMBAT COUNTER <npc> <player> <damage> <player_hp>` | An enemy hit a player |
| `EVT ROOM COMBAT DEFEND <player> <npc>` | A player blocks |
| `EVT ROOM COMBAT FLEE <player> <npc>` | A player got away |
| `EVT ROOM COMBAT VICTORY <player> <npc>` | The enemy fell; `<player>` dealt the last blow |
| `EVT ROOM COMBAT DEATH <player> <npc>` | A player was defeated; `PRESENCE LEAVE` follows |
| `EVT ROOM COMBAT SPAWN <npc>` | The enemy is back |

Log events: `combat_attack`, `combat_counter`, `combat_defend`, `combat_flee`,
`combat_victory`, `combat_death`, `enemy_respawned`, `player_respawned`,
`player_rested`, `player_healed`, `item_used`.

## P8 — `TALK` response (Implemented as RFC, Ivan)

The server answers `OK <text>` as in the RFC. The JSON form from the subject's
example is not produced; our clients show whatever follows `OK`.

## P10 — Limits (Implemented, Ivan)

Defaults, configurable by flags (`-conns-per-min`, `-no-limits`):

| Limit | Default | On excess |
|-------|---------|-----------|
| Line length, including `\n` | 1024 bytes | `ERR 400 BAD_SYNTAX`, rest of the line discarded |
| Commands per client | burst 20, then 10/s | `ERR 429 RATE_LIMITED`, WARN `rate_limited` (at most once per second per client) |
| Chat messages per client | burst 5, then 1/s | `ERR 429 RATE_LIMITED`, WARN `rate_limited` |
| 100 refusals (commands and chat together) within 10 s | — | WARN `abuse_detected` (`flooding`), client disconnected |
| New connections per IP | 30 per minute | Connection closed, WARN `abuse_detected` (`rapid_connections`) |
| Outgoing queue per client | 1024 messages | Client disconnected, WARN `slow_client_dropped` |

Idle or half-dead connections are detected by TCP keep-alive (Go enables it on
accepted connections by default).

## World data (Accepted, mohhammo)

Format and rules of `world/world.yaml`; enforced by `server/world` at start-up.

- **IDs.** YAML keys are short (`herb`); on the wire they become `loc.<key>`,
  `item.<key>` and `npc.<key>`, as in the RFC examples.
- **Unique instances.** Every item and NPC in a room is its own instance. The
  first of a type is `item.herb`, the next ones `item.herb.2`, `item.herb.3`
  (numbered in room key order). Quest rewards are new instances created when
  handed out.
- **References.** `TAKE`, `DROP` and `TALK` accept the instance ID, the type ID
  (`item.herb`), the type key (`herb`) or the display name (`Healing Herb`),
  case-insensitive, with repeated spaces ignored. When several instances
  match, an exact instance ID wins, otherwise the lowest number. Two types
  with the same display name are rejected, so a name is never ambiguous.
- **Obtainable.** `obtainable: true` items spawn in rooms. `obtainable: false`
  items are quest rewards only and may not be placed in rooms. Once a player
  holds one it behaves like any other item (it can be dropped and taken).
- **Dialogue.** `TALK` returns the NPC's lines in turn and starts over after
  the last one. Every NPC has at least one line, enemies included.
- **Map.** Exits use the P4 directions. Every room must be reachable from the
  start room and lead back to it, so no player can get stuck. The respawn room
  may hold no enemy.
- **Validation.** Unknown fields, broken references, unreachable rooms,
  impossible quests (for example fetching more items than spawn) and unused
  definitions are errors; all of them are reported at once.

## P7 — Quest completion (Implemented)

No new command: `QUEST <npc>` hands in a finished quest at the NPC that accepts
it (the giver, or the recipient of a delivery). The player receives
`EVT QUEST PROGRESS <id> <have>/<need>` and
`EVT QUEST COMPLETE <id> reward=<item-id>`.

## P9 — IDs and names (Implemented)

`LOOK` and `INVENTORY` list IDs, as in the RFC. Commands accept IDs or display
names. Our GUI derives a label from the ID and always sends the ID.
