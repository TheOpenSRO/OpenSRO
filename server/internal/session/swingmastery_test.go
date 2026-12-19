package session

import (
	"context"
	"math/rand"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

func masterySwingRow(mastery int64, attack, percent int, key skillparam.Code) *refdata.Skill {
	return &refdata.Skill{Mastery1: mastery, AttackType: attack, AttackPercent: percent, HitCount: 1,
		ParamWords: words(0, run("att", attack, percent, 0, 0, 0), run("getv", int(skillparam.WordOf(key))))}
}

func TestPlainSwingMastery(t *testing.T) {
	ctx := context.Background()
	store := skill.NewMemStore()
	const id = 100501
	raise877(t, store, id, 257, 42)
	raise877(t, store, id, 513, 110)
	raise877(t, store, id, 518, 101)
	for _, tc := range []struct {
		name string
		row  *refdata.Skill
		want int
	}{
		{"Chinese sword", masterySwingRow(257, 5, 60, "MAAT"), 42},
		{"cleric rod", masterySwingRow(518, 10, 153, "MAAT"), 101},
		{"two-handed sword", masterySwingRow(513, 5, 217, "E2SA"), 0},
		{"legacy export", &refdata.Skill{Mastery1: 257, AttackPercent: 60, AttackType: 5}, 0},
		{"missing row", nil, 0},
	} {
		if got := plainSwingTerms(ctx, store, id, tc.row).masteryPercent; got != tc.want {
			t.Errorf("%s mastery %d, want %d", tc.name, got, tc.want)
		}
	}
}

// Even without trained mastery the second, empty slot contributes 1%.
// Check both the click and the first automatic repeat through OpAttack.
func TestPlainSwingMasteryRepeat(t *testing.T) {
	row := masterySwingRow(257, 5, 100, "MAAT")
	row.ID, row.ReuseDelayMs = 2, 60
	ref := swordRef(60)
	ref.skills[2] = row
	ref.items[100].PhysAttackMax = 1000
	eq := fixedEquipment{worn: []equipment.Equipped{{Slot: equipment.SlotWeapon, ItemID: 100, Durability: 50}}}
	// (1000 * 1.01 - 10) * 0.75 = 750.
	for i, ar := range plainSwingResults(t, ref, eq, 1500, 10, 2) {
		if ar.MonsterDamage != 750 || ar.MonsterDied != (i == 1) {
			t.Fatalf("swing %d: %+v", i, ar)
		}
	}
}

func TestPlainSwingMasteryPvP(t *testing.T) {
	ctx := context.Background()
	w := chainFighters(t)
	a, b := w.aria.id, w.bram.id
	skills := skill.NewMemStore()
	raise877(t, skills, a, 258, 50)
	row := masterySwingRow(258, 5, 100, "MAAT")
	eq := fixedEquipment{worn: []equipment.Equipped{{Slot: equipment.SlotWeapon, ItemID: 1, Durability: 50}}}
	d := combatDeps{chars: w.chars, hub: w.hub, monsters: w.monsters, eq: eq, skills: skills, items: stubCombatItems{1: {ID: 1, TypeID3: combat.WeaponTypeIDCategory, TypeID4: combat.WeaponCHSpear, PhysAttackMin: 100, PhysAttackMax: 100}}}
	caster := entity(t, w.hub, a)
	before := areaHP(t, w, b)
	if _, err := pvpSwing(ctx, caster.Session, d, a, caster, pcTarget(entity(t, w.hub, b)), row, nil); err != nil {
		t.Fatal(err)
	}
	// Equal levels. (100 × 1.50 - 120 × 0.19 unarmoured defence) × 274/462 balance.
	if got := before - areaHP(t, w, b); got != 75 {
		t.Fatalf("PvP swing dealt %d, want 75", got)
	}
}

// MEASURED. Use aggregate weapon bounds on a level 109 character whose
// highest level was 110. These values test attainable hits, not frequencies.
func TestPlainSwingMasteryObserved(t *testing.T) {
	ctx := context.Background()
	const id = 100502
	store := skill.NewMemStore()
	raise877(t, store, id, 518, 101)
	raise877(t, store, id, 513, 110)
	for _, tc := range []struct {
		name         string
		row          *refdata.Skill
		lo, hi, flat float64
		str, intel   int
		observed     []int
	}{
		{"light staff", masterySwingRow(518, 10, 153, "MAAT"), 4013.3, 4905.255, 10, 526, 199, []int{7681, 8045, 8247}},
		{"two-handed sword", masterySwingRow(513, 5, 217, "E2SA"), 5148.273, 6096.541, 7, 533, 206, []int{18583}},
	} {
		terms := plainSwingTerms(ctx, store, id, tc.row)
		c := castContext{casterID: id, level: 109, highest: 110, str: tc.str, int: tc.intel}
		mods := c.modifiers(terms.attackType.IsMagical(), false, terms.attackType, 1, 1)
		scale := combat.MasteryDamageScale(terms.masteryPercent)
		rng := rand.New(rand.NewSource(1005))
		seen := map[int]bool{}
		for i := 0; i < 20000; i++ {
			base := combat.RollCentredExact(tc.lo*scale, tc.hi*scale, 90, rng)
			h := combat.ResolveModifiedBlow(base, terms.damagePercent, 1, tc.flat, 0, 0, 109, 1, rng, nil, mods)
			seen[h.Damage] = true
		}
		for _, n := range tc.observed {
			if !seen[n] {
				t.Errorf("%s missing hit %d", tc.name, n)
			}
		}
	}
}
