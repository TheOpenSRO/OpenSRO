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
