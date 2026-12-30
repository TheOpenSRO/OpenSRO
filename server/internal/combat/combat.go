// Package combat implements this project's own minimal PvE loop: monsters
// with HP that players can attack, using their equipped weapon's stats.
// Entirely own design.
package combat

import (
	"context"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combine"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// ItemLookup resolves an item's stats, for reading a weapon's attack power.
// Satisfied by refdata.SQLStore in production.
type ItemLookup interface {
	GetItem(ctx context.Context, id int64) (*refdata.Item, error)
}

// Monster is one attackable NPC.
type Monster struct {
	ID   int64
	Name string
	// CodeName is the characterdata key of the species (MOB_CH_MANGNYANG),
	// the same string in every client archive where Name is whatever
	// language column an archive carries. The client draws the model by it.
	CodeName string
	// RefObjID is the species' numeric characterdata id (_RefObjChar col 1;
	// MOB_CH_MANGNYANG is 1933). It is the key the real drop tables use --
	// _RefMonster_AssignedItemRndDrop.RefMonsterID -- so a kill can only
	// consult real drop data if the monster carries it.
	//
	// combat/loot.go named its absence as one of the two things standing
	// between this project and the real drop path; cmd/server has carried
	// monsterSpec.RefObjID since 2026-09-19 and simply never passed it down.
	// 0 when unknown, which falls back to the own-design LootTables.
	RefObjID int64
	// Level is the monster's real level, recovered from the client's own
	// characterdata (_RefObjChar column 57 -- verified across 31 monsters:
	// Mangyang 1, Gyo 5 ... TigerWoman 110, monotonic with difficulty). 0 if
	// unknown. (This used to add "unlike MaxHP/Attack, still disclosed
	// defaults"; MaxHP has been real since 2026-09-14, characterdata col 59,
	// and the attack range since the same pass -- col 83's skill 'att'.)
	Level int
	// Rarity is the monster's rank, grounded from characterdata (_RefObjChar
	// column 15): 0 normal, 1 champion, 3/8 unique, 4 giant, 5 titan, 6 elite.
	// The client maps it to the target-window rank gem (mapping recovered from
	// the retail client). Structural data, so grounded like Level.
	Rarity int
	// HasHeight is whether Y is the walkable surface the monster stands on
	// (round 879): a field or instance hatch stands on the nest's
	// surface and carries it from leg to leg (READ s:0x5f704f, the hatch
	// point walked from the nest; CGObj::EnterWorld s:0x485360 resolves the
	// height). Without it Y is the nest's 0 in the field and the client
	// stands the body on its terrain, as before.
	HasHeight   bool
	UniqueBuild UniqueBuild
	// BCRadius is the species' collision radius (characterdata col 50), the
	// monster's half of the attack-distance rule's base -- see ApproachBand.
	BCRadius int
	// AttackReuseMs / AttackRange: the primary attack skill's ReuseDelay and
	// Range -- see Species. The hub's CounterattackReady enforces the delay.
	AttackReuseMs int
	AttackRange   int
	// WalkSpeed/RunSpeed are the species' walk and run speeds in world units
	// per second -- characterdata cols 46/47, see Species.WalkSpeed.
	WalkSpeed, RunSpeed float64
	Zone                string
	X, Y, Z             float64 // own design placeholder position -- see Hub.Spawn
	// HomeX/HomeZ are where the monster was spawned, the point HOMING walks
	// it back toward and the roam radius is measured from (the engine keeps
	// the nest's position or the context's spawn record, ctx+0x1b4 --
	// docs/protocol/monster_ai.md, "HOMING"). Set by SpawnSpecies.
	HomeX, HomeZ float64
	// Heading is the way the monster faced when it hatched, in radians from
	// +x toward +z (OpenSRO's world frame, internal/ai/wander.go): Nest_Hatch
	// (0x005607b0) gives every species of the roster's shape whose rarity is
	// not 3 rand() / 32767.0 * 2pi (0x5609ee..0x560a15, ai.SpawnHeading), and
	// a rarity-3 species its nest row's own direction, which OpenSRO does not
	// hold (docs/protocol/monster_ai.md, "The _RefNest row", row 8). Rolled by
	// SpawnSpecies with the hub's spawn-heading roll (SetSpawnHeadingRoll) and
	// fixed from then on; 0 on a hub given no roll. The monster AI's brain
	// starts from it, and OpMonsterSpawned carries it (round 542).
	Heading float64
	// The current leg, set by Hub.SetMotion and advanced by Hub.StepCells
	// (motion.go): the destination, the speed the leg walks at (world units
	// per second), the clip mode (0 walk, 1 run -- AITactics_Handler_110's
	// byte, ai.MotionMode) and whether the monster is still on its way. A
	// standing monster has its destination on its own position.
	DestX, DestZ float64
	MoveSpeed    float64
	MoveMode     uint8
	Moving       bool
	// Structure marks a fortress's structure (structure.go).
	Structure bool
	// Footprint is a structure's ground, nil without one.
	Footprint *Footprint
	MaxHP     int
	HP        int
	Defenses  Defenses // physical and magical, copied at spawn
	// Attack is the disclosed flat counter-damage, kept only as a fallback.
	Attack int
	// AttackMin/AttackMax are REAL: a monster attacks with a SKILL, not a
	// weapon. characterdata col 83 is its primary attack skill id (named after
	// the species -- MSKILL_CH_MANGNYANG_ATTACK01), and that skill's 'att'
	// param carries the damage range. With no weapon to scale, the project's
	// already-grounded skill formula collapses to rand(min, max).
	AttackMin, AttackMax int
	// Skills is every attack skill the species carries, col 83 first -- see
	// Species.Skills. The monster AI's BATTLE draws its next swing from them
	// (round 554); nil for a monster spawned without a list, whose swings
	// are the primary fields above.
	Skills []MonsterSkill
	// GoldReward is the flat disclosed fallback; GoldMin/GoldMax are the real
	// per-level range. See RollGold.
	GoldReward       int64
	GoldMin, GoldMax int64
	// ExpToGive is the species' characterdata col 79, the kill's base EXP
	// (slot 332, round 712); HasExpToGive is false when the reference data
	// predates the column, and the kill path falls back (leveldata.KillBase).
	ExpToGive    int64
	HasExpToGive bool
	// Knockdown and KORecoverMs are characterdata cols 81/82 (round 785):
	// bit 0 of Knockdown lets a skill's 'ko' knock the monster down, bit 1
	// lets 'kb' knock it back (Combat_ResolveDamage, READ), KORecoverMs adds
	// to the knockdown's time. HasKnockdown is false without the data.
	Knockdown    int
	KORecoverMs  int
	HasKnockdown bool
	// Country is characterdata col 14 (round 1027): whose gear the monster
	// drops by its level -- 0 China, 1 Europe, 3 either.
	Country int
	// Critical is this monster's critical-hit chance, rolled by RollChance
	// against 0..100. REAL: characterdata _RefObjChar col 78.
	//
	// The column is settled by disassembling GObjMob_PublishStats
	// (004c3730), which publishes the monster's ref-object fields into
	// ParamKeeper params in a consecutive 4-byte run -- +0x230 -> param 5,
	// +0x234 -> 6, +0x238 -> 7, +0x23c -> 8, +0x240 -> 9, +0x244 -> 10,
	// +0x248 -> 11, +0x24c -> 12. Two of those offsets were already proven
	// (+0x230 = col 71, the flat absorb; +0x238 = col 73, the reduction
	// percentage), which anchors the run onto columns 71..78 and puts
	// 'cri' (param 12) on col 78.
	//
	// The data agrees four ways: cols 73 and 74 equal the monster's level
	// exactly on every row, cols 75 and 77 are identical (25 + 2*level),
	// col 76 is 0 for every monster on the Jangan ladder -- blocking is a
	// shield mechanic -- and col 78 reads 2 on 7,493 of the game's 7,495
	// monster rows.
	Critical int
	// Block is this monster's chance to block a blow outright, characterdata
	// _RefObjChar col 76 ('bri'), published into ParamKeeper param 10 by the
	// same consecutive run that puts Critical on col 78 -- see Critical for
	// how that run is anchored.
	//
	// It is 0 for every species on the Jangan ladder, and that is the real
	// value rather than an unmodelled one: blocking is a shield mechanic and
	// monsters carry no shields. 938 of the game's other monsters do read 20.
	// Round 894: cmd/server's combatSpeciesOf hands the species' col 76 on,
	// so such a species blocks (session.monsterBlockChance).
	Block int
	// HitRate and ParryRate are the species' own attack rate and parry rate,
	// characterdata cols 77 ('hra', param 11) and 75 ('era', param 9) --
	// round 875, READ: GObjMob_PublishStats s:0x4c38b4 publishes them. They
	// equal MonsterRate(level) only on low rows (MOB_SD_BLOOD_HYENA, level
	// 104, reads 181, not 233 -- MEASURED on the table). 0 means not known
	// (a species without the row), and MonsterHitRate / MonsterParryRate
	// fall back to MonsterRate.
	HitRate, ParryRate int
	// ExpReward is the disclosed toughness-derived fallback (ExpFor), used only
	// when no level table is loaded. The real reward is leveldata.KillExp, and
	// it is NOT per-species: Formula_MonsterExpReward reads the level table's
	// own per-level unit at the minimum of the two levels and scales it by the
	// level gap, so a monster contributes only its Level. There is no mob
	// experience column to recover.
	ExpReward int64
	// Party is the party-monster flag, the high nibble of the class byte the
	// engine keeps at +0x1cd8 (MonsterType 1, IsPartySupportMonster, slot 193;
	// rarity.go): a nest armed by a party's kill hatches its next rarity-0
	// monster as one at 50 % (Nest_Hatch 0x5607b0; round 660, internal/nest).
	// Its HP is ten times the rank's (MonsterHPPercent). READ.
	Party bool
	// Body is the byte CGObjMob::vslot_000 (s:0x4c1030) rolls at creation,
	// rand() & 0xff into +0x1ce4 (s:0x4c1061..0x4c109e), and the spawn writer
	// (vslot_294, s:0x4c19d6) sends after the rarity byte for an NPC thief or
	// hunter (1/2/1/2, 1/2/1/3): the client dresses one of its creatable
	// bodies by it (ICMonster::FUN_009d3470, `byte % n`). READ (round 805).
	Body byte
	// Tactics is the AI configuration the monster hatched with (round 660,
	// internal/nest): a _RefTactics row (EXTERNAL, Eternity DB) with its
	// nest's roam radius, or nil for a monster spawned without one -- the GM's
	// /spawn, a test's, a server with no DB files -- whose brain runs the OURS
	// stand-ins (internal/ai's Tactics* constants). Fixed at the spawn.
	Tactics *Tactics
	// Summon and Triggers are a unique's AI skills (round 661, Species.Summon
	// and Species.Triggers); nil for every other monster. Fixed at the spawn.
	Summon   *SummonAI
	Triggers []AITrigger
	// Shape is the shape the monster has taken on (round 1031): 0 the one it
	// hatched in, 5 the second, 6 the third. READ: s:0x4c26c0 stores it on
	// the object when an 'msch' skill fires, and nothing takes it back while
	// the monster lives. Hub.SetShape is its one writer.
	Shape uint8
	// Leader is the monster a summoned minion is bound to (the executor's
	// command 0xb, which stores the unique's id at the minion's ctx+0x14c --
	// CAIState slot 14, 0x5591b0; round 661), 0 for any other monster.
	Leader int64
	// SPReward is the disclosed whole-point fallback (SPFor), used only when no
	// level table is loaded. Normally the skill economy is fed by skill
	// EXPERIENCE converted at leveldata.SkillExpPerPoint -- see that constant,
	// and session's kill path. The conversion is recovered; how much skill
	// experience a kill is worth is not, and OpenSRO credits the kill's own
	// experience as a disclosed stand-in.
	SPReward int64
}

// MitigateDamage applies the game's own mitigation, which is a SHAPE this
// project had wrong rather than a number it had wrong.
//
// OpenSRO subtracted defence flatly. SR_GameServer.exe does not:
// Formula_MitigatePhysicalDamage (0040e450) and its magical twin
// Formula_MitigateMagicalDamage (0040e830) -- structurally identical, gated on
// bits 4 and 8 of the flags at +0x230 -- compute
//
//	damage = raw / (1 + reductionPercent/100) - flatAbsorb        (floored at 0)
//
// with the reduction read as ParamKeeper param 7 (physical) or param 8
// (magical) through IGObj::GetParam, vtable slot 65 / offset 0x104 -- named
// 2026-09-16 from the base class's own stub string, having been read as "the
// getter virtual" until then (docs/protocol/igobj_vtable.md) -- and the
// constants 1.0 and 100.0 at .rdata 0x00b45ac0 and 0x00b45af0.
//
// Which side owns the reduction is settled by the formula's own monotonicity,
// not by assumption: a larger param 7 yields LESS damage, so it cannot be the
// attacker's -- a stat that weakens your own blows is not a stat. It is the
// defender's.
//
// CONFIRMED A SECOND WAY 2026-09-16, from the registers rather than the shape.
// The formula takes the defender in EDX and the attacker as its first stack
// argument, and it asks the EDX object what it is before reading a stat off the
// other one:
//
//	40e5ba  mov edx,[eax+0x28]    ; slot 10 = IGObj::IsMonster   on EDX
//	40e5c7  mov edx,[eax+0x12c]   ; slot 75 = GetMonsterClass    on EDX
//	40e5d1  cmp al,0x3 / jne skip
//	40e5d8  mov edx,[eax+0x104]   ; GetParam                     on the STACK object
//	40e5de  push 0x103
//
// A bonus conditioned on what the target IS belongs to the attacker, so EDX is
// the target. Two independent routes, one answer.
//
// WHAT OPENSRO DOES NOT MODEL, so it is not mistaken for a gap: the full
// pipeline reads seven params, four of them the attacker's. Step 4 above is an
// anti-monster-class bonus (param 259, a percentage, only against monster class
// 3); steps 3, 5 and 6 are further attacker percentages (128/129, 189,
// 178/179). No OpenSRO item or skill publishes any of them, so they are
// unreachable rather than omitted. The defender's side -- params 5/7 here, plus
// 180 -- is what this function implements. Full table:
// docs/protocol/param_registry.md.
//
// THE FLOOR OF 1 IS THE GAME'S OWN, corrected 2026-09-16. This note used to say
// "the floor stays at 1 here rather than the game's 0. That is own design and
// disclosed" -- which was wrong about the game, and wrong in the direction that
// makes OpenSRO look less faithful than it is.
//
// The zero the earlier reading found is real but is not the end of the
// pipeline: Formula_MitigatePhysicalDamage clamps its result at 0, and then
// Combat_ResolveDamage floors the finished blow at 1:
//
//	if (damage == 0) {
//	    if (local_d0 == 0) { damage = 1; }
//	    else { ... a different path for skills with no attack parameter ... }
//	}
//
// `local_d0` is set to 1 only when the skill carries NEITHER 'att' (0x230) nor
// 'ck' (0x248) -- a buff or utility skill. So `local_d0 == 0` is exactly the
// case of a blow that HAS an attack parameter, which includes every ordinary
// swing (SKILL_CH_SWORD_BASE_01 carries att at 60%). For those the engine
// guarantees at least 1 damage.
//
// So OpenSRO's floor is faithful rather than invented. The earlier note read
// the mitigation clamp and stopped there, missing the floor applied a stage
// later -- which is why this file now says where in the pipeline each clamp
// lives.
//
// EXTENDED 2026-09-18, because the description above is true but partial in two
// ways that matter.
//
// First, `local_d0` does more than pick the floor: it gates the
// Formula_MitigatePhysicalDamage call itself. Every branch that mitigates is
// under `if (local_d0 == 0)`, so a skill with no attack parameter does not take
// the physical path at all. What it takes instead has not been read, so nothing
// here claims what such a skill deals.
//
// Second, there is an EARLY RETURN before `local_d0` is ever set, and it is the
// part with a settled meaning. The test is 33 parameters wide -- the whole
// vocabulary of "does this skill do anything in combat", see
// skillparam.CombatParameters -- and a skill carrying none of them, with no
// 'efr' whose second value is 6, makes Combat_ResolveDamage return before it
// resolves anything. No blow, not a blow of zero.
//
// That is 1,797 of the 32,367 real skill rows that walk cleanly (5.6%).
// OpenSRO gives every one of them DisclosedSkillDamagePerLevel * level
// instead, because session.skillDamageBonus falls back to the disclosed bonus
// whenever AttackPercent is zero. Closing that needs the exporter to say
// whether a skill carries any combat parameter, which is a new column rather
// than a new constant; it is queued, not done.
//
// The REASON attached to the old note is unaffected and still correct: an even
// earlier version said a zero-damage hit is a miss in the real game and that
// OpenSRO "has no hit/evade roll yet", implying one was waiting to be
// implemented.
//
// There is no such roll to implement. ParamKeeper params 9 ('era', parry rate)
// and 11 ('hra', attack rate) are published -- by Char_PublishCombatStats from
// the item aggregate, by GObjMob_PublishStats from characterdata (cols 75 and
// 77), by GObjPC_InitStats with a base of 10.0, and by three skill codes.
//
// CORRECTED IN ROUND 894. This paragraph went on to say the two are then
// "read by NOTHING". They are read, by Formula_DamageCentrePercent
// (s:0x40fdd0: param 0xb of the attacker, param 9 of the defender, READ),
// which places the blow in its damage range -- combat.DamageCentrePercent,
// ported in round 378 (centre.go). What stands is that neither decides a
// hit or a miss: Combat_ResolveDamage (s:0x58e5f0) has no evade roll. Its
// RollChance (s:0x5a1a20) calls are the critical (s:0x58eda3), the skip of
// the defence on p188 (s:0x58ee2c), the block (s:0x58f0de), 'ck'
// (s:0x58f76b), the knockdown (s:0x58ff66) and the knockback (s:0x5901bf).
//
// What the engine actually rolls in Combat_ResolveDamage is blocking (param 10,
// 'bri') opposed by 56 ('evbl'), and critical (12, 'cri') opposed by 57
// ('evcr') -- both of which this project already models. So OpenSRO is not
// missing a hit/miss mechanic; the game resolves a swing as blocked or not,
// never as a miss.
//
// NARROWED IN ROUND 406. This paragraph used to end "both of which are
// unopposed against monsters because GObjMob_PublishStats publishes neither 56
// nor 57", and that reason is true but covers only TWO of the six divisors
// OpenSRO's three attack directions need -- the evader is a player in the
// other four, and a monster's publisher says nothing about those. All six are
// still zero; four of them for a different and weaker reason. The census and
// both reasons are in EvadedChance, which every call site now goes through.
//
// CONFIRMED FROM A SECOND ARTEFACT 2026-09-16. `MagicOption.txt` names these
// tags itself and says which item kind carries each: MATTR_CRITICAL ('cri') on
// a weapon against MATTR_EVADE_CRITICAL ('evcr') on a shield, and
// MATTR_BLOCKRATE ('bri') on a shield against MATTR_EVADE_BLOCK ('evbl') on a
// weapon. Attacker's weapon, defender's shield, both ways round -- exactly the
// pairing above, from a table none of it was derived from.
//
// That table also checks the two names in the paragraph before this one rather
// than overturning them: MATTR_ER sits on `armor` and MATTR_HR on `weapon`, so
// 'er'/'hr' are the parry and attack ratios, and reading ER as "evasion" would
// have been a wrong correction. (Params 9 and 11 carry the AVATAR variants
// 'era'/'hra', a separate family that sits on cosmetic pieces -- see
// paramtags.go.) Full vocabulary: docs/protocol/magic_options.md.
func MitigateDamage(raw int, reductionPercent float64, flat int) int {
	if reductionPercent < 0 {
		reductionPercent = 0
	}
	reduced := float64(raw) / (1 + reductionPercent/100)
	out := int(math.Round(reduced)) - flat
	if out < 1 {
		out = 1
	}
	return out
}

// SkillPercentZero says the skill's percentage is a REAL zero, as opposed to the
// 0 that means "this blow carries no skill percentage" (a plain attack with no
// base attack row to read -- see session.plainSwingOf -- or an own-design
// catalog skill).
//
// The two are different in the engine and were conflated here until 2026-09-18.
// When the attack descriptor exists the multiply is unconditional -- the
// disassembly below has no branch around `fild [eax+4] / fmul / fdiv 100`, in
// either the physical formula or its magical twin (0040e830) -- so a percent of
// zero makes the mitigated blow zero, every later term being proportional to
// it. Combat_ResolveDamage then floors a computed zero at 1:
//
//	if (total == 0) { if (local_d0 == 0) { total = 1; } ... }
//
// So the blow is exactly 1. It is negative because no real percentage can be:
// the engine reads the field unsigned (it adds 2^32 to a negative int before
// the multiply). See skillparam.BlowIsFloor for the full class -- 446 real
// rows -- and refdata.Skill.FloorBlow for how a skill is known to be in it.
const SkillPercentZero = -1

// ApplySkillPercent scales an already-mitigated blow by a skill's attack
// percentage. percent == 0 means the blow carries no skill percentage and is
// unchanged; SkillPercentZero means a real percentage of zero, which the
// engine's floor turns into exactly 1.
//
// ORDER, and it is the whole point of this function existing separately:
// the game applies a skill's percentage AFTER mitigation and after the clamp
// at zero, not to the raw roll. Formula_MitigatePhysicalDamage (0040e450),
// disassembled because the decompiled C loses the registers here:
//
//	40e50a  push 0x5  ; ecx=edi ; call [edx+0x104]   <- GetParam(5),  flat absorb
//	40e524  push 0x7  ; ecx=edi ; call [edx+0x104]   <- GetParam(7),  reduction %
//	40e52a  fdiv qword [0x00b45af0]                  <- /100
//	40e538  fadd qword [0x00b45ac0]                  <- +1.0
//	40e53e  fdivr qword [esp+0x10]                   <- raw / (1 + pct/100)
//	40e542  fsub dword [esp+0x18]                    <- - flat
//	40e54a  fldz / fcom / fst                        <- clamped at 0
//	40e56e  fild dword [eax+0x4]                     <- the skill's percentage
//	40e57e  fmul dword [esp+0x24]
//	40e582  fdiv qword [0x00b45af0]                  <- * pct / 100
//
// The struct at +0x230 that `eax` points at is the attack descriptor, and its
// three numeric fields are exactly what this project already reads out of
// skilldata's 'att' parameter: the percentage at +4, and a flat min/max pair at
// +8/+0xc. The flat pair goes in EARLIER, added to the rolled bound inside
// FUN_0040db50 (40db86 reads +0x8 for the minimum, 40db8b +0xc for the
// maximum), so the two halves of a skill's damage land on opposite sides of
// mitigation and cannot be folded into one number.
//
// Applying the percentage to the raw roll instead -- which this code did until
// 2026-09-15 -- differs whenever the defender has any flat absorb:
// `(raw*p)/(1+m) - flat` against `(raw/(1+m) - flat)*p`. The first scales the
// defence away, so a 200% skill paid only half the armour it should. It is the
// same mistake, and the same fix, as the berserk multiplier's ordering.
func ApplySkillPercent(damage float64, percent int) float64 {
	if percent == SkillPercentZero {
		return 0
	}
	if percent <= 0 {
		return damage
	}
	return damage * float64(percent) / 100
}

// LevelAdvantagePerLevel and LevelAdvantageCap are the real level-difference
// damage term: an attacker who out-levels its target hits harder, 3% per level
// and no more than 30%.
//
// RECOVERED 2026-09-15 from Formula_MitigatePhysicalDamage (0040e450), which
// ends with
//
//	defLvl = Char_GetLevel(defender);  atkLvl = Char_GetLevel(attacker)
//	if defLvl < atkLvl { damage = (FUN_0040fd60() + 1.0) * damage }
//
// and FUN_0040fd60, disassembled because the decompiled register arguments are
// ambiguous about which level is subtracted from which:
//
//	MOV EDX,[EAX + 0x124] ; CALL EDX ; MOVZX ESI,AL   <- level(ECX)
//	MOV EDX,[EAX + 0x124] ; CALL EDX ; MOVZX EAX,AL   <- level(EDI)
//	SUB ESI,EAX                                       <- level(ECX) - level(EDI)
//	FMUL double [0x00b45dc8]                          <- * 0.03
//	FLDZ / FCOM                                       <- clamped at 0 below
//	... and at 0.3 above (float 0x00b45b8c)
//
// Which of the two objects is the attacker is settled by an independent fact
// rather than by the argument order: the same function reads the DEFENCE
// params 5 and 7 off the other one, and this project already established that
// those are the target's (GObjMob_PublishStats publishes characterdata cols 71
// and 73 into exactly them). So the object whose level is subtracted FROM is
// the attacker, and the bonus favours out-levelling.
//
// ORDER: the game applies this after mitigation and after the berserk
// multiplier, which is the last thing it does to the number before rounding.
const (
	LevelAdvantagePerLevel = 0.03
	LevelAdvantageCap      = 0.30
)

// LevelAdvantage is the multiplier an attacker of attackerLevel gets against a
// defender of defenderLevel: 1.0 when it does not out-level the target, rising
// 3% per level to a maximum of 1.3.
func LevelAdvantage(attackerLevel, defenderLevel int) float64 {
	d := attackerLevel - defenderLevel
	if d <= 0 {
		return 1
	}
	bonus := float64(d) * LevelAdvantagePerLevel
	if bonus > LevelAdvantageCap {
		bonus = LevelAdvantageCap
	}
	return 1 + bonus
}

// ApplyLevelAdvantage scales a already-mitigated blow by LevelAdvantage. A
// blow never drops below 1 -- the same floor MitigateDamage keeps, and this
// term only ever multiplies up, so the floor is just carried through.
func ApplyLevelAdvantage(damage, attackerLevel, defenderLevel int) int {
	out := int(math.Round(float64(damage) * LevelAdvantage(attackerLevel, defenderLevel)))
	if out < 1 {
		out = 1
	}
	return out
}

// SkillLevelPenaltyPerLevel and SkillLevelPenaltyFloorPercent are the OPPOSITE
// level-difference term: a skill's own physical damage is scaled DOWN when the
// TARGET out-levels the attacker, 2.5% per level, floored at 10% of the base.
//
// Note the asymmetry with LevelAdvantage above -- 3% per level up to +30% for
// out-levelling, 2.5% per level down to 10% for being out-levelled. Two
// different rates, in two different functions, which is why neither can be
// assumed from the other.
//
// RECOVERED from Formulae::Formula_SkillPhysDamage (0040f5f0, 248 bytes), whose
// assert names its own source file:
//
//	"... File: %s, Line: %d", "D:\WORK2005\...\SR_GameServer\Formulae.cpp", 0x436
//
// The body, after a flat bonus is added to the base:
//
//	40f62c  uVar2 = level(param_3) ; uVar3 = level(param_2)
//	40f63b  sub eax,esi                  ; d = level(param_2) - level(param_3)
//	40f643  jle done                     ; only when d > 0
//	40f651  fild  d
//	40f655  fmul  QWORD ds:0xb45e50      ; * 2.5
//	40f65b  fld   QWORD ds:0xb45af0      ; 100.0
//	40f661  fdiv  st(1),st               ; (d * 2.5) / 100
//	40f663  fld1
//	40f665  fsubrp st(2),st              ; 1 - (d * 2.5)/100
//	40f66d  fmulp                        ; base * that
//	40f671  call  __ftol2                ; TRUNCATES toward zero
//	40f678  lea ecx,[edi+edi*4] / add ecx,ecx / imul 0x51eb851f / sar edx,5
//	                                     ; floor = base * 10 / 100
//	        return clamp(scaled, floor, base)
//
// The `imul 0x51eb851f ; sar edx,5` pair is the compiler's magic-number
// division by 100, not a constant of the game.
//
// WHICH PARTICIPANT IS THE ATTACKER -- settled 2026-09-17, three ways.
// The argument order alone cannot settle it: Combat_ResolveDamage (0058e5f0)
// calls this twice and the two sites look swapped --
//
//	58f4fc  push edi ; mov edx,esi ; call 0x40f5f0
//	58fbab  push esi ; mov edx,edi ; call 0x40f5f0
//
// -- but that is register allocation, not argument order. Both sites load the
// SAME two stack slots (58f4bc/58fb5d read [esp+0x124], 58f468/58fb64 read
// [esp+0x28]) and pass [esp+0x124] as param_3 at both. So:
//
//  1. [esp+0x124] is Combat_ResolveDamage's own arg0. Its callers -- FUN_005857b0
//     and FUN_00586700 -- pass their actor object there, the one they read
//     param 0x8d off and whose skill state they mutate: the CASTER.
//  2. The same slot is passed as param_3 to Formula_MitigatePhysicalDamage at
//     both of ITS call sites (58f2f8, 58f7e7), always as the last push, i.e.
//     the argument immediately before the damage float -- and inside that
//     function param_3 is `ebp`, the object that receives the out-levelling
//     BONUS (40e6b6) and the Str ratio (40e6cb). Both are the attacker's.
//  3. [esp+0x28] is written once (58e908), from a walk over a container the
//     caller passes as arg1/arg2, each element resolved through FUN_00485d90
//     and then filtered on vtable slots 0x18 and 0x28 before it is damaged:
//     one attacker, many targets.
//
// So param_2 is the TARGET, param_3 the ATTACKER, and the subtraction
// `level(param_2) - level(param_3)` makes the penalty fire when the target
// out-levels the attacker. Applied backwards it would penalise the wrong side,
// which is why nothing was wired until this was proven rather than inferred.
//
// READ 0x587630 and 0x58fb91..0x58fbd1. This accumulator is the
// separate pdmg descriptor at +0x234. The normal attack bounds at
// +0x230 instead join the weapon roll before defense.
const (
	SkillLevelPenaltyPerLevel     = 0.025
	SkillLevelPenaltyFloorPercent = 10
)

// SkillLevelPenalty scales a skill's own flat damage down when the target
// out-levels the attacker. It returns base unchanged when the attacker is the
// equal or higher level, and never drops below SkillLevelPenaltyFloorPercent of
// base -- so the penalty saturates at 36 levels of deficit, where
// 1 - 0.025*36 is exactly 0.10.
//
// A zero level on either side is "not known", not "level zero", and skips the
// term, the same convention ApplyLevelAdvantage's caller uses.
func SkillLevelPenalty(base, attackerLevel, targetLevel int) int {
	if base <= 0 || attackerLevel <= 0 || targetLevel <= 0 {
		return base
	}
	d := targetLevel - attackerLevel
	if d <= 0 {
		return base
	}
	// math.Trunc, not Round: the engine converts through __ftol2 (0x9fbb40),
	// which is the C cast and truncates toward zero.
	scaled := int(math.Trunc(float64(base) * (1 - SkillLevelPenaltyPerLevel*float64(d))))
	floor := base * SkillLevelPenaltyFloorPercent / 100
	if scaled < floor {
		return floor
	}
	if scaled < base {
		return scaled
	}
	return base
}

// ReinforcePercentScale converts an itemdata reinforce column into a percent.
// The table stores tenths of a percent -- a Copper Sword's 306 is 30.6% -- and
// the engine's innate defaults confirm the unit: GObjPC_InitStats writes 30.6
// as param 34's base from .rdata 0x00b462a8, and 306 is exactly the floor of
// column 105 across all 1,568 weapon rows.
const ReinforcePercentScale = 10

// ReinforceDamage is the Strength-derived term added to one end of a weapon's
// damage range: Str * reinforce%, where reinforceTenths is the itemdata column
// in its own unit (see ReinforcePercentScale).
//
// RECOVERED. GObjPC_InitStats (004e3200) declares the chain as graph edges:
// param 1 (Strength) binds into param 17 at slot 0, param 34 (the weapon's
// physical reinforce) binds into param 17 at slot 3, and param 17 binds into
// param 13 at slot 0. Slot 3 is the percent scale -- ParamKeeper_EvaluateParam
// divides it by 100 -- so param 17 evaluates to Str*reinforce/100.
//
// It ADDS to the weapon's own range rather than replacing it. Param 13's slot 0
// receives two entries: the weapon's flat minimum (stored by
// Char_PublishCombatStats with ctx = the equipped item) and this derived term
// (stored by Param_PropagateToDependents with ctx = the source param's object).
// A slot is a container keyed by ctx, so distinct keys coexist, and slot 0's
// reduce (GParamKeeper 004b2e60) sums its entries.
//
// The use-site is FUN_0040db50, the helper the attack roll calls once per
// bound: it reads GetParam((EDI != 0) + 0xd), i.e. param 13 or 14 -- a computed
// id, which is why a literal-id search of the dump finds no reader for these
// two params and finding none proves nothing.
//
// Keep the fractional contribution through the roll. Only the panel
// truncates the final bounds, after adding the weapon and its plus.
func ReinforceDamage(str int, reinforceTenths float64) float64 {
	if str <= 0 || reinforceTenths <= 0 {
		return 0
	}
	return float64(str) * reinforceTenths / (ReinforcePercentScale * 100)
}

// RollDamage picks a blow's damage uniformly in [min, max], the way the game
// does rather than always swinging for maximum.
//
// RECOVERED. Formula_RollWeaponDamage (0040f8d0) and its twin for the other
// damage type (0040f930) are three lines each:
//
//	min = GetParam(191);  max = GetParam(190)      // 193 / 192 on the twin
//	if max - min < 1 { return 0 }
//	return rand() % (max - min + 1) + min
//
// so the range is inclusive at both ends and a non-positive span yields nothing.
// Char_PublishCombatStats publishes 190/191 and 192/193 as the two types'
// min/max pairs, and this project already loads both ends of the range from the
// client's own itemdata (columns 12-15).
//
// r is the source of randomness; a nil r rolls the maximum, which keeps tests
// that want a fixed blow deterministic without a second code path.
func RollDamage(min, max int, r *rand.Rand) int {
	if max < min {
		min, max = max, min
	}
	if max-min < 1 {
		return max
	}
	if r == nil {
		return max
	}
	return min + r.Intn(max-min+1)
}

// RollGold picks a kill's gold in [min, max], falling back to flat when the
// caller has no range.
//
// The RANGE is real client data, the LINKAGE is inferred, and the difference
// matters. levelgold.txt ships with the original client shaped level -> min ->
// max (level 1 = 28-59, level 10 = 60-125), and the server's level-table
// manager holds a per-level gold table at +0x268 that a gold item is spawned
// from -- FUN_009348f0 creates ITEM_ETC_GOLD_03 with an amount rolled out of
// exactly that table, which is the use-site that makes it the gold table rather
// than a lookalike. What is NOT proven is that levelgold.txt is what fills it:
// the server references no refdata filename at all (it loads from its database),
// so no parser ties the file to the table. Two real things that fit perfectly,
// with the join inferred.
//
// **The linkage got WEAKER, not stronger, on 2026-09-15.** Enumerating the
// server's SQL refdata tables turned up 85 of them, including `_REFLEVEL` (the
// leveldata equivalent) and `_REFDROPGOLD` -- but **no `_REFLEVELGOLD`**. So the
// server's gold table is named after *drops*, not after levelgold, and the file
// this range comes from may be the client's own copy of something else. The
// server loads its refdata from that database rather than from any file (it
// references no refdata filename anywhere), so nothing here ties levelgold.txt
// to the `+0x268` table that the gold item is actually spawned from.
//
// Kept anyway, because the honest comparison is against what it replaced: a
// made-up `10 + level*5`. A real client table of per-level gold ranges is better
// evidence than an invention, and the gap is named rather than hidden. If an
// operator ever supplies `_REFDROPGOLD`, that supersedes this outright.
//
// **Read 2026-09-19 (round 235), and it moves the goalposts, not the number.**
// The server's per-level table is `CRefDropGold` (`_REFDROPGOLD`, binder
// 0x8312c0, record base 0x30), found by level through
// `CGameServer::LevelGold_FindEntry`, each entry (chance, min, max): the roll
// `GObjPC::FUN_00724330` is `rand()%101 <= chance` then a value in [min, max]
// (`min <= max` asserted). Its readers are exactly: `LevelGold_GetMin` for
// FORMULAS (the skill-withdrawal cost at `Formula_SkillWithdrawGoldCost`, a
// COS cost, a x3 in `FUN_00410370`), and the ROLL in one place only --
// `GObjPC::FUN_009348f0`, which fires when the dying object's type (vtable slot
// 300) is 7 and drops THREE piles of `ITEM_ETC_GOLD_03`, each `roll * 4`,
// skipping ids 10100 and 11000. **No ordinary monster kill rolls this table.**
// A normal kill's gold is one of the monster's assigned drop rows -- the same
// DB-only content as its item drops. So this range is a stand-in twice over:
// levelgold.txt is not the server's table, and the server's table is not the
// ordinary kill's source. It also never gates: the real roll fails
// `100 - chance` percent of the time; here gold drops on every kill. Both are
// disclosed here rather than modelled, because neither number exists outside
// the shard database. The client's levelgold.txt (level, min, max -- no chance
// column; 140 rows, level 1 = 28..59, level 140 = 515..1080) stays the range.
func RollGold(min, max int64, flat int64, r *rand.Rand) int64 {
	if max <= 0 || max < min {
		return flat
	}
	if r == nil || max == min {
		return max
	}
	return min + r.Int63n(max-min+1)
}

// ExpFor is the placeholder experience a monster of the given toughness
// grants on death: its max HP. A disclosed design choice, and a FALLBACK ONLY:
// the kill path uses the monster's ExpToGive (or leveldata.KillBase without
// it) whenever a level table is loaded. This is what remains for an export with no exp_unit column.
//
// ROUND 712 CORRECTION: an earlier note here said there is no per-species
// "ExpToGive" to load because Formula_MonsterExpReward (004105d0) reads only
// the level table. That formula is the PvP one (it requires both sides to be
// PCs, 0x4105d9/0x4105e8). A monster kill pays through
// Formula_ExpRewardForContributor (0x410110), whose base is the victim's slot
// 332 -- the reference row's +0x250, characterdata col 79, ExpToGive
// (Monster.ExpToGive, species.ColExpToGive). The kill path uses it; this
// toughness fallback remains only for a level table with no exp_unit.
func ExpFor(maxHP int) int64 {
	if maxHP < 1 {
		return 1
	}
	return int64(maxHP)
}

// SPFor is the disclosed whole-point fallback, used only when no level table is
// loaded and there is therefore no experience to convert.
//
// The normal path does not use it. The game grants skill EXPERIENCE and
// converts it at leveldata.SkillExpPerPoint, carrying the remainder on the
// character; OpenSRO does the same, crediting a kill's own experience as skill
// experience. Granting whole points per kill cannot reproduce that pacing at
// any rate, because it rounds each kill up or down to a whole point.
func SPFor(maxHP int) int64 {
	if maxHP < 10 {
		return 1
	}
	return int64(maxHP) / 10
}

// Hub tracks all live monsters, grouped by zone. Safe for concurrent use.
// In-memory only, same reasoning as world.Hub -- monster state resetting
// on restart is normal, not a bug.
//
// Round 656: the lock is a RWMutex (the reads -- Get, the lists, the window
// queries -- share it), and beside byID the hub keeps the region-cell index
// (cells.go: cells, zoneCells, cellOf), the moving set StepCells walks, and
// each monster's facing. All five are kept by the calls that change them:
// SpawnSpecies files a monster, StepCells re-files it when a step carries it
// over a region line, ApplyDamage's kill takes it out.
type Hub struct {
	mu     sync.RWMutex
	line   combine.Line // the blows (ApplyRolledDamage)
	byID   map[int64]*Monster
	nextID atomic.Int64
	// cells, zoneCells and cellOf are the region-cell index (cells.go).
	cells     map[Cell]*block
	zoneCells map[string]map[Cell]struct{}
	cellOf    map[int64]*block
	steps     uint64 // StepCells calls
	// still is what a script holds (still.go).
	still map[int64]stillness
	// moving is every monster on a leg (Monster.Moving), the only ones a
	// step moves.
	moving map[int64]*Monster
	// facing is each live monster's current facing (Facing).
	facing map[int64]float64
	// lastBlow is when each monster last struck: the re-use gate below.
	lastBlow map[int64]time.Time
	// headingRoll draws a hatch heading (SetSpawnHeadingRoll); nil gives 0.
	// Called under mu, which serialises whatever randomness it holds.
	headingRoll func() float64
	// hits is each monster's damage list: who hit it and for how much, in
	// the order they first hit it (round 657; see Hit). Kept until the
	// monster dies, when ApplyDamageFrom hands it to the caller.
	hits map[int64][]Hit
	// deathLog, when on (LogDeaths), records every kill's id in deaths until
	// DrainDeaths takes them: how the nest scheduler (round 660) learns of a
	// loss without polling every monster it keeps.
	deathLog bool
	deaths   []int64
	// unit is the game-world unit owning the hub (round 869), nil for none.
	unit atomic.Pointer[unitBox]
}

// LogDeaths turns the death log on: from now on every monster ApplyDamage
// kills is recorded until DrainDeaths takes it. cmd/server turns it on for
// the nest scheduler, its only reader; off (the default), nothing is kept.
func (h *Hub) LogDeaths(on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.deathLog = on
	if !on {
		h.deaths = nil
	}
}

// DrainDeaths appends the ids of the monsters killed since the last drain to
// dst, oldest first, and forgets them.
func (h *Hub) DrainDeaths(dst []int64) []int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	dst = append(dst, h.deaths...)
	h.deaths = h.deaths[:0]
	return dst
}

// Hit is one attacker's accumulated damage on one monster -- an entry of the
// engine's per-monster damage list (CGObjMob+0x1ca4, whose entries carry the
// attacker's id at +0x10 and its damage at +0x14; read in the killer pick
// CGObjMob vslot 399 0x4c44a0, round 657). The unique kill notice names its
// killer from this list (session.UniqueKiller).
//
// The damage booked is the blow's own damage as dealt, not clipped to the HP
// the monster had left (INFERRED: the engine's credit site that fills +0x14
// was not read).
type Hit struct {
	AttackerID int64
	Damage     int
}

// NewHub returns an empty Hub.
func NewHub() *Hub {
	return &Hub{byID: make(map[int64]*Monster), lastBlow: make(map[int64]time.Time), hits: make(map[int64][]Hit),
		cells: make(map[Cell]*block), zoneCells: make(map[string]map[Cell]struct{}), cellOf: make(map[int64]*block),
		moving: make(map[int64]*Monster), facing: make(map[int64]float64)}
}

// NewHubAt is NewHub whose monster ids start after base (round 869, OURS): an
// instance layer's hub (internal/gameworld), so no two layers of one process
// hand out the same monster id.
func NewHubAt(base int64) *Hub {
	h := NewHub()
	h.nextID.Store(base)
	return h
}

type unitBox struct{ v any }

// SetUnit records the game-world unit owning h (round 869,
// internal/gameworld.World).
func (h *Hub) SetUnit(u any) { h.unit.Store(&unitBox{u}) }

// Unit is what SetUnit recorded, nil for none.
func (h *Hub) Unit() any {
	if b := h.unit.Load(); b != nil {
		return b.v
	}
	return nil
}

// SetSpawnHeadingRoll installs the roll SpawnSpecies draws each monster's
// Heading from. cmd/server installs Nest_Hatch's (ai.SpawnHeading over its own
// rng) before the first spawn; a test installs a fixed one. The roll is called
// under the hub's lock, so an rng it closes over needs no lock of its own.
func (h *Hub) SetSpawnHeadingRoll(roll func() float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.headingRoll = roll
}

// CounterattackReady reports whether monster id may strike at now, and when
// it may, records the blow. A monster's blows are at least its attack skill's
// ReuseDelay apart (Monster.AttackReuseMs); a monster with no known delay is
// always ready. OpenSRO's monster still strikes only when struck (it has no
// BATTLE loop of its own yet), so this is a ceiling on its cadence, not the
// cadence -- the real one is the skill's re-use delay on its own timer.
func (h *Hub) CounterattackReady(id int64, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.byID[id]
	if !ok {
		return false
	}
	if m.AttackReuseMs > 0 {
		if last, struck := h.lastBlow[id]; struck && now.Sub(last) < time.Duration(m.AttackReuseMs)*time.Millisecond {
			return false
		}
	}
	h.lastBlow[id] = now
	return true
}

// Spawn creates a new monster in zone at (x, y, z) with full HP and returns
// it. The position is this project's own placeholder design -- no real
// per-monster spawn coordinate data exists (see docs/protocol/
// refdata_schema.md); callers (server/cmd/server's monsterSpec) pick a
// fixed anchor point per species so multiple monsters don't stack exactly
// on top of each other, not a claim about the real game's actual spawn
// points.
func (h *Hub) Spawn(zone, name string, x, y, z float64, maxHP, defense, attack int, goldReward int64) *Monster {
	return h.SpawnSpecies(zone, Species{Name: name}, x, y, z, maxHP, defense, attack, goldReward)
}

// Species names a kind of monster both ways the game's tables do: the
// display name and the code name characterdata keys the row by.
type Species struct {
	Defenses    *Defenses // immutable row values, nil for legacy spawns
	Name        string
	CodeName    string
	UniqueBuild UniqueBuild
	// RefObjID is the species' numeric characterdata id -- see
	// Monster.RefObjID, which this populates.
	RefObjID int64
	// Level is the real monster level from characterdata (_RefObjChar col 57).
	Level int
	// Rarity is the monster rank from characterdata (_RefObjChar col 15).
	Rarity int
	// AttackMin/AttackMax are the real damage range of this species' primary
	// attack skill (characterdata col 83 -> that skill's 'att' param). Zero
	// means the caller has none and the flat disclosed Attack is used instead.
	AttackMin, AttackMax int
	// GoldMin/GoldMax are the real per-level gold range (levelgold.txt).
	GoldMin, GoldMax int64
	// ExpToGive is the species' characterdata col 79, the kill's base EXP
	// (slot 332, round 712); HasExpToGive is false when the reference data
	// predates the column, and the kill path falls back (leveldata.KillBase).
	ExpToGive    int64
	HasExpToGive bool
	// Knockdown and KORecoverMs are characterdata cols 81/82 (round 785):
	// bit 0 of Knockdown lets a skill's 'ko' knock the monster down, bit 1
	// lets 'kb' knock it back (Combat_ResolveDamage, READ), KORecoverMs adds
	// to the knockdown's time. HasKnockdown is false without the data.
	Knockdown    int
	KORecoverMs  int
	HasKnockdown bool
	// Country is characterdata col 14 (round 1027): whose gear the monster
	// drops by its level -- 0 China, 1 Europe, 3 either.
	Country int
	// BCRadius is the species' collision radius, characterdata _RefObjChar
	// col 50 (the common record's word at +0xee, IGObj slot 344) -- one of the
	// two radii the attack-distance rule adds to a range (see ApproachBand).
	BCRadius int
	// AttackReuseMs is the ReuseDelay (skilldata column 14) of the species'
	// primary attack skill (characterdata col 83), and AttackRange that
	// skill's Range (column 21, world units). In the real BATTLE state the
	// monster fires that skill through the same action machine a player's
	// cast runs (AITactics_Handler_0e8 -> the tactics' AI-skill Execute), so
	// it cannot strike more often than the skill's re-use delay: Mangyang
	// 3000 ms, Gyo 2000, Yeoha 2500 (read from the retail table 2026-09-19,
	// round 254). Zero means unknown and imposes no cadence.
	AttackReuseMs int
	AttackRange   int
	// Critical is the species' real critical-hit chance, characterdata
	// _RefObjChar col 78. See Monster.Critical.
	Critical int
	// Block is the species' real block chance, characterdata col 76. See
	// Monster.Block.
	Block int
	// HitRate and ParryRate are characterdata cols 77 and 75. See
	// Monster.HitRate.
	HitRate, ParryRate int
	// WalkSpeed/RunSpeed are the species' Speed1 and Speed2, characterdata
	// _RefObjChar cols 46 and 47, in world units per second (ParamKeeper
	// params 23/24; the engine's mover multiplies the object's speed by
	// seconds, CGObjMoverByDest::FUN_0048bff0). cmd/server's monsterSpec
	// carries them per species (round 362's table, re-checked round 536).
	// Zero means unknown: such a monster cannot WANDER (the leg needs a run
	// speed above 1e-6, ai.WanderMinRunSpeed).
	WalkSpeed, RunSpeed float64
	// Skills is every attack skill the species carries, in characterdata
	// column order: cols 83..92 name up to ten skilldata rows, and the
	// engine registers each one that resolves (AI::CTactics::
	// BindSkillsAndRanges 0x53f951..0x53f98a: the ten dwords at
	// RefObjChar+0x260, +0x260 being col 83 by the +0x230 = col 71 anchor of
	// Monster.Critical's run). Skills[0] is therefore the col-83 skill whose
	// numbers AttackReuseMs, AttackRange, AttackMin and AttackMax also carry.
	// The monster AI's BATTLE draws its next swing from this list (ai.
	// PickSkill, round 554); a species with none (a test's, Spawn's) swings
	// the primary fields as before. Four roster species carry a second one;
	// none carries a third (cmd/server's roster, read from the retail tables
	// 2026-09-25).
	Skills []MonsterSkill
	// Summon is a unique's summon selector (round 661): which of its skills
	// summon minions and what they summon. nil for every other species. Its
	// summon skills and its trigger skills are not in Skills (the selectors'
	// RegisterSkill files them apart: Summon_A 0x562060, Summon_B 0x562470,
	// Basic 0x5614d0).
	Summon *SummonAI
	// Triggers is the species' _RefAISkill rows under its tactics (round 661,
	// EXTERNAL rows; the trigger rules READ, round 260), in row order.
	Triggers []AITrigger
}

// SummonKind names a unique's AI-skill selector (internal/nest.SummonKindFor).
type SummonKind uint8

const (
	SummonKindA SummonKind = 1 // AI::CAISkill_Unique_Summon_A
	SummonKindB SummonKind = 2 // AI::CAISkill_Unique_Summon_B
	// SummonKindC is AI::CAISkill_Unique_Summon_C (round 1031): its Skills
	// are empty; what it fights with is Species.Skills and Triggers, each
	// skill used only in its own shape (MonsterSkill.Form).
	SummonKindC SummonKind = 3
)

// SummonAI is a unique's summon selector (round 661). For SummonKindA,
// Skills has exactly four entries, the slots by AI_AttackChance (a zero
// Skill.ID is an empty slot); for SummonKindB, Skills is every summon skill
// in registration order (characterdata cols 83..92).
type SummonAI struct {
	Kind   SummonKind
	Skills []SummonSkill
}

// SummonSkill is one summon skill: the skill as the AI arms it (its
// ReuseDelay paces it like a swing) and its 'ssou' tuples.
type SummonSkill struct {
	Skill  MonsterSkill
	Tuples []SummonTuple
}

// SummonTuple is one {refObjID, class, min, max} of an 'ssou' block
// (internal/nest.SummonTuple, READ layout), its counts as the row gives them
// -- 0..0 spawns nothing, as the executor's own arithmetic does -- with what
// the server spawns for it. Minion is nil for a species the server cannot
// build; such a tuple throws its dice and spawns nothing.
type SummonTuple struct {
	RefObjID int64
	Class    uint8
	Min, Max int
	Minion   *MinionSpec
}

// MinionSpec is a minion species as a spawn needs it: the species, its
// stats and the tactics it runs under (its own DB row, or nil for the
// stand-ins).
type MinionSpec struct {
	Species                Species
	MaxHP, Defense, Attack int
	Gold                   int64
	Tactics                *Tactics
}

// AITrigger is one _RefAISkill row bound to a skill of the monster's list:
// AI::CAISkill_Basic's trigger entry (RegisterSkill 0x5614d0 files a skill
// with a row there, not on the attack list), checked before the draw
// (CheckTriggers 0x561a50). Type 0 fires once a life when the HP percent is
// at or below Data; type 1 every Data ms (Option bit 0: at the first
// evaluation).
type AITrigger struct {
	Skill  MonsterSkill
	Type   uint8
	Data   int
	Option int
	// Summon is what the skill summons when its row carries 'ssou' and its
	// selector is Summon_C (round 1031); nil otherwise.
	Summon *SummonSkill
}

// MonsterSkill is one attack skill as the monster AI draws and fires it:
// its skilldata id, the numbers the draw and the swing read off the row --
// ReuseDelay (column 14, ms), Range (column 21, world units) and
// AI_AttackChance (column 66, CRefSkill+0x164 in PickSkill 0x561b00) -- and
// the min and max of its 'att' block (values [2] and [3] of the six-word run
// at CRefSkill+0x230, docs/protocol/skill_params.md "Fixed-run codes").
// A skill whose Chance is 0 is never drawn (`cmp word [esi+0x164],0; je` at
// 0x561c26). A skill whose AttMax is 0 -- MSKILL_CH_WATERGHOST_ATTACK02 169,
// att 9,0,0,0,100 beside a `ps` param 28787 (34,100,16) whose effect
// OpenSRO has no status system for -- deals nothing (session.monsterStrike
// resolves it to 0 explicitly rather than falling through to the flat
// disclosed Attack). The 'att' percent (value [1]) is not applied to a
// monster's blow, as it never has been (deferred, mob-monster-att-percent).
type MonsterSkill struct {
	ID int64
	// Form is the shape the skill is used in under SummonKindC, and Shape the
	// shape firing it gives the monster ('msch' 5 or 6); 0 for every other
	// skill (round 1031, internal/nest FormOf and ShapeOf).
	Form, Shape    uint8
	ReuseMs, Range int
	AttMin, AttMax int
	// AttPercent and AttType are the skill's 'att' value[1] (the damage
	// percentage) and value[0] (the type mask, AttackType) -- round 875. READ:
	// Formula_MitigatePhysicalDamage / _MagicalDamage s:0x40e56e / s:0x40e8fd
	// multiply the mitigated blow by value[1] / 100, and the mask's 0x4 / 0x8
	// bits pick the physical or the magical formula (s:0x58f15d / s:0x58f186).
	// MEASURED: a level-104 monster's 76 % two-hit skill and its
	// 152 % skill land on the same defender in that proportion. A zero
	// percentage is "not known" (an older export) and leaves the blow whole; a
	// zero type is physical (AttackType.Known).
	AttPercent int
	AttType    int
	// Hits is how many blows one swing of the skill lands: the row's 'mc'
	// count (refdata.Skill.HitCount). Round 880. READ: Combat_ResolveDamage
	// (s:0x58e5f0) runs its whole resolution once per count -- each blow its
	// own damage roll, its own critical and its own block. MEASURED: a
	// level-104 monster's 76 % skill with a count of 2 lands two numbers a
	// swing (442 and 463; 1815 and 1815 at the bottom of its range under a
	// decay; a critical 3888 beside a plain 2144), where its 152 % skills
	// with a count of 1 land one. 0 reads as 1.
	Hits   int
	Chance int
	// Status is the skill's status runs, refdata.Skill.StatusParams
	// (statuseffect.ParseRuns reads it): what a blow of this skill applies to
	// the character it lands on (round 659). "" applies nothing.
	Status string
	// ActionMs is how long the swing holds the monster: skilldata's
	// PreparingTime + CastingTime + ActionDuration (cols 7-9). READ: a
	// monster's swing is a 0x7070 skill command (Handler_0e8 0x5472a0 ->
	// 0x5411a0), whose action stands in phase 3 until now - phaseStart >
	// CastingTime + ActionDuration (the server's CastingTime includes
	// PreparingTime, auto_command.md) before anything else runs. Round 812.
	ActionMs int
	// HoldMs is the base D of the hold a swing of this skill puts on the
	// monster's AI, D + rand % D ms (round 880, session.swingHold; READ
	// s:0x5a1a40): PreparingTime + CastingTime + ActionDuration for a row of
	// Basic_Activity 2 with an ActionDuration, else its ReuseDelay. 0 (a
	// hand-typed roster row) reads as ReuseMs.
	HoldMs int
	// CritAdd and CritPct are the skill's 'cr' value[0] and value[1]
	// (CRefSkill+0x244): a blow's critical is round(p12) + round(p12 x
	// CritPct/100) + CritAdd, physical blows only -- READ round 894,
	// Combat_ResolveDamage s:0x58e5f0 (session.monsterCritChance). 0 on a
	// hand-typed roster row and on a skill export without the Params column.
	CritAdd, CritPct int
	// Knock is the row's 'ko' / 'kb' / 'da' and ActionDuration (round 894,
	// SkillKnock): the knockdown and knockback a swing rolls on its target.
	Knock SkillKnock
	// Area is the row's offensive 'efr' collector for players.
	Area SkillArea
}

// SkillArea is the shape, radius, target cap and per-target falloff of a
// hostile skill. A zero kind leaves the swing single-target.
type SkillArea struct {
	Kind, Radius, Limit, Falloff int
}

// SpawnSpecies is Spawn with the species' code name carried along, so the
// client can resolve the model without depending on the display name.
//
// Both return the hub's LIVE record, not a copy. Its position and motion
// (StepCells, SetMotion, StopMotion -- the monster AI moves it every tick while
// -monster-ai is on) and its HP (ApplyDamage) change under h.mu, so a holder
// may read without the lock only what is fixed at spawn: the id, the species
// fields, the zone and the Heading. Everything else is read through Get (round 539; round
// 536's review). Today's callers -- cmd/server's maintainMonster and gm's
// spawn -- read only ID, Name, Zone and Level.
func (h *Hub) SpawnSpecies(zone string, species Species, x, y, z float64, maxHP, defense, attack int, goldReward int64) *Monster {
	// The engine scales a ranked monster's HP by its rank (champion x2, elite
	// x4, giant x20, titan x100 -- RarityHPPercent, read from CGObjMob::
	// PublishStats); the authored row is the general's figure.
	return h.SpawnHatched(zone, species, x, y, z, maxHP, defense, attack, goldReward, Hatch{HomeX: x, HomeZ: z})
}

// Hatch is what a nest's hatch adds to a spawn (round 660, internal/nest):
// where the monster's home is -- the nest's own position, which AI::CTactics::
// Attach stores at ctx+0x1b4 and the roam radius and HOMING measure from,
// while the monster itself hatches up to the nest's generate radius away
// (GObjPC::FUN_00531240) -- the party flag, and the tactics it runs under.
type Hatch struct {
	HomeX, HomeZ float64
	Party        bool
	Tactics      *Tactics
	// Heading, when HasHeading, replaces the random hatch heading: a unique
	// (rank 3) faces its nest row's own direction (Nest_Hatch 0x5609bf, the
	// row's +0x1c word / 65535 x 360 degrees; round 661 -- see SpawnHatched).
	Heading    float64
	HasHeading bool
	// Leader is Monster.Leader (a summoned minion's unique, round 661).
	Leader int64
	// HasHeight is Monster.HasHeight (round 879).
	HasHeight bool
	// HP, when positive, is what is left of its health (round 1065).
	HP int
}

// Tactics is the slice of a _RefTactics row (EXTERNAL: the Eternity DB, round
// 658; the columns' meanings READ off RefTactics_ExtractData 0x6aaab0 and
// their readers, docs/protocol/monster_ai.md) the monster AI runs a monster
// by, with the roam radius its nest gives it. internal/nest builds it; the
// session's brain reads it in place of internal/ai's stand-in constants.
type Tactics struct {
	ID int64
	// SightRange is column 6 (+0x14), the detection distance: the acquisition
	// radius is BCRadius + this; 0 installs no acquire behaviour.
	SightRange int
	// AggressType/AggressData are columns 7/8 (+0x18/+0x1c): the aggression
	// byte AI::CTactics::Init copies to ctx+0x168 (mode 2 rolls it against
	// the percent), and AITactics_AcquireTarget scans only while it is 0 or 3
	// -- so 0 is aggressive and 1 passive (ai.Aggressive, READ 0x53f5be,
	// 0x547958).
	AggressType uint8
	AggressData int
	// ChangeTarget is column 9 (+0x20), the retarget rule. Carried; the
	// runtime keeps its first-attacker stand-in (the threat table has no hate
	// values yet).
	ChangeTarget uint8
	// TraceBoundary/TraceData are columns 35/36 (+0x79/+0x7c): the chase
	// switch and the give-up distance (ai.TargetWithinChaseRange, GiveUpCode).
	TraceBoundary uint8
	TraceData     int
	// HomingType is column 37 (+0x80), the roam-radius rule
	// (ai.WithinRoamRadius: 0 the radius, 1 x1.5, >= 2 never home).
	HomingType uint8
	// FleeType is column 40 (+0x89), the reach rule
	// (AITactics_TargetOutOfReach 0x548120).
	FleeType uint8
	// Flags is column 42 (+0x90), the flag word (the scan's fast timer).
	Flags uint32
	// RoamRadius is ctx+0x1cc as AI::CTactics::Attach (0x53f2a0) stores it
	// for a monster with a nest: the nest row's column 9 (+0x20).
	RoamRadius float64
}

// SpawnHatched is SpawnSpecies with a nest's hatch: the home the monster roams
// from and runs back to, its party flag -- ten times the rank's HP
// (ScaleHPForMonster) -- and its tactics.
func (h *Hub) SpawnHatched(zone string, species Species, x, y, z float64, maxHP, defense, attack int, goldReward int64, hatch Hatch) *Monster {
	maxHP = ScaleHPForMonster(maxHP, species.Rarity, hatch.Party)
	h.mu.Lock()
	defer h.mu.Unlock()

	id := h.nextID.Add(1)
	m := &Monster{ID: id, Name: species.Name, CodeName: species.CodeName, RefObjID: species.RefObjID, Level: species.Level, Rarity: species.Rarity, BCRadius: species.BCRadius, AttackReuseMs: species.AttackReuseMs, AttackRange: species.AttackRange, Critical: species.Critical, Block: species.Block, HitRate: species.HitRate, ParryRate: species.ParryRate, Zone: zone, X: x, Y: y, Z: z, MaxHP: maxHP, HP: maxHP, Defenses: species.defenses(defense), Attack: attack, AttackMin: species.AttackMin, AttackMax: species.AttackMax,
		GoldReward: goldReward, GoldMin: species.GoldMin, GoldMax: species.GoldMax, ExpReward: ExpFor(maxHP), SPReward: SPFor(maxHP), ExpToGive: species.ExpToGive, HasExpToGive: species.HasExpToGive, Knockdown: species.Knockdown, KORecoverMs: species.KORecoverMs, HasKnockdown: species.HasKnockdown, Country: species.Country,
		WalkSpeed: species.WalkSpeed, RunSpeed: species.RunSpeed, Skills: species.Skills, HomeX: hatch.HomeX, HomeZ: hatch.HomeZ, DestX: x, DestZ: z,
		Party: hatch.Party, Tactics: hatch.Tactics, Summon: species.Summon, Triggers: species.Triggers, Leader: hatch.Leader,
		UniqueBuild: species.UniqueBuild, HasHeight: hatch.HasHeight, Body: byte(rand.Intn(32768))}
	// The hatch heading. Nest_Hatch (0x005607b0) rolls a random one only for
	// a species of the roster's TypeID shape whose rarity is not 3: `cmp
	// [edi+0x89],3` at 0x5609b6, whose `jne` at 0x5609bd jumps to the rand()
	// path at 0x5609ee (ai.SpawnHeading; re-read in srv.asm, round 544). A
	// rarity-3 species of that shape falls through to 0x5609bf, and every
	// other shape jumps to 0x560a1b, and both take the nest row's own
	// direction instead: the row's +0x1c word (fild, then / 65535.0 * 360.0
	// * pi/180 -- the doubles at 0xb45c28, 0xb45c30 and 0xb45e00, which
	// round 239's row reads and round 547 read back with objdump -s:
	// 40efffe000000000, 4076800000000000, 3f91df46a0000000), which OpenSRO
	// does not hold
	// (docs/protocol/monster_ai.md, "The _RefNest row", row 8). DISCLOSED:
	// this roll runs for every species, whatever its rarity or shape, so a
	// rarity-3 or other-shape species added later would hatch facing a
	// random heading the engine would not give it. Every roster species
	// today is that shape and rank 0 (ai.SpawnHeading's note; cmd/server's
	// roster), so no spawned monster is affected.
	if hatch.HP > 0 {
		m.HP = min(hatch.HP, m.MaxHP)
	}
	if hatch.HasHeading {
		// Round 661: a unique hatched from its DB nest faces the row's
		// direction, the engine's path for rank 3 (0x5609bf above).
		m.Heading = hatch.Heading
	} else if h.headingRoll != nil {
		m.Heading = h.headingRoll()
	}
	h.byID[id] = m
	h.facing[id] = m.Heading
	h.fileLocked(m, CellOf(zone, x, z))
	metrics.MonsterSpawned()
	return m
}

// Get returns a copy of the monster with the given ID, if it's still alive.
func (h *Hub) Get(id int64) (Monster, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	m, ok := h.byID[id]
	if !ok {
		return Monster{}, false
	}
	return *m, true
}

// InZone returns a snapshot of every live monster currently in zone. Used
// so a client can discover monster IDs to attack -- without this, a
// client has no way to learn a monster's ID at all (it's never broadcast
// on its own; only Attack's responses reference an ID the caller already
// supplied).
//
// Round 656: it reads the zone's cells (cells.go) rather than every monster
// alive, and the monster list no longer calls it -- a player is sent the
// monsters of its area of interest (session/aoi.go). What it returns is
// unchanged: every monster of the zone, in no particular order.
func (h *Hub) InZone(zone string) []Monster {
	h.mu.RLock()
	defer h.mu.RUnlock()

	var out []Monster
	for c := range h.zoneCells[zone] {
		for _, r := range h.cells[c].monsters() {
			out = append(out, *r.m)
		}
	}
	return out
}

// ApplyDamage reduces monster id's HP by amount (never below 0) and
// returns the updated monster, whether this hit killed it, and whether the
// monster existed at all. A dead monster is removed from the hub as part
// of this call -- callers that want a respawn need to Spawn a new one.
// The blow is credited to nobody; ApplyDamageFrom credits an attacker.
func (h *Hub) ApplyDamage(id int64, amount int) (monster Monster, died bool, ok bool) {
	monster, died, ok, _ = h.ApplyDamageFrom(id, 0, amount)
	return
}

// ApplyDamageFrom is ApplyDamage with the blow credited to attacker on the
// monster's damage list (Hit), attacker 0 crediting nobody. On the killing
// blow the whole list comes back, in first-hit order, and the hub forgets it
// with the monster; on any other blow the list is nil.
func (h *Hub) ApplyDamageFrom(id, attacker int64, amount int) (monster Monster, died bool, ok bool, hits []Hit) {
	return h.ApplyRolledDamage(id, attacker, func(int) int { return amount })
}

// ApplyRolledDamage settles the pre-rolled hits against the HP at impact.
// The callback runs once under the monster lock if the target still exists.
// It must only do arithmetic on the prepared roll, with no other locks or I/O.
func (h *Hub) ApplyRolledDamage(id, attacker int64, settle func(hp int) int) (monster Monster, died bool, ok bool, hits []Hit) {
	h.line.Do(&h.mu, func() { monster, died, ok, hits = h.applyRolledDamageLocked(id, attacker, settle) })
	return monster, died, ok, hits
}

func (h *Hub) applyRolledDamageLocked(id, attacker int64, settle func(hp int) int) (monster Monster, died bool, ok bool, hits []Hit) {
	m, exists := h.byID[id]
	if !exists {
		return Monster{}, false, false, nil
	}

	amount := settle(m.HP)
	if s, on := h.still[id]; on && s.safe && time.Now().Before(s.until) {
		amount = 0
	}
	if attacker != 0 && amount > 0 {
		list := h.hits[id]
		found := false
		for i := range list {
			if list[i].AttackerID == attacker {
				list[i].Damage += amount
				found = true
				break
			}
		}
		if !found {
			list = append(list, Hit{AttackerID: attacker, Damage: amount})
		}
		h.hits[id] = list
	}

	if amount > 0 {
		if attacker != 0 {
			metrics.Damage("monster", "attack", amount)
		} else {
			metrics.Damage("monster", "effect", amount)
		}
	}
	m.HP -= amount
	if m.HP < 0 {
		m.HP = 0
	}
	result := *m

	if m.HP == 0 && !m.Structure {
		delete(h.byID, id)
		delete(h.moving, id)
		delete(h.facing, id)
		delete(h.still, id)
		delete(h.lastBlow, id) // a dead monster's re-use gate is never asked again
		h.unfileLocked(id)
		if h.deathLog {
			h.deaths = append(h.deaths, id)
		}
		hits = h.hits[id]
		delete(h.hits, id)
		metrics.MonsterKilled()
		return result, true, true, hits
	}
	return result, false, true, nil
}

// Remove takes monster id out of the hub without a death (round 674): no blow,
// no credit, its damage list dropped with it. It is retail's removal --
// SetLifeState(3, 0xff, 0), which the main loop turns into the object's
// deletion and which broadcasts no death (session's safe regions, the
// internal/safezone package note) -- for a monster that walked into a town.
//
// The removal is booked on the death log (LogDeaths) as a death is: the log is
// how the nest scheduler learns a hatch is gone, and its loss is the nest's
// like any other. INFERRED: the engine's nest hook for a lost hatch
// (AI::CNest::OnHatchedRemoved, 0x560d00) has no caller found (round 239),
// so whether it runs for a removal as well as a death is not read; a nest
// that never learned of the removal would stop hatching once its cap was
// spent.
func (h *Hub) Remove(id int64) (Monster, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, exists := h.byID[id]
	if !exists {
		return Monster{}, false
	}
	result := *m
	delete(h.byID, id)
	delete(h.moving, id)
	delete(h.facing, id)
	delete(h.still, id)
	delete(h.lastBlow, id)
	delete(h.hits, id)
	h.unfileLocked(id)
	if h.deathLog {
		h.deaths = append(h.deaths, id)
	}
	metrics.MonsterRemoved()
	return result, true
}

// Hits is a copy of monster id's damage list so far, in first-hit order.
func (h *Hub) Hits(id int64) []Hit {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Hit(nil), h.hits[id]...)
}

// ChanceRollSides is the number of distinct values the game's chance roll can
// take: rand() % 101, an integer in [0, 100] INCLUSIVE. Not 100 -- the modulus
// in the binary is 0x65.
const ChanceRollSides = 101

// CriticalMultiplier is what a critical hit does: it doubles.
//
// Formula_MitigatePhysicalDamage builds a damage multiplier, 1.0 by default and
// `GetParam(189) + 2.0` for a berserk attacker, and then
//
//	if (flags & 2) { multiplier = multiplier + multiplier }
//
// before multiplying the already-mitigated damage by it. Bit 1 of those flags is
// set by Combat_ResolveDamage when the critical roll succeeds, so an ordinary
// critical turns 1.0 into 2.0. It doubles whatever the multiplier already is,
// which is why a berserk critical is 4.6x rather than 2.3x + 2.
const CriticalMultiplier = 2

// RollChance is the game's own chance roll, used for criticals and blocks.
//
// RECOVERED 2026-09-15 from FUN_00599cc0, reached through FUN_005a1a20 from
// Combat_ResolveDamage:
//
//	if chance == 0            -> fail, no roll taken
//	if chance >= 100          -> succeed, no roll taken
//	otherwise                 -> succeed when chance >= rand() % 101
//
// so the roll is inclusive at both ends and a chance of 100 is a certainty
// rather than a 100-in-101 near-certainty.
//
// NOW MODELLED, 2026-09-16, and this note used to say otherwise. The real
// function also keeps a per-actor accumulator, raised by `chance` on every
// failure and dropped by 100 on every success, and rolls against that
// accumulated value rather than the raw chance -- bad-luck protection. The
// blocker recorded here was "reproducing it needs per-actor state this project
// does not carry", which stopped being true once the package grew trackers of
// its own. See RollChanceTracked and ChanceTracker in chancememory.go.
//
// RollChance itself is unchanged and stays the memoryless roll: it is what a
// nil tracker falls back to, and what every test asserting an exact outcome
// depends on.
//
// r is the source of randomness. A nil r takes the MAXIMUM outcome -- any
// positive chance succeeds -- which is the same convention RollDamage and
// RollGold already use in this package, and is what lets a caller switch the
// randomness off and still assert exact numbers. Getting this backwards is a
// silent failure rather than a loud one: internal/session's TestMain nils the
// generator on purpose, so a nil-means-never rule made every critical in every
// session test quietly impossible.
func RollChance(chance int, r *rand.Rand) bool {
	if chance <= 0 {
		return false
	}
	if chance >= 100 || r == nil {
		return true
	}
	return chance >= r.Intn(ChanceRollSides)
}

// Blow is one resolved strike: what it did, and which of the game's outcomes
// it took.
type Blow struct {
	Damage   int
	Critical bool
	Blocked  bool
	// Held is what a blocked blow would have dealt, worked out only when
	// HitModifiers.KeepBlocked asks for it (the block's damage return).
	Held int
}

// ResolveBlow runs the game's damage pipeline once, in the order the engine
// runs it. Every attack in OpenSRO goes through here -- a player hitting a
// monster, a monster's counterattack, and one player duelling another -- so the
// three cannot drift apart again.
//
// They had. The PvE path collected six recoveries in a row (the mitigation
// shape, berserk, the level term, criticals, blocking, the death penalty) while
// the duel path kept the bare `base - armor` it was written with, and the
// grounding audit went on claiming PvP "reuses the same combat model". That is
// what duplicated logic does; one function is the fix.
//
// The order is the real one, from Formula_MitigatePhysicalDamage:
//
//	a successful BLOCK skips everything -- the real resolve function jumps past
//	  every Formula_Mitigate* call, so no damage is computed at all
//	otherwise  mitigate:  damage / (1 + pct/100) - flat
//	then       multiply:  x2 on a critical (the engine doubles a multiplier
//	                      berserk may already have raised)
//	then       scale:     the level-difference term, applied last
//
// Berserk is NOT applied here. It is per-character state this package does not
// hold, and the caller that has it applies it between the critical and the
// level term -- see session's use of berserk.Tracker.Boost.
//
// r is the source of randomness; a nil r takes the maximum outcome on every
// roll, the same convention RollDamage and RollChance use.
//
// mem carries the engine's per-actor bad-luck accumulators (see
// chancememory.go). It may be nil, in which case both rolls are memoryless --
// which is what every test that asserts an exact outcome relies on. The BLOCK
// roll is the defender's and the CRITICAL roll is the attacker's, so the two
// draw on different actors' streaks, which is why ChanceMemory carries both
// ids rather than one.
func ResolveBlow(base int, mitigationPercent float64, flat, critChance, blockChance, attackerLevel, defenderLevel int, r *rand.Rand, mem *ChanceMemory) Blow {
	if mem.roll(blockChance, r, mem.defender(), ChanceBlock) {
		return Blow{Blocked: true}
	}
	out := Blow{Damage: MitigateDamage(base, mitigationPercent, flat)}
	if mem.roll(critChance, r, mem.attacker(), ChanceCritical) {
		out.Damage *= CriticalMultiplier
		out.Critical = true
	}
	// Both levels must be known. A zero is "not set", not "level zero".
	if attackerLevel > 0 && defenderLevel > 0 {
		out.Damage = ApplyLevelAdvantage(out.Damage, attackerLevel, defenderLevel)
	}
	// Stage 16: the engine's floor band, applied after the level term and
	// before the attacker percentages OpenSRO cannot reach. See
	// ApplyFloorBand.
	out.Damage = ApplyFloorBand(out.Damage, base, r)
	return out
}

// HitModifiers keeps the two sides of the floor band separate. Applying
// protection after the floor can reduce a hit the floor just rescued.
// READ 0x40e5a4..0x40e793, 0x40e921..0x40eb45.
type HitModifiers struct {
	Power   float64 // attack bonuses, absorption and Berserk
	Balance float64 // player STR or INT against highest level
	Final   float64 // outgoing and incoming damage multipliers
	Magical bool
	// KeepBlocked works a blocked blow out as well, into Blow.Held: the
	// engine does when the defender holds a 'bldr' (Combat_ResolveDamage's
	// block branch, target+0xd2c, READ).
	KeepBlocked bool
}

func NeutralModifiers() HitModifiers {
	return HitModifiers{Power: 1, Balance: 1, Final: 1}
}

// ResolveModifiedBlow retains fractional damage until the final conversion.
//
// A skill carries a damage
// percentage, applied where the engine applies it: after the mitigation and its
// clamp at 0 and BEFORE the critical, the level term and the floor band
// (Formula_MitigatePhysicalDamage stage 6, s:0x40e56e; the magical twin
// s:0x40e8fd -- READ, docs/protocol/damage_pipeline.md). Round 875: a monster's
// skill blow. percent <= 0 leaves the blow whole (an export without the
// column); SkillPercentZero is a real zero.
//
// The pipeline is carried in floats and the result truncated, as the engine's
// is (stage 19: `or eax,0xc00` before `fistp`); a computed 0 becomes 1
// (Combat_ResolveDamage's floor). MEASURED on a defender with phy def 3182.49
// and an accessory absorption of 119.8 %: a level-104 monster's 152 % skill
// of 6969..8038 landed 572..688 per hit, and after a decay of 2000 flat
// 3021..3559 (a critical 7008); its 76 % skill never cleared 5 % of its
// base before the decay and landed floor-band amounts (13..689).
func ResolveModifiedBlow(base float64, percent int, mitigationPercent float64, flat float64, critChance, blockChance, attackerLevel, defenderLevel int, r *rand.Rand, mem *ChanceMemory, mods HitModifiers) Blow {
	// The critical roll spends its chance even when a subsequent block
	// cancels the hit. Only a landed hit reports a critical.
	critical := mem.roll(critChance, r, mem.attacker(), ChanceCritical)
	if mem.roll(blockChance, r, mem.defender(), ChanceBlock) {
		out := Blow{Blocked: true}
		if mods.KeepBlocked {
			mods.KeepBlocked = false
			out.Held = ResolveModifiedBlow(base, percent, mitigationPercent, flat, 0, 0, attackerLevel, defenderLevel, r, nil, mods).Damage
		}
		return out
	}
	if mitigationPercent < 0 {
		mitigationPercent = 0
	}
	d := base/(1+mitigationPercent/100) - flat
	if d < 0 {
		d = 0
	}
	d = ApplySkillPercent(d, percent)
	d *= mods.Power
	var out Blow
	if critical {
		d *= CriticalMultiplier
		out.Critical = true
	}
	if attackerLevel > 0 && defenderLevel > 0 {
		d *= LevelAdvantage(attackerLevel, defenderLevel)
	}
	d *= mods.Balance
	if percent != SkillPercentZero && base > 0 && d < base*FloorBandThreshold {
		v := base * FloorBandScale / 100
		if mods.Magical {
			v = max(1, math.Trunc(v))
		}
		if v <= 0 {
			v = 1
		}
		frac := 1.0
		if r != nil {
			frac = float64(r.Intn(FloorBandRandMax+1)) / FloorBandRandMax
		}
		d = 1 + (v-1)*frac
	}
	d *= mods.Final
	if d > MaxDamage {
		d = MaxDamage
	}
	out.Damage = int(d)
	if out.Damage < 1 {
		out.Damage = 1
	}
	return out
}

// FloorBandThreshold, FloorBandScale and FloorBandRandMax are the engine's
// low-end reshaping constants, all three read out of .rdata.
const (
	// FloorBandThreshold is the fraction of the PRE-mitigation base below
	// which a blow is reshaped. `.rdata 0x00b45f60` = 0.05.
	FloorBandThreshold = 0.05
	// FloorBandScale divides the surviving damage. The engine multiplies by
	// `.rdata 0x00b45c60` = 10 and divides by 100, i.e. a tenth.
	FloorBandScale = 10.0
	// FloorBandRandMax is `RAND_MAX`, `.rdata 0x00b45af8` = 32767, the
	// divisor the engine interpolates against.
	FloorBandRandMax = 32767
)

// ApplyFloorBand is stage 16 of Formula_MitigatePhysicalDamage
// (docs/protocol/damage_pipeline.md): a blow that has been mitigated below 5%
// of its pre-mitigation base is NOT simply floored at 1. It is reshaped to a
// tenth of the BASE, floored at 1, and then randomised uniformly between 1 and
// that value:
//
//	40e6eb  if (damage < base * 0.05):
//	40e706      band = base * 10 / 100           // a tenth of the base, NOT of damage
//	40e716      if (band <= 0) band = 1
//	40e729      r = rand()                        // 0x9dd338
//	40e732      damage = 1 + (band - 1) * r / 32767
//
// So a heavily out-geared hit lands for a small RANDOM amount rather than a
// constant 1. This is a different clamp from the floor of 1 that
// Combat_ResolveDamage applies later, which catches a zero; this one reshapes
// the whole low end.
//
// CORRECTED 2026-09-18: the tenth is of `base`, not of `damage`. The asm at
// 40e6f9..40e706 leaves the FPU stack holding the BASE (`[esp+0x28]`, the same
// value the 5% threshold compares against) when it multiplies by 10 and divides
// by 100 -- an fstp st(1) after the compare pops the mitigated damage off and
// leaves the base on top. The earlier reading took it as `damage * 10/100`,
// which is degenerate: in this branch damage is already below 5% of base, so a
// tenth of it is always ~1, i.e. the same constant-1 the doc says this stage
// exists to AVOID. A tenth of the base is a meaningful minimum (1..10% of the
// attacker's attack), which is what "lands for a small RANDOM amount" means.
//
// A nil r takes the maximum outcome, the convention RollDamage and RollChance
// already use, which leaves the tenth undisturbed.
func ApplyFloorBand(damage, base int, r *rand.Rand) int {
	if base <= 0 || float64(damage) >= float64(base)*FloorBandThreshold {
		return damage
	}
	v := float64(base) * FloorBandScale / 100
	if v <= 0 {
		v = 1
	}
	frac := 1.0
	if r != nil {
		frac = float64(r.Intn(FloorBandRandMax+1)) / FloorBandRandMax
	}
	out := int(math.Round(1 + (v-1)*frac))
	if out < 1 {
		out = 1
	}
	return out
}

// MasteryDamageCap is the ceiling on the mastery percentage that scales base
// damage, `cmp al,0x5a` in Combat_ResolveDamage at 0x0058f2c1, 0x0058f2d7,
// 0x0058f97d and 0x0058f993 -- four sites, the same constant.
//
// FOUND BY AUDIT, not by reading. After a decompiler-rendered bound nearly
// shipped as 49 instead of 50 (see guild.MaxHostileGuilds), every unsigned
// bound inside the 161 functions this project cites was re-read in assembly:
// 54 comparisons. Most confirmed a shipped constant -- 13 in
// CGItemEquip::CanBeEquipedAt is equipment.MaxEquipSlots, 3 and 7 in
// HandleSiegeRequest are the fortress-war requirements, 40 in the siege module
// is the -20..+20 tax range biased by 20. These four were the largest thing the
// audit found that nothing claimed.
const MasteryDamageCap = 90

// MasteryDamagePercent is what FUN_0059e770 returns: the character's level in
// the higher of the skill's two required masteries.
//
//	if (ctx == 0 || ctx[0x574] == 0) return 0;
//	a = 1; b = 1;
//	if (ctx[0xa0] != 0) a = masteryLevel(slot1);
//	if (ctx[0xa4] != 0) b = masteryLevel(slot2);
//	return max(a, b);
//
// `masteryLevel` is FUN_0059e750, which resolves the mastery on the character's
// `+0xa30` container and returns the byte at `record[+8] + 0x20` -- the level.
// So it is the CHARACTER's level in that mastery, not the skill's requirement.
//
// The defaults matter: a skill with a mastery slot the character has no level
// in still contributes 1, not 0. The engine returns 0 for an attack with no
// skill record AND for a record whose CRefSkill+0x574 is 0 -- the full test at
// Skill_GetRequiredMasteryLevel (0x59e770) is `rec != 0 && rec[+0x574] != 0`,
// and +0x574 is written only by the row's `getv MAAT` parameter
// (SkillGlobal::RefSkill_ParseParams 0x587630). refdata does not export that
// flag yet, so hasSkill cannot carry it (round 505, docs/TODO.md).
func MasteryDamagePercent(hasSkill, slot1, slot2 bool, level1, level2 int) int {
	if !hasSkill {
		return 0
	}
	a, b := 1, 1
	if slot1 {
		a = level1
	}
	if slot2 {
		b = level2
	}
	if a < b {
		return b
	}
	return a
}

// ClampMasteryPercent is the call-site clamp, and it is NOT min(pct, 90).
// Combat_ResolveDamage computes the percentage twice, off two different attack
// records, and picks between them:
//
//	0058f2c1  cmp al,0x5a ; mov [esp+0x68],al ; jbe done   ; p1 <= 90 -> p1
//	0058f2cd  mov [esp+0x68],0x5a                          ; else 90
//	0058f2d7  cmp al,0x5a ; jbe done                       ; p2 <= 90 -> keep 90
//	0058f2db  mov [esp+0x68],al                            ; else p2
//
// so: p1 if p1 <= 90, otherwise max(90, p2). A plain `min` would be wrong in
// the one case the engine bothered to write four instructions for -- when BOTH
// exceed 90 the result is p2, which is above the cap.
//
// What the second record is has NOT been identified; it is the object the
// mitigation formula receives as its context, distinct from the one the first
// percentage is read off. Pass secondary equal to primary when there is only
// one, which is what OpenSRO does.
func ClampMasteryPercent(primary, secondary int) int {
	if primary <= MasteryDamageCap {
		return primary
	}
	if secondary <= MasteryDamageCap {
		return MasteryDamageCap
	}
	return secondary
}

// MasteryDamageScale is stage 1's multiplier: `1 + pct/100`.
//
// FUN_0040dce0, which docs/protocol/damage_pipeline.md listed as
// `FUN_0040dce0(ctx, defender, damage)` -> base, takes no damage argument at
// all. Its real shape is
//
//	fVar9 = FUN_0040db50(ctx)                    ; the weapon/skill roll
//	fVar1 = (float)param_2 / 100.0 + 1.0         ; param_2 is a PERCENTAGE byte
//	fVar3 = fVar1 * (float)fVar9
//
// so **stage 1 is `roll * (1 + masteryPercent/100)`**, and the byte the caller
// spends four instructions clamping is that percentage. The page described the
// argument as damage; it is mastery.
func MasteryDamageScale(pct int) float64 {
	if pct < 0 {
		pct = 0
	}
	return 1 + float64(pct)/100
}

// ApplyMasteryScale scales a rolled base by MasteryDamageScale, rounding the
// way every other integer step in this package does.
func ApplyMasteryScale(base, pct int) int {
	if base <= 0 {
		return base
	}
	return int(math.Round(float64(base) * MasteryDamageScale(pct)))
}

// MaxDamage is the engine's ceiling on a single blow: **16,777,215**.
//
// RECOVERED 2026-09-20 (round 320), reading the tail of
// `Formula_MitigatePhysicalDamage` (`0x0040e450`) that this project had left
// unread -- docs/protocol/damage_pipeline.md carried "stages past 17 run to
// 40e819 and are not yet read" for as long as the page has existed.
//
// The function ends by comparing the accumulated damage against the double at
// `.rdata 0x00b46110` and, when it is exceeded, replacing it with the float at
// `0x00b46108`. Both hold the same number, 16777215.0 = 2^24 - 1: the largest
// integer a float32 still counts one by one. The result is then converted with
// the rounding mode forced to truncate (`or eax, 0xc00` before `fistp`), so a
// fractional blow loses its fraction rather than rounding up.
//
// `Formula_MitigateMagicalDamage` (`0x0040e830`) carries the same two constants,
// which is the confirmation rather than the finding.
//
// It is unreachable with today's content -- nothing OpenSRO spawns can deal
// sixteen million -- and it is here because a ceiling that exists in the engine
// should exist in the reimplementation, cited, rather than being discovered as
// a divergence later.
const MaxDamage = 16777215

// CapDamage applies the engine's ceiling and truncation to a blow.
func CapDamage(damage int) int {
	if damage > MaxDamage {
		return MaxDamage
	}
	return damage
}

// UniqueBuild is set only for paired field-unique rotations. A zero
// value leaves the monster available to all characters.
type UniqueBuild uint8

const (
	UniqueAny UniqueBuild = iota
	UniqueSTR
	UniqueINT
)
