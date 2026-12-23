# Capture the Flag

An event of its own, not the battle arena's flag match (`battle_arena.md`).
Players sign up with Event So-Ok in a town, are put in two teams on a map of
their own, kill monsters until one drops the key to their door, and win by
having the flag on their own pole when twenty minutes are up.

Round 1041. The code: `server/internal/ctf` (rules, times, bytes),
`server/internal/session/capflag.go` and `capflag_match.go` (sign-up and the
match), `client/scripts/net/flagwar_net.gd` and
`client/scripts/world/flagwar_ui.gd`. `s:` is the game server's binary, `m:`
the shard manager's, `c:` the client's. READ unless a line says otherwise.

## When

The schedule table defines the event (`SCHEDULE_DEF_FLAG_WORLD_PARTICIPATION`
12 and `SCHEDULE_DEF_FLAG_WORLD` 13) and has no row that gives it an hour. The
starts are OURS: 8:00, 20:00 and 22:00 each day, between the battle arena's.
`-capture-the-flag "HH:MM,..."` changes them, `off` runs none.

| | |
|---|---|
| ten minutes before | the sign-up opens, news `02` (`m:0x66d582`) |
| five, one minute before | news `0d`, `0e` |
| the start | the list closes, the matches are made, news `04` to everybody |
| ten seconds later | the monsters stand, news `08`, the clock runs (`s:0x5f0c90`) |
| twenty minutes later | the result, news `09` (`s:0x5f0d40`) |
| about a minute later | everyone home, news `05` |

## Who

Level 20 and up, alive, in a town, in no job suit, no free PvP team, no
exchange, stall or fight (`s:0x645c90`, `s:0x648270`). Tested at the sign-up
and at the start.

The pairing (`m:0x669c20`): everyone by level, the highest first, sixteen to a
match. A coin says which team the first joins, then they go a, b, b, a, a, b,
b. The band is the highest player's: to 35, 50, 65, 80, 90, and above. A match
needs four players in the two lowest bands and eight above (`m:0x66a19e`);
short of that it is called off (`06`).

## The map

World 29 `INS_EVENT_RANDOMMATCH`, region 0x8009, `Dungeon\wchina\event.dof`.
Points are the region's x and z (`s:0xb45b28..0xb45e44`).

| | red (0) | blue (1) |
|---|---|---|
| camp | 2104, -8 | -183, 5 |
| monsters around | 1314, 255 | 607, 200 |
| own pole | 1578, 202 | 339, 198 |
| door | 1300, -102 (zone 233) | 620, -102 (zone 232) |

The white pole with the flag stands at 992, -340, behind both doors.

Ten monsters stand on each side, by the band (`s:0x644690`): bear, fox, raven,
penguin, kangaroo, Jinn. One of each ten holds a key. The original spreads them
300 units around the point and lets the walls cut that; this server has no
walls for a dungeon and keeps them within 150 (OURS).

## Playing

- The key lies where its holder fell. A click on it opens the door of the
  clicker's own team, for everybody and for the rest of the match
  (`s:0x646ea0`, `s:0x6460c0`). In the original anybody may take either key, so
  a team can take the enemy's and shut it in for good. Here a key is the team's
  in whose hall it fell, and the other team's click does nothing (OURS, round
  1043).
- The open door's smoke (`event_p_door.bsr`) stays: the client keeps the open
  doors in a list of its own (`c:0x4f8810`), which only the walk asks
  (`c:0x9e01c0`).
- The map is five parts (MEASURED on its floors): two camps, two halls and the
  court of the white pole. A camp's door (x 1921 and -2) lets a walker out and
  never in. No blow, skill, pet or monster's notice passes a closed hall door,
  the wall between the halls or a camp's door; the refusal is the original's for
  a blocked path, 0x3010 (`session/capflag_areas.go`, round 1043: the original
  asks its floors' edges, this server the parts).
- A locked door throws a player back with `08`;
  here the walk ends at it, on both sides of the wire.
- The carried flag is one model for both teams (`getflag.bsr`, one texture; MEASURED), on
  `Bip01 Spine` with Rotate 990: upright along the spine.
- Five seconds at the white pole or the enemy's with a flag on it take the flag
  (`s:0x647460`); a flag on the ground is taken at once. Five seconds at the
  own bare pole plant it (`s:0x647880`). One player at a pole at a time (`12`).
- A flag is carried for a minute at most, then it falls. It falls at the
  carrier's death too. A carrier neither strikes nor casts. If the carrier has
  left the map altogether the flag is back on the white pole (OURS).
- Only the other team can be attacked (`s:0x646160`), and only while the match
  runs.
- Killing an enemy less than ten levels away pays one Ice Trophy
  (`s:0x5f1870`).
- The dead choose "Resurrect at your camp." and stand there, whole, half a
  minute later (`s:0x5f1a00`, `s:0x644980`).
- The team whose pole has the flag at the end wins, and each of its players
  gets one Ice Trophy, `ITEM_ETC_E080723_ICETROPHY` (`s:0x646be0`). With the
  flag on neither it is a draw. A team that has left altogether has lost
  (OURS). Nothing in the data takes the trophy: no exchange and no quest names
  it.

## Bytes

`0x74B2` client to server, no body: signs up, or takes the name back
(`c:0x703767`). So-Ok's line comes with the NPC's byte of the select reply
`0xB045`: 1 sign up, 2 take back, 0 no line (`s:0x645790`, `c:0x6f8560`).
OpenSRO takes the request only from a player who has So-Ok open.

`0x34B1` server to client (`c:0x4f8890`), a first byte:

| byte | after it | |
|---|---|---|
| 02, 0d, 0e | | starts in 10, 5, 1 minutes |
| 04 | | the matches have started |
| 05 | | the clock goes |
| 08 | u16 world | the match begins, twenty minutes on the clock |
| 09 | | the match is over |
| 0a | u32 player | five seconds' bar over a player |
| ff | u8 code, ... | to one player |

The codes:

| code | after it | |
|---|---|---|
| 00 | | signed up, or taken back: the client goes by the line it sent |
| 04, 05, 06 | | no sign-up now; the level; too few players |
| 08 | | the door is locked |
| 09 | string name | the own team has the flag |
| 0a | | the other team has it |
| 0b | u32 door, u8 team, string name | a key was taken and the door is open |
| 0c | | up at the camp in thirty seconds |
| 0e | u32 ms played | every ten seconds |
| 0f | | the flag fell |
| 10 | u8 team, string name | the flag was planted |
| 11, 16, 17 | | won, lost, a draw |
| 12, 13 | | somebody is at that pole |
| 14, 15 | | not from where or how the player is |
| 18 | | the client has no text for it |
| f0 | u8 team, u8 doors | OURS: the reader's own team, ff for none, and whether the map has the two doors. The battle arena sends it too, with 0 |

The team byte ends a player's spawn record (`pcspawn.Record.Team`, entity
`+0x81d`). With a team of one's own it alone decides who is an enemy
(`c:0x9de780`) and what everybody wears (round 1042): `c:0x9db840`, while the own team is
set, goes through `c:0x9dae50` to `c:0xa60f90(3 or 4)`, which attaches the
ConditionID 5 row of `charactervisualchange.txt` with that Pram1. MEASURED: row 1002 is
red (team 0) and 1003 blue (team 1), the battle suits `fort_man.bsr` and `fort_woman.bsr` in slot 3
or 4 of their material list, Slot 0x073F: over everything but the weapon and
the shield. No mark floats over anybody (until round 1042 the PvP marks stood
in). Names keep their colour: the rule for them (`c:0x9cfd50`) does not ask the
team.

Every text goes to the large notice in the middle of the screen
(`c:0x4f8a4a`, `c:0x77b5b0`), the result too; codes 14 and 15 alone are a system
line (`c:0x4f9017`). The system line under each notice is OURS.

The way home is the layer's close (`s:0x5f80b0`): each player to the place kept
when the match took it.

The clock (`CIFTimerWnd`) touches the minimap's left edge, 68 down
(`c:0x79f030`: the screen's width - its own - 0x81, 0x44).

## Data

`_RefGame_World`, `_RefInstance_World_Region`, `_RefEventZone` and
`objectstring.csv` in `-gameworld-dir`, the ten `NPC_EVENT_FLAGWAR_*` rows of the
NPC export and the six `MOB_EV_*` of the monster export. An install that runs
the other instances has them all.

## OPEN

- What the original does with a prize when the bag is full.
- The half minute before the camp has a small window of its own in the
  original (`c:0x63b6e0`); here it is a line and the bar over the body.
