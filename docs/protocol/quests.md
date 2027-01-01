# Quests (round 785)

The quest system end to end: where each piece of a quest lives in the
operator's own data, how the retail server runs it, the messages the retail
client speaks, and what TrueSRO does. Labels: **READ** (from a binary, with
the address), **MEASURED** (counted in the data), **INFERRED**, **OURS**
(TrueSRO's own choice), **OPEN**.

`quest_scripting.md` is the older reverse-engineering trail (rounds 427-434);
its conclusion that the classless quests are Lua is confirmed here with the
scripts themselves.

## 1. Where the data is

| piece | source | label |
|---|---|---|
| id, code name, required level, text ids | `questdata.txt` (Media.pk2): 0 Service, 1 ID, 2 CodeName, 3 level, 4 Korean title, 5 `SN_<Q>`, 6 `SN_PAY_<Q>`, 7 xxx, 8 `SN_PAYCON_<Q>`, 9 `SN_NN_<Q>`, 10 `SN_NC_<Q>` | READ (client `GlobalDataManager::FUN_0097e470`), MEASURED 696 rows in service |
| rewards | `refqusetreward.txt` (the client's copy of `_RefQuestReward`, 709 rows; spelled so): 0 QuestID, 1 CodeName, 2 IsView, 3 basic-reward flag, 4 item-reward flag, 5 how many items the player picks (0: all are given), 6 filter on, 7 only the own race's, 8 and 9 zero in every row (9 is read as a gender filter), **10 gold, 11 EXP, 12 skill EXP, 13 SP, 14 AP** | READ (client 0x97f2e0, labels in `UI_QUESTREWARD::FUN_00605250`); 10/11/12 MEASURED against every `SN_PAYCON_` text checked ("Exp 270 / GOLD 205") |
| reward items | `refquestrewarditems.txt` (`_RefQuestRewardItems`): 0 QuestID, 1 CodeName, 3 item code, 7 count | count INFERRED |
| race, prerequisite list, objective texts | `questcontentsdata.txt`: col 2 (0-based) country 0 China / 1 Europe / 3 both; 3 prerequisites; 5-12 `SN_CON_*` | READ (client `FUN_0097e890`) |
| **everything a quest does** for 529 quests | the game server's `Script/VIETNAM/Quest.sct`, Lua 5.1 bytecode | READ, section 2 |
| the same for 149 of the 154 compiled quests | `CQNO_<Q>::DeclareQuestContent` in `SR_GameServer.exe` | READ, section 3 |
| texts | `textquest_queststring.txt`, `textquest_otherstring.txt`, `textquest_speech&name.txt` (Media.pk2) | the client resolves the ids itself |

**The server reward table wins.** The retail server builds a quest's reward
from `_RefQuestReward` (`FUN_009287c0`, "Can not find QuestRewardData :
QuestID [%d]", READ), which is the table the client shows; the scripts also
call `LuaSetAchievedItem(n, exp, spexp, gold, ...)` (0x86c2e0: +0x8c4,
+0x8c8, +0x8c0, READ). The two differ in gold, EXP or skill EXP on 8 quests only
(MEASURED by the exporter, which lists them): this private server's
own `QNO_AA_*` quests (script EXP 7200, table 1337 -- a private-server
modification) and QNO_CA_HUNTER_1, whose script has gold and skill EXP the
other way round (table 6000 gold / 2700 skill EXP, script 2700 / 6000).
TrueSRO pays the table row and falls back to the script's values only when a
quest has no row (OURS).

## 2. The Lua quest scripts

`Script/VIETNAM/` holds five Lua 5.1 chunks (`file`: "Lua bytecode, version
5.1"; MEASURED): `define.sct` (constants: `QSC_*`, `QUEST_STATUS_*`,
`MISSION_TYPE_*`, `MONSTER_CLASS_*`, `TALK_RESPONSE_LIST_BASE = 5`, ...),
`QuestList.sct` (`QUEST_LIST()`: 533 `LuaInsertQuest(TYPE_ID, "SN_<Q>.lua",
"<Q>")`), `Quest.sct` (a global function `<Q>()` per quest), `EventList.sct`
and `Event.sct`.

A quest's function is a straight sequence of host-function calls. The host
functions are registered at 0x8706b0..0x870d2a as `mov eax,<fn>; mov
edi,<name>; call` (READ); each body takes its arguments in stack order. The
ones the catalogue reads:

| call | arguments (READ from the body) | meaning |
|---|---|---|
| `LuaSetStartCodition` 0x869f90 | n, n x QSC mask, level (+0x86c), x (+0x820) | the condition flags; the required level (= questdata col 3 on 515 of 531, MEASURED); x is OPEN |
| `LuaSetRaceStartCodition` 0x869ef0 | mask, race byte (+0x870) | a race gate (4 quests) |
| `LuaSetStartMethod` 0x86a1c0 | method, n, n x NPC | the NPCs that offer it |
| `LuaQuestInsertNpc` 0x86c430 | n, n x NPC | the NPCs involved |
| `LuaInsertMissionOrCompleteNpc` 0x86a280 | NPC | the NPC that pays (INFERRED from the name and the dialogues) |
| `LuaInsertDependancyQuests[OneClear]` 0x86a500 | n, n x code | prerequisites (all / one) |
| `LuaSetAchievementLimit` 0x86a180 | byte (+0x825) | times it can be done; 0 when not called (INFERRED: no limit) |
| `LuaSetMissionData` 0x86c0f0 | QUESTID, i, type, text, n, mob, ?, class, **count** (+0x1f48), ? | a kill mission (one mob read) |
| `LuaSetMissionData_EX` 0x86b710 | QUESTID, i, type, text, n, n x mob, m, m x ?, **count**, ?, ? | a kill mission, several mobs |
| `LuaSetCollectionItemMissionData` 0x86bf20 | QUESTID, i, type, text, n, NPC, (dropped), **count** (+0x3678), item (+0x3698), n x (mob, rate float) | gather from monsters; rates 0.5..100, INFERRED percent |
| `LuaSetDeliverMissionData[_EX]` 0x86ab00 / 0x86acb0 | QUESTID, i, type, text, NPC, n x (count, item), n x talk, [n x (count, item) handed over, ...] | a delivery |
| `LuaSetDialLogMissionData` 0x86bb80 | QUESTID, i, type, text, n x talk | a talk |
| `InsertQuestMenuStringList` 0x86c4b0 | NPC, n, n x (key, text id) | the dialogue text per NPC and `BASIC_MENUSTRING_*` key |

`cmd/export-refdata -mode quests` runs the scripts with `internal/quest/luabc`
(a Lua 5.1 bytecode reader and a small interpreter, OURS) against recorders in
place of the host functions, and keeps every call's arguments. On the user's
server files: 533 listed, 529 in questdata (4 are not), every setup ran
(MEASURED). Calls not modelled, with their counts, are printed by the
exporter: `LuaSetDivideType` 125, `LuaSetRealTime` 58, `LuaSetDifferentString`
40, `LuaSetJobTypeStartCondition` 33, and nine rarer ones (OPEN).
`LuaSetAchievedPoint` (30) is the temple's reputation (round 1144, `job_temple.md`).

Note: this server pack is a private server's (`y0gi_Easy_vPLUS`): it carries
custom quests (`QNO_AA_*`, `NPC_QUESTS`, `ITEM_MALL_GLOBAL_CHATTING` rewards)
beside the retail ones (MEASURED).

## 3. The compiled quests

154 quests are classes (`.?AVCQNO_<Q>@@`, MEASURED by RTTI); their vtable slot
55, `DeclareQuestContent`, stores literals into the quest object. The
exporter reads them from the project's decompilation (`-decomp-dir`,
`funcs_*.c`):

| store | meaning |
|---|---|
| `param_1[0xc2] \|= m`, `+0x23`, `+4` | condition flags, level, the second value (as the Lua builder's +0x86c/+0x820 are copied there, 0x929660 READ) |
| `param_1[0xc4] + 8 + 4i` | the quest NPCs |
| `FUN_00401fc0("NPC_...")` x n | the NPCs the quest is brought to, in order (round 1037, below) |
| `FUN_00401fc0("QNO_...")`, `param_1[0x150]` | prerequisites, how many of them are needed |
| `param_1[0x126+i]` | quest NPC i's greeting |
| `param_1[0x130+k]` | the menu text of key k, in the builder's per-NPC block order READ in 0x86c4b0 (and its tail by disassembly, 0x86c820..0x86c978): REQUEST_ACCEPT_QUEST, AT_ACCEPT, AT_DENY, NOT_ACHIEVED, ACHIEVED, NOT_ACHIEVED2, INVENTORY_FULL, CONTENT_STRING, GREETING (0x138: every single-NPC class stores `SN_NPC_*_QS` there), ACHIEVED_NOW, ABORT_BY_LEVELUP, COUNT_LIMIT, TIME_LIMIT_AUTO_ABORT, MIDDLE_ACHIEVED, ACCEPT_AFTER_ONE_CLEAR, NOT_PARTY |
| `FUN_009dd2bc(size)` .. `FUN_009173b0()` | one mission object, its class by size: 0x152 kill (+0x15 n, +0x19 mobs, +0x149 count), 0x25a gather (+0x15 NPC, +0x19 n, +0x1d mobs, +0x14d rate constants, +0x23d count, +0x241 item), 0xa7 dialogue (+0x15 NPC, +0x1e talk), 0x121 delivery (+0x15 NPC, +0x1a count, +0x42 item, +0xc0 talk) -- MEASURED across the Europe chain against the objective texts |

149 of the 154 classes have a DeclareQuestContent in the dump (MEASURED). Round 1035 reads
five more mission classes by their size: 0x26 an item made by using another (+0x15 used, +0x19
count, +0x1d made), 0x71 captured monsters, 0x7e players killed, 0x1e a wait, 0x1d another
quest; a gather whose +0x249 is 0 is one the player is not shown (`Mission.Aux`). The
prerequisites are five lists (READ, `s:0x929660`'s copies): +0x408 finished, +0x420 one of
them finished, +0x430 under way, +0x440 and +0x450 not finished.

**Who offers, who pays (READ, round 1037).** The first quest NPC offers. The last NPC of the
pushed list pays, except where a talk or delivery mission says that it ends the quest where it
is done: byte +0x110 of a delivery, +0x6a of a talk. `QNO_EU_CONS_2` sets it and the merchant
pays; `QNO_CH_POTION_2` does not, and its text sends the player back to the herbalist. The
talks and report texts agree. Before, the first pushed NPC paid and the second offered: 48
quests were offered or paid by the wrong NPC. A setup that names another NPC than its list (`QNO_WC_POTION_4`)
follows the list.

A setup may build several missions in a loop, with a branch for each. Eight quests were read as
their last branch only (`QNO_CH_PRIEST_1` has eight relics to collect, `QNO_CA_THIEF_2` five
people to visit). Of `QNO_RM_OLDWOMAN_4`'s three talks one ends the quest; the other two are
conversation only and not kept (OPEN).

**The berserk rank (READ, round 1037).** The pay function (vtable slot 103) of the last Hwan
quests calls the player's +0x314 with a rank, `s:0x8f89a1` (1) and `s:0x905d51` (2), as
`LuaSetHwanLevel` does for ranks 3 and 4. The exporter reads it from the exe.

## 4. Coverage (the user's data, MEASURED by the exporter's `-quest-report`)

| | quests |
|---|---:|
| in questdata (service 1) | 696 |
| scripted (Lua) | 529 |
| compiled, setup read | 149 of 154 |
| questdata only (tutorials, event guide) | 13 |
| **playable** (every mission modelled, a start NPC) | **679** |
| **reachable** (playable and every prerequisite chain playable) | **671** |
| of those, their monsters stand in the world or in the quest's own world | **671** |

The server offers one playable quest fewer, 678: it holds back `QNO_EU_IVY_3`, whose
monsters nothing in this data places.

The early game: China's Jangan quests (QNO_CH_SMITH_1, CHEF_1, SOLDIER_EA1_1,
POTION_1/2/3/4, SOLDIER_EA2_1, PRIEST_1, SHAMAN_1/2, GENARAL_BO_1/2,
GENARAL_SP_1, SPECIAL_1/2/3, HORSE_1, EUROPE_1/2, SMITH_2, FERRY2_1) are all
reachable. QNO_CH_GENARAL_1 is defined in Quest.sct but not listed in
QuestList.sct, so this server never sets it up (MEASURED; QNO_AA_BAGHDAD
likewise), which blocks GENARAL_2/3. Europe's Constantinople chain
QNO_EU_CONS_1..12 is reachable end to end, and since round 1035 EASTEU_1..18 with it. Every quest at
level 30 or below that is not reachable: QEVENT_GUIDE, QTUTORIAL_CH/EU/EU_2,
QNO_EU_TUTORIAL_1..7, QSP_ALL_POTION_1/3, QNO_CH_GENARAL_1/2/3,
QNO_EU_GENERAL_2/3 (GENERAL_1 has no path to it), QNO_EU_IVY_2/3 (both need QNO_EU_IVY_1, which is not in questdata)
(MEASURED, `-quest-report`). `QTUTORIAL_CH`, `QTUTORIAL_EU`, `QTUTORIAL_EU_2`
and `QNO_EU_TUTORIAL_1..7` have neither a script nor a class (OPEN: the
client-side tutorial).

## 5. Messages

Strings are a u16 length and the bytes (`FUN_004f7a70`). All READ from
`sro_client.exe` unless marked.

| opcode | dir | layout | where |
|---|---|---|---|
| 0x30D5 | S->C | u8 kind (1 add, 2 change, 3 remove, 4 remove), u32 quest, body for 1/2 | `FUN_008812b0`; body `FUN_008b94d0` |
| body | | u8 counter (+8), u8 divide type (+9, the quest's +0x2e, `s:0x871bd0`; round 819), u8 flags; flags&4 u32 time left (minutes at bit 20, hours at bit 15, 0xffffffff none; round 1035); flags&8 u8 status; flags&0x10 u8 n x (u8 index -- the mission's +1, `s:0x91be70` --, u8 open flag, string text, u8 m, m x u32 value); flags&0x40 u8 n x u32 NPC RefObjID | |
| (log) | S->C | u16 n x u32 completed; u8 n x (u32 quest, body); u8 n marks | `ICPlayer::FUN_009d9830`, inside retail's character data; TrueSRO sends it as **0x00B1 (OURS)** after the world entry |
| 0x30D4 | S->C | u8 type, string text; type 4/5: u8 n x string; type 5: string, u32 | `FUN_00889d90` -> `FUN_006fc1c0`: type 1 one CONFIRM line (response 1), 3 YES (2) / NO (3), 4 a numbered list (response 5+i) |
| 0x70D4 | C->S | u8 response | built with 0x30D4 at 0x7026be; the server handler is index 0x0d4 (`GObjPC_HandleTalkMenuSelectMsg_0d4`); TrueSRO accepts both |
| 0x30DA | S->C | u32 quest, u8 seconds | a quest item's use began (`c:0x88d570` -> the delay bar `c:0x7b15a0`, kind 1); round 1035 |
| 0x70DB | C->S | u32 quest | the bar's cancel (`c:0x81ee60` case 1); round 1171 |
| 0x30D6 | S->C | u32 object, u8 flags, u8 mark (1 start, 2 going, 3 end, 4 r), u16, 12 bytes; u32 if flags&2 | `FUN_008811e0`; the u16 and 12 bytes INFERRED region and position |
| 0x30D7 | S->C | u32 object | removes the mark |
| 0x3514 | S->C | u32 quest, u8 n, string text | opens `CNIFQuestReward` |
| 0x7515 | C->S | u32 quest, u8 n x u32 chosen | `FUN_008252d0` |
| 0xB515 | S->C | u8 1, or u8 2 + u8 err (2 `UIIT_STT_QUESTREWARD_ERROR`) | `FUN_00881570` |
| 0x70D9 / 0xB0D9 | | u32 quest / u8 1 + u32, or u8 2 + u8 err (2 not under way -- the client shows nothing --, 4 not allowed, 5 GIVEUP_1 while an NPC talk is open); no reply for a quest with no record | give up (`s:0x571b80`, round 819) |
| 0x30EC | S->C | string key | a quest notice (`CGObjPC::SendQuestEventMessage` `s:0x4ed4a0`; client `FUN_00884a30`: the quest info notice, and `snd_quest_end` for `SN_TALK_COMMON_END`); round 819 |
| 0xB04B | S->C | u8 1, or u8 2 + u16 | EndInteraction (`s:0x5107c0`); the client's `0x886ac0` closes the NPC talk, store and storage windows (`0x79e350`, ShowWindow(0)) before it reads the result |
| 0x70D8 / 0xB0D8 | | u32 quest / u8 1 + u32, or u8 2 + u16 | the quest window's reward button on a status-2 quest |

The talk flow (round 819, READ: CBasicQuest's conversation `s:0x920110`). Every quest page is a
type-4 list whose lines are the quest's table at +0x500 (`SN_TALK_COMMON_OK`, `_ACCEPT`, `_DENY`,
`_PREVIOUS`, `_NEXT`, `_REWARD`, its constructor `s:0x91e35d..`), shown by ShowMenu (CGObjPC vslot
0x150, `s:0x4ec930`); the client resolves them from TextQuest_QuestString.txt ("OK", "Accept",
"Refuse").

1. `0x7046 {npc, 2}` -> `0xB046` ok -> 0x30D4 type 4: the NPC's greeting
   (`BASIC_MENUSTRING_GREETING`, e.g. `SN_NPC_CH_SMITH_QS`) and one line per
   quest (`SN_<Q>`): the ones under way here first, then the offers.
2. An offer (status NODATA): `NOT_PARTY` [OK] for a party-only quest (divide type 1) out of a
   party sharing EXP and items (`s:0x9261d0`); `COUNT_LIMIT` [OK] for a `LuaSetRealTime` quest
   (mask 0x100000) cleared as many times as its limit; else `REQUEST_ACCEPT_QUEST` -- or
   `ACCEPT_AFTER_ONE_CLEAR` for a `LuaSetDifferentString` quest cleared before -- with [Accept,
   Refuse]. ShowMenu swaps Accept for `SN_TALK_COMMON_MAXQUEST` at 33 or more quests
   (GetRecvQuestCount `s:0x5714b0`: ids under 10001, status not 4/5/6); nothing else reads the
   count, so that line still accepts. Accept (response 5) -> 0x30D5 add, the delivery items, then
   `AT_ACCEPT` [OK]; Refuse (6) -> `AT_DENY` [OK].
3. A quest under way here -> its deliveries and dialogues at this NPC settle
   (the mission's own talk line, [OK]); done and this its complete NPC -> 0x3514
   with `ACHIEVED`, unless the reward does not fit (the quest's slot 0x108,
   `s:0x925130`): `INVENTORY_FULL` [OK]; otherwise `MIDDLE_ACHIEVED` (done, paid
   elsewhere) or `NOT_ACHIEVED`, each [OK].
4. **OK ends the talk**: TerminateMenu (CGObjPC vslot 0x154 `s:0x4ecb60`, a thunk to
   EndInteraction `s:0x5107c0`) sends 0xB04B {1} and the client closes the window. After an
   accepted quest, the OK first sends the quest's `MIDDLE_ACHIEVED` text as a 0x30EC notice
   (the response branch for a quest under way at conversation state 2).
5. 0x3514 hides the NPC talk window first (`c:0x884ca0`, ShowWindow(0): the talk stays open on
   the server). 0x7515 -> the reward (gold, EXP and skill EXP with a level-up, SP, items),
   the gathered quest items taken back, 0x30D5 kind 4, 0xB04B {1}, the `SN_TALK_COMMON_END`
   notice (the quest's +0x48c, set by its constructor and never cleared), 0xB515 {1}.
   `s:0x51b370` ends the interaction on every path, a refusal too (0xB04B, then 0xB515 {2, 2}).
   A quest with a pick number refuses {2, 2} unless 0x7515 names exactly that many items; the room
   asked for is the pick number then, not the length of the list (`s:0x925130`).

The client's quest line click sets CIF_NPCTalk's +0x7f0 (`c:0x7026b1..0x702766`), and the next
page clears it (`FUN_006fc1c0`): one answer at a time.

Which NPC selects show "Talk" (id 2) is per player (0x4c9310's filter,
`npcspawn/questtalk.go`): with the catalogue loaded, an NPC offers it exactly
when it has quest business with the character.

## 6. What TrueSRO decides (OURS)

- **Kill credit goes to the killer** (`announceKill`); whether party members
  share it is OPEN. READ (round 819): a quest's kill event runs only past its party check
  (`s:0x9210a0` calls slot 0x168 before any kill or gather mission), so a party-only quest's
  kills count only in a party sharing EXP and items, and a divide-4 quest's never. The one such
  quest, QNO_RM_MEETROC_6, counts here for the whole party (OURS, round 1033: [roc.md](roc.md)).
- **Gather drops** go straight into the bag at the mission's rate; a full bag
  neither drops nor counts. The drop is given first, and the mission is stepped
  against the log as it is then (`quest.KillCredits` / `quest.Credit`, round 785
  review). A drop whose quest was given up or finished meanwhile is taken back.
- **Saving**: a character's quest writes are serialised, and each writes the
  state as it is at its turn. The reward is paid only after the paid state is
  saved; a failed save refuses with {2, 2} and the quest stays unpaid.
- **The talk** is bound to its character and to the NPC's reach (the select's
  300, `npcTarget`). It ends on 0x704B, except at the reward window, which
  TrueSRO's client keeps open. It also ends on a teleport and on a character's
  entry. Retail (READ, round 785 review): 0x70D4 (0x516670) and 0x7515
  (0x51b370) test no distance themselves. They need the PC's selection of the
  NPC (`FUN_005165f0`), which breaks beyond 320 on a cell change (0x433270).
  0x7515 also needs talk mode 5 and always ends the interaction. 0x70D8
  (0x516780) involves no NPC.
- **Deliveries**: the items a delivery names are handed over at acceptance and
  taken at the target NPC (the script's two item lists are not told apart).
- **Dialogues** complete at the quest's complete NPC.
- **Reward items** (round 1156): all of a quest's reward items, or the items
  the player picked when the row has a pick number (17 rows, one item each; 11 of them belong to a quest in service).
  An item not in the list, named twice, or of the other race where the row
  filters by race is refused too (OURS: the client only ever shows the right
  ones). The gender filter is not built: no row uses it.
- **Marks**: an NPC with a quest to hand in carries 3 (end), else one with an
  offer 1 (start), else one with a quest under way 2 (going); sent at entry and
  after every change.
- **0x30D5 counter (+8)**: achievement count in the low nibble, the limit in
  the high one (the window draws them "%s (%d/%d)"); +9 is the divide type (round 819). The
  client draws `qst_colorbar_green/red/lightgreen` for 1/2/3 into the texture of the row's control 19
  (`c:0x6e5c5d`), the content-view button. The same function then sets that texture again to the button's
  own art, on every branch (`c:0x6e5760`), so the bar is never seen and TrueSRO draws none.
- **0x70D8** opens the reward window only for a quest that names no complete
  NPC; otherwise {2, 1}.
- **Repeatable quests** (limit 0) can be taken again after being paid.
- **Abandoning** forgets an unfinished first run, keeps the count of an earlier
  completion, and takes the quest's items back.

## 7. OPEN

- The second level value (`LuaSetStartCodition`'s last argument, +0x820).
- Which offers the first talk menu lists (a `LuaSetRealTime` quest at its limit says
  `COUNT_LIMIT` when picked; TrueSRO's list leaves quests at their limit out, as before).
- The start branch's other COUNT_LIMIT test (the condition block's +0xc and +0x10).
- Party credit.
- `QNO_EU_EASTEU_21` and `QNO_EU_IVY_3`: instance quests no character can reach in this data.
- What a delivery hands over in return (+0x6a.. of its class) is not given.
- The 13 questdata-only quests and 5 compiled classes absent from the dump.
- QNO_KT_HORSE_1's other two keepers.
- How the original writes the time left (here `hh:mm`).
- The talk answer's wire opcode (0x30D4 built, 0x70D4 handled: both accepted).
- The default quests a new character is given (round 692) are still recorded,
  not opened: none of them (`QTUTORIAL_*`, `QEVENT_GUIDE`) has a setup.

## 7a. Quests with behaviours of their own (round 1035)

Some quests override more than DeclareQuestContent: their own handlers use items, call
monsters and count time. `quest.ruleSpecs` names those quests and what each does; the exporter
reads each one's places, distances and chances from the operator's SR_GameServer.exe at the
instructions that hold them, and writes `quest_rules.csv`. No such number is in this repo. A
quest whose instructions are not found is not offered (the exporter lists it).

| kind | what happens (READ) |
|---|---|
| place | the item used within a radius of a place starts a bar of so many seconds; it runs on while the player moves; at its end `rand() % 101 < chance` makes the item, else a notice. Some quests visit their places in turn |
| roll | the item used anywhere: the same roll at once, with a second item on a miss |
| convert | each counted kill turns one item into another |
| target, trap | the item used on a living monster of the quest within its radius: the chance is the quest's, less 3 for each level the monster has over the player; the monster goes and an item comes |
| catch | the same, and the captive follows the player as a pet (kind 6, never saved) |
| summon | the item used at its place calls the quest's monster |
| wait | the quest is done after its minutes, or by its other mission |
| unique | a unique's death turns the item of everyone in its region |
| exchange | kills drop an item by chance and level gap; the NPC trades them in by tiers (round 1095) |
| relay | an item is carried from NPC to NPC, each with its own page |
| spoil | an item that is lost after its time |
| talk, drinks, keep | the quest is a conversation, a drinking game, or an item to keep |

A captive or a filled trap lasts its minutes (notices at ten and five), and is lost when the
player or the pet dies. The quest's NPC gives new tools when none is left, for some once a day.
A quest with a time limit counts down while its player is in the world, and is dropped at 0.
Job quests ask for the job's suit; day and night quests for the hour.

OURS: a use names the selected monster in the request (option 0xC8), as the client keeps the
selection here; a called monster stays 300 s; a drinking game lost gives the drinks back; the
quest item bar has no cancel button; the time left is saved once a minute.

## 7c. The collection book (round 1095)

A talisman (item types 3/3/12/5) used from the bag is filed under its theme and slot and spent
(READ s:0x4a0780, 0x69e790); one filed already answers 0x1818. A theme with as many filed as it
has slots is accomplished (READ s:0x69ec50), and mission type 13 asks for that alone. The client
learns its book at world entry (OURS 0x00E1, the character data's own section: `{u32 count, count x
{u32 theme id, u32 word, u32 bits}}`, READ s:0x69e530) and files a talisman itself from the use's
answer (READ c:0x87b4da). Table `character_collection_book`; `collection_book.csv` from
collectionbook_theme.txt and collectionbook_item.txt.

## 7b. Quests in their own worlds (round 1037)

Thirteen quests are fought in a world opened for one player, or for one party. `quest/world.go`
names them and their scripts; the exporter reads the places and the world's life from the
operator's SR_GameServer.exe. `gameworld/questworld.go` runs the script, `session/questworld.go`
puts it in the world.

| shape | quests | what happens (READ) |
|---|---|---|
| test | CH/EU_HWAN_1_1 and 2_1 | One boss, and a soldier each 30 s (2_1: 600 s after the last one died). Kill the boss to pass |
| ghost | CH/EU_HWAN_1_5 and 2_5 | A scene, then one ghost. It must be killed by a player in berserk; the quest's text says so |
| boss | RM_OLDWOMAN_6, CA_GORIA_7, TQ_STONEBOARD_4, TQ_ORNAMENT_4, TQ_GENERALORDER_4 | A party's. One to four bosses in turn, the first 30 s after the entry and each next one 10 s after a death. Each speaks before the fight, when it dies and when it has won |

- **Entry.** From the NPC's page of the quest under way, or by using the quest's item at its
  place. A trade transport or a job suit refuses it. The party's leader enters, and every member
  who has the quest under way gets the question: 0x3080 kind 7, 22 bytes, `c:0x889cc0`; the
  answer is 01 01 or 01 00. A late or refused answer shows `UIIT_MSG_QUEST_INS_CONDITION`.
- **Life.** The world closes after its time: 12 minutes for the short tests, 15 for 2_1, 21 to
  32 for the bosses. The player is told at ten and five minutes. A player who dies fails and
  leaves (`UIIT_MSG_QUEST_INS_DEATH`).
- **End.** A win gives the quest's item and opens a gate out, or closes the world after a while.
- **A boss's words** are chat type 0x0d with the sender `SN_<monster>` and a text's key; the
  client resolves both (chat.md).
- **The first distance.** GENERALORDER_4's first guardian comes 190 to 200 from the player, the
  others 90 to 100 (`s:0x8d3127`).
- **Called monsters.** CH/EU_HWAN_1_3_1 (a bell calls the ghost of a tombstone) and
  EU_ADVENTURER_1 (moss calls a crab) are `summon` quests of 7a.

MEASURED on a private server: all sixteen played by bots from the offer to the pay.

OURS: where the navigation mesh knows a wall, a boss is placed on this side of it. In a dungeon
there is no mesh, so it comes on ground a player has walked, as near the read distance as there
is. The question stays 30 s. A player may walk while a boss speaks. The ghost of the bell and
the crab stay 300 s. INFERRED: OLDWOMAN_6's once a day counts at the entry.

### The white viper's story (round 1038)

QNO_TQ_BAEKRYOUNG_10 and 13 to 17 are six more (`quest/world.go`, `tombStory`). READ unless marked.

| quest | shape | what happens |
|---|---|---|
| 10 | scene | From Leebaek into the tomb: 39 s with ShinMoo, then back. Leebaek hears of it, two pages, and pays |
| 13 | scene | From Leebaek, who takes the letter: 30 s. Paid there; 14 starts by itself and its world opens at once |
| 14 | escort | A scene of 81 s, then out of the tomb with ShinMoo. He speaks at any of four places and the quest is paid there |
| 15 | scene | From Leebaek: 202 s. Paid there; 16 starts by itself in its world |
| 16 | escort | To ShinMoo with WalYoung, then a scene of 200 s. The way out leads before the tomb; WalYoung pays |
| 17 | boss | A party's, from WalYoung: ShinMoo, the black and the white viper, each in a world of its own |

- **An escort** lasts 30 minutes, told at ten and five left. Two attackers come near the player 60 s after
  the begin and every 60 s after that. Only the player has to arrive (`s:0x8e6e00`, `s:0x8ea610`): the
  companion's death changes nothing. It walks behind its player.
- **Lost.** When the time is up, or the quest is given up, 14 also takes back 13 and 16 takes back 15: the
  story is played again from there. With 14 or 16 under way and no world, Leebaek or WalYoung offers that.
- **From world to world.** 60 s after ShinMoo and after the black viper fell, the leader goes on and each
  fellow is asked again. The fights last 20, 20 and 30 minutes. After the white viper a gate opens.

MEASURED on a private server: all six played by bots from the offer to the pay, 17 by a party of two.

OURS: a world stands for 30 s after its players went on, so that a fellow can still answer. With no mesh and
no walked ground yet, an attacker comes where the player stands. ShinMoo fights what
strikes his player (round 1139, READ: WORLD_ISSUES); WalYoung does not.

## 8. The quest detail's text: CIFPML (round 845)

The content-view button (row control 19 -> `0x6e5290` -> `UI_QUEST::FUN_006e4c00`) opens
CIFQuestReward on `resinfo\ifquestreward.txt`; its contents `GDR_QUESTREWARD_CONTENTS` (id 18,
30,74,290,247, FontColor 255,0,0,0) is a CIFPML showing `SN_PAYCON_<Q>`. All READ unless marked.

| piece | reading | where |
|---|---|---|
| tags | matched whole: `sml2` 2, `br` 3, `p` 4, `center` 5, `left` 6, `right` 7, `font` 8, `strong` 9, `table` 10, `tr` 11, `td` 12, `img` 13, `layer` 14; `/` closes | `0x9b2160`, `0x9b5600` |
| `<font>` attributes | `index` 0xd, `color` 0xe, `style` 0xf (`shadow|bold|blur|outline|underline`: 1, 2, 4, 8, 16), `bgcolor` 4 | `0x9b23e0`, `0x9b3090` |
| a value | starts after the first `"` past the name | `0x9b2e40..0x9b2fb0` |
| a colour | four numbers A,R,G,B, `((a<<8|r)<<8|g)<<8|b`; a number is digits after blanks, or 0 when a non-digit follows (`0xb9cc80`), then the scan passes the next `,` | `0x9b1e40` |
| the start state | {font `+0x94`, bg `+0x9c`, colour `+0xa0`, style `+0xf0`} of the control; `+0xa0` is the record's FontColor (the loader's `+0x90` -> `0x8b2b70` on the window's +0x90 block) | `0x64b2c0`, `0x82c7c1`, `0x8b56c5` |
| `<font>` / `<strong>` | push the state with the attributes / with style 2 | `0x9b0d0a..0x9b0f74` |
| a run | a text item: the state's font (`0xba5460`), colour (`0x8b2ba0`), style (`0x8b4400`), line gap 0 (`0x8b2c80`), wrap width = width - x (`0x8b2c60`) | `0x9af330` |
| the wrap | advances summed; the first glyph past the width (never the run's first) breaks after the last space, or before it | `0x8b3ef0` |
| a line | height = tallest run's tmHeight (`0x8b3040`: the TEXTMETRIC `0xbaa110` keeps per glyph mode); the next line at y + height + margin; the margin 5 | `0x9af0f0`, `0x9b0c6d`, `0x64b2c0` |
| the draw | each glyph cell from the item's top, colour `& 0xffffff | alpha << 24` (the markup's alpha dropped); style 1 a black shadow at (+1, +1); style 2 the weight-600 face | `0x8b48b0`, `0x8b2290` |
| the scroll | range 0..content - height, step 1 px, length height - 48; wheel: step x delta / 20 (6 px a notch) | `0x649c30`, `0x65a390`, vslot_036 `0x649cb0` |
| CIFQuestReward | +0x384 the PML, +0x380 the title (text flag 2 in all states: bold), +0x37c the button, +0x388 the scroll with `gd_scroll_up/down/button` and the track `qst_scroll_line`; the PML's quote unescape on (+0x374) | `0x6e4f40` |

MEASURED (textquest_otherstring): 997 `<sml2>` strings, tags `br` 18415, `font` 6035, `strong` 6013;
colours `255,226,74,0` 5016 (+16 doubled-quote), `255,44,15,1` 993 (+4), `255,255,0,0` 7. A quest's
detail: orange bold headers (226, 74, 0), the plain lines in the record's black, the scenario
paragraph in (44, 15, 1). TrueSRO: `PmlText` (client/scripts/ui/pml_text.gd), QuestHud.

## 9. The quest list's world-map button (round 845)

All READ unless marked; `QuestMapGuide` and `HudWorldmap.show_quest` carry the details.

- **The message map** (`0xeb98d0`, filled by `0xd6d6e0`): control 18 -> `0x6e51e0`, 19 ->
  `0x6e5290` (the detail), 8 -> `0x6e55d0` (the check box).
- **`0x6e51e0`**: the world map window (CGInterface 0x1c, `0x799920`) tests the quest
  (`0x612e60`); no place: the quest tracked (`DAT_00eeae70`), nothing else; a place: the window shown
  (open: vslot 0x50 `0x46cd60` -> `0xb90c00`, INFERRED to the front; closed: `0x79abe0`, M's toggle),
  `0x6256e0(id)`, the quest tracked.
- **`0x612e60`**: the player's record (`0x9d4c60` -> `0x8b9290`); status 8 (ACHIEVED_KILL_MONSTER):
  the 0x30D5 NPC list (+0x24..+0x28) not empty; else a QUEST row of the code name
  (GlobalDataManager +0x80c, `0x9418d0`). No place: `0x7781b0(0, UIIT_MSG_MAP_ERR)` -- "Does not have
  any information about that quest.", type 0, 0xffdbc99b.
- **The guide table**: `worldmapguidedata.txt` through Client_LoadRefDataFile case 0x59; rows whose
  first column is 0 are skipped (INFERRED the column); QUEST rows (`0x970110`): kind (+0xf0), area
  (+0xf4), region x, y, pos x, y (+0xf8..+0x104; the x, y columns skipped), the last column split at
  `,` (+0x108); `worldmapguidedata_region.txt` (case 0x5d) appends each `<A>x<B>` to the monster's
  tiles.
- **`0x6256e0`**: auto-move off with the stale flag; `0x61a620` clears the marks; status 8: each NPC's
  npcpos spot -- a local map holding it shown and scrolled there, else `0x622f00("field", x, y,
  x / 10, z / 10)`; else each QUEST row: kind 0 -> for each monster `0x624f40(m, 1, 0x80e9c624)`
  (icon `wmap_monster_icon.ddj` + name, `0x622f00`, the mask tiles painted: the monster's colours not
  yet painted -> 0x80e9c624, other non-empty texels -> 0x00ffffff, then the colours join +0x229b0);
  kind 1 -> for each key `0x619ae0(wmap_quest_icon.ddj, ...)` and `0x622f00`.
- **`0x622f00(area, x, y, px, py)`**: the area's map id (`0x93b070`); 0: world map, point
  ((x - left) * 32 + px, (top - y) * 32 + py); > 2000: that floor, point (px, py); then the scroll
  moves the point to (304, 176), small size (104, 104) (`0x61c5a0`, clamped), the marker redone.
- **`0x619ae0`**: a 32x32 sign, its top-left at the point; drawn by `0x61e890` after the place signs,
  only on its map. The mask pictures (`0x61b0b0`) draw over the map's tile quads (`0x61e700`), before
  the place signs.

- **When the marks go (round 850).** `0x61a620` (the clear; it does nothing while `+0x229ad` is 0) has
  five callers: `0x6256e0` (the next quest's map), `0x622dd0(1)` (the teleport selection),
  `0x624f40(m, 0, ..)` (a monster picked in the guide list: `0x628f10` -> `0x628d30`, which also
  unchecks box 31), `0x6255c0` (box 31, the level box: message map entry `0xeb5600`, set by the init
  at `0xd6a130`) and the destructor `0x621ed0`. `+0x229ad` is set only by `0x6256e0`, `0x624f40(.., 1,
  ..)` and `0x6255c0` (box checked), and cleared by the constructor `0x620c80` and `0x61a620`.
  ShowWindow (`vslot_023` `0x624550`) never clears them, on either side: the close button
  (`vslot_043` = CNIFWnd `0x46d7c0` -> ShowWindow(0)), M (`0x780610` case 0x4d -> `0x79abe0` ->
  `0x46d740`), Escape (`0x79d620`) and the quest list's own reopen (`0x6e51e0`) all keep them; so does
  the quest's completion or abandon (`0x778d10` drops only `DAT_00eeae70`).
- **What a normal open shows.** ShowWindow(1) re-reads the player's map only when the shown map is
  not the player's (`+0x798` = 0) and then switches only with auto-move on (`0x623060`), centring
  only with auto-move on. `0x6256e0` turns auto-move off with the stale flag (`+0x229ac` = 1,
  `+0x7b1` = 0), so M straight after the quest's map shows the same map, scroll and marks. The
  world's ground click turns it back on: `0x793570`'s no-object branch, after the walk `0x78f8d0`
  (`0x793a7d`), at `0x793a84..0x793ad8`: outside the selection (`+0x9990` = 0), stale set and
  auto-move off -> `+0x229ac` = 0, `+0x7b1` = 1 (written directly; button 20 is not redrawn). That
  is the only such write besides the world set-up `0x786f30` (`0x616b80(1)`). From then the render
  (`vslot_013`, `0x6243f8..0x62452a`) and ShowWindow(1) put the player's own map up, centred on the
  player. The marks draw only in mode 0 (the world map) and 2 (a floor), `+0x97d0` tested in
  `0x61e700` and `0x61e890`: in a town (a local map) none show; in the field (the world map is the
  player's map) they still draw where they are.
- **The tracked quest.** `DAT_00eeae70` (set by `0x6e51e0` and the list, cleared by `0x778d10`) is
  drawn on the world map by `0x61bac0` (each NPC of the quest's 0x30D5 list at its npcpos spot, the
  window's sign texture `+0x7f4`, every mode) and on the minimap by `CIFMinimap::vslot_013`
  (round 785) and on the world map (round 1108).

MEASURED (the box's Media.pk2): 128 QUEST rows in service, 127 code names; 120 kind 0 on `field`,
7 kind 0 on `dunhuang1`, 1 kind 1 (QNO_CH_HWAN_1_3_1). Of the early Jangan quests, SMITH_1 has no row
(the error line), POTION_1 / CHEF_1 / SOLDIER_EA1_1 and the others name their monsters.

The reward window (round 1156, `quest_reward_window.gd`) is CNIFQuestReward on `res_ui\quest_re.2dt`
(`c:0x6011f0`), at the talk window's place: the quest's text, the values (`c:0x605250`, `c:0x604db0`), the
items (`c:0x6071d0`, `c:0x606a50`) and the button. A part with nothing to show is left out. A click marks
an item (`c:0x607350`; one too many is refused with a message), the button asks for the missing pick
(`c:0x602050`, `c:0x605d30`), and a pick is confirmed in `res_ui\corfim.2dt` (`c:0x601e40`, `c:0x601ad0`).
OURS: the window closes on the server's answer, and the confirm window is centred in it.

OPEN (sections 8 and 9): the hover box of the world map's quest signs (a Godot tooltip here); whether
the texture loader shares one mask between two monsters; PML tables and images.
