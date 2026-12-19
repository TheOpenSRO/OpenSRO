package session

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

type weaponFighters struct {
	character.Store
	chars map[int64]*character.Character
}

func (f weaponFighters) GetByID(_ context.Context, id int64) (*character.Character, error) {
	return f.chars[id], nil
}

type weaponGear struct {
	equipment.Store
	worn map[int64][]equipment.Equipped
}

func (g weaponGear) Get(_ context.Context, id int64) ([]equipment.Equipped, error) {
	return g.worn[id], nil
}

// Flat ranges and guaranteed gates let us check individual hits without
// replacing the server's dice. Physical and magical balance both equal 3/4.
func TestWeaponPvPBuilds(t *testing.T) {
	const a, b = 100201, 100202
	chars := weaponFighters{chars: map[int64]*character.Character{
		a: {ID: a, Level: 33, Str: 100, Int: 120, HP: 3000},
		b: {ID: b, Level: 33, Str: 60, Int: 60, HP: 3000},
	}}
	attacker := world.Entity{CharacterID: a, Level: 33, Session: gateway.NewTestSession(a)}
	target := pcTarget(world.Entity{CharacterID: b, Level: 33, Session: gateway.NewTestSession(b)})
	for _, tc := range []struct {
		name                           string
		weapon                         int
		attack                         combat.AttackType
		percent, hits, critical, block int
		shield, necklace               bool
		damage                         int
		crit, blocked                  bool
	}{
		// The five naked slots contribute 14.8% / 23.8%, the shield
		// 4% / 7%. With 60 STR and INT, defences are 41.28 and 78.48.
		// Sword: (120 - 41.28) x .60 x .75 = 35.424, once per hit.
		{"sword into shield", combat.WeaponCHSword, 5, 60, 2, 0, 0, true, false, 35, false, false},
		{"sword without shield", combat.WeaponCHSword, 5, 60, 2, 0, 0, false, false, 39, false, false},
		{"dagger critical", combat.WeaponEUDagger, 5, 100, 1, 100, 0, true, false, 118, true, false},
		// An accessory divides the attack before flat defence comes off.
		{"bow into jewellery", combat.WeaponCHBow, 6, 100, 1, 0, 0, true, true, 44, false, false},
		{"staff magic", combat.WeaponEUTStaff, 10, 180, 1, 100, 0, true, false, 110, false, false},
		{"spear magic into jewellery", combat.WeaponCHSpear, 10, 100, 1, 100, 0, true, true, 37, false, false},
		{"blocked magic", combat.WeaponEUTStaff, 10, 180, 1, 100, 100, true, false, 0, false, true},
		{"blocked critical", combat.WeaponEUDagger, 5, 100, 2, 100, 100, true, false, 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := stubCombatItems{
				1: {ID: 1, TypeID3: combat.WeaponTypeIDCategory, TypeID4: tc.weapon, PhysAttackMin: 120, PhysAttackMax: 120, MagAttackMin: 160, MagAttackMax: 160, CriticalMin: float64(tc.critical)},
				2: {ID: 2, PhysDefenseMin: 24, MagDefenseMin: 46},
				3: {ID: 3, PhysDefenseMin: 6, MagDefenseMin: 14, PDStrMin: 40, MDIntMin: 70, BlockRatioMin: float64(tc.block)},
				4: {ID: 4, PhysAbsorbMin: 20, MagAbsorbMin: 25},
			}
			gear := weaponGear{worn: map[int64][]equipment.Equipped{
				a: {{Slot: equipment.SlotWeapon, ItemID: 1, Durability: 50}},
				b: {{Slot: equipment.SlotMail, ItemID: 2, Durability: 50}},
			}}
			if tc.shield {
				gear.worn[b] = append(gear.worn[b], equipment.Equipped{Slot: equipment.SlotShield, ItemID: 3, Durability: 50})
			}
			if tc.necklace {
				gear.worn[b] = append(gear.worn[b], equipment.Equipped{Slot: equipment.SlotNecklace, ItemID: 4})
			}
			d := combatDeps{chars: chars, eq: gear, items: items}
			terms := skillBlowTerms{hits: tc.hits, damagePercent: tc.percent, attackType: tc.attack}
			row := &refdata.Skill{ID: 100203, ParamWords: words(0, run("att", int(tc.attack), tc.percent, 0, 0, 0))}
			hits, err := pvpStrike(context.Background(), d, attacker, row, terms, target)
			if err != nil || len(hits) != tc.hits {
				t.Fatalf("got %+v, %v", hits, err)
			}
			for i, h := range hits {
				if h.damage != tc.damage || h.magical != tc.attack.IsMagical() || h.critical != tc.crit || h.blocked != tc.blocked {
					t.Errorf("hit %d = %+v, want damage %d critical %v blocked %v", i, h, tc.damage, tc.crit, tc.blocked)
				}
			}
		})
	}
}

func TestWeaponChanceConversions(t *testing.T) {
	ctx := context.Background()
	const id = 100211
	items := stubCombatItems{1: {ID: 1, CriticalMin: 10, CriticalMax: 20}, 2: {ID: 2, BlockRatioMin: 10, BlockRatioMax: 20}}
	eq := fixedEquipment{worn: []equipment.Equipped{
		{Slot: equipment.SlotWeapon, ItemID: 1, Durability: 50, Variance: 18 << (5 * durability.WeaponCriticalGroup)},
		{Slot: equipment.SlotShield, ItemID: 2, Durability: 50, Variance: 18 << (5 * durability.ShieldBlockGroup)},
	}}
	// Both white stats are 15.806. A skill adding 50% gets 7, not 8.
	if got := attackerCritical(ctx, id, eq, items); got != 15 || critWithSkill(got, 2, 50) != 24 {
		t.Fatalf("critical %d with skill %d", got, critWithSkill(got, 2, 50))
	}
	phys := combat.AttackPhysical | combat.AttackClassA
	magic := combat.AttackMagical | combat.AttackClassB
	spec := buff.Spec{SkillID: 100212, GroupID: 100212, CasterID: id, DuraMs: 60000, Stats: []buff.Contribution{
		{Param: buff.ParamBlockByType + 3, Slot: skillparam.SlotBase, Value: 17},
	}}
	if _, _, why, _ := buffBooks.Start(id, spec, time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	defer buffBooks.EndAll(id)
	for _, tc := range []struct {
		state string
		base  int
	}{{"worn", 15}, {"broken", 0}, {"empty", 0}} {
		switch tc.state {
		case "broken":
			eq.worn[1].Durability = durability.Broken
		case "empty":
			eq.worn = eq.worn[:1]
		}
		if got := defenderBlock(ctx, id, eq, items, phys); got != tc.base {
			t.Errorf("%s physical block = %d", tc.state, got)
		}
		if got := defenderBlock(ctx, id, eq, items, magic); got != tc.base+17 {
			t.Errorf("%s magic block = %d", tc.state, got)
		}
	}
}

func TestWeaponStreaksPerSkillAndLogin(t *testing.T) {
	damageRollMu.Lock()
	old := damageRollNG
	damageRollNG = rand.New(rand.NewSource(1002))
	damageRollMu.Unlock()
	t.Cleanup(func() { damageRollMu.Lock(); damageRollNG = old; damageRollMu.Unlock() })
	const a, b = 100221, 100222
	character.SetBonusSource(func(id int64) (character.Bonus, bool) {
		if id == a {
			return character.Bonus{EvadeBlock: 100}, true
		}
		if id == b {
			return character.Bonus{EvadeCrit: 30}, true
		}
		return character.Bonus{}, true
	})
	t.Cleanup(func() { character.SetBonusSource(nil) })
	attacker := world.Entity{CharacterID: a, Level: 33, Session: gateway.NewTestSession(1)}
	target := pcTarget(world.Entity{CharacterID: b, Level: 33, Session: gateway.NewTestSession(2)})
	items := stubCombatItems{
		1: {ID: 1, PhysAttackMin: 100, PhysAttackMax: 100, MagAttackMin: 120, MagAttackMax: 120, CriticalMin: 15},
		2: {ID: 2, BlockRatioMin: 200},
	}
	d := combatDeps{
		chars: weaponFighters{chars: map[int64]*character.Character{
			a: {ID: a, Level: 33, Str: 100, Int: 120}, b: {ID: b, Level: 33, Str: 60, Int: 60},
		}},
		eq: weaponGear{worn: map[int64][]equipment.Equipped{
			a: {{Slot: equipment.SlotWeapon, ItemID: 1, Durability: 50}},
			b: {{Slot: equipment.SlotShield, ItemID: 2, Durability: 50}},
		}},
		items: items,
	}
	roll := func(skill int64, attack combat.AttackType) *combat.ChanceTracker {
		t.Helper()
		row := &refdata.Skill{ID: skill, ParamWords: words(0, run("att", int(attack), 100, 0, 0, 0), run("cr", 3, 50))}
		hits, err := pvpStrike(context.Background(), d, attacker, row, skillBlowTerms{hits: 1, attackType: attack, damagePercent: 100}, target)
		if err != nil || len(hits) != 1 {
			t.Fatalf("hit %+v: %v", hits, err)
		}
		if items[2].BlockRatioMin == 200 && (!hits[0].blocked || hits[0].critical || hits[0].damage != 0) {
			t.Fatalf("blocked hit %+v", hits)
		}
		raw, _ := attacker.Session.Get(weaponRollsKey)
		return raw.(*combat.ChanceTracker)
	}
	// (15 + trunc(15 x .5) + 3) / 1.3 -> 19. The first accumulator is
	// twice the chance, less 100 on success, even for a blocked hit.
	first := roll(123, 5)
	if n, ok := first.Accumulated(123, combat.ChanceCritical); !ok || (n != 38 && n != -62) {
		t.Fatalf("blocked critical accumulator %d, present %v", n, ok)
	}
	items[2].BlockRatioMin = 15
	if roll(124, 10) != first {
		t.Fatal("lost first skill")
	}
	// A pure spell can be blocked (15 / 2 -> 7) but cannot crit.
	if n, ok := first.Accumulated(124, combat.ChanceBlock); !ok || (n != 14 && n != -86) {
		t.Fatalf("second skill block accumulator %d, present %v", n, ok)
	}
	if _, ok := first.Accumulated(124, combat.ChanceCritical); ok {
		t.Fatal("borrowed first skill critical")
	}
	if _, ok := first.Accumulated(123, combat.ChanceBlock); ok {
		t.Fatal("unrelated block advanced first skill")
	}
	attacker.Session = gateway.NewTestSession(3)
	if _, ok := roll(123, 5).Accumulated(124, combat.ChanceBlock); ok {
		t.Fatal("streak followed player across logins")
	}
}

// MEASURED cape hits. Reconstruct the displayed totals with synthetic
// equipment. These samples constrain damage, not the frequency of a block
// or a critical, and the European sample does not establish the endpoints.
func TestWeaponPvPObservedHits(t *testing.T) {
	const a, b = 100231, 100232
	damageRollMu.Lock()
	old := damageRollNG
	damageRollNG = rand.New(rand.NewSource(1002))
	damageRollMu.Unlock()
	t.Cleanup(func() { damageRollMu.Lock(); damageRollNG = old; damageRollMu.Unlock() })
	for _, tc := range []struct {
		name             string
		shield, european bool
		observed         []int
	}{
		{"Spear", true, false, []int{14, 16, 17}},
		{"Glaive", true, false, []int{16, 17, 18, 20}},
		{"Chinese sword", false, false, []int{7, 8}},
		{"Chinese sword against shield", true, false, []int{5, 6, 7}},
		{"European sword against shield", true, true, []int{459, 464, 466}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			level, str, intel, percent := 39, 79, 79, 60
			weapon := refdata.Item{ID: 1, TypeID3: combat.WeaponTypeIDCategory, TypeID4: combat.WeaponCHSword, PhysAttackMin: 39, PhysAttackMax: 43, CriticalMin: 3, HitRateMin: 24, HitRateMax: 24}
			count, critical := 2, 14
			switch tc.name {
			case "Spear":
				weapon.TypeID4, weapon.PhysAttackMin, weapon.PhysAttackMax = combat.WeaponCHSpear, 40, 48
				percent, count, critical = 117, 1, 32
			case "Glaive":
				weapon.TypeID4, weapon.PhysAttackMin, weapon.PhysAttackMax = combat.WeaponCHTBlade, 43, 52
				percent, count, critical = 117, 1, 0
			}
			if tc.european {
				level, str, intel, percent = 109, 526, 199, 123
				weapon.TypeID4 = combat.WeaponEUSword
				weapon.PhysAttackMin, weapon.PhysAttackMax = 18, 22
				weapon.ReinforcePhysMin, weapon.ReinforcePhysMax = 422, 516
				weapon.CriticalMin = 2
			}
			items := stubCombatItems{
				1: &weapon,
				2: {ID: 2, PhysDefenseMin: 10.12, MagDefenseMin: 11.72, ParryRatioMin: 13},
				3: {ID: 3, PhysDefenseMin: 2, MagDefenseMin: 3.2, PDStrMin: 42, MDIntMin: 71, BlockRatioMin: 10},
			}
			eq := weaponGear{worn: map[int64][]equipment.Equipped{
				a: {{Slot: equipment.SlotWeapon, ItemID: 1, Durability: 50}},
				b: {{Slot: equipment.SlotMail, ItemID: 2, Durability: 50}},
			}}
			if tc.shield {
				eq.worn[b] = append(eq.worn[b], equipment.Equipped{Slot: equipment.SlotShield, ItemID: 3, Durability: 50})
			}
			d := combatDeps{chars: weaponFighters{chars: map[int64]*character.Character{
				a: {ID: a, Level: level, Str: str, Int: intel, HP: 5000}, b: {ID: b, Level: 41, Str: 60, Int: 60, HP: 5000},
			}}, eq: eq, items: items}
			attacker := world.Entity{CharacterID: a, Level: level, Session: gateway.NewTestSession(1)}
			target := pcTarget(world.Entity{CharacterID: b, Level: 41, Session: gateway.NewTestSession(2)})
			row := &refdata.Skill{ID: 123, ParamWords: words(0, run("att", 5, percent, 0, 0, 0))}
			normal := map[int]bool{}
			seenCrit, blocked := false, false
			for i := 0; i < 2000; i++ {
				hits, err := pvpStrike(context.Background(), d, attacker, row, skillBlowTerms{hits: count, attackType: 5, damagePercent: percent}, target)
				if err != nil || len(hits) != count {
					t.Fatal(err, hits)
				}
				for _, h := range hits {
					switch {
					case h.blocked:
						blocked = true
					case h.critical:
						seenCrit = seenCrit || h.damage == critical
					default:
						normal[h.damage] = true
					}
				}
			}
			for _, v := range tc.observed {
				if !normal[v] {
					t.Errorf("missing observed hit %d", v)
				}
			}
			if blocked != tc.shield || (count == 2 && !tc.european && len(normal) != len(tc.observed)) || (tc.shield && !tc.european && critical != 0 && !seenCrit) {
				t.Errorf("normal=%v critical %d=%v block=%v", normal, critical, seenCrit, blocked)
			}
		})
	}
}
