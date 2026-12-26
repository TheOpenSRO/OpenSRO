# The Jupiter Temple (round 1039)

`session/jupiter.go`, `session/doorzones.go`, `gameworld/fixedgate.go`. Addresses are the game server's
(`s:`). Everything is MEASURED in the tables unless marked READ, INFERRED, OURS or OPEN.

## The worlds

| world | code | what | from level | alone |
|---|---|---|---|---|
| 90 | `INS_JUPITER_FIELD` | the Mirror Dimension, one field shared by all | 111 | yes |
| 93 | `INS_JUPITER_A3` | Hall of Worship | 111 | yes |
| 86 | `INS_JUPITER_A` | Hall of Worship, party | 111 | no |
| 88 | `INS_JUPITER_A2` | Hall of Worship, party, harder | 113 | no |
| 94 | `INS_JUPITER_B3` | Zealots Hideout | 116 | yes |
| 87 | `INS_JUPITER_B` | Zealots Hideout, party | 116 | no |
| 89 | `INS_JUPITER_B2` | Zealots Hideout, party, harder | 118 | no |

- An instance: 8 players, 3 hours, closed 10 minutes after the last one leaves; warnings at 30, 20, 10 and 5
  minutes. 200 layers each, 300 of the two for one player.
- Three entries a day for each, no job suit, not riding, no trade transport. A player may go back into a
  running one.
- `ENTER_LIMIT_CONDITION_SOLO_N_PARTY` lets a character in alone or behind its party's master. The others need
  a party of two or more, as pharaoh_tomb.md has it.
- OURS: a minimum level above the highest a character can have here (110) counts as that level.

## The way in and out

- `GATE_EU_TO_JUPITER_FIELD` stands in Eastern Europe and leads to the field.
- `GATE_JUPITER_FIELD_TO_JUPITER` stands in the middle of the field and lists the six. OURS: the order of the
  list; no table links this gate to anything.
- Each instance's own gates lead back to the field, in front of the temple.
- The gates' places are in `instancegates.csv` (OURS file name): a `_RefTeleport` row joined with its object's
  place in `_RefObjCommon`, for the gates that always stand in a world.
- Without the file or the worlds the server runs on, and says that the temple stays closed.

## Inside

- **The party Hall** (86, 88): a room's last monster opens the next door. The bosses stand in dungeons of their
  own (0x8013 to 0x8015), and a portal appears when their hall is cleared.
- **The party Hideout** (87, 89): 25 doors in dungeon 0x8016. A cleared room opens a door; the room behind it
  sleeps until somebody walks through.
- **The two for one player** have every door open, and their monsters come back.
- Bosses: The Earth, Yuno and Jupiter in the Hall; Zielkiaxe, Babilion and Baal in the Hideout. Baal appears
  when Babilion dies.

### Walking through a door

READ: `POSITION_EVENTZONE_IN` and `_OUT` (s:0x690230, s:0x690510) take the event
`{1, 3, 1, player, zone, in or out}`. The zones are triggers of the rooms' floor meshes, named after the doors.
INFERRED: the walk raises the event; the raise was not found. OURS: the server hears a zone as a circle of 60
around the door, and only while the door is open.

A door in a dungeon stands a quarter turn on from the yaw its row holds: every unturned gate has -90 degrees there
and 0 in the field. Without it the Hideout's doors stood edge-on and left their doorways open.

A closed door stops only those in its own hall. The dungeons share coordinates, and a door of one stood in the
way in another.

## Rows the client's index leaves out

The archive has everything the temple needs, but its lists do not name all of it.

| what | parts | how many |
|---|---|---|
| monsters, NPCs, doors | `characterdata_36200`, `36300`, `38600`, `38700`, `38800` | 179 of 192 |
| monster skills | `skilldata_33200`, `33300`, `33400`, `33500` | 295 of 310 |

- The client reads the `_JUPITER_` rows of these parts before the listed ones, whose rows stand where both have
  one (`CharTables.TEMPLE_PARTS`, `SkillDataReader.TEMPLE_PARTS`).
- The server's `skills` table needs the same skill rows. A monster whose skills it lacks walks up to its target
  and never strikes.
- The doors' shapes come from the same character parts (`export-navmesh`).

The rooms' light maps carry their light already. As in the Qin-Shi Tomb the client takes 0.75 for the diffuse
input there (OURS, dungeon.md); the block's colour left the Hideout's floors black.

## Doubts

- INFERRED: which species stands in each nest. The order inside two rooms of world 94, and a few pairs in 87
  and 89, are less certain than the rest.
- The last group of world 87 and of world 89 counts more monsters than its trigger wakes: 31 against 14 and
  32 against 15. "You have defeated Zielkiaxe and his followers" and the same line for Babilion therefore never
  show. The counting rule is READ (s:0x690a70, s:0x55e9b0) and kept.

The supply soldier (NPC_JUPITER_SOLDIER_03) sells three tabs of goods for gold: potions, arrows and one alchemy
scroll. The shop tables of some client archives list the store without its goods, so the server sends them
(`-npc-shops-csv`, test_items_npc.md, "Stores for NPCs of the archives"; OURS). Goods the server's item table does
not have are left out, and a tab with none of its goods is not shown.

OPEN: the temple's quests exist as texts only. Baal's eight
lines of speech are named by no trigger. Entry tickets are switched off in the data.
