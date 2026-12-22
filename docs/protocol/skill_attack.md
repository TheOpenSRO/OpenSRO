# An attack skill, hit by hit (round 785)

What `Combat_ResolveDamage` (0x58e5f0; the loop 0x58ecf0..0x590616) does per target and per `mc`
hit, the chain, the imbue and the ammunition -- READ from `SR_GameServer.exe` in round 785
(objdump; `/var/tmp/r785-skill-srv/resolve.asm` on the RE box). Implemented in
`server/internal/session/skillhit.go`. Labels READ / MEASURED / INFERRED / OURS / OPEN.

## One hit, in the engine's order (READ)

1. **Critical** (damaging rows, RollChance tag 0x43): hitFlags 2 on a hit, else 1. The chance exists
   only for a physical blow (`att` value[0] & 4): `p + trunc(p x cr[1]/100) + cr[0]`
   where `p = trunc(p12)`. Divide by `1 + target p57/100` and truncate. **Magic never crits.**
2. hitFlags `|= 4` when the attacker is in HWAN (body mode 1); `|= 8` when the action's
   `[ctx+0xc] & 0x10` (OPEN).
3. Ignore-defence (PC on a non-PC, chance p188, tag 0x4d): `|= 0x20`.
4. Walls: kinds 7 / 8 (`skill_buffs.md`).
5. **Block** (damaging rows without `ck`, tag 0x42): chance `trunc(target p10) + trunc(p136..139 by type)`, divided
   by `1 + attacker p56/100` and truncated. Kind 2, no damage (unless the target's +0xd2c, OPEN).
   Both streaks use the caster's map keyed by the low 24 bits of the skill ID plus their tag
   (0x58ed76 and 0x58f0c1). A block does not undo the critical roll.
6. `ck` instant kill (tag 0x48) -> kind 0x86; no player row carries `ck` (MEASURED).
7. **Damage**: mitigation; `da`; `pdmg` or `lfst`; `atca`; the area share; a damaging row's 0 -> 1.
   A zero-damage row with states keeps 0 and sets hitFlags `|= 0x10` (effect only).
8. statusBits `|=` Combat_ApplyStatusEffects.
9. **Knockdown, then knockback** (both skipped when a wall took the hit).
10. Hate (below).
11. Death: the target's accumulated damage reaching its HP sets kind `|= 0x80`.

**There is no miss**: the only rolls are tags 0x43, 0x4d, 0x42, 0x48, 0x44, 0x45. Kind 8 is also a
void hit -- a later hit after the target fell in the same cast (0x5905ef).

## Knockdown `ko` (field +0x23c) -> hit kind 4 (READ 0x58fef0..0x590162)

- Needs: the row's `ko`; the target's characterdata **Knockdown** (col 81, RefObjChar +0x258) bit
  0; its motion state not already 8; a PC not sitting / changing motion / walled; the pair's +4
  byte 0.
- Chance (`FUN_0040fcb0`, ESI = ko[0]): `min(75, max(0, round(ko[1] x 2 ko[0] / (targetLevel +
  ko[0]))))` %, 75.0 the float at 0xb45de0. SKILL_CH_SWORD_KNOCKDOWN_A_01 is [19 50]: 50 % on a
  level-19 target.
- The target moves to `target + unit(horizontal, away from the attacker) x 20.0` (double
  0xb45ac8), truncated region-local, and goes to motion state 8 (KNOCKDOWN) for
  `(KO_RecoverTime (col 82) + the row's ActionDuration) / 1000 + 0.5` s (0xb45c68, 0xb45c50).
  RefObjChar's loader (0x6a58f0) makes a Knockdown with KO_RecoverTime 0 into 3000.
- MEASURED (the client's characterdata, monster rows): Knockdown 3 on 6,112, 0 on 724 (the fortress
  war monsters, structures, some uniques), 1 on 8, 2 on 6; KO_RecoverTime 3000 on 6,126.

## Knockback `kb` (field +0x254) -> hit kind 5 (READ 0x590164..0x590350)

- Needs the target's Knockdown bit 1, this hit not already kind 4, the pair's +4 byte 0.
- Chance RollChance(kb[0], tag 0x45): a raw percent, no level term, no cap.
- The target moves `kb[1]` units the same way, and goes to motion 16 (SKILL_KNOCKBACK) for 2.0 s
  (0xb46010).

## `da`, `atca`, `lfst`

- `da` (+0x240): when the target's motion state is 8 (knocked down), each mitigated half becomes
  `trunc(da[0] x half / 100)` -- the DOWNATTACK skills ([150] on 393 rows, [125] on 10, MEASURED).
- `atca` (+0x3bc): `damage = round(damage x (1 + atca[1]/100))` when `atca[0]` meets the target's
  abnormal-state mask; all 171 player rows are [16832 50] (sleep | root | blunting | stun, +50 %).
- `lfst` (+0x400): the HP drain replaces the damage: `D = lfst[0] + getv BSHP + mwhs term`, the
  level penalty, the share; the caster heals by the result (43 Warlock LIFEDRAIN rows).

## Hate

Per HIT, inside the per-hit loop (s:0x5903ec..0x590589; the loop's back edge `jl 0x58ecf0` at
s:0x590616), on one accumulator that persists across the hits (res+0x1c), so the multipliers
compound: `hate += hitDamage`; with `tant` (+0x3c8), else `tnt2` (+0x3cc): `hate = chop(uint(hate)
x (1 + uint(v1)/100)) + v0`; `pwtt` (+0x3c0) / `mwtt` (+0x3c4) add weapon terms (OPEN); then
`hate = chop(hate x (1 + p187/100))`, p187 from the attacker's vtable +0x104(0xbb). Round 894
corrected round 785's "round once on the total": the FPU control word is forced to CHOP (`or
eax,0xc00`), not round, and the operands are widened as unsigned (`fadd` 2^32 at 0xb45ba4;
0xb45af0 = 100.0, 0xb45ac0 = 1.0). A blocked hit (kind 2, s:0x58f0ef) jumps to the loop tail
s:0x5905fb and adds nothing. The gate is FUN_00589cc0 (the target is AI-driven).

The record (Combat_ApplyActionEffects s:0x593800) is {attacker = the actor's own id, damage =
res+0x18, hate = res+0x1c, pct}; `dtnt` (+0x3d0) subtracts `dtnt[0]` from the hate and `dtnt[1]`
from the percent, and +0x3d4/+0x3d8 subtract weapon terms (OPEN); a link skill's share is taken
off by FUN_005a03a0 (OPEN). It is posted to the monster's AI (OnAttacked) only when damage, hate
or percent is non-zero. A DoT tick posts none. OpenSRO: `session.skillHate` / `blowRecordFor`
(skillhate.go), drained by the AI tick (monster_ai.md, "The threat table").

## The imbue (READ 0x58f28d..0x58f491)

Round 999 follows the additional hit through 0x58f93e–0x58fb39.
An unblocked weapon hit against a monster, character or pet can add
magical damage. Use the primary attack's close or ranged class for
absorption (0x40e99b–0x40e9b1, 0x410bb0). See the
[damage pipeline](damage_pipeline.md) for mastery, defense and balance.

An imbue is an action-kind-3 row with Basic_Activity 1 and `att` (the `*_GIGONGTA_*` Forces).
EngageSkill files its record at book+0x1e4, and every action dispatched while it runs -- skills
and plain swings -- carries its row (0x59b480 -> ctx+0x78). Per hit of a blow whose row has
`att` value[4] != 0:

- mastery `m = p1 <= 90 ? p1 : (p2 > 90 ? p2 : 90)`, p1 = MAAT(blow), p2 = MAAT(imbue) -- the
  "second record" of `combat.ClampMasteryPercent`;
- `phys, mag = Formula_Mitigate*(defender, attacker, m)` with the imbue row as the descriptor (its
  `att` is magical: `att 8 100 16 26 100`);
- `hit.total += round((phys + mag) x blowAtt.value[4] / 100)`;
- the imbue's own states are applied (cold `fz`/`fb`, fire `bu`, lightning `es`);
- an imbue with `efr` collects extra targets a second time (role 1, their physical half zeroed):
  the lightning imbue's `efr 1 6 35 2 80 24` adds one target at 20% only if
  the main attack has a single target (READ 0x58c225).

China rows carry att value[4] = att value[1] (Smash A 143/143, sword base 60/60); Europe rows mostly
0, so a Europe blow takes no imbue damage (MEASURED). The imbue ends by its `dura`.

## Life Drain and mixed attacks

- READ 0x58e79f, 0x58ed71 and 0x58f0b6. Without `att` or `ck`, the
  direct Life Drain and pure damage formulas skip the weapon critical
  and shield block rolls. Neither advances the weapon's chance counters.

- MEASURED. All 43 positive `lfst` rows carry the zero damage flag. They
  use the drain formula in place of a normal hit. When drain exceeds
  remaining HP it takes that HP. Equality still applies the area share.
  Sum settled damage from all victims once for the caster's healing.
- READ 0x58fae1–0x58fb36 and 0x5a0b80–0x5a13fe. Keep the physical and
  magical components before area scaling. Roll reflection once, then
  truncate each return separately. Each partial guard redirects its own
  component up to the remaining total. A full guard takes the remainder.
  Divide the balance among party members once. Pure damage and Life Drain
  skip this pass when both components are zero.

## Chains (READ, the skill tick 0x4ae590, the SERVER's own CGCharAutoCommandActor)

The client sends only the head; the server walks Basic_ChainCode itself, posting each link as its
own 0x7070 command: each link runs the gate (mask 0x91: cooldown, HP/MP, the duration window), its
own context builder, its own `att`, `mc`, `efr` and states, its own Consume_HP/MP and ReuseDelay.
MEASURED: no link costs MP or has a Preparing/CastingTime; 97 links have their own ReuseDelay.

What ends a chain (READ, round 785 review): a link posts in phase 2 (0x4aecfd), which has no
reach test and no `MoveTowardObject`, so retail fires a link out of reach. `PrepareAction` ->
`FUN_0058cc70` refuses a dead or gone target, or one more than a cell away (0x3006, silent past
phase 0), and the action ends (`FinishFront`). Death (vslot 306/307 -> `FUN_004ad320(1)`), a sit
(`FUN_004b1480`) and crowd control (slot 348) clear the queue. Neither a move (`FUN_004b0ea0`) nor
a new action does: `Push` queues the new action behind the chain. The retail client sends no move
while an action runs.

OpenSRO (round 1011, `session/castqueue.go`) accepts one follow-up skill or plain attack
while a direct attack runs. The new command waits for the last link to finish its own
recovery and replaces the hand-off to automatic swings. See the
[queue rules](auto_command.md#how-an-action-arrives-the-0x7074-handler-0x4acc40).
A further accepted command replaces the waiting one (round 1016). The active
skill continues. Repeating that active skill leaves the waiting command in place.
OURS. The displaced request gets a silent result naming its skill and target,
so the client can match replies even if the first attack has yet to land.
Check for a missing or dead monster before replacing the waiting command.
The server repeats the normal request checks when the follow-up starts. Waiting alone
costs no HP, MP, ammunition or reuse time. A follow-up aimed at a monster that
died or disappeared while waiting is refused before any costs are charged.

Round 1018. READ at `0x4ad7a0` and `0x4ad390`. When the next link
cannot find its victim, only the front action ends. A link that killed
its victim still reached phase 3. Its normal deadline applies even if the
player chooses another target just after the kill. OURS. Losing a monster
during windup sends the cancellation and refusal first, then runs the
waiting request through the same checks as any new input.

Neither a move nor the player's cancel interrupts a skill (round 1020, see
[walking away](#walking-away-from-an-attack-round-1020)). A sit, death, disabling
status, a zone change or leaving the world ends the sequence, including its pending
command. Each link measures reach again (`chainLinkInReach`). A stop that only reports
where the approach ended leaves the cast intact.

Timing: a 500 ms budget B starts with the action; a non-final link waits its ActionDuration less
what is left of B (B is spent first); the next link posts after `max(CastingTime, wait)`; the
final link waits CastingTime + ActionDuration (+ the carried B when it hands off) and applies the
hand-off. Each link is its own 0xB070 (CastingTime 0: with the damage block) -- a new cast id.

## Walking away from an attack (round 1020)

**The cancel, 0x7074 `[02]` (READ, `s:0x4acc40`).**

| queue | what happens | answer |
|---|---|---|
| two or more commands | only the last one is removed (`0x4af560`) | `{2, depth left}` |
| one, a skill in phase 3 or with a chain link current | nothing | `{3, 0x4004}` |
| one, anything else | the queue is cleared (`0x4ad320`) | `{2, 0}` |

`0x4ad320` leaves the casting slot alone, so a shot already drawn still lands.

**The move (READ, `s:0x4b0ea0`, slot 360 `0x4ef880`).** 0x7021 is dropped without an
answer while the casting slot is taken or a chain link is current. In the recovery of a
skill's last link it is accepted.

**The client (READ).** The ground click `c:0x78f8d0` sends the cancel when the queue depth is 1
(`0x77c9b0`) and stores the point (`0x9ec570`). The sender `0x9ec240` holds the 0x7021 while the
player's state has a bit of `0x2476`, and `0x9ec380` tries again every frame. So the player
finishes the attack on screen, then walks to the last point clicked.

**MEASURED**, from the cast or swing, sword, one click each:

| click | cancel | blows | 0x7021 |
|---|---|---|---|
| single skill, in the cast | refused | lands, then one plain swing | 1.30 s after that swing |
| single skill, in recovery | refused | landed | 1.58 s |
| three-hit combo, between hits two and three | refused | all three land | 2.20 s |
| three-hit combo, in recovery | refused | landed | 2.25 s |
| plain swing | accepted | no further swing | 1.30 s |
| plain swing that kills | accepted | lands | 1.30 to 1.33 s |
| bow shot, during the draw | accepted | the arrow still hits | 0.96 to 0.97 s |
| Up held from the middle of a skill | refused | lands, then one plain swing | 1.69 s |
| skill with a second one waiting | not sent | both play | after the second |

**OpenSRO.** The server follows the two READ rules above (`castqueue.go` `cancelByPlayer`,
`attackHoldsMove`). OURS:

- The original reports every action's end with 0xB074 result 2. OpenSRO reports it only to a
  client whose cancel it refused, with depth 1 when another command or the plain attack
  follows. The client then cancels the plain attack too.
- An accepted move still ends the plain attack. The original's queue would walk the player
  back to the target.
- Walking into reach of another target waits for a skill, but not for a plain swing.
- The hold also covers the walk to a dropped item and the Up key. Up held down starts its run
  when the attack is over. Released before that, it is forgotten.
- A new attack replaces the waiting walk.

A refused cancel does not end the fight in the original when the target lives on. MEASURED: the
walk goes 1.30 s after the first plain swing, the queued attack then walks the player back and it
keeps swinging. OpenSRO keeps the walk (the second rule above).

**A combo on screen (round 1023).** MEASURED: links at 0, 0.08 and 0.67 s play as one motion of
about 2.1 s, with one wind-up and a slash per link. The shared clip carries the whole
combo's hit events, one per link or one per blow where a link strikes twice (READ, clip data). OpenSRO's client used to start the clip
again for each link. Now a cast that is the running skill's Basic_ChainCode, with the same
animation record and target, goes on in the same clip and its hits take the next hit events
(`World3D.gd` `_join_combo`). A link whose event has passed lands at once. OURS.

## Ammunition `cnsm` (READ 0x58e32d..0x58e3c5, 0x585add..0x585ba3)

The item in equipment slot 7 must match `cnsm` value[0] (TypeID3) and, when non-zero, value[1]
(TypeID4), with a count above 0, else 0x300e (`UIIT_SKILL_USE_FAIL_RUNOUT_AMMO`). After the blow
the count drops by `cnsm[2] x mc[1]`, sent as 0x3201 `u16 count`; at 0 the item goes. 386 player
rows (China bows (4,1,1), Europe crossbows (4,2,1) and (4,2,3)).

## OpenSRO (round 785)

| mechanic | state |
|---|---|
| per-target, per-hit blows; area targets with falloff | implemented |
| magic never crits; the row's `cr` on the crit | implemented |
| knockdown / knockback (kind 4 / 5, the move, the monster held for the time) | implemented; the monster data needs the round-785 monsters CSV (cols 81/82), otherwise 3 / 3000 (the table's own commonest values, OURS fallback) |
| `da`, `atca` | implemented |
| the imbue's add, its states, its extra chain targets | implemented (skill casts and plain swings) |
| chains, link by link | implemented: every link resolved at its own time offset, reach-tested (OURS) and cancelled with the keep-up |
| plain swings | resolved per hit by the same path (`castContext.strike` / `apply` on the base attack row, round 785 review): the monster's debuffs, the buffs, `getv`, berserk, the imbue; a magical swing does not crit |
| hate (`tant`, `tnt2`, p187, `dtnt`) | per hit, chopped (round 894); posted as the blow's record and credited on the monster's own `ai.ThreatTable` by the AI tick, which retargets by the row's rule (round 894); `pwtt`/`mwtt` and the link-skill share OPEN |
| `lfst` HP drain | implemented (`lfstDamage`; weapon scaling added in round 985) |
| hitFlags | 1 / 2 (critical), `|4` in HWAN; 0x10 on a debuff's effect-only hit |
| void hits | kind 8 after the target fell in the cast |
| ammunition | OPEN: OpenSRO keeps no count on the worn slot-7 item (docs/TODO.md) |
