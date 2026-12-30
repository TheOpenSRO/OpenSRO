# The fortress war

The largest system in `docs/SYSTEMS.md` by class count — 39 classes — and the
one with the richest refusal vocabulary in the whole protocol: **111 of the 609
codes in `docs/protocol/error_codes.md` are fortress codes.**

The rules are in `server/internal/siege`. Round 1055 built the fortresses in
peace on them (`server/internal/session/fortress.go`, "The fortresses in peace"
below); the sign-up, the battle and the rewards followed in rounds 1055-1075
(`internal/siege`'s battle, record, repair, return and schedule files). The
OPEN points left in this system are listed in the sections below.

## How this was recovered, because the method generalises

Every requirement below came out of the same two-step move:

1. Find the server functions that return a fortress code —
   **69 of them** mention one.
2. Annotate each code with its client name from `error_codes.md`, then read the
   branch that produces it.

Step 2 is what makes the checks legible. A branch returning `0x280c` is not
"the fifth test in the registration path"; it is `TOOLESSGUILDLV`, and the
comparison right above it is therefore the minimum guild level. Nothing had to
be inferred from the shape of the arithmetic.

## Registering for a war — `FUN_00633910`

Read in the order the function tests, because the order is visible to players:
a guild failing two requirements is told about whichever comes first.

| # | check | refusal |
|---|---|---|
| 1 | the character is in a guild (`char[0x72f] != 0`) | `0x280b` `FORT_ETC_ERROR_NOTJOINGUILD` |
| 2 | neither the guild nor the fortress is already held | `0x2811` `FORT_ETC_ERROR_ALREADYPOSSESSFORT` |
| 3 | the alliance matches | `0x2812` `FORT_ETC_ERROR_WRONGALLIANCE` |
| 4 | the character is the guild master | `0x2807` `FORT_ETC_ERROR_ONLYGUILDMASTER_ACTION` |
| 5 | **guild level ≥ 3** | `0x280c` `FORT_ETC_ERROR_TOOLESSGUILDLV` |
| 6 | **guild members ≥ 7** | `0x280d` `FORT_ETC_ERROR_TOOLESSGUILDMB` |
| 7 | enough gold | `0x280f` `INTERACTION_FAIL_NOT_ENOUGH_MONEY` |
| 8 | not already applied | `0x2810` `FORT_OFFICIAL_FORTWAR_APPLY_ERROR_03` |

then `AQ_Siege__QUERY_SIEGE_REQUEST_ADD`, and the answer goes out on opcode
`0xb05e`.

The two numbers are literals:

	if (GuildLevel() < 3)                 -> 0x280c
	if (*(byte *)(guild + 0x24) < 7)      -> 0x280d

**`guild + 0x24` is the member count, and that is a cross-check rather than a
new reading.** `server/internal/guild` already treats that offset as the member
count, from a completely different function — the "is this guild full"
predicate at `0x005d0fb0`, which compares the per-level capacity table against
the same field. Two unrelated checks reading one offset the same way is what
makes it safe.

Note also what the level-1 capacity means here: a level-1 guild holds **15**
members (`guild.MaxMembersByLevel`), so the seven-member floor is not the
binding constraint — the level-3 requirement is.

## Tax — `FUN_0062f640`

The ratio is validated straight off the packet before anything else:

	62f68c  mov ebx,DWORD PTR [esp+0x10]   ; the ratio, 16-bit
	62f690  lea ecx,[ebx+0x14]             ; + 20
	62f693  cmp cx,0x28                    ; against 40
	62f697  ja  reject                     ; UNSIGNED above

so the accepted set is `(uint16)(ratio + 20) <= 40`, which as a signed value is
**−20 to +20 inclusive**. One unsigned comparison rather than two signed ones is
the usual compiler shape for a symmetric range, which is why it looks stranger
than it is. `server/internal/siege` reproduces the instruction, not the range,
and tests it across all 65,536 inputs.

Two further refusals:

- setting the ratio to the value it already holds → `0x2838`
  `FORT_MANAGER_TAX_ERROR_03` (the current value comes from
  `AQ_Siege::FUN_0061ca10`);
- anyone but the guild master → `0x2807`.

Accepted changes go to `AQ_Siege__QUERY_SIEGE_TAX_RATIO`, and the answer on
`0xb05e`.

**A negative tax is legal**, which is worth stating because it is the kind of
thing a reimplementation would clamp to zero without noticing.

**And the paying side agrees (round 321).** `Fortress_TaxRatioForActor`
(`0x004862a0`) -- the term a teleport fee gains at a fortress-controlled gate --
reads the ratio as a short at `fortress[4] + 0x20` and returns it unchanged when
it is below 1, so a negative ratio reaches the fee rather than being floored.
The setting side and the paying side were read from different functions on
different days and say the same thing.

## Who may hit what

READ `CGObjPC::vslot_395` (`0x0052bf90`), read through in round 1071. What this page
said before was read from `CGObjSiegeStruct::vslot_395` (`0x0052c500`), which is the
rule for a structure's own blows, not for a blow on one.

| Target | Refused with |
|---|---|
| any structure, outside the war | `0x3043` |
| a flag of one's own guild or its union | `0x303c` |
| the own guild's or union's command post | `0x303e` "It is allowed to attack the defending guild only." |
| a place where no command post stands | `0x3044` |
| a gate that is open or broken | `0x3042` |
| a shut gate | nobody: its own guild may break it, too |
| any other structure of the own guild or its union | `0x303f` "It is allowed to attack the siege guild only." |
| a structure of a fortress nobody holds | nobody |

OURS: a guild without a part in the war is refused with `0x3020`; the original has sent it
out already.

Only a plain attack may be aimed at a structure: a skill is an invalid target, and a
pet sent at one is refused with `0x3045`.

## The fortresses in peace (round 1055)

Messages: `0x385f` {u8 kind, ...} is the news (kind 0 the list on entering the
world, 7 a new tax ratio, 0x12 {u32 fortress, u8 hired} for the holder's guild,
0x1a a new notice). `0x705e` {u32 npc, u8 command, u32 fortress, ...} is
answered by `0xb05e` {u8 command, u8 1, ...} or {u8 command, u8 2, u16 code}.

| Command | Asks | Answers |
|---|---|---|
| 0 | the tax | u32 fortress, u16 ratio, u64 tax |
| 1 | u16 ratio | u16 ratio |
| 2 | u64 gold to collect | u64 gold |
| 3 | who is hired | u8 hired |
| 4 | u8 NPC to hire | u8 hired |
| 0x19 | the notice | u32 fortress, str notice |
| 0x1a | str notice | nothing more; the news, kind 0x1a, goes to everybody |

**Who pays tax.** A reference row's column 55 names the fortress an NPC or a
gate pays. A purchase, a sale and a gate's fee each carry the ratio; a repair
does not. The holder's guild and union pay none of a ratio above 0. The fortress
gets what the tax added; a discount costs it nothing.

**What the client is told.** The select reply `0xB045` of a taxed NPC ends in an
s16, the rate this player pays (0 for the holder's side of a rate above 0). The
client adds it to the store's prices and shows it in the talk box. OURS: `0x385f`
kind 0x80 {u8 n, n x {u32 fortress, s16}} gives a player its rates on entering
the world, for the town gates this client places itself.

**Hiring** (`s:0x632100`): 1 battle aide, 2 smith, 4 trainer; 30,000 gold and
3,000 GP each. Refused in this order: `0x2818` war running, 3 no such fortress,
`0x2806` not the holder, `0x2807` not the master, `0x2809` hired already,
`0x280f` gold, `0x280e` GP. The NPCs always stand; `s:0x4c93d0` empties the menu
of one for everybody but the guild that hired it. The manager's is open to the
holder and its union.

**The manager's lines** (READ `c:0x6fe030`, item 0x33): tax, hiring, the war's
business, the blessing, the notice, the GP history, the dungeon. The third,
fourth and seventh are not offered yet. The hiring line is red for the union.

**The tax window** (READ `c:0x763f00`, `resinfo\iftaxmanagement.txt`): what each
fortress taxes comes from `siegefortress.txt`, seven bits: smith, armour,
grocery, potion, gate, specialty, ferry. Jangan's and Hotan's tax the first six,
the Bandit Fortress the last two. The slider runs from -20 to 20.

OURS: tax may be changed and collected at any time until the schedule is built,
and Collect takes all of it (the original's question for it was not found).

## Signing up (round 1055)

**The timetable** (READ, the schedule's rows and jobs `s:0x679320`,
`s:0x6354f0`): guilds sign up from 0:00 to 12:00 and fight from 13:30 to 15:30,
every day. `-fortress-times` sets it; off by default until the war is complete.

`0x385f` says when a period changes, the kind byte alone (READ `s:0x62ee90`):
0x33 sign-up opens, 0x34 closes, 2 the war starts, 6 it ends. The war's end
clears every sign-up.

| cmd | at | request | answer after `{cmd, 1}` |
|---|---|---|---|
| 5 | manager | u32 fortress | the last war and the next, each u8 month, day, weekday, hour, minute; u8 a guild wants to attack |
| 6 | official | - | four times u8 month, day, hour, minute: war start, war end, sign-up start, sign-up end; then u8 signed up, and if so u32 fortress, u8 as union |
| 7 | official | u32 fortress, u8 as union | u32 fortress, u8 as union |
| 8 | official | u32 fortress | u32 fortress, u8 as union |

The guild hears of 7 and 8 as kinds 0x0c and 0x0d, `{u32 fortress, u8 as
union}` (READ `s:0x61e620`, `s:0x61e7e0`).

- Signing up costs the master 1,000,000 gold for Jangan and Hotan and 500,000
  for the Bandit Fortress. Withdrawing returns nothing: that removal touches no
  gold (READ `s:0x633c40`).
- "As union" is only for a guild in the holder's union: it defends beside the
  holder and pays nothing. Any other guild signs up with 0; the wrong one of the
  two is `0x2812` (READ `s:0x633910`, `s:0x61d300`).
- Jangan's official takes the sign-ups for Jangan and the Bandit Fortress,
  Hotan's for Hotan. Another's is `0x283a`, withdrawing `0x283b`.
- Outside the sign-up both are `0x2814`; withdrawing without one is `0x2813`.
- OURS: a server that was down when a war ended drops its sign-ups on start.

**The windows.** The official's (ginterface 303, `iffortresswarapplywnd.txt`,
READ `c:0x760480`, `c:0x75fb30`, `c:0x761d40`) shows the war's and the sign-up's
dates and a row for each fortress he serves, padded to eight. A row's button
applies to attack, or to defend when the holder is in the player's union, or
takes that back (READ `c:0x763030`), and asks first (READ `c:0x7632f0`). The
manager's (302, `iffortressbusiness.txt`, READ `c:0x754d30`) shows the last war,
the next, and whether a guild wants to attack.

## The battle (round 1058)

**The ground.** A fortress's ground is the regions of its game world
(`_RefInstance_World_Region`). OURS: `0x385f` kind 0x81 {u8 n, n x {u32
fortress, u8 m, m x u16 region}} tells the client them on entering the world, and they are part of the open world here, where the
original has a world for each fortress with an entrance of its own.

**The structures** are the event zones that name the fortress's world, each with
its object at an upgrade level (TypeID 1/2/5; the fourth: 1 heart, 2 guard
tower, 3 gate, 4 defensive position, 5 headquarters, 6 barricade). Their spawn
record is an NPC's with health, structure id and state before it (READ
`c:0x534220`). State 1 is broken (the map's second object is drawn), 2 a gate
that stands open. A structure has no attack of its own, a guard tower neither:
its row names no skill.

**Blows** (READ `s:0x52c500`, `s:0x52d920`, `s:0x40f990`). Only the weapon's
plain attack harms a structure, without skill, mastery or defence. Who may
strike which structure is in "Who may hit what".

**The seal.** While a guard tower stands the heart refuses every blow with
`0x3040`, and for 180 seconds after the last one fell with `0x3046` (READ
`s:0x600ec0`, `s:0x601081`). A capture puts the towers and the seal back. A war that
starts with every tower still broken from the last one has no seal (READ
`s:0x600cbf`, `s:0x600ffb`).

**The heart** counts the damage of every guild. When it breaks, the guild that
did the most takes the fortress, at once and until the next capture (READ
`s:0x62a5b0`). The heart, gates, towers and positions stand whole again, one
upgrade level lower; barricades and headquarters go. At the war's end the last
holder owns it (READ `s:0x61f1e0`).

**News** (READ `c:0x895bb0`). `0x385f` kind 1: 30 minutes to the war's start; 3,
4, 5 and 9: 30, 20, 10 minutes and 1 to its end; 8 {u32 fortress, the list's row
of the holder} a capture; 0x0a {u32 fortress} the seal comes off; 0x0b {u32 fortress, u32 object, u32 structure, u16
state}, with {str guild} behind it when a command post fell (READ `c:0x896c94`):
"[Command Post] of Guild [%s] is destroyed."; 0x0e a battle rank, {u8 1, u8 rank} to the character, and for the last
rank {u8 0, str name, u8 rank} to its guild and union.

**Who fights whom** (READ `c:0x998280`). On the ground during the war every
guild is an enemy but one's own and its union's: two attacking guilds are, too.
A party member cannot be struck; the own guild and its union are `0x303c`.

**A death there** is the war's whoever the killer is (READ `s:0x4e6590`, cause
6). It costs a fifth of an ordinary one, under the same cap, and no murder
points (READ `s:0x4e6d60`). The dead lie for 180 seconds: the wish to come back is
passed over for the first 15, and at the end they come back without one (READ
`s:0x52cdb0`, `s:0x50fee0`, `s:0x52d9b0`). OURS: an early wish is answered.

**Battle ranks** (READ `s:0x61f3c0`, `s:0x61f580`): a kill counts for the killer
and for the members of its party within 1000. Six ranks, each with a buff that
takes the last one's place, from `siegefortressbattlerank.txt`. The next
war's start takes it from everybody on the ground (READ `s:0x60128b`, `s:0x6204e0`).

**The battle record** (round 1071). A kill also counts a death for the dead, if a
player did it (READ `s:0x52d6cf`, `s:0x61f2d0`). `0x385f` kind 0x11 {u32 fortress, u32
kills, u32 deaths} tells a character its own, after each change and on entering the
world (READ `s:0x620110`, `s:0x4df9e0`). The client works out the rank from the kills
with `siegefortressbattlerank.txt` and wears its icon under the player's block, the
tip naming the rank, the kills and the deaths (READ `c:0x7b62c0`, `c:0x939be0`).

A second icon names the fortress and its holder (READ `c:0x7b69a0`), and after the last
guard tower fell counts the 180 seconds to the heart; the system window tells it at
each whole minute, at 90 and from 30 down (READ `c:0x896b89`).

The records and what each guild did to a heart are stored (READ: the original's
queries at `s:0x622120`, `s:0x622380`, `s:0x622460`), so a restart in a war loses
neither. Barricades, headquarters, flags and called guards are
stored too (READ `s:0x49ea20`, `s:0x634e30`, `s:0x49dc80`, `s:0x49e0b0`; round 1073). The
attackers' wait after a capture and the heart's seal are not: the original has both as
tick counts in memory (READ `s:0x601100`). OURS: all is stored every 10 seconds, not at
each blow; a flag's and a guard's time runs on while the server is down; and when the
server was down at a war's end, who held a fortress then owns it, without the war's
reward.

**Coming and going** (rounds 1058, 1071, 1072). The way in is the entrances in the
field: gates of the open world whose links lead to the fortress's own
`*_FORT_GATE` points. In the war such a gate refuses (READ `s:0x61d3d0`)

- `0x1c1a` a job suit, in peace too;
- `0x1c1c` who has no part in the war;
- `0x1c1e` an attacker within 300 seconds of a capture (READ `s:0x601036`);
- `0x1c1b` a side that is full. Each side has half of the world's
  `WorldMaxUserCount`; the attackers of a fortress without an owner have all of it.

In peace anybody may enter. The gates inside (charge, glory, resurrection) ask
nothing.

An arrival on a fortress's ground is protected for 11 seconds, 6 elsewhere
(READ `s:0x600c50`, `docs/protocol/arrival_guard.md`).

Who is moved out, and where:

- the war's start: everybody on no side, to the town gate `siegefortress.txt` names
  (READ `s:0x601170`, `s:0x601690`); OURS: asked every second while it lasts;
- a capture: everybody who now attacks, the old owner's guild too, to an entrance in
  the field (READ `s:0x601400`);
- five seconds after the war's end: everybody but the owner's guild, to the town
  gate (READ `s:0x601306`).

Who comes back after a death (READ `s:0x601700`): the holder's own guild at the
Gate of Resurrection (the point `*_REVIVAL_GATE`), its union at a `*_FORT_GATE`
inside, an attacker at its command post, and everybody else, an attacker without a
command post too, outside at an entrance in the field.

The list (`0x385f` kind 0) has two waits after each row, {u8 1, u32 seconds} or {u8
0}: until the attackers may enter, and until the heart can be struck (READ
`s:0x61d83a`, `s:0x61d892`). OURS: a u32 at its end names the fortress whose war the
reader's guild has a part in; the fortress icon shows wherever its members are.
OURS: a restart in the war forgets a capture's wait.

**Return to the fortress** (round 1071; the action window's button 1015). `0x705d`
{u32 fortress} takes a member of the holding guild to the Gate of Resurrection
(READ `c:0x7941ba`, `s:0x51a5b0`), once in 600 seconds. Only a refusal is answered,
`0xb05d` {2, u16 code}: `0x7c06` in a job suit, `0x7c07` no fortress held, `0x7c08`
too soon, `0x7c09` not from here. The wait is told with `0x320c` {2, 5, u32 seconds}
(READ `c:0x88dad0`) and stands in the button's help. OURS: it is kept across a
relog, and a dead character is refused. The wait's clock runs over the button's icon,
the seconds left of 600 (READ `c:0x6a2b70`, `c:0x67e7b4`).

**Refused while the war is on**: a return scroll on the ground `0x18eb`, a
reverse one `0x18f2` (READ `s:0x4a0380`, `s:0x4a00c0`); and for a guild that has a
part in it, inviting `0x4c71`, leaving `0x4c72`, expelling `0x4c73`, and its union's
asking, leaving and expelling, `0x4c75` to `0x4c77`.

**Gates** (round 1066). A gate stands shut (state 0), open (2) or broken (1). A shut
one stops everybody, the holder's side too, in war and in peace ("What stops a
walker").

Each gate has a pulley, an NPC with interaction 0x1f; its row names the gate's event
zone (READ `s:0x4cc460`). `0xb045` carries the gate's state for it (READ
`s:0x4c95c0`). The talk window has a line for the holder's guild only, open or
shut, red for a member who may not: the commander, the deputy and the
administrator may (READ `c:0x6ff50f`, `c:0x700086`), and the master.

`0x705e` command 0x15 {u32 fortress, u16 state} (READ `s:0x634c90`) is answered `0xb05e`
{0x15, 1, u32 fortress, u32 structure, u16 state}, and everybody gets `0x385f` kind
0x0b. Refusals: `0x2827` and `0x2828` a pulley without a gate, asked to open and to
shut, `0x2829` another fortress's, `0x283c` a broken gate. OURS: the client says
"It is not allowed to operate" for all of them; it has no text by code.

The gate's model has a clip for each: 0 shut, 0x3d open, 0x7a opening, 0x51 shutting
(READ `c:0x531d60`). OURS: an open gate is clicked by its leaves only, so that a click
between them walks through.

**The look of a worn structure** (round 1075; `client/scripts/world/structure_wear.gd`).
`atstructeffect.txt` has, for each structure, a model for each of three states, a sound
for the damaged and the broken one, and the effects of six levels. READ `c:0x531ca0`:

| Health | Model | Level of the fires |
|---|---|---|
| full | 0, whole | none |
| above 0.6 (`0xd86fc0`) | 0 | 5 - 5 x the health's part, cut to a whole number |
| 0.6 and below | 1, damaged | the same |
| broken (state bit 1) | 2 | 5 |

A new model or level takes the old effects away and starts the new level's
(`c:0x531b10`). An effect's last three columns: 0 in every row; whether it goes on; and
when it plays: 0 always, 1 only as the structure gets worse, 2 as it is mended, 3 as it
comes into view. The blast of a breaking one is a 1. As the state gets worse the sound
plays and, when its row has a number, the camera shakes, 50 for 500 ms (`c:0x531a10`).
MEASURED in our client: a guard tower's fires, its damaged model, its blast and its ruin.
OPEN: the table's reader (`c:0x5339f0`) takes a line by its first word, `#TARGET`, `#BSR`,
`#EFFECT` or `#SOUND`; nearly all lines begin with the structure's name instead, and only
those have the three last columns the reader wants. INFERRED: they count; both kinds are
read here.

## What a kill pays (round 1076)

`_RefSiegeQuest` has quests nobody takes on: each counts one kind of kill, and the kill
that brings a player's count to the quest's number pays the rows of
`_RefSiegeQuestReward` with its id (READ `s:0x631050`). The kinds (`s:0x630f90`): 1 guard
tower, 2 gate, 3 heart, 4 flag, 5 headquarters, 6 guard, 7 player. A barricade and a
defensive position have none.

- The kill goes to the player who did the victim the most damage, the first of two
  equals, and not to the last blow (READ `s:0x6317d0`, `s:0x631a30`). If they have left,
  it is counted for them and the killer is paid.
- `IsAccumulation` 0: the count begins again once it paid. Otherwise it goes on, so 10,
  30, 60 and 100 kills each pay once in a war. The count is one byte.
- Reward type 1 is `RewardValue` pieces of item `RewardRefID`. Without room for it the
  player gets `0x385f` {0x18}, for which the client has no text. Type 2 is skill
  experience: `RewardValue` times the level's experience unit.
- In a party every member alive, in the same world and within 1000 gets the item, and the
  experience at the party's average level, divided by all its members, near or not
  (READ `s:0x6313e0`, `s:0x631630`, `s:0x5bc340`).
- A pet's blow counts for nobody (READ `s:0x52d460`).
- All counts begin again at the war's end (READ `s:0x631d20`). They are not stored.
- Only a guard asks for the war (READ `s:0x631085`): the kill of a player counts at any
  time and anywhere, also in an arena.

The items are five scrolls, each a buff of 30 or 60 minutes: damage, defence, speed,
parry and hit.

## Blessings (round 1067)

The manager's fourth line sells a buff to one member of the holding guild or its
union (READ s:0x62fe70, c:0x6fe030). `refsiegeblessbuff.txt` has each fortress's:
id, fortress, skill, gold, guild points. The line's text is also the question.

- 0x705E `0x1c`, `{u32 fortress, u32 blessing}`; answer `{0x1c, 1}`.
- The tests in the original's order: the asker's guild, the row, the skill, the
  wait, a buff in its way, then gold and points.
- The buff lasts as its skill says and survives a new login. The same blessing
  again needs its skill's reuse time (an hour); the wait is kept in the timed
  jobs as type `0x60` (OURS).

| code | text |
|---|---|
| `0x2840` | `UIIT_MSG_FORTRESS_ERR_NOT_FOUND_BLESS_BUFF` |
| `0x2841` | `UIIT_MSG_FORTRESS_ERR_CANT_ENGAGE_BLESS_BUFF` |
| `0x284a` | `UIIT_SKILL_USE_FAIL_TIMEDELAY_COOL_TIME` |
| `0x300c` | `UIIT_SKILL_USE_FAIL_OVERLAP`, a buff in its way |

The client's texts for the codes are READ at c:0x7bafc4. It has none for `0x283d`
(not of the guild or its union) and `0x283e` (no position for it); ours shows two
of its other texts (OURS).

## The Cave of Discipline (round 1067)

The manager's seventh line: a cave of monsters for the holding guild and its
union, world 61 (`INS_SIEGE_DUNGEON`), eight at a time on the server, thirty
people in each. `refsiegedungeon.txt`: fortress, world, caves a day (2), gold
(600,000), guild points (3,000).

| command | does | answer |
|---|---|---|
| `0x1d` | asks | `{0x1d, 1, u8 used today, u8 open, [u8 inside, if open], u8 paid}` |
| `0x1e` | opens one: the holder's master, commander, deputy or administrator | `{0x1e, 1}` |
| `0x1f` | enters | the transfer |
| `0x20` | leaves, at the exit gate inside (interaction `0x28`) | the transfer |

- Opening is free. Whoever enters pays, their gold and their guild's points, once
  for each cave; coming back in is free.
- It stands for the world's 20 minutes, then puts everybody back where they came
  from. News 0x385F `0x15` (open) and `0x16` (gone), `{u8 kind, u32 fortress}`, go
  to the guild and its union.
- None is opened or entered from the war's thirty-minute notice to its end.
- `CreatedDungeonCount` and `CreatedDungeonTime` count the day's; another day or
  another holder starts at none.
- OURS: a new login puts a character back outside, as in the other instances.
  Riding, carrying trade goods, wearing a job suit or being dead refuses the entry
  with `0x2848`.

| code | text (`UIIT_MSG_FORTRESS_ERR_…`) |
|---|---|
| `0x2842` | `NOT_FOUND_DUNGEON` |
| `0x2843` | `CANT_CREATE_DUNGEON_BY_MAX_COUNT` |
| `0x2844` | `ALREADY_CREATED_DUNGEON` |
| `0x2845` | `FAILED_CREATE_DUNGEON` |
| `0x2846` | `FAILED_ENTRY_DUNGEON` |
| `0x2847` | `NOT_CREATED_DUNGEON` |
| `0x2848` | `IMPOSSIBLE_ENTRY_DUNGEON` |
| `0x2849` | `IMPOSSIBLE_ENTRY_DUNGEON_BY_FULL` |
| `0x284b` | `NOT_CREATED_TIME_DUNGEON` |

## The rest of the surface, enumerated but unread

| area | functions | codes |
|---|---|---|
| structures: build, upgrade, repair | `0x00633ec0`, `0x00634020`, `0x006341b0`, `0x00634c90`, `0x00634350` | `STRUCTURE_ACTION_ERROR_01..06`, `ALREADY_BUILD`, `DELAYTIME`, `NOTBUILD`, `NOTDESTROYGUARD`, `BATTLEAIDE_REPAIR_FAIL`, `BATTLEAIDE_UPGRADE_FAIL..FAIL4` |
| the smith | `0x00632660`, `0x00632a50`, `0x00633170`, `0x006333c0` | `SMITH_PRODUCT_ERROR_01..06` |
| granting positions | `0x005c7bb0` | `POSITION_GRANT_FAIL_01..06` |
| item use inside a fortress | `0x0049cc80`, `0x0049dc80`, `0x0049e0b0`, `0x0049e620`, `0x0049eb10` | `ITEMUSE_ERR_NOTPORTAL`, `ITEMUSE_ERR_NUMLIMIT`, `NOT_USE_ITEM`, `PORTALSTONE_FAIL_02/04` |
| the big one | `AQ_Siege::FUN_006232c0`, **11,816 bytes** | most of the `FORTRESS_ERR_*` family |

## The database surface

**Column layouts: MEASURED** (2026-12-30) in a private server's copy of the shard DB
(`INFORMATION_SCHEMA.COLUMNS`); the procedure bodies read there with
`OBJECT_DEFINITION`. The nine procedures with their argument counts remain what the
call literals gave:

	_SiegeFortressRequestSiege      4      _SiegeFortressTaxCollect       3
	_AddSiegeFortressObject        10      _SiegeFortressEngageBlessBuff  3
	_SiegeFortressHireNPC           5      _SiegeFortressEntryDungeon     2
	_UpdateSiegeFortressTaxRatio    2      _SiegeFortressFinished         1
	                                       _SiegeFortressTempFinished     1

The database has **nineteen** siege procedures in all — the ten others are
`_InsertSiegeFortress`, `_InsertSiegeFortressStruct`,
`_SiegeFortressCollectForgedItem`, `_SiegeFortressStructInsert`,
`_SiegeFortressResetStruct_NoTx`, `_SiegeFortressResetStructUpgradeLevel_NoTx`,
`_SiegeFortressResetTempStruct_NoTx`, `_SiegeFortressResetTempStructAll_NoTx`,
`_SiegeFortressStatusUpdateForWeb` and `_Guild_ResetSiegeAuthority`.

**The eleven reference tables:**

- `_RefSiegeBlessBuff`: Service, BlessID, FortressID, RefBlessBuffID, NeedGold, NeedGP
- `_RefSiegeDungeon`: Service, FortressID, WorldID, MaxCreateCount, EntryGold, EntryGP
- `_RefSiegeFortress`: Service, FortressID, CodeName128, Name, NameID128,
  LinkedTeleportCodeName, Scale, MaxAdmission, MaxGuard, MaxBarricade, TaxTargets,
  RequestFee, CrestPath128, RequestNPCName128
- `_RefSiegeFortressBattleRank`: Service, RankLvl, RankName, ReqPKCount,
  BindedSkillID, CrestPath128
- `_RefSiegeFortressGuard`: Service, FortressID, GuardRefObjID
- `_RefSiegeFortressItemForge`: Service, FortressID, RefItemID, ReqGold, ReqGP,
  ForgeTimeMin
- `_RefSiegeFortressRewards`: Service, FortressID, RewardTypeID, RewardValue,
  RewardCount
- `_RefSiegeLvlSummonMonster`: Service, RefObjID, RefOrgObjID
- `_RefSiegeQuest`: Service, QuestID, QuestName, QuestType,
  RewardConditionTargetCount, IsAccumulation
- `_RefSiegeQuestReward`: Service, QuestID, RewardType, RewardRefID, RewardValue
- `_RefSiegeStructUpgrade`: Service, Structname, BaseStructcodename,
  UpgradeStructname1..4

**The seven runtime tables** (no `_LOGEVENTSIEGEFORTRESS` in this database):

- `_SiegeFortress`: FortressID, GuildID, TaxRatio, Tax, NPCHired, TempGuildID,
  Introduction, CreatedDungeonTime, CreatedDungeonCount,
  IntroductionModificationPermission
- `_SiegeFortressBattleRecord`: FortressID, CharID, KillCount, KilledCount,
  RankUpDate, CurRank
- `_SiegeFortressItemForge`: FortressID, ItemRefID, Amount, Finished, StartDate,
  FinishDate
- `_SiegeFortressObject`: ID, FortressID, OwnerGuildID, RefObjID, HP, Region, PosX,
  PosY, PosZ, Direction, OwnerLevel
- `_SiegeFortressRequest`: FortressID, GuildID, RequestType
- `_SiegeFortressStoneState`: FortressID, GuildID, AccumulateDamage
- `_SiegeFortressStruct`: FortressID, OwnerGuildID, RefEventStructID, RefObjID, HP,
  MakeDate, State

**The procedures' bodies** (MEASURED 2026-12-30, the same copy of the shard DB):

- `_SiegeFortressFinished`: clears the battle records, the sign-ups and the barricades of
  the fortress and resets its structures. With no temporary holder (or the same one) it
  only clears `TempGuildID`; otherwise the temporary holder becomes the owner (`GuildID`,
  `NPCHired = 0`), the structures go to its base level, the item forge and the objects go
  and the old owner's siege authorities are cleared.
- `_SiegeFortressTempFinished`: the same clearing for a temporary holder. The heart,
  towers, gates and positions go back to their base objects under it, whole (state 0,
  the row's `_RefObjChar.MaxHP`); its objects are deleted and `NPCHired = 0`.
- `_SiegeFortressTaxCollect`: takes `OffsetGold` out of the tax (`-1002` when more than
  the tax there is) and adds it to the character's gold.
- `_UpdateSiegeFortressTaxRatio`: sets the ratio and passes it to the account DB.
- `_SiegeFortressHireNPC`: the character's gold, the guild's GP, then `NPCHired`.
- `_SiegeFortressRequestSiege`: the gold, then one sign-up per guild.
- `_SiegeFortressEntryDungeon`: the first entry's gold and GP.
- `_InsertSiegeFortressStruct`: an event zone of the fortress's world whose object is the
  structure, the HP its `_RefObjChar.MaxHP`; an existing row is kept.
- `_AddSiegeFortressObject`: writes one object and returns its new id.
- `_Guild_ResetSiegeAuthority`: clears a guild's positions 4, 8 and 0x10.

## The classes

| class | vtable | slots |
|---|---|---|
| `CGObjSiegeStruct` | `0x00af04fc` | 411 |
| `CGObjSiegeObject` | `0x00aefda4` | 408 |
| `CGameWorld_Siege` | `0x00b00fdc` | 62 |
| `CInstanceSiegeFortressStruct` | `0x00b0d1e4` | 20 |
| `CInstanceSiegeFortressObject` | `0x00b0d86c` | 18 |
| `CSiegeWorldContextController` | `0x00b01468` | 14 |

The two 400-slot classes are `IGObj` descendants — they share the object vtable
every world entity has, which is why a siege structure can be attacked, damaged
and killed through the same paths a monster is.

## What would close this row

The dungeon caps and the structure-upgrade costs are the two places where a real
number is being read from a structure this project has not mapped. Both lead to
the same place: **`AQ_Siege::FUN_006232c0`, 11,816 bytes**, which is where most
of the fortress logic lives and which no pass has read through.

## What a structure IS, and what a fortress weapon does (2026-09-18)

Recovered from the damage path rather than from `AQ_Siege`, and recorded here because this is the
page that will need it. Full evidence in `damage_pipeline.md`, "ONE of five damage kinds".

- **A fortress structure is TypeID (1,2,5,\*)** — `CGObj::IsFortressStructure`, slot 248. Real
  `characterdata` has 71: `STRUCTURE_FORT_STONE_*` (5,1), `STRUCTURE_GUARD_TOWER_*` /
  `STRUCTURE_LIGHTNING_TOWER_*` (5,2), `STRUCTURE_BIG_GATE_*` (5,3),
  `STRUCTURE_SMALL_DEFENSIVE_POSITION_*` (5,4), `STRUCTURE_HEADQUARTERS_*` (5,5),
  `STRUCTURE_BARRICADE_*` (5,6).
- **A fortress flag is TypeID (1,2,4,2)** — `CGObj::IsFortressFlag`, slot 244. Five rows:
  `STRUCTURE_AGGRESSIVE_FLAG`, `_DEFENSIVE_FLAG`, `_HEALING_FLAG` and two `_UP`. The rest of
  (1,2,4,\*) is NOT structures: (4,1) and (4,4) are `COS_GUARD_*` and (4,3) is `MOB_FW_*`, which is
  why slot 244 tests TypeID4 and slot 248 does not.
- **A PC's blow against either is damage kind 3**, computed by `FUN_0040f990` (736 bytes) after
  reading the attacker's weapon TID. **Unread** — it is the next probe for structure damage.
- **A fortress weapon (weapon-slot TypeID4 == 16) deals exactly 1 to anything that is not a
  structure or flag** — damage kind 4. Implemented as `combat.KindFortressWeapon`.


## The siege AsyncQuery: 26 named operations, and the DoWork dispatcher (round 436)

This file's own next probe was *"Read `AQ_Siege::FUN_006232c0` (11,816 bytes),
where most of the fortress logic lives"* — and it is independently the **largest
unnamed non-quest function in the game-logic core**, so two rankings agreed on
it.

**It is the siege AsyncQuery's `DoWork` dispatcher**: a switch on `param_2[10]`
with cases `0` to `0x1e`, its jump table at `0x6260f8` (READ again 2026-12-30).
Cases `1`, `4`, `9`, `0xe`, `0x12`, `0x17`, `0x19`, `0x1a` and `0x1c` do nothing.
**Case 0 is tax collection** —
it logs `"Before Tax:[%d], After Tax:[%d]"`; case 2 logs
`"After QUERY_SIEGE_TAX_COLLECT :: CurrentTax = %I64d"` and sends opcode `0x385f`.
Case 6 is the blessing buff landing (`"QUERY_SIEGE_ENGAGE_BLESS_BUFF_SUCCEEDED…"`).
Cases `0x10`, `0x13` and `0x16` build or upgrade a structure or an object and
refuse a bad spawn position with
`"invalid Add Siege Struct gen position is designated! [%d, %f, %f, %f]"`, the
matching `Add Siege Object` form and `"invalid Upgrade Siege Struct gen position
…"`. Case `0x14` logs `"…Not SiegeStruct Pointer"` for a null structure.

**And the engine names every operation.** Twenty-nine `QUERY_*` literals exist,
**twenty-six of them siege** — the complete list of what the siege system
persists:

| group | operations |
|---|---|
| tax | `TAX_RATIO`, `TAX_ACCUMULATE`, `TAX_COLLECT` |
| structures | `STRUCT_ADD`, `STRUCT_REMOVE`, `STRUCT_UPDATE`, `STRUCT_UPGRADE` |
| objects | `OBJECT_ADD`, `OBJECT_REMOVE`, `OBJECT_UPDATE` |
| item forge | `ITEM_FORGE_ADD`, `ITEM_FORGE_REMOVE`, `ITEM_FORGE_UPDATE`, `ITEM_FORGE_COLLECT` |
| registration | `REQUEST_ADD`, `REQUEST_REMOVE` |
| battle record | `BATTLE_RECORD_ADD`, `BATTLE_RECOED_UPDATE` *(the game's own typo)* |
| stone | `STONE_STATE_ADD`, `STONE_STATE_UPDATE` |
| other | `FINISHED`, `TEMP_FINISHED`, `TEMPORAL_OWNER`, `HIRED_NPC`, `MODIFY_GUILD_INTRODUCTION`, `ENGAGE_BLESS_BUFF_SUCCEEDED` |

The three non-siege ones are `OPENMARKET_UPDATE`, `UPDATE_EXP_BUFF` and
`UPDATE_EXP_SAVEUP`.

**The query-builder functions were already named after their own query** — an
earlier round spent that lever — **but under the wrong class**, which round 436
corrected (see below).
## The windows' help (round 1071)

- The world map's fortress signs: the name, "Large" or "Small", the guild that holds
  it, its master and its notice (READ `c:0x613260`). A fortress's own map names the
  holder in its title (READ `c:0x61312c`).
- The combat assistant's map: each structure's health, defence, level and what its
  next level asks (READ `c:0x6137d0`). A defensive position's first level is a
  construction, not an upgrade (READ `c:0x8798b8`).
- The tax window's three headings, the sign-up window's heads and dates (READ
  `c:0x76428b`, `c:0x760544`). The blacksmith's and trainer's list has one tab,
  "Siege weapon" and "Vehicle" (READ `c:0x75b330`).
- The made items' own help is in `ui/hud/fort_item_tip.gd`.

## The fortress sub-commands, and which interaction each needs (round 451)

`SiegeFortress_DispatchCommand` (`0x519e60`, dispatch index `0x05e`) reads a
`u32` then a sub-command byte and switches on it. Every arm but two first calls
`CGObjChar::HasAvailableInteraction` with a **literal interaction id**, so the
switch is also a map from fortress command to the NPC role that offers it:

| sub-cmd | id | callee |
|---:|---:|---|
| `0x00`–`0x05` | **0x17** | `FUN_0062f4e0`, `SiegeFortressMgr::HandleSetTaxRatio`, `FUN_0062f7c0`, `FUN_00632020`, `FUN_00632100`, `FUN_006322a0` |
| `0x06`–`0x08` | **0x18** | `FUN_00633610`, `SiegeFortressMgr::HandleSiegeRequest`, `FUN_00633c40` |
| `0x09`–`0x0c` | **0x19** | (singleton only), `FUN_006341b0`, `FUN_00634350`, `SiegeFortressMgr::HandleStructureRepair` |
| `0x0d`–`0x10` | **0x1a** | `FUN_006324a0`, `FUN_00632660`, `GObjPC::FUN_00632e50`, `FUN_00633170` |
| `0x11`–`0x14` | **0x1b** | `FUN_00632580`, `FUN_00632a50`, `FUN_00632fe0`, `FUN_006333c0` |
| `0x15` | **0x1f** | `FUN_00634c90` |
| `0x16`, `0x17` | **none** | `FUN_00633ec0`, `FUN_00634020` |
| `0x18` | **0x19** | `FUN_00634850` |
| `0x19`–`0x1f` | **0x17** | `FUN_0062f940`, `FUN_0062fa80`, `FUN_0062fd50`, `FUN_0062fe70`, `FUN_006301a0`, `SiegeFortressMgr::HandleCreateDungeon`, `SiegeFortressMgr::HandleEnterDungeon` |
| `0x20` | **0x28** | `FUN_00630ac0` |

**The per-id counts are 13/3/5/4/4/1/1, which reproduce round 450's census of
the same function exactly.** That census was taken from raw instructions
(`push <imm>; push <obj>; call 0x50cd80`) and this one from the decompiled
switch, so two readings with different failure modes agree.

**`0x16` and `0x17` are the two arms that skip the interaction check** — and
they are also the two the function special-cases before the switch, bypassing
the `FUN_004e72a0` target check (`if (local_16 != 0x16 && local_16 != 0x17)`).
Consistent: they are not NPC interactions at all.

### What each id is, from the engine's own query names (round 452)

The probe named above worked, and better than expected: the unnamed manager
blocks do not merely *log* their purpose, they **call an `AQ_Siege::QUERY_SIEGE_*`
function** to issue their database work. Those symbols carry the binary's own
names, and they are functions with arguments — verified at `0x62f7c0`, where
`AQ_Siege::QUERY_SIEGE_TAX_COLLECT(a,b,c,d)` sits on the success path with a
refusal code on the failure path — not constants mentioned in passing.

| id | what the block does | the engine's words |
|---:|---|---|
| **0x17** | fortress administration | `QUERY_SIEGE_TAX_ACCUMULATE`, `QUERY_SIEGE_TAX_COLLECT`, `QUERY_SIEGE_HIRED_NPC`, plus `HandleSetTaxRatio`, `HandleCreateDungeon`, `HandleEnterDungeon` |
| **0x18** | siege registration | `QUERY_SIEGE_REQUEST_REMOVE`, plus `HandleSiegeRequest` |
| **0x19** | fortress structures | `QUERY_SIEGE_STRUCT_ADD`, `QUERY_SIEGE_STRUCT_UPGRADE`, plus `HandleStructureRepair` |
| **0x1a** | item forge, instance **0** | `QUERY_SIEGE_ITEM_FORGE_ADD` / `_REMOVE` / `_COLLECT` |
| **0x1b** | item forge, instance **1** | the same three |
| **0x1f** | structure update | `QUERY_SIEGE_STRUCT_UPDATE` |
| **0x28** | **still unnamed** | no query at all |

**0x1a and 0x1b are the same forge twice, and that was read rather than
assumed.** The two blocks are four pairs of functions with matching sizes and
matching query calls, which is the COMDAT-twin shape — so a line-by-line diff
was taken of all three pairs that have one. Each differs in **exactly two
semantic places**:

	FUN_0061dac0(0)   vs   FUN_0061dac0(1)
	flag test on bit 8     flag test on bit 0x10

everything else being label renaming. `FUN_0061dac0` opens with
`if (2 < *(uint *)(in_EAX + 0x38)) Assert`, **bounding the collection it selects
from at two**. So the ids index two instances of one forge. What distinguishes
instance 0 from instance 1 is *not* claimed here — only that there are two and
these ids pick between them.

**Id 0x28 resisted.** Its handler (`0x630ac0`) issues no query: it reads a
`u32`, requires `GetLifeState() == 1` (alive, round 411), and ends in a slot
`0x378` call. Live state, not database work, so the query lever cannot reach it.

Twelve names filed and applied from this (`HandleTaxCollect`, `HandleHiredNpc`,
`HandleSiegeRequestRemove`, `HandleStructAdd`, `HandleStructUpgrade`,
`HandleStructUpdate`, and the six forge functions).

**One block was deliberately left unnamed.** `FUN_0062f4e0` issues
`QUERY_SIEGE_TAX_ACCUMULATE` but its own log strings say
`"Before COLLECT_TAX DB work 2 :: CurrentTax = %I64d"` and
`"Failed Update Accumulated Tax[COLLECT_TAX] 2"` — the query name and the log
name disagree about whether this is accumulate or collect, and a conflicting
signal is exactly when not to name.

Refusals: a failed interaction check answers `0xb05e` with code **3**, and an
unknown sub-command with code **5**.

## Rewards (round 1061)

At the war's end each fortress pays the guild that holds it, by the rows of
`_RefSiegeFortressRewards` (READ `s:0x626bd0`). Type 1: the item, to the guild's
master alone, and only while in the game. Type 5: the row's value times the level's
experience unit, to everybody of the guild, or of its union, on the fortress's
ground. They get `0x385f` kind 0x13. A master without room in the bag gets kind 0x14
{u8 0} and no item. OURS: that one shows the line about the full bag; the original's
client shows the same line for both.

## Repair and upgrade (round 1062)

The holder's hired battle aide (interaction 0x19) looks after the heart, the
towers, the gates and the defensive positions. Not while a war runs (`0x2818`).

`0x705e` command 0x0c {u32 fortress, u32 structure, u32}: repair, for anybody of the
guild, paid by them (READ `s:0x634950`, `s:0x4cfd50`). A missing point of health
costs the object's repair price over its whole health, at least 1 gold; all of it at
most 100,000,000. The first point of a broken structure is free. `0xb05e` {0x0c, 1,
u32 fortress, u32 structure, u32 health}, or `0x2831` whole, `0x2830` not enough
gold, `0x2825` no such structure.

Command 0x0b {u32 fortress, u32 structure, u8 class}: upgrade to one of the up to
four next objects of `siegestructupgradedata.txt`; a guard tower's are its classes
(READ `s:0x634350`). In this order: `0x2821` unknown, `0x2824` cannot be, `0x2823` no
such class, `0x2839` damaged, `0x2833` neither the guild's commander nor its battle
manager, `0x2834` the player's level, `0x2835` gold, `0x2836` guild points, `0x2837`
too soon after the last one. Gold, points and minutes are the present object's
characterdata columns 94 to 96, the level the next one's column 33.

Command 0x18 {u32 fortress}: `0xb05e` {0x18, 1, u32 fortress, u8 count, count x {u32
structure, u32 time to its next upgrade}} (READ `s:0x634850`; OURS: seconds).

The aide's map (READ `c:0x895bb0`): `0x385f` {0x0f, u32 fortress, u8 count, count x
{u32 structure, u32 object, u32 health, u16 state, u8 named, the name when 1}}. The
name is the guild a camp belongs to. It is sent to each player who comes on the
fortress's ground (READ `s:0x6019a0`) and every 30 seconds to all there (READ
`s:0x600f60`). OURS: also with the answer to 0x18, and to whoever repaired or
upgraded. A place with nothing on it has health 0. The client
has the rest from its own files: the icon (`_r` damaged, `_d` destroyed), the prices,
the next objects, and the place, the event zone's point on the fortress's map. An
empty defensive position is built on with command 0x0b, class 0 (READ `c:0x75c3b0`).

A war's damage stays until it is repaired. OURS: a fortress nobody owns is whole
again after each war.

When the owner changes at a war's end, every heart, tower, gate and defensive position
is reset (its base object, whole, the new owner's) and its MakeDate is set to now, so
the upgrade time starts over (`endFortressBattles`, round 1266). An owner that keeps the
fortress keeps the times; a fortress that had no owner is reset for its first one. READ
in a private server's copy of the shard DB (`_SiegeFortressFinished` ->
`_SiegeFortressResetStructUpgradeLevel_NoTx`), which may differ from the original's.

## The fortress's page of the world map (round 1161)

- The world map's pages 1001 to 2000 show the structures (READ `c:0x6205b0`): each in
  its object's picture, 24 by 24, `_r` when damaged and `_d` when destroyed, looked at
  again every half second (READ `c:0x624a50`). INFERRED: the picture's middle is on
  the structure's place.
- Each BARRICADE zone has a fence. The holder's guild and union see a fence that stands
  in two changing colours; everybody else sees them all alike (READ `c:0x6205b0`).
- A structure that has lost health since the last list changes between its two damaged
  pictures (READ `c:0x897657`, `c:0x619277`).
- The help (READ `c:0x613260`): the holder's side reads condition, level, health and
  defence, but a camp's name only. Everybody else reads the name only, and of their
  own guild's camp its guild, defence and health.
- A structure's help can carry a "feature" line (READ `c:0x613bb0`): the tests at
  `0x613b9c` and `0x613ba6` compare the record's `+0x54` and `+0x70` words, which are the
  lengths of the two strings at `+0x40` and `+0x5C`. The line shows when both texts are
  there; the label is `UIIT_STT_FORT_BATTLEAIDE_FEATURE`, the first string is a text id
  (through `0x8c9bb0`) and the second is printed as it is. Which data file fills those
  fields is still OPEN (the event zones of the archive tested name none).

## The blacksmith and the trainer (round 1063)

The holder's hired blacksmith (interaction 0x1a) makes items for the guild, and the
trainer (0x1b) pets: the scrolls of TypeID 3/3/3/2 (READ `s:0x6327c4`). What each
fortress makes, and what one piece takes in gold, guild points and minutes, is in
`siegefortressitemforge.txt` (the server's `fortressforge.csv`).

`0x705e`, the trainer's commands 4 higher:

| Command | Body | `0xb05e` answer, after {command, 1} |
|---|---|---|
| 0x0d | u32 fortress | u32 fortress, u8 has, and if so u32 item, u16 count, u8 ready, u64 seconds left |
| 0x0e order | u32 fortress, u32 item, u16 count | u32 fortress, u32 item, u16 count, u64 seconds |
| 0x0f cancel | u32 fortress, u32 item | u32 fortress, u32 item |
| 0x10 collect | u32 fortress, u32 item, u16 count | u32 fortress, u32 item, u16 count |

One order at a time for each of the two, of up to 20 pieces. The gold is the player's,
the points the guild's; a cancelled order is not paid back. Only the guild's master and
the maker's administrator (guild position 8 for the blacksmith, 0x10 for the trainer,
READ `s:0x63276c`, `s:0x632b5c`) order, cancel and collect. With such an administrator
in the guild everything takes 85 % of gold, points and time. Errors: `0x280a` busy,
`0x2816` too many, `0x2817` not allowed, `0x2819` nothing made, `0x281a` not ready,
`0x281b` more than was made or than a stack holds, `0x281c` no room in the bag.

An order survives a restart, and ends when the fortress changes hands. The client's
window is `resinfo\iffortressmakeitemwnd.txt` (READ `c:0x75a010`). OURS: its question
shows what an order takes, the chat tells of items collected or cancelled, and the
fortress NPCs' windows close when the player walks out of their talking range.

## Using the made items (round 1064)

READ unless marked. All but the scrolls and the peace guards work only while
the war is on and only on the fortress's ground. The use is the ordinary item
use with an option byte of ours (`session/fortressitems.go`) and these bodies:

| Item | Type | Target | Body | Who may | Again after |
|---|---|---|---|---|---|
| Guard's tablet | 3/3/3/6 | a point | u32 fortress, u16 region, 3 × f32 | the holder's commander | 20 min |
| Flag | 3/3/3/9 | a point | the same | both sides' commander and deputy | 5 min |
| Barricade manual | 3/3/3/8 | a building place | u32 fortress, u32 zone | the holder's commander, deputy, battle manager | 30 s |
| Headquarters manual | 3/3/3/8 | a building place | the same | an attacker without one: commander, deputy | 30 min |
| Repair kit | 3/3/1/10 | the selected structure | u32 uid | commander, deputy | 30 min |
| Shock bomb | 3/3/6/2 | the selected target | u32 uid | anyone | 5 min |
| Monster scroll | 3/3/3/11 | none | none | the holder, in peace | none |

- **Choosing the place** (`c:0x674b90`): a tablet and a flag put a marker under
  the mouse and a click sends. A manual shows the places where its structure can
  stand; a click on one starts a 5 s bar (`c:0x629f00`) and its end sends. A
  blow on the player stops the bar, Escape leaves the mode. OURS: the places are
  drawn as see-through models, and another war item is ignored during the bar.
- **Guards** take the level of the player who called them and attack everybody
  but the holder and its union, for 20 minutes at most. OURS: how far
  they see (300), follow (500) and roam (60).
- **Flags** help their own guild and its union nearby: more damage and hit rate,
  more defence and parry, or 5 % health every 5 s, for at most 24 fighters. They
  have health and can be destroyed.
- **A barricade** closes the way for the attackers until it is broken. At most
  25 a fortress. MEASURED: half of each model's width closes the way.
- **The headquarters** is where its guild's dead come back. A broken one, and
  every one at the war's end, is gone and its place free again.
- **The repair kit** gives its structure a percentage of its health every 3 s for
  12 s, and holds its user behind a bar meanwhile, whose cancel stops it (round 1171). **The shock bomb** stuns up to 8 enemies in 20 for 3 s and throws some
  back.
- **Guard towers from level 2 and the heart** carry a skill of their own that
  puts states on enemies around them. INFERRED: once every 5 s, in a war only.
- A called guard shows its guild's name (READ `c:0x9c70e0`: its record carries it); INFERRED: a flag and a headquarters too.

- **Questions** (round 1071): a tablet and a flag ask before they are sent, each with
  its own text; a siege weapon's blow whose wearer has lost the position is refused
  with `0x3047`.
- **All nine monster tablets** call theirs since round 1071: Tai-Sui, Battle Golem,
  Hyeongcheon and Mujigi had been refused, as their monsters are in another table.

### Guards posted in peace (round 1065)

The items of type 3/3/3/7, which the combat assistant sells: spear guards and bow
guards, each in one kind that stands guard and one that patrols.

- READ: only in peace, on the holder's own fortress, by its commander, deputy or
  battle manager; at most 30 a fortress, 15 for the Bandit Fortress.
- READ: a posted guard stays, across server restarts too, until it is killed or
  its fortress changes hands. Its health is kept when it has changed by more
  than 100.
- READ `s:0x52c6a0`, `s:0x52caf0`: in peace a guard fights murderers and
  assaulters only, in the war everybody but its guild and that guild's union.
- OURS: how far they see (300), follow (300, a patrol 700) and roam (20, a
  patrol 300).

## The guild's positions (round 1065)

Button 41 of the guild window. The master gives a member a position with
`0x70FF` {u32 member, u8 position}; `0xB0FF` answers {1, u32 master, u32 member,
u8 position} or {2, u16 code}.

| Position | Value | At most |
|---|---|---|
| Commander: the guild's master | 1 | 1 |
| Deputy commander | 2 | 4 |
| Fortress war administrator | 4 | 1 |
| Production administrator | 8 | 1 |
| Training administrator | 0x10 | 1 |
| Military engineer | 0x20 | 10 |

- READ `s:0x5c7bb0`: who may be given which position, and the refusals
  `0x4c58`..`0x4c5d`. None can be given or taken while the guild is in a war
  (`s:0x5c5760`), and its master cannot hand the guild over then either
  (`s:0x5c6981`).
- READ `s:0x5c5960`: a guild that loses its fortress loses the positions 4, 8
  and 0x10.
- OURS: a row whose words are too long for the window moves to the left.

## Siege weapons (round 1065)

Hammers and axes, TypeID 3/1/6/16.

- READ `s:0x5251f1`: only the positions in the item's `Param5` may wear one; in
  the real rows the commander, the deputy and the military engineer.
- READ: their basic attack is `SKILL_CH_FORTRESSWEAPON` or, for a European,
  `SKILL_EU_FORTRESSWEAPON`. They do 1 damage to anything but a structure or a
  flag (above).
- MEASURED: an axe of level 101 took 754 and 799 from a gate.
- READ: the known game files give players none. Five hammers have a price, but no
  shop lists them, the blacksmith makes neither kind, and no other table of the
  client names one. Whether a monster drops them is OPEN.
- OURS (round 1082): the fortress clerks in Jangan, Hotan and Constantinople sell
  the hammers and axes of the degrees 6 to 11 (levels 42 to 101) in a tab of their
  own, for the price in the item's row (`client/scripts/npc/shop_reader.gd`). The
  twelfth degree is left out: its rows ask for level 5, and its hammer strikes 30
  times as hard as the eleventh's.

Data: `fortressstructures.csv` has the flags and a `Skill` column, and
`fortressguards.csv` the called guards. Both come from `export-refdata -mode
gameworlds`; give it `characterdata_*.txt`, and `textdata_object*.txt` for the
guards' names.

## Taking away guards and barricades

READ (commands 0x16 at s:0x633ec0 and 0x17 at s:0x634020). Both are the
common request with the thing's own object id in place of an NPC's.

| Command | Takes away | When (the client's button) | Positions | Success |
|---|---|---|---|---|
| 0x16 | a posted guard | peace | commander, administrator | `{0x16, 1}` |
| 0x17 | a barricade | war | commander, deputy, administrator | `{0x17, 1, u32 zone}` |

The tests, in order: 0x282a no guard / 0x282b no barricade, 0x282c another
guild's, 0x282e (guard) / 0x282f (barricade) the wrong position, then the
fortress. The client asks `UIIT_MSG_FORT_STRUCTURE_DELETE_WINDOW` first and
reports a guard's end with `UIIT_MSG_FORT_COMMON_DISMISS_COMPLETE`; a
barricade's end has no text.

A barricade's record names no guild, so the client goes by the fortress's holder.

A monster called in a war has the same button, for the commander who called it
(`UIIT_MSG_FORT_SUMMONMON_DISMISS_WINDOW`, since round 1071).

Command 0x0a builds a structure on the server (s:0x6341b0), but no window of
the client sends it; ours does not take it. READ again 2026-12-30: `s:0x6341b0`
(412 bytes) looks the object up (`3` when absent), refuses with `0x281e`, `0x281f`
or `0x2820`, and applies through `s:0x6226b0`.

### What stops a walker

READ (`s:0x4aac00`, `c:0x9e01c0`): each structure stands at an event zone, and
the zone's first parameter says whom its ground stops. The ground is the model's
navigation mesh, one rectangle whose cells carry the event byte. Only walking in is
stopped, walking off is not, and no guild is looked at.

| type | stops | structures |
|---:|---|---|
| 1 | always, whole or broken, in war and peace | heart, guard towers, defensive positions, headquarters |
| 2 | while one is built | barricades |
| 3 | while shut (state 0) | gates |

Neither the start nor the end of a war works a gate (READ: the state's setter,
`s:0x4cf860`, is not called there), so a shut one stays shut in peace until an
officer of the holder opens it at its pulley.

READ again 2026-12-30 (`s:0x4aac00`, 761 bytes): in this function the test is the
event's type (`a2[15]`: 1 always, 2 if built, 3 if shut) and whether the walker is
coming in (`a3 == 1`); it has **no height term**, and it also lets a further test pass
(`0x4aae0b`-`0x4aae2b`, slots `+0x400` and `+0x4cc`). Who counts as inside the event
zone is decided before this function: the zone is the gate's own cells, so a walker on
the wall above never reaches the test (MEASURED: with a navigation mesh the walk stops
at the cells, `eventShut`, round 1286; `gateStop`'s height is the stand-in without a
mesh). For blows, an edge with flag 0x80 blocks only when both ends stand on the ground
(`s:0x98d960`-`s:0x98d983`), which is what `gateBetween`'s height test stands for. The
function is slot `+0x4d4` of CGObjChar, and
every COS class and CGObjMob have the same one (READ), so pets, mounts and monsters
are stopped as players are. The rectangles are in
`session/fortressgates.go` and `world/structure_world.gd` (MEASURED).

### Reach to a structure

READ (`s:0x4ad8e0`, `s:0x4f10d0`, `s:0x98d660`): the distance is taken to the nearest
point of the ground's outline, without the two body radii. Bows and crossbows then
walk to 91 and reach 130, staffs, wands and harps 70 and 100, for swings and
skills alike (`s:0x4af3c0`, called at `s:0x4adbe3` and `s:0x4ae064`); other weapons keep their
own range.

### Blows through a gate

READ (`s:0x528d70`, `s:0x58e52b`): a target with the way to it blocked is refused with
0x3010, "path interrupted". That line test names no walker, so the zones above
do not count in it. An edge with flag 0x80 blocks it when both ends stand on the
ground (`s:0x98d880`), unless the mesh's header has bit 3 (`s:0x9b51a4`). MEASURED: the
gates' models have the flag, the barricades' have the bit, the others have neither. So a
gate stops blows and a barricade does not. The flag is static: a gate stands between
the two sides whether it is shut, open or broken (`s:0x4cf860` writes the state and
`s:0x4cf9a0` sends it, neither touches the mesh; `session/fortressgates.go`, `gateBetween`). A
client's claimed position on the far side of what stops a walker is refused too (OURS,
`session/navmesh.go`).

### Target windows

READ (c:0x699540). Guards, called monsters and barricades use
`iftw_fortressstructure.txt`, whose button (c:0x564df0) is the one above.
Gates, towers, the heart and headquarters use the common piece: name and
health, no level and no rank.
