package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

func TestPetPickup1000(t *testing.T) {
	ctx := context.Background()
	rig := newCOSRig(t, 30)
	if res, _ := rig.use(fxRabbit); res.Error != "" {
		t.Fatal(res.Error)
	}
	d := cosWorld.depsNow()
	owner, ok := d.hub.EntityByCharacterID(rig.charID)
	if !ok {
		t.Fatal("owner missing")
	}
	pet := cosWorld.owned(rig.charID)[0]
	pet.pos = world.Position{X: 80}
	now := time.Now()
	ground := grounditem.NewHub()
	dep := &combatDeps{chars: d.chars, hub: d.hub, ground: ground, inv: d.inv}
	old := periodicDeps.Swap(dep)
	t.Cleanup(func() { periodicDeps.Store(old) })
	issue := func(cmd byte, id int64) {
		t.Helper()
		buf := binary.LittleEndian.AppendUint32(nil, pet.uid)
		buf = binary.LittleEndian.AppendUint32(append(buf, cmd), uint32(id))
		e, found := d.hub.For(owner.Session).EntityByCharacterID(rig.charID)
		if !found {
			t.Fatal("owner not in requested world")
		}
		if err := handleCOSCommand(owner.Session, rig.charID, e, buf, d.hub, d.chars); err != nil {
			t.Fatal(err)
		}
	}
	tick := func() { now = now.Add(cosTick); cosWorld.tick(ctx, now) }
	expect := func(want []byte) {
		t.Helper()
		got := rig.until(cos.OpCOSCommandAck).Data
		if !bytes.Equal(got, want) {
			t.Fatalf("reply %x, want %x", got, want)
		}
	}
	gold := func(x float32) grounditem.Item {
		return ground.Drop(owner.Zone, grounditem.GoldItemID, 1, true, x, 0, 0, rig.charID)
	}

	// A clipped approach cannot monopolize the ability pet until decay.
	SetNavmesh(navmesh.NewWorld(nil, map[int]*navmesh.Region{worldmap.RegionID(97, 168): partWallRegion(1000)}))
	t.Cleanup(func() { SetNavmesh(nil) })
	beyond := gold(-60)
	issue(cos.CommandPick, beyond.ID)
	for i := 0; i < 10 && pet.pick != 0; i++ {
		tick()
	}
	if pet.pick != 0 {
		t.Fatalf("unreachable item still targeted at %+v", pet.pos)
	}
	expect(pickFail(pet.uid, uint32(beyond.ID), cosPickBusy))
	if _, ok := ground.Get(beyond.ID); !ok {
		t.Fatal("picked through wall")
	}

	// The owner can interrupt a pending approach and send another.
	issue(cos.CommandPick, beyond.ID)
	near := gold(float32(pet.pos.X))
	issue(cos.CommandPick, near.ID)
	expect(pickFail(pet.uid, uint32(near.ID), cosPickBusy))
	issue(cos.CommandFollow, 0)
	expect(pickFail(pet.uid, uint32(beyond.ID), cosPickBusy))
	issue(cos.CommandPick, near.ID)
	tick()
	expect(pickOK(pet.uid, uint32(near.ID)))
	if _, ok := ground.Get(near.ID); ok {
		t.Fatal("near gold left behind")
	}

	// Missing or reserved drops finish the request without granting loot.
	issue(cos.CommandPick, near.ID)
	tick()
	expect(pickFail(pet.uid, uint32(near.ID), cosPickBusy))
	reserved := ground.Drop(owner.Zone, grounditem.GoldItemID, 1, true, float32(pet.pos.X), 0, 0, rig.charID+1)
	issue(cos.CommandPick, reserved.ID)
	tick()
	expect(pickFail(pet.uid, uint32(reserved.ID), grounditem.ErrNotOwner))
	if _, ok := ground.Get(reserved.ID); !ok {
		t.Fatal("took another player's drop")
	}

	// A full pet bag must release the claim. The same item can then be
	// collected, even if its vertical coordinate is a placeholder.
	const ref = 964753
	if err := d.items.(*refdata.MemStore).ImportItems(ctx, []refdata.Item{{ID: ref, CodeName: "ITEM_TEST_COS", MaxStack: 1, TypeID1: 3, TypeID2: 1, CanDrop: true, CanTrade: true}}); err != nil {
		t.Fatal(err)
	}
	bags := d.bags.(*inventory.MemStore)
	bags.SetCapacity(1)
	if err := bags.AddItem(ctx, pet.rec.ID, fxFlute, 1); err != nil {
		t.Fatal(err)
	}
	drop := ground.Drop(owner.Zone, ref, 1, false, float32(pet.pos.X), 85, 0, rig.charID)
	issue(cos.CommandPick, drop.ID)
	tick()
	expect(pickFail(pet.uid, uint32(drop.ID), 0x18b4))
	bags.SetCapacity(2)
	issue(cos.CommandPick, drop.ID)
	tick()
	expectSlot := func(index byte, id uint32) {
		t.Helper()
		got := rig.until(OpItemMoveResult).Data
		if len(got) < 15 || got[0] != itemOpOK || got[1] != 0x11 || binary.LittleEndian.Uint32(got[2:]) != pet.uid || got[6] != index || binary.LittleEndian.Uint32(got[11:]) != id {
			t.Fatalf("bag pick %x", got)
		}
		if index >= 3 && (len(got) < 17 || binary.LittleEndian.Uint16(got[15:]) != 1) {
			t.Fatalf("expected one added per slot, got %x", got)
		}

	}
	expectSlot(1, ref)
	// Two copies of the same equipment have different records. The
	// second notification must not update the slot of the first one.
	bags.SetCapacity(3)
	copyDrop := ground.Drop(owner.Zone, ref, 1, false, float32(pet.pos.X), 0, 0, rig.charID)
	issue(cos.CommandPick, copyDrop.ID)
	tick()
	expectSlot(2, ref)

	// One pickup updates both slots when a stack spills over.
	const stack = 964754
	if err := d.items.(*refdata.MemStore).ImportItems(ctx, []refdata.Item{{ID: stack, CodeName: "ITEM_TEST_STACK", MaxStack: 5, TypeID1: 3, TypeID2: 3, TypeID3: 1, CanDrop: true, CanTrade: true}}); err != nil {
		t.Fatal(err)
	}
	bags.SetCapacity(5)
	if err := bags.AddItem(ctx, pet.rec.ID, stack, 4); err != nil {
		t.Fatal(err)
	}
	overflow := ground.Drop(owner.Zone, stack, 2, false, float32(pet.pos.X), 0, 0, rig.charID)
	issue(cos.CommandPick, overflow.ID)
	tick()
	expectSlot(3, stack)
	expectSlot(4, stack)

	// Even when a different world cast the last skill, resolve the ground
	// ID in the owner's current world. Each hub allocates IDs from one.
	mgr := gameworld.NewManager(gameworld.ManagerConfig{Ref: gwRef(t), Clock: gameworld.NewFakeClock(now)})
	mgr.AttachOpenWorld(d.hub, combat.NewHub(), ground)
	instance, err := mgr.Open(ctx, 63, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer instance.CloseAsync(gameworld.CloseManual)
	issue(cos.CommandPick, beyond.ID)
	if _, _, _, ok := d.hub.Transfer(owner.Session, instance.Hub, owner.Zone, pet.pos, false); !ok {
		t.Fatal("transfer")
	}
	local := instance.Ground.Drop(owner.Zone, grounditem.GoldItemID, 5, true, float32(pet.pos.X), 0, 0, rig.charID)
	if local.ID != beyond.ID {
		t.Fatal("fixture needs overlapping IDs")
	}
	tick()
	expect(pickFail(pet.uid, uint32(beyond.ID), cosPickBusy))
	if _, ok := instance.Ground.Get(local.ID); !ok {
		t.Fatal("old pick took an item after transfer")
	}
	issue(cos.CommandPick, local.ID)
	tick()
	if _, ok := instance.Ground.Get(local.ID); ok {
		t.Fatal("instance pickup left behind")
	}
	if _, ok := ground.Get(beyond.ID); !ok {
		t.Fatal("wrong ground hub")
	}
	expect(pickOK(pet.uid, uint32(local.ID)))
}
