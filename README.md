*This project has been created as part of the 42 curriculum by ipykhtin and mohhammo.*

# The Answer Protocol

## Description

The Answer Protocol (TAP) is a multiplayer text adventure in which players connect to a shared world, explore locations, communicate, trade items, form groups, fight enemies, and complete quests through a line-based TCP protocol defined by RFC 42TAP.

The project is written in Go and consists of three programs:

| Program | Source | Description |
|---|---|---|
| `tap-server` | `server/` | Multiplayer game server |
| `tap-cli` | `client/cli/` | Terminal client |
| `tap-gui` | `client/gui/` | Browser-based graphical client |

Game state is held in memory. The world resets when the server restarts, and player progress is not persisted between connections.

## Instructions

Requirements:
- Go 1.24 or newer.
- A web browser for the graphical client.
- Internet access for the initial dependency installation.

Run the following commands:

```sh
make install                  # Download dependencies and install the pinned linter
make build                    # Build all binaries into bin/

make run-server               # Terminal 1: start the server
make run-client NAME=alice    # Terminal 2: connect the CLI
make run-client-gui           # Terminal 3: start the GUI
```

The default server address is `:4242`. To use a different port, override `ADDR`:

```sh
make run-server ADDR=:4243
```

Connect clients to the same server address:

```sh
make run-client SERVER=localhost:4243 NAME=alice
make run-client-gui SERVER=localhost:4243
```

`make install` requires internet access once to download Go modules and the pinned version of `golangci-lint`. Subsequent builds, tests, and runs can work offline.

## Resources

- RFC 42TAP — *The Answer Protocol* (provided with the project subject).
- [RFC 2119](https://www.rfc-editor.org/rfc/rfc2119) — Requirement terminology.
- [RFC 5234](https://www.rfc-editor.org/rfc/rfc5234) — ABNF syntax.
- [RFC 3629](https://www.rfc-editor.org/rfc/rfc3629) — UTF-8.
- Go documentation: [`net`](https://pkg.go.dev/net), [`log/slog`](https://pkg.go.dev/log/slog), [`net/http`](https://pkg.go.dev/net/http), [`embed`](https://pkg.go.dev/embed), and [Effective Go](https://go.dev/doc/effective_go).
- [Server-Sent Events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events) — MDN.
- `gopkg.in/yaml.v3`.
- `golangci-lint`.

### How AI was used

We used Claude (Anthropic) as an AI development and review assistant.

Its contributions included:

- Producing the initial versions of the combat system, quest system, browser-based GUI, README, and related tests.
- Making associated changes to the world model, world configuration, dispatcher, CLI, and protocol decision documentation.
- Reviewing the implementation against the project subject and RFC 42TAP.
- Suggesting improvements to abuse detection, combat event ordering, load-test reliability, CLI presentation, and documentation.

The combat rules were based on an earlier AI-assisted prototype developed by the team.

AI-generated code and suggestions were reviewed and integrated as part of the project development process. The team remained responsible for understanding the implementation, testing the integrated components, debugging issues, and preparing the final project.

## Architecture

```text
server/
  netio/       TCP listener, connection handling, reader/writer goroutines
  session/     Connection state machine and unique player names
  dispatch/    Command parser, router, protocol replies and events
  events/      Event hub, player locations, groups and event delivery
  world/       YAML loader, validator, rooms, item and NPC instances
  combat/      Combat mechanics and state
  quest/       Quest progression, validation and rewards
  logging/     Asynchronous structured JSON logger
  game/        Shared errors used by world and dispatcher

client/
  protocol/    Shared TAP client library
  cli/         Terminal client
  gui/         Local web server and browser interface
```

**Dispatcher and router**

A command table maps each protocol command to its handler and specifies whether authentication is required.

The world, combat, and quest packages handle game state and return results. The dispatcher converts those results into protocol responses and events.

**Concurrency**

Each TCP connection uses a reader goroutine and a writer goroutine.

A router mutex serializes command execution and disconnect handling, preventing partially completed operations such as combat rounds or player disconnections.

Operations performed while holding the lock do not wait for network writes. Responses, events, and log records are queued instead.

If a client's outgoing queue becomes full, that client is disconnected so a slow reader cannot block other players.

**Disconnect handling**

When a player disconnects, their combat and quest state is cleared, and their held items are returned to the room. The player is then removed from the event hub before departure events are broadcast.

**Client architecture**

`client/protocol` handles incoming messages in the background and associates command responses with commands in order. This allows asynchronous events to arrive while a command is pending.

The GUI program maintains the TCP connection to the game server and communicates with the browser interface through a local HTTP server:

- Commands are sent through HTTP POST.
- Real-time updates are delivered through Server-Sent Events (SSE).
- The local HTTP server listens only on `127.0.0.1`.
- Requests must include the randomly generated secret in the URL printed at startup.

## Protocol Implementation

The implementation covers the RFC 42TAP command and event requirements. Additional implementation decisions and deviations are documented in [`docs/protocol-decisions.md`](docs/protocol-decisions.md).

| Topic | Implementation choice |
|---|---|
| `WHO`, `TALK` | Uses the RFC response formats (`players=<n>` and plain text) rather than the JSON formats shown in some subject examples. Both clients also accept the JSON form used by other servers. |
| Additional error codes | `202`, `400`, `403`, `404 PLAYER_NOT_FOUND`, `409 IN_COMBAT`, `410 NOT_IN_COMBAT`, `411 ITEM_NOT_USABLE`, `429`, `500`. |
| Additional commands | `DEFEND`, `FLEE`, `USE <item>`. |
| Additional events | `EVT COMBAT ...`, `EVT QUEST ...`. |
| Additional reply fields | `ATTACK`: `target`, `counter_damage`, `critical`; `STATUS`: `target`, `target_hp`; `QUEST`: `progress`, `reward_item`. |
| Line endings | LF is sent; a trailing CR is accepted. |
| Player names | 1–32 letters, digits, underscores, or hyphens. Names must be unique, ignoring case. |
| Limits | 1024 bytes per line, command and chat rate limits, and connection limits per IP. 100 refusals within a 10-second window disconnect a client. |
| Event ordering | A command response is sent before the events it causes. On death or escape, room members receive the `EVT COMBAT` events before `PRESENCE LEAVE`. |

**CLI interface**

The CLI supports friendly commands that are translated into RFC commands:

```text
n
get bread
say hi
kill wolf
ask smith
journal
```

Commands that are not recognized as friendly aliases are sent as entered, allowing users to issue raw protocol commands.

Type `help` in the CLI to display the available commands.

The CLI also provides terminal colours:

- Chat scopes and speakers have distinct colours.
- Combat messages are yellow.
- Death messages are red.
- Victory messages are green.
- Quest messages are magenta.
- Errors are red.
- Room titles are cyan.

Colour is disabled when output is not a terminal or when `NO_COLOR` is set.

**GUI item names**

The RFC specifies that `LOOK` and `INVENTORY` return item IDs rather than display names.

The GUI derives readable labels from those IDs. For example, `item.herb.2` is displayed as `Herb 2`, with its ID shown alongside it.

Buttons send the item ID, while the "By name or ID" input also accepts display names.

## Combat System

Combat is turn-based: **one command represents one turn**.

The player initiated the fight, so the player always acts first. The enemy counterattacks if it survives the player's action.

### Damage calculations

| Action | Formula or effect |
|---|---|
| Player damage | 8 + weapon bonus + random damage (0–4) |
| Critical hit | 10% chance to double player damage |
| DEFEND bonus | Adds 3 damage to the next player attack |
| Enemy damage | Enemy attack + random damage (0–2) |
| Defensive reduction | Incoming damage is halved, rounded down |

### Combat commands

| Command | Effect |
|---|---|
| `ATTACK <npc>` | Attack an enemy. Returns `405` when the target is not an enemy. |
| `DEFEND` | Skip attacking, reduce incoming damage by half, and gain +3 damage on the next attack. |
| `FLEE` | 60% chance to escape through a random exit. Failure results in an enemy attack. |
| `USE <item>` | Use a healing item. During combat, this consumes the player's turn. |
| `STATUS` | Display `hp`, `max_hp`, and `status` (`healthy`, `wounded`, or `combat`). |

### Additional rules

- Players start with 100 HP.
- The strongest weapon carried determines the weapon bonus. The Iron Sword provides +6 damage.
- `MOVE` is rejected during combat with error `409`.
- At 0 HP, a player respawns in the Old Chapel with 50 HP and keeps their items.
- Brother Aldric fully heals players when they talk to him using `TALK`.
- There is no other health regeneration.

### Enemies

| Enemy | HP | Base attack |
|---|---:|---:|
| Giant Rat | 12 | 3 |
| Grey Wolf | 30 | 6 |
| Restless Skeleton | 45 | 9 |

Enemies respawn with full HP after 30 seconds. Players in the same room share an enemy's HP.

Other players in the room receive combat events:

```text
EVT COMBAT ATTACK
EVT COMBAT COUNTER
EVT COMBAT DEFEND
EVT COMBAT DEFEATED
EVT COMBAT DIED
EVT COMBAT FLED
```

Each combat round is logged.

**Design rationale:** The turn-based system is straightforward to follow over a text protocol, avoids timer-related race conditions, and makes defending, healing, and weapon selection meaningful decisions.

## Quest System

The world contains three quests.

| Quest | Given by | Objective | Hand in to | Reward |
|---|---|---|---|---|
| `fetch_herbs` | Innkeeper Marta | Hold 3 Healing Herbs | Marta | Healing Potion |
| `defeat_wolf` | Blacksmith Oren | Defeat the Grey Wolf | Oren | Iron Sword |
| `deliver_letter` | Merchant Tilda | Carry the Sealed Letter | Brother Aldric | Silver Coin |

### Quest mechanics

- `QUEST <npc>` handles quest interaction:
  - Hands in a completed quest if the NPC accepts it.
  - Displays an active quest if one is in progress.
  - Gives an available quest if the NPC offers one.
  - Otherwise returns error `406`.
- Item objectives count the items currently held by the player. Dropping an item reduces progress.
- Enemy defeats count only after the relevant quest has been accepted.
- Group members in the same room share quest credit.
- Quest completion is validated by the server during hand-in.
- Handed-in items are consumed and respawn at their original locations after 30 seconds, allowing other players to complete the quest.
- `QUESTS` lists active and completed quests.
- Players receive `EVT QUEST PROGRESS` and `EVT QUEST COMPLETE` events.
- Quest actions and progress are logged.
- Quest progress is lost when a player disconnects because the project does not implement persistence.

## World Design

The world is defined in `world/world.yaml` and is called **Ashwick Hollow**.

It contains 11 interconnected rooms, two loops, and two optional branches.

```text
          tavern ---- garden
            |           |
chapel ---- square ---- market
  | (down)    |           |
 crypt       gate        smithy
              |           |
             road ----- clearing ---- den
```

The two loops provide alternative routes through the village and surrounding areas. The Crypt and Wolf Den are optional branches.

### Room contents

| Room | NPCs | Items |
|---|---|---|
| Village Square (starting room) | — | — |
| The Crooked Lantern | Innkeeper (quest giver) | Ale |
| Herb Garden | — | Healing Herb ×2 |
| Market Row | Merchant (quest giver) | Bread, Sealed Letter |
| Old Chapel (respawn point) | Brother Aldric (dialogue and healing) | — |
| Chapel Crypt | Skeleton (enemy) | Old Lantern |
| South Gate | Guard (dialogue) | — |
| Forest Road | Giant Rat (enemy) | — |
| Moonlit Clearing | — | Healing Herb |
| Blacksmith's Forge | Smith (quest giver) | — |
| Wolf Den | Grey Wolf (enemy) | — |

The world validator checks the configuration at server startup. It rejects broken references, unreachable rooms, and invalid quest definitions.

## Server Logging

The server produces structured JSON logs, with one JSON object per line.

Each record includes:

- `time`
- `level`
- `event`
- Event-specific fields

INFO records go to stdout. WARN and ERROR records go to stderr.

The `-log-file <path>` flag also writes records to a log file.

Logging runs in a background goroutine so disk or console output does not block game operations. If the logging buffer overflows, records are dropped and counted using `log_records_dropped`.

### Logged events

| Category | Events |
|---|---|
| Server | `server_started`, `server_stopped`, `world_loaded`, `world_below_requirements`, `accept_failed` |
| Connections | `client_connected`, `client_disconnected`, `player_authenticated` |
| Traffic | `command`, `response`, `invalid_input`, `malformed_command` |
| World | `player_moved`, `item_taken`, `item_dropped`, `item_used`, `npc_talk`, `player_healed` |
| Combat | `combat_round`, `player_died` |
| Quests | `quest_available`, `quest_active`, `quest_progress`, `quest_completed`, `item_rewarded` |
| Groups | `group_created`, `group_invite`, `group_joined`, `group_left` |
| Abuse protection | `rate_limited`, `command_refused`, `abuse_detected`, `slow_client_dropped` |

### Flooding detection

Command and chat refusals are counted together within a 10-second window.

After 100 refusals, the server:

1. Logs an `abuse_detected` event with `"kind":"flooding"`.
2. Closes the client's connection.

Accepted commands do not reset the refusal counter. This also allows the server to detect clients that alternate accepted commands with excessive refused commands.

Example log inspection:

```sh
./bin/tap-server >info.log 2>warn.log

grep abuse_detected warn.log
grep '"event":"quest_completed"' info.log
```

## Group Contributions

### Team contributions

| Component | Responsible | Contributions |
|---|---|---|
| Server networking, sessions, dispatcher, events and logging | `ipykhtin` | TCP communication, connection management, authentication, command routing, multiplayer events and structured logging. |
| CLI client and shared protocol library | `ipykhtin` | Terminal interface, server communication, command handling and client protocol integration. |
| World design, loader and validator | `mohhammo` | World configuration, YAML loading, world validation, rooms, NPCs and item definitions. |
| Combat and quest systems | `mohhammo` | Combat mechanics, quest progression, validation and rewards. |
| GUI client | `mohhammo` | Browser interface, server interaction and real-time event updates. |
| Integration, testing and documentation | Both | Integration, debugging, automated and manual testing, README and project documentation. |

Both members contributed to integration and debugging and reviewed and tested their respective components.

## Building and Running

### Makefile targets

| Target | Effect |
|---|---|
| `make install` | Download Go modules and install the pinned linter. |
| `make build` | Build `bin/tap-server`, `bin/tap-cli`, and `bin/tap-gui`. |
| `make run-server` | Start the server (`ADDR=:4242`, `WORLD=world/world.yaml`). |
| `make run-client` | Start the CLI (`SERVER=localhost:4242`, `NAME=`). |
| `make run-client-gui` | Start the GUI (`SERVER=localhost:4242`). |
| `make lint` | Run `golangci-lint` and formatting checks. |
| `make fmt` | Format the Go source code. |
| `make test` | Run the test suite with the race detector. |
| `make clean` | Remove generated binaries in `bin/`. |

### Server flags

| Flag | Description |
|---|---|
| `-addr` | TCP address on which the TAP server listens. |
| `-world` | World configuration file or `demo`. |
| `-log-file` | Optional log file path. |
| `-conns-per-min` | Connection rate limit. |
| `-no-limits` | Disable configured abuse and connection limits. |

### GUI flags

| Flag | Description |
|---|---|
| `-addr` | Address of the TAP game server. |
| `-listen` | Local HTTP server address. |
| `-no-open` | Print the browser URL without automatically opening it. |

Stop the GUI program with `Ctrl-C`.

## Testing

Run the complete test suite with:

```sh
make test
```

The suite includes unit tests for:

- World loading and validation.
- Combat mechanics.
- Quest progression.
- Event hub.
- Command parser.
- Logger.
- Sessions.
- CLI rendering and terminal colours.

TCP integration tests in `tests/` cover:

- TCP framing and connection limits.
- Flooding detection and disconnects.
- Player presence and chat.
- Groups and invitations.
- Item interactions.
- Combat, death, and escape event ordering.
- Quest progression and completion.
- 200 concurrent clients.

### Manual multiplayer testing

Start the server, one CLI client, and one GUI client.

Verify that:

- Player arrivals and player counters update correctly.
- `say` reaches players in the same room.
- `shout` reaches all players.
- An item taken by one player disappears for the other.
- Closing a client triggers the player's departure event.

For groups:

```text
group create
invite bob
```

Bob should then accept the invitation.

### Manual combat testing

From the Village Square, navigate to the Wolf Den:

```text
e
s
s
e
kill wolf
```

Repeat attacks until the wolf is defeated.

Also test the friendly CLI commands:

```text
block
run
```

To test death and respawning, fight the skeleton:

```text
w
d
status
```

### Manual quest testing

**Silverleaf Tonic**

```text
ask innkeeper
```

Collect two herbs in the garden and one in the clearing, then return to the Innkeeper and hand in the quest.

**The Goat Thief**

```text
ask smith
```

Defeat the Grey Wolf, then return to the Smith.

**A Letter for the Chapel**

```text
ask merchant
get letter
```

Deliver the letter to Brother Aldric in the Old Chapel.

### Manual protocol testing with netcat

A raw TCP connection can be used to test the protocol independently of the clients.

```sh
nc localhost 4242
```

Then enter:

```text
CONNECT me
LOOK
MOVE sideways
FOO
QUIT
```

Expected error responses include:

```text
ERR 301 NO_EXIT
ERR 400 UNKNOWN_COMMAND
```

This provides a simple way to inspect the server's protocol responses directly.