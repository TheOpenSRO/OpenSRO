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
| 0x0C18 | u8 rooms, u8 side (1 merchants and hunters, 2 thieves, 3 all) | `UIIT_MSG_EGYPT_SHRINE_ENTRANCE_UNION_ALARM_01` |

The client's English for "all" is "Show all", so the line reads "Show all is able to enter [...]".

## The gates' object numbers

`RefObjID` belongs to the client's data set, not to the protocol. `INS_QUEST_TELEPORT` is 19556 in one set and
19076 in another, `STORE_EVENTZONE_DEFAULT` 36513 and 33714. A client draws nothing for a number its
`teleportbuilding` lacks. The server looks each one up by code name in its own table
(`gameworld/structref.go`) and keeps the old numbers only without one.

## OURS

- Rooms always open to all jobs. The original gives them to the side with the greater temple reputation.
- A server started while rooms should be open opens them for the time left.
- `/instance temple open <selkis|anubis|haroeris>`, `close` and `status` for a GM.
- `-temple-rooms off` keeps the rooms shut. The temple is not carried on a cluster.

INFERRED: the rooms' uniques are announced when they appear, as field uniques are.

## OPEN

- The temple reputation, and when 0x0C17 is sent. The server never sends it.
- The 15 seconds of protection on entry, and where a failed entry puts a character.
- The players inside, which the original's gate reply carries.
