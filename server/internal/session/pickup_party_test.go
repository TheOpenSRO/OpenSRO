package session

import (
	"bufio"
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestGrabPetPartyDistribution(t *testing.T) {
	ctx := context.Background()
	rig := newCOSRig(t, 30)
	if res, _ := rig.use(fxRabbit); res.Error != "" {
		t.Fatal(res.Error)
	}
	d := cosWorld.depsNow()
	owner := entity(t, d.hub, rig.charID)
	pet := cosWorld.owned(rig.charID)[0]
	now := time.Now()
	acct, err := rig.accounts.Register(ctx, "bram", "pw")
	if err != nil {
		t.Fatal(err)
	}
	ally, err := d.chars.Create(ctx, acct.ID, "Bram")
	if err != nil {
		t.Fatal(err)
	}
	const item = 22233
	err = d.items.(*refdata.MemStore).ImportItems(ctx, []refdata.Item{{ID: item, CodeName: "ITEM_ETC_TEST", MaxStack: 50, CanTrade: true, CanDrop: true}})
	if err != nil {
		t.Fatal(err)
	}
	peer := &cosRig{t: t, conn: dialTestServer(t, rig.conn.RemoteAddr().String())}
	t.Cleanup(func() { peer.conn.Close() })
	peer.r = bufio.NewReader(peer.conn)
	peer.send(OpLogin, (&LoginRequest{Username: "bram", Password: "pw"}).Encode())
	if res, err := DecodeLoginResult(peer.until(OpLoginResult).Data); err != nil || !res.OK {
		t.Fatal("ally login", err)
	}
	peer.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: ally.Name}).Encode())
	if res, err := DecodeEnterWorldResult(peer.until(OpEnterWorldResult).Data); err != nil || !res.OK {
		t.Fatal("ally enter", err)
	}
	member := entity(t, d.hub, ally.ID).Session
	pos := owner.Pos
	pos.X += itemShareRange - 2
	d.hub.Relocate(member, pos, world.MoveRelocate, 0)
	dep := combatDeps{chars: d.chars, inv: d.inv, hub: d.hub, ground: grounditem.NewHub()}
	group := func(flags party.Flags) {
		t.Helper()
		dep.parties = party.NewHub()
		_, err := dep.parties.Form(party.Member{Session: owner.Session, CharacterID: owner.CharacterID, Level: 30}, party.Member{Session: member, CharacterID: ally.ID, Level: 30}, flags)
		if err != nil {
			t.Fatal(err)
		}
	}
	point := owner.Pos
	place := func(dx float64) {
		point = owner.Pos
		point.X += dx
		cosWorld.mu.Lock()
		pet.pos = point
		cosWorld.mu.Unlock()
	}
	drop := func(id int64, qty int32, reserved int64) grounditem.Item {
		return dep.ground.Drop(owner.Zone, id, qty, id == grounditem.GoldItemID, float32(point.X), float32(point.Y), float32(point.Z), reserved)
	}
	pick := func(it grounditem.Item, ok bool) {
		t.Helper()
		cosWorld.mu.Lock()
		pet.pick = it.ID
		pet.pickArrival = owner.Arrival
		cosWorld.mu.Unlock()
		cosPick(ctx, dep, pet, uint32(it.ID), now)
		if _, left := dep.ground.Get(it.ID); left == ok {
			t.Fatalf("drop %d remains=%v want success=%v", it.ID, left, ok)
		}
	}
	count := func(bag inventory.Store, id, ref int64, want int) {
		t.Helper()
		slots, err := bag.List(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, s := range slots {
			if s.ItemID == ref {
				got += s.Quantity
			}
		}
		if got != want {
			t.Fatalf("bag %d item %d got %d want %d", id, ref, got, want)
		}
	}
	gold := func(id int64) int64 {
		t.Helper()
		c, err := d.chars.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return c.Gold
	}
	place(0)
	group(party.FlagExpShare)
	reserved := drop(item, 2, ally.ID)
	pick(reserved, false)
	base, other := gold(rig.charID), gold(ally.ID)
	pick(drop(grounditem.GoldItemID, 17, rig.charID), true)
	if gold(rig.charID) != base+17 || gold(ally.ID) != other {
		t.Fatal("shared with item sharing off")
	}
	group(party.FlagItemShare)
	pick(reserved, true)
	count(d.bags, pet.rec.ID, item, 2)
	// Gold measures from the owner, even when the pet is out of range of the other member.
	place(-12)
	pick(drop(grounditem.GoldItemID, 17, rig.charID), true)
	if gold(rig.charID) != base+26 || gold(ally.ID) != other+8 {
		t.Fatal("incorrect split or remainder")
	}
	// Bound drops and gold leave the item cursor alone.
	pick(drop(fxCOSPotion, 1, rig.charID), true)
	count(d.inv, rig.charID, fxCOSPotion, 6)
	place(0)
	shared := drop(item, 3, rig.charID)
	pick(shared, true)
	if got, err := DecodePickUpResult(peer.until(OpPickUpResult).Data); err != nil || got.GroundItemID != shared.ID || got.Quantity != 3 {
		t.Fatalf("ally credit %+v %v", got, err)
	}
	count(d.inv, ally.ID, item, 3)
	count(d.bags, pet.rec.ID, item, 2)
	// The shared grant must finish the collecting pet's order, too.
	msgs := rig.drain()
	ack := pickOK(pet.uid, uint32(shared.ID))
	found := false
	for _, b := range msgs[cos.OpCOSCommandAck] {
		if bytes.Equal(b, ack) {
			found = true
		}
	}
	if !found || len(msgs[party.OpItemNotice]) != 1 {
		t.Fatalf("missing ack or party notice: %v", msgs)
	}
	pick(drop(item, 1, rig.charID), true)
	place(-12)
	pick(drop(item, 1, rig.charID), true) // ally out of the pet's item range, rotation wraps back
	count(d.bags, pet.rec.ID, item, 4)
	place(0)
	// The ally's one slot has room in the stack but there is no empty slot.
	rig.inv.SetCapacityFunc(func(_ context.Context, id int64) int {
		if id == ally.ID {
			return 1
		}
		return 0
	})
	full := drop(item, 5, rig.charID)
	pick(full, false)
	if got := rig.until(cos.OpCOSCommandAck).Data; !bytes.Equal(got, pickFail(pet.uid, uint32(full.ID), 0x1807)) {
		t.Fatalf("full %x", got)
	}
	count(d.inv, ally.ID, item, 3)
	fallback := &cosObj{owner: ally.ID, kind: cos.KindAbility, zone: owner.Zone, rec: cos.Record{ID: 72, RentEnd: now.Add(-time.Second)}}
	cosWorld.add(fallback)
	pick(drop(item, 1, rig.charID), true)
	pick(full, false)
	cosWorld.mu.Lock()
	fallback.rec.RentEnd = now.Add(time.Hour)
	cosWorld.mu.Unlock()
	pick(drop(item, 1, rig.charID), true)
	pick(full, true)
	count(d.bags, fallback.rec.ID, item, 5)
	count(d.inv, ally.ID, item, 3)
	count(d.bags, pet.rec.ID, item, 6)
}
