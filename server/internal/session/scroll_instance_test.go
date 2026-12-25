package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

type scrollInstanceRig struct {
	f    *fgwRig
	aria int64
	gate *fgwGate
	sess *gateway.Session
}

// enterScrollInstance puts Aria into a real Forgotten World layer (the
// gameworld manager's own instanced hub).
func enterScrollInstance(t *testing.T) *scrollInstanceRig {
	t.Helper()
	f := newFGWRig(t, map[string]int{"Aria": 40})
	f.use("Aria", f.give("Aria", holeID))
	g := f.gateOfLatestUse("Aria")
	if got := f.portalReplies("Aria", g.UID, 0, 2); got[0] != "02 01 00" || got[1] != "01" {
		t.Fatalf("the instance gate refused Aria: %v", got)
	}
	f.until("Aria", OpChangeZoneResult)
	return &scrollInstanceRig{f: f, aria: f.players["Aria"].charID, gate: g, sess: f.players["Aria"].sess}
}

func newInstanceScrollCaster(t *testing.T, f *fgwRig) *ScrollCaster {
	t.Helper()
	c := NewScrollCaster(f.chars, equipment.NewMemStore(inventory.NewMemStore(nil)), f.hub, nil, nil)
	t.Cleanup(func() { activeScrolls.CompareAndSwap(c, nil) })
	return c
}

func scrollTestItem(id int64, kind int) *refdata.Item {
	return &refdata.Item{ID: id, CodeName: "ITEM_TEST_SCROLL", TypeID1: 3, TypeID2: 3, TypeID3: 3, TypeID4: kind,
		RestoreHP: 30000, RestoreHPPct: 1, CanUse: true}
}

// A return scroll used inside an instanced world casts like one in the field:
// it starts, runs out, and puts the character back at its open-world return
// point.
func TestReturnScrollCastsInsideAnInstanceWorld(t *testing.T) {
	r := enterScrollInstance(t)
	ctx := context.Background()
	wantZone, _, wantPos, _ := returnPointFor(ctx, r.f.chars, r.aria)
	caster := newInstanceScrollCaster(t, r.f)
	var fire func()
	caster.after = func(_ time.Duration, f func()) { fire = f }
	delay, code, err := caster.begin(ctx, r.sess, r.aria, scrollTestItem(fixtureReturnScroll, 1), 0, 0,
		func() error { return nil })
	if err != nil || code != 0 || delay == 0 || fire == nil {
		t.Fatalf("return scroll inside an instance: delay %v code %#x err %v", delay, code, err)
	}
	fire()
	deadline := time.Now().Add(time.Second)
	for {
		e, ok := r.f.hub.EntityByCharacterID(r.aria)
		if ok {
			if e.Zone != wantZone || absF(e.Pos.X-wantPos.X) > 0.05 || absF(e.Pos.Z-wantPos.Z) > 0.05 {
				t.Fatalf("arrived at %q %+v, want %q %+v", e.Zone, e.Pos, wantZone, wantPos)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the return scroll did not bring Aria back to the open world")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// The reverse return scroll is refused inside an instanced world (READ
// s:0x4a00ef: the world test answers 0, code 0x18f5), before any option.
func TestReverseScrollRefusedInsideAnInstanceWorld(t *testing.T) {
	r := enterScrollInstance(t)
	caster := newInstanceScrollCaster(t, r.f)
	caster.after = func(time.Duration, func()) {}
	_, code, err := caster.begin(context.Background(), r.sess, r.aria,
		scrollTestItem(fixtureReverseScroll, 3), ReverseOptionMap, 24, func() error { return nil })
	if err != nil || code != ScrollErrArea {
		t.Fatalf("reverse scroll inside an instance: code %#x err %v, want ScrollErrArea (%#x)", code, err, ScrollErrArea)
	}
}

// The return scroll is refused in a battle arena (READ s:0x4a0445:
// FUN_005f6c90, code 0x187a).
func TestReturnScrollRefusedInBattleArena(t *testing.T) {
	rig := newScrollRig(t, 60)
	prev := arenaRuntime.Load()
	arenaRuntime.Store(&arenaRun{playing: map[int64]*arenaMatch{rig.charID: {}}})
	t.Cleanup(func() { arenaRuntime.Store(prev) })
	res := rig.use(fixtureReturnScroll, 0, 0)
	if res.Error == "" || res.Code != ScrollErrBattleArena {
		t.Fatalf("return scroll in a battle arena: %+v, want 0x187a", res)
	}
}

// A death in an instance leaves the stored death point alone (READ
// s:0x4e0351: the death point is written only when the world test answers 1).
func TestDeathPointUnchangedInsideAnInstance(t *testing.T) {
	r := enterScrollInstance(t)
	ctx := context.Background()
	before := character.SavedPoint{Region: 25000, X: 700, Y: 12, Z: 400}
	if err := r.f.chars.SetReturnPoint(ctx, r.aria, character.DeathPoint, before); err != nil {
		t.Fatal(err)
	}
	recordDeathPoint(ctx, r.f.chars, r.gate.World.Hub, r.aria)
	after, err := r.f.chars.ReturnPoint(ctx, r.aria, character.DeathPoint)
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("death in an instance changed the death point: %+v, want %+v", after, before)
	}
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
