# The Job Temple (round 1029)

`gameworld/temple.go`, `session/temple.go`. Addresses are the game server's (`s:`). Everything is READ
unless marked INFERRED, OURS or OPEN.

## The hall

`INS_TEMPLE_DEFAULT` (world 60, dungeon 0x8010) is one shared world, open as long as the server runs. Two
desert gates lead in: point 171 for merchants and hunters, 172 for thieves (links 171 -> 173, 172 -> 174,
level 105 and up). Two walk-in zones at the entrances lead back to Donwhang (173 -> 2, 174 -> 2).

A character is refused, on the teleport reply, for:

| code | when |
|---|---|
| 0x1c2c | no Forgotten Tomb voucher, where the world asks for one (the hall does not) |
| 0x1c2d | the entrant's side would hold over 70 % of the players, counted from 30 players on. Merchants and hunters are one side. An entrant already in a world that counts is let through |
| 0x1c2e | no job suit on |
| 0x1c2f | a trade transport is out |

## The rooms

| rooms | opens daily, server time | notice byte |
|---|---|---|
| Selkis `INS_TEMPLE_SELK` and Neith `INS_TEMPLE_NEIT` | 11:00, 16:00 | 2 |
| Anubis `INS_TEMPLE_ANUB` and Isis `INS_TEMPLE_ISIS` | 13:00, 19:00 | 0 |
| Haroeris `INS_TEMPLE_HARO` | 15:00, 20:00 | 1 |

- A room lives 90 minutes, warns at 30, 10, 5, 2 and 1 minutes and 30 seconds, and holds 500 players;
  Seth's holds 32.
- Its two gates come from its config: `ENTER_GATE_*` stands in the hall and leads in, `LEAVE_GATE_*` stands
  in the room and leads back. The rows spell the destination `TARGAET`. The object is `INS_TEMPLE_TELEPORT`.
- A gate's access follows the side the rooms are open to: merchants and hunters 5, thieves 3, all 1
  (s:0x4865a0).
- Haroeris stands at (0x800E; 9919, 100, 24). His death opens Seth's room, whose gate
  `INS_TEMPLE_SETH_TELEPORT` then stands in Haroeris' room and takes everyone (s:0x67c6e0). Seth's way out
  leads to the hall.

## The bosses

Haroeris changes shape at 60 % HP, Seth at 70 % and again at 40 %: [monster_ai.md](monster_ai.md), "The
bosses that change shape". Haroeris is loaded by the room's script, Seth hatches from a nest. Both have
summoning skills whose helpers are counted 0 to 0 in the tables, so nothing appears.

## The notices, 0x300C

| word | payload | text |
|---|---|---|
| 0x0C17 | u8 rooms, u8 minutes | `UIIT_MSG_EGYPT_SHRINE_ENTRANCE_ALARM` |
| 0x0C18 | u8 rooms, u8 side (0 nobody, 1 merchants and hunters, 2 thieves, 3 all); for rooms 0 and 1 also the last and the next opening, u8 month, day, hour, minute each (s:0x67c1a0, s:0x67d0c0, c:0x876123) | `UIIT_MSG_EGYPT_SHRINE_ENTRANCE_UNION_ALARM_01`; `_04` when Haroeris' opens to nobody (c:0x875fa2) |

The client's English for "all" is "Show all", so the line reads "Show all is able to enter [...]".

## The worlds' own settings (round 1174)

- The hall protects who arrives for 15 seconds, not 6 (`GAMEWORLD_ENTRY_UNTOUCHABLE_TIME`, s:0x608330). The rooms
  have no such row.
- The uniques are announced when they appear and when they fall: none of the temple's groups has
  `CONTROL_NOTIFY_SPAWN_UNIQUE_MONSTER_MSG` (unique_notice.md).
- `FAILED_ENTER_WORLD_TO_SPECIAL_TARGET_*`: a character that logs in inside a world it may no longer enter is put
  at a place of its side (READ s:0x403730, s:0x60ab00): merchants and hunters one, thieves and those without a job
  the other. MEASURED: the two places are the two desert gates. TrueSRO puts everyone who logs in back where they
  went in, which is by those gates, so the rows are not read.
- `TRADE_CONFLICT_GENERAL_STATE_EXP_RATIO` is named by no code of the server.

## The gates' windows (round 1173)

READ (`s:0x52b040`, the select reply 0xB045; `c:0x88b200`): four gates put more between the gate's id and the
interaction ids, by the code name of their object.

| gate | more | shown |
|---|---|---|
| `STORE_DESERT_MERCHANT_HUNTER_GATE`, `STORE_DESERT_THIEF_GATE` | u16 merchants and hunters, u16 thieves in the temple's worlds | from 30 together on, two lines above the menu: the first side's share in whole per cent, cut off, and the rest of 100 for the thieves (`c:0x700d9c`) |
| `INS_TEMPLE_SETH_TELEPORT` | u8 players inside, u8 the most the room takes | `UIIT_STT_EGYPT_SHRINE_SETH_ENTRANCE_NUMBER`, above the destination (`c:0x6fac20`) |
| `STORE_TOMB_GATE_IN` | u8 how many of its floors are open to the player | teleport_network.md. TrueSRO has no such gate bound |

- Seth's gate is the server's and has the two bytes. The client reads a reply without them too, as a server from
  before round 1173 sends it. A client from before that round cannot read Seth's gate with them.
- OURS: TrueSRO's client places the desert gates itself and does not select them. It asks with 0x00CC (empty) when
  one is clicked and gets 0x00CD {u16, u16}; the lines join the open window.

## The gates' object numbers

`RefObjID` belongs to the client's data set, not to the protocol. `INS_QUEST_TELEPORT` is 19556 in one set and
19076 in another, `STORE_EVENTZONE_DEFAULT` 36513 and 33714. A client draws nothing for a number its
`teleportbuilding` lacks. The server looks each one up by code name in its own table
(`gameworld/structref.go`) and keeps the old numbers only without one.

## The reputation (round 1144)

`internal/temple`, `session/templerep.go`. Merchants and hunters are one side, thieves the other. Two temples
keep points: `TEMPLE_ANUBIS` (Anubis and Isis) and `TEMPLE_HAROERIS`. Selkis and Neith keep none and open to
all.

- **Points:** a quest whose setup calls `LuaSetAchievedPoint(points, temple)` gives them to its player's side
  when it is paid. 30 quests do, five for each job and temple, 100 to 1,000 points each. Jobs 1 and 3 add to
  the merchants and hunters, 2 to the thieves (m:0x416440).
- **An opening** (m:0x434d60) goes to the side with more points; then both start again from 0. A tie opens
  Anubis' rooms to all and Haroeris' to nobody: his room runs without a gate in the hall. A switch of the
  shard manager's opens both to all at every hour.
- The points and the side are kept in the database.
- The quests for Anubis are the guild agents' at the two ends of the hall, those for Haroeris the third agent's in its middle. The
  first two have no nest; the server stands them where `npcpos` does (round 1317, npc_spawn.md).

| message | payload |
|---|---|
| C->S 0x74DF | u8 0, u32 npc at an associate; u8 1 from the icon |
| S->C 0xB4DF | u8 0, then for Anubis and for Haroeris: u8 side (0 nobody, 1 merchants and hunters, 2 thieves, 3 all), the last opening and the next as u8 month, day, hour, minute each, u32 merchants' and hunters' points, u32 thieves' |
| S->C 0xB4DF | u8 1, u8 reason: 0 error, 1 the other side's associate, 2 not at one, 3 no job suit, 4 below level 105. The client has a line for 1 only |
| C->S 0x74E0, S->C 0xB4E0 | empty; the four u32 of points |
| S->C 0x34E1 | u8 1 shows the reputation icon, 0 hides it: on arrival, from level 105, 1 in the temple's worlds |

The associates are `NPC_SD_M_AREA_MERCHANT` and `NPC_SD_M_AREA_HUNTER` for one side, `NPC_SD_T_AREA_THIEF` for
the other (s:0x51ad80). The client's window is `res_ui\reputation.2dt` (c:0x5905a0, c:0x590c70).

INFERRED: the quest's job is the one its player has when it is paid.

## OURS

- `-temple-rooms all` opens every room to every job. `/instance temple open <rooms> [all|merchants|thieves]`
  opens rooms without asking or spending the reputation.
- The hour of the last opening is kept, so a server started again inside one does not count it twice.
- A server started while rooms should be open opens them for the time left.
- `/instance temple close` and `status` for a GM.
- `-temple-rooms off` keeps the rooms shut. The temple is not carried on a cluster.


## OPEN

- When 0x0C17 is sent. The server never sends it.
