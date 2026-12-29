package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/specialty"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestSpecialtyCartLimitBuy1287(t *testing.T) {
	ctx := context.Background()
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: fxGood, CodeName: "ITEM_ETC_TRADE_CH_01", MaxStack: 5000, TypeID1: 3, TypeID2: 3, TypeID3: 8, TypeID4: 1,
			Price: 4000, SellPrice: 4000, CanSell: true, CanPick: true},
	}); err != nil {
		t.Fatal(err)
	}
	cols := make([]string, len(species.CSVColumns))
	for i, c := range species.CSVColumns {
		switch c {
		case "ID":
			cols[i] = "1906"
		case "CodeName":
			cols[i] = "COS_T_DONKEY"
		case "TypeID4":
			cols[i] = "2"
		case "Rarity", "InventorySize":
			cols[i] = "1"
		case "Level":
			cols[i] = "20"
		case "MaxHP":
			cols[i] = "3933"
		case "WalkSpeed":
			cols[i] = "19"
		case "RunSpeed":
			cols[i] = "36"
		case "Model", "OrgCodeName", "NameKey", "Name", "DescStrID":
			cols[i] = ""
		default:
			cols[i] = "0"
		}
	}
	table, err := species.Read(strings.NewReader(strings.Join(species.CSVColumns, ",") + "\n" + strings.Join(cols, ",") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	lt, err := leveldata.ParseCSV(strings.NewReader("level,exp\n30,100,1,1,15000000,15000000,15000000,1000\n"))
	if err != nil {
		t.Fatal(err)
	}
	old := levelTable
	SetLevelTable(lt)
	t.Cleanup(func() { SetLevelTable(old) })

	chars := character.NewMemStore()
	accounts := account.NewMemStore()
	if _, err := accounts.Register(ctx, "trader", "pw"); err != nil {
		t.Fatal(err)
	}
	acct, _ := accounts.Authenticate(ctx, "trader", "pw")
	c0, err := chars.Create(ctx, acct.ID, "Tess")
	if err != nil {
		t.Fatal(err)
	}
	cid := c0.ID
	if err := chars.SetLeveling(ctx, cid, 30, 0, 0, 20, 20); err != nil {
		t.Fatal(err)
	}
	_ = chars.AddGold(ctx, cid, 10000000)
	hub := world.NewHub()
	store := cos.NewMemStore()
	bags := inventory.NewMemStore(items)
	bags.SetCapacityFunc(func(ctx context.Context, id int64) int {
		r, err := store.Get(ctx, id)
		if err != nil {
			return 0
		}
		return r.InvSize
	})
	inv := inventory.NewMemStore(items)
	SetCOSDeps(store, bags, table, nil, inv, items, chars, hub, nil, nil)
	t.Cleanup(func() { SetCOSDeps(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil) })
	js := jobs.NewMemStore()
	SetJobDeps(JobDeps{Store: js, Chars: chars, Hub: hub})
	t.Cleanup(func() { jobRT.Store(nil) })
	_ = js.Save(ctx, jobs.Record{CharID: cid, Kind: jobs.KindTrader, Level: 1})
	jobStates.Store(cid, byte(jobs.KindTrader))
	t.Cleanup(func() { jobStates.Delete(cid); jobRecs.Delete(cid); forgetTradeScale(cid) })

	buyer := npcAt(7, 100, 0, npcspawn.FromNest)
	buyer.Code, buyer.RefID, buyer.Shop = "NPC_CH_SPECIAL", 2010, true
	buyer.Flags, buyer.Interact = npcspawn.FlagInteractions, []byte{1, 0x0c}
	installNPCsForTest(t, buyer)
	deps := SpecialtyDeps{
		Board:          specialty.NewBoard(nil, func(int64) int64 { return 4000 }),
		Shops:          specialty.Shops{"NPC_CH_SPECIAL": {{NPC: "NPC_CH_SPECIAL", Item: fxGood, Specialty: true}}},
		TradeCartLimit: true, Items: items, Chars: chars,
	}
	SetSpecialtyDeps(deps)
	t.Cleanup(func() { specialtyRT.Store(nil) })

	eq := equipment.NewMemStore(inventory.NewMemStore(nil))
	trades := trade.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub), NPCTalkHandler(hub, trades),
		ItemOpHandler(ItemOpDeps{Hub: hub, Inv: inv, Items: items, Chars: chars, Trades: trades}), TradeInfoHandler())
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	serveForTest(t, sctx, srv)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.send(OpLogin, (&LoginRequest{Username: "trader", Password: "pw"}).Encode())
	if lr, err := DecodeLoginResult(c.next(OpLoginResult).Data); err != nil || !lr.OK {
		t.Fatalf("login: %v %+v", err, lr)
	}
	c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Tess"}).Encode())
	if er, err := DecodeEnterWorldResult(c.next(OpEnterWorldResult).Data); err != nil || !er.OK {
		t.Fatalf("enter: %v %+v", err, er)
	}
	e, ok := hub.FindByName("Tess")
	if !ok {
		t.Fatal("not in the world")
	}
	if e.Zone != "jangan" {
		t.Skipf("the test NPC stands in the jangan frame; the world put Tess in %q", e.Zone)
	}
	hub.Relocate(e.Session, world.Position{X: 110, Z: 0}, world.MoveRelocate, 0)
	e, _ = hub.FindByName("Tess")
	row, _ := cosRowByCode("COS_T_DONKEY")
	rec := cos.Record{OwnerCharID: cid, RefCharID: row.ID, HP: row.MaxHP, Level: row.Level,
		State: cos.StateAlive | cos.StateSummoned}
	id, err := store.Create(ctx, rec)
	if err != nil {
		t.Fatal(err)
	}
	rec.ID = id
	o := spawnCOS(e, rec, row, 0, -1, cosSpawnTypeSummoned, time.Now())
	c.next(cos.OpCOSData)

	buy := func(count uint16) {
		b := []byte{ItemMoveBuyToCOS, 0, 0, 0, 0, 0, 0}
		b = binary.LittleEndian.AppendUint16(b, count)
		b = binary.LittleEndian.AppendUint32(b, buyer.UID)
		c.send(OpItemMove, b)
	}
	goldNow := func() int64 {
		ch, err := chars.GetByID(ctx, cid)
		if err != nil {
			t.Fatal(err)
		}
		return ch.Gold
	}
	// 435 x 4000 = 1,740,000: exactly the limit, taken whole.
	before := goldNow()
	buy(435)
	if got := c.next(OpItemMoveResult).Data; got[0] != 1 || binary.LittleEndian.Uint16(got[len(got)-2:]) != 435 {
		t.Fatalf("the exact-limit buy: % x", got)
	}
	if d := before - goldNow(); d != 1740000 {
		t.Errorf("the exact-limit gold %d, want 1740000", d)
	}
	// A second slot free, the value still at the limit: one more is
	// refused 0x1893, gold unchanged.
	rec.InvSize = 2
	cosWorld.mu.Lock()
	o.rec.InvSize = 2
	cosWorld.mu.Unlock()
	if err := store.Save(ctx, rec); err != nil {
		t.Fatal(err)
	}
	before = goldNow()
	buy(1)
	if got := c.next(OpItemMoveResult).Data; !bytes.Equal(got, EncodeItemFail(tradeErrCartLimit)) {
		t.Fatalf("over the limit: % x", got)
	}
	if goldNow() != before {
		t.Error("a refused buy took gold")
	}
	if err := bags.RemoveItem(ctx, id, 0, 435); err != nil {
		t.Fatal(err)
	}
	// 1000 x 4000 > the limit: cut to 435 (the reply's count and the gold).
	before = goldNow()
	buy(1000)
	if got := c.next(OpItemMoveResult).Data; got[0] != 1 || binary.LittleEndian.Uint16(got[len(got)-2:]) != 435 {
		t.Fatalf("the cut buy: % x", got)
	}
	if d := before - goldNow(); d != 1740000 {
		t.Errorf("the cut buy's gold %d, want 1740000", d)
	}
	// 100 aboard are worth 400,000: 335 more fit. A level lost since doesn't
	// count, the highest one does.
	if err := bags.RemoveItem(ctx, id, 0, 335); err != nil {
		t.Fatal(err)
	}
	hub.SetLevel(cid, 25)
	buy(336)
	if got := c.next(OpItemMoveResult).Data; got[0] != 1 || binary.LittleEndian.Uint16(got[len(got)-2:]) != 335 {
		t.Fatalf("the buy beside 100 aboard: % x", got)
	}
	if err := bags.RemoveItem(ctx, id, 1, 335); err != nil {
		t.Fatal(err)
	}
	// With the option off the same buy passes whole.
	if err := bags.RemoveItem(ctx, id, 0, 100); err != nil {
		t.Fatal(err)
	}
	deps.TradeCartLimit = false
	SetSpecialtyDeps(deps)
	before = goldNow()
	buy(1000)
	if got := c.next(OpItemMoveResult).Data; got[0] != 1 || binary.LittleEndian.Uint16(got[len(got)-2:]) != 1000 {
		t.Fatalf("the option-off buy: % x", got)
	}
	if d := before - goldNow(); d != 4000000 {
		t.Errorf("the option-off gold %d, want 4000000", d)
	}
}
