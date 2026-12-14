package session

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// Round 894: the original game's hit, block and critical rules between
// monsters and players (READ, Combat_ResolveDamage s:0x58e5f0 and
// Formula_DamageCentrePercent s:0x40fdd0). There is no miss: attack rate
// against parry rate only places the blow in its range. Every number below
// is synthetic; the arithmetic is the engine's.

// physA is a physical class-A blow's 'att' mask (5, a sword's base attack).
const physA = combat.AttackPhysical | combat.AttackClassA

// centreOfMonsterBlow is the centre a monster's blow takes, in percent, read
// off a 0..10000 range: this package's TestMain nils the damage generator,
// so the centred roll lands on the centre exactly.
func centreOfMonsterBlow(m combat.Monster, defenderLevel int, era float64) float64 {
	m.AttackMin, m.AttackMax = 0, 10000
	return float64(monsterBlow(m, defenderLevel, era)) / 100
}

// T1, T2, T4: the monster's col 77 against the player's whole era.
func TestRound894MonsterCentreIsItsCol77OverThePlayersEra(t *testing.T) {
	for _, c := range []struct {
		name          string
		level, hra    int
		defenderLevel int
		era           float64
		want          float64
	}{
		// 65 / 70 x 0.5 = 46.43 %: an L20 monster on an L20 player of era
		// 10 + 20 + 40 armour.
		{"T1 equal levels", 20, 65, 20, combat.CharacterRate(20, 40), 46.43},
		// 75 / 70 x 0.5 + 5 levels x 0.03 = 68.57 %.
		{"T2 out-levelling", 25, 75, 20, combat.CharacterRate(20, 40), 68.57},
		// 178 / 617 x 0.5 = 14.42 % (14.4246; out-levelled, no level term).
		{"T4 out-levelled", 101, 178, 110, 617, 14.42},
	} {
		m := combat.Monster{ID: 894100, Level: c.level, HitRate: c.hra}
		if got := centreOfMonsterBlow(m, c.defenderLevel, c.era); got != c.want {
			t.Errorf("%s: centre %.2f %%, want %.2f %%", c.name, got, c.want)
		}
	}
}

// T3: a naked level-1 character's era is the innate 10 + level = 11, not
// "no parry" -- so a level-1 monster's 27 lands at the 90 % ceiling, where
// until round 894 it took the uniform roll (whose nil-generator answer is
// the maximum, 100 %).
func TestRound894NakedPlayerIsCentred(t *testing.T) {
	ctx := context.Background()
	items := refdata.NewMemStore()
	eq := equipment.NewMemStore(inventory.NewMemStore(items))
	era := playerEra(ctx, 1, 1, eq, items)
	if era != 11 {
		t.Fatalf("a naked level-1 character's era = %g, want 11 (10 + level)", era)
	}
	m := combat.Monster{ID: 894101, Level: 1, HitRate: 27}
	if got := centreOfMonsterBlow(m, 1, era); got != 90 {
		t.Errorf("T3: centre %.2f %%, want the 90 %% ceiling (27 / 11 x 0.5 = 122.7 %%), not the uniform roll", got)
	}
	// Only an era of 0 -- the equipment could not be read -- is no data.
	if got := centreOfMonsterBlow(m, 1, 0); got != 100 {
		t.Errorf("no era at all: %.2f %%, want the uniform fallback's maximum", got)
	}
}

// T5: the player's attack rate against the monster's col 75.
func TestRound894PlayerCentreIsItsRateOverTheMonstersCol75(t *testing.T) {
	m := combat.Monster{ID: 894102, Level: 20, ParryRate: 65}
	parry := float64(monsterStat(m.ID, buff.ParamParry, int(combat.MonsterParryRate(m))))
	if parry != 65 {
		t.Fatalf("the monster's parry = %g, want its col 75's 65", parry)
	}
	if got := math.Round(combat.DamageCentrePercent(60, parry, 20, 20)*100) / 100; got != 46.15 {
		t.Errorf("T5: centre %.2f %%, want 46.15 %% (60 / 65 x 0.5)", got)
	}
	// Through the attack path: an L20 player with a weapon rate of 30 has
	// hra 10 + 20 + 30 = 60; on its 100..200 weapon the blow is 146.
	ctx, eq, items := armedAttacker(t, 30)
	d, err := attackerDamageOf(ctx, 1, 0, 0, eq, items, combat.AttackPhysical, 20, 20, parry)
	if err != nil {
		t.Fatal(err)
	}
	if d != 146 {
		t.Errorf("T5 on the attack path: blow %d, want 146", d)
	}
}

// D3: the monster's attack rate goes through its own book -- a debuff on
// param 11 ('thrd') lowers where its blows land.
func TestRound894MonsterAttackRateTakesItsDebuffs(t *testing.T) {
	m := combat.Monster{ID: 894103, Level: 20, HitRate: 65}
	if got := monsterAttackRate(m); got != 65 {
		t.Fatalf("control: attack rate %g, want 65", got)
	}
	spec := buff.Spec{SkillID: 989401, GroupID: 989401, CasterID: 4242, DuraMs: 60000,
		Stats: []buff.Contribution{{Param: buff.ParamHitRate, Slot: skillparam.SlotBase, Value: -30}}}
	if _, _, r, _ := monsterBooks.Start(m.ID, spec, time.Now()); r != buff.NotRefused {
		t.Fatalf("debuff refused: %v", r)
	}
	defer monsterBooks.EndAll(m.ID)
	if got := monsterAttackRate(m); got != 35 {
		t.Errorf("debuffed: attack rate %g, want 35", got)
	}
	// 35 / 70 x 0.5 = 25 %.
	if got := centreOfMonsterBlow(m, 20, 70); got != 25 {
		t.Errorf("debuffed centre %.2f %%, want 25 %%", got)
	}
}

// Block: round(p10) + the bonus by the blow's type, over 1 + the attacker's
// evade-block / 100.
func TestRound894MonsterBlockChance(t *testing.T) {
	m := combat.Monster{ID: 894104, Block: 20}
	phys := combat.AttackPhysical | combat.AttackClassA
	if got := monsterBlockChance(m, phys, 0); got != 20 {
		t.Errorf("col 76 20, evbl 0: %d, want 20", got)
	}
	if got := monsterBlockChance(m, phys, 100); got != 10 {
		t.Errorf("col 76 20, evbl 100: %d, want 10", got)
	}
	// A 'br' entry on the monster's book for magical axis-2 blows (p139)
	// counts against a mask of 8|2 and not against a physical one.
	spec := buff.Spec{SkillID: 989402, GroupID: 989402, CasterID: 4242, DuraMs: 60000,
		Stats: []buff.Contribution{{Param: buff.ParamBlockByType + 3, Slot: skillparam.SlotBase, Value: 15}}}
	if _, _, r, _ := monsterBooks.Start(m.ID, spec, time.Now()); r != buff.NotRefused {
		t.Fatalf("buff refused: %v", r)
	}
	defer monsterBooks.EndAll(m.ID)
	if got := monsterBlockChance(m, combat.AttackMagical|combat.AttackClassB, 0); got != 35 {
		t.Errorf("magical class-B blow with a p139 bonus of 15: %d, want 35", got)
	}
	if got := monsterBlockChance(m, phys, 0); got != 20 {
		t.Errorf("physical blow with only a p139 bonus: %d, want 20", got)
	}
}

// The selector's OURS fallback: an unknown mask keeps the p136 it always had.
func TestRound894BlockBonusOfAnUnknownMaskIsP136(t *testing.T) {
	if p, ok := blockBonusParamOf(0); !ok || p != buff.ParamBlockByType {
		t.Errorf("unknown mask: %d %v, want 136", p, ok)
	}
	if p, ok := blockBonusParamOf(combat.AttackMagical | combat.AttackClassA); !ok || p != buff.ParamBlockByType+2 {
		t.Errorf("magical class A: %d %v, want 138", p, ok)
	}
}

// Critical: round(p12) + round(p12 x cr[1]/100) + cr[0], physical only, over
// 1 + the defender's evade-critical / 100.
func TestRound894MonsterCriticalTakesItsSkillsCr(t *testing.T) {
	m := combat.Monster{ID: 894105, Critical: 2}
	phys := combat.MonsterSkill{ID: 1, AttType: 5, CritAdd: 10}
	if got := monsterCritChance(m, phys, 0); got != 12 {
		t.Errorf("col 78 2 + cr 10: %d, want 12", got)
	}
	if got := monsterCritChance(m, phys, 50); got != 8 {
		t.Errorf("vs evcr 50: %d, want 8 (12 / 1.5)", got)
	}
	if got := monsterCritChance(m, combat.MonsterSkill{ID: 2, AttType: 9, CritAdd: 10}, 0); got != 0 {
		t.Errorf("a magical skill: %d, want 0 (magic never crits)", got)
	}
	if got := monsterCritChance(combat.Monster{ID: 894106, Critical: 20}, combat.MonsterSkill{ID: 3, AttType: 6, CritPct: 50}, 0); got != 30 {
		t.Errorf("p12 20 with cr[1] 50 %%: %d, want 30", got)
	}
	if got := monsterCritChance(m, combat.MonsterSkill{}, 0); got != 2 {
		t.Errorf("the primary with no row: %d, want col 78's 2", got)
	}
}

// A blocked hit is kind 2 with no damage and lands no state, on a monster
// that blocks every blow.
func TestRound894BlockedHitIsKind2WithNoDamage(t *testing.T) {
	fx := statusFXForTest(t)
	w := startStatusCastWorld(t)
	blocker := strikeMangyang
	blocker.Block = 100
	m := w.monsters.SpawnSpecies("jangan", blocker, w.pos.X, 0, w.pos.Z, 100000, 0, 0, 0)
	ar := w.cast(t, &UseSkillRequest{SkillID: skStunSmash, TargetMonsterID: m.ID})
	if ar.Error != "" {
		t.Fatalf("cast: %q", ar.Error)
	}
	if ar.MonsterDamage != 0 {
		t.Errorf("damage %d, want 0", ar.MonsterDamage)
	}
	if ar.Action == nil || len(ar.Action.Targets) != 1 || len(ar.Action.Targets[0].Hits) == 0 {
		t.Fatalf("action block %+v, want one target with its hits", ar.Action)
	}
	for i, h := range ar.Action.Targets[0].Hits {
		if h.Kind != HitKindBlocked || h.Damage != 0 {
			t.Errorf("hit %d: kind %d damage %d, want kind %d with 0", i, h.Kind, h.Damage, HitKindBlocked)
		}
	}
	if got, _ := w.monsters.Get(m.ID); got.HP != 100000 {
		t.Errorf("HP %d, want untouched", got.HP)
	}
	if held(fx, m.ID) {
		t.Error("a blocked blow landed its stun")
	}
}
