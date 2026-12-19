package session

import (
	"context"
	"math"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func TestShieldReinforcement1000(t *testing.T) {
	ctx := context.Background()
	items := stubCombatItems{100002: &refdata.Item{ID: 100002, PhysDefenseMin: 2, PhysDefenseMax: 2, MagDefenseMin: 3.2, MagDefenseMax: 3.2, PDStrMin: 42, PDStrMax: 52, MDIntMin: 71, MDIntMax: 87}}
	shield := equipment.Equipped{Slot: equipment.SlotShield, ItemID: 100002, Durability: 50}
	for _, tt := range []struct {
		dur      int
		variance uint64
		p, m     float64
	}{{50, 0, 5.318, 8.809}, {50, perfect, 6.108, 10.073}, {0, perfect, 0, 0}} {
		shield.Variance = tt.variance
		shield.Durability = tt.dur
		eq := fixedEquipment{worn: []equipment.Equipped{shield}}
		p, err := defenderArmorBase(ctx, 100002, 79, eq, items)
		if err != nil {
			t.Fatal(err)
		}
		m, err := defenderMagicArmorBase(ctx, 100002, 79, eq, items)
		if err != nil {
			t.Fatal(err)
		}
		p0, _ := defenderArmorBase(ctx, 100002, 79, fixedEquipment{}, items)
		m0, _ := defenderMagicArmorBase(ctx, 100002, 79, fixedEquipment{}, items)
		if math.Abs(p-p0-tt.p) > 1e-6 || math.Abs(m-m0-tt.m) > 1e-6 {
			t.Errorf("shield %+v got %g %g", tt, p-p0, m-m0)
		}
	}
}

func TestWeaponPrecision1000(t *testing.T) {
	w := &refdata.Item{PhysAttackMin: 2354, PhysAttackMax: 2878, PlusIncPhysAtk: 73.8, ReinforcePhysMin: 3581, ReinforcePhysMax: 4377}
	inst := combat.Instance{Tracked: true, Plus: 12}
	a, b := panelWeaponRange(0, w, inst, 533, 206, combat.AttackPhysical)
	if a != 5148 || b != 6096 {
		t.Fatalf("panel bounds %d..%d", a, b)
	}
	lo, hi := combat.WeaponRangeExact(w, inst, 533, 206, combat.AttackPhysical)
	if math.Abs(lo-5148.273) > 1e-8 || math.Abs(hi-6096.541) > 1e-8 {
		t.Fatalf("roll bounds %g..%g", lo, hi)
	}
	mods := combat.NeutralModifiers()
	mods.Balance = combat.StrLevelDamageRatio(533, 110)
	raw := combat.RollCentredExact(lo, hi, 100, nil)
	got := combat.ResolveModifiedBlow(raw, 217, 19, 59, 0, 0, 109, 19, nil, nil, mods)
	if got.Damage != 15608 {
		t.Errorf("maximum damage %+v", got)
	}
	_, m := panelWeaponRange(0, &refdata.Item{MagAttackMax: 28, ReinforceMagMax: 591}, combat.NoInstance, 79, 79, combat.AttackMagical)
	if m != 74 {
		t.Errorf("magical panel %d", m)
	}
}

func TestCentredWeaponFraction1000(t *testing.T) {
	ctx, eq, items := armedAttacker(t, 24)
	got, err := attackerDamageRoll(ctx, 1, 0, 0, eq, items, combat.AttackPhysical, 1, 1, 27, attackRoll{})
	if err != nil || math.Abs(got-(100+50*35.0/27)) > 1e-8 {
		t.Fatalf("centred roll %g, %v", got, err)
	}
}
