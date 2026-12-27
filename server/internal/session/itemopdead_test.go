package session

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjPC::StorageOperation refuses a dead character's operation with 2
// before dispatching its type (only the mall's buy 0x18 and the server's own
// 0x17 pass).
func TestDeadCharacterItemMoveRefused(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := stubShopItems{100: {ID: 100, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1}}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 100, 5); err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	if !hub.SetLifeState(c.ID, world.LifeAlive, world.LifeDead, time.Now()) {
		t.Fatal("could not mark Aria dead")
	}
	handle := ItemOpHandler(ItemOpDeps{Hub: hub, Inv: inv, Items: items})
	for _, req := range []ItemMoveRequest{
		{Type: ItemMoveBagToBag, Src: 0, Dst: 1, Count: 2},
		{Type: ItemMoveSell, Src: 0, Count: 1, NPC: 7},
	} {
		sink.mu.Lock()
		sink.ps = nil
		sink.mu.Unlock()
		if err := handle(ctx, sess, &proto.Packet{Opcode: OpItemMove, Data: encodeItemMove(req)}); err != nil {
			t.Fatal(err)
		}
		sink.mu.Lock()
		ps := append([]*proto.Packet(nil), sink.ps...)
		sink.mu.Unlock()
		if len(ps) != 1 || !bytes.Equal(ps[0].Data, EncodeItemFail(ItemErrDead)) {
			var got []byte
			if len(ps) > 0 {
				got = ps[0].Data
			}
			t.Fatalf("dead item move %+v: % x, want 0xB034 2 2", req, got)
		}
	}
	slots, err := inv.List(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || slots[0].Index != 0 || slots[0].Quantity != 5 {
		t.Fatalf("a dead character's move changed the bag: %+v", slots)
	}
}

func TestDeadCharacterCustomItemMessagesRefused(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := stubShopItems{100: {ID: 100, Price: 5, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1}}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 100, 1); err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	if !hub.SetLifeState(c.ID, world.LifeAlive, world.LifeDead, time.Now()) {
		t.Fatal("could not mark Aria dead")
	}
	check := func(name string, err error, op uint16, want []byte) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sink.mu.Lock()
		defer sink.mu.Unlock()
		if len(sink.ps) == 0 || sink.ps[len(sink.ps)-1].Opcode != op || !bytes.Equal(sink.ps[len(sink.ps)-1].Data, want) {
			var got []byte
			var gotOp uint16
			if len(sink.ps) > 0 {
				gotOp, got = sink.ps[len(sink.ps)-1].Opcode, sink.ps[len(sink.ps)-1].Data
			}
			t.Fatalf("%s: %#04x % x, want %#04x % x", name, gotOp, got, op, want)
		}
		sink.ps = nil
	}
	check("bag move", InventoryMoveHandler(chars, inv, items, hub)(ctx, sess, &proto.Packet{Opcode: OpInventoryMove,
		Data: (&InventoryMoveRequest{CharacterName: "Aria", From: 0, To: 1}).Encode()}), OpInventoryMoveResult,
		(&InventoryListResult{Error: deadRefusal}).Encode())
	check("equip", handleEquip(ctx, sess, &proto.Packet{Opcode: OpEquip,
		Data: (&EquipRequest{CharacterName: "Aria", Slot: 6, InventorySlot: 0}).Encode()}, chars, nil, nil, nil, nil, hub),
		OpEquipmentResult, (&EquipmentResult{Error: deadRefusal}).Encode())
	check("shop buy", handleShopBuy(ctx, sess, &proto.Packet{Opcode: OpShopBuy,
		Data: (&ShopBuyRequest{CharacterName: "Aria", ItemID: 100, Quantity: 1}).Encode()}, chars, nil, nil, hub),
		OpShopBuyResult, (&ShopBuyResult{Reason: deadRefusal}).Encode())
	check("storage move", handleStorageMove(ctx, sess, &proto.Packet{Opcode: OpStorageWithdraw,
		Data: (&StorageMoveRequest{CharacterName: "Aria", Slot: 0, Quantity: 1}).Encode()}, chars, nil, nil, false, hub),
		OpStorageWithdrawResult, (&StorageMoveResult{Reason: deadRefusal}).Encode())
	check("storage gold", handleStorageGold(ctx, sess, &proto.Packet{Opcode: OpStorageGold,
		Data: (&StorageGoldRequest{CharacterName: "Aria", Op: StorageGoldDeposit, Amount: 1}).Encode()}, chars, nil, nil, hub),
		OpStorageGoldResult, (&StorageGoldResult{Reason: deadRefusal}).Encode())
}
