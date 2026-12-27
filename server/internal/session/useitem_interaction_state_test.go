package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/stall"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjPC::OnUseItemReq refuses with USE_ITEM_ERR_STATE (0x1835) while the
// life-state interaction byte is neither 0 nor 1 (an open NPC menu is 6).
func TestUseItemRefusedDuringNPCInteraction(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 4, CanUse: true, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, RestoreHP: 50},
	}); err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 4, 3); err != nil {
		t.Fatal(err)
	}
	npc := npcAt(5, 100, 0, npcspawn.FromNest)
	npc.Code = "NPC_CH_POTION"
	npc.Shop = true
	npc.Flags, npc.Interact = npcspawn.FlagInteractions, []byte{1}
	installNPCsForTest(t, npc)
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	t.Cleanup(func() { ForgetNPCInteraction(sess.ID()) })
	if err := NPCTalkHandler(hub, trade.NewHub())(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 1)}); err != nil {
		t.Fatal(err)
	}
	if _, mode := NPCInteractionMode(sess.ID()); mode != 6 {
		t.Fatalf("interaction mode %d, want 6", mode)
	}
	sink.mu.Lock()
	sink.ps = nil
	sink.mu.Unlock()
	handle := UseItemHandler(chars, inv, items, nil, nil, nil, hub, nil, nil, nil, nil)
	if err := handle(ctx, sess, &proto.Packet{Opcode: OpUseItem,
		Data: (&UseItemRequest{CharacterName: "Aria", InventorySlot: 0}).Encode()}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	var res *UseItemResult
	if len(sink.ps) > 0 && sink.ps[len(sink.ps)-1].Opcode == OpUseItemResult {
		res, err = DecodeUseItemResult(sink.ps[len(sink.ps)-1].Data)
	}
	sink.mu.Unlock()
	if err != nil || res == nil || res.Code != 0x1835 {
		t.Fatalf("use during NPC interaction: %+v %v, want code 0x1835", res, err)
	}
	slots, _ := inv.List(ctx, c.ID)
	if len(slots) != 1 || slots[0].Quantity != 3 {
		t.Fatalf("the refused potion was spent: %+v", slots)
	}
}

func TestUseItemRefusedInTradeAndStall(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 4, CanUse: true, MaxStack: 10, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, RestoreHP: 50},
	}); err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 4, 3); err != nil {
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
		for _, sent := range sink.ps {
			if sent.Opcode == OpUseItemResult {
				p = sent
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

	// INTERACTMODE 2: the established trade.
	trades := trade.NewHub()
	trades.SetModes(func(id int64) byte {
		if id == c.ID {
			return 2
		}
		return 0
	})
	moveTrades.Store(hub, trades)
	t.Cleanup(func() { moveTrades.Delete(hub) })
	if res := use(); res.Code != 0x1835 {
		t.Fatalf("item use in trade: %+v, want code 0x1835", res)
	}
	moveTrades.Delete(hub)

	// INTERACTMODE 4: the player's stall.
	stalls := stall.NewHub()
	if _, err := stalls.Open(stall.Member{CharacterID: c.ID, Session: sess, Name: "Aria"}, "Shop", 0); err != nil {
		t.Fatal(err)
	}
	stallRT.Store(&StallDeps{Stalls: stalls})
	t.Cleanup(func() { stallRT.Store(nil) })
	if res := use(); res.Code != 0x1835 {
		t.Fatalf("item use in a stall: %+v, want code 0x1835", res)
	}
	stallRT.Store(nil)

	// INTERACTMODE 2: a visitor of another's stall, as StallHandler and
	// ExchangeHandler wire it.
	visited := stall.NewHub()
	if _, err := visited.Open(stall.Member{CharacterID: c.ID + 1, Name: "Bram"}, "Shop", 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := visited.Join(c.ID+1, stall.Member{CharacterID: c.ID, Session: sess, Name: "Aria"}); err != nil {
		t.Fatal(err)
	}
	trades.SetModes(visited.Mode)
	moveTrades.Store(hub, trades)
	if res := use(); res.Code != 0x1835 {
		t.Fatalf("item use at another's stall: %+v, want code 0x1835", res)
	}
	moveTrades.Delete(hub)

	// INTERACTMODE 9: the open market.
	marketRT.Store(&marketRuntime{open: map[int64]uint64{c.ID: 1}})
	t.Cleanup(func() { marketRT.Store(nil) })
	if res := use(); res.Code != 0x1835 {
		t.Fatalf("item use in the open market: %+v, want code 0x1835", res)
	}
	marketRT.Store(nil)
	slots, _ := inv.List(ctx, c.ID)
	if len(slots) != 1 || slots[0].Quantity != 3 {
		t.Fatalf("a refused potion was spent: %+v", slots)
	}

	// All of it over: the potion works.
	if res := use(); res.Error != "" || res.Remaining != 2 {
		t.Fatalf("item use after the interactions: %+v", res)
	}
}
