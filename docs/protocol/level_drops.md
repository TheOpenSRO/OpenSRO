# The loot a monster gives by its level

Round 1027. `server/internal/leveldrop` (the tables and the roll), `server/internal/session/leveldrops.go`
(the kill), `cmd/server -drops-dir`. What is assigned to one monster by name is the other half:
[refdata_schema.md](refdata_schema.md), "Drop tables".

The tables are server data. They are not in the client's archives and not in this repository: an
operator brings them. Without them a kill pays its assigned drops, or the stand-in potions of
`combat.LootTables`.

## The kill (READ, `FUN_007245c0`, called by CGObjMob slot 349)

`MOB_AUTOMOB` leaves nothing. Any other monster drops, in this order:

1. **Its own rules** if it has any for its rank (`FUN_00725990`), else, for ranks 3 and 8, **a unique's
   extras** (`FUN_00726020`).
2. **Its assigned drops** (`refdata.MonsterDrop`): its group rows, then its item rows ("Assigned drops").
3. **The rounds.** Each round makes eight draws: gold; gear; potions; cures; elixirs; tablets; arrows
   and bolts OR scrolls; magic OR attribute stones. They stop when the kill has reached its limit.

| Rank | Stacks at most | Rounds | Tries per draw |
|---|---|---|---|
| 0 | 8 | 1 | 1 |
| 1 champion | 9 | 2 | 1 |
| 3 unique | 60 (Roc 250) | 10 | 30 (White Snake 60) |
| 4 giant | 30 | 5 | 4 |
| 5 titan | 60 | 60 | 1 |
| 6 elite | 20 | 4 | 1 |
| 7 | 30 | 8 | 1 |
| 8 | 60 | 10 | 30 |

A party monster has nine times the tries and nine times the gold. A draw ends at its first item.

## One draw (READ, `FUN_00726a70`)

- Gear becomes **rare gear** once in 1,000 draws.
- `FUN_007244f0`: a number below 1,000,000, divided by the drop rate, is looked up in the class's
  running chances for the monster's level. It names an item list, or nothing.
- `FUN_00724120`: the list is the monster's country's (3: China or Europe, evenly). An item is picked by
  weight, then passes its own chance (`rand % 100 <= Absolute`). An empty gear list steps down one list
  (rare gear three). Gear that needs a higher level than the monster's is swapped for one of the same
  kind from the first lower list that fits.
- `FUN_00724400`: the plus, 0 to 7. A plus is refused, and the try spent, for item classes past 23.
- The white stats and blue options are those of any drop ([magic_options.md](magic_options.md)).

## Assigned drops (READ, `FUN_00724e30`, `FUN_00724a00`; round 1028)

A monster has rows of two kinds, each piece a stack of 1. The group rows go first.

| | Group row (`_RefMonster_AssignedItemRndDrop`) | Item row (`_RefMonster_AssignedItemDrop`) |
|---|---|---|
| `DropRatio` | once for the row | once for each attempt |
| `DropAmountMin..Max` | pieces, all given | attempts |
| The piece | an entry of the group taken evenly, kept with its `SelectRatio`; a miss draws again | the row's item |
| `Overlap` 1 | a drawn entry is off the list, so it comes once | - |
| Room | a row does not start in a full kill; one begun is finished | stops at the limit |
| Gear | white stats of any drop, +0, and exactly the options of the entry's `RefMagicGroupID` (`_RefMagicOptGroup`, Service 1; a Value of 0 is rolled) | the row's `OptLevel` and its nine options |

`refdata.RollGroupDrop` and `RollAssignedDrop`. An item row's own plus and options are not carried: no row
of the tables we have uses them, and none of them is a piece of gear.

## Gold (READ, `FUN_00724330`, `FUN_00726900`)

`rand % 101 <= chance`, then an even amount from the level's range. Times 9 for a party monster, 4 for
ranks 4 and 7, 30 for ranks 3 and 8, or the monster's own rule. The gold rate multiplies the pile. Every
round can leave its own pile. The pile's item follows its final amount: `ITEM_ETC_GOLD_01` below 1,000,
`_02` below 10,000, `_03` above (`session.GoldPileItem`).

## A unique's extras (READ, `FUN_00726020`)

- 5 to 8 pieces of gear (rank 8: 1 or 2, Roc 50 to 80) of the monster's level, +1 to +5 (the lower of two
  throws), with "Cannot be repaired" and the durability it adds. An accessory is drawn again.
- 0 to 2 more pieces without that option; 0 to 2 elixirs; 10 to 20 return scrolls (rank 8: none).
- A piece that rolls no blue options is thrown away, so about three in ten are left.
- Bone Lord, White Snake and Roc have counts of their own.

## A monster's own rules

A rule belongs to a monster, a rank and a group. A monster with any rule for its rank gets no unique
extras and no rank multipliers.

| Group | Meaning |
|---|---|
| 0 | P1 to P2 pieces of gear; a row with Command 4 adds `Option`, P2 in 101 |
| 1 | rare gear once in P1 draws; P2 divides the class draw |
| 6 | P1 to P2 elixirs |
| 10 | P1 to P2 tablets |
| 11 | P1 times the gold; P2 rounds |
| 12 | P1 tries per draw; P2 rounds |
| 14 | P1 to P2 return scrolls |

READ and kept: rare gear is `rand % P1 == 1`, so a P1 of 1 never gives it.

## The files

A directory of CSVs, each with a header row. Items and monsters are named by code name.

| File | Columns |
|---|---|
| `dropgold.csv` | MonLevel, DropProb, GoldMin, GoldMax |
| `dropoptlevel.csv` | OptLevel, Prob (running, rising to 1) |
| `dropclass.csv` | Class, MonLevel, Prob1, Prob2, ... (`Equip`, `RareEquip`, `Recover`, `Cure`, `Ammo`, `Scroll`, `Reinforce`, `MagicStone`, `AttrStone`, `Tablet`) |
| `dropassign.csv` | CodeName, Weight, Absolute, Group (from 1; -1: the item's ItemClass), Count |
| `dropoptions.csv` (optional) | MagicGroup, OptionID, Value: the options of a drop group's gear |
| `alchemymerit.csv` (optional) | Group, Level, Value: the advanced elixir a broken piece of equipment gives ([alchemy.md](alchemy.md), "Breaking equipment") |
| `droprules.csv` (optional) | MonsterCodeName, Rarity, Command, Group, P1 to P5, Option |

They match `_RefDropGold`, `_RefDropOptLevelSel`, the ten `_RefDropClassSel_*`, `_RefDropItemAssign`
(Service 1 rows) `_RefMagicOptGroup` (`LinkID`, `MOptID`, `Value`) and `_RefCustomizingReservedItemDropForMonster`. A bad row stops the server at boot. An
item the server does not have is left out and counted in the boot log.

`monsters.csv` needs its `Country` column (`export-refdata -mode monsters`, round 1027). Without it every
monster counts as 3, either country.

## OURS and OPEN

- OURS: the drop rate also works below 1, and is the operator's `drop_item_rate`. Assigned drops do not
  use it (READ: neither does the server).
- OURS: a not-repairable option that does not fit on a piece is left off it. The server writes it on
  a ruled monster's piece all the same.
- OURS: without `dropoptions.csv` a drop group's gear is rolled at the pick-up, with random options.
- OURS: a group row whose list is used up stops; the server would divide by zero.
