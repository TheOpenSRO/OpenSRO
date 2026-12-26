package session

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
)

// Snapshot combat stats under cosWorld.mu, then release it before any
// skill lookups or damage rolls. COS share the creature publisher at
// 0x4c3730. Hungry growth pets (0x4d5d50, 0x4d60a0) halve flat armor,
// hit and parry rates. The two percentage defenses remain unchanged.
type cosCombatStats struct {
	defenses               combat.Defenses
	level, block, critical int
	parry, hitRate         float64
	hungry                 bool
}

func (o *cosObj) combatStatsLocked() cosCombatStats {
	r := o.row
	s := cosCombatStats{defenses: r.Defenses(), level: r.Level, block: r.Block(), critical: r.Critical(), parry: cosParryRate(r), hitRate: float64(r.HitRate()), hungry: o.kind == cos.KindGrowth && o.rec.HGP < cos.HGPLow}
	if s.hungry {
		s.defenses.Physical.Flat *= 0.5
		s.defenses.Magical.Flat *= 0.5
		s.parry *= 0.5
		s.hitRate *= 0.5
	}
	return s
}

type petAttack struct {
	actor int64
	stats cosCombatStats
	skill combat.MonsterSkill
}

// The same skill descriptor and accuracy rules apply on either side of PvP.
func (o *cosObj) attackSnapshot() petAttack {
	cosWorld.mu.Lock()
	row, stats, level, uid := o.row, o.combatStatsLocked(), o.rec.Level, o.uid
	cosWorld.mu.Unlock()
	if level > 0 {
		stats.level = level
	}
	sk, ok := o.takeArmed()
	if !ok {
		sk, ok = cosAttack(row)
	}
	if !ok {
		sk = combat.MonsterSkill{AttMin: 1, AttMax: 1}
	}
	return petAttack{actor: int64(uid), stats: stats, skill: sk}
}

func (p petAttack) roll(level int, parry float64) int {
	lo, hi := p.skill.AttMin, p.skill.AttMax
	hi = max(lo, hi)
	base := 0
	if p.stats.hitRate > 0 && parry > 0 {
		base = rollCentred(lo, hi, combat.DamageCentrePercent(p.stats.hitRate, parry, p.stats.level, level))
	} else {
		base = rollDamage(lo, hi)
	}
	// Retain the existing hunger reduction on the pet's offensive roll.
	if p.stats.hungry {
		base /= 2
	}
	return base
}

func (p petAttack) strike(level int, parry float64, armor combat.Mitigation, block int, critEvade float64, target int64, mods combat.HitModifiers) []pvpHit {
	sk := p.skill
	if sk.AttMax <= 0 {
		return nil
	}
	crit := 0
	if !mods.Magical {
		crit = critWithSkill(p.stats.critical, sk.CritAdd, sk.CritPct)
	}
	hits := make([]pvpHit, max(1, sk.Hits))
	for i := range hits {
		b := resolveModifiedBlow(float64(p.roll(level, parry)), sk.AttPercent, armor.Percent, armor.Flat, combat.EvadedChance(crit, critEvade), block, p.stats.level, level, p.actor, target, mods)
		hits[i] = pvpHit{magical: mods.Magical, critical: b.Critical, blocked: b.Blocked, damage: b.Damage}
	}
	return hits
}
