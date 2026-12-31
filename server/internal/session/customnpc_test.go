package session

import (
	"bufio"
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/customnpc"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/shop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// An NPC of the server owner's own over a real socket (round 1311): its store
// lists and takes its own prices, at that store alone; its trips test the level
// and the purse, take the fee and move the player.
func TestCustomNPCSellsAndTravels(t *testing.T) {
	ctx := context.Background()
	accounts, chars := account.NewMemStore(), character.NewMemStore()
	accounts.Add("Aria", "pw")
	if _, err := chars.Create(ctx, 1, "Aria"); err != nil {
		t.Fatal(err)
	}
	const herb, blade = 901, 902
	refs := refdata.NewMemStore()
	if err := refs.ImportItems(ctx, []refdata.Item{
		{ID: herb, CodeName: "ITEM_T_HERB", TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, MaxStack: 50, Price: 60, SellPrice: 10},
		{ID: blade, CodeName: "ITEM_T_BLADE", TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, MaxStack: 1, Price: 1000, SellPrice: 400},
	}); err != nil {
		t.Fatal(err)
	}
	all, _ := refs.ListAll(ctx)
	defs, err := customnpc.Parse([]byte(`{"npcs": [{"name": "Mira", "look": "NPC_X", "greeting": "Hello",
		"at": {"region": "97/168", "x": 1060, "y": 0, "z": 960},
		"store": [{"label": "Wares", "tabs": [{"label": "All", "goods": [{"item": "ITEM_T_HERB", "price": 5}, "ITEM_T_BLADE"]}]}],
		"trips": [
			{"label": "South", "to": {"region": "96/168", "x": 300, "y": 0, "z": 400}, "fee": 200, "min_level": 10, "confirm": "Go?"},
			{"label": "Far too dear", "to": {"region": "96/168", "x": 300, "y": 0, "z": 400}, "fee": 100000}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	def := defs[0]
	if err := def.Check(); err != nil {
		t.Fatal(err)
	}
	ready, err := def.Resolve(all, shop.Price, shop.SellValue)
	if err != nil {
		t.Fatal(err)
	}
	npc := def.Spawn(26823, npcspawn.UIDBase+6, 0, true)
	other := npcAt(5, 100, 0, npcspawn.FromNest)
	other.Code, other.Shop = "NPC_CH_POTION", true
	other.Flags, other.Interact = npcspawn.FlagInteractions, []byte{1}
	installNPCsForTest(t, other, npc)
	trips := map[uint8]NPCTrip{}
	for i, tr := range def.Trips {
		trips[uint8(i+1)] = NPCTrip{NPC: def.Name, Label: tr.Label, Region: int(tr.To.Region), X: tr.To.X, Z: tr.To.Z, Fee: tr.Fee, MinLevel: tr.MinLevel}
	}
	InstallNPCShopDefs(map[uint32]NPCShopDef{npc.UID: {Payload: ready.Shop.Encode(npc.UID), Goods: ready.Shop.Goods(), Prices: ready.Prices,
		ActionsPayload: ready.Shop.EncodeActions(npc.UID), Actions: map[uint8]string{1: customnpc.ActionTrip, 2: customnpc.ActionTrip}, Trips: trips}})
	t.Cleanup(func() { InstallNPCShopDefs(nil); ForgetNPCInteraction(1) })

	hub := world.NewHub()
	inv := inventory.NewMemStore(refs)
	eq := equipment.NewMemStore(inv)
	svc := &shop.Service{Gold: chars, Inv: inv, Items: refs}
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), NPCTalkHandler(hub, trade.NewHub()),
		ShopHandler(chars, svc, nil, nil), TeleportHandler(chars, eq, hub, nil, gm.ParseAccounts(""), false, nil, nil))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	serveForTest(t, sctx, srv)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.send(OpLogin, (&LoginRequest{Username: "Aria", Password: "pw"}).Encode())
	if lr, err := DecodeLoginResult(c.next(OpLoginResult).Data); err != nil || !lr.OK {
		t.Fatalf("login: %v %+v", err, lr)
	}
	c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	if er, err := DecodeEnterWorldResult(c.next(OpEnterWorldResult).Data); err != nil || !er.OK {
		t.Fatalf("enter: %v %+v", err, er)
	}
	e, _ := hub.FindByName("Aria")
	if e.Zone != "jangan" {
		t.Skipf("the test NPCs stand in the jangan frame; the world put Aria in %q", e.Zone)
	}
	hub.Relocate(e.Session, world.Position{X: 50, Z: 0}, world.MoveRelocate, 0)
	purse := func(want int64) {
		t.Helper()
		if ch, _ := chars.GetByID(ctx, e.CharacterID); ch.Gold != want {
			t.Fatalf("%d gold, want %d", ch.Gold, want)
		}
	}
	ch, _ := chars.GetByID(ctx, e.CharacterID)
	if err := chars.AddGold(ctx, e.CharacterID, 5000-ch.Gold); err != nil {
		t.Fatal(err)
	}
	price := func(id int64) int64 {
		t.Helper()
		c.send(OpShopList, (&ShopListRequest{ItemIDs: []int64{id}}).Encode())
		lr, err := DecodeShopListResult(c.next(OpShopListResult).Data)
		if err != nil || len(lr.Entries) != 1 {
			t.Fatalf("list %d: %v %+v", id, err, lr)
		}
		return lr.Entries[0].Price
	}
	buy := func(id int64, n int32) *ShopBuyResult {
		t.Helper()
		c.send(OpShopBuy, (&ShopBuyRequest{CharacterName: "Aria", ItemID: id, Quantity: n}).Encode())
		r, err := DecodeShopBuyResult(c.next(OpShopBuyResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	open := func(uid uint32) {
		t.Helper()
		c.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
		c.next(npctalk.OpSelectResult)
		c.send(npctalk.OpOpen, npctalk.EncodeOpen(uid, 1))
		c.next(npctalk.OpOpenResult)
		if at, mode := NPCInteractionMode(e.Session.ID()); at != uid || mode != 6 {
			t.Fatalf("the store of %#x is not open: %#x, mode %d", uid, at, mode)
		}
	}
	if p := price(herb); p != 60 {
		t.Fatalf("with no store open the herb costs %d, want its own 60", p)
	}
	c.send(npctalk.OpSelect, npctalk.EncodeEntity(npc.UID))
	uid, got, err := testnpc.Decode(c.next(testnpc.OpNpcShopDef).Data)
	if err != nil || uid != npc.UID || got.Greeting != "Hello" || len(got.Lines) != 1 {
		t.Fatalf("definition %d %+v %v", uid, got, err)
	}
	if _, acts, err := testnpc.DecodeActions(c.next(testnpc.OpNpcActionDef).Data); err != nil || len(acts) != 2 || acts[0].Confirm != "Go?" {
		t.Fatalf("trips %+v %v", acts, err)
	}
	c.next(npctalk.OpSelectResult)
	c.send(npctalk.OpOpen, npctalk.EncodeOpen(npc.UID, 1))
	c.next(npctalk.OpOpenResult)
	if a, b := price(herb), price(blade); a != 5 || b != 1000 {
		t.Fatalf("the herb costs %d and the blade %d, want 5 and its own 1000", a, b)
	}
	if r := buy(herb, 10); !r.OK {
		t.Fatalf("buy: %+v", r)
	}
	purse(4950)
	if r := buy(blade, 1); !r.OK {
		t.Fatalf("buy: %+v", r)
	}
	purse(3950)
	if r := buy(herb, 791); r.OK || r.Reason != "insufficient gold" {
		t.Fatalf("791 herbs at 5 for 3950 gold: %+v", r)
	}
	purse(3950)
	c.send(npctalk.OpEnd, npctalk.EncodeEntity(npc.UID))
	c.next(npctalk.OpEndResult)
	open(other.UID)
	if p := price(herb); p != 60 {
		t.Fatalf("at another store the herb costs %d, want 60", p)
	}

	c.send(npctalk.OpEnd, npctalk.EncodeEntity(other.UID))
	c.next(npctalk.OpEndResult)

	act := func(id uint8) *TeleportResult {
		t.Helper()
		c.send(testnpc.OpNpcAction, testnpc.EncodeAction(npc.UID, id))
		r, err := DecodeTeleportResult(c.next(OpTeleportResult).Data)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := act(1); r.OK || r.Code != teleport.ErrLevelRange {
		t.Fatalf("a trip from level 10 on, at level 1: %+v", r)
	}
	if r := act(2); r.OK || r.Code != teleport.ErrNotEnoughMoney {
		t.Fatalf("a trip for 100,000 gold with 3,950: %+v", r)
	}
	purse(3950)
	ch, _ = chars.GetByID(ctx, e.CharacterID)
	if err := chars.SetLeveling(ctx, ch.ID, 10, 0, 0, ch.Str, ch.Int); err != nil {
		t.Fatal(err)
	}
	if r := act(1); !r.OK || r.Fee != 200 {
		t.Fatalf("the trip: %+v", r)
	}
	czr, err := DecodeChangeZoneResult(c.next(OpChangeZoneResult).Data)
	if err != nil {
		t.Fatal(err)
	}
	wantAt(t, czr, 96<<8|168, 300, 400)
	purse(3750)
	c.send(testnpc.OpNpcAction, testnpc.EncodeAction(npc.UID, 1))
	c.next(OpTimersReset)
	purse(3750)
}
