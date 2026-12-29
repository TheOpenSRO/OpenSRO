# Jobs, trade routes and the flea market

The trader/hunter/thief system, its job guilds, the specialty goods they move,
and the player flea market. Implemented in `server/internal/jobs`.

49 codes match, across 22 server functions.

## Level 20 to take a job

Two unrelated functions enforce it, both through vtable slot 73 (`+0x124`, the
level getter) with the same comparison:

	FUN_005120f0 (join a job guild):      if (level < 0x14) -> 0x4819  JOBGUILD_JOIN_ERR_LEVEL
	GObjPC::SellItemAtSpecialtyShop:      if (level < 0x14) -> 0x184e  SPECIALTY_ERR_NOTTRADE

so **20** is the floor both for taking a job and for trading the goods a job
exists to move. Two independent readings of the same number.

## Three job kinds

The join handler reads one byte and accepts exactly three values:

	kind = ReadUInt8();
	if (kind == 1)      x = 0x14;
	else if (kind == 2) x = 0x15;
	else if (kind == 3) x = 0x16;
	else return 0x4828;

**Which kind is trader, hunter or thief -- READ (round 273).** The engine labels
them itself, twice and independently: `FUN_00466e70` switches on `GetJobType()`
(vtable slot 71) and `GObjPC::FUN_0060da10` on the job record's byte at `+0x1c`,
and both spell **1 "Trader", 2 "Robber", 3 "Hunter"** (0 "no job"; the second
prints "UNKNOWN" otherwise). `server/internal/jobs` now names them
`KindTrader`, `KindThief`, `KindHunter` (the old A/B/C remain as aliases) and
`Kind.Name()` returns the engine's words.

**(round 709) "0 no job" does not hold for slot 71.** Slot 71 (`GetJobState`, `chardata+0xf`,
`0x4ddc80`) runs **1..4, with 4 = not in job mode**, and 0 is not a valid value. The character
initializer writes 4 (`0x4de3eb`), the worn job suit in equipment slot 8 sets 1/2/3
(`0x4e124e`-`0x4e12cc`), `Party_UserMatches` (`0x5bf240`) asserts on anything outside 1..4, and
the ShardManager's tables (`sm:0x44ed20`, `0x44f7f0`) and the client (`0x9db8b0` returns 4 with no
job item) agree. The party, guild and teleport code all test `!= 4`. The job record's own byte
(`+0x1c`) is a different field and may still use 0. See `docs/protocol/party_protocol.md`,
"Job rules".

**A coincidence worth naming before it causes a bug:** kind 1 maps to `0x14`,
which is 20, and the minimum level is also 20. They are different things — an
identifier and a level — and they are equal by accident. The package has a test
whose only job is to say so.

## The flea market holds eight

`FUN_004734e0` refuses with `0x3c18` `FLEAMARKET_ERR_MARKET_FULL` when the entry
vector is that long:

	iVar2 = *(int *)(this + 0x198) - (int)begin;
	if (begin != NULL && iVar2 >> 2 == 8) -> 0x3c18

`>> 2` over a pointer difference counts 4-byte elements, so the vector holds
**eight** entries.

Its other refusals name the failure modes a hosted market has:
`FLEAMARKET_ERR_HOST_LEFT` (`0x3c15`), `FLEAMARKET_ERR_CLOSED_BY_HOST`
(`0x3c17`), `FLEAMARKET_ERR_INVALID_HOST_STATE`, `_IM_BUSY`,
`_CANT_OPEN_MARKET_IN_RIDESTATE`, `_INVENTORY_FULL`, `_NOT_ENOUGH_GOLD`.

The host-state check enumerates the states a host may be in:

	if (state != 5 && state != 4 && state != 6) -> INVALID_HOST_STATE

## Job items

`CGItemEquip::vslot_301` and `vslot_302` gate wearing a job suit. The refusals
enumerate the conditions:

| refusal | condition |
|---|---|
| `JOBITEM_WEAR_ERR_RIDE` | mounted |
| `JOBITEM_WEAR_ERR_PARTY` | in a party — tested twice, on `char[0x85e]` and on `char[0x734]` |
| `JOBITEM_WEAR_ERR_NOPOSITION` | no job position |
| `JOBITEM_WEAR_ERR_NOJOB` | no job |
| `JOBITEM_WEAR_ERR_NOALIAS` | no job alias set |
| `JOBITEM_WEAR_ERR_WEARLIMIT` | a wear limit |
| `STRGERR_CANT_DETACH_JOBITEM_IN_BATTLESTATE` | in combat |

**A job suit and a party are mutually exclusive**, which is the rule most likely
to surprise a reimplementation — and it is why `party.go`'s own match path
refuses with `JOBITEM_WEAR_ERR_PARTYMATCH`. The two systems check each other.

**None of the wear limits' numbers is recovered**; every branch above tests a
flag or a pointer rather than comparing a literal.

## Specialty goods

`GObjPC::SellItemAtSpecialtyShop` (736 bytes) and `GObjPC::FUN_00617f70`:

| refusal | meaning |
|---|---|
| `STRGERR_ONLY_TRADER_CAN_BUY_SPECIALTY` | only a job character may buy |
| `SPECIALTY_ERR_NOTSELL` / `_NOTTRADE` | the goods or the character cannot trade |
| `SPECIALTY_ERR_TRADESHOP` | wrong shop |
| `SPECIALTY_ERR_QUEST_NOTCOMPLETE` | a prerequisite quest |
| `STRGERR_CANT_DEAL_SPECIALTY_SINCE_TOO_FAR_FROM…` | a distance limit |
| `STRGERR_DONT_HAVE_ANY_TRADECART_TO_PICK_SPECIALTY` | goods need a cart |

~~**The distance limit's value is not recovered**~~ — **recovered in round 801**:
the helper compares the PC-to-transport distance with the double **1000.0** at
`s:0xb45c68` (see "Specialty trade" below).

The cart requirement ties this system to `docs/protocol/pets.md`:
`CGObjCOS_Cart` is one of the six COS classes, and
`STRGERR_YOU_CANT_ACTIVATE_CART` is in the COS summon path. A trade run needs a
summoned cart, and the two systems meet there.

## The database surface

	_InsertCharTrijobSafeTradeData   3      _OpenMarket_Insert     17
	_DeleteCharTrijobSafeTradeData   1      _OpenMarket_Purchase    9
	                                        _OpenMarket_Cancle      6
	                                        _OpenMarket_Update      5
	                                        _OpenMarket_Receipt     3

`_OpenMarket_Cancle` is the engine's typo and is quoted as spelled.
`CInstanceCharTrijob` is the class; `trs_sm_partyjob` is a stored-procedure
wrapper in the same family.

## Not recovered

- ~~Which of the three kinds is which job.~~ **Recovered in round 273** and
  used again in round 295: **1 Trader, 2 Robber, 3 Hunter**, from two
  independent labellers (`JobTypeName` on `GetJobType()`, and
  `GObjPC::JobRecordKindName` on the job record's `+0x1c`). This bullet was
  stale; see "Three job kinds" above.
- ~~Every numeric limit except the level and the market's eight slots: the
  distance, the wear limits and the trade-route reward rates are all behind
  helpers.~~ **Rounds 799-801 read them**: the distance (1000.0), the wear
  limit (the suit's ReqLevel2 against the job level), the fees, the job exp
  and contribution rates, the quotation formula and the trade scale. See the
  sections from "The job guild (round 799)" on.
- ~~The `_REFTREATITEMOFSHOP`, `_REFPRICEPOLICYOFITEM` and specialty-related
  reference tables, which are in the catalogue and unread.~~ Round 801:
  `_ItemQuotation` is the sale price's table; `_RefTreatItemOfShop` (one
  all-zero DB row, an empty client file) and `_RefPricePolicyOfItem` play no
  part in a sale (READ: the sale path never reads them); the buy price is the
  store's package price (INFERRED refpricepolicy's gold cost, equal to the
  item's Price on every good of the shipped data, MEASURED).

## The job experience curve is leveldata's columns 6, 7 and 8 (round 295)

A `TrijobMgr` function (`0x0060dd90`) indexes the per-level table by the **job
level** (the job record's byte at `+0x1d`, minus one) and selects a column by
the **job kind** at `+0x1c` -- the same byte `GObjPC::JobRecordKindName` reads:

	kind 1 (Trader) -> the level row's +0x20   = leveldata column 6
	kind 2 (Robber) -> +0x24                   = column 7
	kind 3 (Hunter) -> +0x28                   = column 8
	anything else   -> Assert_BreakIfDebugger()

The column offsets follow the level record's packing, which four independent
readers pin (`docs/LEVELING.md`). So each job kind has its own per-level column
in the same `leveldata.txt` the character curve comes from, and the function
that reads it is the one maintaining the job record's running total at `+0x20`.

OpenSRO models job kinds but not job levels, so this is recorded rather than
wired.

## The reward statement is issued for two kinds only (round 297)

`ExecAddTrijobReward` builds `EXEC _AddTrijobReward %d, %d`, and its first
argument is **not** the job kind. It is a remap of the job record's kind byte
at `+0x1c`:

	kind 1 (Trader) -> 3
	kind 2 (Robber) -> 2
	anything else   -> Assert_BreakIfDebugger(); return 0

That last branch is the same one a formatting failure lands on, so a kind
outside {1, 2} reaching this function is treated as a programming error. **The
statement is therefore only ever issued for Trader and Robber, never for
Hunter (3).** Why Trader maps to 3 rather than 1 is not read -- the procedure's
first parameter is evidently its own code space, not the kind enum.

The second argument is the async-query object's `+0`.

`ExecDeleteOldTrijobData` issues `EXEC _DeleteOldTrijobData %d` with its one
argument taken from the object's `+0x18`, **not a literal** -- so whatever age
threshold it deletes by is data, and there is no constant here to recover.

## The three job guilds have three interaction ids (round 453)

The kind→value mapping recorded above (`1→0x14`, `2→0x15`, `3→0x16`) was filed
as a bare mapping with the note that kind 1's `0x14` equalling the level floor
of 20 is a coincidence. **What the mapped value IS is now read: it is an NPC
interaction id**, the same vocabulary `docs/protocol/character_state.md`
records. In `CInstanceCharTrijob::HandleJoinJobGuild` the mapped byte goes
straight into the gate:

	if (kind == 1) id = 0x14; else if (kind == 2) id = 0x15;
	else if (kind == 3) id = 0x16; else -> 0x4828
	if (CGObjChar::HasAvailableInteraction(npc, id) == 0) -> 0x480f

so joining a job guild requires standing at an NPC that offers **that job's**
interaction. With the kinds already named from the engine's own two spellings:

| interaction id | job guild |
|---:|---|
| **0x14** (20) | Trader |
| **0x15** (21) | Thief (the engine's word is "Robber") |
| **0x16** (22) | Hunter |

**Three independent readers agree**, which is why this is stated rather than
suggested:

1. `CInstanceCharTrijob::HandleJoinJobGuild` — the kind byte the client sends.
2. `JobGuild_HandleWithdraw` — the same `1/2/3 → 0x14/0x15/0x16` mapping, the
   same `0x4828` for anything else, the same gate.
3. `GObjPC_HandleAliasMsg_0e3` — **the player's OWN job type**, read with
   `GObjPC::FUN_0060e040`, mapped to the same three ids at three separate sites
   that all jump to one shared gate.

The third is the strongest: it does not trust a client byte at all, it reads the
job the character already holds and demands the matching guild NPC.

**`0x480f` now has a meaning.** `error_codes.md` listed it only as "pushed by
`JobGuild_HandleWithdraw`", with no sense attached — it is the refusal for
**"this NPC is not your job's guild"**, and all three handlers raise it from the
same failed `HasAvailableInteraction`.

**The id space is organised.** These three sit directly below the siege block
(`0x17`–`0x1b`, `docs/protocol/siege.md`), so ids 0x14 through 0x1b are one
contiguous run of NPC roles: three job guilds, then five fortress roles.

**Nothing to wire on the server.** `server/internal/jobs` has no NPC interaction
model — the ids matter when job guild NPCs are built, not before.

## The client's join line at the job-guild NPCs (round 526)

The same three ids decide the job-guild NPCs' talk lines in `sro_client.exe`
(`docs/protocol/character_state.md`, "The job guilds' lines (round 526)"):

	FUN_00700440 (the talk menu)
	  id 0x14 present -> IF_NPCTalk::FUN_006fdeb0(n, 1)   ; 0x701237 push 1
	  id 0x16 present -> FUN_006fdeb0(n, 3)               ; 0x70127b push 3
	  id 0x15 present -> FUN_006fdeb0(n, 2)               ; 0x7012bf push 2
	FUN_006fdeb0(n, kind)
	  if (FUN_009db0d0(player) == 0)                      ; mov al,[ecx+0x7be]
	      FUN_006fcd60(n, 0x1e, kind)                     ; the join line
	  ...
	FUN_006fcd60 case 0x1e: kind 1 UIIT_STT_NPC_CHATTING_TRADERMENU_JOIN,
	                        2 ..._THIEFMENU_JOIN, 3 ..._HUNTERMENU_JOIN

The byte at `+0x7be` of the player object (`[0xeef5ec]`) is the player's job
kind. `JobGuild_OnJoinResult` (`0x8890b0`, the 0xb0e1 handler) writes it
through `FUN_009db0b0` at `0x88910a` with the byte its reply carries, and
`FUN_006fdeb0` compares it with the kind (`0x6fdeef` `cmp al,bl`). So a player
with no job sees the join line at each job's NPCs, and a player with a job
sees none.

The server's registrations are the literals, not wildcards: 0x14 on
`NPC_CH_DOCTOR`, `NPC_WC_DOCTOR`, `NPC_KT_DESIGNER`, `NPC_EU_MERCHANT`,
`NPC_CA_MERCHANT`, `NPC_SD_M_AREA_MERCHANT` (`CGObjNPCNPC::Create`, `push 0x14`
at `0x4c6c33`); 0x16 on `NPC_CH_GENARAL_SW`, `NPC_WC_GENARAL_SW`,
`NPC_KT_MINISTER`, `NPC_EU_HUNTER`, `NPC_CA_HUNTER`, `NPC_SD_M_AREA_HUNTER`
(`0x4c6d09`); 0x15 on `NPC_TD_THIEF_SELL` and `NPC_SD_T_AREA_THIEF`
(`0x4c6d57`).

**Wired on the client (round 526).** `NpcServiceReader.services_for` offers a
`"job_guild"` line carrying the kind's join token at those 14 codenames when
`player_job_kind` is 0. The client does not track the player's job yet, so
`World3D` passes nothing and every player is treated as jobless. Choosing the
line reports that it is not available yet: nothing sends the join request.


## The job guild (round 799)

`server/internal/jobs` and `server/internal/session/jobguild.go`. Every request
names the NPC; the engine's first test (`FUN_004e72a0`: the NPC in reach and
its interaction held, else the literal 3) is the session's NPC state.

| request | handler (READ) | reply |
|---|---|---|
| `0x70E1 {u32 npc, u8 kind}` join | `CInstanceCharTrijob::HandleJoinJobGuild` s:0x5120f0 | `0xB0E1 {1, kind, lvl, u32 exp}` / `{2, u16 code}` |
| `0x70E2 {u32 npc}` withdraw | s:0x5122b0 | `{1}` / `{2, u16}` |
| `0x70E3 {u32 npc, u8 op, str alias}` alias check (0) / set (1) | s:0x512540 | `{1, op, str}` / `{2, u16, op, str}` |
| `0x70E4 {u32 npc, u8 kind, u8 type}` last week's ranking | s:0x512c20 | `{1, kind, type, u8 n, rows}` / `{2, u16, kind, type}` |
| `0x70E5 {u32 npc, u8 op}` the weekly reward: query (0) / collect (1) | s:0x512e70 | `{1, op, u32 gold}` / `{2, u16, op}` |
| `0x70E6 {u32 npc}` the previous job | s:0x513190 | `{1, (u8 lvl, u32 exp) x trader, robber, hunter}` / `{2, u16}` |

A ranking row is `u8 rank, str alias, u8 level, u32 exp, u8 country` for the
activity table and `u8 rank, str alias, u8 level, u32 contribution` for the
contribution table. `0x30E6 {u8 kind, u8 level, u32 exp}` tells a job exp
change. OURS: `0x00BC OpJobInfo {str alias, u8 kind, u8 level, u32 exp, u32
contribution, u32 reward}`, the record the retail client reads out of its own
character data.

**The join (READ, in the handler's order):** the NPC (3); the kind 1..3, else
0x4828; the NPC's guild interaction 0x14 / 0x15 / 0x16 for that kind, else
0x480f; level 20, else 0x4819; no job, else 0x4820; gold at least
`(level - 20) x 5000`, else 0x4807; no 7-day penalty, else 0x4824. The fee is
charged when the join completes (`OffsetGold`, 0x304E unshown). A previous job
of the same kind restores its level and exp (`_QueryOldTrijobInfo`), and the
old row is deleted.

**The withdrawal:** a job suit worn refuses 0x4822; else everything is reset
(the reward too), the alias cleared and a 7-day penalty (604800 s) set.

**The alias:** 2..12 bytes, the pet-name filter (no space, the name filter);
a change costs `level x 50000`; one held by anyone else 0x4825.

**The reward:** robbers and hunters only; the weekly procedure
(`_UpdateTriangleJobWeekly`) shares pool 2 among the robbers and pool 3 among
the hunters by contribution, rebuilds the TOP 50 tables and resets the
contributions. OURS: it runs on a schedule (`-job-week-day` /
`-job-week-hour`); retail runs it outside the GameServer (INFERRED a SQL Agent
job).

**The exp (READ `FUN_0060dd90`):** one level-up a call; level 7 is the cap;
the need is leveldata's columns 6..8 (an unsigned compare, so -1 is never
reached); a robber's or hunter's contribution moves with every exp change,
clamped to 0..2e9. `Unit = trunc(goldmin x 10 x 0.125)`; a job death costs
`3 x Unit` (`FUN_00410370`); a job kill earns
`Unit(victim) x clamp(Unit(victim)/Unit(killer), 0.5, 1.5)`, halved for a
trader killer, at least 1 (`FUN_004103e0`). Both are round 802's.

## The job suit (round 800)

`server/internal/session/jobsuit.go` has every address. A suit (TypeID
3/1/7/1..3) goes into equip slot 8 only through a 10-second change:
`0x3041 {u32 uid, u8 2, u8 2, u8 10}` to the 3x3, cancelled by a move, a blow
or another storage operation (`0x3042 {u32 uid, u8 0}`). The wear refusals in
order: slot 8 taken 0x1846, the generic equip tests, riding 0x18ca, a change
pending 0x1847, the suit's job not the character's 0x189e, no alias 0x189f,
not in a town 0x18a2, a party 0x18a0, the job level below the suit's
ReqLevel2 0x18a3. Taking it off: pending 0x1847, a full bag 0x1807, riding,
the battle state (20 s) 0x1848, a transport out 0x185a, within 10 s of
wearing 0x1847, a party, not in a town. A suit that has come off shows ten minutes on
every job suit's icon (READ `c:0x87ce5b`, `c:0x67cbf0`, kind 0x10; `world/item_cooldowns.gd`).
It is the client's own: no refusal above asks for it. On completion 0x3038 / 0x3039 go out,
the job state is set and each owned COS tells it (`0x30CA {uid, 1, job}`). READ (round 815): the
client's 0x30CA handler (`FUN_008a7690`) only stores the job byte (COS slot 44, `+0x50d`); a COS's owner
line (`ICCos::FUN_009c5ea0`, `"*" + alias` in a suit) is built only at its spawn (`CICCos::vslot_025`),
so how the original refreshed it after a suit change is OPEN. OURS (`setJobState`): each owned COS is
also spawned again in place to everyone who holds it, so its owner line follows the suit.
The spawn record carries the job type and level always and the alias as the
name while a suit is worn.

OURS (round 989) — On successful completion, follow the equipment message
with a single player record (0x3015) for observers who still hold this
arrival. Reuse the spawn visibility and version checks. Only the name
visible in the new state goes on the wire. The observer updates the existing
body, including its plate and any active target window. No zone notice,
departure, extra opcode or change to the suit countdown.

The client (READ): the plate is `"*" + name` in job mode with the 16 x 16
`com_job_*` icon beside it, the guild line hidden; the strip bar is a yellow
`0xFFFFEE1F` quad 48 x 2 px at (x - 24, y + 10) shrinking 4.8 px a second;
the target window is `CIFTargetWindowJobPlayer`.

### The plate in a suit (round 805)

- **The name (READ).** At world entry `CICPlayer::vslot_025` (c:0x9d9a80) reads
  0x3013's second string, the alias, into +0x2098 (slot 23, c:0x9ddd4d..0x9ddd8e),
  and when the job state is not 4 hands it to the name setter (slot 29,
  c:0x9da2aa..0x9da2cf), which draws `"*" + alias`. So one's own plate in a
  suit reads `*alias`, as others see it. OURS: the plate follows a wear or an
  alias change mid-game too (the original's refresh after 0x3038 is OPEN).
- **The job mark (READ, round 800 corrected).** The overhead draw
  (FUN_009dea30) takes the name box's left x from FUN_008b2d30 and draws the
  16 x 16 `com_job_*` quad from x - 20.0 to x - 4.0 (`fsub 0xe1b830`,
  `fadd 0xe1b8e0`), top-aligned with the box: left of the name, 4 px clear.
  Round 800 had read the 20 as a rise and drawn the mark above the name.
- **The title (READ).** The yellow title slot (vtable slot 30, c:0x9c28a0, the
  colour 0xffffe65b) is emptied for any CICharactor whose job state is not 4:
  the original draws no title over a suited player.
- **OURS, the user's choice: Job Titles on Names** (Video, on by default;
  `VideoOptions.JOB_TITLES`). As the user's private-server reference draws it:
  the class title `UIIT_STT_CLASS_[EU_]X_<job level>` (the race's table, as
  CIFPlayerInfo picks it) in the title colour, one space left of `*alias`,
  and the mark right of the name. Off is the original's plate.
- **How the original lays out a title (READ, round 811).** FUN_009d0a80
  (c:0x9d0c1d..0x9d0d2b) draws the title item (+0x1b0) centred at the point
  + round((title w + name w + 2) x -0.5) + round(title w x 0.5), then the
  name item (+0x12c) title w / 2 + name w / 2 + 2 further right (0xde24f8 =
  -0.5, 0xe1b7d0 = 0.5, read out of the PE image): title and name are
  centred together, 2 px apart, after the title's own trailing L" " (the
  title setter appends 0xe19330). The title item's style flags are 3
  (FUN_008b4400(5, 3)): a 1-px black shadow (bit 0, FUN_008b2290 draws the
  glyph at +1, +1 first) and the bold glyph set (bit 1, FUN_008b39e0). The
  selection's name gets bit 1 alone (c:0x9d0b0b). Every item has the
  0x40000000 box (NamePlates.BOX_COLOUR). Round 805 had centred the name
  alone and hung the title off its left, so the plate sat left of its owner.

### A dropped good's owner (round 805)

`CInstanceItem::vslot_010` (s:0x42e230) writes a 3/3/8 or 3/3/9 item's name
string (instance +0x40, `_Items.CreaterName`; a good's buyer's alias at the
purchase) into the item spawn. `CIItem::vslot_025` (c:0x9e1d00) stores it at
+0x290 and the label appends it with no space: `"(*%s)"` (0xde3214) for a
3/3/8 good, `"(%s)"` (0xd99610) for 3/3/9 -- `White Silk(*Merchy)`. OpenSRO
sends it after the snapshot (`GroundItemSnapshot.Creator`;
`docs/protocol/ground_items.md`).

Teleport rules (READ s:0x513c58): rule 6 refuses only in job state != 4; rule
2 refuses with a cart (0x1c10); rule 7 refuses a thief's suit with a cart.

## Specialty trade (round 801)

`server/internal/specialty` (the rules), `server/internal/session/
specialtytrade.go` (the messages), the client's `SpecialtyFlow`,
`SpecialtyNet` and `TradeInfoBox`. READ in SR_GameServer.exe (s:) and
sro_client.exe (c:) unless a line says otherwise.

### The specialty NPCs

An NPC gets interaction 0xc either from its code name
(`CGObjNPCNPC::Create`, NPC_CH_SPECIAL2 / WC_SPECIAL2 / TK / RM / EU / CA /
SD_M_AREA_SPECIAL*) or from its store: after id 1 the shop init
(`GObjPC::FUN_004c7920`) asks `ShopApp::FUN_00867850` whether the store lists a
good of the TID word 0x46c (3/3/8) and, when it does, adds 0xc
(s:0x4c79a7..0x4c79c3) and builds the NPC's quotation map (`FUN_004c8220`).
NPC_TD_THIEF_BUY (the thief den's swag shop) has 0xc and 0xd from its name.
OpenSRO's `-specialty-shops-csv` (`export-refdata -mode specialty` from the
client's shop chain) gives the store test; MEASURED on the shipped data: 12
stores, 38 goods.

The client's store line at an NPC with 0xc sends `0x7046 {npc, 0xc}` instead
of `{npc, 1}` (c:0x7022d6..0x702330). The server's answer
`0xB046 {1, 0xc, u8 special}` carries `CMainProcess+0x42405` (the bargain
goods on sale; its schedule `CGameSJ_SpecialGoodsSelling` is OPEN, OURS
`-special-goods`); an NPC with a quotation map then sends its list (0x30E0)
and INTERACTMODE becomes 6 (s:0x5105ca).

### The buy (0x7034 type 0x13)

`u8 0x13, u32 cos, u8 tab, u8 slot, u16 count, u32 npc` (c:0x7923a0). The
server ignores the cos uid and takes the player's own transport (s:0x52675a).
Checks in order (`FUN_005266a0` -> `FUN_00618fe0` ->
`SellItemAtSpecialtyShop` s:0x6182a0): count < 1 0x1829; the NPC; its id 1
held, else 3; no transport 5; the tab 0x1806; an empty slot 0x1809; the
transport bag takes goods only (0x180b); job state 1 with a cart, else 0x1860;
level 20, else 0x184e; the NPC's quest (`FUN_004c9110`: NPC_CH_SPECIAL2 ->
QNO_TRADE_CH_SPECIAL2_1, WC_SPECIAL2 -> QNO_TRADE_WC_SPECIAL2_1, TK ->
QNO_TRADE_TK_SPECIAL_1, RM -> QNO_TRADE_RM_SPECIAL_1, AM ->
QNO_TRADE_AM_SPECIAL_1), else 0x18b0; a bargain good (TypeID4 2) while none
are on sale 0x18af; the PC more than 1000.0 from its transport 0x1865; CanSell
0x183b; count above MaxStack 0x1815. One package takes ONE free slot holding
`count` units (`FUN_004de170`), else 0x1807. The good's instance carries its
buyer's name -- the job alias (`_Items.CreaterName`, written by
`_STRG_ADD_SPECIALTY_NoTX`).

The success, after 0x304E (gold, unshown): `0xB034 {1, 0x13, u32 cos, u8 tab,
u8 slot, u8 n, n x u8 dest, u16 count}` -- no item record: the client places
the goods from its own store data (c:0x87eb50). Then 0x30E8 if the scale moved.
Not modelled (OURS): the quest block 0x185f, the timed job 7 (0x18d1, its
meaning OPEN), MaxContain (0x1872, -1 on every good), the per-TID rule list
`FUN_0061aa40`, the fortress tax.

### The sale (0x7034 type 0x14)

`u8 0x14, u32 cos, u8 slot, u16 count, u32 npc`. `FUN_005267f0` ->
`FUN_006194e0` -> `GObjPC::FUN_00617f70`: count 0x1829; no transport 5; the
slot past the bag 0x1806; the NPC; id 1, else 3; an empty slot 0x1809; for a
good: job state 3 or 4 -> 5, the NPC without 0xc 0x1845, the quest 0x18b0,
goods not bought under the seller's alias at an NPC without 0xd 0x1868, the
PC more than 1000.0 from its transport 0x1865; anything else at an NPC with
0xc 0x1845 (a specialty NPC buys nothing else; the bag's own sale, type 9,
asks the same); CanSell 0x183b; count past the stack 0x1814.

**The price (`GObjNPCNPC::FUN_004c8d10`):** at the thief den's buyer (0xd)
the profit is `Price x count` and the gold 75 % of it (the double 0.75 at
s:0xb462d8); at an NPC that sells the good itself `SellPrice x count`, no
profit; else the NPC's quotation: the stock grows by count (held at
MaxStack), the gold is the unit price before this sale's recompute times
count, the profit `(price - base) x count`; a good with no row sells at its
SellPrice ("CANNOT FIND QUOT DATA"). The profit is clipped at 0.

**The quotation (`FUN_004c8220`, `FUN_004c8810`):** `_ItemQuotation` rows
`ID, Service, AssocNPC, RefItemID, BaseQuot, Quot_LB, Quot_UB,
BaseStockAmount, FluctuateAmount, CurStockAmount` (the table's own columns,
MEASURED); rows with Service 0 or BaseStock 0 are dropped. `base` is the
good's Price (0 -> 1); `MaxStock = round(Fluct x (BaseQuot - LB)/0.01 +
BaseStock)`, `MinStock = round(BaseStock - (UB - BaseQuot) x Fluct/0.01)`
(x87 round-to-even);

	t = float32((Cur - BaseStock) / Fluct x 0.01)
	q = clamp(float32(BaseQuot - t), LB, UB)
	q = float32(trunc(q x 100) / 100)
	price = base + trunc(float32(base) x q - float32(base))

The float widths matter: a float32 1.15 makes a 4000 good 4599, not 4600.
Every ten minutes (timer 0x927C0 ms, s:0x413189, `FUN_004c8b90`) the stock
falls by Fluct (not below 0), held to [MinStock, MaxStock], and every NPC
sends its whole list. A changed price goes out as a one-entry 0x30E0 to the
players the NPC sees (`FUN_004c89d0`, INFERRED its +0x1c0 list is the view).
0x30E0 is `u8 n, n x {u32 ref item, u32 unit price}`, sent only to a player
whose transport holds goods (s:0x4c8a6c). MEASURED on the shard: 492 rows over
13 NPCs, BaseQuot = LB = UB on every row (1.1, 1.2 on NPC_KT_SPECIAL's CH
goods), so its prices never move: 4400 for a 4000 good.

**The stock's write-back (round 1291):** READ: a sale and the tick's fall change
the stock in memory and mark the row (bit 4 at +0x8), only when it differs
(s:0x4cc5a0, s:0x4c8c10, s:0x4c8c90, s:0x4c8cc8). The tick (s:0x4c8b90) sends the
prices (s:0x4c8950), then writes every marked row (s:0x4c8f90); a sale writes
nothing itself. OURS: the server's table `quotation_stock` (row_id, npc, item,
stock) in place of `_ItemQuotation`. At the start a saved row counts only when
its three ids match the CSV's row, and is held in [MinStock, MaxStock]; a failed
write is tried again at the next tick.

**The rewards (s:0x619690..0x6197f2), for a good sold at a profit:** the gold
with reason 0x14, or a party's share ("The party's share" below); the job exp
`GObjPC::FUN_00410520`:
`float32(profit x f)`, at least 1, f = 0.8 for a trader at scale 1, 0.5 at any
other scale, 0.4 for a robber, 1.0 for a hunter -- with the scale before the
goods leave (it runs before the removal); a trader's contribution
`trunc(gold x 0.1)` (`TrijobMgr::FUN_0060e0a0`); the weekly pool
`_AddTrijobReward(3 for a trader, 2 for a robber, trunc(gold x 0.1))` -- the
traders feed the hunters' pool and the robbers their own. The reply:
`0xB034 {1, 0x14, u32 cos, u8 slot, u16 count, u32 npc, u8 0xFF}` (goods are
never booked).

### The trade scale

`CMainProcess::FUN_0060c1f0` and `FUN_0060c330`:

	U      = Unit(levelgold min at clamp(GetMaxLevel, 20, 140))
	S      = 40 for a rarity-1 transport, 30 for rarity 2 (FUN_004d2da0)
	d      = units x 348.0 / U / (40.0 / S)       units: the goods' stack counts
	amount = 1 when 0 < d < 1, else trunc(d)
	scale  = the first i in 0..4 with amount <= T[i], else 5

`T[0]` is 0 and `T[1..4]` are `TRADESCALE1..4_AMOUNT_MAX` (loader
`FUN_0060c6c0`; its own defaults 408, 918, 1428, 2142; MEASURED in the shard's
`_RefShardContentConfig`: 510, 918, 1428, 2142, and TRADESCALE5 2856, never
compared). `0x30E8 {u8 scale}` tells its owner a change (`FUN_005237b0`); the
spawn record's row 28 carries it. A scale that leaves 1 clears the trader
record's safe-trade byte (`FUN_0060e520(0)`, round 802's 1-star rule). OURS:
OpenSRO keeps no level high-water mark, so the level stands in for
GetMaxLevel.

The client draws the first min(scale, 5) of the transport window's five stars,
all tinted by the count (c:0x7a6970, table 0x7a6a28): 0xff3c9be8, 0xff34c97c,
0xffffffff, 0xffff7e00, 0xfffa4848.

### The transport

**The bag (`FUN_004d1a50`):** InventorySize (characterdata column 61, ref
+0x224) 0 means none; else

	cap  = trunc(Unit(levelgold min at the owner's level) x 2448 / 11796.0 x 40.0 / S')
	S'   = S, or S / 1.4 for a cash COS (TID bits 0 and 1 and TypeID 1/2/3)
	size = 1 when cap < 1, else min(cap, InventorySize)

MEASURED: every serviced COS_T row has InventorySize 1 in the shipped data,
so the bag is one slot; a slot holds a whole stack (MaxStack 5000 on every
good). 0x30C8 writes the usable size (storage +0x20). A good's item record is
`u32 rent, u32 ref, u16 count, u16 len, buyer name` -- nothing else (c:0x8be6a1).

**The summon (CGItemExpendable::vslot_307):** a transport needs job state 1 or
2 (0x1849, round 800); refused in the battle state 0x1878 and to a thief in a
town 0x1895. One ride or transport at a time (0x185c).

**The leash (CGObjPC vslot_392 -> `FUN_004fd1d0`):** on every movement step,
the owner's step is refused when the owner is already more than 1000.0 from
its transport (2-D, region-aware) and the step takes it farther; it gets
`0x30E7 {1}` and the 0xB023 stop. The client says
UIIT_MSG_COSERR_TOO_FAR_FROM_TRADECART with a hard-coded 100 (m). OpenSRO tests
the owner's leg once a COS tick (100 ms) instead of every step (OURS), and a
transport is no longer warped back beside its owner within its zone.

**A thief with a transport cannot enter a town (`CGObjPC::vslot_220`
s:0x4eb220):** the region entry is vetoed and `0x300C {0x0c01}` sent
(UIIT_MSG_JSERR_ROBBER_CANT_ENTER_TOWN_WITH_CART, the client's 0x300C default).

**Teleports:** the return scroll and the reverse return scroll refuse a cart
0x185e (`FUN_004a0380`, `FUN_004a00c0`); the thief-den scroll does not -- it
needs job state 2 (0x186a) and goes to the teleport point of the building its
Desc128_4 names (STORE_TD_GATE -> GATE_TD) with option 1.

**Death and dismissal (COS slot 398 -> `FUN_004c3f60`):** a transport's death
or its dismissal (0x70C6, killer 0) lays every stack of its bag on the ground,
goods with no owner, anything else the killer's; a "_QT_" code name is not
dropped. Placement round the transport is OURS (the kill drop's ring). A
transport ridden when its owner dies is released with no drop call. READ: the
death at `s:0x529b10` takes the ridden transport (`0x4fd7e0`) and calls
`0x511f00` with kind 1 and operation 2 (`0x529bc2..0x529be2`; the twin at
`0x52ce52`), which goes `0x511f00` -> `0x4fbe20` -> `0x4fa8b0`; kind 1 at
`0x4fa9d9` calls the COS query `0x440120` with operation 1, which runs
`_DeleteCharCOS` (`0x440583`). Nothing on that path calls the bag drop
(`0x4c3f60`, through `0x4d1fd0`): only the dismissal does, at
`0x511e5c..0x511e6b`, before the same release. That the goods go with it is
INFERRED: the shard procedure `_Reward_3Job_Related_Item` calls
`_DeleteCharCOS_NoTX` with a comment saying it deletes the cart and the trade
goods, but the body of `_DeleteCharCOS` was not read. OpenSRO deletes them.

**Picking goods up (`FUN_00525dc0`):** a trader only goods bought under his
own alias (0x1863), a robber only someone else's (0x186f), a hunter none
(0x1863), no job none (0x1864), no transport 0x1861; the good goes into the
transport (`0xB034 {1, 0x11, u32 cos, u8 slot, item record}`), merging into a
stack of the same good and buyer. An ability pet does not take goods (OURS:
the pet route's handling of a good is not read; refused 0x180b).

### The trade-info window (0x74D4 / 0xB4D4)

The talk line 0x39 opens `CIFTradeInfoWnd` with no request (c:0x79e510). Its
stores are specialnpcdata.txt's NPC ids, named text(<the NPC's NameStrID> +
"_T"); Refresh sends `0x74D4 {u32 NPC ref id}`. The server (`FUN_0051a8c0`)
checks nothing and answers from `_ItemQuotation WHERE AssocNPC = id and
Service <> 0`: `0xB4D4 {u16 n, n x {u32 ref item, u16 percent}}`, percent =
`trunc(Price x q2) x 100 / Price` -- the NPC's sale price as a percent of the
good's Price. OURS: the live stock stands in for the DB row's.

### The transport's value limit (round 1287)

READ, behind the byte `CMainProcess+0x42404` (OpenSRO: `-trade-cart-limit`, off by
default), in a buy of goods after the free slot (`s:0x617b7a`):

	value = sum of each item's Price x count on the transport (s:0x4d2910)
	limit = trunc(Unit(levelgold min at GetMaxLevel) x (T[3] / 348) x 348 x 40.0 / S)
	        (s:0x60c360; T[3] / 348 is an integer division, S as in the trade scale)

One unit more than the limit allows is 0x1893. A count that passes it is cut to
`(limit - value) / Price`, at most 0x7FFF. The buy's tax does not count.

### The trade calculator (CIFSpecialtyDeal, round 1159)

READ in sro_client.exe. `GDR_SPECIALTY_DEAL` (registry id 0x43, 241 x 298 on
`msgbox2_window_`, `ifspecialtydeal.txt`, caption UIIT_PAG_TRADE_CALCULATOR),
put in the middle of the screen (c:0x79ac50). A store good put down on the
transport's bag opens it to buy (c:0x7a7780 -> 0x7a6ee0 -> 0x74ee30); goods
put down on the store, or a right click on them, open it to sell (c:0x7a6e00
-> 0x74f430). A good put down on the player's own bag is refused with
UIIT_MSG_COS_CANNOT_BUY_SPECIALTY_TO_INVENTORY (c:0x6b5b80).

| | Buy | Sell |
|---|---|---|
| Quantity starts at | the good's stack (5 if it does not stack) | the slot's count |
| Most | gold / unit price | the slot's count, at most a stack |
| Purchase | the price with the fortress's tax x quantity | the good's Price x quantity; 0 at the thief den |
| Selling | grey | the quoted price x quantity; at the den Price x 0.75 |
| Profit | grey | Selling - Purchase |
| Trade scale | follows the quantity; can be chosen | grey |

The server takes the fortress's tax off a sale too (s:0x4c8d10); the window
does not count it (c:0x74f430 has no tax call), so the gold is less than
"Selling" where a fortress taxes the town.

**The trade scale (c:0x74e230, 0x74fce0)** is the server's own rule above,
its limits from the client's `maxtradescaledata.txt` (one number a line), S
from the transport's rarity (characterdata column 15: 1 or 2). Choosing stars
writes the most goods below that limit, `(money - 1) / price` with
`money = (T[stars] + 1) / 348 x price x (U x 10 >> 3) x 40 / S`; five stars
are all the slots full.

**OK (c:0x74fbf0, 0x74f960)** sends type 0x13 or 0x14 for at most a stack,
the next one after each 0xB034. For more than a stack a box with Cancel alone
says so (UIIT_MSG_SPECIALTY_ALLBUY_PROGRESS_WINDOW). A refusal, Cancel or five
seconds without an answer end it (c:0x74e1d0). The close button does nothing
while a deal runs (c:0x74e110).

**Sell All (c:0x7a79f0)** does nothing while the calculator is open; it asks
UIIT_MSG_SPECIALTY_ALLSELL_WINDOW, then sells the first slot and the next
after each answer (c:0x7a7600, 0x7a70e0), with the box
UIIT_MSG_SPECIALTY_ALLSELL_PROGRESS_WINDOW and the same five seconds
(c:0x7a6dd0).

OURS: a good's Price comes from `refpricepolicyofitem.txt`'s gold row before
itemdata's; Escape presses the close button; the pet bag's "Move all to
inventory" moves one item after the other (`PetBagFlow`). The layout has that
button behind TAKE_FROM_PET_INVENTORY_AT_ONCE, but this client answers no
press of it (its handlers, c:0xd71470); it is hidden on a transport.

### Still OPEN

The bargain goods' schedule; the 0x42404 mode's other effects (PK refused 0x3025,
`s:0x529503`; which NPCs offer Magic POP, `s:0x4c6494`; the Magic POP card refused at a
shop, `s:0x618325`); the `FUN_0061aa40` rule list; the option
(`0x4f9ca0()+0x12a`) with which the calculator lists three stars instead of
five; the order of the quotation rows; when the stock is written back; what a
released transport's goods become.

### The party's share (round 1281)

READ (`s:0x6194e0`): a sale at a profit by somebody in a party. Who takes part
(`s:0x5bcff0`): alive, in the seller's world, within 1,000 inclusive, in the job
asked for; the seller is tested like the others. t traders, h hunters, n thieves:

| | Gold (`s:0x5bd180`) | Job exp (`s:0x5bd510`) |
|---|---|---|
| trader who sells | price - profit + P x 4/(h+4), P = profit x (1 + 0.05(t-1)) | the usual one, of P |
| each hunter | P x h/(h+4) x 1.05 / h | a hunter's of P, x (1 + 0.05(h-1)) / (h+4) |
| each thief | price x (1 + 0.05(n-1)) / n | the usual one, by the same rate |

Other traders get nothing. The contribution and the weekly pool count the undivided
price. Each result is truncated, with float32 steps between (`jobs.SharePartySale`).
OURS: all the gold is written with the goods in one transaction (`partySalePlan`).

### The bargain goods' ten minutes (timed job 7, round 1267)

READ. A bargain good (TypeID4 2) is refused 0x18d1 while timed job 7 / 1 runs
(`s:0x618435`; `CTJ_SpecialTradeKeeper`), tested after 0x18af. Buying one writes job
7 / 0 (`s:0x618654`..`s:0x618686`): 36,500 days, refuses nothing. It becomes job 7 / 1,
ten minutes (`s:0x651907`), when a conversation in mode 5 or 6 with an NPC of
interaction 0x0c ends while the transport holds goods (`s:0x510838`..`s:0x5108dc`), and
when the store is opened again (`s:0x51051f`..`s:0x510557`). The client is told with
`0x320C` {u8 7, u32 seconds left} (`s:0x6519a2`..`s:0x651a0f`).

## Job PvP (round 802)

`server/internal/jobs/pvp.go` (the rules), `server/internal/session/jobpvp.go`
(the messages), the client's `JobPvpNet` and World3D's "Job PvP" section. READ
in SR_GameServer.exe (s:) and sro_client.exe (c:) unless a line says
otherwise.

### Who may hit whom (CGObjPC::vslot_394, s:0x5293a0)

A player against a player, or a player's COS (a COS target is judged by its
owner), in order: the attacker's own COS 0x3006; either side in a town (the
region's IsBattleField 0) 0x3018; the same party 0x3022; the caravan rule
(s:0x52b760): a thief against a trader whose transport holds goods, whose
safe-trade Status is 1 and whose trade scale is at most 1 is refused 0x3024
CANT_ATTACK_CARAVAN_LEVEL1, and that protected trader against a thief 0x3006;
then job opposition (s:0x4eb620: a trader or hunter against a thief, either
way round) lets the blow land. A pair not opposed falls to the ordinary PK
rules: an area skill's secondary target is skipped with no code, then levels
under 20 0x3016 / 0x3017, then, for two players both in job suits, the skill
validator's 0x3006 (s:0x58d0a8). OURS, disclosed: OpenSRO has no PK system
(murderers, PvP capes, guild wars), so the rest is refused 0x3025
PK_PROHIBITED_IN_THIS_SERVER -- the engine's code when its PK-off byte is set.

The monster branch (s:0x52967d): a trader or hunter cannot hit an NPC hunter
(characterdata TypeID4 3 of a 1/2/1 row), a thief cannot hit an NPC thief
(TypeID4 2), a player out of a job neither (MEASURED: MOB_THIEF_NPC /
MOB_EU_THIEF_NPC are TypeID4 2, *HUNTER_NPC 3). The monsters' own filter
(CGObjMob::vslot_394, s:0x529110): an NPC hunter targets thieves only, an NPC
thief traders and hunters only; a COS by its owner's job.

### Death and credit

ResolveDeathCause (s:0x4e6590) gives cause 1, the job death, when an opposed
player wearing a suit kills, or an NPC thief kills a trader or hunter, or an
NPC hunter kills any job. Its handler (s:0x4e6820): job exp minus 3 x
Unit(victim level) (jobs.DeathLoss), character exp minus 6 x leveldata's exp
unit at min(victim, killer) level (less a premium reduction OpenSRO does not
have), and none of the normal death penalty. OURS: the loss never takes a
level away. The kill credit (s:0x4e1f60): the killer's KillExp, shared in a
party (s:0x5bd7f0: each member alive, in the zone and within 1000.0 gets
KillExp(member) x level / sum of levels x (1 + 0.05 (n - 1)); a hunter killer
shares only with hunters), and, for a player victim, 3 x the exp unit at
min(killer, victim) level of character exp.

### The wire

- OpAttack (0x0060 in OpenSRO's own numbering) gains an optional trailing u8:
  3 the target id is a character, 4 a COS uid (OURS: retail's 0x7074 names
  any object by its uid). OpUseSkill's targetType 3 names a character for a
  hostile row; a COS uid under targetType 1 names a COS.
- The answer is OpAttackResult with targetType 3 or 4; a refusal carries the
  UIIT key of the code as its error.
- OpPlayerStruck 0x0118 (OURS) tells the zone, the attacker too: `u32
  attacker, u8 kind (0 character, 2 COS), u32 target, i32 damage, u8 flags (1
  critical, 2 blocked, 4 died), i32 hp, i32 max hp`; the struck character's
  own copy adds `i64` the character exp the death cost.
- OURS. Each character hit by a hostile skill gets a summary. Flag 0x40
  pairs the summary with the individual hits in the action. Flag 0x10 marks
  a secondary or follow-up hit. Both flags can be set together. Pet damage
  uses the total. Hidden characters are filtered per observer.
- See [skill targets](skill_targets.md) for shared area limits, mounts and
  lightning jumps. The server checks each secondary independently. A neutral
  bystander cannot become a new murder target through an area attack.

### The client (READ)

- A click on another player (c:0x792f00) attacks only when he is already the
  selection or Alt is held (GetKeyState 0x12), then IsEnemy(Alt) (CICUser
  vslot 42, c:0x9de780): job opposition on the spawned job states (c:0x9d02c0);
  else, while neither side wears a PvP cape, two players who both wear a job
  suit (slot 8 of each, FUN_00666e60 -- INFERRED: the suit test) are not
  enemies whatever is held; else Alt makes one. A party member is not
  attacked; under level 20 the click says 0x3016.
- An offensive skill at a player asks the same IsEnemy with Alt's state
  (c:0x81bc93..0x81bcaf); not an enemy: dropped silently; a party member:
  0x3022.
- Another player's job state is written only by the spawn reader
  (c:0x9de3d6 -> vslot 44); the 0x3038 handler (c:0x8a9260) only re-dresses.
- The name colour (c:0x9cfd50): the viewer's worn suit against the other's
  job state; opposed 0xffff6262.

## Safe trade (round 802)

`server/internal/session/safetrade.go`, `jobs.SafeTrade`. A trader's
_CharTrijobSafeTrade row: AbleCount, Status, LastSafeTrade.

- **Granted** when a trader closes a specialty trader's dialog
  (EndInteraction s:0x510833 in INTERACTMODE 5 or 6 at an NPC with 0xc ->
  s:0x60e800 / s:0x60e890): special goods (3/3/8/2) in a transport, or a scale
  other than 1, make him ineligible (Status 0); with TRADE_SAFETY_OPTION 0
  (counted, the shard's, MEASURED) one of TRADE_SAFETY_NUM (8, MEASURED) grants
  a server-local day -- a grant while already safe counts nothing -- the
  count reset at the first select of a 0xc NPC of a new day (s:0x60e690);
  option 2 always grants, option 1 never.
- **Lost** when the scale leaves 1 (s:0x5237b0), at the sale of his own goods
  (s:0x4c8e20), at the pick of a bargain good (s:0x5261ef), at the suit's
  removal (s:0x4f0dd4).
- **0x34D5** `{u8 status, u8 code[, u8 count, u8 num]}` (s:0x51a960): `{1,
  0x50, count, num}` granted, `{0, 0x41}` the day's limit, `{0, 0x40}` lost or
  ineligible; at login (CGObjPC::vslot_391 s:0x4e0020) `{1, 0x51, count,
  num}` or `{0, 0x40}`.
- **The client** (UI_SAFETRADE c:0x891080): status 1 puts the buff board's
  kind-0xb entry up (FUN_00777f20(0xb, 0, 1); its icon
  `icon\etc\icon_safetrade_progress.ddj` c:0x7ff32f, its tooltip
  UIIT_STT_SAFETRADE_PROGRESS c:0x802589, no gauge c:0x805c3f), and code 0x50
  shows UIIT_MSG_SAFETRADE_PROGRESS ("Safe trade will begin.[%d]/[%d]") with
  count and num on the warning banner (c:0x77b580) -- skipped while a byte at
  +0x20fc of the object at c:0xeef5ec is set (OPEN: what it is); status 0
  takes the entry down (FUN_00777f20(0xb, 0, 0)), and 0x41 writes
  UIIT_MSG_SAFETRADE_NUMBER_ERR_LIMIT to the system lines (c:0x7781b0).
- OURS, disclosed: the select reply's own safe-trade tail (option, num, count
  after the interaction ids, s:0x52b040) is not sent; the client reads the
  counts from 0x34D5.
- **What it protects** (READ, round 811): only the caravan rule of Job PvP
  reads the Status -- player thieves. NPC thief waves still come and still
  target the trader ("NPC thieves and hunters", "A safe trade does not stop
  them").

### Still OPEN

The +0x20fc byte that hides the banner; FUN_00666e60's exact test; what
retail draws for a player killed in view by another (the death clip, the
corpse).

## NPC thieves and hunters (round 804)

**OURS, round 812: off by default.** The server's `-npc-thieves` switch (env
`OPENSRO_NPC_THIEVES`) turns the NPC thieves' waves round a trader's caravan
on; by default (the user's choice, 2026-10-22) a trader's caravan keeps its
clock but its waves spawn nothing (logged `caravan: wave skipped`). The NPC
hunters round a thief's or hunter's caravan still come. The original always
sends both.

`server/internal/jobs/caravan.go` (the rules), `server/internal/session/
caravan.go` (the caravans and their waves), `session/mobcos.go` (monsters
against a COS), `cmd/server/caravan.go` (the tables). READ in
SR_GameServer.exe unless a line says otherwise.

### The caravan

A player is registered (s:0x60c5a0, keyed by his id; one already there is
left alone) when he closes a specialty trader's dialog in mode 5 or 6 while
his transport holds goods (EndInteraction s:0x510838..0x510872, which logs
"Trader Registered, TradeRisk: %d"; any job), when a good is picked up into
his transport (s:0x4e9676), and when a transport holding goods is registered
to him (s:0x4fa839..0x4fa861). The main loop adds its milliseconds to every
caravan (s:0x60c610 -> s:0x60bc80); past the threshold the threshold is
rolled again -- `60000 + ftol(float32(rand()/32767.0) x 60000.0)` ms
(s:0x60bd00) -- and the caravan checked (s:0x60bd40): the player in the
world with a region, his transport alive, a cart, holding goods; failing, it
is dropped. A transport in a town region (IsBattleField 0, s:0x60bcc9) gets
no wave this time. Else the wave.

### The wave (s:0x60bf30)

- **Who:** NPC thieves round a trader's caravan, NPC hunters round anyone
  else's (the owner's job state, s:0x60c03a).
- **How many:** the trade value V (the scale's amount, s:0x60c1f0) gives a
  base (s:0x60c160): 0 for none; with a bargain good (3/3/8/2) in the
  transport (COS vslot 188, +0x2f0) `ftol((V x 1.55 - 1) / F + 1)`; else 1 up
  to TRADESCALE's second bound and `(V - 1) / F + 1` above it; F is
  TRADE_MON_FACTOR (engine default 306, the shard's 2300, MEASURED). Then
  (s:0x60c460) 0 counts 1, `float32(rand()/32767.0) >= 0.5` adds one, `rand()
  % 100 < 2` doubles.
- **Tactics:** row 2001 + k for thieves, 2011 + k for hunters, k = 3 when
  rand() is even, else `rand() & 3` (s:0x60bf9a). The shard's rows (MEASURED):
  aggressive, sight 250, ChangeTarget 0/0/1/2, trace 500, flags 542 / 666.
- **Each monster:** its level (s:0x60c4b0) `max(L - 4, 16) - 1 + p + k`, p =
  max(scale index, 1) doubled at `rand() % 100 < 2`, k = 0..3 from
  `ftol(float32(rand()/32767.0) x -4.0)` (4 at rand() == 32767), L the larger of
  the player's level and FUN_0059e870(+0xa30) (a list's highest byte +0x20,
  OPEN; OpenSRO takes the level); its row (s:0x6bc4b0 / s:0x6bc760) from the
  table of its group -- the player's region's continent: CHINA, West_China,
  Oasis_Kingdom, Roc the MOB_THIEF / MOB_HUNTER rows, Eu, Am, Ca, DELTA, SD,
  KingsValley the MOB_EU_ rows (s:0x60bdd0) -- level clamped to 140, level 1
  none, walking down to the nearest filled level but never to level 1, a
  uniform `rand() % n` row; a random heading; a 2 % champion (the class's low
  nibble, clamped by level); placed by the spawn routine (GObjPC::FUN_005f6eb0
  -> FUN_00531240) on the nest hatch's ring of radius 150.0 (s:0x60c113) round
  the transport.
- **Their targets:** AITactics_AcquireTarget (s:0x5478f0) scans by the row's
  +0x90 flags: (selector 2, mask 1) the players; bit 0x4 (3, 5) and bit 0x80
  (4, 5) the players and the COS (AITactics_ScanForTargets s:0x5405b0's
  object list), selector 3 the traders' and hunters' side, 4 the thieves';
  CGObjMob::vslot_394 (s:0x529110) judges a COS by its owner.
- **A transport they kill** drops its goods with no owner (s:0x4c3f60 with no
  killing player). A job death by them is cause 1 (Job PvP above).
- **How long they stay:** the spawn routine keeps no record of a wave and
  nothing removes one; it stays until killed.

### A safe trade does not stop them (round 811)

The user, on v0.1.571, after a 1-star trade under a granted safe trade (the
"1/8" banner): "I still had thieves kill me". The killers were a wave of two
NPC thieves (MEASURED, prod log: `caravan: wave ... value=510 scale=1
count=2` 70 s after the registration, the death 8 s later, no other player
connected). The original does the same (READ, objdump of SR_GameServer.exe):

- **Every reader of the Status.** The safe-trade record is TrijobMgr
  (CGObjPC +0x1fb4)'s +0x8, its Status the byte at +0x20, written only by
  s:0x60e520 and read only through s:0x60e4d0, whose callers are: the
  0x34D5 sender (s:0x51a9f3, 0x51aa3d, 0x51aa91, 0x51aaa1, 0x51aae0,
  0x51ab3f), the player-thief caravan rule (s:0x52b7a1, 0x52b7fa) and the
  grant (s:0x60e933). No function in 0x530000..0x560000 (the AI) calls into
  the TrijobMgr or the caravan code or touches +0x1fb4. The trade scale
  (s:0x60c330) is read by the spawn and status writers (s:0x4d1f72,
  0x4e5cbe), the registration's log (s:0x510879), the scale change
  (s:0x5237a7), the caravan rule, the wave (s:0x60bf3a) and the grant's
  eligibility (s:0x60e8a6) -- by no target filter.
- **The registration** (s:0x60c5a0, reached only through the thunk
  s:0x418100 from s:0x4e9676, 0x4fa861, 0x510872) happens right after the
  grant (s:0x510833) on the same dialog close, with no test of the Status or
  the scale: NPC hunter / NPC thief, transport alive (vslot 0x30), holding
  goods (vslot 0x2e8).
- **The tick** (s:0x60bc80): the check (s:0x60bd40: player vslot 0x1c, his
  +0x128, the transport, its +0x128, vslot 0x30, vslot 0x2e8), the town
  test on the transport's region (+0x128 -> +0x10 -> byte +2, s:0x60bcd2),
  then the wave, whose return is the tick's. No other test.
- **The count:** a 1-star value (amount <= TRADESCALE1, 510 in the shard)
  is base 1 (s:0x60c1c8); 0 counts 1 (`lea esi,[eax+1]`, s:0x60c468), so
  every wave round a caravan with goods outside a town has at least one.
- **Their targets:** NPC thief tactics 542 (bit 0x4) take AITactics
  selector 3 (s:0x5479c5), whose candidate filter is s:0x546790 (the table
  at AITactics +0x128 + 4 x selector, filled at s:0x53f0be..0x53f104):
  the common kind test (s:0x540b90), the monster's vslot 0x58c (s:0x4a98a0,
  the hostility check), then the job state (0x11c) only -- a thief (2) or
  state 4 is passed by; a COS by its owner's (+0x1cd8) job; the nearest
  wins, a trader or hunter (vslot 0x544) before anyone else. A COS found
  is swapped for its owner when the owner's vslot 0x540 says so
  (s:0x547a4c). CGObjMob::vslot_394 (s:0x529110) tests 0x3bc/0x544 and
  0x3b4/0x548 (PC s:0x4e59c0: job 1, 3 or 4; s:0x4e59e0: job 2 or 4) and
  no Status.

So a safe trade only keeps player thieves off (0x3024; the client's
UIIT_MSG_SKILL_USE_FAIL_CANT_ATTACK_CARAVAN_LEVEL1: "you cannot attack their
transport nor the trader themselves"), and NPC thieves still come round a
1-star caravan, one or two a wave (four at the 2 % double), at the trader's
level - 4 + 0..3 (s:0x60c4b0 with scale 1). At level 140 that is
MOB_THIEF_NPC rows of level 136-139 (MEASURED: 84k-100k HP each). OpenSRO
already matched this; round 811 changed no rule and pins it in
`TestRound804CaravanWave` (a safe-trading trader's 1-star caravan gets a
wave). The transport's death drops the goods, the scale leaves 1 and the
Status is cleared (s:0x5237da..0x5237f7), which is the `safe_status f`
measured on prod after the death.

### Their bodies (round 805)

Every MOB_[EU_]THIEF_NPC / MOB_[EU_]HUNTER_NPC row's model is `xxx`
(MEASURED). The original draws each as a creatable character body, dressed
(READ):

- **The body byte.** `CGObjMob::vslot_000` (s:0x4c1030) rolls `rand() & 0xff`
  into +0x1ce4 when a monster is made; the spawn writer (vslot_294,
  s:0x4c19d6) sends it after the class byte for 1/2/1/2 and 1/2/1/3 only, and
  `CICMonster::vslot_025` (c:0x9d3a11) hands it to ICMonster::FUN_009d3470.
- **The body.** The race is the row's Country (0 or 3 China, 1 Europe; every
  thief and hunter row is 3, MEASURED); the body is entry `byte % n` of the
  race's list (0xeedf08+0x294 / +0x2bc). What fills the list is OPEN;
  INFERRED: the race's creatable bodies (OpenSRO: in id order).
- **The outfit** (icscriptobj::FUN_009e3c40). The degree of the row's level
  (FUN_009e2260: a step at 8, 16, 24, 32, 42, 52, 64, 76, 90, 104, 120, 141,
  164). The weapon `ITEM_<CH|EU>_<WORD>_<deg>_A` by the weapon type of the
  row's DefaultSkill_1 (its ReqCast_Weapon1; 2 without a skill), stepping
  down a degree until an item loads -- 2 SWORD, 3 BLADE, 4 SPEAR, 5 TBLADE,
  6 BOW, 7 SWORD, 8 TSWORD, 9 AXE, 10 DARKSTAFF, 11 TSTAFF, 12 CROSSBOW,
  13 DAGGER, 14 HARP, 15 STAFF. A hunter's six pieces
  `ITEM_<race>_<M|W>_<CLOTHES|LIGHT|HEAVY>_<deg>_<CA|SA|BA|LA|AA|FA>_A`
  (clothes for 2, 4, 10, 11, 14, 15; heavy for 3, 5-9; light for 12, 13; the
  first piece becomes HA for good the first time rand() is odd); a thief
  wears none. A shield `ITEM_<race>_SHIELD_<deg>_A` for 2, 3, 7 and 15.
- **The suit** over it: `ITEM_<race>_<M|F>_TRADE_<THIEF|HUNTER>_<NN>`, NN 02
  or 03 by the viewer's own rand() % 2 in China (each viewer may see a
  different one), 01 / 03 / 05 / 07 by the level in Europe.
- **The scale** is the class scale x the row's Scale / 100 (0x9d3a22..).

OpenSRO: `combat.Monster.Body` (math/rand at spawn), sent in the rarity
word's third byte to a client that asks (`MonsterListFlagBody`;
`monster_ai.md`); the client's `JobMobDress` and `World3D._dress_job_mob`
(the body's own animations by its weapon group).

### OURS, disclosed

The loop is a 250 ms ticker; waves need the monster AI; OpenSRO removes a
dropped caravan's wave monsters that are not fighting (so finished runs do
not leave them on the roads); without a region table the China rows stand
in; the COS a monster may take are the transports and the growth pets nobody
rides (INFERRED: the object list's kinds are not read), struck with the
monster's swing against the COS row's level, defence and block (no wall, no
states) and told to the zone as OpMonsterAttacked naming the COS uid.
