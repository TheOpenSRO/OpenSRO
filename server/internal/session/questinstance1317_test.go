package session

import (
	"bufio"
	"context"
	"encoding/binary"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1317: a quest is taken from an NPC of the world the player is in, not
// of the open world only: the answers of a player in the Job Temple were lost,
// and none of its agents could give a quest.
func TestQuestInAnotherWorld(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	accounts, chars := account.NewMemStore(), character.NewMemStore()
	accounts.Add("Aria", "pw")
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	ref, store := refdata.NewMemStore(), quest.NewMemStore()
	hub, temple := world.NewHub(), world.NewHub()
	giver := npcAt(7, 100, 0, npcspawn.FromNest)
	giver.Code, giver.Flags, giver.Interact = "NPC_T_GIVER", npcspawn.FlagInteractions, []byte{1}
	installNPCsForTest(t, giver)
	InstallQuests(testQuestCatalog(), QuestDeps{Store: store, Chars: chars, Inv: inventory.NewMemStore(ref), Items: ref, Hub: hub})
	t.Cleanup(func() { InstallQuests(nil, QuestDeps{}); ForgetNPCInteraction(1); ForgetQuestSession(1) })
	srv := &gateway.Server{Addr: freeAddr(t), Handle: gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub), NPCTalkHandler(hub, trade.NewHub()), QuestHandler())}
	serveForTest(t, ctx, srv)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	cl := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	cl.send(OpLogin, (&LoginRequest{Username: "Aria", Password: "pw"}).Encode())
	cl.next(OpLoginResult)
	cl.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	cl.next(OpEnterWorldResult)
	e, _ := hub.FindByName("Aria")
	if _, _, _, ok := hub.Transfer(e.Session, temple, e.Zone, world.Position{X: 50}, false); !ok {
		t.Fatal("not moved to the other world")
	}
	// Taken as talked: the page the giver opens, its first line, accept.
	rt := questRT.Load()
	rt.mu.Lock()
	rt.talks[e.Session.ID()] = &questTalk{characterID: c.ID, npc: "NPC_T_GIVER", stage: talkList, list: []talkEntry{{questID: 901, offer: true}}}
	rt.mu.Unlock()
	cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	cl.next(quest.OpTalkPage)
	cl.send(quest.OpTalkAnswer, []byte{quest.RespAccept})
	if up := cl.next(quest.OpUpdate).Data; up[0] != quest.UpdateAdd || binary.LittleEndian.Uint32(up[1:]) != 901 {
		t.Fatalf("taken: % x", up)
	}
	cl.next(quest.OpTalkPage)
	cl.send(quest.OpTalkAnswer, []byte{quest.RespConfirm})
	cl.send(npctalk.OpEnd, npctalk.EncodeEntity(giver.UID))
	if st, _ := store.States(ctx, c.ID); len(st) != 1 || st[0].QuestID != 901 {
		t.Fatalf("the log holds %+v", st)
	}
}
