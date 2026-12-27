package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjPC::OnNPCTalkReq stops the walk before it reads the NPC or refuses
// anything, so both an accepted and a refused open end movement.
func TestNPCTalkOpenHaltsWalking(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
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
	handle := NPCTalkHandler(hub, trade.NewHub())
	move := func() {
		t.Helper()
		if _, st := hub.StartMove(sess, world.MoveOrder{Dest: world.Position{X: 200, Z: 0}, Speed: 50}); st != world.MoveAccepted {
			t.Fatalf("start move = %v", st)
		}
	}

	move()
	if err := handle(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 2)}); err != nil {
		t.Fatal(err)
	}
	if hub.Moving() != 0 {
		t.Fatal("a refused NPC open left the character walking")
	}

	move()
	if err := handle(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 1)}); err != nil {
		t.Fatal(err)
	}
	if hub.Moving() != 0 {
		t.Fatal("an accepted NPC open left the character walking")
	}
	if _, mode := NPCInteractionMode(sess.ID()); mode != 6 {
		t.Fatalf("mode after the store %d, want 6", mode)
	}
}

func TestNPCTalkOpenEndsHide(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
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
	t.Cleanup(func() {
		ForgetNPCInteraction(sess.ID())
		buffBooks.EndAll(c.ID)
	})
	hide := hiddenSkill(1)
	if _, _, refused, _ := buffBooks.Start(c.ID, buffSpec(hide, c.ID), time.Now()); refused != buff.NotRefused {
		t.Fatalf("hide buff refused: %v", refused)
	}
	if buffBooks.Sight(c.ID).Hide == 0 {
		t.Fatal("the hide buff did not hide Aria")
	}
	if err := NPCTalkHandler(hub, trade.NewHub())(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 1)}); err != nil {
		t.Fatal(err)
	}
	if h := buffBooks.Sight(c.ID).Hide; h != 0 {
		t.Fatalf("an NPC open left the hide buff active (mask %d)", h)
	}
}
