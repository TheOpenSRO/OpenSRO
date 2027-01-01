# The bot bridge (round 910, OURS)

The client can let one program on the same PC play its character: a bot that runs **beside** the
client and acts **through** it. The client listens on a loopback port; the program attaches with
a token only a local user can read; from then on the program is handed every game frame the
client receives, and asks for actions with the same requests a client sends the server. The
client does not forward those requests. It reads each one and carries it out through the
function its own clicks and windows end in, so what is drawn, predicted and remembered by the
client stays right, and a request it has no entry for never reaches the server.

Everything here is TrueSRO's own design. The original game has nothing of the kind, so nothing
on this page was read from it or measured against it. Where the page says how a value was
established it says **built** (this is what the code does, and a test or the end-to-end run
shows it) or **read** (taken from the client's or the server's code).

This page is what a bot program is written against. The code: `client/scripts/bot/`
(`bot_bridge.gd` the listener, `bot_bridge_proto.gd` the messages, `bot_requests.gd` the request
table, `bot_actions.gd` what each request does). A working program in Go that speaks all of it:
`server/cmd/bridgebot`.

- No injection, no packet proxy, no memory reading: the client itself is the bot's hands.
- Off by default. With the setting off there is no listener, no token is read and the client
  behaves exactly as before.
- The server is told: the client sends the bot hello (`bot_hello.md`, kind 2 `beside-client`)
  before it lets the program in, and the operator's policy can refuse it.
- While a program is attached the client shows **Bot attached** on the screen, always.
- The player can still play by hand while a program is attached. Nothing is locked.

## Turning it on

| | |
|---|---|
| Setting | `user://settings.cfg`, section `[bot]`: `bridge` (bool, default `false`) and `bridge_port` (int, default `15795`, taken when it is 1024..65535, else the default). |
| In the game | Escape -> System -> Option -> **Extra Settings** -> "Let a bot program on this PC attach (bot bridge)". Apply or Confirm starts or stops the listener at once. There is no row for the port: it is set in the file. |
| Address | `127.0.0.1` only. There is no setting for another address. |
| Token | `user://bot_bridge.token` |

`user://` is Godot's user folder for the project: `%APPDATA%\Godot\app_userdata\TrueSRO\` on
Windows, `~/.local/share/godot/app_userdata/TrueSRO/` on Linux,
`~/Library/Application Support/Godot/app_userdata/TrueSRO/` on macOS.

The port's default is 15795 and not 15790: the server's own `-relay-listen` defaults to
`127.0.0.1:15790`, and a player may run both on one PC.

**The token.** When the listener starts and the file holds no token, the client writes one: 32
bytes from the operating system's random source (`Crypto.generate_random_bytes`), as 64
lower-case hex characters and a newline (65 bytes). A file that already holds 64 lower-case hex
characters (white space around them ignored) is kept, so the token is the same from one run to
the next until the file is deleted. The token is never logged, shown or sent: the program
proves it can read the file (below). It keeps a web page or another local user that can reach
the port from driving the character. If the file cannot be written the listener does not start.

Turning the setting off while a program is attached sends the program `DETACH`, tells the server
(bot hello, state 0), closes the listener and removes the label.

## Framing

The bridge speaks the game's own framing in both directions, little-endian throughout:

| Offset | Size | |
|---|---|---|
| 0 | 2 | `u16 size`: the payload's length in its low 15 bits (0..32767). The top bit is not set by the client and is ignored when read. |
| 2 | 2 | `u16 opcode` |
| 4 | 1 | 0 from the client; ignored when read |
| 5 | 1 | 0 from the client; ignored when read |
| 6 | size | the payload |

A `string` is a `u16` byte length followed by that many bytes of UTF-8, with no terminator.
`f32` is IEEE 754 single precision. Integers are two's complement.

Set `TCP_NODELAY` on the connection. The client sets it on its side. A program that leaves
Nagle's algorithm on will see its second small request held back for tens of milliseconds
whenever the first one had no reply (built: the tests saw exactly this before they set it).

## The bridge's own messages

The block `0x0018..0x001F` is the bridge's. Nothing on the game connection uses those opcodes in
either direction (read: no opcode constant in `server/` or `client/scripts` has one of the eight
values), so a frame with one of them on the bridge is never a game frame. `0x001D..0x001F` are
kept for later.

| Opcode | Name | Direction | Payload |
|---|---|---|---|
| `0x0018` | `ATTACH` | program -> client, the first frame | 34 bytes: `u8 version` = 1, `u8 kind` = 2, 32 bytes `proof` |
| `0x0019` | `ATTACHED` | client -> program | 3 bytes: `u8 version` = 1, `u8 verdict`, `u8 detail` |
| `0x001A` | `ARRIVAL` | client -> program | see below |
| `0x001B` | `REFUSED` | client -> program | `u16 opcode`, `u8 reason`, and for reason 3 only `string detail` |
| `0x001C` | `DETACH` | either way | empty |

### ATTACH

`proof` = SHA-256 of the 22 ASCII bytes `opensro-bot-bridge-v1:` followed by the token's 64
characters (the hex text as it is in the file, not the 32 bytes it spells; no newline). 86 bytes
are hashed.

Test vector: the token `000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f`
gives the proof `bef8992b646be958100c7de48167a1821e5199d816c73ea1aba0b8c97b9ab89a`
(`bot_bridge_test.gd`).

`kind` is the bot hello's kind, and 2 (a program beside a running client) is the only one the
bridge takes.

### ATTACHED

| `verdict` | Meaning | `detail` |
|---|---|---|
| 1 | attached. `ARRIVAL` follows at once. | 0 |
| 2 | wrong token | 0 |
| 3 | the character is not in the world, the client is loading, or the server gave neither an answer nor an echo in 5 s. Attach again later. | 0 |
| 4 | the server refused the bot | the server's verdict byte from its `0x000D`: 2 no bots on this server, 3 only the client's built-in bot, 4 too many bots from this address |
| 5 | another program is attached (or being attached) | 0 |
| 6 | unreadable: the first frame was not `0x0018`, was not 34 bytes, had another version or another kind; or no frame came in 5 s | 0 |

After any verdict but 1 the client closes the connection. The listener stays up, so the program
may connect and try again; there is no limit on tries and no delay imposed by the client.

### ARRIVAL

Sent right after `ATTACHED` 1, and again every time the client finishes loading after a world
entry, a zone change or a teleport (the moment the client itself reports "ready to play" to the
server). It is the character as the client has it at that moment.

| Field | Type | |
|---|---|---|
| name | `string` | the character's name |
| character id | `u32` | the id the server's spawn, move and combat frames use for this character |
| zone | `string` | the zone of the last enter-world or change-zone result, as the result spelled it (for example `jangan`) |
| frame region | `string` | the frame region of that result, as it spelled it: `"A/B"` in the field (for example `97/168`), `"dungeon/N"` in a dungeon (N the dungeon region id in decimal, 32768..65535) |
| x, y, z | 3 x `f32` | where the character stands, in the space described under "Coordinates" |
| heading | `f32` | radians, 0 <= heading < 2 pi; the character faces (sin heading, cos heading) on (x, z) |
| hp | `i32` | as the client's HUD has it |
| max hp | `i32` | as the client's HUD has it |
| server knows | `u8` | 1 = the server answered the bot hello and accepted; 0 = it did not answer (a server older than round 907) |

The payload is exactly `2 + len(name) + 4 + 2 + len(zone) + 2 + len(frame) + 25` bytes. Test
vector (`bot_bridge_test.gd`): name `Asha`, id 4242, zone `field`, frame `97/168`, position
(1.5, -2.5, 3.25), heading 1.25, hp 180 of 200, server knows 1:

```
04 00 41 73 68 61  92 10 00 00  05 00 66 69 65 6c 64  06 00 39 37 2f 31 36 38
00 00 c0 3f  00 00 20 c0  00 00 50 40  00 00 a0 3f  b4 00 00 00  c8 00 00 00  01
```

On the first bot step after ARRIVAL the client supplies the player's current
pace using the existing speed message (0x30D0, little-endian u32 character id,
f32 walk speed, f32 active speed). This local message goes only to the bot.
It covers buffs that were already active at attach. The last field is the
speed the client moves at, including walking or riding, since the bot uses
that field to time each leg. Subsequent updates are sent only when the
active pace differs from the last one passed on, including changes already
reported in the server's speed and buff messages. The built-in bot gets the
same update before its first step. The ARRIVAL layout is unchanged.

The client also tells the bot where the character stands (round 1195), with
the server's own stop message (0xB023: u32 character id, u16 region, three
f32 region-local x, y, z, u16 wire angle), local to the bot as well. The
server says nothing when a walk ends, and a walk can end early: at a wall, or
as soon as a blow reaches. The message is sent once the character has rested
150 ms after a walk the server announced, and whenever it rests more than 2
units from the place last told.

Two things a program should know about it:

- **The height can be unsettled.** `y` is the client's own height for the character at that
  moment. Right after a teleport the client may not have put the character on the ground yet
  (built: the end-to-end run saw `y` = 0.00 in the arrival after a teleport, and 20.83 for the
  same spot once the character stood on the terrain). `x` and `z` are right. A walk request's
  height is not used in the field anyway (below).
- **hp** is what the HUD shows. Before the client has had its first stats answer it is the
  enter-world result's.

### REFUSED

`opcode` is the request's. One request gets at most one `REFUSED`. A request that is carried
out gets **no** answer from the bridge: what happened is in the server's frames that follow.

| `reason` | Meaning | `detail` |
|---|---|---|
| 1 | the bridge has no entry for this opcode | absent (3 bytes in all) |
| 2 | the payload is not one of the layouts listed for this opcode | absent (3 bytes in all) |
| 3 | not possible now | a `string` for a person or a log: why. The texts are listed with each request; match on the reason, not on the text. |

The client decides in this order, and the first that applies is the answer:

1. `0x001C`: detach (below). Not counted against the rate.
2. The rate: more than the bucket allows -> reason 3, `too fast`.
3. No entry for the opcode -> reason 1.
4. The character is not in the world, or the client is loading -> reason 3
   (`the character is not in the world`, `the client is loading`).
5. The payload does not read -> reason 2.
6. The request's own rules (the table below) -> reason 3, or it is carried out.

**The rate.** A bucket of 50 requests that refills at 50 a second. Every request frame but
`DETACH` takes one, a refused one too; a request that finds the bucket empty is refused and
takes none. (Built: of 70 requests sent in one write right after two others, 22 were refused
`too fast`.)

### DETACH

- **From the program:** it stops. The client tells the server (bot hello, state 0), removes the
  label and closes the connection. It sends no `DETACH` back.
- **From the client:** the bridge was turned off, or the character left the world (the client
  went back to the login or character screens, or lost its game connection). The client closes
  the connection after it.
- A connection that drops without one is treated as the program's `DETACH`.
- A program that does not read: when more than 4 MiB wait for it the client closes the
  connection without a `DETACH` and tells the server.

## The attach, in order

```
program                         client                                server
   | -- TCP connect ------------> |
   | -- 0x0018 ATTACH ----------> |   (within 5 s, else ATTACHED 6)
   |                              |   another program holds the bridge?  ATTACHED 5 (sent on connect, the ATTACH unread)
   |                              |   34 bytes, version 1, kind 2?       else ATTACHED 6
   |                              |   proof right?                        else ATTACHED 2
   |                              |   character in the world, not loading? else ATTACHED 3
   |                              | -- 0x000C {01 02 01} ------------------> |  bot hello: kind 2, state 1
   |                              | -- 0x00FC {u32 token} -----------------> |  a ping, the fence
   |                              | <------------------ 0x000D {01 v p} ---- |  the answer, when the server knows bots
   |                              | <------------------ 0x00FD {u32 token} - |  the ping's echo, always
   | <-- 0x0019 ATTACHED -------- |
   | <-- 0x001A ARRIVAL --------- |   (verdict 1 only)
   |                              | -- 0x000E {01} ------------------------> |  the view again (view_again.md)
   | <-- every game frame ------- | <------------------ 0x000F, spawns ... - |
```

- **Accepted** (`0x000D` verdict 1): `ATTACHED` 1, `ARRIVAL` with server knows = 1.
- **Refused** (`0x000D` verdict 2, 3 or 4): `ATTACHED` 4 with that verdict in `detail`; the
  connection closes; the listener stays. The server holds no bot for the session, so no state 0
  is sent.
- **A server that does not know the hello** drops it unanswered. The ping behind it is always
  echoed, in order, so when the echo with the client's token arrives and no `0x000D` came before
  it, the client knows: `ATTACHED` 1, `ARRIVAL` with server knows = 0. Such a server does not
  know `0x000E` either: the bodies already in view are then not sent again. (A server that
  does not echo the ping either gives neither and falls under the next line.)
- **Neither in 5 s:** `ATTACHED` 3, and the client sends the hello with state 0 in case the
  first is read after all. It does the same when the program's connection drops while the
  server's answer is awaited.
- The `0x000D` that decided the attach is **not** passed to the program. With an accepting
  server the fence's `0x00FD` arrives after `ATTACHED` 1 and **is** passed on like any frame, as
  is the `0x000F`: a program sees one ping echo and one `0x000F` it did not ask for.
- When the attach ends (the program's `DETACH`, a dropped connection, the bridge turned off, the
  character leaving the world) the client sends `0x000C {01 02 00}`. On a zone change or a
  teleport the session is the same and nothing is sent again.

**Built** (the end-to-end run, lane server from this branch): a wrong token got
`ATTACHED verdict=2`; the right one `verdict=3` until the character stood in the world, then
`verdict=1`, and the server logged
`msg="bot hello" account=fqa910 ip=127.0.0.1 kind=beside-client state=1 verdict=accepted`; a
second program meanwhile got `verdict=5`; under `-bot-policy refused` the program got
`verdict=4 detail=2` and the server logged `verdict=refused`; the program's `DETACH` gave
`kind=beside-client state=0 verdict=accepted`.

## What the program is sent

From `ATTACHED` 1 on, **every game frame the client dispatches**, opcode and payload unchanged,
in the framing above (bytes 4 and 5 are 0 whatever the server sent), in the order the client
reads them.

- **When.** At the moment the client dispatches a frame to its own code, and before that code
  runs. This is usually the moment it arrived. While the client reads a large spawn group over
  several rendered frames it holds some later frames back (moves of players it has not read
  yet, everything behind a zone change's result) and dispatches them when the group is done;
  the program gets them then, in that order (built: `bot_bridge_test.gd`).
- **The client is a step behind the program** for an instant: the program holds a frame before
  the client has acted on it. A request that names something from a frame the program has only
  just been handed can be refused 3 because the client does not show it yet. Two cases are
  longer than an instant:
  - a kill's drops: the client shows an item a monster dropped only when that monster's death
    begins on its screen, at most 5 s after the item's frame (read: `DropHold`). A pick-up
    before that is refused 3 `no such item on the ground in view`. Ask again. (Built: a pick-up
    20 ms after the drop's frame was refused; one 3 s later was carried out.)
  - a loading screen: every request is refused 3 `the client is loading` until the next
    `ARRIVAL`.
- **Nothing from before the attach** is sent again by the bridge itself. What the program needs
  from before:
  - the players, their pets, the program's own character's pets and the NPCs in view: the
    client asks the server for them once, right after `ARRIVAL` (`view_again.md`), and they
    arrive as ordinary spawn frames (`0x3017` / `0x3019` / `0x3018` groups, `0x3015`,
    `0x30C8`) after a `0x000F` whose second byte is 1. If that byte is 2 (asked within 5 s of an
    earlier one: a program that detached and attached again at once) nothing is sent, and the
    client asks once more 5.5 s later by itself.
  - the monsters, the items on the ground, the character's stats, bag, worn items and skills:
    the program asks for them itself with the list requests below, as a client does when it
    arrives.
- The program also sees the answers to what the **player** does by hand and to what the client
  asks for by itself (its own pings and list requests), since those are frames like any other.
- The game frames' own layouts are not on this page: they are the server's, in
  `server/internal/session` and its packages and in `docs/protocol`. The Go driver decodes the
  few it needs with the server's own decoders.

## Coordinates

Read from the client's code (`DestMoveNet`, `UserSpawnNet`, `DungeonWorld`, `NetClient.wire_y`),
and built: the walks of the end-to-end run were computed with these formulas.

**In the field** every world point the server sends is relative to the frame region `"A/B"` of
the last arrival. A region id is a `u16`: `(a << 8) | b`, each region 1920 units square. For a
point given as region `(a, b)` and region-local `(lx, lz)`:

```
x = (b - B) * 1920 + lx - 960
z = (A - a) * 1920 + 960 - lz
```

and back, for a world point `(x, z)`:

```
kb = floor((x + 960) / 1920)      b = B + kb      lx = x + 960 - kb * 1920
ka = ceil((z - 960) / 1920)       a = A - ka      lz = ka * 1920 + 960 - z
region = ((a & 0xff) << 8) | (b & 0xff)
```

Example (built): frame `97/168`, world (3752.7, -1352.9) is region `0x62AA`, local (872, 392).

`ARRIVAL`'s `x` and `z` are world coordinates in that frame, the same space as the enter-world
and change-zone results' position and as the monster and ground-item records' `X`, `Z`. Its `y`
is the character's height in the server's height space, the one its movement and spawn messages
use (the client's own scene height put through `NetClient.wire_y`).

**In a dungeon** (frame `"dungeon/N"`) the server's world point is the dungeon's own coordinates
with z negated: `(dx, dy, -dz)`. `ARRIVAL`'s `x, y, z` are that world point. A walk request there
carries the dungeon's own `(dx, dy, dz)`, not negated.

**Heading:** radians in [0, 2 pi), 0 facing +z, pi/2 facing +x: the direction is
(sin heading, cos heading) on (x, z).

## The requests

Each is the frame a client sends the server, **in the layout this client's own encoder writes**
(`client/scripts/net`), and each decoder is tested against that encoder. `name` is the
character's name as a `string`, and wherever a request carries one it must be the client's own
character, else reason 3 `not this client's character`. Sizes are payload sizes; `N` is the
name's length in bytes. A payload of any other size or shape is reason 2.

The table is data in `client/scripts/bot/bot_requests.gd`, one line an entry: 31 entries.

### Moving

| Opcode | Request | Payload |
|---|---|---|
| `0x7021` | walk to a point | field: 9 bytes: `u8` 1, `u16 region`, `i16 lx`, `i16 ly`, `i16 lz`. Dungeon: 15 bytes: `u8` 1, `u16 region` with bit 15 set (the dungeon region id), `i32 dx`, `i32 dy`, `i32 dz`. |
| `0x0022` | stop | 13 bytes: `f32 x`, `f32 y`, `f32 z`, `u8 flags` = 4. The three floats are not used. |
| `0x00F3` | teleport | 4 bytes: `u16 gate`, `u16 destination`, both point ids of `teleportdata.txt` (`teleport_network.md`). |

- **Walk** is carried out by the client's own walk order (`World3D._issue_walk`), exactly as a
  click on the ground: the client turns, predicts the walk, sends its own `0x7021` and follows
  the server's echo.
  - Round 948: where the point has more than one walkable surface (the ground under a gate's
    arch and the gate's roof), the walk goes to the one nearest `ly`. Before, to the highest.
    What follows holds where the client has no walkable graph for the point.
  - In the field the point is (region, lx, lz) placed in the current frame; **`ly` is not
    used**: the height is the client's own ground at that point, as a click's is.
  - In a dungeon the point is `(dx, dy, dz)` and the region must be the dungeon the character
    is in.
  - The heading form of `0x7021` (4 bytes: `u8` 0, `u8 command`, `u16 angle`) reads but is not
    taken: reason 3 `only the destination form of 0x7021 is taken`.
  - Reason 3 otherwise: `the character is dead`; `the character is not in that dungeon`;
    `the character is in a dungeon: the dungeon form is needed`; `no frame region is known`;
    `seated: the character stands up instead` (the request made the character stand, as a click
    does; ask again); `the client's walk filter took no walk (held, trading, or a point under 5
    units from where it stands or goes)`.
- **Teleport** (round 935) is sent as a destination line clicked in a gate's talk box sends it
  (`World3D._on_teleport_requested`), with no talk box opened: the server measures the range
  to the gate itself and refuses from too far. The answer, `0x00F4`, and on success the zone
  change that follows, reach the program as every frame does. One is out at a time, by the
  talk box's own flag, which the refusal or the zone change clears.
  - Reason 3: `the character is dead`; `a teleport is already asked and not answered`.
- **Stop** ends the walk in effect where the character stands and the client reports that to
  the server, as it does when a walk ends by itself. A pending attack approach or pick-up
  approach is dropped too. Standing still, it does nothing and is not refused.
  - Any other form of `0x0022` the client's encoder can write (12 bytes with no flags byte; 13
    bytes with another flags value that has bit 1 clear; 17 bytes: flags with bit 1 set, then
    `u8` 0, `u8`, `u16 angle`) is reason 3 `only the stop form of OpMove (flags 4) is taken`:
    the program does not report positions, the client does. Flags 5 (stopped and relocated) is
    refused the same way: only exactly 4 is taken.

### Fighting

| Opcode | Request | Payload |
|---|---|---|
| `0x0060` | plain attack on a monster | `N + 10` bytes: `name`, `i64 monster id` |
| `0x0068` | go berserk | `N + 2` bytes: `name` |
| `0x0072` | skill | `N + 19` bytes: `name`, `i64 skill id`, `i64 target id`, `u8 target type` |
| `0x006F` | pick up | `N + 10` bytes: `name`, `i64 ground item id` |
| `0x0028` | revive | 1 byte: `u8 option`: 1 at the return point, 2 where the character lies |

- **Attack** makes the monster the client's selection (target window and ring, as a click does)
  and attacks it through `World3D._attack_monster`: the client walks into reach first when it
  must, and goes on as it does after a player's click.
  - `0x0060` with one more byte (a target kind: an attack on a player or a pet) reads but is
    reason 3 `only a plain attack on a monster is taken`.
  - Reason 3 otherwise: `the character is dead`; `no such monster in view`.
- **Berserk** (round 922) is the request the player's key sends. With fewer than five orbs
  known to be held it is reason 3 `not asked: <n> of 5 orbs held`, as the client's own gate
  asks nothing then.
- **Skill** goes through `World3D._cast_skill`, with the client's cooldowns and its own rules
  for who a skill is cast on. `target type`: 0 none, 1 a monster, 3 a player (the character
  itself included: its own character id).
  - A skill whose row needs no target is cast on the character whatever the request names, and
    the selection is left alone.
  - Type 1: the monster must be in view and the skill one that is cast at a monster; the
    monster becomes the selection, then the skill is cast.
  - Type 3: the player must be in view (or be the character itself) and the skill a friendly
    one; that player becomes the selection, then the skill is cast.
  - Type 2 (a point on the ground; the request is then `N + 31` bytes, with `f32 x, y, z`
    after the type) reads but is not taken.
  - Reason 3: `the character is dead`; `the skill window is not there`; `the skill is not
    learned`; `the skill is re-using for <n> ms`; `a skill cast at a point on the ground is not
    taken`; `this skill needs a target`; `no such monster in view`; `this skill is not cast at a
    monster`; `no such player in view`; `only a friendly skill is cast at a player`.
- **Pick up** goes through `World3D._pick_up_ground_item`: the client walks to the item when it
  is out of reach and then asks the server. Reason 3: `the character is dead`; `no such item on
  the ground in view` (see "The client is a step behind").
- **Revive** is the dead window's own request. Reason 3: `the option is 1 (the return point) or
  2 (where the character lies)`; `the character is not dead`.

### Items

| Opcode | Request | Payload |
|---|---|---|
| `0x008A` | use a bag item | `N + 10` bytes: `name`, `i64 bag slot` |
| `0x008A` | use a bag item on a pet | `N + 15` bytes: `name`, `i64 bag slot`, `u8` 0xC5, `u32 target` |
| `0x7046` | open an NPC's store or storage | 5 bytes: `u32 npc` (its unique id), `u8` 1 the store, 3 the storage |
| `0x704B` | leave the NPC | 4 bytes: `u32 npc` |
| `0x0050` | buy | `N + 14` bytes: `name`, `i64 item id`, `u32 quantity` |
| `0x7034` | sell | 8 bytes: `u8` 9, `u8 slot` = bag slot + 13, `u16 count`, `u32 npc` (the NPC's unique id) |
| `0x7034` | deposit in storage | 7 bytes: `u8` 2, `u8 slot` = bag slot + 13, `u8 storage slot`, `u32 npc` |
| `0x005A` | withdraw from storage | `N + 10` bytes: `name`, `u32 storage slot`, `u32 quantity` |
| `0x007A` | repair all | `N + 6` bytes: `name`, `i32 slot` = -1 |

- **Use** is the bag's own plain use of that slot (what a right click on the item does), with
  the bag's own checks.
  - An item whose use opens a box, a window or a mode in the client is reason 3 `this item's
    use opens a box or a mode in the client (<which>); the bridge confirms nothing for the
    player`, `<which>` being one of `global_chat`, `reverse_return`, `skill_withdrawal`,
    `crest`, `guild_recall`, `magic_hole`, `fgw_ticket`, `use_on`, `custom_title`,
    `cos_target`, `repair_hammer`, `composite`, `skin_change`.
  - A use on a pet (round 922) goes through `HudPanels.use_bag_slot_on_pet`. A pet's potion,
    food or cure (3/3/1/4, 5, 7, 9 and 3/3/2/7) names one of the character's own pets by its
    uid, and an ability pet or a guild soldier is reason 3 `that pet cannot take the item`, as
    the pet window refuses them. A pet revival (3/3/1/6) names the bag slot of a dead pet's
    item, with the use-on mode's checks: reason 3 `refused (<the client's message key>)`.
    Reason 3 also: `no pet of the character's has that id`; `the item is not one used on a
    pet`.
  - A use with another option reads but is reason 3 `only the plain use and the use on a pet
    (option 0xC5) are taken`.
  - Reason 3 otherwise: `the bag window is not there`; `the bag slot is empty`; `the character
    is dead`.
- **Open an NPC** (round 1220, OURS) comes before a buy, a sale, a deposit or a withdrawal: the
  server takes those only while the store or the storage of an NPC in reach is open. The client
  selects the NPC itself (`0x7045`) and sends the open after the server's yes, as a click and a
  line of the talk window do, but shows no window (`BotNpcTalk`).
  - The answers are the server's frames, passed on like every other: `0xB046` `{1, id}` is open;
    `0xB045` or `0xB046` `{2, u16 code}` is refused (3 no such NPC or none of it, 4 too far, 5 not
    offered, 0x1C0B busy). `0xB045` with a 1 says only that the select went well.
  - One NPC is open at a time. **Leave** ends it (`0xB04B`). The client ends it as well when the
    program detaches or the bot is stopped.
  - The player goes first: a click on an NPC ends the bot's, which the program sees as a
    `0xB04B` it did not ask for. A click between a request and its answer does nothing.
  - Reason 3: `only the store (1) and the storage (3) are opened`; `no such NPC in view`; `the
    player is at an NPC` (its talk, store or storage window is up); `an NPC is open already`;
    `that NPC is not open`; `the character is dead`.
- **Buy, sell, deposit, withdraw, repair** call the senders the client's shop and storage
  windows call, with the request's values; the server judges them as it judges the windows'.
  - `0x7034` with another type byte (a drop, a split, a buy-back, a move) is reason 3 `only the
    sell (type 9) and deposit (type 2) forms of 0x7034 are taken`. A sell or deposit whose slot
    byte is under 13 is reason 2.
  - `0x007A` with another slot is reason 3 `only repair all (slot -1) is taken`.

### Chat

| Opcode | Request | Payload |
|---|---|---|
| `0x00A5` | chat | `u8 type`, `u8 index`, `string target`, `string text` |

- Types taken: 1 all, 2 whisper (`target` = the other character's name, no space in it),
  4 party. `target` is empty for 1 and 4.
- The line is sent **as if the player had typed it** (`World3D._send_chat`): the client gives it
  its own index, shows it in its own chat window when the server answers, and sends the
  request itself. So:
  - **`index` is not used.** The `0xB025` answer carries the client's index, not the
    program's.
  - A GM character's all-chat goes out as type 3, as it does when typed (built: the second
    character of the end-to-end run read `chat type=3 from=Fqa910 "hello from the bridge"`).
- Reason 3: `an empty line`; `a line starting with <c> is a command or another channel's` (an
  all-chat text that starts with `/ # @ % & $` would be read as a command or another channel:
  the bridge takes no commands); `a whisper needs a name with no space`; `only all (1), whisper
  (2) and party (4) chat are taken`.

### Party

| Opcode | Request | Payload |
|---|---|---|
| `0x7060` | create a party with a player | 5 bytes: `u32 target` (the player's id in view), `u8 flags` |
| `0x7062` | invite | 4 bytes: `u32 target` |
| `0x7061` | leave | empty |
| `0x7063` | kick | 4 bytes: `u32 member id` |
| `0x3080` | answer what the client is being asked | 2 bytes `01 01` yes; 2 bytes `01 00` no to a resurrection offer; 3 bytes `02`, `u16 code` no to a party invitation |

- **Create:** `flags` is **not used**. The party is made with the settings the client's own
  party window has, as its Create button makes it.
- **Answer** (`0x3080`, the opcode both of the client's answers use): a party invitation is
  answered first when one waits, else a resurrection offer.
  - `01 01`: yes to the invitation when one waits, else yes to the offer.
  - `02` + code: no to the invitation (the code is not used; the client sends its own).
  - `01 00`: no to the offer.
  - Reason 3: `no party invitation is waiting`; `nothing is waiting for an answer`.

### Pets

| Opcode | Request | Payload |
|---|---|---|
| `0x70C5` | pet attack | 9 bytes: `u32 pet id`, `u8` 2, `u32 monster id` |
| `0x70C5` | pet pick up | 9 bytes: `u32 pet id`, `u8` 8, `u32 ground item id` |
| `0x70C5` | pet follow | 5 bytes: `u32 pet id`, `u8` 9 |
| `0x7116` | pet recall | 4 bytes: `u32 pet id` |

- The attack and pick forms with a tenth byte (a target kind) are reason 3 (`only a pet's
  attack on a monster is taken`, `only the plain pick form is taken`); any other command byte is
  reason 3 `only a pet's attack (2), pick (8) and follow (9) are taken`.

### Skills and lists

| Opcode | Request | Payload |
|---|---|---|
| `0x0070` | learn a skill | `N + 10` bytes: `name`, `i64 skill id` |
| `0x0065` | monster list | empty, or 1 byte `u8 flags` |
| `0x006A` | ground item list | empty |
| `0x00EE` | own stats | `name` |
| `0x0030` | bag list | `name` |
| `0x0040` | worn items | `name` |
| `0x0073` | skill list | `name` |
| `0x0075` | skill state (points, masteries) | `name` |

- Each list calls the request the client itself makes at an arrival; the answer reaches the
  program as a frame like any other, and the client takes it too (a repeated list does it no
  harm: it is what the client's own windows ask for all the time).
- **Monster list: `flags` is not used.** The client asks with its own flags, 7: paged, the
  party flag in the rank word, the body byte. The answer (`0x0066`) is in that form.
- **Worn items:** the client's request also asks for the avatar items, so two answers follow.

### Everything else

Any other opcode is reason 1 and is not sent anywhere: logins and the lobby, ready-to-play, GM
commands, the bot hello, the view request, trades, stalls, guilds, item moves and drops, and
every opcode not in the tables above. The bridge's own `0x0018` sent again while attached is
reason 1 too.

## For a server operator

- The bridge is the client's. A server needs nothing for it but what round 907 gave it: the bot
  hello and its policy (`bot_hello.md`). Sessions with a program attached are
  `kind=beside-client` in the log, `/bots`, the metrics and the control API.
- `0x000E` / `0x000F` (`view_again.md`) are new in round 910. A filter in front of the server
  must let them pass after the login.
- An attached program cannot send the server anything the client would not send: it has no
  connection to the server at all.

## The driver

`server/cmd/bridgebot` attaches with the token file and prints what it gets:

```
cd server && go build -o bridgebot ./cmd/bridgebot
./bridgebot -token-file <user folder>/bot_bridge.token -retry 60s -v \
    -do "lists;wait:3s;walk:60,0;wait:7s;stop;chat:hello;attack:nearest;waitground:25s;wait:3s;pickup:nearest;raw:0x7074:0102;detach"
```

`-addr` (default `127.0.0.1:15795`), `-wrong-token` (shows verdict 2), `-retry` (attach again
while nothing listens or the verdict is 3), `-v` (every frame's opcode) and `-hex` (payloads
too); the steps are in the command's doc comment.

For QA runs on a machine whose user folder is shared, the client has two environment hooks:
`TRUESRO_QA_BOT_BRIDGE` (`1` for the default port, or a port) turns the listener on without the
settings file, and `TRUESRO_QA_BOT_TOKEN` names the token file. They are not for players.

## The built-in bot (round 912, OURS)

The client can host a bot in its own process instead of a program beside it: a library
beside the client (the release zips carry it, round 915), opened from the System menu's **Bot**
row. It is the third kind of
the bot hello (`builtin`, kind 3). The host is the same code as the bridge's (`BotHost`,
`client/scripts/bot/bot_host.gd`): the frames, ARRIVAL, the request table, the refusals and the
coordinates on this page hold for it unchanged. What differs is on this section.

### Map actions (round 952, OURS)

With the library present, left-click open ground on the field map or the current
dungeon floor for **Go Here**. Right-click for both **Go Here** and **Set Training
Place**. Left clicks on map links still open their maps. Actions stay hidden on
other floors and while picking a return teleport. Field clicks use minimap X and Y.

For dungeons (round 1009, oBot 0.2.8), the client inverts the player marker
transform after scrolling. It checks the region again when the action runs.
`go_to_dungeon(region, x, z)` uses the full region word and signed local world
coordinates. oBot finds a walk through the room meshes. With teleports enabled,
it can walk to a free portal on this map, wait for the server to relocate the
character, then plan the next leg. Changing floors, using a gate that requires
interaction and entering a scripted instance still need the player.

**What a server delivers** (round 1327). `setting/bot/profile.toml` beside the game is the
profile of a character that has none of its own, in the window and at a start. It is left
out when `check_profile` refuses it or when it is longer than 256 KB. The library gets the
game's folder (`set_folder`, oBot v0.2.18): a plugin named as `plugins/hello.wasm` is read
from there, and its words come back with `take_lines()`.

**Go Here** sends a travel order to a running macro. In the field with hunting on, its
session hunting circle follows that order. If the macro was off, the client asks the
server about a built-in bot as usual, starts it with an empty profile, and sends the
latest pending place once the game files are ready. The label reads **Map travel**.
The trip ends on arrival, failure or Stop and the client declares the bot off again.
A bridge already in use or a refusal from the server blocks this trip too.

**Set Training Place** saves Auto-Hunt with that centre for the next macro start.
It keeps the configured radius or uses 30 metres. A dungeon `hunt.area` saves
`dungeon`, `x`, `z` and `radius` in local units (10 per metre for distances).
Hunting within the circle requires the matching region.
It starts no trip and leaves the current run alone. It uses the Macro page's profile
writer, which checks the new profile and rewrites TOML without comments. Finish any
unsaved Profile edits and close the settings window before using it.

### The library

The library is not part of the client's source: it is oBot's (its own repository,
`TrueSRO/oBot`, MIT), built from there. From round 915 the release zips carry it beside the
executable -- `obot_godot.dll` in `truesro-windows.zip`, `libobot_godot.so` in
`truesro-linux.zip` -- built at the commit `native/obot.pin` names (`native/README.md`, "The
built-in bot's library"); a client run from the project has it after `native/build_obot.sh`. It
stays optional: with the file taken away the game is what it is without a bot, and says nothing.
The client looks for one file, by platform:

| Platform | File |
|---|---|
| Linux (x86_64, arm64) | `native_bin/libobot_godot.so` |
| Windows (x86_64, arm64) | `native_bin/obot_godot.dll` |
| macOS | `native_bin/libobot_godot.dylib` |

`native_bin/` is the client project's folder of that name (git-ignored); in an exported game the
file is looked for beside the executable, where the release puts it (MEASURED, round 915, the
exported Linux game: found and loaded from there, at every start, the log line
`OBotLibrary: the built-in bot is here (oBot <version>, interface 1, <path of the file>)`). The library's description is
`client/scripts/bot/obot_godot.gdextension.cfg`. It is deliberately not named `*.gdextension`:
Godot records every file of that name it finds in the project and loads it at every start, and
prints errors when the library is not there (MEASURED, Godot 4.8: three ERROR lines). The client
loads the description itself (`GDExtensionManager.load_extension`, `OBotLibrary.available()`),
once, and only when the library's file exists.

**With no library there is nothing**: no error line, no Bot row in the System menu, no window,
no node doing work each frame (MEASURED). With a library whose class or interface number is not
the one below, one line says so in the client's log and there is no bot either.

The library registers one class, `OBotEmbedded` (a RefCounted), interface 1:

| Method | What the client does with it |
|---|---|
| `api() -> int` | must be 1, or the library is not used |
| `version() -> String` | shown in the window |
| `start(profile: String, arrival: PackedByteArray, media: String, data: String) -> bool` | the profile file's text, an ARRIVAL payload, and the absolute paths of the player's `Media.pk2` and `Data.pk2` (empty when the client reads loose files or has none); false = not started, `last_error()` says why (a profile that cannot be read). It does not wait for the game files: the library reads them on a thread of its own |
| `is_ready() -> bool` | whether the game files are read and the behaviours made; until then the window says "reading your game files". `feed`, `step` and `set_running` are taken all the same |
| `last_error() -> String` | one line, shown in the window when `start` is false or the bot ends by itself (game files that cannot be read end it at a later `step`) |
| `is_started() -> bool` | read after every step: false ends the bot |
| `feed(frames: PackedByteArray)` | whole frames in the game's framing, in the order received |
| `step(now_msec: int) -> PackedByteArray` | called once a frame with the client's clock; returns the bot's requests, whole frames in the game's framing |
| `behaviours() -> PackedStringArray` | the names shown in the window; empty until `is_ready()`, read once then |
| `set_running(on: bool)` | called with true right after `start` |
| `take_lines() -> PackedStringArray` | the bot's log lines since the last call, shown in the window |
| `stop()` | called when the bot is turned off |
| `example_profile() -> String` | round 916, optional: a profile with a comment on each section, for the Profile page's Example button and for a player who has no file yet |
| `check_profile(text: String, media: String, data: String) -> String` | round 916, optional: the library's verdict on a profile's text, with the same two paths `start` gets. Empty = the bot would start with it; otherwise one line of words, shown as they are. Nothing is started and nothing is kept |

The last two were added without a new interface number. The client asks the object for each
(`has_method`) and works without them: with a library that has neither, the Profile page has
Save and Revert only and says nothing about whether a profile is good (run, below). The client
calls both on an object of its own that is never started, so a check does not touch the bot
that is on.

### Turning it on, in order

The bot is never on by itself: the player presses **Start** in the Bot window, in the world.

1. The client sends the bot hello `0x000C` `{01 03 01}` (version 1, kind 3, state on) and a ping
   `0x00FC` behind it, as the bridge does for a program.
2. `0x000D` with verdict 1: accepted, server knows = 1. Any other verdict: the bot is not made;
   the window says the rule in words (2 "no bots here", 3 "only the game's built-in bot is
   allowed here", 4 "too many bots from this address"). The ping's echo with no `0x000D` before
   it: an older server, server knows = 0, the bot is made. Neither within 5 s: nothing is made,
   the hello `{01 03 00}` is sent in case the first is read after all, and the window says so.
3. The client reads the character's profile (below; no file: an empty profile), makes the object,
   tells it what lies over the game's archives (`set_packs`, when the library has it: the packs'
   paths, a later one over an earlier one, then the `custom/` folder) and calls `start` with an ARRIVAL payload built at that moment. False: the window shows `last_error()`,
   the hello `{01 03 00}` is sent. True: the bot is on; while the library reads the game files
   (MEASURED: 0.9 s for `Media.pk2` and `Data.pk2`) the status is "On, reading your game
   files", then "On".
4. View again `0x000E` is asked for, as at an attach (too soon: once more after 5.5 s); its
   answer is fed with every other frame.

There is no ATTACH, ATTACHED or token. A DETACH (`0x001C`) from the library is not a request:
it is answered REFUSED with reason 1, as any opcode outside the table.

### Every frame

- Every frame the client received since the last step is fed, in order, unread and whole.
- After each loading screen (the client's `0x3012`) an ARRIVAL (`0x001A`) is fed, with the same
  payload a program gets.
- `step(now)` is called once; each frame it returns goes through the request table, under the
  same 50-a-second budget; a request that is not carried out is fed back as REFUSED (`0x001B`)
  with the bridge's reasons before the next step.
- `take_lines()` is read into the window's log, and `is_started()` is checked.

The player's own keys and clicks are not held back while the bot is on: what the player does
and what the bot asks go through the same functions, in the order they come.

### Turning it off

**Stop** in the window, leaving the world (character select, a restart, the connection ending)
or the bot ending by itself (`is_started()` false): `stop()` is called, the object is dropped
and the hello `{01 03 00}` is sent when there is still a connection. Closing the window does
not stop the bot. While it is on, "Bot on" stays on the screen where the bridge's "Bot
attached" does.

### One bot at a time

While the built-in bot is on or asking the server, a program that connects to the bridge is
answered ATTACHED with verdict 5 and closed. While a program is attached, **Start** makes
nothing and the window says a bot program is attached.

### The window and the profile

The Bot window is ours, on the System window's frame. It has one Start / Stop button, the
library's version, the status (Off, Asking the server, On, reading your game files, On, Stopped by the
server's rule and the rule, Ended and the library's reason), the profile's path and whether the file is there, the
behaviours' names, and the log: the bot's lines, the newest at the bottom, wrapped to the
window, with a scroll bar. The client keeps the last 500 lines.

The profile is the character's own (round 1187, OURS): the file `bot/<account>@<character>.toml` in
the client's user folder, both names in lower case and percent-encoded. Its format is oBot's and is
not read by the client. It is read at every start. Before round 1187 one file, `obot.toml`, served
every character; a character without a profile is asked once a session whether to copy it.

### The Profile page (round 916, OURS)

The player writes the profile in the game. The window has two pages in the same frame and the
same place: Status (above) and Profile; the button beside Start changes the page and is named
after the other one. A page of the window and not a window of its own, because the profile
belongs to the bot and the Start button stays in reach on both pages; and not a panel beside the
log, because the window is 440x398 and the least view any UI scale leaves is 800x600: both would
not fit. Built from the client's own parts, since the original has no such window: the System
window's frame, the message box's 76x24 button, the black edit backdrop of the tax box, the
chat's scroll bar, the client's question box. The client uses no fixed-width face anywhere, so
the field has the window's own.

- **The field**: many lines, wrapped at the window's width, with a scroll bar, the wheel, the
  usual editing keys, selection, copy and paste.
- **Save** writes the file, then shows the library's verdict in the status line. The file is
  written whatever the verdict: "Saved, and the profile is good. It is used from the next
  Start.", or "Saved, but the bot will not start with it: " and the library's words. While the
  bot is on, both add that the bot that is on keeps the profile it started with. A file that
  cannot be written: "Not saved: " and why.
- **Check** shows the verdict and writes nothing.
- **Example** puts the library's example in the field; when the field holds text that is not
  the example already, the client's question box asks first.
- **Revert** reads the file again (with no file: the example again); with changes that are not
  saved, the question box asks first.
- **Not saved** / **Saved** is shown at the top right, as the text differs from the file or not.
- **With no file** the field starts with the example, marked not saved: nothing is written
  until Save.
- **Leaving the page or closing the window** keeps the text as it is, for as long as the game
  runs: nothing is asked and nothing is written. The Status page then says that the Profile
  page has changes that are not saved, and a Start says in the log that the bot starts with the
  saved profile. Leaving the game drops text that was not saved.
- One line under the status line: a saved profile is used from the next Start, and the keys are
  in the Help window's Bot page (`docs/HELP_BOT.md`, shown only when the library is there).
- A file changed outside the game is read again when the page is opened, if the field had no
  changes of its own.

**Keys.** The field is one of the client's text inputs and is treated as the others are: while
it has the focus, `KeyInput` runs no key of the key map but F1-F12 and PrintScreen (the client's
rule for every text input: the quick-slot page keys and the screenshot run while a line is
typed), Enter is a new line and does not open the chat, and Escape gives the focus back to the
game without closing the window. A press outside the window gives
the focus back too. The page's buttons take no focus, so a click on one leaves the caret where
it is.

Run on the render box with the library's Linux build, the lane's server with the usual flags, a
level 30 character among monsters, real clicks and key events (MEASURED):

- No file: the Status page says "No profile is saved yet: press Profile to write one."; the
  Profile page holds the example (1257 characters, 46 lines), marked "Not saved", no file on
  disk. Check: "The profile is good. It is not saved.", still no file. Save: the file is the
  field's text, byte for byte, "Saved, and the profile is good. It is used from the next Start."
- Start with it: behaviours protect, loot, hunt, narrator. In 82 s the bot killed 9 monsters,
  picked up all 18 drops (9 gold, 9 items; the server logged 18 pick-up motions) and used a
  potion 13 times after the character was hurt by hand (6 health, 7 mana).
- While the bot was on: a wrong line typed with key events (`[oops`): "Not saved"; Check: "Not
  right: the profile: invalid table header expected `.`, `]`. It is not saved.", file unchanged;
  Save: the file has the wrong line, "Saved, but the bot will not start with it: ..."; the bot
  went on. Stop and Start with that file: "Ended: the profile: invalid table header ..." -- the
  same words the Check gave. The line taken out with Backspace, Save: good again.
- Revert with changes: the question box; No keeps the text, Yes reads the file. Example over
  the player's text: the question box, Yes puts the example in. Text typed and the window
  closed with its X: the text is there when the window is opened again, the Status page says
  "Saved; the Profile page has changes that are not saved.", the bot starts with the saved file.
- Keys, focus in the field: Enter, `i`, `k`, `c`, `m`, `1` and Tab went into the text and opened
  no window, no chat line and used no quick slot; F2 and F1 changed the quick-slot page (the
  rule above); Up moved the caret; Escape gave the focus back and the window stayed. The same
  keys without the focus: `i` opened and closed the inventory, `1` ran quick slot 1, Enter
  opened the chat line.
- 800x600, and UI scale 125 % (1280x1024) and 200 % (1600x1200): the window is whole on the
  screen with all four buttons, the field is typed in, the question box is inside the view.
- A library without the two methods (round 912's): the page starts empty with "No profile is
  saved yet. Write one here and Save it.", has Save and Revert only; a profile of two lines
  typed there and saved ("Saved. It is used from the next Start.") started the bot, which hunted.
- Cost: `check_profile` on the example took 83-148 microseconds in the client (7 calls), 0-12 in
  the probe once the library was warm (first call 61). Frame rate with the limit off, the
  character standing, six readings in each state: 39-40 frames a second with the window closed,
  with the Status page, with the Profile page, and with the caret in the field. No difference
  was measured. The bot's step: 2392 steps, mean 22 microseconds, worst 60.

Not shown: copy and paste with the system's clipboard (the tests run without one; the keys are
the engine's own), and the Help window's Bot page on the screen.

What the library's verdict does not have (it is the library's, the client shows its words): no
line number; a `[game]` section whose file is not there is called good by `check_profile` (the
start ends on it later); and with no archives given, the example itself is refused ("[potions]
needs game.media").

### For QA

Each of the bot's lines is printed to the client's log as `BOT: ...` (round 948; before it only
with `TRUESRO_QA_BOT_LOG=1`; `TRUESRO_QA_BOT_LOG=0` turns it off). The
QA input step `botstate` reports the bot, the System menu's rows and the window as one JSON
line; since round 916 with the profile file's text, whether the library has the two profile
methods, how many checks were made and their cost, and the Profile page (its text, mark, status
line, buttons, focus, question box). `client/tools/probe_obot_library.gd` loads the library with
no game and prints what it answers and how long `start` and a `step` take; `--check` prints the
example and the verdicts and cost of `check_profile` on a set of profiles.

## Limits (OPEN)

- **One program.** A second is refused (verdict 5) for as long as the first is attached, and
  so is any program while the built-in bot is on.
- **An older server** (server knows = 0) sends no view again: the program learns of the players,
  pets and NPCs already in view only as they move out and in again.
- **Clusters.** As `bot_hello.md` says, the bot state does not follow a character handed to
  another process; the bridge does not send the hello again after such a hand-off.
- **Not taken yet:** skills cast at a point on the ground, item uses that need a box or a
  target, an attack on a player, trades, stalls, alchemy, quests, and an NPC's talk beyond its
  store and storage. Each is a line in the table and a function when it is wanted.
- **The built-in bot** was run on Linux x86_64 with oBot's library: from the client's project
  (round 912) and as the exported game of a release zip, the library beside the executable
  (round 915). Windows: `obot_godot.dll` is built and checked (system DLLs only, its entry
  symbol, stripped) and is in the zip, but we have not run it; `docs/NATIVE_ON_WINDOWS.md`, "The
  built-in bot's library", is the check to run there. macOS and arm64: no library is built.
- The Profile page is a text field: no syntax colours, no line numbers, no list of the keys
  beside it (they are in the Help window's Bot page). Text that is not saved is dropped when
  the game is left.
