package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/openmarket"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
)

// Round 1046: the consignment market (openmarket.go, docs/protocol/
// open_market.md). Aria has a sword (100) in bag slot 0, Bram five of item 200.

type marketFixture struct {
	*stallFixture
	store openmarket.Store
	goods *inventory.SQLStore
	timed timedjob.Store
	now   atomic.Int64
	fail  atomic.Bool
}

// failingMarket fails SetStatus once armed: the last write of a sale.
type failingMarket struct {
	openmarket.Store
	on *atomic.Bool
}

func (s failingMarket) SetStatus(ctx context.Context, id int64, from, to byte, ends time.Time) error {
	if s.on.Load() {
		return errors.New("the database went away")
	}
	return s.Store.SetStatus(ctx, id, from, to, ends)
}

// marketTicketRow is a 28-day ticket: 30 places, four more days, a 1 % fee.
var marketTicketRow = &refdata.Item{ID: 900, TypeID1: 3, TypeID2: 3, TypeID3: 13, TypeID4: 19, Param1: 2419200,
	ReinforceRate1: 30, ReinforceRate2: 345600, ReinforceRate3: 1}

func setupMarketTest(t *testing.T) *marketFixture {
	t.Helper()
	ctx := context.Background()
	f := &marketFixture{timed: timedjob.NewMemStore(), store: openmarket.NewMemStore(), stallFixture: &stallFixture{}}
	f.now.Store(1_700_000_000)
	items := newNetTestItems()
	items.stubCombatItems[900] = marketTicketRow
	marketNow = func() time.Time { return time.Unix(f.now.Load(), 0) }
	f.tradeTestFixture = setupTradeTestWrapped(t, func(d tradeFixtureDeps) []gateway.Handler {
		goods, err := inventory.NewSQLStoreOwned(d.inv.DB(), exchangeItems(), openmarket.ItemTable, openmarket.ItemOwnerColumn)
		if err != nil {
			t.Fatal(err)
		}
		if err := goods.TruncateForTest(ctx); err != nil {
			t.Fatal(err)
		}
		goods.SetCapacity(1)
		f.goods = goods
		return []gateway.Handler{OpenMarketHandler(MarketDeps{Store: failingMarket{f.store, &f.fail}, Goods: goods, Chars: d.chars,
			Inv: d.inv, Items: items, Hub: d.hub, Trades: d.trades, Timed: f.timed}, nil), ActionHandler(d.hub)}
	}, nil)
	t.Cleanup(func() { marketRT.Store(nil); marketNow = time.Now })
	return f
}

func (f *marketFixture) id(who string) int64 {
	if who == "A" {
		return f.ariaID
	}
	return f.bramID
}

// open is the keeper's line, without its NPC.
func (f *marketFixture) open(t *testing.T, who string) *gateway.Session {
	t.Helper()
	e, ok := f.hub.EntityByCharacterID(f.id(who))
	if !ok {
		t.Fatalf("%s is not in the world", who)
	}
	if c := marketBegin(context.Background(), e.Session, f.hub, e); c != marketOK {
		t.Fatalf("begin: %#x", c)
	}
	return e.Session
}

func (f *marketFixture) ask(t *testing.T, who string, op uint16, body []byte) []byte {
	t.Helper()
	f.send(t, who, op, body)
	return f.next(t, who, op+0x4000)
}

func wantCode(t *testing.T, what string, got []byte, code uint16) {
	t.Helper()
	if want := []byte{2, byte(code), byte(code >> 8)}; !bytes.Equal(got, want) {
		t.Fatalf("%s: % x, want % x", what, got, want)
	}
}

func (f *marketFixture) gold(t *testing.T, who string) int64 {
	t.Helper()
	c, err := f.chars.GetByID(context.Background(), f.id(who))
	if err != nil {
		t.Fatal(err)
	}
	return c.Gold
}

func (f *marketFixture) setGold(t *testing.T, who string, n int64) {
	t.Helper()
	if err := f.chars.AddGold(context.Background(), f.id(who), n-f.gold(t, who)); err != nil {
		t.Fatal(err)
	}
}

func (f *marketFixture) bag(t *testing.T, who string) []inventory.Slot {
	t.Helper()
	l, err := f.inv.List(context.Background(), f.id(who))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

var swordOffer = MarketOffer{Slot: ItemWireBagOffset, Quantity: 1, RefID: 100, Group: 7, Price: 2_000_000}

// putUp has Aria offer her sword for 2,000,000: 20,000 deposit, 60,000 fee.
func (f *marketFixture) putUp(t *testing.T) []byte {
	t.Helper()
	f.setGold(t, "A", 25_000)
	f.open(t, "A")
	return f.ask(t, "A", OpMarketRegister, encodeMarketRegister([]MarketOffer{swordOffer}))
}

func (f *marketFixture) search(t *testing.T, who string, s MarketSearch) []byte {
	return f.ask(t, who, OpMarketSearch, s.Encode())
}

func TestMarketSale(t *testing.T) {
	f := setupMarketTest(t)
	ctx := context.Background()
	inst := inventory.Instance{Variance: 0x123, Durability: 40, OptLevel: 5, MagParams: []uint64{inventory.MagParam(9, 4)}}
	if err := f.inv.SetInstance(ctx, f.ariaID, 0, inst); err != nil {
		t.Fatal(err)
	}
	end := uint32(f.now.Load() + 259200)
	got := f.putUp(t)
	want := []byte{1, 1, ItemWireBagOffset, 0, 0, 0, 0, 0, 100, 0, 0, 0, 0x20, 0x4e, 0, 0, 0, 0, 0, 0, 0x60, 0xea, 0, 0, 0, 0, 0, 0}
	if want = binary.LittleEndian.AppendUint32(want, end); !bytes.Equal(got, want) {
		t.Fatalf("0xB508 % x\nwant    % x", got, want)
	}
	if g := f.gold(t, "A"); g != 5_000 {
		t.Fatalf("the deposit: %d left", g)
	}
	if b := f.bag(t, "A"); len(b) != 0 {
		t.Fatalf("the sword is still in the bag: %+v", b)
	}

	f.open(t, "B")
	if got := f.search(t, "B", MarketSearch{Mode: MarketSearchFirst, Group: 8}); !bytes.Equal(got, []byte{1, 0, 0}) {
		t.Fatalf("another group: % x", got)
	}
	// The sword is a 2nd-degree item: class 2 finds it, class 3 does not.
	if got := f.search(t, "B", MarketSearch{Mode: MarketSearchNew, Group: 7, Class: 3}); !bytes.Equal(got, []byte{1, 0, 0}) {
		t.Fatalf("another class: % x", got)
	}
	got = f.search(t, "B", MarketSearch{Mode: MarketSearchNew, Group: 7, Class: 2})
	want = append([]byte{1, 1, 1, 0, 0, 0, 0, 4, 0}, "Aria"...)
	want = append(want, 0, 100, 0, 0, 0, 1, 0, 0, 0, 0x80, 0x84, 0x1e, 0, 0, 0, 0, 0)
	if want = binary.LittleEndian.AppendUint32(want, end); !bytes.Equal(got, want) {
		t.Fatalf("0xB50C % x\nwant    % x", got, want)
	}
	wantCode(t, "a page past the end", f.search(t, "B", MarketSearch{Mode: MarketSearchPage, Page: 1, Group: 7}), MarketErrSearch)

	// The item's own record, before and after the sale.
	ask := marketU32(marketU32(stallAppendString([]byte{MarketDetailOfSearch}, "Aria"), 0), 100)
	det := f.ask(t, "B", OpMarketDetail, ask)
	head := append([]byte{1, 0, 4, 0}, "Aria\x00\x00\x00\x00"...)
	if !bytes.HasPrefix(det, head) {
		t.Fatalf("0xB506 % x", det)
	}
	record := det[len(head):]

	f.setGold(t, "B", 1_999_999)
	wantCode(t, "too little gold", f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Aria", 0, 100)), MarketErrBuyGold)
	f.setGold(t, "B", 2_000_001)
	wantCode(t, "another seller", f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Bram", 0, 100)), MarketErrNoEntry)
	wantCode(t, "another item", f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Aria", 0, 200)), MarketErrNoEntry)

	// A sale whose last write fails changes nothing.
	f.fail.Store(true)
	wantCode(t, "a failed write", f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Aria", 0, 100)), MarketErrFail)
	f.fail.Store(false)
	if g, b := f.gold(t, "B"), f.bag(t, "B"); g != 2_000_001 || len(b) != 1 {
		t.Fatalf("after the failed sale: gold %d, bag %+v", g, b)
	}

	got = f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Aria", 0, 100))
	if len(got) < 6 || !bytes.Equal(got[:5], []byte{1, 0, 0, 0, 0}) || !bytes.Equal(got[6:], record) {
		t.Fatalf("0xB50A % x, the record % x", got, record)
	}
	if g := f.gold(t, "B"); g != 1 {
		t.Fatalf("the price: %d left", g)
	}
	found := false
	for _, sl := range f.bag(t, "B") {
		if sl.ItemID == 100 {
			found = sl.Index == int(got[5])-ItemWireBagOffset && sl.Instance().Equal(inst)
		}
	}
	if !found {
		t.Fatalf("the sword with its plus and blues: %+v", f.bag(t, "B"))
	}
	sold := binary.LittleEndian.AppendUint32([]byte{1, 0, 0, 0, 0, 100, 0, 0, 0, 1}, uint32(f.now.Load()+0x24ea00))
	if got := f.next(t, "A", OpMarketNotice); !bytes.Equal(got, sold) {
		t.Fatalf("0x350D % x want % x", got, sold)
	}
	wantCode(t, "sold already", f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Aria", 0, 100)), MarketErrSold)

	// Settled: price + deposit - fee, once.
	wantCode(t, "taking back a sold one", f.ask(t, "A", OpMarketTakeBack, []byte{1, 0, 0, 0, 0}), MarketErrNotTakeable)
	if got := f.ask(t, "A", OpMarketSettle, []byte{1, 0, 0, 0, 0}); !bytes.Equal(got, []byte{1, 1, 0, 0, 0, 0}) {
		t.Fatalf("0xB50B % x", got)
	}
	if g := f.gold(t, "A"); g != 5_000+2_000_000+20_000-60_000 {
		t.Fatalf("the proceeds: %d", g)
	}
	wantCode(t, "settled twice", f.ask(t, "A", OpMarketSettle, []byte{1, 0, 0, 0, 0}), MarketErrNoReceipt)
}

func TestMarketRefusals(t *testing.T) {
	f := setupMarketTest(t)
	wantCode(t, "no open market", f.ask(t, "A", OpMarketRegister, encodeMarketRegister([]MarketOffer{swordOffer})), MarketErrNotOpen)
	f.open(t, "A")
	if !f.trades.Busy(f.ariaID) {
		t.Fatal("an open market is an INTERACTMODE")
	}
	f.setGold(t, "A", 19_999)
	with := func(change func(*MarketOffer)) []byte {
		o := swordOffer
		change(&o)
		return encodeMarketRegister([]MarketOffer{o})
	}
	for _, c := range []struct {
		what string
		body []byte
		code uint16
	}{
		{"a worn slot", with(func(o *MarketOffer) { o.Slot = 6 }), MarketErrWorn},
		{"an empty slot", with(func(o *MarketOffer) { o.Slot++ }), MarketErrNoEntry},
		{"another item", with(func(o *MarketOffer) { o.RefID = 200 }), MarketErrNoEntry},
		{"no price", with(func(o *MarketOffer) { o.Price = 0 }), MarketErrPrice},
		{"over the highest price", with(func(o *MarketOffer) { o.Price = 10_000_000_000 }), MarketErrPrice},
		{"a wrong count", with(func(o *MarketOffer) { o.Quantity = 2 }), MarketErrQuantity},
		{"the same slot twice", encodeMarketRegister([]MarketOffer{swordOffer, swordOffer}), MarketErrFail},
		{"nothing", []byte{0}, MarketErrFail},
		{"cut short", encodeMarketRegister([]MarketOffer{swordOffer})[:20], MarketErrFail},
		{"no gold for the deposit", encodeMarketRegister([]MarketOffer{swordOffer}), MarketErrGold},
	} {
		wantCode(t, c.what, f.ask(t, "A", OpMarketRegister, c.body), c.code)
	}
	if b := f.bag(t, "A"); len(b) != 1 || f.gold(t, "A") != 19_999 {
		t.Fatalf("a refusal moved something: %+v, %d", b, f.gold(t, "A"))
	}
	wantCode(t, "nothing expired", f.ask(t, "A", OpMarketTakeBack, []byte{0}), MarketErrNoneExpired)
	wantCode(t, "an unknown entry", f.ask(t, "A", OpMarketTakeBack, []byte{1, 9, 0, 0, 0}), MarketErrNoEntry)
	wantCode(t, "no group", f.search(t, "A", MarketSearch{Mode: MarketSearchFirst}), MarketErrSearch)

	// Ten places without a ticket.
	for i := 0; i < openmarket.FreePlaces; i++ {
		if _, err := f.store.Add(context.Background(), openmarket.Entry{AccountID: 1, Seller: "Aria", Ends: marketNow().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	f.setGold(t, "A", 50_000)
	wantCode(t, "no place left", f.ask(t, "A", OpMarketRegister, encodeMarketRegister([]MarketOffer{swordOffer})), MarketErrNoPlace)

	if got := f.ask(t, "A", OpMarketClose, nil); !bytes.Equal(got, []byte{1}) || f.trades.Busy(f.ariaID) {
		t.Fatalf("0xB507 % x, busy %v", got, f.trades.Busy(f.ariaID))
	}
	trade := []struct {
		id   int64
		code uint16
	}{{300, MarketErrCannotTrade}, {400, MarketErrItemKind}}
	for _, c := range trade {
		ref := exchangeItems()[c.id]
		o := MarketOffer{Slot: 13, Quantity: 1, RefID: uint32(c.id), Group: 7, Price: 5}
		if got := checkMarketOffer(o, &inventory.Slot{ItemID: c.id, Quantity: 1}, ref, false, marketNow()); got != c.code {
			t.Errorf("item %d: %#x want %#x", c.id, got, c.code)
		}
	}
	if got := checkMarketOffer(swordOffer, &inventory.Slot{ItemID: 100, Quantity: 1}, exchangeItems()[100], true, marketNow()); got != MarketErrPet {
		t.Errorf("a pet that is out: %#x", got)
	}
}

func TestMarketEnds(t *testing.T) {
	f := setupMarketTest(t)
	ctx := context.Background()
	f.putUp(t)
	f.open(t, "B")
	f.setGold(t, "B", 3_000_000)
	f.search(t, "B", MarketSearch{Mode: MarketSearchFirst, Group: 7})
	rt := marketRT.Load()
	rt.tick(ctx, marketNow())
	if l, _ := f.store.Entries(ctx, 1); len(l) != 1 || l[0].Status != openmarket.OnSale {
		t.Fatalf("before its end: %+v", l)
	}
	f.now.Add(259200)
	wantCode(t, "ended, not yet swept", f.ask(t, "B", OpMarketBuy, encodeMarketBuy("Aria", 0, 100)), MarketErrEnded)
	rt.tick(ctx, marketNow())
	keep := uint32(f.now.Load() + 0x24ea00)
	want := binary.LittleEndian.AppendUint32([]byte{1, 0, 0, 0, 0, 100, 0, 0, 0, 2}, keep)
	if got := f.next(t, "A", OpMarketNotice); !bytes.Equal(got, want) {
		t.Fatalf("expired: % x want % x", got, want)
	}
	mine := f.ask(t, "A", OpMarketMine, nil)
	if len(mine) != 2+41 || mine[1] != 1 || mine[6] != openmarket.Expired {
		t.Fatalf("0xB50E % x", mine)
	}
	// Taken back, the deposit kept by the market.
	got := f.ask(t, "A", OpMarketTakeBack, []byte{0})
	if len(got) < 7 || !bytes.Equal(got[:6], []byte{1, 1, 0, 0, 0, 0}) || int(got[6]) != ItemWireBagOffset {
		t.Fatalf("0xB509 % x", got)
	}
	if b := f.bag(t, "A"); len(b) != 1 || b[0].ItemID != 100 || f.gold(t, "A") != 5_000 {
		t.Fatalf("taken back: %+v gold %d", b, f.gold(t, "A"))
	}
	// Put up again and left for good: 28 days after its end it is deleted.
	f.setGold(t, "A", 20_000)
	f.ask(t, "A", OpMarketRegister, encodeMarketRegister([]MarketOffer{swordOffer}))
	l, _ := f.store.Entries(ctx, 1)
	f.now.Add(259200 + 0x24ea00)
	rt.tick(ctx, marketNow())
	rt.tick(ctx, marketNow())
	if left, _ := f.store.Entries(ctx, 1); len(left) != 0 {
		t.Fatalf("28 days later: %+v", left)
	}
	if g, _ := f.goods.List(ctx, l[0].ID); len(g) != 0 {
		t.Fatalf("its item is left behind: %+v", g)
	}
	f.next(t, "A", OpMarketNotice)
	if got := f.next(t, "A", OpMarketNotice); got[9] != openmarket.Gone {
		t.Fatalf("deleted: % x", got)
	}
}

func TestMarketTicket(t *testing.T) {
	f := setupMarketTest(t)
	ctx := context.Background()
	row := marketTicketRow
	if !isMarketTicket(row) {
		t.Fatal("3/3/13/19 is the ticket")
	}
	if err := f.inv.AddItem(ctx, f.ariaID, 200, 2); err != nil {
		t.Fatal(err)
	}
	sess := f.open(t, "A")
	fail := func(s string) error { t.Fatalf("refused: %s", s); return nil }
	if err := useMarketTicket(ctx, sess, fail, f.inv, f.ariaID, row, 1, 2); err != nil {
		t.Fatal(err)
	}
	want := binary.LittleEndian.AppendUint32([]byte{0x84, 3, 0, 0}, 2419200)
	if got := f.next(t, "A", OpMarketTicketBegin); !bytes.Equal(got, want) {
		t.Fatalf("0x3530 % x", got)
	}
	if b := f.bag(t, "A"); len(b) != 2 || b[1].Quantity != 1 {
		t.Fatalf("one ticket is used up: %+v", b)
	}
	// A second one is refused and kept.
	if err := useMarketTicket(ctx, sess, fail, f.inv, f.ariaID, row, 1, 1); err != nil {
		t.Fatal(err)
	}
	if b := f.bag(t, "A"); len(b) != 2 {
		t.Fatalf("the second ticket: %+v", b)
	}
	// Four more days on sale and a 1 % fee; the 11th place is free.
	for i := 0; i < openmarket.FreePlaces; i++ {
		_, _ = f.store.Add(ctx, openmarket.Entry{AccountID: 1, Seller: "Aria", Ends: marketNow().Add(9999 * time.Hour)})
	}
	f.setGold(t, "A", 25_000)
	if got := f.ask(t, "A", OpMarketRegister, encodeMarketRegister([]MarketOffer{swordOffer})); got[0] != 1 {
		t.Fatalf("with a ticket: % x", got)
	}
	l, _ := f.store.Entries(ctx, 1)
	e := l[len(l)-1]
	if e.SellFee != 20_000 || e.Ends.Unix() != f.now.Load()+259200+345600 {
		t.Fatalf("the ticket's terms: %+v", e)
	}
	// It is kept over a relog.
	marketLeft(f.ariaID)
	if ent, ok := f.hub.EntityByCharacterID(f.ariaID); ok {
		marketArrived(ctx, ent)
	}
	if got := f.next(t, "A", OpMarketTicketBegin); !bytes.Equal(got, want) {
		t.Fatalf("after the relog % x", got)
	}
	// Its end takes the four days back.
	rt := marketRT.Load()
	rt.ticketTick(ctx, marketNow().Add(2419200*time.Second))
	if got := f.next(t, "A", OpMarketTicketEnd); !bytes.Equal(got, []byte{0x84, 3, 0, 0}) {
		t.Fatalf("0x3532 % x", got)
	}
	l, _ = f.store.Entries(ctx, 1)
	if got := l[len(l)-1].Ends.Unix(); got != f.now.Load()+259200 {
		t.Fatalf("the end without the ticket: %d", got-f.now.Load())
	}
	if jobs, _ := f.timed.List(ctx, f.ariaID); len(jobs) != 0 {
		t.Fatalf("the job is left: %+v", jobs)
	}
}

// encodeMarketRegister is 0x7508.
func encodeMarketRegister(offers []MarketOffer) []byte {
	out := []byte{byte(len(offers))}
	for _, o := range offers {
		out = append(out, o.Slot)
		out = marketU32(out, int64(o.Quantity))
		out = marketU32(out, int64(o.RefID))
		out = marketU32(out, int64(o.Group))
		out = marketU64(out, int64(o.Price))
	}
	return out
}

// encodeMarketBuy is 0x750A.
func encodeMarketBuy(seller string, pid, ref uint32) []byte {
	return marketU32(marketU32(stallAppendString(nil, seller), int64(pid)), int64(ref))
}
