# The device id (round 905, OURS)

A current OpenSRO client sends the server an opaque, stable id for the PC it runs on, just before
it logs in. The server uses it, natively, for two operator settings -- a limit on how many accounts
may be logged in from one PC, and a list of banned PCs -- and a filter in front of the server
(OpenFilter) can read it for the same purposes. Everything here is OpenSRO's own design: the
original game sends nothing of the kind (its login, 0x6102, is `u8 content id, ID, password, u16
shard id` and no more, READ 0x4c9290; `opcodes/login.md`).

**It is whatever the client says.** An unmodified client reports it faithfully. A modified client
can send any id, or a new one every time, and deleting one file in the player's data folder makes
a new id too. It raises the cost of running many accounts from one PC and of coming back after a
ban; it does not prevent either. It is a first step, and is described to operators that way.

## On the wire

| | |
|---|---|
| Opcode | `0x000B` (`session.OpDeviceHello`, `DeviceId.OP_HELLO`), client -> server, OpenSRO's own framing |
| Payload | `u8 version` (1), then the id: 32 bytes. Exactly 33 bytes. |
| Reply | none |
| When | on the connection that logs in, immediately before each login request (`0x6102`, or the older `0x0001`) -- in practice in the same TCP write burst. Not on the short connections the client opens for the server list's status, the theme or the pack list. |
| Retail listener | never: the original client does not send it |

The server keeps the last hello a connection sends before its login, and the login that follows
is decided with it. A hello after the connection has logged in is ignored: the id is fixed at
login. A hello it cannot read -- another version, a payload of the wrong length, 32 zero bytes --
is ignored and logged (a version it does not know at DEBUG, as a newer client on an older server
is not a fault; anything else at WARN), and the connection logs in as a client without one.

### Compatibility

- **An older client** (before round 905) sends no hello. The server treats it as an **unknown
  device**: it is never counted against the per-device limit and no device ban can match it. It
  is let in unless the operator sets `-require-device-id`, which refuses it (below). The original
  client on the retail listener is an unknown device too.
- **A current client on an older server**: the server's handler chain ignores an opcode nobody
  handles, so the hello is dropped and the login is answered as before.
- **A future version**: a server that does not know the version byte treats the connection as an
  unknown device.

## The id

The client derives the id from its character lock token for that server
(`client/scripts/ui/character_lock_device.gd`, round 788): 32 random bytes from Godot's
`Crypto.generate_random_bytes`, kept as 64 lower-case hex characters in
`user://character_lock.cfg`, section `devices`, key `<host>:<port>` lower-cased (the address as
the player's server list has it). The id is

```
id = SHA-256( "opensro-device-id-v1:" + token )      the token's 64 hex characters as text
```

Test vector (`server/internal/device` `TestFromTokenVector`, `client/scripts/net/device_id_test.gd`):
token `000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f` gives id
`eb6bc53e8e9ec862a14c68718459b1d102989196a30ebfbb70d55ce92c0ea482`.

Why the token, and not a new value or facts about the machine:

- **It is already what is wanted.** A random value made once per profile and server and stored in
  the user's data folder (`%APPDATA%\Godot\app_userdata\...` on Windows, `~/.local/share/godot/
  app_userdata/...` on Linux), not in the install: it survives restarts and client updates, a
  fresh profile (another Windows or Linux user, a wiped data folder) gets a new one.
- **No hardware fact** -- no serial, no MAC address, no disk or board id -- is read, sent or kept,
  so nothing about the machine can be recovered from the id, on the wire, in a log or in the
  database.
- **One id per server.** Two servers see two unrelated ids for one PC and cannot match their
  players up through it. One PC that reaches one server by two addresses (a host name and its IP)
  has two ids there (OPEN: an operator's players normally use the one address in the server list).
- **One way.** The token is the key a remembered PC uses to pass the account PIN; the server stores
  only its SHA-256 for that (`docs/protocol/pin.md`). The id is a different SHA-256 of it, so
  knowing the id -- from a log, the GM console, a filter -- gives the token away no more than
  knowing the stored hash does. The token itself is still never printed.
- **Remembered PCs keep working.** A PC remembered before round 905 keeps its token, and the id is
  derived from it. Before round 905 the token was made only when "Remember this PC" was ticked;
  now it is made at the first login to a server. The character lock's status request then always
  carries it, and the server lets only a token the account remembers past the PIN, so a token
  that was never remembered changes nothing there.

The **tag** is the id's first 12 hex characters: what the server's login line logs and the GM
console shows. `-` stands for no device.

## What the server does with it

Three settings, all off by default, so a server that sets none of them behaves as before:

| Flag | Env | Default | What |
|---|---|---|---|
| `-max-accounts-per-device` | `OPENSRO_MAX_ACCOUNTS_PER_DEVICE` | 0 (off) | accounts logged in with one id at once. The next login from it is refused `[2,8]` and the connection closed |
| `-require-device-id` | `OPENSRO_REQUIRE_DEVICE_ID` | off | refuse a login without an id `[2,6]` and close the connection: older clients, and the original client on the retail listener |
| the ban list | -- | empty | `device_bans`, set from the GM console (below). A banned id's login is refused `[2,2,1, reason, end]` and the connection closed |

Where they sit in a login (`session.LoginService`, `opcodes/login.md`, "What OpenSRO does"):

1. A connection already logged in: `[2,3]`, as before.
2. **The device rules, before the password is checked**: no id under `-require-device-id`, then a
   banned id. A banned PC learns nothing about the account it tried, and its attempts do not count
   against the account's wrong-password tolerance.
3. The password and the account's own blocks, a full server -- as before.
4. The admission: already connected, the per-IP limit, then **the per-device limit**, then
   inspection.

The refusals use the original's own answers, so every client shows its own message (MEASURED,
the client's English text):

| Refusal | `0xA102` | What the client shows | Older `0x0001` reason |
|---|---|---|---|
| banned PC | `[2,2,1, reason, end]` (READ, the account block's) | "This account has been banned from the server and can no longer be used to access SRO. Please contact the SRO Administration for more information." / "Account Ban Reason:" the ban's reason / "Unban Time/Date:" its end (forever: 100 years on) | `this PC is blocked: <reason> (until <end>)` |
| too many accounts on the PC | `[2,8]` (READ, the per-IP limit's) | "Cannot connect to the server because access to the current IP has exceeded its limit." | `too many accounts are connected from this PC` |
| no id, required | `[2,6]` (READ, the generic failure) | "Failed to connect to server.(C7)" | `this server needs a newer client: please update the game` |

The original has no device refusal; these are its nearest answers (OURS choice). The client words
the device limit as the address's and the PC ban as the account's: the ban's reason is the place to
say it is the PC (the GM console's default reason is "This PC is blocked by a game master.").

Every login line carries the tag, after the result (round 907 adds `bot=<kind>` after it): `msg=login account=<name> ip=<address> result=<r> device=<tag>`,
with the results `device_banned`, `device_limit` and `device_required` for the three refusals
(also the labels of `opensro_logins_total`). Only the tag is logged, never the whole id.

The per-device count is of the logged-in table (`session.OnlineAccounts`), as the per-IP count is:
an account counts from its login until its connection ends, wherever its character is. A limit on
connections per device is not offered: on OpenSRO one connection carries one login, and the hello
is sent only on that connection, so it would count the same thing; a filter that wants to count
raw connections counts them itself.

### The ban list

`device_bans` (created at startup beside the accounts, `server/internal/device`; in memory with
`-in-memory`):

| Column | |
|---|---|
| `serial` | `BIGSERIAL` key |
| `device_id` | the 32-byte id (`BYTEA`, indexed) |
| `reason` | what the player is shown |
| `executor` | the GM account that set it |
| `character` | the character it was taken from, so a GM can lift it by that name |
| `begin_at`, `end_at` | when; `end_at` NULL is forever. Lifting a ban sets `end_at` to that moment and keeps the row |

Nothing else about the device is stored. The id is already a one-way, per-server value with no
hardware fact behind it, so it is kept as it is; hashing it again would make another such value
and protect nothing more.

### The GM console (`server/internal/gm/devices.go`, `docs/DEBUG_TOOLS.md`)

- `/device <character>` -- an online character's device tag, how many accounts are logged in with
  it, and whether it is banned.
- `/devban <character> <30m|12h|7d|forever> [reason...]` -- bans the online character's device and
  ends every connection logged in with it. Refused for a GM's account, for a client that sent no
  id, and for a device already banned.
- `/devunban <tag|character>` -- lifts the bans of the device a tag (8 or more hex characters)
  names, or of the character a ban was taken from.
- `/devbans` -- the bans that hold, newest first.

## For a filter in front (OpenFilter)

- Read `0x000B` before login: a 33-byte payload, version 1, the id in bytes 1-32. Add `0x000B` to
  the pre-login opcode set, or a filter that holds connections to that set disconnects every
  current client.
- It arrives before the `0x6102`/`0x0001` on the same connection, so a filter can refuse a banned
  or over-limit device itself, before forwarding the login, with the answers in the table above.
- A login without a hello is an older client or a modified one. Whether to let it in is the
  filter's choice; the server's is `-require-device-id`.
- Show and store the tag (or a hash), not the whole id; the server logs only the tag.
- The filter must not rewrite the hello: the server makes its own decisions on it.

Round 907 adds a second hello beside this one, `0x000C`, with which a bot declares itself
(`bot_hello.md`); the login line carries it after the device tag, as `bot=<kind>`.

## Code

`server/internal/device` (the id, the hello, the ban list), `server/internal/session/device.go`
(the handler), `session.LoginService` (the rules), `session.OnlineAccounts` (the count),
`server/internal/gm/devices.go` (the console), `server/cmd/server/device.go` (the flags);
`client/scripts/net/device_id.gd`, `NetClient.login` / `gateway_login` (the hello);
`server/cmd/partybot -device-id` (a bot that sends one).
