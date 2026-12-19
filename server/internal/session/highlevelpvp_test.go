package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Synthetic, fixed bounds so each check covers a whole hit, with no dependence
// on a particular random stream. At level 110 these stats give balances 1 and
// .75 respectively. Six pieces at +10 give 1020 physical and 1260 magical
// defense. The accessory adds 25% and 50% before the flat subtraction.
func TestHighLevelPvPDamage(t *testing.T) {
	const a, b = 1004041, 1004042
	ctx := context.Background()
	caster := world.Entity{CharacterID: a, Level: 110, Session: gateway.NewTestSession(a)}
	victim := pcTarget(world.Entity{CharacterID: b, Level: 110, Session: gateway.NewTestSession(b)})
	chars := weaponFighters{chars: map[int64]*character.Character{
		a: {ID: a, Level: 110, Str: 468, Int: 351, HP: 100000},
		b: {ID: b, Level: 110, Str: 300, Int: 300, HP: 100000},
	}}
	items := stubCombatItems{
		1: {ID: 1, TypeID3: combat.WeaponTypeIDCategory, PhysAttackMin: 844, PhysAttackMax: 844, PlusIncPhysAtk: 4, ReinforcePhysMin: 500, ReinforcePhysMax: 500, MagAttackMin: 1130, MagAttackMax: 1130, PlusIncMagAtk: 5, ReinforceMagMin: 1000, ReinforceMagMax: 1000, HitRateMin: 100, HitRateMax: 100},
		2: {ID: 2, PhysDefenseMin: 150, MagDefenseMin: 180, PlusIncPhysDef: 2, PlusIncMagDef: 3},
		3: {ID: 3, PhysAbsorbMin: 20, MagAbsorbMin: 40, PlusIncPhysAbsorb: .5, PlusIncMagAbsorb: 1},
		4: {ID: 4, BlockRatioMin: 100},
	}
	gear := weaponGear{worn: map[int64][]equipment.Equipped{
		a: {{Slot: equipment.SlotWeapon, ItemID: 1, Durability: 60, OptLevel: 12, AdvElixir: 2}},
		b: {{Slot: equipment.SlotNecklace, ItemID: 3, OptLevel: 10}},
	}}
	for _, slot := range equipment.ArmorSlots {
		gear.worn[b] = append(gear.worn[b], equipment.Equipped{Slot: slot, ItemID: 2, Durability: 60, OptLevel: 10})
	}
	store := skill.NewMemStore()
	for i := 0; i < 110; i++ {
		if _, err := store.RaiseMastery(ctx, a, 257, 0, 110); err != nil {
			t.Fatal(err)
		}
	}
	d := combatDeps{chars: chars, eq: gear, items: items, skills: store, zerk: berserk.NewTracker()}
	for _, id := range []int64{a, b} {
		t.Cleanup(func() { buffBooks.EndAll(id); forgetRows(false, id) })
	}
	check := func(label string, weapon, attack, want int, critical, blocked bool) {
		t.Helper()
		items[1].TypeID4 = weapon
		flat := 866
		if attack == 10 {
			flat = 949
		}
		row := &refdata.Skill{ID: 1004043, Mastery1: 257, DamageMin: flat, DamageMax: flat, HitCount: 2, AttackPercent: 150, AttackType: attack, ParamWords: words(0, run("att", attack, 150, flat, flat, 125), run("getv", int(skillparamWord("MAAT"))))}
		hits, err := pvpStrike(ctx, d, caster, row, chainTerms(ctx, d, a, row), victim)
		if err != nil || len(hits) != 2 {
			t.Fatalf("%s: %v %+v", label, err, hits)
		}
		for _, h := range hits {
			if h.imbued && (!h.componentsKnown || h.physicalPart != 3510 || h.magicPart != 1260) {
				t.Fatalf("%s: guard needs physical 3510 and unscaled magic 1260, got %+v", label, h)
			}
			if h.damage != want || h.critical != critical || h.blocked != blocked {
				t.Fatalf("%s: %+v, want damage %d critical %v block %v", label, h, want, critical, blocked)
			}
		}
	}
	// ((900 + 234 + 866) x 2.1 / 1.25 - 1020) x 1.5 = 3510
	check("two-handed sword", combat.WeaponEUTSword, 5, 3510, false, false)
	// ((1200 + 351 + 949) x 2.1 / 1.5 - 1260) x 1.5 x .75 = 2520
	check("wizard", combat.WeaponEUTStaff, 10, 2520, false, false)
	check("spear nuke", combat.WeaponCHSpear, 10, 2520, false, false)
	items[1].CriticalMin = 100
	check("crossbow critical", combat.WeaponEUCrossbow, 6, 7020, true, false)
	check("magic cannot crit", combat.WeaponCHSpear, 10, 2520, false, false)
	d.zerk.SetCharges(a, berserk.Orbs)
	if !d.zerk.Activate(a) {
		t.Fatal("Berserk activation")
	}
	check("Berserk critical", combat.WeaponCHTBlade, 5, 14040, true, false)
	d.zerk.End(a)
	items[1].CriticalMin = 0
	defenseRecord(t, 1004044, a, a, run("dru2", 5, 20))
	defenseRecord(t, 1004045, b, b, run("odar", 10, 25))
	check("close physical bonus", combat.WeaponEUDagger, 5, 4212, false, false)
	check("ranged physical unchanged", combat.WeaponCHBow, 6, 3510, false, false)
	check("ranged magical protection", combat.WeaponEUTStaff, 10, 1890, false, false)
	// The imbue uses its own magic bounds and balance. Its classless
	// modifier inherits ranged absorption from the bow. 1260 x 125% = 1575.
	spell := &refdata.Skill{ID: 1004046, GroupID: 1004046, BasicLevel: 1, Activity: 1, ActionKind: 3, DuraMs: 60000, Mastery1: 257, ParamWords: words(3, run("att", 8, 100, 949, 949, 0), run("getv", int(skillparamWord("MAAT"))))}
	if _, _, why, _ := buffBooks.Start(a, buffSpec(spell, a), time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	rememberRow(false, a, spell)
	check("imbued bow", combat.WeaponCHBow, 6, 3510+1575, false, false)
	gear.worn[b] = append(gear.worn[b], equipment.Equipped{Slot: equipment.SlotShield, ItemID: 4, Durability: 60})
	check("shield blocks both components", combat.WeaponCHBow, 6, 0, false, true)

	// These two formulas have no weapon descriptor. Even a guaranteed
	// shield block cannot absorb them or advance the critical streak.
	for _, pure := range []int{0, 37} {
		row := lifeDrainRow()
		row.ParamWords = words(0, run("lfst", 37))
		if pure > 0 {
			row.ParamWords = words(0, run("pdmg", pure))
		}
		got, err := pvpStrike(ctx, d, caster, row, skillBlowTerms{hits: 1, pureDamage: pure}, victim)
		if err != nil || len(got) != 1 || got[0].blocked || got[0].critical || got[0].damage != 37 || got[0].magicPart != 0 {
			t.Fatalf("pure %d got %+v %v", pure, got, err)
		}
	}
}
