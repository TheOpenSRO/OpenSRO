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

// CGObjPC::OnUseItemReq stops the walk for a quest/event item (3/3/9) or a
// 3/3/15 item before checking the siege or raising the use event.
func TestQuestItemUseHaltsWalking(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 9001, CanUse: true, TypeID1: 3, TypeID2: 3, TypeID3: 9, TypeID4: 1},
		{ID: 9002, CanUse: true, TypeID1: 3, TypeID2: 3, TypeID3: 15, TypeID4: 1},
		{ID: 9003, CanUse: true, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, RestoreHP: 50},
	}); err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(items)
	for _, id := range []int64{9001, 9002, 9003} {
		if err := inv.AddItem(ctx, c.ID, id, 1); err != nil {
			t.Fatal(err)
		}
	}
	slotOf := func(id int64) int {
		t.Helper()
		slots, err := inv.List(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, sl := range slots {
			if sl.ItemID == id {
				return sl.Index
			}
		}
		t.Fatalf("item %d is not in the bag", id)
		return -1
	}
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	handle := UseItemHandler(chars, inv, items, nil, nil, nil, hub, nil, nil, nil, nil)
	move := func() {
		t.Helper()
		if _, st := hub.StartMove(sess, world.MoveOrder{Dest: world.Position{X: 200, Z: 0}, Speed: 50}); st != world.MoveAccepted {
			t.Fatalf("start move = %v", st)
		}
	}
	use := func(id int64) {
		t.Helper()
		p := &proto.Packet{Opcode: OpUseItem, Data: (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(slotOf(id))}).Encode()}
		if err := handle(ctx, sess, p); err != nil {
			t.Fatal(err)
		}
	}

	for _, id := range []int64{9001, 9002} {
		move()
		use(id)
		if hub.Moving() != 0 {
			t.Fatalf("using item %d left the character walking", id)
		}
	}

	move()
	use(9003)
	if hub.Moving() == 0 {
		t.Fatal("using an ordinary potion stopped the walk")
	}
}
