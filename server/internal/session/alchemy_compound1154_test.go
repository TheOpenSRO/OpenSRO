package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/magicopt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

const (
	cmpMaterial = 9201 + iota
	cmpRondo1
	cmpRondo2
	cmpTablet
	cmpStone
	cmpBlade
	cmpAvatar
	cmpEarth
	cmpWater
	cmpFire
	cmpWind
)

func newCompoundFixture(t *testing.T, opts *magicopt.Table, bag map[int64]int) *alchemyFixture {
	t.Helper()
	f := newAlchemyFixture(t, opts)
	element := func(id int64, name string) refdata.Item {
		return refdata.Item{ID: id, CodeName: "ITEM_ETC_ARCHEMY_ELEMENT_" + name + "_01", MaxStack: 100, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 5}
	}
	four := func(it refdata.Item, stem string) refdata.Item {
		it.Desc1, it.Desc2, it.Desc3, it.Desc4 = stem+"EARTH_01", stem+"WATER_01", stem+"FIRE_01", stem+"WIND_01"
		return it
	}
	const stem = "ITEM_ETC_ARCHEMY_ELEMENT_"
	if err := f.items.ImportItems(f.ctx, []refdata.Item{
		four(refdata.Item{ID: cmpMaterial, CodeName: "MATERIAL", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 4, Price: 1500,
			Param1: 1, ReinforceRate1: 2, ReinforceRate2: 3, ReinforceRate3: 4}, stem),
		{ID: cmpRondo1, CodeName: rondoMaterials, MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 6},
		{ID: cmpRondo2, CodeName: rondoEquipment, MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 6},
		func() refdata.Item {
			it := four(refdata.Item{ID: cmpTablet, CodeName: "TABLET", MaxStack: 20, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 3,
				Param1: 5, ReinforceRate1: 6, ReinforceRate2: 7, ReinforceRate3: 8}, stem)
			it.Desc5 = "STONE"
			return it
		}(),
		{ID: cmpStone, CodeName: "STONE", MaxStack: 1, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 1, ReinforceRate1: 0x00500a00},
		{ID: cmpBlade, CodeName: "BLADE", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, ItemClass: 1, Price: 40, TablePrice: 30000},
		{ID: cmpAvatar, CodeName: "AVATAR", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 13, TypeID4: 1, ItemClass: 1},
		element(cmpEarth, "EARTH"), element(cmpWater, "WATER"), element(cmpFire, "FIRE"), element(cmpWind, "WIND"),
	}); err != nil {
		t.Fatal(err)
	}
	for id := int64(cmpMaterial); id <= cmpWind; id++ {
		if n := bag[id]; n > 0 {
			if err := f.inv.AddItem(f.ctx, f.charID, id, n); err != nil {
				t.Fatal(err)
			}
		}
	}
	return f
}

func (f *alchemyFixture) total(id int64) int {
	f.t.Helper()
	slots, err := f.inv.List(f.ctx, f.charID)
	if err != nil {
		f.t.Fatal(err)
	}
	n := 0
	for _, s := range slots {
		if s.ItemID == id {
			n += s.Quantity
		}
	}
	return n
}

func (f *alchemyFixture) wantTotals(want map[int64]int) {
	f.t.Helper()
	for id, n := range want {
		if got := f.total(id); got != n {
			f.t.Errorf("item %d: %d in the bag, want %d", id, got, n)
		}
	}
}

// compound sends a start for wire slots and returns the raw reply.
func (f *alchemyFixture) compound(op int, slots ...int) string {
	f.t.Helper()
	p := f.send(OpAlchemy, (&AlchemyRequest{Action: AlchemyActionStart, Op: op, Slots: slots}).Encode())
	if p.Opcode != OpAlchemyCompoundResult {
		f.t.Fatalf("answered on %#04x, want %#04x", p.Opcode, OpAlchemyCompoundResult)
	}
	return string(p.Data)
}

func cmpRefused(code uint16) string { return string([]byte{2, byte(code), byte(code >> 8)}) }

func cmpDone(slot, count int) string { return string([]byte{1, 2, byte(slot), byte(count), 0, 0, 0}) }

func TestCompoundOpcodeIsPinned(t *testing.T) {
	if OpAlchemyCompoundResult != 0x014B {
		t.Fatal("the opcode moved; client/scripts/net/alchemy.gd pins it")
	}
}

func TestSplitAMaterialStack(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpMaterial: 3, cmpRondo1: 7})
	slot := f.wire(cmpMaterial)
	// Price 1500: two Rondo a piece.
	if got := f.compound(AlchemyOpSplit, slot); got != cmpDone(slot, 3) {
		t.Fatalf("got % x", got)
	}
	f.wantTotals(map[int64]int{cmpMaterial: 0, cmpRondo1: 1, cmpEarth: 3, cmpWater: 6, cmpFire: 9, cmpWind: 12})
}

func TestSplitWantsItsRondoAndAMaterial(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpMaterial: 3, cmpRondo1: 5})
	slot := f.wire(cmpMaterial)
	for _, c := range []struct {
		slots []int
		want  uint16
	}{
		{[]int{slot}, compoundErrNoRondo},
		{[]int{f.wire(cmpRondo1)}, compoundErrWrongStuff},
		{[]int{slot, slot}, compoundErrTwice},
		{[]int{5}, compoundErrBadSlot},
		{[]int{AlchemyLastBagSlot}, AlchemyErrEmptySlot},
		{nil, compoundErrNothing},
	} {
		if got := f.compound(AlchemyOpSplit, c.slots...); got != cmpRefused(c.want) {
			t.Errorf("%v: got % x, want %#x", c.slots, got, c.want)
		}
	}
	f.wantTotals(map[int64]int{cmpMaterial: 3, cmpRondo1: 5, cmpEarth: 0})
}

func TestSplitWantsRoom(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpMaterial: 1, cmpRondo1: 2})
	free := len(stallEmptySlots(f.ctx, f.inv, f.charID))
	for i := 0; i < free-3; i++ {
		if err := f.inv.AddItem(f.ctx, f.charID, alcShield, 1); err != nil {
			t.Fatal(err)
		}
	}
	slot := f.wire(cmpMaterial)
	if got := f.compound(AlchemyOpSplit, slot); got != cmpRefused(compoundErrNoRoom) {
		t.Fatalf("three free slots: got % x", got)
	}
	// A product that joins a stack needs one slot fewer: one slot goes to the
	// stack itself, so two of them make up the difference.
	for _, id := range []int64{cmpEarth, cmpWater} {
		if err := f.inv.AddItem(f.ctx, f.charID, id, 1); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.compound(AlchemyOpSplit, slot); got != cmpRefused(compoundErrNoRoom) {
		t.Fatalf("one free slot, two to join: got % x", got)
	}
	if err := f.inv.AddItem(f.ctx, f.charID, cmpFire, 1); err != nil {
		t.Fatal(err)
	}
	f.wantTotals(map[int64]int{cmpMaterial: 1, cmpRondo1: 2, cmpEarth: 1, cmpWater: 1, cmpFire: 1})
}

func TestSplitSeveralStacksOneAtATime(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpMaterial: 100, cmpRondo1: 100})
	first := f.wire(cmpMaterial)
	later := make(chan func(), 8)
	alchemyAfter = func(d time.Duration, fn func()) {
		if d != AlchemyDelay {
			t.Errorf("waits %v", d)
		}
		later <- fn
	}
	if got := f.compound(AlchemyOpSplit, first, first+1); got != cmpDone(first, 50) {
		t.Fatalf("got % x", got)
	}
	f.wantTotals(map[int64]int{cmpMaterial: 50, cmpRondo1: 0, cmpEarth: 50})
	// The second has no Rondo left: its refusal ends the run.
	select {
	case next := <-later:
		next()
	case <-time.After(5 * time.Second):
		t.Fatal("no step waiting, want 1")
	}
	if p := f.recv(); string(p.Data) != cmpRefused(compoundErrNoRondo) {
		t.Fatalf("got % x", p.Data)
	}
	f.wantTotals(map[int64]int{cmpMaterial: 50})
	// And the character is free again.
	if got := f.compound(AlchemyOpSplit, first+1); got != cmpRefused(compoundErrNoRondo) {
		t.Fatalf("got % x", got)
	}
}

func TestSplitCancelKeepsTheRest(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpMaterial: 100, cmpRondo1: 200})
	first := f.wire(cmpMaterial)
	var later []func()
	alchemyAfter = func(_ time.Duration, fn func()) { later = append(later, fn) }
	f.compound(AlchemyOpSplit, first, first+1)
	p := f.send(OpAlchemy, (&AlchemyRequest{Action: AlchemyActionCancel}).Encode())
	if p.Opcode != OpAlchemyCompoundResult || string(p.Data) != "\x01\x01" {
		t.Fatalf("%#04x % x", p.Opcode, p.Data)
	}
	later[0]()
	f.wantTotals(map[int64]int{cmpMaterial: 50, cmpRondo1: 100})
}

func TestMakeAStone(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpTablet: 2, cmpEarth: 5, cmpWater: 6, cmpFire: 7, cmpWind: 9})
	slots := []int{f.wire(cmpTablet), f.wire(cmpWind), f.wire(cmpEarth), f.wire(cmpWater), f.wire(cmpFire)}
	f.rng.vals = []int{1}
	if got := f.compound(AlchemyOpMakeStone, slots...); got != cmpDone(slots[0], 1) {
		t.Fatalf("got % x", got)
	}
	f.wantTotals(map[int64]int{cmpTablet: 1, cmpEarth: 0, cmpWater: 0, cmpFire: 0, cmpWind: 1, cmpStone: 1})
	if s := f.slot(cmpStone); s.OptLevel != 0x50 {
		t.Errorf("the stone's assimilation is %d, want the second of Param2's nonzero bytes", s.OptLevel)
	}
	if got := f.compound(AlchemyOpMakeStone, slots[0], slots[1]); got != cmpRefused(compoundErrMismatch) {
		t.Errorf("one element: got % x", got)
	}
	if got := f.compound(AlchemyOpMakeStone, slots[1], slots[0]); got != cmpRefused(compoundErrWrongStuff) {
		t.Errorf("an element first: got % x", got)
	}
}

func TestBreakEquipment(t *testing.T) {
	f := newCompoundFixture(t, nil, map[int64]int{cmpBlade: 1, cmpRondo2: 3})
	slot := f.wire(cmpBlade)
	// EARTH and WATER twice, every roll its lowest. The table's 30000 counts,
	// not the shop's 40; at degree 1
	// 15 % of 400 is 60, 10 % is 40, one more of each.
	if got := f.compound(AlchemyOpBreak, slot); got != cmpDone(slot, 1) {
		t.Fatalf("got % x", got)
	}
	f.wantTotals(map[int64]int{cmpBlade: 0, cmpRondo2: 1, cmpEarth: 61 + 41, cmpWater: 61 + 41, cmpFire: 0})
}

func TestBreakEquipmentRefusals(t *testing.T) {
	opts := magicopt.New([]*magicopt.Row{{ID: 77, Tag: alchemy.TagNoRep}, {ID: 78, Tag: alchemy.TagRepair}})
	f := newCompoundFixture(t, opts, map[int64]int{cmpBlade: 1, cmpAvatar: 1, cmpRondo2: 1, cmpMaterial: 1})
	blade := f.wire(cmpBlade)
	if got := f.compound(AlchemyOpBreak, blade); got != cmpRefused(compoundErrNoRondo) {
		t.Errorf("one Rondo of two: got % x", got)
	}
	if got := f.compound(AlchemyOpBreak, f.wire(cmpAvatar)); got != cmpRefused(compoundErrAvatar) {
		t.Errorf("an avatar: got % x", got)
	}
	if got := f.compound(AlchemyOpBreak, f.wire(cmpMaterial)); got != cmpRefused(compoundErrWrongStuff) {
		t.Errorf("a material: got % x", got)
	}
	for id, want := range map[uint16]uint16{77: compoundErrNoRepair, 78: compoundErrHonour} {
		s := f.slot(cmpBlade)
		inst := s.Instance()
		inst.MagParams = []uint64{inventory.MagParam(id, 1)}
		if err := f.inv.SetInstance(f.ctx, f.charID, s.Index, inst); err != nil {
			t.Fatal(err)
		}
		if got := f.compound(AlchemyOpBreak, blade); got != cmpRefused(want) {
			t.Errorf("option %d: got % x, want %#x", id, got, want)
		}
	}
	// Round 1181: a piece auto-equip gave.
	s := f.slot(cmpBlade)
	if err := f.inv.SetInstance(f.ctx, f.charID, s.Index, inventory.Instance{Durability: 10, Creator: inventory.AutoGear}); err != nil {
		t.Fatal(err)
	}
	if err := f.inv.AddItem(f.ctx, f.charID, cmpRondo2, 1); err != nil {
		t.Fatal(err)
	}
	if got := f.compound(AlchemyOpBreak, blade); got != cmpRefused(compoundErrWrongStuff) {
		t.Errorf("auto-equip gear: got % x", got)
	}
	f.wantTotals(map[int64]int{cmpBlade: 1, cmpRondo2: 2})
}

func TestBreakYieldStones(t *testing.T) {
	// A piece worth its degree's divisor 100 times over: 5 stones, held to 2.
	if _, attr, magic := breakYield(18750*100, 1, 0, 0, &alcScript{}); attr != 2 || magic != 0 {
		t.Errorf("attr %d magic %d, want 2 and 0 without options", attr, magic)
	}
	if _, attr, magic := breakYield(18750*5, 1, 0, 4, &alcScript{}); attr != 0 || magic != 1 {
		t.Errorf("attr %d magic %d, want 0 and 1 with four options", attr, magic)
	}
	// Plus 4 adds a tenth to the first pair and 8 % to the second; roll 11 is
	// the last pair, WIND and FIRE.
	e, _, _ := breakYield(75*1000, 1, 4, 0, &alcScript{vals: []int{11, 0, 0, 11}})
	if e[0] != 0 || e[1] != 0 || e[2] != e[3] || e[3] < 250+180 || e[3] > 252+182 {
		t.Errorf("elements %v", e)
	}
}
