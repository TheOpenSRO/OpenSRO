# The player skills' Param codes, census and status

`cmd/skillcensus` over the round-785 ENC export (`skills.csv` with the Params column), the RE box's
retail archive, 2026-10-12. **Player rows**: every SKILL_CH_ / SKILL_EU_ row with a mastery and a
learn cost, the base attacks, and every chain link they reach -- 2,944 China, 3,171 Europe
(MEASURED). Counts are rows carrying the code at least once (statistics; no row is reproduced).
Re-run: `skillcensus -skills-csv skills.csv` (`-code X` lists one code's rows locally).

## Mechanics through round 999

| mechanic | codes (rows CH+EU) | before round 785 | now |
|---|---|---|---|
| the blow | `att` 3,529 | one target, all hits summed, one result | every target, every hit its own blow and record; the 0xAB action block (READ layout) on the answer and the zone's cast |
| multi-hit | `mc` 1,580 | hits summed | per-hit records, kill bit, void hits after a fall |
| area / line / chain targets | `efr` 1,880 | primary only | collectors 1/2/3/4/6 at monsters with cap and falloff; 5/6/1/2 over characters for heals and cures |
| mastery scaling | `getv` MAAT 4,043 | every row with a mastery slot | only rows with `getv MAAT`, both slots weighed (0x59e770) |
| buff / passive stats | `defp` `defr` `hr` `er` `cr` `br` `hpi` `mpi` `apau` `apru` `dru` `odar` `ru` `dcri` `stri` `inti` `pm*` `rhru` ...: 980 learnable rows carry one (MEASURED) | records kept, only the run speed read | written into the defence, parry, block, crit, hit rate, weapon bounds, range, max HP/MP, damage % of the blow; passives (744 rows) apply while known |
| passive variables | `setv` 540 / `getv` keys | none | weapon and spell damage, accuracy, recovery and mana passives |
| knockdown / knockback | `ko` 111, `kb` 253, `da` 403 | none | hit kinds 4/5 with the move and the hold; `da` on a downed target |
| state bonus | `atca` 171 | none | x1.5 on a matching state |
| imbues | the `*_GIGONGTA_*` rows | a buff with no effect | their magical add on every hit of skills and plain swings, their states, the lightning chain |
| chains | 1,246 links | the head's blow only | every link resolved at its own time; the last link's hand-off |
| ground moves | `tele` 19, `tel2` 7, `tel3` 21 | Ghost Walk only, untruncated | Ghost Walk, Teleport, Sprint; truncated region-local landing; the move in the block |
| debuffs on monsters | kind-3 hostile Target_Required 1 rows: 170 learnable (MEASURED) | not started | records on the monster (ownerKind 1), their stats in the blow, the linked blow each `puls` |
| heals | `heal` 304 | flat self / one target | + `efr` party and chain heals, heal over time |
| cures | `curl`/`curt`/`rcur` 67 | none | Holder.Cure, broadcast |
| resurrection | `resu` 52 | none | the 0x3080 offer, revive, EXP recovery and linked buff |
| hate | `tant` 293, `tnt2` 548 | none | per-hit threat, weapon terms, retargeting and damage-free taunts |
| HP drain | `lfst` 43 | a plain blow | the drain formula; the caster heals |
| abnormal states | 23 codes | done (round 659) | statusBits in the hit record |
| ammunition | `cnsm` 386 | none | checks slot 7 and consumes arrows or bolts per hit |
| stealth / detection / transforms / summons / traps | `hide` 47, `dttp` 36, `msch` 12, `summ` 24, `trap` 25 | recast rules only | concealment, detection, disguises, Pacheon hawks and area traps |
| defensive links | `dmgr` 21, `lkdr` 26, `lkdd` 20, `lkag` 12, `abnb` 9, `lkdh` 18 | none | reflection, guards, party sharing, threat transfer, retaliation and recovery |

## Every code

| code | CH | EU | status |
|---|---:|---:|---|
| `getv` | 2027 | 2016 | mastery, damage, accuracy, recovery, range, cost and buff passives. `DSCR` is parsed and read by nothing, as in the original |
| `att` | 2028 | 1501 | done: per target, per hit (skillhit.go); the imbue's value[4] add |
| `efr` | 823 | 1057 | done: kinds 1/2/3/4/6 at monsters, 5/6/1/2 over characters for heals and cures; kind 7 (monster casters) open |
| `mc` | 91 | 1489 | done: every hit its own blow and its own hit record |
| `dura` | 650 | 607 | done (round 616); monster debuffs end at it too |
| `reqi` | 129 | 642 | equipment lists checked at cast time |
| `tnt2` | 0 | 548 | per-hit threat and area taunts, including casts without damage |
| `setv` | 0 | 540 | done: a passive's variables for getv |
| `da` | 57 | 346 | done: x da[0]/100 on a knocked-down target |
| `cnsm` | 269 | 117 | worn ammo checked and spent per hit |
| `bu` | 98 | 262 | done (round 659): burn on monsters |
| `heal` | 122 | 182 | single, party and chain healing, including periodic recovery |
| `tant` | 116 | 177 | per-hit threat with the caster modifier |
| `lnks` | 15 | 269 | linked skills, recast limits and defensive links |
| `defp` | 159 | 98 | flat physical and magical defense with individual blessing caps |
| `kb` | 84 | 169 | done: hit kind 5, kb[1] units, 2 s hold |
| `fb` | 193 | 48 | done (round 659) |
| `st` | 83 | 153 | done (round 659) |
| `bl` | 67 | 166 | done (round 659) |
| `nbuf` | 42 | 186 | done: the dispel refusal (round 616) |
| `puls` | 0 | 225 | done: bleeding's interval (659), the heal over time and the linked blow (785) |
| `bbuf` | 39 | 174 | done: marker |
| `fz` | 163 | 48 | done (round 659) |
| `atca` | 0 | 171 | done: x (1 + atca[1]/100) on a matching state |
| `cbuf` | 167 | 0 | done: the recast rule (round 636) |
| `sl` | 38 | 128 | done (round 659) |
| `lks2` | 0 | 160 | done: the recast rule (round 636) |
| `ru` | 90 | 48 | done: p33 |
| `es` | 49 | 70 | done (round 659) |
| `onff` | 55 | 61 | done (round 640) |
| `ko` | 68 | 43 | done: hit kind 4, 20 units, (KO_RecoverTime + ActionDuration) + 0.5 s hold |
| `dru` | 42 | 67 | done: p128..131 on a skill's hit |
| `mwhh` | 0 | 106 | weapon-scaled HP recovery |
| `skc` | 0 | 95 | category end and flagged direct hit concealment breaks |
| `cr` | 83 | 10 | done: a passive's p12; an attack row's crit term |
| `reqc` | 57 | 34 | bit 1 requires knockdown, bit 32 requires music |
| `hr` | 79 | 8 | done: p11 |
| `ovl2` | 0 | 80 | done (round 636) |
| `efta` | 0 | 73 | done: the spawn's creator byte (646) |
| `pdmg` | 0 | 71 | direct and periodic pure damage |
| `real` | 2 | 66 | immunity records checked on application |
| `reat` | 2 | 66 | flat elemental resistance |
| `curl` | 40 | 27 | done: Holder.Cure |
| `curt` | 40 | 27 | done: Holder.Cure |
| `rcur` | 40 | 27 | done: Holder.Cure |
| `br` | 56 | 10 | done: p136 in the block chance |
| `apau` | 0 | 64 | done: p13..16 |
| `ps` | 0 | 64 | done (round 659) |
| `reqn` | 0 | 64 | done (2026-09-16) |
| `pw` | 55 | 0 | done (round 640) |
| `resu` | 28 | 24 | revive in place with HP, MP and partial EXP recovery |
| `hide` | 0 | 47 | server visibility and owner presentation |
| `eshp` | 18 | 27 | lowest HP percentage for untargeted party chains and recovery pulses |
| `mwmh` | 0 | 44 | weapon-scaled MP recovery |
| `ds` | 0 | 43 | done (round 659) |
| `lfst` | 0 | 43 | drain and caster recovery |
| `mwhs` | 0 | 43 | weapon-scaled drain bonus |
| `er` | 41 | 0 | done: p9 |
| `rt` | 0 | 41 | done (round 659) |
| `hste` | 27 | 11 | done (round 616) |
| `odar` | 3 | 35 | physical and magical absorption by distance class |
| `dttp` | 18 | 18 | detection and recast rules |
| `cssr` | 23 | 11 | done (round 659) |
| `pola` | 24 | 10 | level and monster class limits for idle aggression |
| `pmdp` | 0 | 32 | done: p5/p6 percent |
| `csit` | 22 | 9 | done (round 659) |
| `pmhp` | 0 | 31 | done: p3 debuff |
| `hpi` | 12 | 17 | done: p3 |
| `dgmp` | 28 | 0 | Snow Shield spends mana per hit after guard and division |
| `spda` | 28 | 0 | convert shield defense into physical attack |
| `scls` | 0 | 27 | class 1 supplies music to Bard dances |
| `dtnt` | 0 | 26 | flat and percentage reduction for the caster or selected ally |
| `lkdr` | 0 | 26 | physical and magical guards |
| `mwdt` | 0 | 26 | magical weapon threat reduction per target |
| `pwtt` | 0 | 26 | physical weapon threat per hit |
| `dmgt` | 0 | 25 | HP and MP recovery from damage |
| `trap` | 0 | 25 | trigger, target limit and shared falloff |
| `irgc` | 24 | 0 | HP and MP regeneration |
| `summ` | 24 | 0 | Pacheon hawks with their own attack clock |
| `bgra` | 23 | 0 | percentage elemental resistance before flat resistance |
| `cspd` | 6 | 15 | done (round 659) |
| `dmgr` | 0 | 21 | active and passive damage reflection |
| `tel3` | 0 | 21 | done: the sprint to the target |
| `fe` | 6 | 14 | done (round 659) |
| `lkdd` | 15 | 5 | party damage division after guard |
| `tele` | 19 | 0 | done: Ghost Walk |
| `csmd` | 5 | 13 | done (round 659) |
| `lkdh` | 0 | 18 | linked HP and MP recovery |
| `pmdg` | 0 | 16 | done: p178/179 |
| `csmp` | 0 | 14 | done (round 659) |
| `se` | 0 | 14 | done (round 659) |
| `cshp` | 0 | 12 | done (round 659) |
| `lkag` | 0 | 12 | threat transfer without kill credit |
| `msch` | 0 | 12 | sit gate, Berserk exclusion, disguise and resurrection state |
| `my` | 0 | 12 | reduce attack and cast range before adding body radii |
| `terd` | 12 | 0 | done: p9 debuff |
| `hst2` | 0 | 11 | done (round 616) |
| `mpi` | 11 | 0 | done: p4 |
| `mcap` | 0 | 10 | done (round 1152) |
| `tb` | 0 | 10 | done (round 659) |
| `abnb` | 0 | 9 | retaliatory stun including attacking growth pets |
| `ca` | 0 | 9 | done (round 659) |
| `dcri` | 0 | 9 | done: p57 |
| `dn` | 9 | 0 | done (round 659) |
| `dtt` | 0 | 9 | done: the recast rule and personal detection |
| `inti` | 0 | 9 | intelligence with a recipient stat cap |
| `stri` | 0 | 9 | strength with a recipient stat cap |
| `thrd` | 9 | 0 | done: p11 debuff |
| `rhru` | 0 | 8 | done: p170/171 |
| `dcmp` | 0 | 7 | party mana discount before skill-specific reductions |
| `hitm` | 0 | 7 | Scorn forces focus, including hostile area targets |
| `hntp` | 0 | 7 | tracking link with range and visibility checks, marked on both maps (round 1153) |
| `rmut` | 0 | 7 | kind 8 offer, timed resurrection buff and end limits |
| `tel2` | 0 | 7 | done: Teleport |
| `hwir` | 0 | 4 | weapon-dependent Berserk orb chance |
