package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

func TestCreatureDefense999(t *testing.T) {
	r := species.Row{Level: 40}
	r.Params = [8]int{0, 30, 0, 25, 75, 0, 95, 0}
	defenses := r.Defenses()
	m := combat.NewHub().SpawnSpecies("test", combat.Species{Level: 40, Defenses: &defenses}, 0, 0, 0, 100, 999, 0, 0)
	// Explicit zeros take precedence over both the old fallback and level.
	if m.Defenses.Physical != (combat.Mitigation{}) || m.Defenses.Magical != (combat.Mitigation{Flat: 30, Percent: 25}) {
		t.Fatal(m.Defenses)
	}
	legacy := combat.NewHub().SpawnSpecies("test", combat.Species{Level: 40}, 0, 0, 0, 100, 12, 0, 0)
	if legacy.Defenses.Physical != legacy.Defenses.Magical || legacy.Defenses.Physical != (combat.Mitigation{Flat: 12, Percent: 40}) {
		t.Fatal(legacy.Defenses)
	}
	o := &cosObj{row: r, kind: cos.KindGrowth}
	o.rec.HGP = cos.HGPLow
	normal := o.combatStatsLocked()
	o.rec.HGP--
	hungry := o.combatStatsLocked()
	o.kind = cos.KindTransport
	if normal != o.combatStatsLocked() || hungry.defenses.Magical.Flat != 15 || hungry.defenses.Magical.Percent != 25 || hungry.parry != 37.5 || hungry.hitRate != 47.5 {
		t.Fatalf("normal %+v hungry %+v", normal, hungry)
	}
	attacker := combat.Monster{ID: 999991, Level: 40, Attack: 500}
	sk := combat.MonsterSkill{ID: 999992, AttType: 10, AttMin: 100, AttMax: 100, Hits: 2, AttPercent: 150}
	out := monsterBlowOnCOS(attacker, sk, normal, 999993, 100)
	if out.damage != 150 || out.hits.N != 2 || out.hits.Blows[0].Damage != 75 {
		t.Fatalf("two magical hits %+v", out)
	}
	sk.AttType = 5
	if got := monsterBlowOnCOS(attacker, sk, normal, 999993, 100); got.damage != 300 {
		t.Fatalf("physical %+v", got)
	}
	sk.AttMax = 0
	if got := monsterBlowOnCOS(attacker, sk, normal, 999993, 100); got.damage != 0 {
		t.Fatalf("status borrowed normal attack %+v", got)
	}
}

func TestImbuePvP999(t *testing.T) {
	z, d := defenseWorld(t)
	attacker, _ := d.hub.EntityByCharacterID(z.bramChar)
	defender, _ := d.hub.EntityByCharacterID(z.ariaChar)
	row := &refdata.Skill{ID: 999940, ParamWords: words(0, run("att", 6, 100, 100, 100, 75))}
	hit := func() int {
		t.Helper()
		hits, err := pvpStrike(context.Background(), d, attacker, row, skillBlowTerms{damageBonus: 100, damagePercent: 100, hits: 1, attackType: 6}, pcTarget(defender))
		if err != nil || len(hits) != 1 || hits[0].blocked {
			t.Fatalf("strike %+v %v", hits, err)
		}
		return hits[0].damage
	}
	control := hit()
	spell := &refdata.Skill{ID: 999941, GroupID: 999941, BasicLevel: 1, Activity: 1, ActionKind: 3, DuraMs: 60000, ParamWords: words(3, run("att", 8, 100, 100, 100, 0))}
	_, _, why, _ := buffBooks.Start(z.bramChar, buffSpec(spell, z.bramChar), time.Now())
	if why != buff.NotRefused {
		t.Fatal(why)
	}
	rememberRow(false, z.bramChar, spell)
	// (105 - 6.1) x 20/32 truncates to 61, then 75% truncates to 45.
	if got := hit() - control; got != 45 {
		t.Fatalf("imbue add %d, want 45", got)
	}
	defenseRecord(t, 999942, z.ariaChar, z.ariaChar, run("odar", 10, 50))
	if got := hit() - control; got != 22 {
		t.Fatalf("ranged magic absorption left %d, want 22", got)
	}
	defenseRecord(t, 999943, z.ariaChar, z.ariaChar, run("defp", 0, 20, 0))
	if got := hit() - control; got != 18 {
		t.Fatalf("magical blessing left %d, want 18", got)
	}
}

func TestSkillBoundaries999(t *testing.T) {
	lo, hi := (attackRoll{low: 40, high: 70, mastery: 50}).bounds(60, 130)
	if lo != 150 || hi != 300 {
		t.Fatalf("mastery bounds %d..%d", lo, hi)
	}
	c := castContext{casterID: 999988, level: 5, highest: 13, str: 20, int: 20}
	if got := c.modifiers(true, false, 10, 1, 1).Balance; got != 0.25 {
		t.Fatalf("highest-level magic balance %v", got)
	}
	if got := c.modifiers(false, false, 5, 1, 1).Balance; got != 0.5 {
		t.Fatalf("highest-level physical balance %v", got)
	}
}

// Isolate the outgoing factors for the buff tests, without armor or a floor roll.
func applyBuffDamage(characterID int64, magical bool, dmg int) int {
	return applyBuffDamageVs(characterID, magical, false, dmg)
}

func applyBuffDamageVs(characterID int64, magical, unique bool, dmg int) int {
	m := outgoingModifiers(characterID, magical, unique, combat.AttackClassA)
	return scaleMonsterHit(dmg, m.Power*m.Final)
}
