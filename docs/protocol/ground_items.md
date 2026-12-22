# Ground items: dropping and picking up

How the real server (SR_GameServer.exe) handles an item lying on the ground,
recovered by reading the pick-up path, and what OpenSRO built on it.

## The object

A dropped stack is a `CGItem` (`CGItem : CGObj : IGObj : CBase`). Its fields,
from the constructor `CGItem::vslot_000` (`0x0048f8a0`) and `CGItem::Update`
(`0x0048f9b0`):

| offset | meaning |
|---|---|
| `+0x14c` | busy: a pick is in progress (refuse others with `0x1813`) |
| `+0x150` | owner id; 0 = anyone may pick it |
| `+0x158` | elapsed seconds since the drop (accumulated in `Update`) |
| `+0x160/+0x164` | the drop's world position (set in `CGItem::Create`, `0x0048f930`) |

## Picking up

`GObjPC::CheckCanPickUp` (`0x004a9050`), reached through `CGObjPC::vslot_387`,
decides a pick. In order:

1. **The object, then `IGObj::CanPick`.** The function opens with
   `*param_2 = 3` and returns false with that **3** still standing when the id
   resolves to no object (`FUN_00485d90`) or `IGObj::IsItem` (slot 18) says no
   -- a drop that has already been picked up or has decayed. Then
   `IGObj::CanPick` -- vtable **slot 53**, named by the engine's own
   `"## Illegal ##  IGObj::CanPick Entered! TypeID: %u"` stub (`0x0057df40`);
   a zero is refused **`0x1839`** `UIIT_MSG_STRGERR_CANNOT_BE_PICKED`
   (`error_emitters.tsv`, the `0x004a9050` row). All seven `CGItem*` vtables
   (`0xae9384` .. `0xaeb824`, the ones holding `CGItem::Update` at slot 211)
   hold `CGObj::CanPick` (`0x00483e50`) there: `IsItem`, then the ref row's
   flags word `+0x8c >> 5 & 1`. So it is a **per-row bit, not "is this a
   ground item"**: bit 5 is **itemdata column 21**, whose byte
   `RefObjCommon_ExtractData` stores at `0x6a3464` (`mov [esp+0x23],dl`, after
   the column bump at `0x6a3455`) and folds in at `0x6a3590` (`and eax,0x20`)
   -- see `item_capability_flags.md`, round 460's table. Over
   `/var/tmp/tables/itemdata_all.utf8.txt` the column is 0/1 only and **0 on
   309 of 21,552 rows** (210 of 15,333 ids): all 54 starter `_DEF` ids, 34
   fortress `ITEM_FORT_*` ids, `_RARE_ACTIVE_STARTER` and `_SUPER` gear, guard
   COS items and a scatter of mall and event items. Gold (`ITEM_ETC_GOLD_01..03`)
   and the HP/MP potions read 1.
   Next, for an item whose slot 46 (`IGObj::IsQuest_n_EventItem`) says yes,
   the picker's quest state is queried -- `vcall +0x144` with `(0xf, 0, item)`,
   then the dword at the picker's `+0x13c`; for a pet (slot 14, `IsPet`) the
   pet's owner at `+0x1cd8` stands in -- and a zero there is refused
   **`0x1874`** `UIIT_MSG_STRGERR_CANNOT_BE_PICKED_AT_QUEST_ACHIEVE_CONDITION`.
2. **Range**: the caller passes a limit -- the player path
   `.rdata 0xb45b44 = 10.0` (`CGObjPC::vslot_387`), the pet path
   `0xb462b4 = 2000.0`. The distance is the plain 3-D
   `sqrt(x²+y²+z²)` of `FUN_00405270`; beyond it, result **4**. After the
   range, a life state (vtable `+0xf8`) other than 2 answers **3**, and a busy
   item (`+0x14c` non-zero, a pick in progress) **`0x1813`**.
3. **Ownership**: the item's `+0x150` (`-1` there answers result 3). An owner
   of 0, or the picker's own id, may pick. Anyone else goes through, in order
   (player path from `0x4a93bf`; the pet path from `0x4a9249` joins it at the
   exclusion):
   - **the owner must be in the world.** The owner id is resolved to an object
     (`FUN_00485dc0`, `0x4a93d1`; the pet path's is `0x4a92ec`). When none is
     found the result is **1** and the function returns false (`0x4a93e1`,
     `0x4a92fc`). What the caller does with that pair was not read.
   - **the picker must be a PC** (vtable slot 7, `IGObj::IsPC`, `0x4a93f4`),
     else **0x1812**.
   - **the TypeID 3/3/9 exclusion** (`0x4a930d`-`0x4a9350`). The item's TID
     (`CGObj::GetTID`, `0x00485c90`: the ref row's `+0x80` word) goes to
     `FUN_0042fdc0` (`0x4a931b`), which answers 1 only for bit 1 clear,
     `& 0x1c == 0xc`, `& 0x60 == 0x60` and `& 0x780 == 0x480`: **TypeID
     3/3/9** in the layout `damage_pipeline.md` records ("The TID layout").
     For such an item the codename (vtable `+0xe8`) is compared with
     `CompareStringA(0x400, 0, codename, 0x13, "ITEM_QNO_RM_ARCHEMY", 0x13)`
     (string at `.rdata 0xaebf58`, import `0xad90b8`, call at `0x4a9342`);
     unless that answers `CSTR_EQUAL` the result is **0x1812** (`0x4a934d`)
     and the party test is never reached.
   - **the party test** (`0x4a9360`): picker and owner both in a party
     (`+0x1cb8`), the same `PartyID` (`0x4ea280`), and the party's flags
     (`GetPartyFlags`, `0x4ea200`) `& 2`, item sharing. Pass: allowed; fail:
     **0x1812**.

   So while an item is owned, a non-owner, party member or not, is refused
   every TypeID 3/3/9 item except `ITEM_QNO_RM_ARCHEMY*`. Measured over
   `/var/tmp/tables/itemdata_all.utf8.txt` on the RE box, with its ten glued
   lines split (round 495; recounted in round 501, which found one 3/3/9 row,
   `ITEM_QNO_SD_NO_053_1`, hidden in a glued line): 914 rows are 3/3/9 (bit 1
   clear on all), 755 of them `ITEM_QNO_` rows (549 of the 608 ids) and 159
   other event and quest-type items (`ITEM_ETC_E...`, `ITEM_QCX_...`). All 18
   tradeable `ITEM_QNO_` rows are 3/3/9: the 16 `ITEM_QNO_RM_ARCHEMY_1..8` rows
   pass the name compare, the 2 `ITEM_QNO_RM_MEETROC_6_01` rows do not.

   **So the exclusion is not a quest-item rule; it keys on the TypeIDs.** By
   distinct id the 690 3/3/9 ids are 549 `ITEM_QNO_`, 113 `ITEM_ETC_` event
   items (102 of them `ITEM_ETC_E...`, 11 Halloween, Japan and Taiwan event
   items), 17 `ITEM_QCX_`, 10 `ITEM_QSP_` and 1 `ITEM_EVENT_`. Who it
   affects -- the 682 not named `ITEM_QNO_RM_ARCHEMY*`:
   - **594 bound ids** (`CanTrade` 0: 540 `ITEM_QNO_`, 17 `ITEM_QCX_`, 16
     `ITEM_ETC_E...`, 10 `ITEM_QSP_`, 10 other `ITEM_ETC_`, 1 `ITEM_EVENT_`)
     are owner-only for their whole DecayTime;
   - **88 tradeable ids** -- 86 `ITEM_ETC_E...` event items (such as
     `ITEM_ETC_E100401_GOLDEN_B`), `ITEM_QNO_RM_MEETROC_6_01` and
     `ITEM_ETC_JAPAN_EVENT_GIFTBOX` -- are owner-only for their 30 s window
     and anyone's after it.

   **OpenSRO's `PickCheck` models the owner, the TypeID 3/3/9 exclusion and
   the party test (round 497).** `grounditem.OwnerOnlyPick(TypeID1, TypeID2,
   TypeID3, CodeName)` is the exclusion: true for TypeID 3/3/9 unless the
   codename begins `ITEM_QNO_RM_ARCHEMY`, compared case-sensitively (the
   `CompareStringA` flags are 0, which is common in this binary. Recounted in
   round 501: `srv.asm` has 157 DIRECT `call DWORD PTR ds:0xad90b8`, of which
   113 push `0x10001` (`NORM_IGNORECASE|NORM_IGNOREKANATYPE`), 38 including
   this one push 0, 5 push `ebx` and 1 pushes a caller's argument
   (`[ebp+0xc]`, `0x9f4fbf`). Each `ebx` site follows an `xor ebx,ebx` in its
   function with no other write on the straight line read, so by that linear
   read they pass 0 as well. A further 34 sites load the import into a
   register first (14 `ebp`, 8 `ebx`, 7 `edi`, 5 `esi`) and call through it;
   their flags were not counted. **Lead:** two of the `ebx` sites are
   themselves `ITEM_QNO_RM_ARCHEMY` compares behind the same `FUN_0042fdc0`
   3/3/9 test -- `0x4d557c` in `GObjPC::FUN_004d5510` and `0x525f50` in
   `FUN_00525dc0`, the second followed by a party test on `+0x1cb8` and flags
   `& 2` -- so the exclusion has at least two more users; neither function
   was read.) `strings.HasPrefix` compares bytes;
   the engine's compare is linguistic (`LOCALE_USER_DEFAULT`), which can pass
   over characters that carry no sort weight (the review named NUL and the
   soft hyphen `0xAD`). The two can only differ on characters outside `A-Z`,
   `0-9` and `_`, and all 914 3/3/9 rows have codenames made of those alone,
   so they agree on every retail codename. Bit 1 of the TID is itemdata
   column 8, 0 on every item row, so it is not carried. `Drop` resolves the
   answer once into the unexported `Item.ownerOnly`, and `PickCheck` refuses a
   non-owner of an owned `ownerOnly` item `0x1812` before it asks the party
   rule. Like the engine's, the rule applies only while the item is owned: an
   owner of 0 is let through (`0x4a93c8`) before `0x4a930d` is reached, so a
   tradeable 3/3/9 item (`ITEM_QNO_RM_MEETROC_6_01`) is anyone's once its 30 s
   window has released it. The codename is new reference data:
   `refdata.Item.CodeName`, itemdata column 2 (`RefObjCommon_ExtractData`'s
   first string read, `0x6a3130`/`0x6a3139`, into `ref+0x10`, which
   `CGObj::GetCodeName` (`0x004824c0`, slot 58) returns), exported as CSV
   column 70 and stored in `items.code_name`. **An empty codename -- an export
   that predates the column -- answers not owner-only**, OpenSRO's own rule:
   without the name the eight `ITEM_QNO_RM_ARCHEMY_1..8` ids cannot be told
   from the other 682 3/3/9 ids (690 distinct over the combined itemdata), so
   such a deployment keeps the party rule for every item until it re-exports.

   It does not model the absent owner: the party rule
   (`session.samePartyFunc`) asks party membership, not whether the owner is in
   the world. That is a **known, unmodelled divergence**.

**OpenSRO's `PickCheck` follows that order (round 493):** a gone id answers
`ErrNotThere` (3); an item whose row clears `CanPick` answers `ErrCannotPick`
(`0x1839`) to everyone, its owner included, before the range, the busy flag and
the owner are looked at; then the range (4), the busy flag (`0x1813`, moved
after the range to match the engine) and the ownership rule. The `CanPick`
answer is taken once, at `Drop`, from the hub's rules lookup
(`Hub.SetRulesLookup`, `DropRules.NoPick`; `cmd/server` wires it to
`refdata.Item.CanPick` through `groundDropRules`; no lookup, an unknown item or
a failed lookup means pickable). Since round 497 that one lookup answers
everything a drop needs -- DecayTime, CanTrade, CanPick and the owner-only
exclusion -- from a single `GetItem`, called before `Drop` takes the hub's
lock; before it, `Drop` made three reference-data lookups while holding it.
The quest-condition refusal (`0x1874`) is not modelled: OpenSRO has no
quest-achieve condition to ask. The life-state test has nothing to act on,
since every item in the hub is on the ground.

## The ownership window

`CGItem::Update` (`0x0048f9b0`) adds the frame delta to `+0x158` and compares it
against `.rdata 0xb45e58 = 30.0` seconds; past it, `GObjPC::FUN_004901c0`
(`0x004901c0`, called at `48fa0b mov eax,esi; call 0x4901c0`) clears the owner
and sends `0x304D [u32 id]` to the zone. So a tradeable drop is the killer's for
30 s, then anyone's.

**The release is gated on `CanTrade` (round 492).** `FUN_004901c0` opens with a
virtual call and returns without touching the item when it answers zero:

```
4901c5  mov edx,[eax+0xc4]     ; vtable slot 49
4901cd  call edx
4901cf  test eax,eax
4901d1  je 0x49020c            ; 0: return -- owner kept, no 0x304D
4901d3  cmp dword [esi+0x150],0
4901da  je 0x49020c
4901e2  mov dword [esi+0x150],0 ; clear the owner, then send 0x304D
```

`+0xc4` is slot 49. All seven vtables that hold `CGItem::Update` at slot 211
(`0xae9384`, `0xae9934`, `0xae9e5c`, `0xaea394`, `0xaea9ec`, `0xaeb2b4`,
`0xaeb824`) hold `CGObj::CanTrade` (`0x00483d50`) there: `CGObj::IsItem`
(slot 18, `0x00482d80`), then the reference row's flags word `+0x8c & 1`, which
is itemdata column 16 (`item_capability_flags.md`). An item whose `CanTrade` is
0 is therefore never released: `Update` calls the release on every tick once
past 30 s, and every call returns at `4901d1`. It stays reserved to its owner
until `CGObj::Update` removes it at its DecayTime. A same-party member does not
share that reservation for most of these items: 737 of the 834 untradeable
`ITEM_QNO_` rows below (540 of the 599 ids) are TypeID 3/3/9, which
`CheckCanPickUp` refuses every non-owner before its party test ("Picking up",
step 3, `0x4a930d`-`0x4a9350`). Only the other 97 rows (59 ids; TypeID3 13, 1,
2 or 3) reach the party rule.

Which items that is: in the combined itemdata on the RE box
(`/var/tmp/tables/itemdata_all.utf8.txt`, which repeats ids across its source
files; its ten glued lines split, round 501's recount), the `ITEM_QNO_` quest
items are 852 rows and 608 distinct ids. 599 of the ids (834 of the rows) carry
`CanTrade = 0`; the other 9 ids (18 rows:
`ITEM_QNO_RM_ARCHEMY_1..8` and `ITEM_QNO_RM_MEETROC_6_01`) carry 1. Every one
carries DecayTime 180000 (three minutes). Gold (`ITEM_ETC_GOLD_01..03`) and the
HP/MP potions carry `CanTrade = 1`, so they can become public after the
30 s reservation. The short client values are converted on export (below).

The release has a second caller, `0x4e98b7`, in a job handler that asserts the
item's `+0x150` is `-1` and chooses between it and `FUN_004901b0` on
`[ebp+0x118]`; OpenSRO models no such reservation, so only the 30 s path is
wired.

OpenSRO: `grounditem.Item.Bound`, set at `Drop` from the hub's rules lookup
(`DropRules.Bound`; `cmd/server` wires it to `refdata.Item.CanTrade` through
`groundDropRules`). A bound item's `OwnerAt` keeps its owner and
`ReleaseOwnerships` skips it, so the zone is never sent
`OpGroundItemOwnerReleased` for it. With no lookup, or for an item the
reference data does not know, nothing is bound. A bound 3/3/9 item is also
owner-only ("Picking up", step 3, modelled since round 497), so for its whole
DecayTime only its owner may pick it, party or not -- as in the engine.

## Not recovered

- ~~**How long an unclaimed item lies there before it vanishes.**~~ **Read in
  round 227** (`refobj_binary_format.md`, "Field 14 of the common prefix is
  DecayTime"): the item's own `DecayTime`, itemdata column 13, in ms, counted by
  `CGObj::Update` (`0x484d10`). The 3 minutes OpenSRO used before is now only
  `grounditem.FallbackLifetime`, for an export without the column.
- ~~**The drop's scatter around the corpse.**~~ **Read in round 785**: "Where
  a drop lands" below. OpenSRO's 2-unit disc (own design) is gone.

## Expiry and leaving view (round 1019)

READ at 0x6a3090, 0x48f9b0 and 0x484d10. Ownership release and removal
are separate. The item uses the lifetime on its server row, measured from
the drop. Walking away or gaining another viewer does not restart it.

OURS. Each instance has its own stacks and uses the same item rules as
the open world. At the deadline the item ceases to be listed or available
for pickup. The one-second sweep sends the removal, including in layers
whose monster simulation has paused. On a view change, reconcile the IDs
shown to the session against the current ground. A removal may already
have missed a departing viewer. Recheck delayed spawns under the same lock
and scope the IDs to the current world.

## Where a drop lands (round 785)

READ in SR_GameServer.exe. Every drop goes through the new item's vtable
slot 311, `FUN_0048fdf0`, with the DROPPER'S OWN position (its `+0x7c..+0x90`:
region word, x, y, z): a monster's (`CGObjChar::ForceDropItem` `0x004aa680`,
the dropper's slot 149, called e.g. from `CGObjMob_DropRank7GoldPiles`
`0x009348f0`; the struct copy at `0x4aaa8d..0x4aaac8`, the call at
`0x4aaadd`), a player's item (`CGStorage::DropItem` `0x004b2ab0`) and a
player's gold (`FUN_00526b00`, up to 100,000,000). `FUN_0048fdf0`:

```
angle  = rand() / 32767.0 * 6.2831854820251465 + 0.0   (0xb45af8, 0xb45c18, 0xb45ab0; 0x48fecb..0x48fef2)
radius = min + (max - min) * rand() / 32767.0          (0x48fef6..0x48ff22)
x += f1(angle) * radius;  z += f2(angle) * radius      (0x48ff2d..0x48ff70; f1 0x489490, f2 0x4894b0: the CRT's cos/sin)
heading = rand() / 32767.0 * 2 pi                      (a third rand: the item's own yaw)
```

`[min, max]` is `[8.0, 20.0]` (`.rdata 0xb45e14`, `0xb45b20`). So a stack lands
on a ring 8 to 20 units from the dropper, the radius uniform over the band
(not over the ring's area), each stack drawn on its own. Nothing looks at the
items already lying there: two stacks of one kill can land on one spot, as
often as two random points of the ring coincide (about 1 % of pairs within 2
units, MEASURED by `grounditem.TestScatterDistribution`).

The item is then entered at that point (slot 172, `0x0048fa30` ->
`CGObj::EnterWorld` `0x00485360`, with the cell pointer `+0x7c` zeroed at
`0x48fe4a`), which resolves the navmesh cell and its height ("CGObj::EnterWorld
Failed!!! at ResolveCellAndHeight()", `.rdata` string at file offset
`0x6e7688`). When that fails -- the point is off the walkable mesh --
`FUN_0048fdf0` enters the item again at the dropper's own position,
unscattered.

**A wider band, apparently unreached.** When the object at the item's `+0x14c`
is a monster (slot 10, `IsMonster`), its class (`CGObjMob::GetMonsterClass`
`0x004c1c60`: `+0x1cd8 & 0xf`; jump table `0x49018c`) picks the band: 3 and 8
`[10, 30]`, 4 `[10, 40]`, 5 `[20, 100]`, the rest the default. But `+0x14c` is
written only by the constructor (`0x48f8b2`, zero) and the setter
`FUN_0048f990` (slot 321), which is reached only through `[vtable+0x504]`
calls -- the pick (`0x48fd7e`), this scatter's own clear (`0x48fff3`), the
inventory moves (`0x4b798c`, `0x4b9c19`, `0x4b9d12`) and the market
(`0x47b5a6`, `0x47b77f`) -- none on the drop path. So a monster's drop takes
the default band. **OPEN:** what path, if any, reaches the class bands.

**OpenSRO (`grounditem.Scatter`, `session.dropKillLoot`):** the engine's ring
with the engine's 15-bit draws. Not modelled: the off-mesh retry and the
height (the server has no navmesh; a stack carries the corpse's y, which for
OpenSRO's monsters is their listed y, often 0), the item's random heading (the
snapshot carries none; every stack is drawn at the model's own yaw), and the
class bands. The client stands each stack on the terrain under its x, z
(`GroundItems.spawn`, `World3D._terrain_hit_height`: the terrain-only ray, as
the monsters are placed), so the y on the wire does not matter to the picture.
A player's drop (round 893) lands on the same ring round the player
("A player's drop" below).

MEASURED (round 785, `partybot -mode pickup` against a server from this
branch, `/var/tmp/r785-drops/bot` on the box): 40 Mangyang kills, 80 stacks,
every one 8.01 to 19.68 from its corpse (mean 13.78); the 40 same-kill pairs
1.47 to 37.07 apart, mean 18.79 (median 20.55), one within 2 units. Before (the user's log, the
2-unit disc): 52 Gold and 2 HP Recovery Herbs 1.95 apart.

## A player's drop (round 893)

A player puts a bag stack or gold down with the retail item operation
(0x7034 / 0xB034, `docs/rounds/r728_review.md`; `session/itemop.go`,
`session/grounddrop.go`).

| | request | answer |
|---|---|---|
| an item | `0x7034 {07, u8 bag slot + 13}` | `0xB034 {01, 07, u8 slot}` |
| gold | `0x7034 {0A, i64 amount}` | `0xB034 {01, 0A, i64 amount}` |
| a refusal | | `0xB034 {02, u16 code}` |

**MEASURED.** A stack dropped whole (no count is sent); the spawn came first
owned by nobody that could pick it (owner -1), the owner-released message 6 ms
later, then the answer. The dropper could pick it at once. A dropped stack
went away 180 s after the drop, its `DecayTime` (180,000 for the gold piles,
the potions and scrolls looked at). Since round 893, `groundDecayMs` maps the
client table's 10,000, 20,000 and 40,000 ms to 180,000 ms on export.
Longer item-specific lifetimes are preserved. A gold drop of 1 spawned
`ITEM_ETC_GOLD_01` with no owner, then the purse's new total (0x304E, no
line), then the answer. Neither drop printed a line. An item that cannot be
dropped printed "the selected item is indisposable" (0x1838's line).

**READ, the item (`FUN_005264e0`, the op handler's type 7).**

1. `CGObjPC::FUN_004f0a00(1)` answers 1: refused with 2. It is a timed lock
   that also sends 0x3405 (not modelled, OPEN).
2. The quest block (vslot 0x244 with 2): `0x185f` (not modelled).
3. An interaction mode other than 0 (`[pc+0x30]+6`): 2. OpenSRO's exchange
   gate in front of the handler answers `0x1834` (`session/itemop.go`).
4. A slot below 13 (worn): `0x186d` `UIIT_MSG_STRGERR_CANT_DROP_EQUIPED_ITEM_DIRECTLY`.
5. `CGStorage::DropItem` (s:0x4b2ab0): past the bag `0x1806`; empty `0x1809`;
   `CanDrop` (vslot 0xd0) 0: `0x1838` `UIIT_MSG_STRGERR_CANNOT_BE_DROPPED`.
   The whole stack leaves the slot and enters the world on `FUN_0048fdf0`'s
   ring (8 to 20 from the player), owned by -1.
6. The database job's answer (s:0x4e985c..0x4e98bc) releases it to 0 with
   the owner-released message when `CanTrade` holds (`GObjPC::FUN_004901c0`);
   otherwise the owner stays -1 and nobody can pick it. **No exported row is
   droppable and not tradeable** (15,338 rows: 6,934 droppable, none with
   `CanTrade` 0, the exporter's coupling in `item_capability_flags.md`), so
   OpenSRO drops every stack owned by nobody.

**READ, gold (`FUN_00526b00`, type 0x0A).** An interaction mode other than 0:
`0x1834`. An amount of 0 or less: `0x1829`. More than 100,000,000
(`0x5f5e100`, s:0x526b5a): 2, refused rather than cut. More than the purse:
`0x180f`. The pile is `ITEM_ETC_GOLD_03` from 10,000, `_02` from 1,000, else
`_01` (s:0x526bc8..0x526bec); it is never owned. The purse loses the amount
(vslot 0x16c, reason 0x26).

**READ, the client.** A bag item put down on the world (`CGInterface::vslot_028`
c:0x78abe0, a held slot of kind 0x46) opens the generic question box
(`UIIT_STT_CONFIRM_BOX`, Yes / No) with `UIIT_MSG_DROP_WARNING_1` and, on a second
line, `_2`; both lines also go to the system list. Yes sends type 7. A worn
item (kind 0x47) there says `0x186d`'s line. The bag's gold button with no
warehouse open opens the drop-gold box (purpose 9, `message_box.md`), and its
OK sends type 0x0A for an amount above 0 (c:0x6b4a26, c:0x6b4b51). Nothing
reads `UIIT_MSG_DROP_WARNING_GOLD`: no question follows the gold box.

**OURS.** A dead character's drop answers 2 (StorageOperation's framing).
The item of a pet that is out stays in the bag (`0x1838`), as for a sale.
The stack is placed by `grounditem.Scatter` with the walk from the player
(`HatchFooting`): a wall in between leaves it at the player's feet. Nothing
drops on a player's death (the user's decision, 2026-11-09).

## The pick-up motion: 0x3036 (round 785)

READ. The server's player pick (`FUN_00526090`) adds the item to the bag
(`0x4b29a0` at `0x526335`); on success (`0x526341` -> `0x5263b5`) it builds
**0x3036** at `0x52643c` -- u32 the picker's unique id (`+0x8`, `0x52648c`),
u8 the angle -- and broadcasts it to the picker's region (`GObjPC::FUN_00484d90`,
`0x5264aa`). Gold too: the `IsGold` answer (`0x5262a1`) only skips the party
notice (`0x5263c8`). The pet's pick (`GObjPC::FUN_004d4f60`) sends the same
from `0x4d51de` with the pet's id. A refused pick sends nothing. The angle:
atan2 of the vector between item (`+0x7c`, copied at `0x52626a`) and picker
(`+0x88..+0x90`, `0x5263e2`) in degrees (`* 57.29578`, `0xb45c38`), `/ 360.0`
(`0xb45c30`) `* 255.0` (`0xb460e8`), truncated toward zero (control word
`| 0xc00`) into its low byte -- so a negative angle wraps at 256 while the
client scales by 255 (up to two 1.41-degree steps off). That it runs picker ->
item is INFERRED (the client turns its character to it).

The retail server walks the character to the item first: the auto-command's
pick-up tick (`0x4ae0c0`, kind 2) checks the pick (`vslot 0x60c`), sets the
range to 10.0 (`0xb45b44`), `MoveTowardObject` while beyond it, stops
(`0x4ad780` -> `0x4b03f0`) once inside, then posts the 0x7034 pick. OpenSRO's
client walks itself (the arrival asks again, `_ask_pickup_after_walk`).

OURS (round 1001). G skips known ownership refusals while finding the
nearest drop. A pet delivery to the owner can also send `OpPickUpResult`.
Only a result for the current ground ID can finish the manual order.
When the walk ends before the first reply, wait for it and retry once
only if it says the original position was too far away. The server
checks the active character, world and zone before granting the drop.

The client (`sro_client.exe`): `FUN_008a78b0`, registered for 0x3036 at
`0x87065b`, reads the id and the byte, finds the object (`0x9c3220`), skips it
when `FUN_009ce930` answers non-zero (its `+0x2ac`: a ridden transport,
INFERRED), turns it to `byte / 255 * 360` degrees (`0xd83108`, `0xdde7a8`,
`0xe1b8d8`) through `FUN_009c40b0` (the quarter turn every wire angle gets) and
`FUN_009c4260` (at once, no turn), and enters character state 10
(`FUN_009c9920(10, 0)`). The state table at `0xec5fb8`, `0x28` bytes a state,
filled at `0xd774a1..0xd774c1`: state 10's enter `0xa59a00` plays action type
`0x26` = 38 (the body's `_pickup` clip, `BSR_FORMAT.md`) through vtable `+0xbc`
with two 0xc8 (200) arguments -- blend times in ms, INFERRED -- and two 1.0 floats, and leaves the state at once when no
clip is found; its event handler `0xa59a60` leaves it when the clip's end
event (100) names that clip, or on event 2 (which was not read); its leave
`0xa59aa0` stops the clip (0xc8 again) unless event 2 ended it. The
state's prerequisite and exclusion words (`0xec6168..0xec616c`) are zero: the
pick-up blocks nothing. The clip's sound track carries `snd_pickup`
(`SOUND_FORMAT.md`).

**OpenSRO:** `session.OpPickUpMotion` = 0x3036 with the retail payload, sent to
the zone (the picker included) after a successful pick -- after the picker's
`OpPickUpResult`, before the zone's `OpGroundItemRemoved` (that order OURS).
The client (`GroundItemsNet.OP_PICK_UP_MOTION`, `World3D._on_pick_up_motion`)
faces the body and plays its type-38 clip once, for this player
(`_play_player_once`) and for another player's drawn body (`_play_once`); a
move cuts this player's clip short (OURS, standing in for event 2). There is
no pet pick-up in OpenSRO, so the pet's 0x3036 is not sent.

## OpenSRO's protocol (own, additive)

Server `internal/session/grounditem.go`, client `scripts/net/ground_items.gd`:

| op | dir | payload |
|---|---|---|
| `OpGroundItemList 0x006a` | c→s | (empty) -- what lies in my window (round 1008; my zone before) |
| `OpGroundItemListResult 0x006b` | s→c | u16 count, then snapshots, then (round 805) one creator string per snapshot, in order |
| `OpGroundItemSpawned 0x006c` | s→window | one snapshot, then (round 805) its creator string, then (round 893) for a kill's drop only: s64 the dropper monster's id; for an item coming into view where it lay (round 1008): that s64 (0 for none), then u8 1 |
| `OpGroundItemRemoved 0x006d` | s→window | s64 id, s64 reason (0 picked / 1 expired / 2 out of view, round 1008), s64 picker |
| `OpGroundItemOwnerReleased 0x006e` | s→window | s64 id (the real 0x304D) |
| `OpPickUp 0x006f` | c→s | name string, s64 ground id |
| `OpPickUpResult 0x0079` | s→c | s64 code (0 or an Err*), s64 ground id, s64 item id, u32 qty, u8 gold |
| `OpPickUpMotion 0x3036` | s→window | u32 the picker's id, u8 angle -- **retail's own** (round 785, "The pick-up motion") |

**Who is told (round 1008).** Until round 1008 every row marked s→window went
to every player of the item's zone, and under `-full-map` a zone is the whole
world: a crowd hunting cost packets that grew with the square of the players
(MEASURED, `docs/SWARM_HUNT.md`). Now an item's news goes to the players whose
window holds the item's cell -- the monsters' window, the 3 x 3 message blocks
of 320 units around the block the player's view is centred on
(`session/aoi.go`, `session/groundaoi.go`); the pick-up motion goes to the
window of the cell the picker stands in. The list names the window's items. A
view that moves is sent the items of the cells it gained, each as an
`OpGroundItemSpawned` with the trailing byte 1 (the client shows it as the list
would: no drop sound, no wait for a dying monster), and an
`OpGroundItemRemoved` with reason 2 for each item of the cells it lost (the
item is still on the ground; the client drops it as it drops an expired one).
OURS: that framing. INFERRED: that an item coming into view is not a fresh drop
to the client (the spawn trailer's source byte above is a drop's). Who may pick
an item, and the owner a viewer is shown, did not change. A server with no
area-of-interest runtime (a unit test) still tells the zone.

A snapshot is: s64 id, s64 item id, u32 quantity, u8 gold, f32 x/y/z, s64 owner
(0 = free). A creator string (round 805) is a u16 length and UTF-8 bytes: the
stack instance's name, a trade good's buyer's alias (`jobs.md`, "A dropped
good's owner"), "" for most items. It rides after the fixed snapshots (OURS
framing) so a reader that walks 41-byte snapshots still reads both packets.

A kill's drop waits for the killing blow (round 893). `OpGroundItemSpawned` of a
kill's gold or loot carries the monster's id after the creator string (OURS
framing; absent for every other drop, so those payloads are round 805's byte for
byte, and an older client ignores it). The client keeps such a drop off the
ground while that monster still stands on it -- a body whose death has not begun
-- and puts it down as the death begins (`World3D._begin_monster_death`), when
the body goes, or 5 s after it came (`DropHold`). READ: the 0x3015 spawn's
trailer (`CIItem::vslot_026` c:0x9e1a30) carries a source byte, 5 for a
monster's drop with the dropper's id at the item's +0x28c; while it is set,
`CIItem::vslot_009` (c:0x9e13c0) skips the item's update as long as the dropper
exists and has bit 0 (state 0, alive) of its state word +0x65c, and
`CIItem::vslot_010` (c:0x9e15b0) draws no name. The dropper loses bit 0 when it
enters state 1 (the table at 0x00ec5fb8: state 1 clears 0xffcf) -- as the killing
hit is applied (`FUN_008a4b00` c:0x8a4b00, a hit with flag 0x80) or 5000 ms after
the server's "dead" (0x30BF type 0 value 2: `FUN_008a80a0` c:0x8a80a0 schedules
event 0xe, `FUN_009ca260` c:0x9ca260 enters state 1). The refusal codes are the engine's (`3`, `4`, `0x1812`, `0x1813`,
`0x1839`); the handler also answers `0x1839` for its own failures the engine has
no code for (an undecodable request, an unknown character, a bag or purse that
will not take the stack). Until round 493 a gone drop answered `0x1839` too; it
now answers `3`, and the client's refusal line tells the two apart. Since round
515 the refusal line for `0x1812` and `0x1839` is the game's own text, read from
the player's `textuisystem.txt` (`UIIT_MSG_STRGERR_LOCKED_BY_OTHER_ONE`,
`UIIT_MSG_STRGERR_CANNOT_BE_PICKED`, `client/scripts/net/error_text.gd`). `3`,
`4` and `0x1813` keep OpenSRO's own wording: the client's storage switch has no
case for `4` or `0x1813`, and `3` is category-dependent. The drop
CONTENT comes from the operator's drop tables: [level_drops.md](level_drops.md) (round 1027) and the
per-monster ones. They are server data; without them `combat.LootTables`, a placeholder, is used.
