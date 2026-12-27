package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjPC::OnUseItemReq's CheckReqLevel refuses an item whose character-level
// requirement is not met with 0x186C and keeps the item.
func TestUseItemRefusedBelowRequiredLevel(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 4, CanUse: true, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, RestoreHP: 50,
			ReqLevelType1: 1, ReqLevel1: 50},
		{ID: 5, CanUse: true, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 2, RestoreHP: 50,
			ReqLevelType1: 1, ReqLevel1: 1, ReqLevelType2: 1, ReqLevel2: 40},
		{ID: 6, CanUse: true, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 3, RestoreHP: 50,
			ReqLevelType1: 0x301, ReqLevel1: 1},
	}); err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 4, 3); err != nil {
		t.Fatal(err)
	}
	if err := inv.AddItem(ctx, c.ID, 5, 1); err != nil {
		t.Fatal(err)
	}
	if err := inv.AddItem(ctx, c.ID, 6, 1); err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	handle := UseItemHandler(chars, inv, items, nil, nil, nil, hub, nil, nil, nil, nil)
	use := func() *UseItemResult {
		t.Helper()
		sink.mu.Lock()
		sink.ps = nil
		sink.mu.Unlock()
		if err := handle(ctx, sess, &proto.Packet{Opcode: OpUseItem,
			Data: (&UseItemRequest{CharacterName: "Aria", InventorySlot: 0}).Encode()}); err != nil {
			t.Fatal(err)
		}
		sink.mu.Lock()
		defer sink.mu.Unlock()
		var p *proto.Packet
		for i := len(sink.ps) - 1; i >= 0; i-- {
			if sink.ps[i].Opcode == OpUseItemResult {
				p = sink.ps[i]
				break
			}
		}
		if p == nil {
			t.Fatal("no use-item result")
		}
		res, err := DecodeUseItemResult(p.Data)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := use(); res.Code != 0x186C {
		t.Fatalf("level 1 using a level-50 item: %+v, want code 0x186C", res)
	}
	slots, _ := inv.List(ctx, c.ID)
	kept := 0
	for _, sl := range slots {
		if sl.ItemID == 4 {
			kept = sl.Quantity
		}
	}
	if kept != 3 {
		t.Fatalf("the refused item was spent: %+v", slots)
	}
	// A second slot of the same type is an alternative, not an addition:
	// (1,1)+(1,40) is met at level 1.
	slots, _ = inv.List(ctx, c.ID)
	altSlot := -1
	for _, sl := range slots {
		if sl.ItemID == 5 {
			altSlot = sl.Index
		}
	}
	if altSlot < 0 {
		t.Fatal("item 5 is not in the bag")
	}
	sink.mu.Lock()
	sink.ps = nil
	sink.mu.Unlock()
	if err := handle(ctx, sess, &proto.Packet{Opcode: OpUseItem,
		Data: (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(altSlot)}).Encode()}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	var altRes *UseItemResult
	for _, p := range sink.ps {
		if p.Opcode == OpUseItemResult {
			altRes, _ = DecodeUseItemResult(p.Data)
		}
	}
	sink.mu.Unlock()
	if altRes == nil || altRes.Code != 0 || altRes.Error != "" {
		t.Fatalf("level 1 using (1,1)+(1,40): %+v, want accepted", altRes)
	}
	// Type 0x301 compares the Hwan level and answers its own code 0x18F7.
	tierSlot := -1
	for _, sl := range slots {
		if sl.ItemID == 6 {
			tierSlot = sl.Index
		}
	}
	if tierSlot < 0 {
		t.Fatal("item 6 is not in the bag")
	}
	tryTier := func() *UseItemResult {
		t.Helper()
		sink.mu.Lock()
		sink.ps = nil
		sink.mu.Unlock()
		if err := handle(ctx, sess, &proto.Packet{Opcode: OpUseItem,
			Data: (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(tierSlot)}).Encode()}); err != nil {
			t.Fatal(err)
		}
		sink.mu.Lock()
		defer sink.mu.Unlock()
		for _, p := range sink.ps {
			if p.Opcode == OpUseItemResult {
				res, _ := DecodeUseItemResult(p.Data)
				return res
			}
		}
		return nil
	}
	if res := tryTier(); res == nil || res.Code != 0x18F7 {
		t.Fatalf("hwan scroll at hwan level 0: %+v, want code 0x18F7", res)
	}
	titles.Store(c.ID, titleEntry{level: 1})
	t.Cleanup(func() { titles.Delete(c.ID) })
	if res := tryTier(); res == nil || res.Code != 0 {
		t.Fatalf("hwan scroll at hwan level 1: %+v, want accepted", res)
	}
	if err := chars.SetLeveling(ctx, c.ID, 50, 0, 0, c.Str, c.Int); err != nil {
		t.Fatal(err)
	}
	if res := use(); res.Code != 0 || res.Error != "" {
		t.Fatalf("level 50 using the item: %+v", res)
	}
}
