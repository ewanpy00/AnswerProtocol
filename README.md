*This project has been created as part of the 42 curriculum by <ipykhtin.>, <mohhammo.>.*

# The Answer Protocol

## Description

A small multiplayer text adventure. Players connect to one shared world, explore
it, chat, trade items, form groups, fight enemies and complete quests over a
line-based TCP protocol (RFC 42TAP). It is written in Go and has three programs:

| Program | Source | What it is |
|---------|--------|------------|
| `tap-server` | `server/` | The game server |
| `tap-cli` | `client/cli` | Terminal client |
| `tap-gui` | `client/gui` | Graphical client that runs in your web browser |

Nothing is persisted: the world resets when the server restarts.

## Instructions

You need Go 1.24 or newer and a web browser for the GUI.

```sh
make install                  # dependencies and the linter (needs network once)
make build                    # binaries in bin/
make run-server               # terminal 1
make run-client NAME=alice    # terminal 2
make run-client-gui           # terminal 3, opens the browser
```

## Resources

- RFC 42TAP, *The Answer Protocol* (provided with the subject)
- [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119), [RFC 5234](https://www.rfc-editor.org/rfc/rfc5234) (ABNF), [RFC 3629](https://www.rfc-editor.org/rfc/rfc3629) (UTF-8)
- Go documentation: [`net`](https://pkg.go.dev/net), [`log/slog`](https://pkg.go.dev/log/slog), [`net/http`](https://pkg.go.dev/net/http), [`embed`](https://pkg.go.dev/embed), [Effective Go](https://go.dev/doc/effective_go)
- [Server-Sent Events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events) (MDN)
- `gopkg.in/yaml.v3`, `golangci-lint`

### How AI was used

We used Claude (Anthropic).

- It wrote the first version of the combat system, the quest system, the web
  GUI, this README and their tests, and made the related changes to the world
  model, world file, dispatcher, CLI and decision log. The combat rules follow
  an earlier AI-assisted prototype of ours.
- <TEAM: say what AI was used for in the server core, CLI, world and planning.>
- <TEAM: say what each of you reviewed, tested, changed or rewrote yourselves.>

## Architecture

```
server/
  netio/      listener, one reader and one writer goroutine per client, limits
  session/    connection state machine and unique names
  dispatch/   parser, router; formats every reply and combat/quest event
  events/     hub: who is where, groups, event delivery
  world/      YAML loader, validator, rooms, item and NPC instances
  combat/     combat rules
  quest/      quest progress, validation, rewards
  logging/    asynchronous JSON logger
  game/       errors shared by world and dispatcher
client/
  protocol/   TAP client library used by both clients
  cli/        terminal client
  gui/        local web server plus the page in gui/web
```

**Dispatcher/router.** A table maps each command word to a handler and says
whether it needs a login. `world`, `combat` and `quest` only change state and
return results; `dispatch` turns results into protocol text.

**Concurrency.** Each connection has a reader and a writer goroutine. One router
mutex makes commands and disconnects run one at a time, so a combat round or a
disconnect is never seen half done. Nothing under the lock blocks: replies,
events and log records are only queued. A client whose queue fills up is
disconnected, so a slow reader cannot delay the others.

**Disconnects.** The player's combat and quest state is forgotten and held items
return to the room, then the player is removed from the hub, and only then are
the leave events sent.

**Clients.** `client/protocol` reads in the background and pairs responses with
commands in order, so events arrive while a command is pending. The GUI program
holds the TCP connection and relays to the page: commands by HTTP POST, events
by Server-Sent Events. It listens on 127.0.0.1 only, and requests must carry the
random secret in the URL it prints.

## Protocol Implementation

Every command and event of RFC 42TAP is implemented. The full list of decisions
is in [`docs/protocol-decisions.md`](docs/protocol-decisions.md).

| Topic | Choice |
|-------|--------|
| `WHO`, `TALK` | The RFC form (`players=<n>`, plain text), not the JSON of the subject's examples |
| Extra error codes | 202, 400, 403, 404 PLAYER_NOT_FOUND, 409 IN_COMBAT, 410 NOT_IN_COMBAT, 411 ITEM_NOT_USABLE, 429, 500 |
| Extra commands | `DEFEND`, `FLEE`, `USE <item>` |
| Extra events | `EVT COMBAT ...`, `EVT QUEST ...` |
| Extra reply fields | `ATTACK`: `target`, `counter_damage`, `critical`; `STATUS`: `target`, `target_hp`; `QUEST`: `progress`, `reward_item` |
| Line endings | LF sent; a trailing CR is accepted |
| Names | 1 to 32 letters, digits, `_` or `-`, unique ignoring case |
| Limits | 1024 bytes per line, command and chat rate limits, connections per IP |

**CLI interface choice.** Friendly commands (`n`, `get bread`, `say hi`, `kill
wolf`, `ask smith`, `journal`) are translated to RFC commands. Anything else is
sent as typed, so raw protocol commands work too. Type `help` for the list.

## Combat System

Combat is turn-based: **one command is one turn**. The player chose to fight, so
the player always acts first; the enemy then answers if it survived.

| | Formula |
|---|---|
| Player damage | 8 + weapon bonus + 0..4; doubled on a critical hit (10 %); +3 after `DEFEND` |
| Enemy damage | enemy attack + 0..2; halved (rounded down) while defending |

| Command | Effect |
|---------|--------|
| `ATTACK <npc>` | One round against an enemy; `405` for anyone else |
| `DEFEND` | No attack; half damage taken and +3 on the next attack |
| `FLEE` | 60 % chance to escape through a random exit, otherwise a free enemy hit |
| `USE <item>` | Heal (ale 10, bread 20, potion 50); costs the turn in a fight |
| `STATUS` | `hp`, `max_hp`, `status` (`healthy`, `wounded`, `combat`) |

- Players start with 100 HP. The best weapon carried counts (Iron Sword +6).
- `MOVE` is refused during a fight (`409`).
- At 0 HP you respawn in the Old Chapel with 50 HP and keep your items. Brother
  Aldric heals you fully when you `TALK` to him. There is no other regeneration.
- Enemies: Giant Rat 12 HP / attack 3, Grey Wolf 30 / 6, Restless Skeleton
  45 / 9. They return with full HP after 30 s. Players share an enemy's HP.
- Others in the room receive `EVT COMBAT ATTACK/COUNTER/DEFEND/DEFEATED/DIED/FLED`.
  Every round is logged.

Why: it is easy to follow over a text protocol, has no timers to race against,
and makes defending, healing and the sword real choices.

## Quest System

| Quest | Given by | Goal | Hand in to | Reward |
|-------|----------|------|------------|--------|
| `fetch_herbs` | Innkeeper Marta | hold 3 Healing Herbs | Marta | Healing Potion |
| `defeat_wolf` | Blacksmith Oren | defeat the Grey Wolf | Oren | Iron Sword |
| `deliver_letter` | Merchant Tilda | carry the Sealed Letter | Brother Aldric | Silver Coin |

- `QUEST <npc>` does everything. It hands in a finished quest if this NPC accepts
  it (`completed`), otherwise shows an unfinished one (`active`), otherwise gives
  a new one (`available`), otherwise answers `406`.
- Item goals count what you hold **now**, so dropping an item lowers progress.
- A defeat counts only after the quest is accepted. Group members in the same
  room share the credit.
- Completion is checked by the server at hand-in. Handed-in items are consumed
  and reappear where they first spawned after 30 s, so others can do the quest.
- `QUESTS` lists active and completed quests. Players get `EVT QUEST PROGRESS`
  and `EVT QUEST COMPLETE`. Each step is logged.
- Quest progress is lost on disconnect (no persistence).

## World Design

`world/world.yaml`, "Ashwick Hollow": 11 rooms.

```
           tavern ---- garden
             |           |
chapel ---- square ---- market
  | (down)    |           |
crypt       gate        smithy
              |           |
             road ----- clearing ---- den
```

Two loops (square, tavern, garden, market; and square, gate, road, clearing,
smithy, market) and two optional branches (crypt and den).

| Room | NPCs | Items |
|------|------|-------|
| Village Square (start) | | |
| The Crooked Lantern | Innkeeper (quest giver) | Ale |
| Herb Garden | | Healing Herb ×2 |
| Market Row | Merchant (quest giver) | Bread, Sealed Letter |
| Old Chapel (respawn) | Brother Aldric (dialogue, heals) | |
| Chapel Crypt | Skeleton (enemy) | Old Lantern |
| South Gate | Guard (dialogue) | |
| Forest Road | Giant Rat (enemy) | |
| Moonlit Clearing | | Healing Herb |
| Blacksmith's Forge | Smith (quest giver) | |
| Wolf Den | Grey Wolf (enemy) | |

The server validates the file at start-up and refuses to run on broken
references, unreachable rooms or impossible quests.

## Server Logging

One JSON object per line with `time`, `level`, `event` and event fields. INFO
goes to stdout, WARN and ERROR to stderr; `-log-file <path>` also appends both
to a file. A background goroutine writes, so logging never blocks the game; if
its buffer overflows, records are dropped and counted (`log_records_dropped`).

| Group | Events |
|-------|--------|
| Server | `server_started`, `server_stopped`, `world_loaded`, `world_below_requirements`, `accept_failed` |
| Connections | `client_connected`, `client_disconnected` (with address), `player_authenticated` |
| Traffic | `command`, `response` (WARN for `ERR`), `invalid_input`, `malformed_command` |
| World | `player_moved`, `item_taken`, `item_dropped`, `item_used`, `npc_talk`, `player_healed` |
| Combat | `combat_round`, `player_died` |
| Quests | `quest_available`, `quest_active`, `quest_progress`, `quest_completed`, `item_rewarded` |
| Groups | `group_created`, `group_invite`, `group_joined`, `group_left` |
| Abuse | `rate_limited`, `command_refused`, `abuse_detected` (flooding, rapid connections), `slow_client_dropped` |

```sh
./bin/tap-server >info.log 2>warn.log
grep abuse_detected warn.log
grep '"event":"quest_completed"' info.log
```

## Group Contributions

### Team Contributions

| Component | Responsible | Contributions |
|---|---|---|
| Server networking, sessions, dispatcher, events and logging | `<ipykhtin>` | TCP communication, session management, command handling, multiplayer events and logging |
| CLI client and client library | `<ipykhtin>` | Terminal interface, server communication and command handling |
| World design, loader and validator | `<mohhammo>` | World configuration, YAML loading and validation |
|Sessions and CONNECT/QUIT (server/session)| `<ipykhtin>` | Command dispatcher and errors (server/dispatch) |
| Combat and quest systems | `<mohhammo>` | Combat mechanics, quest progression and rewards |
| GUI client | `<mohhammo>` | Browser interface, server interaction and real-time event updates |
| Tests and documentation | `<Both>` | Automated tests, manual testing, README and project documentation |

Each team member reviewed and tested their assigned components and contributed to integration and debugging where needed.

## Building and Running

| Target | Effect |
|--------|--------|
| `make install` | Download modules and the pinned linter |
| `make build` | Build `bin/tap-server`, `bin/tap-cli`, `bin/tap-gui` |
| `make run-server` | Run the server (`ADDR=:4242`, `WORLD=world/world.yaml`) |
| `make run-client` | Run the CLI (`SERVER=localhost:4242`, `NAME=`) |
| `make run-client-gui` | Run the GUI (`SERVER=localhost:4242`) |
| `make lint` | `golangci-lint` and format check |
| `make fmt` | Format the code |
| `make test` | All tests with the race detector |
| `make clean` | Remove `bin/` |

Server flags: `-addr`, `-world <file|demo>`, `-log-file`, `-conns-per-min`,
`-no-limits`. GUI flags: `-addr` (TAP server), `-listen`, `-no-open` (print the
URL instead of opening a browser). Stop the GUI program with Ctrl-C.

## Testing

`make test` runs unit tests (world, combat, quests, hub, parser, logger,
sessions) and TCP tests in `tests/` (framing, limits, presence, chat, groups,
items, combat, death, quests, many concurrent clients).

**Multiplayer.** Start the server, one CLI and one GUI. Check that arrivals and
the player counters appear, that `say` reaches only the same room and `shout`
everyone, that an item taken by one disappears for the other, and that closing a
client makes it leave. Groups: `group create`, `invite bob`, then bob accepts.

**Combat.** From the square: `e`, `s`, `s`, `e` to the den, `kill wolf`
repeatedly; try `block` and `run`. For death, fight the skeleton (`w`, `d` from
the square), then `status`.

**Quests.** `ask innkeeper`, collect herbs in the garden (2) and clearing (1),
return and `ask innkeeper`. `ask smith`, defeat the wolf, `ask smith`. `ask
merchant`, `get letter`, go to the chapel, `ask priest`.

**By hand with netcat:** `nc localhost 4242`, then `CONNECT me`, `LOOK`,
`MOVE sideways` (`ERR 301 NO_EXIT`), `FOO` (`ERR 400 UNKNOWN_COMMAND`), `QUIT`.
