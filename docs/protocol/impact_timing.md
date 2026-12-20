# Attack timing

## From acceptance to damage (READ)

The skill handler dispatches on the first parameter at `0x589b92`.
Table `0xc63c7c` maps ordinary attacks (kind 0) to `0x586700` and
projectiles (kind 1) to `0x5857b0`. These paths apply to both players
and monsters. Buffs have a separate handler.

The windup in milliseconds is **PreparingTime + CastingTime**.
Post-load adds the former to the latter at `0x5894e3..0x5894e6`.
The builders then read only the resulting field at `+0x74`.

| Stage | Ordinary attack | Projectile attack |
|---|---|---|
| Branch on windup | `0x586afd` | `0x585a34` for an attack with `att` |
| Resolve zero-windup hit | `0x586b9b` | `0x585ad1` |
| Arm player cooldown | `0x586c22` when reuse is nonzero | `0x585bdd` |
| Announce start, 0xB070 | `0x586c34` | `0x585bef` |
| Apply zero-windup hit | `0x586c44` | `0x585c02` |
| Wait for elapsed time strictly greater than windup | `0x586ce3..0x586cf3` | `0x585ca9..0x585cb6` |
| Resolve delayed hit | `0x586e98` | `0x585f69` |
| Broadcast delayed hit, 0xB071 | `0x587005` | `0x58607c` |
| Apply delayed hit | `0x58703c` | `0x58609b` |

Zero-windup attacks resolve at acceptance. A positive windup leaves the
cast pending after the start message. Its cooldown is already running.
At release, EngageSkill debits HP and MP (`0x59357b..0x593599`) and
applies the damage block (`0x5935d5`). ActionDuration contributes to
recovery and the next command's timing. Adding it to the release delay
would postpone damage twice. See [auto commands](auto_command.md).

**Multiple hits.** Each hit adds to the target's accumulated damage.
The hit that reaches its HP gets the lethal bit (`0x59058d..0x5905a4`).
The server applies that total once per target, using current HP for a
lethal entry (`0x593b9c..0x593bce`). Chain links are separate actions.
The client shows individual hits on the SHOT clip's type-1 events,
including the visible HP changes, reactions and numbers. See
[combat presentation](combat_presentation.md) and [hit blocks](skill_hit_block.md).

**Projectile flight.** For a timed shot the server looks up the target
again and measures the current region-adjusted 3D distance at release
(`0x585ce9..0x585d99`). It records
`floor(1000 * distance / FlyingSpeed)` milliseconds, or zero for zero
speed (`0x585d99..0x585e09`). It then resolves and applies the shot.
The later flight check at `0x5860ca..0x5860de` jumps to the completion
return at `0x585840`. It makes no further damage call.

## Interrupted casts (READ)

- During windup the builders recheck mask `0x1c` at `0x586c8d` and
  `0x585c62`. That includes equipment, target and affordability. At
  release they recheck the target with mask `0x08` at `0x586d29` and
  `0x585ccc`. The required-target check calls `0x58cc70` at `0x58e13e`.
  Weapon reach was checked on approach. See [skill gates](skill_use_gate.md).
- Freeze, sleep, knockdown and knockback call slot 348 with zero
  (`0x4a45a3`, `0x4a4a22`, `0x59015c`, `0x5903a8`). The handler
  at `0x4aa340` stops movement and clears the player's action queue.
  Its `0x59ff80` path selects the running cast except for `cbuf`.
  Stun calls the slot with one (`0x4a4ef2`). That path at `0x5a0100`
  skips passive rows, kind 3, `cbuf`, `nbuf` and `bbuf`.
- Event 6 cancels either attack (`0x586767`, `0x5857f0`), sending
  0xB071 kind 2 and clearing the running cast before the debit and
  damage calls. Ordinary incoming damage alone has no such general
  cancellation rule. Movement checks skill-specific cancellation via
  `0x4b0ff3` and `0x5a1744`. OpenSRO's broader mid-chain cancellation
  is documented in [skill attacks](skill_attack.md).

## Timing checks (MEASURED from skill rows)

Among enabled Chinese and European rows with activity 2 and kind 0
or 1, 1,873 have positive windup. All of those have Interruptable zero.
The Chinese bow base attack has zero windup. The European crossbow,
staff and both wand base attacks have 553, 934 and 801 ms respectively.
Of 582 chain heads in this set, 379 have a windup. All 1,246 linked
rows in the set have zero. A chain scheduled after a delayed release
must count the elapsed windup toward the first link's deadline.

## OpenSRO messages (OURS)

For a timed direct skill, the caster and nearby observers receive
OpSkillCast start with the same cast ID. The server checks the pending
attack at intervals up to 100 ms and again at release. It sends phase
3 with that ID on interruption, even if the final blow loses its target
during settlement. The cancellation omits the target so a concealed
or despawned victim cannot suppress it. The caster still gets one AttackResult
for the request. On success that result releases the caster's animation,
while phase 1 releases observers' animations. A link with no client
request sends its start and act to the caster too. For timed basic attacks
on monsters, the automatic attack loop announces the windup to nearby
viewers and clients that request their own swing starts. The result
settles the clip already playing. See [basic attack timing](combat_presentation.md#timed-basic-attacks-against-monsters-round-1012).

For a character victim, OpPlayerStruck bit 0x40 pairs the HP summary
with the next skill action for that attacker and victim. The action
gives individual damage, critical and block results. Bit 0x10 still
identifies an independent hit, including secondaries and follow-up skills.
Both bits can be set. Match each summary to its victim in the action.
Skip padding and apply death or knockdown at the last actual contact. A hidden
attacker has neither a source ID nor a pending skill indicator in the
victim's summary. Plain attacks carry the hit block in the attacker's
result. Observers of plain attacks and damage to pets retain the total.
