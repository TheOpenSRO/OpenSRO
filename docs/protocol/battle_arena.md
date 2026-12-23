# The battle arena

Two teams, one world of their own, twenty minutes at most. Players sign up with
the arena manager in a town while a kind's window is open, are paired by level,
and fight for points or for flags. Rewards are arena coins and skill experience.

Round 1040. The code: `server/internal/arena` (rules, schedule, bytes),
`server/internal/session/battlearena*.go` (sign-up and the match),
`client/scripts/net/arena_net.gd`, `client/scripts/world/arena_ui.gd` and the
`client/scripts/ui/hud/arena_*.gd` windows. `s:` is the game server's binary,
`m:` the shard manager's, `c:` the client's. READ unless a line says otherwise.

## Kinds and goals

| kind | number | who signs up |
|---|---|---|
| Random | 0 | one player |
| Party | 1 | the leader, for a party of five or more (`m:0x66e990`) |
| Guild | 2 | the master, naming ten to sixteen members |
| Job | 3 | one player in a job suit |

| goal | number | bit | |
|---|---|---|---|
| Occupy | 0 | 0x10 | in the code of both sides, opened by no schedule and offered by no window; not built |
| Score | 1 | 0x20 | points for kills |
| Flag | 2 | 0x40 | flags on the own poles |

The classes match: `CGame_BattleArenaRandom`, `...Party`, `...Guild`, `...Job`,
each with its `...Participation`, and `CBattleArenaInfoOccupy`, `...Point`,
`...Flag`.

## Signing up

- Every town's `NPC_BATTLE_ARENA_MANAGER` has interaction 0x21. His select reply
  0xB045 ends with a u16 (`s:0x669dd0`, `c:0x6f87b0`): the goal bits with the
  number of the kind on offer in the low nibble, 4 for none; or 0x8000 alone for
  a character on a list, whose only line is the cancel.
- One kind is offered at a time, the one whose window opened last. OURS: when that
  one closes while another is still open, the other is offered again.
- The kind's line opens a second page with his words for it and Register
  (`c:0x7020c0`, items 0x3a and 0x3b). Below level 20 the client refuses here.
  A guild's master then picks the members, everyone picks the goal, and a
  question confirms it.
- Tests in order (`s:0x669480`, `s:0x668080`): level 20; the window open; a
  party's leader or a guild's master; alive, out of a fight, in a town, not
  trading and without a transport; the job suit on for the job arena and off for
  the others.
- The same tests run again when the match is made. Who fails is told and dropped.
- OURS: the request is only taken with the manager selected.

## Pairing

- Random (`m:0x6723b0`): by level, sixteen to a match, the sides drawn
  a, b, b, a, a, b, b ... from a coin. An odd last player stays out.
- Party and guild (`m:0x672d40`, `m:0x673730`): by average level, neighbours
  against each other, an odd last group stays out.
- Job (`m:0x674120`): hunters and traders against thieves, by level, in equal
  numbers of 32, 16, 8, 4 or 2.
- A match needs four players in the two lowest level bands and eight above them.
- Bands (`m:0x66aa40`), from the average level: 20, 36, 51, 66, 81 and 91 up. The
  band picks the monsters.
- Worlds: `_8` for random and party; `_8` or `_16` for guilds, by more than
  sixteen players; `_8`, `_16` or `_32` for jobs.

## The match

| when | what |
|---|---|
| the match's window opens | five-minute news |
| +240 s | one-minute news |
| +300 s | the match is made; ten seconds later the players are moved |
| +15 s | the gate time ends, play begins (`s:0x667660`) |
| every 10 s | the clock |
| 25 s before the end | the dead stay down |
| 15 s before the end | play ends, results and rewards |
| the end | everyone goes back to where they were |

- The dead stand up at their gate after ten seconds with full HP and MP
  (`s:0x662a20`). Nothing is lost by dying.
- A player who leaves the game leaves the match. OURS: a match one side has left
  ends at once, and the others go home fifteen seconds later.

### Score

- A player is 6 points for the team and the killer. A monster is what its row in
  `_RefGameWorldNPC` says.
- The board, at most every three seconds: both totals and the five best.

### Flag

- White poles in the middle carry flags. Clicking one takes five seconds and
  gives the flag; clicking an empty pole of the own colour takes five seconds and
  sets it there. Flags can be taken from the other side's poles too.
- A carrier wears `SKILL_BATTLE_ARENA_FLAG_GET_01` and can neither attack nor use
  a skill. After 60 seconds, or at death, the flag falls to the ground, where
  anyone picks it up at once.
- The score: 1000 for each flag standing on the own poles and 1 for a kill.
- OURS: clicking a flag or a pole opens no talk window.
- OURS: moving more than five units stops the work at a pole, and a flag whose
  carrier vanishes returns to the middle.

## Rewards

| | win | draw or loss |
|---|---|---|
| Random, party | 5 coins | 1 coin |
| Guild, job | 7 coins | 2 coins |

(`s:0x669070`.) The coin is `ITEM_ETC_ARENA_COIN`. The skill experience is the
level's unit from the level table times the world's `REWARD_WIN`, `REWARD_LOSE`
or `REWARD_DRAW`. With a full bag the coins are lost and the player is told.

`NPC_BATTLE_ARENA_EXCHANGER`, beside the manager in Hotan, sells for gold and
coins together: `CheckCurrencyRequirement` (`s:0x617360`) asks the gold first and
then, under price bit 0x400, the coins in the bag, refusing with 0x184d
(`UIIT_MGS_ARENA_NOT_ENOUGH_COIN`). The tooltip writes the coins last
(`c:0x679581`), the purchase box in a row of their own (`c:0x7c1a80` kind 10). The
gold is itemdata's, as in every store here (WORLD_ISSUES, "Shop prices").

## Bytes

Client to server, 0x74D3:

	01 {u8 kind} {u8 goal} [guild: {u32 character}...]   sign up
	02                                                   take the name back

Server to client, 0x34D2. Strings are u16 length and bytes; scores are u32.

| bytes | meaning |
|---|---|
| `02 kind goals16` | sign-up open, a banner and lines |
| `0f kind goals16` | still open |
| `03 kind goals16` | closed |
| `0d` / `0e kind goals16` | five minutes, one minute |
| `04 kind goal` | the match starts, the windows are made |
| `08 left_ms` | play begins |
| `09 kind outcome coins skill_exp` | 1 won, 2 lost, 3 drawn |
| `05 kind` | the match is over |
| `ff 00 action kind` | the request went through |
| `ff 02..0d` | it did not; `ArenaNet.LINE_KEYS` has the texts |
| `ff 0e`, `ff 0f` | party or guild too small. The original's client has no case for either; ours shows the text it holds (OURS) |
| `ff 40 points` | own points, a line and a number over the head |
| `ff 41 a b n {team name points}` | the board |
| `ff 80 name`, `ff 81` | a flag taken by the own side, by the other |
| `ff 82` | the five-second bar |
| `ff 83` | the flag fell |
| `ff 84 team name` | a flag set |
| `ff 85`, `ff 86` | someone else is at this flag, at this pole |
| `ff 87` | not in a safe zone |
| `ff 88 a b` | the flag match's score |
| `ff 89` | already carrying one |
| `ff f0 total_ms elapsed_ms kind goal` | the clock |
| `ff f1` | standing up in ten seconds |
| `ff f2` | the bag is full |

## The windows

| window | file | place |
|---|---|---|
| members (0xa0) | `arena_guilduser_select.2dt` | the middle |
| rules (0xa2) | `arena_rule_select.2dt` | the middle |
| score (200) | `arena_game_score.2dt` | (width - 262, 258), `c:0x584ef0` |
| ranking (0xa3) | `arena_game_rank.2dt` | (width - 262, 288), `c:0x582d20`; not in a flag match |
| result (0xb5) | `arena_game_result.2dt` | the middle, `c:0x5834c0` |
| clock | `iftimerwnd.txt` | against the minimap's left edge, 68 down (`c:0x79f030`) |

Team 0 is red and wears a tiger, team 1 is blue and wears a dragon. The blue total
stands on the left, the red one on the right. The archive's picture names have the
colours the wrong way round: `gil_red_dregon.ddj` is the blue dragon,
`gil_blue_tiger.ddj` the red tiger. A total on the left ends where its record
starts (`c:0x55c500`).

The clock's digits turn red for the last minute, and `countdown.wav` sounds at each
tenth second of it.

## Data

Not in the repository. Both files go in `-gameworld-dir`; without them, or with
`-battle-arena off`, the arena stays closed and the server runs on.

- `arenaschedule.csv`: `Name,DateStart,DateEnd,Interval,DayOfWeek,Hour,Minute,
  Second,Duration`, the schedule table's rows whose names start with
  `SCHEDULE_DEF_BATTLE_ARENA`. `..._PARTICIPATION` rows are the sign-up windows,
  the plain ones the matches, `..._MATCH_POINT` and `..._MATCH_FLAG` when each goal
  is on. Times are the server's own clock.
- `_RefGameWorldNPC.csv`: what stands in each arena world. For a monster the
  parameters are the band, points, count, seconds until it returns and rank; the
  poles and their colours come from it too.
- `mall.csv` (`-mall-csv`, `export-refdata -mode mall`): its `npccoin` rows are the
  exchanger's coin prices. An older file sells his goods for gold alone.
- The worlds themselves, their gates (`GATE_ARENA_..._A_GATE`, `..._B_GATE`) and
  their settings are rows of files the server already reads.

## Open

- Occupy: how ground is held and counted.
- The safe zone's edge. The refusal is there, the test for it is not.
- `UIIT_MGS_ARENA_ERR_CANT_PARTY_WITH_OPPONENT_IN_BATTLE_ARENA` (0x2c28) and its
  neighbour: the party system's refusals for players in a match.
- How the original moves the clock on a screen wider than 1024. Ours keeps its
  distance from the middle.
