package session

import (
	"bytes"
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
)

const (
	sockBlade  = 9201
	sockPunch  = 9202
	sockEraser = 9203
	sockStone  = 9204
	sockOther  = 9205 // for armor
	sockLow    = 9206 // a blade too low for the stones
)

func newSocketFixture(t *testing.T) *alchemyFixture {
	t.Helper()
	f := newAlchemyFixture(t, nil)
	if err := f.items.ImportItems(f.ctx, []refdata.Item{
		{ID: sockBlade, MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, ItemClass: 31, MaxSockets: 3, DurabilityMin: 20, DurabilityMax: 30},
		{ID: sockLow, MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, ItemClass: 1, MaxSockets: 3, DurabilityMin: 20, DurabilityMax: 30},
		{ID: sockPunch, MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 10},
		{ID: sockEraser, MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 9},
		{ID: sockStone, CodeName: "STONE_A", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 8, ItemClass: 11, RestoreHPPct: alchemy.SocketForWeapon},
		{ID: sockOther, CodeName: "STONE_B", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 8, ItemClass: 11, RestoreHPPct: alchemy.SocketForArmor},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.items.ImportSkills(f.ctx, []refdata.Skill{
		{ID: 501, BasicCode: "SKILL_STONE_A_01", GroupID: 70, BasicLevel: 1, ActionKind: 4, ParamWords: words(4, run("gdr", 11))},
		{ID: 502, BasicCode: "SKILL_STONE_A_02", GroupID: 70, BasicLevel: 2, ActionKind: 4, ParamWords: words(4, run("gdr", 12))},
		{ID: 503, BasicCode: "SKILL_STONE_A_03", GroupID: 70, BasicLevel: 3, ActionKind: 4, ParamWords: words(4, run("gdr", 15))},
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{sockBlade, sockLow} {
		if err := f.inv.AddItem(f.ctx, f.charID, id, 1); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{sockPunch, sockEraser, sockStone, sockOther} {
		if err := f.inv.AddItem(f.ctx, f.charID, id, 3); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *alchemyFixture) socket(body ...byte) []byte {
	f.t.Helper()
	p := f.send(OpSocket, body)
	if p.Opcode != OpSocketResult {
		f.t.Fatalf("reply %#04x", p.Opcode)
	}
	return p.Data
}

func (f *alchemyFixture) qty(id int64) int {
	bag, err := f.inv.List(f.ctx, f.charID)
	if err != nil {
		f.t.Fatal(err)
	}
	n := 0
	for _, s := range bag {
		if s.ItemID == id {
			n += s.Quantity
		}
	}
	return n
}

func TestSocketRequestShapes(t *testing.T) {
	for _, b := range [][]byte{nil, {2}, {2, 9, 13, 14}, {2, 8, 13, 14, 0}, {3, 8, 13}, {3, 10, 13, 0}, {4, 8, 13, 0}, {1, 9, 0}, {5, 9}} {
		if r, err := DecodeSocketRequest(b); err == nil {
			t.Errorf("% x read as %+v", b, r)
		}
	}
	if r, err := DecodeSocketRequest([]byte{2, 9, 13, 14, 2}); err != nil || *r != (SocketRequest{Action: 2, Op: 9, Slot: 13, Stone: 14, Hole: 2}) {
		t.Errorf("%+v, %v", r, err)
	}
}

// A hole is made, filled and emptied: each spends one of its own material and
// answers with the item's record.
func TestSocketMakeInsertRemove(t *testing.T) {
	f := newSocketFixture(t)
	blade, stone := byte(f.wire(sockBlade)), byte(f.wire(sockStone))
	ok := func(name string, got []byte, action byte) {
		t.Helper()
		if len(got) < 4 || !bytes.Equal(got[:3], []byte{1, action, blade}) {
			t.Fatalf("%s: % x", name, got)
		}
	}
	if got := f.socket(2, 9, blade, stone, 1); !bytes.Equal(got, []byte{2, 9, 0x0d, 0x6c}) || f.qty(sockStone) != 3 {
		t.Fatalf("a stone with no hole: % x", got)
	}
	ok("make", f.socket(3, 8, blade, 1), 3)
	if s := f.slot(sockBlade).Sockets; !s[1].Made || s.Count() != 1 || f.qty(sockPunch) != 2 {
		t.Fatalf("after make: %+v, %d punches", s, f.qty(sockPunch))
	}
	if got := f.socket(3, 8, blade, 1); !bytes.Equal(got, []byte{2, 8, 0x0b, 0x6c}) || f.qty(sockPunch) != 2 {
		t.Fatalf("the hole again: % x", got)
	}
	f.rng.vals = []int{2, 1, 2}
	ok("insert", f.socket(2, 9, blade, stone, 1), 2)
	if h := f.slot(sockBlade).Sockets[1]; h != (inventory.Socket{Made: true, Level: 2, Option: 502, Stone: sockStone}) || f.qty(sockStone) != 2 {
		t.Fatalf("after insert: %+v", h)
	}
	ok("a second hole", f.socket(3, 8, blade, 0), 3)
	if got := f.socket(2, 9, blade, stone, 0); !bytes.Equal(got, []byte{2, 9, 0x0c, 0x6c}) {
		t.Fatalf("the same stone twice: % x", got)
	}
	if got := f.socket(2, 9, blade, byte(f.wire(sockOther)), 0); !bytes.Equal(got, []byte{2, 9, 0x0e, 0x6c}) {
		t.Fatalf("an armor stone in a blade: % x", got)
	}
	ok("remove", f.socket(4, 10, blade, 1), 4)
	if h := f.slot(sockBlade).Sockets[1]; h != (inventory.Socket{Made: true}) || f.qty(sockEraser) != 2 || f.qty(sockStone) != 2 {
		t.Fatalf("after remove: %+v, stones %d", h, f.qty(sockStone))
	}
	if got := f.socket(4, 10, blade, 1); !bytes.Equal(got, []byte{2, 10, 0x11, 0x6c}) || f.qty(sockEraser) != 2 {
		t.Fatalf("an empty hole: % x", got)
	}
}

func TestSocketRefusals(t *testing.T) {
	f := newSocketFixture(t)
	low, stone := byte(f.wire(sockLow)), byte(f.wire(sockStone))
	f.socket(3, 8, low, 0)
	for _, c := range []struct {
		name string
		body []byte
		want []byte
	}{
		{"item below the stone", []byte{2, 9, low, stone, 0}, []byte{2, 9, 0x10, 0x6c}},
		{"slot outside the bag", []byte{3, 8, 5, 0}, []byte{2, 8, 0x06, 0x6c}},
		{"not a stone", []byte{2, 9, low, byte(f.wire(sockPunch)), 0}, []byte{2, 9, 0x13, 0x6c}},
		{"no holes on a shield", []byte{3, 8, byte(f.wire(alcShield)), 0}, []byte{2, 8, 0x0a, 0x6c}},
		{"holes in a stone", []byte{3, 8, stone, 0}, []byte{2, 8, 0x0a, 0x6c}},
	} {
		if got := f.socket(c.body...); !bytes.Equal(got, c.want) {
			t.Errorf("%s: % x, want % x", c.name, got, c.want)
		}
	}
	if f.qty(sockStone) != 3 || f.qty(sockPunch) != 2 {
		t.Error("a refusal spent something")
	}
	if err := f.inv.RemoveItem(f.ctx, f.charID, f.slot(sockPunch).Index, 2); err != nil {
		t.Fatal(err)
	}
	if got := f.socket(3, 8, low, 1); !bytes.Equal(got, []byte{2, 8, 0x08, 0x6c}) {
		t.Errorf("no punch: % x", got)
	}
}

// An insert waits on the alchemy job; a cancel in that time spends nothing.
func TestSocketInsertCancel(t *testing.T) {
	f := newSocketFixture(t)
	blade := byte(f.wire(sockBlade))
	f.socket(3, 8, blade, 0)
	var run func()
	alchemyAfter = func(d time.Duration, fn func()) {
		if d != AlchemyDelay {
			t.Errorf("delay %v", d)
		}
		run = fn
	}
	f.sendNo(OpSocket, []byte{2, 9, blade, byte(f.wire(sockStone)), 0})
	if got := f.socket(1, 9); !bytes.Equal(got, []byte{1, 1, 9}) {
		t.Fatalf("cancel: % x", got)
	}
	run()
	if f.qty(sockStone) != 3 || f.slot(sockBlade).Sockets[0].Filled() {
		t.Error("the cancelled insert ran")
	}
}

// A worn stone's skill counts as known, a broken item's does not.
func TestWornSocketSkills(t *testing.T) {
	f := newSocketFixture(t)
	eq := equipment.NewMemStore(f.inv)
	gearGate.Lock()
	saved, savedEntries := gearGate.src, gearGate.entries
	gearGate.src, gearGate.entries = &gearSources{chars: f.chars, eq: eq, skills: skill.NewMemStore(), items: f.items}, map[int64]*gearEntry{}
	gearGate.Unlock()
	t.Cleanup(func() {
		gearGate.Lock()
		gearGate.src, gearGate.entries = saved, savedEntries
		gearGate.Unlock()
		invalidatePassives(f.charID)
	})
	at := f.slot(sockBlade)
	inst := at.Instance()
	inst.Durability = 20
	inst.Sockets[2] = inventory.Socket{Made: true, Level: 3, Option: 503, Stone: sockStone}
	if err := f.inv.SetInstance(f.ctx, f.charID, at.Index, inst); err != nil {
		t.Fatal(err)
	}
	if got := socketSkills(f.ctx, f.charID); len(got) != 0 {
		t.Errorf("a stone in the bag gives %v", got)
	}
	if err := eq.Equip(f.ctx, f.charID, equipment.SlotWeapon, at.Index); err != nil {
		t.Fatal(err)
	}
	if !socketSkillGranted(f.ctx, f.charID, 503) || socketSkillGranted(f.ctx, f.charID, 502) {
		t.Errorf("worn stones give %v", socketSkills(f.ctx, f.charID))
	}
	st := computePassives(f.ctx, skill.NewMemStore(), f.items, f.charID, gearState{})
	passives.Lock()
	passives.m[f.charID] = st
	passives.Unlock()
	if got := goldGain(f.charID, 1000); got != 1150 {
		t.Errorf("gold with 15%%: %d", got)
	}
}

func passiveRow(t *testing.T, id int64, row ...[]any) {
	t.Helper()
	ref := refdata.NewMemStore()
	if err := ref.ImportSkills(context.Background(), []refdata.Skill{{ID: 601, GroupID: 601, BasicLevel: 1, ActionKind: 4, ParamWords: words(4, row...)}}); err != nil {
		t.Fatal(err)
	}
	known := skill.NewMemStore()
	if err := known.Learn(context.Background(), id, 601); err != nil {
		t.Fatal(err)
	}
	st := computePassives(context.Background(), known, ref, id, gearState{})
	passives.Lock()
	passives.m[id] = st
	passives.Unlock()
	t.Cleanup(func() { invalidatePassives(id) })
}

func TestStoneBonuses(t *testing.T) {
	const id = 88101
	passiveRow(t, id, run("spi", 15), run("hwit", 10), run("msr", 30, 100), run("bldr", 35, 40, 100))
	if got := skillExpGain(id, 1000); got != 150 {
		t.Errorf("skill experience +%d", got)
	}
	z := berserk.NewTracker()
	z.EnsureSeeded(id, berserk.Orbs)
	start := time.Now()
	if !z.ActivateFor(id, berserkExtra(id)) {
		t.Fatal("no berserk")
	}
	if d := z.ActiveUntil(id).Sub(start).Round(time.Second); d != berserk.Duration+10*time.Second {
		t.Errorf("berserk of %v", d)
	}
	damageRollMu.Lock()
	saved := damageRollNG
	damageRollNG = rand.New(rand.NewSource(1))
	damageRollMu.Unlock()
	t.Cleanup(func() { damageRollMu.Lock(); damageRollNG = saved; damageRollMu.Unlock() })
	free := 0
	for range 2000 {
		switch manaSaved(id, 80) {
		case 0:
			free++
		case 80:
		default:
			t.Fatal("a cost between")
		}
	}
	if free < 540 || free > 660 {
		t.Errorf("%d of 2000 casts were free, want about 600", free)
	}
	for _, c := range []struct {
		dist       float64
		phys, magi int
		want       int
	}{{34.9, 101, 0, 40}, {34.9, 0, 77, 77}, {35, 101, 50, 0}} {
		if got := blockReturn(id, c.dist, c.phys, c.magi); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
	const none = 88102
	if goldGain(none, 100) != 100 || skillExpGain(none, 100) != 0 || berserkExtra(none) != 0 || manaSaved(none, 9) != 9 ||
		keepsBlocked(none) || blockReturn(none, 0, 100, 100) != 0 {
		t.Error("a character with no stone gains something")
	}
}

// The blocked blow is worked out only when asked for, and still lands nothing.
func TestBlockedBlowIsHeld(t *testing.T) {
	mods := combat.NeutralModifiers()
	b := combat.ResolveModifiedBlow(1000, 0, 0, 100, 0, 100, 0, 0, nil, nil, mods)
	if !b.Blocked || b.Damage != 0 || b.Held != 0 {
		t.Fatalf("%+v", b)
	}
	mods.KeepBlocked = true
	if b = combat.ResolveModifiedBlow(1000, 0, 0, 100, 0, 100, 0, 0, nil, nil, mods); !b.Blocked || b.Damage != 0 || b.Held != 900 {
		t.Fatalf("%+v", b)
	}
}
