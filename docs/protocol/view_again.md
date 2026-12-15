# The view again (round 910, OURS)

A client can ask the server to send it, once more, the spawns of the bodies it already holds.
The client's bot bridge (`bot_bridge.md`) asks when a program attaches to a character that is
already in the world: the program is handed every frame from then on, but the spawns of the
players, pets and NPCs in view came before it. Monsters and ground items have list requests of
their own (`0x0065`, `0x006A`); these three had none.

OpenSRO's own design: the original game has nothing of the kind. Nothing in the world changes
and **no other session hears of it**.

## On the wire

| | |
|---|---|
| `0x000E` `session.OpViewAgain`, client -> server | `u8 version` (1). Exactly 1 byte. |
| `0x000F` `session.OpViewAgainAnswer`, server -> client | `u8 version` (1), `u8 verdict`. Exactly 2 bytes. |

| `verdict` | |
|---|---|
| 1 | sent: the spawns follow this answer. |
| 2 | too soon: asked within 5 s (`session.ViewAgainInterval`) of a request of this session that was answered 1. Nothing is sent. |
| 3 | not in the world: the session has no character in the world, or is between a world entry or zone change and its result (the arrival sends the view anyway). Nothing is sent. |

Every request the server can read gets exactly one answer. A payload that is not exactly the
version byte 1 is ignored (logged at DEBUG) and gets **no** answer, as an unreadable bot hello
gets none. A server older than round 910 drops `0x000E` unanswered, as it drops any opcode
nobody handles.

`0x000E` and `0x000F` were free: no opcode constant in `server/` or `client/scripts` had either
value.

## What follows verdict 1

To the asking session only, in this order:

1. **The players its client holds** (the ones the server has spawned to it and not despawned,
   and that it still sees), as group spawns: `0x3017` (begin: `u8` 1 spawn, `u16` count),
   `0x3019` (the records) and `0x3018` (end), one group per block of the view. Each group is
   followed by what follows a player's spawn at an arrival: its buffs and states, its switched
   items, its pets (`0x3015` each), its plate colours and its title.
2. **Its own pets**, each as a `0x3015` single spawn and its `0x30C8`, where they stand.
3. **The NPC window**, whole, as after a world entry: not in the same write but on the NPC
   window's next tick (the server forgets what it had sent this session; an instance's gates
   are sent again the same way).

The spawn type bytes are those of a body met on the way, not of one that has just appeared, so a
client plays no arrival or summon effect for them. The server's record of what the session holds
is not changed: nobody is added to it or dropped from it, and every later message about these
bodies is sent as before.

**The client takes it without harm** (read, and built): a player it already shows is updated in
place (`World3D._spawn_or_update_other`), a pet too (`_on_cos_spawned`), and an NPC spawned again
at the same place is left alone (`_on_npc_spawned`). `bot_bridge_test.gd` feeds NetClient the
same group twice and finds one player in its roster; the end-to-end run asked with a second
character in view and the client went on showing one (`HudMinimap: signs drawn ... other 1`).

## Log

`msg="view again" character=<name> players=<n> own_cos=<n>` at INFO for each request answered 1.

## Code

`server/internal/session/viewagain.go`, tests in `viewagain910_test.go`; registered in
`server/cmd/server/main.go` beside the bot hello's handler. The client sends it only from its
bot bridge (`client/scripts/bot/bot_bridge.gd`).
