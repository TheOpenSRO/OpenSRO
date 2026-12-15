package session

// Round 921: the game's facts in the event feed, each from a real flow -- a
// GM's unique spawned and killed (by a party, alone, by /kill), a job kill,
// a Free PvP kill and a murder, an exchange, a stall sale, a reinforce to the
// threshold, and level-ups (one event per level-up message, several levels
// in one message included).

import (
	"bufio"
	"context"
	"encoding/binary"
	"strconv"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// events921 are the feed's events of kind after place (other tests share
// the feed).
func events921(place uint64, kind string) []events.Event {
	p, _ := events.Default.Read(place, "", 100000)
	var out []events.Event
	for _, e := range p.Events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestUniqueEvents921(t *testing.T) {
	w := newUniqueWorldGMs(t, "alice,bob,carol")
	ea, _ := w.hub.EntityByCharacterID(1)
	eb, _ := w.hub.EntityByCharacterID(2)
	if _, err := w.parties.Form(party.Member{Session: ea.Session, CharacterID: 1, Name: "Aria", Level: 99},
		party.Member{Session: eb.Session, CharacterID: 2, Name: "Bram", Level: 99}, party.FlagExpShare); err != nil {
		t.Fatalf("party: %v", err)
	}
	place := feedPlace908()
	id := w.uniqueOn(t)
	sp := events921(place, events.KindUniqueSpawned)
	if len(sp) != 1 || sp[0].Code != "gm" || sp[0].Monster == nil || sp[0].Monster.ID != id || sp[0].Monster.RefID != 1954 ||
		sp[0].Monster.Code != "MOB_TEST_UNIQUE" || sp[0].Zone == "" || sp[0].X == nil || sp[0].Z == nil {
		t.Fatalf("unique_spawned %+v", sp)
	}
	// The party's kill: Bram 1000, Aria the rest; Aria is named, the party
	// took it.
	w.b.gmAs("Bram", "/damage 1000 #"+strconv.FormatInt(id, 10), 0)
	w.a.gm("/damage 999999 #"+strconv.FormatInt(id, 10), 0)
	w.c.uniqueNotice()
	k := events921(place, events.KindUniqueKilled)
	if len(k) != 1 || k[0].Code != "kill" || k[0].Monster == nil || k[0].Monster.RefID != 1954 || k[0].Monster.Code != "MOB_TEST_UNIQUE" ||
		k[0].Killer == nil || *k[0].Killer != (events.Who{Character: "Aria", Account: "alice"}) ||
		strings.Join(k[0].Party, ",") != "Aria,Bram" || k[0].PartyKill == nil || !*k[0].PartyKill || k[0].Zone == "" {
		t.Fatalf("the party's unique_killed %+v", k)
	}
	// Cato alone.
	place = feedPlace908()
	id = w.uniqueOn(t)
	w.c.gmAs("Cato", "/damage 999999 #"+strconv.FormatInt(id, 10), 0)
	w.a.uniqueNotice()
	k = events921(place, events.KindUniqueKilled)
	if len(k) != 1 || k[0].Killer == nil || *k[0].Killer != (events.Who{Character: "Cato", Account: "carol"}) || k[0].Party != nil ||
		k[0].PartyKill == nil || *k[0].PartyKill {
		t.Fatalf("Cato's unique_killed %+v", k)
	}
	// /kill with nobody on the list: code gm, no killer.
	place = feedPlace908()
	id = w.uniqueOn(t)
	w.a.gm("/kill", id)
	w.b.uniqueNotice()
	k = events921(place, events.KindUniqueKilled)
	if len(k) != 1 || k[0].Code != "gm" || k[0].Killer != nil || k[0].PartyKill != nil || k[0].Monster.ID != id {
		t.Fatalf("/kill's unique_killed %+v", k)
	}
	// An ordinary monster: neither.
	place = feedPlace908()
	plain := w.monsters.SpawnSpecies("jangan", combat.Species{Name: "Mangyang", RefObjID: 1933}, 0, 0, 0, 20, 0, 0, 0)
	w.a.gm("/damage 999999 #"+strconv.FormatInt(plain.ID, 10), 0)
	if n := len(events921(place, events.KindUniqueKilled)) + len(events921(place, events.KindUniqueSpawned)); n != 0 {
		t.Fatalf("an ordinary monster made %d unique events", n)
	}
}

func TestLevelUpEvents921(t *testing.T) {
	// Levels 7, 8 and 9 take 10 exp each: Bram's share takes him from 7 to
	// 10 in one message, one event.
	tbl, err := leveldata.ParseCSV(strings.NewReader("level,exp,mastery_sp,exp_unit\n" +
		"7,10,1,200\n8,10,1,220\n9,10,1,260\n10,100000000,1,300\n"))
	if err != nil {
		t.Fatal(err)
	}
	prev := levelTable
	SetLevelTable(tbl)
	t.Cleanup(func() { SetLevelTable(prev) })
	w := newPartyWorld(t)
	w.form(t, "Aria", "Bram", party.FlagExpShare)
	w.move(t, "Aria", 10, 10)
	w.move(t, "Bram", 20, 10)
	place := feedPlace908()
	m := combat.Monster{ID: 4321, Zone: "jangan", Level: 10, MaxHP: 100, ExpToGive: 300, HasExpToGive: true}
	hits := []combat.Hit{{AttackerID: w.ids["Aria"], Damage: 100}}
	if _, err := distributeKill(context.Background(), combatDeps{chars: w.chars, hub: w.hub, parties: w.parties}, w.ids["Aria"], m, hits); err != nil {
		t.Fatal(err)
	}
	w.c["Bram"].next(OpLevelUp)
	after, _ := w.chars.GetByID(context.Background(), w.ids["Bram"])
	evs := events921(place, events.KindLevelUp)
	if len(evs) != 1 || evs[0].Character != "Bram" || evs[0].Account != "Bram" || evs[0].From != 7 || evs[0].To != after.Level ||
		after.Level < 9 {
		t.Fatalf("level_up %+v (Bram now %d)", evs, after.Level)
	}
}

func TestPvPKillEvents921(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("thief", "pw")
	accounts.Add("trader", "pw")
	chars := character.NewMemStore()
	a, _ := chars.Create(ctx, 1, "Robin")
	b, _ := chars.Create(ctx, 2, "Mercer")
	for _, id := range []int64{a.ID, b.ID} {
		if err := chars.SetLeveling(ctx, id, 50, 5000, 0, 60, 60); err != nil {
			t.Fatal(err)
		}
	}
	lt, err := leveldata.ParseCSV(strings.NewReader("level,exp\n49,100000,1,390,1,1,1,990\n50,100000,1,400,1000000,1000000,1000000,1000\n51,100000,1,410,1,1,1,1010\n"))
	if err != nil {
		t.Fatal(err)
	}
	old := levelTable
	SetLevelTable(lt)
	t.Cleanup(func() { SetLevelTable(old) })
	hub := world.NewHub()
	js := jobs.NewMemStore()
	SetJobDeps(JobDeps{Store: js, Chars: chars, Hub: hub})
	t.Cleanup(func() { jobRT.Store(nil) })
	_ = js.Save(ctx, jobs.Record{CharID: a.ID, Kind: jobs.KindThief, Level: 1})
	_ = js.Save(ctx, jobs.Record{CharID: b.ID, Kind: jobs.KindTrader, Level: 1, Exp: 10000})
	t.Cleanup(func() {
		for _, id := range []int64{a.ID, b.ID} {
			jobStates.Delete(id)
			jobRecs.Delete(id)
			pvpKeepUp.cancel(id)
			dropCape(id)
			pkLeft(id)
			battleStates.Delete(id)
			battleTold.Delete(id)
		}
		SetPlayerKilling(false)
	})
	inv := inventory.NewMemStore(nil)
	eq := equipment.NewMemStore(inv)
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub),
		CombatHandler(chars, eq, stubCombatItems{}, hub, combat.NewHub(), nil, inv, nil, nil, nil, nil))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(sctx)
	login := func(user, name string) *chatClient {
		conn := dialTestServer(t, srv.Addr)
		t.Cleanup(func() { conn.Close() })
		c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
		c.send(OpLogin, (&LoginRequest{Username: user, Password: "pw"}).Encode())
		c.next(OpLoginResult)
		c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: name}).Encode())
		c.next(OpEnterWorldResult)
		return c
	}
	ca := login("thief", "Robin")
	login("trader", "Mercer")
	ea, _ := hub.FindByName("Robin")
	eb, _ := hub.FindByName("Mercer")
	hub.Relocate(ea.Session, world.Position{X: 100, Z: 100}, world.MoveRelocate, 0)
	hub.Relocate(eb.Session, world.Position{X: 102, Z: 100}, world.MoveRelocate, 0)
	kill := func(what string) events.Event {
		t.Helper()
		// A death respawns the victim in town: back beside the killer.
		eb, _ := hub.FindByName("Mercer")
		hub.Relocate(eb.Session, world.Position{X: 102, Z: 100}, world.MoveRelocate, 0)
		_ = chars.ResetHP(ctx, b.ID)
		before, _ := chars.GetByID(ctx, b.ID)
		if _, _, err := chars.ApplyDamage(ctx, b.ID, before.HP-1); err != nil {
			t.Fatal(err)
		}
		place := feedPlace908()
		ca.send(OpAttack, (&AttackRequest{CharacterName: "Robin", TargetMonsterID: b.ID, TargetKind: PvPTargetCharacter}).Encode())
		r, err := DecodeAttackResult(ca.next(OpAttackResult).Data)
		if err != nil || r.Error != "" || !r.MonsterDied {
			t.Fatalf("%s: the blow %+v %v", what, r, err)
		}
		evs := events921(place, events.KindPvPKill)
		if len(evs) != 1 {
			t.Fatalf("%s: %d pvp_kill events %+v", what, len(evs), evs)
		}
		e := evs[0]
		if e.Killer == nil || *e.Killer != (events.Who{Character: "Robin", Account: "thief"}) || e.Victim == nil ||
			*e.Victim != (events.Who{Character: "Mercer", Account: "trader"}) || e.Zone == "" || e.X == nil {
			t.Fatalf("%s: %+v", what, e)
		}
		return e
	}
	// A thief kills a trader: a job kill.
	jobStates.Store(a.ID, jobs.StateThief)
	jobStates.Store(b.ID, jobs.StateTrader)
	if e := kill("job"); e.Code != PvPKillJob {
		t.Fatalf("job kill code %q", e.Code)
	}
	// Red cape on blue: Free PvP.
	jobStates.Store(a.ID, jobs.StateNone)
	jobStates.Store(b.ID, jobs.StateNone)
	capes.mu.Lock()
	capes.worn[a.ID], capes.worn[b.ID] = pvp.CapeRed, pvp.CapeBlue
	capes.mu.Unlock()
	if e := kill("free pvp"); e.Code != PvPKillFreePvP || e.Action != "" {
		t.Fatalf("cape kill %+v", e)
	}
	// No cape, no job, player killing on: a murder.
	dropCape(a.ID)
	dropCape(b.ID)
	SetPlayerKilling(true)
	if e := kill("murder"); e.Code != PvPKillMurder {
		t.Fatalf("murder %+v", e)
	}
}

func TestExchangeEvent921(t *testing.T) {
	// The deal's ledger key is the boot id and the trade hub's session id,
	// which every fixture starts at 1; a boot id of this test's own keeps
	// its row from answering another test's deal "already applied".
	boot := txn.BootID
	txn.BootID = boot + "-events921"
	t.Cleanup(func() { txn.BootID = boot })
	f := setupTradeTest(t)
	place := feedPlace908()
	startTrade(t, f)
	f.offer(t, "A", 0)
	f.send(t, "A", OpItemMove, binary.LittleEndian.AppendUint64([]byte{ItemMoveExchangeGold}, 100))
	f.next(t, "A", OpItemMoveResult)
	f.offer(t, "B", 0)
	f.send(t, "A", OpExchangeConfirm, nil)
	f.next(t, "A", OpExchangeConfirmResult)
	f.send(t, "B", OpExchangeConfirm, nil)
	f.next(t, "B", OpExchangeConfirmResult)
	f.send(t, "A", OpExchangeApprove, nil)
	f.next(t, "A", OpExchangeApproveResult)
	f.send(t, "B", OpExchangeApprove, nil)
	f.next(t, "B", OpExchangeDone)
	evs := events921(place, events.KindExchangeDone)
	if len(evs) != 1 || len(evs[0].Sides) != 2 || evs[0].Code != "exchange" {
		t.Fatalf("exchange_done %+v", evs)
	}
	sides := map[string]events.Side{}
	for _, s := range evs[0].Sides {
		sides[s.Character] = s
	}
	aria, bram := sides["Aria"], sides["Bram"]
	if aria.Account != "alice" || aria.Gold != 100 || len(aria.Items) != 1 || aria.Items[0] != (events.Item{ID: 100, Count: 1}) ||
		bram.Account != "bob" || bram.Gold != 0 || len(bram.Items) != 1 || bram.Items[0] != (events.Item{ID: 200, Count: 5}) {
		t.Fatalf("sides %+v", evs[0].Sides)
	}
	// A deal that did not happen is no event.
	place = feedPlace908()
	startTrade(t, f)
	f.send(t, "A", OpExchangeApprove, nil)
	f.next(t, "A", OpExchangeApproveResult)
	if n := len(events921(place, events.KindExchangeDone)); n != 0 {
		t.Fatalf("a refused approve made %d events", n)
	}
}

func TestStallSoldEvent921(t *testing.T) {
	f := setupStallTest(t)
	place := feedPlace908()
	f.openStall(t)
	f.listSword(t, 50)
	f.enter(t)
	f.setOpen(t, 1)
	f.send(t, "B", OpStallBuy, []byte{0})
	f.next(t, "B", OpStallBuyResult)
	evs := events921(place, events.KindStallSold)
	if len(evs) != 1 || evs[0].Code != "stall" || evs[0].Seller == nil || *evs[0].Seller != (events.Who{Character: "Aria", Account: "alice"}) ||
		evs[0].Buyer == nil || *evs[0].Buyer != (events.Who{Character: "Bram", Account: "bob"}) || evs[0].Item == nil ||
		*evs[0].Item != (events.Item{ID: 100, Count: 1}) || evs[0].Price == nil || *evs[0].Price != 50 {
		t.Fatalf("stall_sold %+v", evs)
	}
	// Bought again: the slot is empty, refused, no event.
	place = feedPlace908()
	f.send(t, "B", OpStallBuy, []byte{0})
	f.next(t, "B", OpStallBuyResult)
	if n := len(events921(place, events.KindStallSold)); n != 0 {
		t.Fatalf("a refused buy made %d events", n)
	}
}

func TestPlusReachedEvent921(t *testing.T) {
	f := newAlchemyFixture(t, nil)
	place := feedPlace908()
	// The default threshold (5): +1 is nothing.
	f.rng.vals = []int{0}
	if res := f.start(AlchemyOpReinforce, alcSword, alcElixir); !res.Success {
		t.Fatalf("+1: %+v", res)
	}
	if n := len(events921(place, events.KindPlusReached)); n != 0 {
		t.Fatalf("+1 under the threshold made %d events", n)
	}
	SetEventsPlusMin(2)
	t.Cleanup(func() { SetEventsPlusMin(DefaultEventsPlusMin) })
	f.rng.vals = []int{0}
	if res := f.start(AlchemyOpReinforce, alcSword, alcElixir); !res.Success {
		t.Fatalf("+2: %+v", res)
	}
	evs := events921(place, events.KindPlusReached)
	if len(evs) != 1 || evs[0].Character != "Aria" || evs[0].Account != "alice" || evs[0].Item == nil ||
		evs[0].Item.ID != alcSword || evs[0].Item.Plus != 2 || evs[0].Item.Count != 0 || evs[0].Item.AdvElixir == nil ||
		*evs[0].Item.AdvElixir != 0 {
		t.Fatalf("plus_reached %+v", evs)
	}
	// A failure is nothing.
	place = feedPlace908()
	f.rng.vals = []int{99}
	if res := f.start(AlchemyOpReinforce, alcSword, alcElixir); res.Success {
		t.Fatalf("the failure: %+v", res)
	}
	if n := len(events921(place, events.KindPlusReached)); n != 0 {
		t.Fatalf("a failure made %d events", n)
	}
}
