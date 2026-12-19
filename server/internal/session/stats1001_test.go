package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// The stats packet and attack roll must agree even with fractional gear
// and a mix of flat and percentage bonuses.
func TestBuffedCharacterRows(t *testing.T) {
	const id int64 = 1001001
	ctx := context.Background()
	eq := fixedEquipment{worn: []equipment.Equipped{
		{Slot: equipment.SlotWeapon, ItemID: 100, Durability: 40},
		{Slot: equipment.SlotShield, ItemID: 101, OptLevel: 3, Durability: 30},
	}}
	items := stubCombatItems{
		100: {ID: 100, PhysAttackMin: 100, PhysAttackMax: 100, MagAttackMin: 30.9, MagAttackMax: 30.9, HitRateMin: 24, HitRateMax: 24},
		101: {ID: 101, PhysDefenseMin: 53, PhysDefenseMax: 53, PlusIncPhysDef: 2, MagDefenseMin: 11.9, MagDefenseMax: 11.9},
	}
	c := &character.Character{ID: id, Level: 1}
	check := func(phys, magic, hit, pd, md int32) {
		t.Helper()
		r, err := buildCharacterStats(ctx, c, id, eq, items, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.PhysAttackMin != phys || r.PhysAttack != phys || r.MagAttackMin != magic || r.MagAttackMax != magic || r.HitRate != hit || r.PhysDefense != pd || r.MagDefense != md {
			t.Fatalf("stats %+v, want attack %d/%d rate %d defense %d/%d", r, phys, magic, hit, pd, md)
		}
		for atk, want := range map[combat.AttackType]int32{combat.AttackPhysical: phys, combat.AttackMagical: magic} {
			roll, err := attackerDamageRoll(ctx, id, 0, 0, eq, items, atk, 1, 1, 27, attackRoll{})
			if err != nil || int32(roll) != want {
				t.Fatalf("type %v rolled %g, want panel %d, err %v", atk, roll, want, err)
			}
		}
	}
	check(100, 30, 35, 59, 11)
	spec := buff.Spec{SkillID: id, GroupID: id, Level: 1, CasterID: id, DuraMs: 60000}
	shieldTrade(ctx, combatDeps{eq: eq, items: items}, id, []int32{17, 27}, &spec)
	spec.Stats = append(spec.Stats, buff.Contribution{Param: buff.ParamHitRate, Slot: skillparam.SlotBase, Value: 20})
	for _, param := range []int{buff.ParamMagAtkMin, buff.ParamMagAtkMax, buff.ParamMagDefFlat} {
		spec.Stats = append(spec.Stats, buff.Contribution{Param: param, Slot: skillparam.SlotPct, Value: 20})
	}
	buffBooks.Start(id, spec, time.Now())
	defer buffBooks.EndAll(id)
	check(115, 37, 55, 49, 14)
	buffBooks.EndAll(id)
	check(100, 30, 35, 59, 11)
}
