package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

const alcUpper = 9110

func TestAlchemyAdvancedAtBaseCap(t *testing.T) {
	withSettings(t, func(s *settings.Settings) { s.MaxPlus = 14 })
	f := newAlchemyFixture(t, nil)
	sword, err := f.items.GetItem(f.ctx, alcSword)
	if err != nil {
		t.Fatal(err)
	}
	sword.ItemClass, sword.Rarity = 31, 2
	recipe := refdata.Item{ID: alcUpper, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 10, TypeID4: 4, Param1: 0x06000000, ItemClass: 11, Rarity: 2, CodeName: "TEST_WE_RARE_B_11"}
	if err := f.items.ImportItems(f.ctx, []refdata.Item{*sword, recipe}); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.AddItem(f.ctx, f.charID, alcUpper, 3); err != nil {
		t.Fatal(err)
	}
	before := inventory.Instance{OptLevel: 14, Durability: 18, Variance: 55, MagParams: []uint64{inventory.MagParam(1, 7)}, Model: 987, Creator: "Crafter"}
	if err := f.inv.SetInstance(f.ctx, f.charID, f.slot(alcSword).Index, before); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		op   int
		ids  []int64
		code uint16
	}{
		{AlchemyOpReinforce, []int64{alcSword, alcElixir}, alchemy.ErrTargetCannotBeReinforced},
		{AlchemyOpUpper, []int64{alcSword, alcElixir}, alchemy.ErrNotReinforceStuff},
		{AlchemyOpUpper, []int64{alcSword, alcUpper, alcPowder}, alchemy.ErrNotReinforceStuff},
		{AlchemyOpUpper, []int64{alcSword, alcUpper, alcUpper}, alchemy.ErrStuffLoadedTwice},
		{AlchemyOpUpper, []int64{alcSword}, alchemy.ErrRecipeNotLoaded},
		{AlchemyOpUpper, []int64{alcShield, alcUpper}, alchemy.ErrEnchantEquipClassMismatch},
	} {
		if r := f.start(tc.op, tc.ids...); r.OK || r.Code != tc.code {
			t.Fatalf("%v: %+v", tc, r)
		}
	}
	if f.slot(alcUpper).Quantity != 3 || f.slot(alcPowder).Quantity != 5 || f.slot(alcElixir).Quantity != 5 || !f.slot(alcSword).Instance().Equal(before) {
		t.Fatal("a refusal changed the bag")
	}
	r := f.start(AlchemyOpUpper, alcSword, alcUpper)
	if !r.OK || !r.Success || r.Record == nil || r.Record.OptLevel != 14 || r.Record.AdvElixir != 2 || r.Slot != f.wire(alcSword) {
		t.Fatalf("expected +14 (+2), got %+v", r)
	}
	before.AdvElixir = 2
	if r := f.start(AlchemyOpUpper, alcSword, alcUpper); r.OK || r.Code != alchemy.ErrAlreadyDone {
		t.Fatalf("second application: %+v", r)
	}
	if r := f.start(AlchemyOpReinforce, alcSword, alcElixir); r.OK || r.Code != alchemy.ErrTargetCannotBeReinforced {
		t.Fatalf("base cap: %+v", r)
	}
	if f.slot(alcUpper).Quantity != 2 || !f.slot(alcSword).Instance().Equal(before) {
		t.Fatal("expected a single binding and one spent elixir")
	}
}

func TestAlchemyAdvancedMatch(t *testing.T) {
	for _, tc := range []struct {
		kind, rarity, recipeRarity int
		code                       string
		want                       uint8
	}{
		{6, 0, 1, "TEST_WE_A_11", 1}, {6, 3, 1, "TEST_WE_B_11", 2}, {6, 6, 2, "TEST_WE_RARE_A_11", 1},
		{6, 2, 1, "TEST_WE_B_11", 0}, {6, 0, 2, "TEST_WE_RARE_B_11", 0}, {4, 2, 2, "TEST_WE_RARE_B_11", 0},
		{6, 2, 2, "TEST_WE_RARE_C_11", 0}, {6, 2, 2, "TEST_WE_RARE_B_10", 0},
		{10, 0, 1, "TEST_AR_A_11", 1},
	} {
		it := refdata.Item{TypeID3: tc.kind, ItemClass: 32, Rarity: tc.rarity}
		recipe := refdata.Item{ItemClass: 11, Rarity: tc.recipeRarity, Param1: 0x06000000, CodeName: tc.code}
		if tc.kind == 10 {
			recipe.Param1 = 0x01020300
			recipe.Param5 = 0x090a0b00
		}
		bonus, code := advancedBonus(&it, &recipe, 11, inventory.Slot{})
		if bonus != tc.want || (code == alchemy.Success) != (tc.want != 0) {
			t.Errorf("%+v got %d, code %x", tc, bonus, code)
		}
	}
}

// A bonus used before reaching the base cap does not occupy ordinary levels.
func TestAlchemyAdvancedFirst(t *testing.T) {
	withSettings(t, func(s *settings.Settings) { s.MaxPlus = 14 })
	f := newAlchemyFixture(t, nil)
	recipe := refdata.Item{ID: alcUpper, MaxStack: 1, TypeID1: 3, TypeID2: 3, TypeID3: 10, TypeID4: 4,
		Param1: 0x06000000, ItemClass: 1, Rarity: 1, CodeName: "TEST_WE_B_1"}
	if err := f.items.ImportItems(f.ctx, []refdata.Item{recipe}); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.AddItem(f.ctx, f.charID, alcUpper, 1); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.SetInstance(f.ctx, f.charID, f.slot(alcSword).Index, inventory.Instance{OptLevel: 12}); err != nil {
		t.Fatal(err)
	}
	if r := f.start(AlchemyOpUpper, alcSword, alcUpper); !r.Success || r.Record == nil || r.Record.AdvElixir != 2 || r.Record.OptLevel != 12 {
		t.Fatalf("first bonus: %+v", r)
	}
	for _, want := range []uint8{13, 14} {
		f.rng.vals = []int{0}
		r := f.start(AlchemyOpReinforce, alcSword, alcElixir)
		if !r.Success || r.Record == nil || r.Record.AdvElixir != 2 || r.Record.OptLevel != want {
			t.Fatalf("want +%d (+2), got %+v", want, r)
		}
	}
	if r := f.start(AlchemyOpReinforce, alcSword, alcElixir); r.OK || r.Code != alchemy.ErrTargetCannotBeReinforced || f.slot(alcElixir).Quantity != 3 {
		t.Fatalf("expected base cap: %+v", r)
	}
}
