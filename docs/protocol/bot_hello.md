# The bot hello (round 907, OURS)

A client that runs a bot can say so to the server, and the server answers under a policy its
operator sets: bots allowed, only the client's built-in bot, or none; with an optional limit on
declared bots per address. Everything here is OpenSRO's own design: the original game has
nothing of the kind, so there is nothing to compare it with.

**It is whatever the client says.** A bot that declares itself is known to the server and falls
under the operator's policy. A bot that does not say so is **not detected by this, and nothing
here tries to detect it**. A client that is refused and plays on with its bot anyway is such an
undeclared bot. The policy governs honest bots -- OpenSRO's own (the client's built-in bot, the
official bot programs) and any other that chooses to follow it. It is not an anti-cheat, and is
described to operators that way.

## On the wire

Two messages in OpenSRO's own framing, beside the device hello (`0x000B`, `device_id.md`).

| | |
|---|---|
| `0x000C` `session.OpBotHello`, client -> server | `u8 version` (1), `u8 kind`, `u8 state`. Exactly 3 bytes. |
| `0x000D` `session.OpBotAnswer`, server -> client | `u8 version` (1), `u8 verdict`, `u8 policy`. Exactly 3 bytes. |

| Field | Values |
|---|---|
| `kind` | 1 = a program of its own with no game client: it speaks the wire itself (`external`). 2 = a program beside a running client, acting through the client (`beside-client`). 3 = the client's built-in bot (`builtin`). |
| `state` | 1 = a bot plays, or is about to play, this session. 0 = it no longer does. |
| `verdict` | 1 = accepted, the state is recorded. 2 = refused, this server allows no bots. 3 = refused, this server allows only the built-in bot. 4 = refused, too many bots from this address. |
| `policy` | the server's policy at that moment, so the client can say it: 1 = allowed, 2 = built-in only, 3 = refused. |

The names in brackets are what the server's log, metrics, GM console and control API call the
kinds. Test vectors (`server/internal/bot` `TestHelloCodec`, `TestAnswerCodec`): an external bot
turning on is `01 01 01`; the built-in bot turning off is `01 03 00`; "accepted, policy allowed"
is `01 01 01`; "only the built-in bot here" is `01 03 02`.

### When

- **Any time on the game connection**: before the login, or after it.
  - A bot with no client sends it with, and after, its device hello and before its `0x6102`
    (or the older `0x0001`).
  - A client sends it when its bot is turned on or off while playing.
- **Every hello the server can read is answered with exactly one `0x000D`, in order.**
- It is not sent on the short connections a client opens for the server list's status, the
  theme or the pack list.
- The original client never sends it. The retail listener's handlers do not have it: its
  gateway and agent answer only the opcodes they name and drop every other one, so a `0x000C`
  there is dropped unanswered.

### What the server answers

For a hello with `state` 1, in this order:

1. **The policy.** `refused`: verdict 2. `builtin` and a kind other than 3: verdict 3.
2. **The per-address limit**, when one is set: if that many *other* sessions from the same
   address already have their bot state on, verdict 4.
3. Otherwise verdict 1, and the session's state is on with that kind.

A hello with `state` 0 is always answered with verdict 1 and clears the session's state,
whatever the policy.

A session whose state is already on and sends `state` 1 again (perhaps with another kind) is
checked again, against the policy as it is then and with the new kind. It is not counted twice
against the limit: the session itself is left out of the count.

### A refusal

- **Before the login:** the server sends the answer, reads at most one more frame from the
  connection **without acting on it**, and closes. So no login follows on it: a login, a
  registration or anything else behind the hello is dropped, and a further hello gets no second
  answer. If no frame comes, the connection is closed 2 seconds after the answer
  (`session.BotRefusedGrace`, OURS).
  - A client **may send its login right behind the hello** (a bot with no client must: an older
    server never answers the hello, so it cannot wait for an answer first) and still gets the
    answer. Reading that frame before closing is what makes the close an orderly one: closing
    with the login unread could reset the connection before the client had read the answer.
  - After the answer the client reads the end of the stream.
- **After the login:** the session stays logged in and playing, and is **not a bot**. The client
  keeps its bot off. This holds for a session whose state was on, too: a refused hello leaves
  the session's state off (OURS choice: the answer says "no", so the server's record is "no").
- A client that ignores a refusal is an undeclared bot, which this does not detect.

### A hello the server cannot read

Another version byte, a payload that is not 3 bytes, a kind outside 1..3 or a state outside 0..1:
the hello is ignored and logged exactly as an unreadable device hello is (a version the server
does not know at DEBUG, as a newer client on an older server is not a fault; anything else at
WARN). **It gets no answer** and changes nothing.

### Compatibility

- **An older server** drops the hello, as its handler chain drops any opcode nobody handles, and
  answers the login as before. So a client that has had **no `0x000D` by the time its login is
  answered** knows the server predates this, or could not read its hello.
- **An older client** never sends one and is, to the server, not a bot.
- **A future version**: a server that does not know the version byte ignores the hello (no
  answer); the client reads that as above.

## The policy

Both settings default to today's behaviour: nothing is refused.

| Flag | Env | Default | What |
|---|---|---|---|
| `-bot-policy` | `OPENSRO_BOT_POLICY` | `allowed` | `allowed`: any declared bot is accepted. `builtin`: only kind 3. `refused`: none. A value outside these stops the server at startup, as the other login settings do. |
| `-max-bots-per-ip` | `OPENSRO_MAX_BOTS_PER_IP` | 0 (off) | sessions from one address whose bot state is on at once; the next hello with state 1 from it is refused with verdict 4. 0..65535. |

- **The address** is identified the way the per-IP account limit identifies it (`ipOf`: the
  connection's address without the port). Behind a proxy every player has the proxy's address
  unless `-proxy-trusted` is set (`deploy/README.md`, "Behind a proxy"). A session with no
  address of its own is never limited.
- **Live.** Both are fields of the settings registry (`bot_policy`, `max_bots_per_ip`;
  `docs/CONTROL_API.md`), read on every hello. A change through the control API applies to the
  hellos from then on; **sessions already accepted stay** until they declare again or end. With
  `-control-state-file` an override outlives a restart, as every other setting's does.
- **What is counted.** Sessions whose bot state is on, from the accepted hello until a hello
  with state 0, a refused hello, or the connection's end -- whether the account is at the login,
  at character select or in the world.

## What the server does with the state

- **It is kept on the session** (the kind, on or off), as the device id is, and released with
  the session. Nothing is stored in the database.
- **The login line** gains `bot=<kind>` after `device=<tag>`:
  `msg=login account=<name> ip=<address> result=<r> device=<tag> bot=<kind>`, with `-` for none,
  else `external`, `beside-client` or `builtin`. It says what the connection declared before
  that login.
- **A hello after the login** logs its own INFO line:
  `msg="bot hello" account=<name> ip=<address> kind=<kind> state=<0|1> verdict=<verdict>`.
- **A hello refused before the login** logs
  `msg="bot hello refused before login" ip=<address> kind=<kind> state=1 verdict=<verdict>`
  (OURS addition: no login line follows on that connection, so without it the refusal would
  leave no trace). One accepted before the login is on the login line (and at DEBUG).
- The verdicts' names in the log and the metrics: `accepted`, `refused`, `builtin_only`,
  `address_limit`. Nothing is logged that the hello did not carry, beside the account and the
  address the session already has.
- **Metrics** (`server/internal/metrics`):
  - `opensro_bots_online{kind="external"|"beside-client"|"builtin"}`: a gauge of the sessions
    whose state is on now;
  - `opensro_bot_hellos_total{verdict=...}`: a counter of the hellos by verdict, plus
    `unreadable` for the ones ignored.
- **The GM console**: `/bots` lists the characters in the world whose bot state is on, with the
  kind (`docs/DEBUG_TOOLS.md`).
- **The control API** (`docs/CONTROL_API.md`): a player's entry has `bot` (the kind's name) when
  its state is on and no `bot` field otherwise; the status has `bot_policy` and `bots_online`.

`bots_online` and the gauge count **sessions**, so they include a bot that is logged in but at
character select; `/bots` and the player list show **characters in the world**.

## For a filter in front (OpenFilter)

- `0x000C` may arrive **before the login**. Add it to the pre-login opcode set beside `0x000B`,
  or a filter that holds connections to that set disconnects every bot that declares itself.
- The answer `0x000D` goes server -> client, also before the login.
- A filter must not rewrite or answer the hello: the server decides, and its refusal before the
  login closes the connection itself.
- A filter that wants its own rule on declared bots reads the three bytes above; the server's
  `GET /v1/players` and `GET /v1/status` say what it accepted.

## Limits (OPEN)

- **Clusters.** The state lives on the session of the process the client's connection reaches.
  When a character is handed to another process (round 869's game worlds on several
  processes), its session there is a new one and **the bot state does not follow it**; the
  per-address count is per process. Not built: carrying it in the hand-off. A single-process
  server (the default) is not affected.
- **The client's half.** Round 910: the client's bot bridge (`bot_bridge.md`) sends the hello
  with kind 2 when a program attaches, lets the program in only when the server accepts (or
  does not know the hello), and sends state 0 when the program leaves. Round 912: the client's
  built-in bot (kind 3, `bot_bridge.md`'s section on it) sends the hello when the player starts
  it, makes the bot only when the server accepts (or does not know the hello), says the
  verdict in words when it refuses, and sends state 0 when the bot stops.

## Code

`server/internal/bot` (the hello, the answer, the kinds, the policy),
`server/internal/session/bot.go` (the handler, the guard that closes a connection refused
before its login, the table of sessions, the rules),
`server/cmd/server/bot.go` (the flags), `server/internal/settings` (`bot_policy`,
`max_bots_per_ip`), `server/internal/gm/bots.go` (`/bots`),
`server/internal/session/control906.go` and `server/internal/control` (the API's fields),
`server/internal/metrics/game.go` (the metrics); `server/cmd/partybot -bot-kind` (a bot that
declares itself); tests in `server/internal/bot/bot_test.go`,
`server/internal/session/bot907_test.go`, `server/internal/control/control907_test.go`,
`server/cmd/server/bot907_test.go`.
