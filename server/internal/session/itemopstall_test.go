package session

import (
	"bytes"
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/stall"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// StorageOperation refuses an item operation while the player's stall is open
// (INTERACTMODE 4, s:0x50f7b8..s:0x50f7e8) with 0x1834.
func TestItemMoveRefusedWhileStalling(t *testing.T) {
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
	stalls := stall.NewHub()
	if _, err := stalls.Open(stall.Member{CharacterID: c.ID, Session: sess, Name: "Aria"}, "Shop", 0); err != nil {
		t.Fatal(err)
	}
	stallRT.Store(&StallDeps{Stalls: stalls})
	t.Cleanup(func() { stallRT.Store(nil) })

	handle := ItemOpHandler(ItemOpDeps{Hub: hub, Inv: inv, Items: items})
	if err := handle(ctx, sess, &proto.Packet{Opcode: OpItemMove,
		Data: encodeItemMove(ItemMoveRequest{Type: ItemMoveBagToBag, Src: 0, Dst: 1, Count: 2})}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	var got *proto.Packet
	if len(sink.ps) > 0 {
		got = sink.ps[len(sink.ps)-1]
	}
	sink.mu.Unlock()
	if got == nil || !bytes.Equal(got.Data, EncodeItemFail(ExchangeErrBlocked)) {
		var data []byte
		if got != nil {
			data = got.Data
		}
		t.Fatalf("item move while stalling: % x, want 0xB034 2 0x1834", data)
	}

	sink.mu.Lock()
	sink.ps = nil
	sink.mu.Unlock()
	if err := InventoryMoveHandler(chars, inv, items, hub)(ctx, sess, &proto.Packet{Opcode: OpInventoryMove,
		Data: (&InventoryMoveRequest{CharacterName: "Aria", From: 0, To: 1}).Encode()}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.ps) == 0 || !bytes.Equal(sink.ps[len(sink.ps)-1].Data, (&InventoryListResult{Error: stallBusyReason}).Encode()) {
		t.Fatal("the custom bag move was not refused during the stall")
	}
}
