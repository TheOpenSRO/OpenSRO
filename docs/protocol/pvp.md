# Open-world PvP: the free-PvP cape, murder (PK), death in PvP

Round 896, stage 1 of 3: the specification. No gameplay code was written this
round. Stage 2 builds it in two lanes (server and client, split at the end of
this file); stage 3 tests it.

Labels: **MEASURED** (seen on the original, in frames and packets), **READ**
(in `SR_GameServer.exe` as `s:0x...`, or `sro_client.exe` as `c:0x...`),
**INFERRED**, **OURS** (an OpenSRO decision), **OPEN** (not settled). uids and
values in examples are synthetic.

The user asked: "Let's work on open-world pvp next", and "just making sure
you're matching the original game as much as possible". Kept as they are
(OURS, the user's decisions): nothing drops on a death, murderers included
("no, that's an original behavior we don't want"); round 864's free
resurrection.

---

## 1. Putting the cape on: the path in use vs legacy paths

The user asked to settle this before anything is built: how is the cape put on,
and is that the path the game uses, not a legacy one?

**Answer: build path A, the Free PvP Status window (0x7516).** It is the only
path in the game server's code that sets or clears the cape. Every PvP function
read for this spec is byte-identical in the build that was MEASURED, and path A
is what that build does. Path B, the cape *items*, can be worn, but no server
code reads them for PvP, and wearing one MEASURED changes no team. Paths C and
D are only text and dead branches.

### 1.1 Path A: the Free PvP Status window (in use; the build target)

**UI (MEASURED):**

1. MENU → Action (hotkey A) → the **Character Control** group. Its 16th icon is
   crossed swords marked "on" (action 0x54, `icon\action\icon_cha_frpvp_on.ddj`).
   Its tooltip is UIIT_STT_FRPVP_ON, "Opens the Free PvP Status window." (READ
   c:0x6a3fb0). OpenSRO's action id for it is 1017 (`action_commands.gd`).
2. A left click picks the icon up to drag it to a quick slot. A double click does
   nothing. **A right click** (or using it from a quick slot, INFERRED) opens the
   window. The icon then swaps to its "off" form (action 0x55,
   `icon_cha_frpvp_off.ddj`, UIIT_STT_FRPVP_OFF "Closes the Free PvP Status
   window."). The quick-slot copy is refreshed by c:0x60c600.
3. **The Free PvP Status window** (CNIFFreeBattlePvp, c:0x5a4d30..0x5a4ef0; slots
   c:0x5a4fb0..0x5a55c0; layout `res_ui\frpvp.2dt` c:0x799cd5; textures
   `interface\frpvp\frpvp_button.ddj` / `frpvp_button2.ddj`) is a small vertical
   panel on the left of the minimap. From the top it has a collapse bar, then five
   rows, each a checkbox beside crossed swords in that row's colour, then a
   **Cancel** button. Row tooltips (READ, MEASURED for red and Cancel):

   | Row | Value | Key | Text |
   |---|---|---|---|
   | red | 1 (MEASURED) | UIIT_STT_FRPVP_RED | The character joins Team Red Hawk, hostile against all other teams. |
   | gray (black) | 2 (MEASURED) | UIIT_STT_FRPVP_GRAY | ... Team Black Turtle ... |
   | blue | 3 (MEASURED) | UIIT_STT_FRPVP_BLUE | ... Team Blue Dragon ... |
   | white | 4 (INFERRED, row order) | UIIT_STT_FRPVP_WHITE | ... Team White Tiger ... |
   | yellow | 5 (READ, the server's "yellow" test) | UIIT_STT_FRPVP_YELLOW | The character becomes hostile against all teams including Team Giraffe. |
   | Cancel | 0 (MEASURED) | UIIT_STT_FRPVP_CANCEL | Cancels the Free PvP mode. |

   Round 898 (the client build), MEASURED unless marked:
   - The window stands at (screen width - 207, 77) (READ c:0x799a20, `SetPos(width
     - 0xcf, 0x4d)`; MEASURED its left edge at x 1073 on a 1280-wide screen). Its
     frames are semi-transparent. A row's tooltip shows to the window's left;
     the crossed swords carry the same text.
   - The collapse bar turns reddish under the pointer and has no tooltip. A click
     folds the rows and Cancel away and leaves the bar alone, its arrow pointing
     down; a second click unfolds them.
   - The rows act as radio buttons: the clicked row is ticked at once (the first
     frame, under 1 s) and the old one cleared, before the server answers.
   - Clicking the ticked row asks for 0: every tick clears, the 10-s bar runs and
     the mark **stays** for those 10 s. At the end the mark goes, no row is ticked,
     the window stays open, and no system line is printed. Taking a cape on
     prints no line either.
   - Cancel during a team change: "Team change cancelled." on the system lines,
     the new row cleared and the old one ticked again.
   - Cancel with no cape and no change prints "Cannot exit Free PvP mode right
     now." (UIIT_MGS_ERR_FRPVP_OFF) and sends nothing (round 897 MEASURED no
     request): a local refusal.
   - Round 899, READ c:0x891250's refusal branch: after the line it clears the
     pending team (c:0x9db220(0)), unticks every row and ticks the worn cape's
     row again (c:0x9db210, a switch on 0..5), so a refused entry leaves no row
     ticked.
   - Round 899, READ: the window drags. Its create step c:0x5a4de0 adds a
     CNIFDragableArea (runtime class 0x115e0b0, c:0x482640) over the window's
     own rect; the rows, Cancel and the bar keep their clicks. Each opening
     (c:0x799cc0(1)) runs c:0x799a20, SetPos(width - 0xcf, 0x4d), and a close
     destroys the window (c:0x468c50(0xbb)), so it opens at its place again.
   - The other players in view see the 10-s bar under the changing player's name
     too (`0x3041` reaches them).

4. Ticking a row sends the request. Before sending, the client refuses on its own
   (READ, SendSiegeMsg_516 c:0x8231d0) in two cases. A dead player sees
   UIIT_MGS_ERR_CHAR_DEATH_CANT_ANITHING (player+0x65c bit 0). A player in a job
   state (c:0x9db000) sees UIIT_MGS_ERR_FRPVP_JOB_STATE "Cannot enter Free PvP
   mode while in Job mode.". Otherwise it marks the change pending (c:0x9db220)
   and sends.

**Wire (MEASURED; READ s:0x51b7b0 GObjPC_HandleSiegeMsg_516):**

```
C>S 0x7516 {u8 cape}                          cape 0 off, 1..5 a team
S>C 0x3041 {u32 uid, u8 2, u8 1, u8 10}       to the player and the players in view; ~30 ms later
      ... 10 s (MEASURED 10.05-10.27 s; READ float 10.0 at s:0xb45b44) ...
S>C 0xB516 {u8 1, u32 uid, u8 cape}           to the player and the players in view
```

`0x3041` sub-kind 1 is the cape. The job suit's 10 seconds use the same opcode
with sub-kind 2 (round 800, `jobsuit.go`). MEASURED: a second player in view
received both the `0x3041` and the `0xB516` of the first.

**The server's checks, in order** (READ s:0x51b7b0; refusals via s:0x51ba30):

1. cape > 5 → refused through s:0x51ba30 like the rest (round 897's
   correction: not dropped).
2. A change is already running (chardata+0x13 != 0):
   - a request of 0 cancels it (s:0x4e0c60, see "Cancel");
   - any other request is refused.
3. The request equals the current cape → refused.
4. Not alive (vslot 0xf8 != 1) → refused.
5. A job item in equipment slot 8 (s:0x51ba00, the item's vslot 0x414) →
   **0x8007**. MEASURED: a cape item in slot 8 is *not* such an item; the change
   went through while one was worn.
6. vslot 0x5a0 / 0x4c0 → refused (INFERRED: other locked states).
7. In battle (chardata+0xd == 1) → refused. MEASURED: cape off while in battle
   gave `0xB516 {2, 0x8008}`.
8. INTERACTMODE (chardata+6) 4, 2 or 7 → refused (INFERRED: stall, exchange,
   NPC talk).
9. In a fortress region during a siege (s:0x5f88f0, s:0x62eb50) → refused.
10. In an event world (s:0x648220 / s:0x6676c0) → refused.
11. pc+0x1d18 != 0 (riding: the COS manager's +0x30, writers s:0x4c1092 /
    0x4c2719 / 0x4c2730 / 0x4c61d3), or s:0x4fd7f0 on pc+0x1ce8 → refused.
    Round 899 READ (correcting round 897, which read it as any COS):
    s:0x4fd7f0 returns the first entry of the manager's map at +0x4c (head
    +0x50, count +0x54). Its only writer, s:0x4fa7f0 (from the spawn
    s:0x4fb2c0), inserts a COS there only when its vslot 12 (s:0x4827f0
    IsCart: TypeID mask 0xf800 == 0x1000, **TypeID4 2**) is true; every other
    COS (a horse 1, an attack pet 3, a pickup pet 4, a mercenary 5) goes into
    the map at +0x58. So **only riding or a summoned transport refuses**; a pet
    out (attack or pickup) and a horse not ridden do not.
12. Otherwise:
    - vslot 0x4b0 (a speed refresh, s:0x48b840(1));
    - s:0x4e0d50(cape) queues state-changer job 0xe (kind 2, value = cape, after
      10.0 s) and sets chardata+0x13 = 2;
    - `0x3041` is broadcast (s:0x484d90).

A town does **not** refuse. MEASURED: a cape put on in a town, and while sitting.

**Refusal codes** (`0xB516 {u8 2, u16 code}` to the requester only, via
s:0x4e7250; texts READ in the client c:0x891250, written to the system lines via
c:0x7781b0):

| Code | When (s:0x51ba30) | Key | English |
|---|---|---|---|
| 0x8006 | cape now 0, asked for a team | UIIT_MGS_ERR_FRPVP_ON | Cannot enter Free PvP mode right now. |
| 0x8007 | a job item in slot 8 | UIIT_MGS_ERR_FRPVP_JOB_STATE | Cannot enter Free PvP mode while in Job mode. |
| 0x8008 | cape on, asked for 0 | UIIT_MGS_ERR_FRPVP_OFF | Cannot exit Free PvP mode right now. (MEASURED) |
| 0x800a | cape on, asked for another team; also cape 0 asked for 0 | UIIT_MGS_ERR_FRPVP_CHANGE_TEAM | Cannot change teams right now. |

The client also knows 0x8009 UIIT_MGS_ERR_FRPVP_OFF_CANCEL "You have exited the
Free PvP mode." and 0x800b UIIT_MGS_ERR_FRPVP_CANCEL_CHANGE_TEAM "Team change
cancelled." in the same switch. The server was not seen sending them as
`0xB516` codes: the cancel tells `0x3042` instead (below). UIIT_MGS_ERR_FRPVP_DURING_CHANGE
"Cannot take this action while entering/exiting Free PvP mode." is the refusal
other actions give during the 10 s (server sites s:0x493229, s:0x49b40a,
s:0x49bb8f; INFERRED which actions).

**Completion** (READ AJStateChanger s:0x4f0c90 → s:0x4f0e90): writes
**pc+0x21ec = cape** and broadcasts `0xB516 {1, uid, cape}`. The cape byte's only
writers are s:0x4f0e9d and the object's init s:0x4debe7, which sets it to 0.

**Cancel** (READ s:0x4e0c60(obj, 0)): removes job 0xe. If time was left, it
broadcasts **`0x3042 {u32 uid, u8 2}`**; then chardata+0x13 = 0. It runs in
three cases:

- (a) the player asks for 0 during a change (MEASURED: team change to gray, then
  Cancel 3.1 s later → `0x3042 {uid, 2}`, system line "Team change cancelled.",
  the team stays as it was);
- (b) the player is hit (s:0x4e1df0, which first sets the battle state);
- (c) the other callers: s:0x406325, 0x4b0fe4, 0x4b21d5, 0x4e2825, 0x50f85b,
  0x524a60, 0x524c14, 0x593e90. Round 897 READ: s:0x4e0c60(.,0) clears either
  kind of change (chardata+0x13 is shared with the job suit's, value 1, and
  the cape's, value 2) and tells `0x3042 {uid, +0x14}`; s:0x4b0fe4 is the
  movement request and s:0x50f85b a storage operation, so **a move and a
  storage operation cancel a cape change too** (MEASURED for the move: a
  click on the ground 3.3 s into the change sent `0x7021`, answered
  `0x3042 {uid, 2}` 53 ms later, the cape unchanged; OpenSRO: the job
  change's cancel in `destmove.go`; the storage site is not wired, OPEN).
  MEASURED: Cancel clicked with no cape and no change sends nothing. The rest stay OPEN (INFERRED teleport, death, logout); OpenSRO
  cancels at a death and drops the cape at a warp or logout.

On `0x3042` kind 2 the client (READ c:0x8825d0) prints FRPVP_ON_CANCEL "Free PvP
mode change aborted.", FRPVP_CANCEL_CHANGE_TEAM or FRPVP_OFF_CANCEL, depending on
what was pending. It also clears the timers 0x1b..0x1f.

**What the player sees** (MEASURED; READ c:0x8822c0, c:0x891250):

- During the 10 s: a glowing crossed-swords effect in the team's colour over the
  character, effects 0x80000031..0x80000035 (SYSTEM_FREEPVP_CHANGE_RED..YELLOW),
  and a timer of kind 0x1b..0x1f (c:0x779680), only for the player himself.
- Afterwards, **a crossed-swords mark in the team colour floats above the name**
  (effects 0x8000002c..0x80000030, SYSTEM_FREEPVP_RED..YELLOW). It is the same
  over every player (round 900): READ c:0x891250 starts it through FUN_009cf960 for
  the player himself (c:0x8914fa..0x891b72) and for another body (c:0x891d5b..
  0x891d9f) alike, and FUN_009cf960 -> FUN_00a54020 -> FUN_00a53850 takes no size.
  The row puts `res\etc\freebattle_<team>_keep.bsr` at the `*` point (20 x Size x
  0.5, 20 for a player) + (0, 10, 0); its one particle entry plays
  `system\freebattle_<team>_keep.efp`, whose header scale is 0.3 (MEASURED) and
  which the client applies (READ: EFP_FORMAT.md, the header f32): 30-unit plates
  drawn 9 units wide, their centre (0, 20, 0) x 0.3 above that point, 36 units over
  the feet. It is a world object, so it shrinks with distance. Cape 0 or 0xff removes it (effects 0x8000001e / 0x80000028,
  depending on flag bits). **There is no cape model on the body.**
- The window's row stays ticked. The action icon shows the "off" form while the
  window is open.

**Not kept** (READ, MEASURED): the cape is not saved. It is pc+0x21ec, set to 0
at the object's init, and no DB column holds it. MEASURED: after a teleport the
cape was 0 (a new red request was accepted with the full 10 s), the mark was gone
and the window had closed. INFERRED: the same after a relog. OPEN: after a death
(no writer on the death path was found, so INFERRED it stays).

**In the spawn** (MEASURED): the cape byte is row 4 of the player spawn record
(`pc_spawn.md`; s:0x4e5a3d; the client's slot 22 → +0x824). A red player in view
spawned with 1 there.

### 1.2 Path B: the cape items, "PvP Suit" (wearable; sets no team)

- **Data (READ):** ITEM_CH_M_FRPVP_VOUCHER_A..E and ITEM_CH_F_FRPVP_VOUCHER_A..E,
  TypeID 3/1/7/5, required level 10, Service 1. Names: Blue Dragon Cape (A),
  White Tiger Cape (B), Jujak Cape (C), Hyunmu Cape (D), Prodigy Cape (E). Models
  `item\china\man_item\frpvp_voucher_*.bsr`. ITEM_ETC_FRPVP_VOUCHER_A..E has
  Service 0.
- **Tooltip (MEASURED):** "Jujak Cape (+1) / Sort of item: PvP Suit / You will
  belong to the Jujak Army when this is equipped into the event slot. You will be
  an enemy to other armies. / Required level 10 / Male".
- **Wearing it (MEASURED):** dragged into equipment slot 8 (the job slot), it
  equips with an ordinary item move (`0xB034 {1, 0, from, 8, ...}`). A red cloak
  model appears on the body; others see it, since it is in the spawn's item
  list. **No `0x7516`, `0x3041` or `0xB516` follows, no mark appears, and the
  team does not change.** With it worn, the window path set red as usual.
- **Server code (READ):** no code path reads these items for the cape. The cape
  byte's only writers are the two above, and the server binary has no use of the
  item-system codes the client knows: 0x1877 CANT_DETACH_FREEBATTLEITEM_IN_BATTLESTATE
  (c:0x7b91b2), 0x18b9, COSPETERR_UNSUMMON_FREEBATTLE (c:0x6ad2a9) and
  GUILD_SOLDIER_FREEPK (c:0x7b9499).
- **What already exists:** an OpenSRO gate rule refuses entry while one is worn
  (ENTER_LIMIT_CONDITION_FRPVP_VOUCHER_TAKE_OFF → 0x1c2b, `gameworld/enter.go`),
  and `equipment/rules.go` places them in slot 8.

**Conclusion:** the "PvP Suit" is an item-based team system whose text and
items are in the data, but whose server half is not in this game version. It is
a costume that does nothing for PvP. **Do not build it as the cape path.**
Stage 2 may let the items be worn as the costume they are (decision D2).

### 1.3 Path C: the job suit's PvP (separate, already built)

Job PvP (round 802, `jobs.md` "Job PvP") is its own system: suit opposition at
s:0x4eb620, using the same `0x3041` opcode with sub-kind 2. It sets no cape. The
cape window is refused while in a job state (0x8007 on the server,
FRPVP_JOB_STATE on the client), and job items cannot be worn by murderers
(JOBITEM_WEAR_ERR_CHAO "Murderer status users cannot equip job items.").

### 1.4 Path D: no command, NPC or other packet

The game server has no other writer of pc+0x21ec (READ: only s:0x4f0e9d and
s:0x4debe7). No GM command, NPC or quest sets the cape. The siege and event
checks in 1.1 only *refuse*. The fortress war's own team byte (pc_spawn row 32,
+0x81d, the client's c:0x9de780 first test) is a separate field.

---

## 2. Who may hit whom

### 2.1 The server's rule: CGObjPC::vslot_394 (s:0x5293a0), a player target, in order (READ)

1. No target → 0x3006. A COS target is judged by its owner (+0x1cd8). s:0x5291d0
   runs for both.
2. s:0x5291d0 refuses in these cases:
   - null, self, dead, vslot 0x43c, or a TID → 0x3006;
   - attacker or target body-type 2/3/4, or a target 7/6 → 0x3020 / 0x3009;
   - the fortress team byte: FUN_004959d0 && team != 5 && same team → 0x3020.
3. Own COS (s:0x4a8200) → 0x3006.
4. No region → 0x3009.
5. Either side's region has IsBattleField (region+0x10 → +2) == 0, i.e. a town →
   **0x3018** ITS_NOT_A_BATTLE_FIELD.
6. Same party (PartyID s:0x4ea280) → **0x3022** CANT_ATTACK_PARTY_MEMBER.
7. The target's relation-map test (s:0x4f14d0) → 0x3009.
8. **The cape rule, s:0x4eb320(0)** (esi target, edi attacker): both pc+0x21ec
   are non-zero **and** (they differ **or** either is 5, yellow) → **allowed**.
   - Same team (not yellow): not allowed here; it falls through to the murder
     rules below (INFERRED: an Alt-forced hit on a teammate is a PK).
9. The caravan rule s:0x52b760 (existing, `jobs.AttackCode`).
10. Guild war s:0x4eb390 → allowed (round 844).
11. The PK-off byte, CMainProcess+0x42404 → **0x3025** PK_PROHIBITED. OpenSRO
    currently ends here for everyone who is not job-opposed or at war.
12. Job opposition s:0x4eb620 → allowed (round 802).
13. Secondary target of an area skill (flags & 2), attacker PvP state 0, target
    state 1 → silent refusal.
14. s:0x4eb590 (INFERRED: a game-world / instance test) → allowed if
    pc+0x2178 == 0; else job opposition → 0x3019.
15. The attacker's relation map (pc+0x2030) holds the target's uid → **allowed**
    (a fight already going; s:0x4b3d50 / s:0x4f4550).
16. flags & 1 → silent refusal (INFERRED: an area skill's other targets never
    start a PK).
17. Attacker level < 20 → **0x3016**; target level < 20 → **0x3017**.
18. Attacker PKPenaltyPoint >= 200000 → **0x3015**
    (UIIT_MSG_SKILL_USE_FAIL_TOTAL_PKLIMIT_EXCEEDED "Cannot attack the opponent
    due to high murderer reputation.").
19. DailyPK >= 15 → **0x3014** (UIIT_MSG_SKILL_USE_FAIL_DAILY_PKLIMIT_EXCEEDED
    "Cannot attack first because you have exceeded the daily cumulative PK(15
    point)limit.").
20. Otherwise **allowed: a murder attack** (it starts the assaulter state, 3.1).

### 2.2 The client: when a click attacks (READ c:0x9de780 IsEnemy, c:0x792f00; MEASURED)

- **Two cape enemies** (both caped, not 0xff, and different, or the other is
  yellow) are enemies without Alt. MEASURED: the first click selects
  (`0x7045`), the second attacks (`0x7074 {1, 1, 1, uid}`), as on a monster.
- **One side without a cape:** the click only selects (MEASURED: two clicks,
  two selections, no attack). **Alt + click** attacks at once (MEASURED: select
  and attack in the same millisecond).
  - The hint text: "[Guide] Press [Alt] key + [left click] then you can attack
    another player by force."
  - The attack request is the same bytes with or without Alt (MEASURED). The
    server judges by 2.1 alone.
- A cape does not protect from a murder attack. MEASURED: a caped player
  Alt-attacked an uncaped one, and the murder path ran (3.1).
- Two players who both wear a suit, the party, the fortress team and the hostile
  guild work as now (`JobPvpNet.is_enemy`, round 802 / 844). The cape test sits
  after the job and fortress tests and before the both-suits test
  (c:0x9de780 → FUN_009db210 = +0x824).

### 2.3 Name colours (READ c:0x9cfd50; MEASURED pink)

| Player | Colour |
|---|---|
| PvP state 0 | white 0xffffffff (existing) |
| PvP state 1, assaulter | **0xffff58fe**, pink (MEASURED on both clients) |
| PvP state 2, murderer | **0xffff6262**, red |
| A cape enemy outside the party | 0xffff6262 (INFERRED: the bVar1 branch → LAB_009d01cc) |
| A job enemy, a hostile guild | 0xffff6262 (existing) |

---

### 2.4 Attack pets in PvP (round 899; READ)

- **The client** (c:0x8a5fd0): when the owner's offensive action begins
  (0x3000 / 0x3002), each of its own attack pets in attack mode
  (+0x163a8 == 1) with no target (+0x163cc == 0) is sent
  `0x70C5 {u32 pet, u8 2, u32 target}`. Nothing limits the target to a
  monster: a player or a COS the owner attacks is sent too.
- **The server**: the COS who-may-hit-whom is s:0x528f40 (every COS vtable
  but the captured one's s:0x529760 and vtable 0xaf40fc's s:0x4a66c0). It
  refuses 0x3006 without an owner (cos+0x1cd8), and 0x3020 for body types
  2 / 3 / 4 and the fortress's same-team case. Otherwise it runs the
  **owner's** s:0x5293a0 (2.1) against the target, and a refusal goes back
  as `0xB0C5 {2, 2, u16 code}`.
- So an attack pet joins its owner against any target the owner may hit (an
  opposing cape, a murder, job PvP, a guild war). It is refused exactly where
  the owner would be (one team, a party member, a town, ...). It does not
  defend on its own: it takes the owner's target. The killer of a COS's blow
  is its owner (s:0x4e6590, 4.1).
- **OpenSRO (cospvp.go, World3D `_pets_join_pvp`)**. The client sends the
  pet at the target when the owner's swing or hostile cast at a player or a
  COS goes out. The server runs `pvpRefusal` (the owner's vslot_394) at the
  command and again at each blow, and drops the target on a refusal. The
  blow is booked to the owner (battle state, PK books, death cause), and
  `OpPlayerStruck` names the pet's uid as the striker, so the client plays
  the pet's attack clip. OURS:
  - `0x70C5` carries a fifth byte, the target's kind (3 a character, 4 a
    COS, as `OpAttack`'s), because OpenSRO's monster and character ids share
    one range.
  - The refusal carries the pet's uid after the code (the client's
    `decode_command_ack`).
  - The blow is the pet's skill damage (as on a monster) against the
    player's armour, mitigation, block and critical evasion (`pvpStrike`'s
    defender side). The engine's own path for a COS striking a player was
    not traced.

## 3. Murder (PK)

### 3.1 The states (READ; MEASURED kind 7)

PvP state is chardata+0xc: 0 NEUTRAL, 1 ASSAULTER, 2 MURDERER (`character_state.md`).
The setter is s:0x4e2940. It writes the byte, broadcasts **`0x30BF {u32 uid, u8 7,
u8 state}`**, and then runs s:0x4fc880(2) and s:0x656500.

- **Becoming an assaulter** (s:0x4e25c0, on each landed blow; attacker eax):
  - same party: only the relation entry is refreshed;
  - otherwise s:0x4e2260 runs on both sides, then s:0x4e2730;
  - if s:0x4e23e0(0) == 0 and the blow counts (and s:0x4eb590 == 0 or the
    target's map is not empty), the target's uid goes into the attacker's
    relation map pc+0x2030 with **20**, and an attacker in state 0 → **1**.
  - MEASURED: Alt-attack on an uncaped player → `0x30BF {attacker, 7, 1}` at
    the first blow, with `{.., 8, 1}` (battle) for both.
  - MEASURED: cape-against-cape blows send no kind 7.
- **The victim's side** (s:0x4e1df0, on being hit): if the victim is in state 1
  and the attacker is a player, the attacker goes into the victim's map with 20.
  So two assaulters may answer each other.
  - Round 897 READ s:0x4e23e0: with type 0x10 (no cape, job or war tie) and
    param_3 0 it returns "the target is a murderer" when both levels are above
    19; the cape, job and guild-war types return their own enemy tests. So a
    hit on a murderer is lawful (no assaulter state), and a state-0 victim who
    hits back at an assaulter (not a murderer) is making a murder attack of his
    own unless 2.1 step 15 already lets him (he holds the attacker in his map).
- **Decay** (READ CGObjPC::PeriodicUpdate s:0x52aa90, once a second, INFERRED
  from the measured times):
  - every entry of the map loses 1; an entry at 0 is removed; an entry for a
    party member is zeroed;
  - when the map is down to one entry at 1, the state becomes 0, or 2 if
    PKPenaltyPoint > 0.
  - MEASURED: the assaulter state cleared 18.0 s after the last blow.
  - The battle state (pc+0x203c = 20, the same tick; `jobsuit.go`
    battleSeconds) cleared after 19.5-20.0 s: `0x30BF {uid, 8, 0}` for each
    side.
- **Login** (s:0x4e1120): PKPenaltyPoint < 1 → state 0 (1 if the map is not
  empty), else 2.
- **Revive** (round 897 READ GObjPC::Revive s:0x4df290): an assaulter's map is
  emptied (each held player loses the reverse entry, s:0x4e2570) and he is
  state 0 again; a murderer's map is emptied and he stays 2.

### 3.2 The counters (READ; columns of _Char: DailyPK u8 +0xb0, TotalPK i16 +0xb2, PKPenaltyPoint i32 +0xb4)

| Counter | Setter | Range | Sent as |
|---|---|---|---|
| PKPenaltyPoint | s:0x4eae70(delta) | clamped 0..200000 | **`0x30CD {i32}`** to the player |
| DailyPK | s:0x4eb140(delta) | 0..15 | **`0x30CE {u8}`** |
| TotalPK | s:0x4eafd0 | 0..15 | **`0x30D3 {i16}`** |

- s:0x4eae70 also sets the state: a result > 0 → 2. A result of 0 → 1 if the
  map is not empty, else 0 (unless dead).
- **Only on a result of 0** (round 945 READ: `cmp [chardata+0xb4],0; jne` at
  s:0x4eaed0 goes straight to the state 2 and the 0x30CD for a positive
  result), if TotalPK > 0 (s:0x4eaf04), it starts the timed job
  s:0x655be0(2, 0, 172800, ...) (s:0x4eaf42), the
  **PenaltyKeeper** (CTJ_PenaltyKeeper s:0x4eb080). So a murder starts no
  keeper; it starts when the penalty has been worked off. TotalPK's own setter
  s:0x4eafd0 clamps, stores and sends `0x30D3`, and starts nothing. Round 897 READ
  (CTJ_PenaltyKeeper::Tick s:0x652080, s:0x6523f0): the 172800 is counted down
  by the PC's one-second update, so it is **172800 seconds online** (48 h); at 0
  it lowers **TotalPK by 1** (s:0x4eafd0(-1), `0x30D3`), not to 0, and counts
  again while TotalPK stays above 0. The penalty is not touched.
- At login (s:0x4e1120, round 945 READ) a penalty is the murderer state and no
  keeper is looked for. With no penalty and TotalPK > 0 the keeper must exist
  (s:0x656570 looks for job kind 2); when it does not, the server logs "record
  empty", sets the penalty to **1** (s:0x4e123b `mov ecx,1`, s:0x4f95a0) and
  the state 2, so the next monster kill ends that penalty and starts the
  keeper. OpenSRO gives such a character a new keeper instead (OURS). Whether
  a second s:0x655be0 insert while a keeper runs restarts it is OPEN; OpenSRO
  lets the running one go on.
- DailyPK (round 897 READ CMainProcess s:0x413fb0 → s:0x4eb200) goes back to 0
  for every player in the world when the server's local calendar day changes
  (midnight). OPEN: a player offline at midnight (OpenSRO: reset at the next
  midnight he is online for).
- Client texts: UIIT_TOOLTIP_PK_DAY "Daily PK %d / %d", PK_TOTAL "PK total %d / %d",
  PK_PENALTY_TIME "Murderer level %d (%d level)". The player mini-info's PK control
  is id 50 (`player_mini_info.md`).

### 3.3 Killing as an assaulter: the kill credit (READ s:0x4e1f60, cause 3)

If the killer's PvP state (vslot 0x108) > 0 and s:0x4eb590 == 0:

- TotalPK += 1;
- PKPenaltyPoint += **((TotalPK + 1) / 2) × 1200** (s:0x4e2018..0x4e2032, with
  the new TotalPK): the first kill 1200, the second 1200, the third 2400;
- DailyPK += **1**, or **1 + 2 × floor(gap / 5)** when the killer is `gap` levels
  above the victim (s:0x4e2037..0x4e2081; INFERRED that the other object is the
  victim).

A killer in state 0 gets none of this. That is a kill while defending, or on a
target he held in his map without having become pink (INFERRED).

### 3.4 Working the penalty off (READ)

- A monster kill by a player with penalty > 0 (s:0x4eb6b0, from s:0x4c436f and
  the gold pet s:0x4d68aa) lowers it by an amount set by the level gap (monster
  minus player, s:0x40fe90):

  | Gap | Penalty lowered by |
  |---|---|
  | > 3 | 10 |
  | 1..3 | 7 |
  | -3..0 | 5 |
  | -6..-4 | 3 |
  | < -6 | 1 |

- A murderer's death (OnDeath tail s:0x4e6cd7..0x4e6d30) lowers it too:
  - by a monster (cause 4): penalty −= **600**;
  - by a player (cause 3): −= **200** (if > 0);
  - DailyPK −= 1 if > 0 (causes 3 and 4).

### 3.5 What a murderer may not do (READ texts; existing docs)

- the return and reverse return scrolls: 0x1875 (READ FUN_004a00c0 /
  FUN_004a0380, after the 0x18f5, 0x187a, 0x185f and 0x185d tests and before
  the cart's 0x185e);
- open a stall: 0x3c39 (`stall.md`, `session.stallMurderer`);
- summon a ride: 0x1876 MURDERER_CANT_SUMMON_VEHICLE (round 897 READ
  CGItemExpendable::vslot_307 s:0x49bf1a: the summoned row's TypeID4 1; a
  transport, TypeID4 2, is not refused);
- for a murderer owner's growth pet, the EXP loss factors are ×300 / 6 %
  on a monster kill and ×100 / 2 % on a player kill (s:0x4d6c80).
  Other owners use ×100 / 2 % and ×20 / 0.4 % respectively. See
  `cos.DeathExpLoss` for the level cap and rounding.
- a resurrection scroll gives a murderer half its EXP back (s:0x49ff20);
- wear job items: JOBITEM_WEAR_ERR_CHAO is the client's only (round 897: the
  server has no use of 0x18a1; vslot_302's 0x18a3 is the fortress test);
- teleport rules of type 3 (`teleport/rules.go` ErrPvPState 0x1c19; since
  round 897 the real state);
- the Forgotten World / flag war gates: FLAGWAR_GAME_JOB_NOT_ENTER 0x1c2b "Cannot
  enter while in Free PvP mode or wearing Job outfit.".

OPEN: whether guards or NPCs react to murderers (no code path found).

---

## 4. Death in PvP

### 4.1 The death cause (READ ResolveDeathCause s:0x4e6590; victim ecx, killer eax)

| Cause | Condition |
|---|---|
| 6 | fortress war zone during a war |
| **2** | event worlds (0xd6a9f4 after 10000 ms, 0xd6a9fc), **or a player killer (a COS counts as its owner) who is a cape enemy, s:0x4eb320(1)** |
| 1 | both in job suits and opposed (round 802) |
| 5 | guild war (round 844) |
| **3** | any other player kill (PK) |
| 1 | a monster kill when the victim's job is hunted |
| 4 | any other monster kill |

OURS (round 1007). The hit that empties a positive HP pool owns the
death cause. Concurrent hits wait for the pending HP writes before
settling a death. They cannot replace the killer by finding zero first.
When a skill spends the last HP without killing the caster, the next
damaging hit can still settle the death.

### 4.2 What each costs (READ dispatcher s:0x4e6ec0, table s:0x4e6f14)

- **Cause 2, a cape death: nothing.** No exp or SP loss, no drop, no counters,
  and no kill credit (s:0x4e1f60 has no cause-2 branch). The resurrect request
  (GObjPC_HandleResurrectMsg_053) revives a cause-2 death **in place** whatever
  the option and the level.
- Causes 3, 4 and 5: GObjPC_OnDeath s:0x4e6980.
  - **Victim level > 10, killed by a player:** exp loss = the level's exp unit
    (leveldata +0x1cb0 → +0x1c) × **20**; a murderer victim × **100** and **20 SP**.
  - **Killed by a monster:** × 100; a murderer victim × **300** and **60 SP**.
  - The loss is clamped, then the premium parameter is taken off. SP comes from
    RemainSkillPoint (+0x80) via vslot 0x174, with the text
    UIIT_MSG_JSERR_SINCE_YOU_DIE_IN_MURDERER_SP_DEPRIVED_BY_SERVER "[%u]of Skill
    Exp. is lost.".
  - OpenSRO already has the four multipliers
    (`leveldata.DeathPenaltyKilledBy*`, round 874) but only uses the unflagged
    two.
  - **The killer** (a player) is paid vslot 0x694(Formula_MonsterExpReward(victim)),
    **doubled when the victim was a murderer** (not in a war death).
  - **Item drop:** RandomSelectNonEmptySlotForDeathPenalty, with the chance from
    the penalty (s:0x4e6930). **OURS: off** (the user's standing decision):

    | Penalty | Chance (rand()%101 <= chance) |
    |---|---|
    | < 1 | 5 % |
    | < 4000 | 30 % |
    | < 15000 | 50 % |
    | < 30000 | 70 % |
    | else | 100 % |

  - Then the penalty and DailyPK changes of 3.4.
- Cause 1: the job death (round 802). Cause 6: s:0x4e6d60 (fortress).
- Resurrection: round 864's free resurrection stays (OURS), murderers included.

---

## 5. Damage and skills in PvP

- The blow itself: OpenSRO's job PvP already strikes a player through the cast's
  own pipeline, with the defender's armour, parry, block and evasion
  (`jobpvp.go`, as the engine's Combat_ResolveDamage takes any object). No
  separate PvP damage factor was found in the paths read. **OPEN:** a full pass
  of Combat_ResolveDamage for a player-against-player factor.
- Area skills (READ 2.1 steps 13 and 16): an area skill's other targets are
  never the start of a PK, but they **do** hit cape enemies, players already in
  the attacker's map, guild-war enemies and job enemies (the earlier ALLOW
  steps). OpenSRO's job PvP strikes the primary target only. **OURS, disclosed**
  in `jobpvp.go`; decision D9.
- Knockdown, knockback, the imbue's add and the skill's states on players: OURS
  off in job PvP (`jobpvp.go`), same decision.
- Being hit cancels a pending cape change (s:0x4e1df0, READ) and sets the
  battle state for 20 s (both sides, MEASURED).

---

## 6. The wire, in one place

| Opcode | Dir | Body | Status in OpenSRO |
|---|---|---|---|
| 0x7516 | C>S | u8 cape (0..5) | new |
| 0xB516 | S>C | u8 1, u32 uid, u8 cape — or — u8 2, u16 code | new |
| 0x3041 | S>C | u32 uid, u8 2, u8 1 (cape), u8 10 | exists for sub 2 (`jobsuit.go` stripFrame); add sub 1 |
| 0x3042 | S>C | u32 uid, u8 2 (cape) | exists for kind 0 (job); add kind 2 |
| 0x30BF | S>C | u32 uid, u8 7, u8 PvP state | `motion.go` OpStateChange exists; kind 7 new |
| 0x30BF | S>C | u32 uid, u8 8, u8 battle (0/1) | OURS-off today (`jobsuit.go`) |
| 0x30CD | S>C | i32 PKPenaltyPoint | new |
| 0x30CE | S>C | u8 DailyPK | new |
| 0x30D3 | S>C | i16 TotalPK | new |
| spawn row 4 | S>C | u8 PVP cape | `pcspawn.PVPCape` written 0 today |
| spawn row 23 | S>C | u8 PvP state | `pcspawn.PVPState` written 0 today |
| spawn row 25 | S>C | u8 battle state | `pcspawn.BattleState` written 0 today |
| OpAttack / OpUseSkill | C>S | OURS, `[u8 kind]` 3 a character | exists (round 802) |
| OpPlayerStruck 0x0118 | S>C | OURS | exists |
| attack refusal | S>C | OURS OpAttackResult with a UIIT_ key | exists; add 0x3014 / 0x3015 / 0x3019 keys |

The uid on these is the character's low 32 bits, as in `jobsuit.go` and `motion.go`.

---

## 7. What OpenSRO already has, and where each piece hooks in

| Piece | File (lines) | State |
|---|---|---|
| Attack rule | `server/internal/jobs/pvp.go` AttackCode (~120 of 2068 in the package) | town, party, caravan, job, war; ends in 0x3025 |
| PvP strike | `server/internal/session/jobpvp.go` (~830) | resolve, refusal text, strike, keep-up, death cause, job kill credit |
| 10-s change, battle state | `server/internal/session/jobsuit.go` (~500) | 0x3041 sub 2 / 0x3042, cancel on a blow (markBattle), battleSeconds 20 |
| Player death | `server/internal/session/monsterstrike.go` finishKill (~858) | takeDeathCause; job / monster / player multipliers |
| Death penalty table | `server/internal/leveldata/leveldata.go` | four multipliers, flagged unused |
| Spawn record | `server/internal/pcspawn/pcspawn.go` (420), `session/pcrecord.go` (387) | PVPCape / PVPState / BattleState written 0 |
| State broadcast | `server/internal/session/motion.go` OpStateChange 0x30BF | kinds 1, 4 |
| Murderer gates | `session/stall.go` stallMurderer, `teleport/rules.go` ErrPvPState | stand-ins (neutral) |
| Character columns | `server/internal/character/sqlstore.go` (ALTER TABLE ... ADD COLUMN IF NOT EXISTS) | no PK columns |
| Client enemy test | `client/scripts/net/job_pvp_net.gd` (162) is_enemy / player_click / enemy_name; `World3D.gd` _player_is_enemy (~15498), _click_player | job, Alt, hostile guild; the cape branch "never in OpenSRO" |
| Client name colour | `World3D.gd` (~10650, ~11408) | white, job enemy, hostile guild |
| Client action 1017 | `client/scripts/world/action_commands.gd` (142) "Free PvP is not available yet on this server."; `ui/hud/hud_action_pane.gd` (171) 0x54/0x55 swap noted | stub |
| Client 10-s bar | `client/scripts/world/strip_bars.gd` (74), `net/job_net.gd` (195) decode_strip_start | sub 2 only |
| Client spawn | `client/scripts/net/user_spawn.gd` (416) | reads and drops cape, PvP state, battle state |
| Client 0x30BF | `net/net_client.gd` state_changed (kind 1, 4) | no kind 7 / 8 |

---

## 8. SERVER build checklist

1. **The cape on the session.** Per character: cape byte (0..5), pending change
   {target, due}, not saved (cleared at a new world object: login, teleport,
   zone change, the existing `forgetJobMode`-style cleanup). Hook: new
   `server/internal/session/freepvp.go` and a small `server/internal/pvp`
   package for the pure rules.
2. **The 0x7516 handler**, with 1.1's checks in order. Steps 5 (slot-8 job item →
   0x8007), 7 (`inBattle` → 0x8008 / 0x8006 / 0x800a by s:0x51ba30's choice), 8
   (stall, exchange, NPC talk), and 9-11 (siege, event world, transport,
   teleport) use the existing state helpers (`inJobMode`, `inBattle`, stall,
   exchange, `ownsTransport`, scroll). A town does not refuse.
3. **The 10-s change** (reuse `jobsuit.go`'s change timer): `0x3041 {uid, 2, 1, 10}`
   to self and the view (`sendAboutPlayerPacket(..., true, ...)`). After 10.0 s,
   set the cape and send `0xB516 {1, uid, cape}` to self and the view.
4. **Cancel:** a 0 request during a change, a blow taken (`markBattle` already
   cancels a job change: extend it to the cape change), teleport, death, logout →
   `0x3042 {uid, 2}`; the cape keeps its old value.
5. **The spawn:** `pcspawn.PVPCape` = the cape (row 4), `PVPState` (row 23),
   `BattleState` (row 25) in `pcrecord.go`.
6. **The cape rule in `jobs.AttackCode`:** add the cape field to `Fighter`.
   After the party test and before the caravan rule: both non-zero and (different
   or either 5) → 0. COS targets use the owner (already done).
7. **The murder path replaces the final 0x3025.** After job/war:
   - area → silent;
   - the attacker's relation map holds the target → 0;
   - level < 20 → 0x3016 / 0x3017;
   - penalty >= 200000 → 0x3015;
   - DailyPK >= 15 → 0x3014;
   - else 0 (a murder attack).

   Keep 0x3025 behind a server flag (decision D4). The client texts for the new
   codes go in `pvpRefusalText`.
8. **The relation map and the assaulter state:** on each landed PvP blow (the
   `pvpApply` path), run 3.1. Insert/refresh 20 for the target in the attacker's
   map; an attacker in state 0 becomes 1 → `0x30BF {uid, 7, 1}` to self and
   view. A victim in state 1 adds the attacker to his own map. Same party:
   refresh only.
9. **The 1-Hz tick** (with the battle state's): decay the maps, end the state as
   3.1 says (→ 0 or 2), and send `0x30BF` kind 7.
10. **The counters:** columns `daily_pk SMALLINT`, `total_pk SMALLINT`,
    `pk_penalty INTEGER` (ALTER TABLE ... ADD COLUMN IF NOT EXISTS in
    `character/sqlstore.go`), loaded at login. The state at login follows
    s:0x4e1120. Send `0x30CD`, `0x30CE` and `0x30D3` at login and on each change.
11. **The kill credit for cause 3** (beside `jobKillCredit`): if the killer's
    state > 0, TotalPK +1, penalty + ((TotalPK + 1) / 2) × 1200, and DailyPK by
    3.3.
12. **The death cause** in the PvP strike's death: cape enemies → 2 (no penalty
    at all). A player kill that is not job, war or cape → 3. The
    `monsterstrike.go` finishKill applies these:
    - victim murderer: × 100 and 20 SP by a player, × 300 and 60 SP by a
      monster (the flagged multipliers already exist);
    - the penalty / DailyPK tail of 3.4;
    - the killer's exp (doubled for a murderer victim).

    **No item drop (OURS).**
13. **Working the penalty off:** the monster kill credit runs s:0x4eb6b0's
    table when the killer's penalty > 0.
14. **The PenaltyKeeper and the daily reset:** a timer from the moment the
    penalty comes to 0 with TotalPK > 0 (round 945's correction: not from the
    murder) that lowers TotalPK by 1 after 172800 online seconds and
    starts again while TotalPK > 0 (round 897's correction of "zeroes"), plus
    DailyPK's reset at the server's local midnight.
15. **Murderer gates:** use the real PvP state in `teleport.CheckRestrictions`
    (both callers), `stallMurderer`, the return scrolls (0x1875), the ride
    summon (0x1876). Round 897: the dimensional gate is a teleport link (type 3
    rules), and the job-item equip has no server test.

Round 897 built 1-17 (`session/freepvp.go`, `session/pk.go`, `internal/pvp`,
`jobs.AttackCodeWith`), with murder attacks behind `-player-killing` (env
OPENSRO_PLAYER_KILLING, default on). Columns `daily_pk`, `total_pk`,
`pk_penalty` and `pk_keeper` (the keeper's seconds left; OURS).
16. **Battle state broadcast** `0x30BF {uid, 8, 0/1}`: the original sends it.
    Optional, decision D8; the client draws nothing for it.
17. **Tests:** pure-rule tables for AttackCode (cape pairs, yellow, same team,
    party, town, murder limits), the 3.3 / 3.4 arithmetic, the 1.1 refusal
    order, the decay to 0 / 2, the death cause and costs, and "nothing drops".

## 9. CLIENT build checklist

1. **Action 1017:** a right click (and use from a quick slot) opens / closes the
   Free PvP Status window instead of the stub text. Swap the icon between
   `icon_cha_frpvp_on.ddj` (0x54) and `_off.ddj` (0x55) with the tooltips. Hooks:
   `world/action_commands.gd`, `ui/hud/hud_action_pane.gd`, `ui/action_wnd_data.gd`.
2. **The window** from `res_ui\frpvp.2dt` with `interface\frpvp\frpvp_button*.ddj`,
   left of the minimap: a collapse bar, five checkbox rows (red, gray, blue,
   white, yellow = 1..5), Cancel, and the six tooltips.
   - The ticked row follows the current cape.
   - Ticking the ticked row or Cancel sends 0.
   - The window closes when the cape is cleared by a teleport.
3. **Sending:** refuse locally when dead (UIIT_MGS_ERR_CHAR_DEATH_CANT_ANITHING)
   or in a job state (UIIT_MGS_ERR_FRPVP_JOB_STATE). Otherwise mark pending and
   send `0x7516 {u8}`. New `net/free_pvp_net.gd` (encode / decode).
4. **`0x3041` sub 1:** on self, the change effect in the target colour
   (SYSTEM_FREEPVP_CHANGE_RED..YELLOW) and a 10-s timer. Extend
   `JobNet.decode_strip_start` / `strip_bars.gd`, which today take sub 2 only.
5. **`0x3042` kind 2:** stop the effect and timer, then print FRPVP_ON_CANCEL,
   FRPVP_CANCEL_CHANGE_TEAM or FRPVP_OFF_CANCEL by what was pending.
6. **`0xB516`:**
   - {1, uid, cape}: set that player's cape, show or remove the overhead
     crossed-swords mark (SYSTEM_FREEPVP_RED..YELLOW; the same on self and
     others, round 900), and
     update the window and icon on self;
   - {2, code}: print the 0x8006..0x800b text on the system lines.
7. **The spawn:** keep `user_spawn.gd`'s cape, PvP state and battle state
   (today read and dropped). Draw the mark for a caped spawn.
8. **IsEnemy's cape branch** in `JobPvpNet.is_enemy`: both caped (not 0 / 0xff)
   and (different or the other is 5) → enemy without Alt. **Round 898
   correction:** both caped in the same team → **never** an enemy, Alt or not
   (READ c:0x9de780: the cape test is an else-if, so the both-suits, Alt and
   guild tests are not reached; MEASURED: Alt+click on a teammate attacked
   nothing, while Alt+click on an uncaped player attacked). Only when a side is
   uncaped do the both-suits test and Alt follow.
9. **The click:** a cape enemy is attacked on the second click like a monster.
   An uncaped player needs Alt (exists). `player_click`'s level rule applies
   (0x3016 below level 20). **Round 898:** a caped attacker skips the level
   rule (READ c:0x792f00: the attack goes when the own cape is neither 0xff nor
   0, or the level is above 0x13). MEASURED: the first click selects, the second
   attacks; in a town the server refuses with "Cannot attack in the safe zone."
   on the system line and the top banner.
10. **Name colours** (c:0x9cfd50): state 1 0xffff58fe, state 2 0xffff6262, a cape
    enemy outside the party 0xffff6262. Hook `World3D.gd` (~10650 / ~11408).
11. **`0x30BF` kind 7** in `net_client.gd` state_changed: store the PvP state per
    player and repaint the name. Kind 8: store only.
12. **`0x30CD` / `0x30CE` / `0x30D3`:** store; show "Daily PK %d / %d", "PK total %d / %d"
    and "Murderer level ..." in the player mini-info's PK control (id 50) and the
    character window's tooltip (OPEN: the limits shown; INFERRED 15 / 15).
    **Round 898 correction** (READ UI_PK c:0x7b60a0): the control (GDR_PMI_PK,
    `icon\etc\stwin_pk.ddj`) is hidden while DailyPK, TotalPK and the penalty are
    all 0, else shown. Its tooltip is two lines: UIIT_TOOLTIP_PK_DAY with
    (DailyPK, 15), then UIIT_TOOLTIP_PK_PENALTY_TIME "Murderer level %d (%d
    level)" with (penalty, TotalPK) -- the push order of the two swprintf_s
    calls. UIIT_TOOLTIP_PK_TOTAL is not used there.
13. **Refusal texts** for the new attack codes 0x3014, 0x3015 and 0x3019 through
    the existing OpAttackResult key path. Round 898 (READ c:0x7b8b40, category 4):
    0x3018, 0x3019, 0x3020..0x3024 also raise the warning banner (0x77b580)
    before the system line; MEASURED for 0x3018.
14. **The cape items** stay wearable in slot 8 as a costume (exists), with no
    team effect.
15. **Tests:** the encode / decode of 0x7516 / 0xB516 / 0x3041 sub 1 / 0x3042 kind 2;
    is_enemy with capes; name colours; and the window's state machine.

---

## 10. QA plan (stage 3)

Two test characters at level 20 or above, in a field region (not a town), with no
party, guild war or job suit.

**Scenario 1, a cape fight.**

1. A ticks red, B ticks blue. Each sees the change effect and a 10-s timer;
   after 10 s each has a crossed-swords mark in its colour, and each sees the
   other's.
2. A clicks B once (selects), then again: the blows land. Neither name turns
   pink and no PvP-state change is sent.
3. B presses Cancel: "Cannot exit Free PvP mode right now." (battle).
4. About 20 s after the last blow, Cancel works after 10 s and B's mark goes.
5. With both caped again, A kills B: B loses no exp, nothing drops, and no
   counter moves.
6. B resurrects free (round 864).

**Scenario 2, a murder.**

1. A caped (any colour), B uncaped. A clicks B twice: selection only.
2. A Alt+clicks B: the blow lands and A's name turns pink on both screens.
3. A stops: about 19 s after the last blow, A's name is white again.
4. A attacks again and kills B:
   - A turns red (murderer);
   - A's PK window shows penalty 1200, daily 1, total 1;
   - B loses the level's exp unit × 20;
   - nothing drops.
5. A then dies to a monster: A loses × 300 the unit and 60 SP, the penalty
   falls by 600, daily by 1, and nothing drops.
6. A's monster kills lower the penalty by 10/7/5/3/1.
7. A cannot open a stall or use a return scroll while red.

**Scenario 3, the refusals.**

1. In a town, ticking a colour works, but A cannot hit B: the
   not-a-battle-field refusal (0x3018).
2. A level-19 character Alt-clicks: "Cannot PK at your level." (0x3016).
3. Two players of the same party, both caped differently, are not enemies (party
   code).
4. Red against red is not hostile without Alt.
5. Yellow against yellow is hostile.
6. A team change red→gray cancelled after 3 s keeps red, with "Team change
   cancelled.".
7. A teleport while red clears the cape and the window.
8. Wearing a cape item changes no team.

---

## 11. Decisions for the user

| # | The original | Recommendation |
|---|---|---|
| D1 | The cape is set only by the Free PvP Status window (path A); 10-s wait; refused in battle; not saved | **Build path A as the original.** |
| D2 | The cape items ("PvP Suit") are wearable costumes in slot 8 and set no team | Keep them as costumes (as now). Do not invent an item-based team. |
| D3 | A cape fight's death costs nothing and pays nothing | Keep. |
| D4 | Murder (Alt-attack on an uncaped player ≥ 20 in a field) is on, with assaulter / murderer states, penalty points, daily / total counters | **Turn it on as the original** (the server flag stays for 0x3025). |
| D5 | A death drops items by the penalty (5..100 %) | **OURS: off** (the user's standing decision). |
| D6 | A PvP death costs exp (× 20; a murderer × 100 and 20 SP, × 300 and 60 SP by a monster); the killer is paid, doubled for a murderer victim | Keep the exp/SP loss and the pay as the original; free resurrection stays. |
| D7 | The PenaltyKeeper clears TotalPK and the penalty 172800 (INFERRED seconds) after TotalPK > 0; DailyPK resets daily | As the original once the unit is confirmed. Until then 48 h, disclosed. Round 897 (approved: as the original): READ, the keeper counts 172800 s of time online, then lowers TotalPK by 1 and starts again while TotalPK > 0; DailyPK clears at local midnight (the server's day). Built so; the unit is still not MEASURED. |
| D8 | The battle state is broadcast (`0x30BF` kind 8) | Optional: send it (it costs a message per fight). |
| D9 | Area skills hit cape enemies and players in the map; knockdown and states land on players | Lift job PvP's OURS limits for all PvP in a later round. Stage 2 keeps them, disclosed. |
| D10 | Murderer restrictions (scroll, stall, transport, gate, job items, teleport type 3) | Keep as the original. |

## 12. OPEN

- (Round 897: s:0x4e23e0, the keeper's unit and the reset hour are settled
  above.)
- The other callers of the cape cancel (s:0x4e0c60): s:0x406325, 0x4b21d5,
  0x4e2825, 0x524a60, 0x524c14, 0x593e90.
- Whether the cape survives death (INFERRED yes).
- DailyPK of a player offline at the server's midnight.
- Measured kill numbers (`0x30CD` / `0x30CE` / `0x30D3` values) and the murderer's
  colour on screen: READ only, the kill was not MEASURED.
- White = 4 (row order).
- ~~The cape enemy's name colour (INFERRED 0xffff6262).~~ Round 898: READ
  c:0x9cfd50 (a cape enemy outside the party with IsEnemy(0) → 0xffff6262; two
  players of one team skip the PvP-state colour) and MEASURED (a cape enemy's
  name red, a teammate's white, the own name white).
- ~~Round 898: how much larger the own mark is than another player's.~~ Round 900:
  it is not larger. READ c:0x891250 (one call, FUN_009cf960, for self and others)
  and MEASURED (two marks side by side at the same height on screen, each the
  same fraction of its body: about 0.3 of the body's height wide).
- Round 898: whether other players see a changing player's change effect
  (0x80000031..; READ: c:0x8822c0 starts it only on the player himself;
  MEASURED: the others see the bar).
- Any PvP damage factor in Combat_ResolveDamage.
- Whether guards react to murderers.
- Whether `0x3042` kind 2 goes to the view as well as the player (INFERRED yes,
  as `0x3041`).
