# TAP — The Answer Protocol: Development Plan

> Team management document for the TAP project (shared-world retro text adventure).
> Sources: `en.subject.pdf` (subject v1.4) and `protocol-rfc.html` (RFC 42TAP, in `rfc.tar.gz`).
> Team: **Ivan** and **User2**.

---

## 1. Project scope (what we must deliver)

| # | Deliverable | Key requirements |
|---|-------------|------------------|
| 1 | **TCP server** | Every command and event from RFC 42TAP; UTF-8, one message per line (`\n`); graceful disconnects (remove player state *before* broadcasting leave events); malformed input → protocol-compliant errors |
| 2 | **CLI client** | Real-time display of incoming events while waiting for input; raw RFC commands or user-friendly wrapper (choice documented) |
| 3 | **GUI client** | Real GUI toolkit (not curses); room view, items, NPCs, exits, inventory with TAKE/DROP buttons, action buttons, separate chat (Global/Room/Group) and log views, player counters, NPC dialogue |
| 4 | **World data** (YAML/JSON) | ≥ 8 rooms with loops + ≥ 1 optional branch; ≥ 3 NPC roles; ≥ 4 items (≥ 2 obtainable); ≥ 2 quests; full circuit possible |
| 5 | **Game systems** | Unique item instances; combat (100 HP start, enemy HP by type, counter-attacks, respawn with reduced HP, broadcast results); quests (progression, validation, rewards) |
| 6 | **Server logging** | Structured (JSON), levels INFO/WARN/ERROR, timestamps, connections + IPs, every command/response/error, world changes, quests, abuse detection, non-blocking |
| 7 | **Build tool** | Targets: install deps, build, `run-server`, `run-client`, `run-client-gui`, `lint`, `clean` |
| 8 | **README.md** (English) | Mandatory first line + Description, Instructions, Resources (incl. AI usage), Architecture, Protocol Implementation, Combat System, Quest System, World Design, Server Logging, Group Contributions, Building and Running, Testing |

**Hard constraints:** language must be **C, C++, Rust, Go or Zig** (Python = automatic fail). Lint-clean code with type annotations where supported. Both clients must be interchangeable with other groups' servers → **strict RFC compliance**; any deviation documented in README.

---

## 2. Role split

The subject suggests "server + CLI" vs "GUI + world design". We first moved all game logic (combat, quests, world loading) to User2. Reassigned since: Ivan took over the world (design, loader, validator, model) and the combat system; User2 owns the quest system and the GUI client.

### Ivan — Network, Server Core, World, Combat, CLI, Tooling

| Area | Responsibilities |
|------|------------------|
| Server networking | TCP listener, concurrency model, per-client read buffering (fragmentation/coalescing), line limit (1024 B), UTF-8 + control-char handling, write queue per client so a slow/dead client never blocks broadcasts |
| Session & state machine | DISCONNECTED → CONNECTED → AUTHENTICATED → TERMINATED; greeting `OK hello proto=1`; `CONNECT` with unique names; `QUIT`; disconnect cleanup |
| Command dispatcher | Parser (case-insensitive commands, multi-word args), router to handlers, error mapping |
| Handlers | `LOOK`, `MOVE`, `CHAT`, `WHO`, `GROUP *`, `TAKE`, `DROP`, `INVENTORY`, `TALK` (wiring to the world/game API) |
| Event system | Broadcast helpers: ROOM / GLOBAL / GROUP scopes, `PRESENCE ENTER/LEAVE`, `STATS players=` |
| Server logging | Structured JSON logger (async/buffered), all mandatory event types, abuse detection (command flooding, rapid connections, rate limits) |
| Shared client protocol library | Connection, background reader, line framing, parsing of `OK`/`ERR`/`EVT` into typed messages — reused by **both** clients |
| CLI client | Interactive loop with concurrent event display; user-friendly aliases (`n/s/e/w`, `say`, `inv`…) translated to RFC commands |
| Build & CI | Build tool with all required targets, linter config, formatting, optional CI pipeline |
| World design | Map (≥ 8 rooms, loops, optional branch), NPCs (dialogue / quest-giver / enemy), items, quests — `world/*.yaml` |
| World loader & validator | Parse YAML/JSON into the world model; validate exits, references, IDs, reachability (full circuit), quest targets; fail fast with clear errors |
| World model | Rooms, item instances (unique; `Spawned → Held → Dropped`), NPC instances, lookup by **ID or display name** (multi-word, case-insensitive) |
| Combat system | Turn/initiative model, damage formulas, counter-attacks, enemy HP by type, death + respawn at safe room with reduced HP, extra commands (`DEFEND`, `FLEE`, …); handlers `ATTACK`, `STATUS` |

### User2 — Quests, GUI

| Area | Responsibilities |
|------|------------------|
| Quest system | Quest definitions, progression tracking, completion validation, rewards to inventory; handlers `QUEST`, `QUESTS` (+ e.g. `COMPLETE`, `ABANDON` if chosen) |
| GUI client | Toolkit choice; all GUI requirements from subject V.4, built on Ivan's shared client protocol library |

### Shared (both)

- Language + architecture decision, protocol decision log (§4), interface contracts (§5).
- Integration/system tests, interoperability testing with other groups.
- README: each writes the sections for the parts they own (see §9).
- Cross-review of every PR — **each member must be able to explain and modify the other's code** at evaluation (live modification may be requested).

---

## 3. Technology decisions (Phase 0, decided jointly)

| Decision | Recommendation | Rationale |
|----------|----------------|-----------|
| Language | **Go** (alternative: Rust) | Goroutines + channels make per-client readers/writers and responsive clients simple; single toolchain; good YAML/JSON libs; `golangci-lint` covers lint requirement. Rust (tokio + egui) is a strong alternative if both members prefer it. |
| GUI toolkit | Go: **Fyne** · Rust: **egui/eframe** · C++: **Qt** | Cross-platform, event-loop friendly, no curses. |
| World format | **YAML** | Matches subject example, human-editable. |
| Build tool | Go: **Makefile** wrapping `go` · Rust: Cargo + Makefile/`just` | Makefile exposes the exact target names the evaluation expects. |
| Logging | JSON lines to stdout (INFO) / stderr (WARN, ERROR) + optional file | Easy to parse with `jq`. |
| Concurrency model | One reader + one writer task per client, single game-state owner (actor/goroutine with a command channel) **or** mutex-guarded world | Actor model avoids lock bugs; document choice in "Architecture". |

### Proposed repository layout

```
/
├── README.md
├── DEVELOPMENT_PLAN.md
├── Makefile                  # Ivan
├── world/                    # Ivan — YAML data
├── server/
│   ├── net/                  # Ivan — listener, framing, client I/O
│   ├── session/              # Ivan — state machine, auth
│   ├── dispatch/             # Ivan — parser, router, error mapping
│   ├── events/               # Ivan — broadcast scopes
│   ├── logging/              # Ivan — structured logger, abuse detection
│   ├── world/                # Ivan — model, loader, validator
│   ├── combat/               # Ivan
│   └── quest/                # User2
├── client/
│   ├── protocol/             # Ivan — shared client library
│   ├── cli/                  # Ivan
│   └── gui/                  # User2
├── tests/                    # Both — integration & protocol tests
└── docs/
    └── protocol-decisions.md # Both — decision log (§4)
```

---

## 4. Protocol decision log (Phase 0 — must be agreed before coding handlers)

The RFC is intentionally incomplete and has inconsistencies. Each item below needs a decision recorded in `docs/protocol-decisions.md` and later in README → "Protocol Implementation". Owner = who drafts the proposal; both approve.

| # | Issue in RFC / subject | Owner | Proposed decision |
|---|------------------------|-------|-------------------|
| P1 | `WHO`: RFC says `OK players=<n>`; subject example returns `OK {"room":[...],"server":N}`; GUI needs room **and** server counters | Ivan | Pick one format, document deviation; GUI may also derive room count from `LOOK` + `PRESENCE` events |
| P2 | No error code for unknown command, malformed syntax, missing args, command before `CONNECT`, invalid username | Ivan | Add codes in unused ranges (e.g. `400 UNKNOWN_COMMAND`, `400 BAD_SYNTAX`, `403 NOT_AUTHENTICATED`, `202 INVALID_NAME`) — documented as extensions |
| P3 | Code `404` shared by three messages | Ivan | Keep as RFC (clients must read message text) |
| P4 | `MOVE` argument set (north/south/east/west/up/down?) and aliases | Ivan + User2 | Fixed direction list; world data uses the same keys |
| P5 | Group semantics: can you `GROUP JOIN` without invite? Group ID format? What happens on leader disconnect? | Ivan | Join requires a pending invite; group auto-dissolves when empty |
| P6 | No event defined for combat results, yet subject requires broadcasting them | Ivan | e.g. `EVT ROOM COMBAT <attacker> <target> <damage> <target_hp>`, `EVT ROOM DEATH`, `EVT ROOM RESPAWN` (extension, documented) |
| P7 | Quest completion: automatic vs manual; event on completion | User2 | e.g. completion via `QUEST <npc>` when objectives met, plus `EVT QUEST COMPLETE <quest_id>` |
| P8 | `TALK` response: RFC plain text vs subject example JSON | Ivan | Choose one; GUI/CLI must handle both for interoperability |
| P9 | Item/NPC IDs in `LOOK` vs display names — clients need names | Ivan | `LOOK` returns IDs per RFC; display names resolvable by ID prefix convention or an extension field — decide and document |
| P10 | Limits: line length, chat rate, connections per IP | Ivan | 1024 B/line, token bucket per client, max N connections/IP/minute |

> **Rule:** clients must stay compatible with other groups' servers → clients parse strictly-RFC responses first and treat our extensions as optional.

---

## 5. Interface contracts (agreed at end of Phase 0)

These boundaries let Ivan and User2 work in parallel with minimal blocking.

1. **World API** (Ivan provides, used by the dispatcher and the quest system)
   - `LoadWorld(path) → World, error` (with validation)
   - `World.Room(id)`, `World.Exits(room)`, `World.FindItemInRoom(room, idOrName)`, `World.FindNpcInRoom(room, idOrName)`
   - `World.MoveItem(itemInstance, from, to)` — atomic, guarantees uniqueness
   - `World.SpawnRoom()` (start), `World.SafeRoom()` (respawn)
2. **Game API** (combat: Ivan; quests: User2 provides, Ivan's dispatcher calls)
   - `Combat.Attack(player, npcRef) → AttackResult | error(404/405)`
   - `Combat.Status(player) → StatusResult`
   - `Quest.Request(player, npcRef) → QuestInfo | error(404/406)`, `Quest.List(player)`
   - `Quest.OnEvent(player, event)` — hooks called by Ivan's handlers on TAKE / DROP / kill / talk
   - All return **domain results**; formatting to wire text happens in the dispatcher (Ivan) — single place for protocol output.
3. **Event bus** (Ivan provides, combat and quest logic use it)
   - `Broadcast(scope: Room(id) | Global | Group(id) | Player(name), line)`
4. **Logger** (Ivan provides) — `log.Info/Warn/Error(event_type, fields…)`; combat, quest and world-change events are logged through it (combat: Ivan, quests: User2).
5. **Client protocol library** (Ivan provides, User2's GUI consumes)
   - `Connect(host, port, name)`, `Send(cmd)`, channel/callback of typed messages: `Ok{data}`, `Err{code,msg}`, `Event{scope,type,args}`; request/response correlation (responses are in-order per connection).

Until a real implementation exists, each side codes against **stubs/mocks** of these interfaces.

---

## 6. Phases & timeline

Assumes ~4 weeks. Adjust dates when the project start/deadline is fixed.

### Phase 0 — Kick-off & design (Days 1–3) — *both*
- [ ] Read subject + RFC together; fill §4 decision log
- [ ] Choose language, GUI toolkit, concurrency model
- [ ] Agree interface contracts (§5), repo layout, coding standards
- [ ] **Ivan:** repo skeleton, Makefile with all targets (stubs), linter, `.gitignore`, CI
- [ ] **User2:** quest design draft

**Milestone M0:** `make build` / `make lint` pass on empty skeleton; decisions merged.

### Phase 1 — Foundations (Week 1)
| Ivan | User2 |
|------|-------|
| TCP server, per-client reader/writer, line framing (fragmentation + coalescing tests) | Quest design: objectives, rewards, completion flow |
| YAML schema + full world file (≥ 8 rooms, loops, branch, NPCs, items, quests) | |
| Greeting, `CONNECT`, `QUIT`, disconnect cleanup, `NAME_IN_USE` | GUI toolkit spike: window, layout skeleton (room panel, chat tabs, log, inventory, buttons) |
| Dispatcher + error mapping, unknown/malformed command handling | |
| Structured JSON logger (connections, commands, responses) | |
| World loader + validator (exits, refs, reachability, unique IDs) with unit tests | |
| World model: item instances, ID/display-name lookup (multi-word, case-insensitive) | |

**Milestone M1:** a client can connect via `nc`, `CONNECT`, `QUIT`; server loads and validates the real world file.

### Phase 2 — Core gameplay (Week 2)
| Ivan | User2 |
|------|-------|
| `LOOK`, `MOVE` + `PRESENCE ENTER/LEAVE` | Quest engine: progression tracking via hooks, validation, rewards |
| `CHAT` (GLOBAL/ROOM/GROUP), `WHO`, `EVT STATS` | `QUEST`, `QUESTS` (+ completion command if chosen) |
| `TAKE`, `DROP`, `INVENTORY`, `TALK` wired to World API | Quest events + logging calls |
| `GROUP CREATE/INVITE/JOIN/LEAVE` + group events | |
| Shared client protocol library | |
| Combat engine: HP, damage formula, initiative, counter-attack, death/respawn | |
| `ATTACK`, `STATUS` + extra combat commands (`DEFEND`, `FLEE`…) | |
| Combat events + logging calls | |

**Milestone M2:** all RFC commands implemented server-side; two `nc` sessions can play together.

### Phase 3 — Clients & hardening (Week 3)
| Ivan | User2 |
|------|-------|
| CLI client: concurrent event display, friendly aliases, help | GUI client on shared library: room view, exits, items, NPCs, players |
| Logging: world changes, quest progress, abuse detection (flood, rapid connects), rate limits | GUI: inventory + TAKE/DROP buttons, auto-refresh after TAKE/DROP/MOVE |
| Robustness: slow/dead clients, mid-send disconnect, oversized lines, invalid UTF-8, control chars | GUI: chat tabs (Global/Room/Group) separate from log, action buttons, counters, TALK dialogue |
| Load test: many concurrent clients | GUI handles both IDs and display names |

**Milestone M3:** full playthrough (both quests, combat, death/respawn) possible from CLI **and** GUI simultaneously.

### Phase 4 — Integration, interop, docs (Week 4)
- [ ] **Both:** end-to-end test scenarios (§8), bug bash, fix list
- [ ] **Both:** interoperability session — our clients vs other groups' servers and vice versa; log every incompatibility
- [ ] **Ivan:** README sections — Instructions, Architecture, Protocol Implementation, Combat System, World Design, Server Logging, Building and Running
- [ ] **User2:** README sections — Description, Quest System
- [ ] **Both:** Testing, Group Contributions, Resources (incl. AI usage)
- [ ] **Both:** evaluation rehearsal — each explains the other's component and performs a small live modification

**Milestone M4 (Release):** tag `v1.0`, clean clone → `make install && make build && make run-server` works, README complete.

---

## 7. Git workflow

- **Branches:** `main` (always builds) ← `feature/<owner>-<topic>` (e.g. `feature/ivan-dispatcher`, `feature/user2-quests`). Optional `dev` integration branch if merge conflicts become frequent.
- **Pull requests:** every change goes through a PR reviewed by the **other** member (this also builds shared understanding for the evaluation). Merge only when build + lint + tests pass.
- **Commits:** Conventional Commits — `feat(server): add MOVE handler`, `fix(gui): refresh room after DROP`, `docs(readme): combat section`, `test(protocol): fragmentation cases`.
- **Both members must have commits across the history** (evaluation requirement) — avoid one person merging/squashing everything under their name.
- **Tags:** `m0`…`m4` at each milestone.
- **Never commit:** binaries, build output, logs, IDE files (`.gitignore`).

### Team rituals
| When | What |
|------|------|
| Daily (10 min, async ok) | Done / doing / blocked — especially interface changes |
| End of each phase | Milestone demo + retro, re-plan next phase |
| Any interface change (§5) | Announce first, update contract, then code |

### Task tracking
Use a board (GitHub Projects / Trello) with columns **Backlog → In progress → Review → Done**; one card per checklist item in §6, labelled by owner (`ivan`, `user2`, `shared`) and component (`server`, `cli`, `gui`, `world`, `docs`).

---

## 8. Testing strategy

| Level | Owner | What |
|-------|-------|------|
| Unit | Ivan | Line framing (split/merged packets), parser (case-insensitivity, multi-word args), error mapping, logger format |
| Unit | Ivan | World validator (broken exit, missing ref, unreachable room), item uniqueness, name/ID lookup, damage formula, respawn |
| Unit | User2 | Quest progression, completion validation, rewards |
| Protocol / integration | Both | Scripted TCP sessions (expect-style): handshake, every command OK + every error path, event delivery to correct scopes |
| Multiplayer | Both | 2–N clients: presence events, chat scopes, item taken by A disappears for B, group lifecycle, disconnect during broadcast |
| Robustness | Ivan | Oversized lines, invalid UTF-8, control chars, flood → rate limit + WARN log, abrupt disconnects |
| Gameplay | Ivan | Combat to death → respawn, full map circuit |
| Gameplay | User2 | Full quest playthroughs |
| Interop | Both | Our CLI/GUI vs other groups' servers; their clients vs our server |
| Manual | Both | `nc`/`telnet` session checklist kept in README → "Testing" |

---

## 9. Definition of Done (per task)

1. Code builds, `make lint` clean, typed where the language supports it.
2. Tests added/updated and passing.
3. Behaviour matches RFC or the deviation is recorded in `docs/protocol-decisions.md`.
4. Relevant log events emitted.
5. PR reviewed and approved by the other member.
6. README section updated if behaviour is user-visible.

---

## 10. Risks & mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Interface drift between server core and game logic | Integration delays | Contracts in §5 + stubs; changes announced before coding |
| Broadcast blocks on a slow/dead client | Server freeze | Per-client write queue, non-blocking sends, drop/kick on overflow |
| Race conditions on shared world state | Item duplication bugs | Single state owner (actor) or one lock; uniqueness tests |
| GUI freezes while receiving events | Fails requirement | Network on background thread; UI updates via toolkit's main-thread mechanism |
| RFC ambiguity breaks interop with other groups | Peer-review failure | Strict RFC first, extensions optional, interop session in Phase 4 |
| Unbalanced commit history | Evaluation issue | Each owner commits own work; PRs not squashed under one author |
| AI-generated code not understood | Evaluation failure | Every AI-assisted piece reviewed and explained by the other member; AI usage listed in README → Resources |
| Scope creep (extra features) | Missed deadline | Mandatory part first; extras only after M3 |

---

## 11. Ownership summary

| Component | Owner | Reviewer |
|-----------|-------|----------|
| Networking, sessions, dispatcher | Ivan | User2 |
| Chat, groups, events, WHO/STATS | Ivan | User2 |
| Item/NPC command handlers (TAKE/DROP/INVENTORY/TALK) | Ivan | User2 |
| Server logging & abuse detection | Ivan | User2 |
| Shared client protocol library | Ivan | User2 |
| CLI client | Ivan | User2 |
| Build tool, lint, CI | Ivan | User2 |
| World data (YAML) | Ivan | User2 |
| World loader, validator, model | Ivan | User2 |
| Combat system (ATTACK/STATUS/DEFEND/FLEE) | Ivan | User2 |
| Quest system (QUEST/QUESTS/+) | User2 | Ivan |
| GUI client | User2 | Ivan |
| Protocol decision log, tests, README | Both | Both |
