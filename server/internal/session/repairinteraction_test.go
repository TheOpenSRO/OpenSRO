package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjNPCNPC::OnRepairRequest refuses 5 without an open NPC offering
// interaction 4, and 4 beyond the NPC's reach.
func TestRepairNeedsOpenRepairNPC(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(nil)
	eq := equipment.NewMemStore(inv)
	npc := npcAt(5, 100, 0, npcspawn.FromNest)
	npc.Code = "NPC_CH_SMITH"
	npc.Flags, npc.Interact = npcspawn.FlagInteractions, []byte{4}
	installNPCsForTest(t, npc)
	hub := world.NewHub()
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(1, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	t.Cleanup(func() { ForgetNPCInteraction(sess.ID()) })
	handle := RepairHandlerWithBag(chars, eq, inv, nil, trade.NewHub(), hub)
	call := func() int32 {
		t.Helper()
		sink.mu.Lock()
		sink.ps = nil
		sink.mu.Unlock()
		if err := handle(ctx, sess, &proto.Packet{Opcode: OpRepair,
			Data: (&RepairRequest{CharacterName: "Aria", Slot: RepairAllSlots}).Encode()}); err != nil {
			t.Fatal(err)
		}
		sink.mu.Lock()
		defer sink.mu.Unlock()
		if len(sink.ps) == 0 {
			t.Fatal("no repair result")
		}
		res, err := DecodeRepairResult(sink.ps[len(sink.ps)-1].Data)
		if err != nil {
			t.Fatal(err)
		}
		return res.Code
	}
	if code := call(); code != 5 {
		t.Fatalf("repair with no open NPC = %d, want 5", code)
	}
	npcInteractions.mu.Lock()
	npcInteractions.m[sess.ID()] = &npcInteraction{entity: npc.UID, selected: true, mode: 6, ids: []byte{4}}
	npcInteractions.mu.Unlock()
	if code := call(); code == 5 {
		t.Fatal("a repair at an open repair NPC was refused with 5")
	}
	// An open NPC without interaction 4 answers 5.
	other := npcAt(6, 120, 0, npcspawn.FromNest)
	other.Code = "NPC_CH_POTION"
	other.Flags, other.Interact = npcspawn.FlagInteractions, []byte{1}
	installNPCsForTest(t, npc, other)
	npcInteractions.mu.Lock()
	npcInteractions.m[sess.ID()] = &npcInteraction{entity: other.UID, selected: true, mode: 6, ids: []byte{1}}
	npcInteractions.mu.Unlock()
	if code := call(); code != 5 {
		t.Fatalf("repair at an NPC without interaction 4 = %d, want 5", code)
	}
	// A repair NPC out of reach answers 4.
	hub.Relocate(sess, world.Position{X: 1000, Z: 0}, world.MoveRelocate, 0)
	npcInteractions.mu.Lock()
	npcInteractions.m[sess.ID()] = &npcInteraction{entity: npc.UID, selected: true, mode: 6, ids: []byte{4}}
	npcInteractions.mu.Unlock()
	if code := call(); code != 4 {
		t.Fatalf("repair with the smith out of reach = %d, want 4", code)
	}
}
