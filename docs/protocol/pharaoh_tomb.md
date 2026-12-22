# Pharaoh's Tomb (round 1030)

`session/partyworld.go`, `gameworld/enter.go`. Addresses are the game server's (`s:`) and the client's
(`c:`). Everything is READ unless marked INFERRED, OURS or OPEN.

## The worlds

| world | code | in | out |
|---|---|---|---|
| 57 | `INS_PHARAOH_NOVICE` | 164 -> 165 | 165, 168 -> 164 |
| 58 | `INS_PHARAOH_EXPERT` | 164 -> 166 | 166, 169 -> 164 |
| 59 | `INS_PHARAOH_MASTER` | 164 -> 167 | 167, 170 -> 164 |

- 200 layers each, 8 players a layer, 2 hours, closed 5 minutes after the last player leaves. Warnings at 30,
  10 and 5 minutes.
- They are field regions, not dungeons: ordinary terrain a character stands on in a layer of its own.
- Gate 164 stands in King's Valley, region 19019. Each tomb has a gate by its entrance and one by Osiris.
- 30 nests a difficulty, hatched with the layer.
- The link table also leads 165 to Donwhang for 50,000 gold. OPEN: whether that row is original.

## The entry (s:0x4f2b50, the gate's case)

In this order. The code is the teleport reply's.

| test | code |
|---|---|
| the link's own limits, the fee | as every gate |
| the world's: level 100, no job suit, not riding, no trade transport | game_worlds.md 5 |
| `ENTER_LIMIT_CONDITION_PARTY`: no party, or fewer than two members | 0x1c2a |
| an instance of the character's own still runs in this world (s:0x60a5b0) | back into it, no entry counted |
| one runs in another world, and `GAME_WORLD_ASSIGNED` is on | 0x1c31 |
| `ENTRY_MAXIMUM_NUM` (2) entries already made today (s:0x60a650) | 0x1c27 |
| a member, and the party's master is not in this world (s:0x60a7f0) | 0x1c28 |
| the master, and no layer is free | 0x1c29 |

- The entries are counted for each world and start over when the date changes, server time. They are kept in
  `char_instance_world`.
- The master opens a new layer; a member joins the master's.
- The other members hear 0x300C `{u16 0x0C1B, u16 world}`. The client prints
  `UIIT_MSG_EGYPT_TOMB_ENTRANCE_CONDITION_ERROR_04` with the difficulty's name, `SN_ZONE_21836_10` to `_12`
  (c:0x875b80).

OURS: the layer opens at once, where the original's master waits for the shard manager. A server split over
several processes keeps the tomb closed.

OPEN: the entry tickets. Their rows are switched off in the data.
