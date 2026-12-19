package session

// A character's buffs in its stats (round 785): every stat function reads
// its gear's value and passes it through buffStat with the param it is,
// which applies the active records' writes the way EvaluateParam
// (0x4b3740) combines entries -- (gear + flat) x (1 + pct/100) x mult
// (buff/stats.go). docs/protocol/skill_stats.md has the table.

import (
	"context"
	"log/slog"
	"math"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// buffTotal is one param's sums for characterID: its active records and
// its passives (passives.go).
func buffTotal(characterID int64, param int) (buff.Totals, bool) {
	if characterID == 0 {
		return buff.Totals{}, false
	}
	t, ok := charTotals(characterID)[param]
	return t, ok
}

// charTotals merges a character's buff records' sums with its passives'
// and, since round 789, its worn avatars' (avatarstats.go).
func charTotals(characterID int64) map[int]buff.Totals {
	return mergeTotals(buffAndPassiveTotals(characterID), avatarTotals(characterID))
}

// buffAndPassiveTotals is the buff records' sums merged with the passives'.
func buffAndPassiveTotals(characterID int64) map[int]buff.Totals {
	a := buffBooks.ParamTotals(characterID)
	p := passiveOf(characterID).totals
	if len(p) == 0 {
		return a
	}
	if len(a) == 0 {
		return p
	}
	out := make(map[int]buff.Totals, len(a)+len(p))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range p {
		t, seen := out[k]
		if !seen {
			out[k] = v
			continue
		}
		t.Flat += v.Flat
		t.Pct += v.Pct
		if v.HasMult {
			if !t.HasMult {
				t.Mult = 1
			}
			t.Mult *= v.Mult
			t.HasMult = true
		}
		out[k] = t
	}
	return out
}

// buffStat applies characterID's buffs to a param whose gear value is base.
func buffStat(characterID int64, param int, base float64) float64 {
	t, ok := buffTotal(characterID, param)
	if !ok {
		return base
	}
	return t.Apply(base)
}

// attackRateStat is a character's attack rate (param 11) over its weapon's:
// the buffs' entries and, round 881, a darkness's percent entry of
// -value[3] (AbnormalState_Dark_Apply13 s:0x4a4e20 writes it in the
// additive-percent slot, so it sums with the buffs' percents).
func attackRateStat(characterID int64, weaponRate float64) float64 {
	t, _ := buffTotal(characterID, buff.ParamHitRate)
	if !t.HasMult {
		t.Mult = 1
	}
	t.Pct += float64(statusFX.hitRatePercent(characterID))
	return t.Apply(weaponRate)
}

// buffStatInt is buffStat rounded, for the int stats.
func buffStatInt(characterID int64, param int, base int) int {
	t, ok := buffTotal(characterID, param)
	if !ok {
		return base
	}
	return int(math.Round(t.Apply(float64(base))))
}

// buffFactor is a multiplier param's value for characterID (1 for none).
func buffFactor(characterID int64, param int) float64 {
	t, ok := buffTotal(characterID, param)
	if !ok {
		return 1
	}
	return t.Factor()
}

// buffDamagePercent is the attacker's damage-percent params (128..131,
// 'dru'/'dru2', Formula_Mitigate* 0x40e5a4 / 0x40e94a, READ): physical
// blows read 128 or 129 by the type's second axis, magical 130 or 131.
// A classless add (including a magical imbue) reads neither selector.
func buffDamagePercent(characterID int64, magical bool, attack combat.AttackType) float64 {
	p := buff.ParamDamagePhysA
	if magical {
		p = buff.ParamDamageMagA
	}
	if attack&combat.AttackClassA == 0 {
		if attack&combat.AttackClassB == 0 {
			return 0
		}
		p++
	}
	t, ok := buffTotal(characterID, p)
	if !ok {
		return 0
	}
	return t.Apply(0)
}

// In outgoingModifiers, unique names a
// class-3 (unique) defender, against which the attacker's p259 ('umdu', the
// devil's spirit stone; round 838) adds its percent of the same blow D:
// Formula_MitigatePhysicalDamage (0x40e450) tests IsMonster and
// GetMonsterClass == 3 (0x40e5ba..0x40e5de, READ) and computes
// (1 + p128/100) D + (p259/100) D, the magical twin (0x40e830) with p130 --
// so one factor 1 + (p128 + p259)/100. Rarity 8 does not qualify.
func outgoingModifiers(characterID int64, magical, unique bool, attack combat.AttackType) combat.HitModifiers {
	mods := combat.NeutralModifiers()
	mods.Magical = magical
	pct := buffDamagePercent(characterID, magical, attack)
	if unique {
		u := uniqueDamagePercent(characterID)
		pct += u
		if umduTrace && u != 0 {
			slog.Info("combat: umdu against a unique", "character_id", characterID, "umdu_pct", u, "damage_pct", pct)
		}
	}
	mods.Power = 1 + pct/100
	mp := buff.ParamAttackerMult
	if magical {
		mp++
	}
	mods.Final = buffFactor(characterID, mp)
	// Round 881: a powerless on the attacker is one more multiplier entry
	// of params 178 / 179 (statuseffect's effects.go).
	mods.Final *= statusFX.dealtFactor(characterID)
	return mods
}

// Use current stats against the highest attained level, even after a
// death costs a level (0x410a00 / 0x410ab0). The stat scale was confirmed
// by the character creation defaults in round 692.
func (c *castContext) modifiers(magical, unique bool, attack combat.AttackType, absorb, taken float64) combat.HitModifiers {
	m := outgoingModifiers(c.casterID, magical, unique, attack)
	if c.highest > 0 {
		if magical {
			m.Balance = combat.IntLevelDamageRatio(c.int, c.highest)
		} else {
			m.Balance = combat.StrLevelDamageRatio(c.str, c.highest)
		}
	}
	m.Power *= absorb
	m.Final *= taken
	if c.d.zerk != nil {
		m.Power *= c.d.zerk.DamageFactor(c.casterID)
	}
	return m
}

// READ 0x410bb0: SelectDaraParamForDamageType. Class A wins
// if both bits are set. Legacy rows without a class retain A.
func absorptionParam(magical bool, attack combat.AttackType) int {
	p := buff.ParamDefenderMult
	if magical {
		p += 2
	}
	if attack&combat.AttackClassA == 0 && attack&combat.AttackClassB != 0 {
		p++
	}
	return p
}

// applyPlayerTaken is a player defender's damage-taken multiplier (round
// 838): p174/175 (physical) or p176/177 (magical), which 'odar' writes at slot 2 --
// the damage absorption scrolls' 15,10 and 15,20 make it x0.9 and x0.8 -- and
// a worn avatar's 'dara' too (avatarstats.go). READ:
// Formula_MitigatePhysicalDamage (0x40e450) multiplies the mitigated blow by
// the DEFENDER's Formulae::SelectDaraParamForDamageType value when it is not
// 0, right after the attacker's damage percent (p128/129) and before the
// level advantage; the defender is any object, a player as a monster
// (monsterDefence). Truncated, at least 1, as scaleMonsterHit does.
func applyPlayerTaken(characterID int64, magical bool, dmg int) int {
	return applyPlayerTakenFrom(characterID, magical, dmg, 1, 0)
}

// Keep a monster's Powerless multiplier and the defender's damage
// modifiers together until the final truncation of each hit.
func applyPlayerTakenFrom(characterID int64, magical bool, dmg int, dealt float64, attack combat.AttackType) int {
	if dmg <= 0 {
		return dmg
	}
	return scaleMonsterHit(dmg, dealt*playerAbsorption(characterID, magical, attack)*statusFX.takenFactor(characterID))
}

func playerAbsorption(characterID int64, magical bool, attack combat.AttackType) float64 {
	f := buffFactor(characterID, absorptionParam(magical, attack))
	// DABR is a negative contribution to the same damage-taken slot as dara.
	if berserkActive(characterID) {
		f *= float64(100-berserkAbsorption(hwanLevelOf(characterID))) / 100
	}
	return f
}

// umduTrace (OPENSRO_UMDU_TRACE, QA only) logs each blow the umdu term
// raises.
var umduTrace = os.Getenv("OPENSRO_UMDU_TRACE") != ""

// uniqueDamagePercent is the attacker's p259 (flat, slot 0); a test
// replaces it.
var uniqueDamagePercent = func(characterID int64) float64 {
	if t, ok := buffTotal(characterID, buff.ParamUniqueDamage); ok {
		return t.Apply(0)
	}
	return 0
}

// ignoreDefenceRoll is the p188 roll (round 838, skillhit.go): trunc(p188),
// clamped 0..100, through the attacker's bad-luck streak.
func ignoreDefenceRoll(characterID int64) bool {
	t, ok := buffTotal(characterID, buff.ParamIgnoreDefence)
	if !ok {
		return false
	}
	chance := int(t.Apply(0))
	if chance <= 0 {
		return false
	}
	damageRollMu.Lock()
	defer damageRollMu.Unlock()
	return combat.RollChanceTracked(min(chance, 100), damageRollNG, chanceMemory, characterID, combat.ChanceIgnoreDefence)
}

// buffBonus is the character.Bonus the buffs give (round 785): Str and Int
// (p1/p2 slot 0), max HP and MP flat and percent (p3/p4 slots 0 and 1),
// evade-critical (p57).
func buffBonus(characterID int64) character.Bonus {
	all := charTotals(characterID)
	if len(all) == 0 {
		return character.Bonus{}
	}
	b := character.Bonus{
		Str:       int(all[buff.ParamStr].Flat),
		Int:       int(all[buff.ParamInt].Flat),
		HP:        int(all[buff.ParamMaxHP].Flat),
		MP:        int(all[buff.ParamMaxMP].Flat),
		EvadeCrit: int(all[buff.ParamEvadeCrit].Flat),
		HPPct:     all[buff.ParamMaxHP].Pct,
		MPPct:     all[buff.ParamMaxMP].Pct,
		// Round 838: params 52 / 53 slot 1 (a devil's spirit's 'hpna' /
		// 'mpna', avatarstats.go).
		StrHPPct: all[52].Pct,
		IntMPPct: all[53].Pct,
	}
	return b
}

// liveBonus is buffBonus with the states' part (round 881): a panic's and a
// combustion's scale on the max HP and the max MP.
func liveBonus(characterID int64) character.Bonus {
	b := buffBonus(characterID)
	if hp, mp := statusFX.maxScales(characterID); hp != 100 || mp != 100 {
		b.HPScale, b.MPScale = float64(hp), float64(mp)
	}
	return b
}

func init() {
	character.SetLiveBonusSource(liveBonus)
}

// buffedBlock is the block chance with the buffs' param 10 and the block
// bonus the blow's type selects ('br' writes 136..139): round(p10) +
// round(SelectParamByDamageType(att)), READ (Combat_ResolveDamage s:0x58f0de,
// s:0x410c20; buff.BlockBonusParam). Round 894: until then p136 was added
// whatever the blow, so a 'br' bonus against magic (138/139) never counted
// and a physical one counted against magic too.
func buffedBlock(characterID int64, base int, att combat.AttackType) int {
	v := buffStatInt(characterID, buff.ParamBlock, base)
	if p, ok := blockBonusParamOf(att); ok {
		if t, ok := buffTotal(characterID, p); ok {
			v += int(math.Round(t.Apply(0)))
		}
	}
	return v
}

// blockBonusParamOf is buff.BlockBonusParam for a blow's mask, with one
// OURS fallback: a mask naming no damage bit is, in OpenSRO, a row from an
// export predating the AttackType column (combat.AttackType.Known), not a
// real 0, and it keeps the physical axis-1 param (136) it had before round
// 894. The engine with a real 0 mask selects nothing.
func blockBonusParamOf(att combat.AttackType) (int, bool) {
	if !att.Known() {
		return buff.ParamBlockByType, true
	}
	return buff.BlockBonusParam(int32(att))
}

// buffedWeaponRange applies the buffs' params 13/14 (physical) or 15/16
// (magical) to a rolled weapon's bounds.
func buffedWeaponRange(characterID int64, atk combat.AttackType, min, max float64) (float64, float64) {
	lo, hi := buff.ParamPhysAtkMin, buff.ParamPhysAtkMax
	if !atk.IsPhysical() && atk.IsMagical() {
		lo, hi = buff.ParamMagAtkMin, buff.ParamMagAtkMax
	}
	return buffStat(characterID, lo, min), buffStat(characterID, hi, max)
}

// statsEnded reports whether any of recs wrote a stat.
func statsEnded(recs []buff.Record) bool {
	for _, r := range recs {
		if len(r.Stats) > 0 {
			return true
		}
	}
	return false
}

// pushOwnerStats sends a character its stats after a buff that wrote some
// started or ended (round 785; retail pushes the changed params, 0x303D --
// OpenSRO's stats result carries them all), clamping its HP and MP to a
// lowered maximum first.
func pushOwnerStats(ownerID int64) {
	d, ok := skillDeps()
	if !ok {
		return
	}
	e, in := hubOfChar(d.hub, ownerID).EntityByCharacterID(ownerID)
	if !in || e.Session == nil {
		return
	}
	ctx := context.Background()
	clampHP(ctx, d.chars, ownerID)
	c, err := d.chars.GetByID(ctx, ownerID)
	if err != nil || c == nil {
		return
	}
	if result, err := buildCharacterStats(ctx, c, c.ID, d.eq, d.items, d.skills, d.mp); err == nil {
		_ = e.Session.Send(&proto.Packet{Opcode: OpCharacterStatsResult, Data: result.Encode()})
	}
}
