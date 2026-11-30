# Protocol decision log

Decisions for the points where RFC 42TAP is incomplete or inconsistent.
Numbering follows `DEVELOPMENT_PLAN.md` §4. A decision becomes **Accepted**
once both team members approve it; accepted ones go to README → "Protocol
Implementation".

Compatibility rule: our clients parse the strict RFC form first and treat every
extension below as optional, so they keep working with other groups' servers.

## P1 — `WHO` response (Proposed, Ivan)

The RFC says `OK players=<count>`; the subject example shows
`OK {"room":[...],"server":N}`.

**Decision:** the server follows the RFC: `OK players=<count>`. The GUI gets the
room counter from `LOOK` and `PRESENCE` events, the server counter from `WHO`
and `EVT STATS`. Our clients also accept the JSON form from other servers.

## P2 — Missing error codes (Proposed, Ivan)

The RFC has no errors for invalid input. **Extension:**

| Line | When |
|------|------|
| `ERR 202 INVALID_NAME` | Bad username |
| `ERR 400 UNKNOWN_COMMAND` | Command does not exist |
| `ERR 400 BAD_SYNTAX` | Missing or extra arguments, invalid UTF-8, control characters, line too long |
| `ERR 403 NOT_AUTHENTICATED` | Any command except `CONNECT` and `QUIT` before `CONNECT` |
| `ERR 403 ALREADY_AUTHENTICATED` | Second `CONNECT` |
| `ERR 403 NOT_INVITED` | `GROUP JOIN` without an invitation |
| `ERR 403 NOT_GROUP_LEADER` | `GROUP INVITE` by a non-leader |
| `ERR 404 PLAYER_NOT_FOUND` | `GROUP INVITE` of an unknown player |
| `ERR 429 RATE_LIMITED` | Command or chat limit exceeded |
| `ERR 500 INTERNAL_ERROR` | Unexpected server failure |
| `ERR 501 NOT_IMPLEMENTED` | Temporary: an RFC command without a handler yet. Must be gone before release |

An empty line is answered with `ERR 400 BAD_SYNTAX`, so every line gets exactly
one response.

Clients must read the message text, not only the code.

Username rule: 1–32 characters, Unicode letters and digits, `_` and `-`
(combining marks allowed after the first character). Names are unique without
regard to case: `alice` and `Alice` cannot both be connected.

A trailing `\r` is stripped, so telnet clients work. An unterminated line at
disconnect is discarded.

## P3 — Code `404` is shared (Proposed, Ivan)

Kept as in the RFC. Clients distinguish the cases by message text.

## P4 — `MOVE` directions (Proposed, Ivan + User2)

`north`, `south`, `east`, `west`, `up`, `down`, case-insensitive. World data
uses the same keys. Short forms (`n`, `s`, …) exist only in the CLI client and
are expanded before sending. Anything else returns `ERR 301 NO_EXIT`.

## P5 — Group semantics (Proposed, Ivan)

- `GROUP CREATE` makes the sender the leader. Group IDs are `g1`, `g2`, …
- Only the leader can invite. The target receives `EVT GROUP INVITE <leader>`.
- `GROUP JOIN <leader-name>` (RFC syntax) requires a pending invitation.
- If the leader leaves or disconnects, the longest-standing member becomes
  leader and pending invitations are cancelled.
- A group with no members is deleted.
- A player belongs to at most one group (`ERR 402 ALREADY_IN_GROUP`).

## P10 — Limits (Proposed, Ivan)

Defaults, all configurable by server flags:

| Limit | Default | On excess |
|-------|---------|-----------|
| Line length, including `\n` | 1024 bytes | `ERR 400 BAD_SYNTAX`, rest of the line discarded |
| Commands per client | burst 20, then 10/s | `ERR 429 RATE_LIMITED`, WARN log |
| Chat messages per client | burst 5, then 1/s | `ERR 429 RATE_LIMITED`, WARN log |
| New connections per IP | 30 per minute | Connection closed, WARN log |
| Outgoing queue per client | 256 messages | Client disconnected, WARN log |

## Owned by User2 (to be filled)

- P6 — combat events
- P7 — quest completion
- P8 — `TALK` response format
- P9 — IDs vs display names in `LOOK`
