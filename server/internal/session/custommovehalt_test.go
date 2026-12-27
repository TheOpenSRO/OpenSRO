package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The retail 0x7034 bag move, equip and unequip are OpenSRO's own messages;
// they still go through StorageOperation's opening StopMove (s:0x50f620).
func TestCustomBagAndGearMovesHaltWalking(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := stubShopItems{100: {ID: 100, MaxStack: 10, TypeID1: 3, TypeID2: 1, TypeID3: 6}}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 100, 1); err != nil {
		t.Fatal(err)
	}
	eq := equipment.NewMemStore(inv)
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	move := func() {
		t.Helper()
		if _, st := hub.StartMove(sess, world.MoveOrder{Dest: world.Position{X: 200, Z: 0}, Speed: 50}); st != world.MoveAccepted {
			t.Fatalf("start move = %v", st)
		}
	}

	move()
	if err := InventoryMoveHandler(chars, inv, items, hub)(ctx, sess, &proto.Packet{Opcode: OpInventoryMove,
		Data: (&InventoryMoveRequest{CharacterName: "Aria", From: 0, To: 1}).Encode()}); err != nil {
		t.Fatal(err)
	}
	if hub.Moving() != 0 {
		t.Fatal("a bag move left the character walking")
	}

	handleGear := EquipmentHandlerWithBroadcast(chars, eq, nil, nil, nil, hub)
	move()
	if err := handleGear(ctx, sess, &proto.Packet{Opcode: OpEquip, Data: (&EquipRequest{CharacterName: "Aria",
		Slot: equipment.SlotWeapon, InventorySlot: 1}).Encode()}); err != nil {
		t.Fatal(err)
	}
	if hub.Moving() != 0 {
		t.Fatal("equipping left the character walking")
	}

	move()
	if err := handleGear(ctx, sess, &proto.Packet{Opcode: OpUnequip, Data: (&UnequipRequest{CharacterName: "Aria",
		Slot: equipment.SlotWeapon}).Encode()}); err != nil {
		t.Fatal(err)
	}
	if hub.Moving() != 0 {
		t.Fatal("unequipping left the character walking")
	}
}
