package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CGObjPC::OnNPCTalkReq refuses the open with NPC_TALK_ERR_BUSY (0x1C0B)
// while the interaction byte is non-zero; the open market is mode 9.
func TestNPCTalkOpenRefusedInOpenMarket(t *testing.T) {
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
	trades := trade.NewHub()
	OpenMarketHandler(MarketDeps{Hub: hub, Trades: trades}, nil)
	marketRT.Load().open[c.ID] = sess.ID()
	t.Cleanup(func() { marketRT.Store(nil) })
	handle := NPCTalkHandler(hub, trades)
	if err := handle(ctx, sess, &proto.Packet{Opcode: npctalk.OpOpen,
		Data: npctalk.EncodeOpen(npc.UID, 1)}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.ps) == 0 || string(sink.ps[len(sink.ps)-1].Data) != string(npctalk.EncodeFail(npctalk.CodeBusy)) {
		t.Fatal("NPC open during the open market was not busy")
	}
}
