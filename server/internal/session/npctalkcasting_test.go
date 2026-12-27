package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjPC::OnNPCTalkReq refuses the open with NPC_TALK_ERR_BUSY (0x1C0B)
// while the character is casting (IsCasting).
func TestNPCTalkOpenRefusedWhileCasting(t *testing.T) {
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
	keepUp.armRun(c.ID, 9001, time.Hour, &swingCast{}, func(*autoRun) (time.Duration, bool) { return time.Hour, true })
	t.Cleanup(func() { keepUp.Cancel(c.ID) })
	if err := handle(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 1)}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	var got []byte
	if len(sink.ps) > 0 && sink.ps[len(sink.ps)-1].Opcode == npctalk.OpOpenResult {
		got = sink.ps[len(sink.ps)-1].Data
	}
	sink.mu.Unlock()
	if string(got) != string(npctalk.EncodeFail(npctalk.CodeBusy)) {
		t.Fatalf("NPC open while casting: % x, want busy", got)
	}
	keepUp.Cancel(c.ID)
	if err := handle(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 1)}); err != nil {
		t.Fatal(err)
	}
	if _, mode := NPCInteractionMode(sess.ID()); mode != 6 {
		t.Fatalf("the open after the cast: mode %d, want 6", mode)
	}
}
