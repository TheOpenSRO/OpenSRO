package session

// The consignment market (round 1046, docs/protocol/open_market.md): items
// left with the market keeper (NPC_OPEN_MARKET_JUEL), sold while their owner
// is away and paid out later. s: is SR_GameServer.exe, READ unless marked.
//
//	C->S 0x7046 {npc, 0x23}  the keeper's line opens it: INTERACTMODE 9
//	C->S 0x7507 {}           close
//	C->S 0x7508 {u8 n, n x {u8 slot, u32 qty, u32 ref, u32 group, u64 price}}
//	S->C 0xB508 {1, u8 n, n x {u8 slot, u8 status, u32 pid, u32 ref, u64 deposit, u64 fee, u32 end}}
//	C->S 0x7509 {u8 mode, [u32 pid]}   take back: 1 one entry, 0 the expired ones
//	S->C 0xB509 {1, u8 n, n x {u32 pid, u8 slot, item}}
//	C->S 0x750A {str seller, u32 pid, u32 ref}   buy
//	S->C 0xB50A {1, u32 pid, u8 slot, item}
//	C->S 0x750B {u8 n, n x u32 pid}    settle
//	S->C 0xB50B {1, u8 n, n x u32 pid}
//	C->S 0x750C {u8 mode, u8 page, u32 group, u8 class, str name}
//	S->C 0xB50C {1, u8 n, u8 pages, n x {u32 pid, str seller, u8 status, u32 ref, u32 qty, u64 price, u32 end}}
//	C->S 0x750E {}           my entries, sent once after the world entry
//	S->C 0xB50E {1, u8 n, n x {u32 pid, u8 status, u32 ref, u32 qty, u64 price, u64 deposit, u64 fee, u32 end}}
//	C->S 0x7506 {u8 page, str seller, u32 pid, u32 ref}   an entry's item
//	S->C 0xB506 {1, u8 page, str seller, u32 pid, item}
//	S->C 0x350D {u8 n, n x {u32 pid, u32 ref, u8 status, u32 end}}   sold, expired, deleted
//	S->C 0x3530 / 0x3531 {u32 ref, u32 seconds}, 0x3532 {u32 ref}   the ticket
//
// A refusal is {2, u16 code}. OURS:
//
//   - An action is one database transaction; the original posts a query and
//     logs the requester out when it fails, here the request is refused 2.
//   - A registration of more items than the page has places is refused
//     0x7017; the original only asks for one free place (s:0x478c00).
//   - A ticket's end takes its extra time off the entries that ticket
//     lengthened. The original takes it off every entry on sale, and off the
//     ticket's sold ones (`||` at s:0x4787f0), shortening sales that never
//     had it.
//   - An entry of an owner who is away expires on time too; the original
//     does it at the next login, with the same end times.

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/avatar"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/openmarket"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	OpMarketDetail         uint16 = 0x7506
	OpMarketDetailResult   uint16 = 0xB506
	OpMarketClose          uint16 = 0x7507
	OpMarketCloseResult    uint16 = 0xB507
	OpMarketRegister       uint16 = 0x7508
	OpMarketRegisterResult uint16 = 0xB508
	OpMarketTakeBack       uint16 = 0x7509
	OpMarketTakeBackResult uint16 = 0xB509
	OpMarketBuy            uint16 = 0x750A
	OpMarketBuyResult      uint16 = 0xB50A
	OpMarketSettle         uint16 = 0x750B
	OpMarketSettleResult   uint16 = 0xB50B
	OpMarketSearch         uint16 = 0x750C
	OpMarketSearchResult   uint16 = 0xB50C
	OpMarketMine           uint16 = 0x750E
	OpMarketMineResult     uint16 = 0xB50E
	OpMarketNotice         uint16 = 0x350D
	OpMarketTicketBegin    uint16 = 0x3530
	OpMarketTicketTime     uint16 = 0x3531
	OpMarketTicketEnd      uint16 = 0x3532
)

// npcOpenMarket is the keeper's interaction id and interactMarket the
// INTERACTMODE it opens (s:0x51b580).
const (
	npcOpenMarket  byte = 0x23
	interactMarket byte = 9
)

// The codes (the client's category 34, c:0x7b8b40).
const (
	marketOK              uint16 = 1
	MarketErrFail         uint16 = 2
	MarketErrNoEntry      uint16 = 3
	MarketErrGold         uint16 = 0x7008
	MarketErrNotOpen      uint16 = 0x7009
	MarketErrItemKind     uint16 = 0x700a
	MarketErrWorn         uint16 = 0x700c
	MarketErrBuyGold      uint16 = 0x700d
	MarketErrBagFull      uint16 = 0x700e
	MarketErrSlot         uint16 = 0x700f
	MarketErrCannotTrade  uint16 = 0x7010
	MarketErrBanned       uint16 = 0x7016
	MarketErrNoPlace      uint16 = 0x7017
	MarketErrQuantity     uint16 = 0x7018
	MarketErrEnded        uint16 = 0x7019
	MarketErrSold         uint16 = 0x701a
	MarketErrSearch       uint16 = 0x701b
	MarketErrPrice        uint16 = 0x701c
	MarketErrNoReceipt    uint16 = 0x701e
	MarketErrNoneExpired  uint16 = 0x701f
	MarketErrNotTakeable  uint16 = 0x7020
	MarketErrPet          uint16 = 0x7022
	marketRegisterMax            = 10
	marketTicketPush             = 600 * time.Second
	marketSweep                  = 2 * time.Second
	marketSweepBatch             = 200
	marketTakeExpired     byte   = 0
	marketTakeOne         byte   = 1
	MarketSearchFirst     byte   = 1
	MarketSearchNew       byte   = 2
	MarketSearchPage      byte   = 3
	MarketDetailOfSearch  byte   = 0
	MarketDetailOfMine    byte   = 1
	marketTicketInUseCode        = goldTimeDurationJobInUse
)

// MarketDeps is what the market reads and writes. Goods is the entries' own
// container (openmarket.ItemTable), an entry's id its owner and slot 0 its
// place.
type MarketDeps struct {
	Store  openmarket.Store
	Goods  inventory.Store
	Chars  character.Store
	Inv    inventory.Store
	Items  ItemLookup
	Hub    *world.Hub
	Trades *trade.Hub
	Timed  timedjob.Store
}

// marketView is one session's open market: the last search's entries.
type marketView struct {
	character int64
	found     []int64
}

type marketRuntime struct {
	MarketDeps
	mu sync.Mutex
	// open is INTERACTMODE 9 by character, views by session.
	open  map[int64]uint64
	views map[uint64]*marketView
	// tickets is the running ticket of the characters in the world.
	tickets map[int64]*marketTicket
}

type marketTicket struct {
	refID    int64
	ends     time.Time
	places   int
	extra    int64
	feePct   int64
	lastPush time.Time
}

var marketRT atomic.Pointer[marketRuntime]

// marketNow is the market's clock (tests move it).
var marketNow = time.Now

// marketSeq numbers the actions for their ledger keys.
var marketSeq atomic.Uint64

// OpenMarketHandler serves 0x7506..0x750E and adds INTERACTMODE 9 to the
// modes the trade hub's gates read. It must be made after StallHandler, whose
// modes it keeps.
func OpenMarketHandler(d MarketDeps, stallMode func(characterID int64) byte) gateway.Handler {
	rt := &marketRuntime{MarketDeps: d, open: map[int64]uint64{}, views: map[uint64]*marketView{}, tickets: map[int64]*marketTicket{}}
	marketRT.Store(rt)
	if d.Trades != nil {
		d.Trades.SetModes(func(id int64) byte {
			if stallMode != nil {
				if m := stallMode(id); m != 0 {
					return m
				}
			}
			if rt.isOpen(id) {
				return interactMarket
			}
			return 0
		})
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		switch p.Opcode {
		case OpMarketClose:
			rt.close(sess)
		case OpMarketRegister:
			rt.register(ctx, sess, p.Data)
		case OpMarketTakeBack:
			rt.takeBack(ctx, sess, p.Data)
		case OpMarketBuy:
			rt.buy(ctx, sess, p.Data)
		case OpMarketSettle:
			rt.settle(ctx, sess, p.Data)
		case OpMarketSearch:
			rt.search(ctx, sess, p.Data)
		case OpMarketMine:
			rt.mine(ctx, sess)
		case OpMarketDetail:
			rt.detail(ctx, sess, p.Data)
		}
		return nil
	}
}

// StartOpenMarket runs the entries' ends and the tickets' (the original's
// per-player update s:0x47a2e0 and CTJ_OpenMarketTicketKeeper's tick).
func StartOpenMarket(ctx context.Context) {
	go func() {
		t := time.NewTicker(marketSweep)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if rt := marketRT.Load(); rt != nil {
					rt.tick(ctx, marketNow())
				}
			}
		}
	}()
}

// MarketDisconnectHandler closes a leaving player's market.
func MarketDisconnectHandler() func(sess *gateway.Session) {
	return func(sess *gateway.Session) {
		endOpenMarketSearch(sess)
	}
}

// endOpenMarketSearch ends an open market without telling the client, as the
// warp's cleanup does (s:0x4def7a -> 0x51b5d0: INTERACTMODE 9 back to 0, no
// 0xB507): the open state and the session's view go.
func endOpenMarketSearch(sess *gateway.Session) {
	if rt := marketRT.Load(); rt != nil && sess != nil {
		rt.forget(sess.ID())
	}
}

// endOpenMarketSearchForCharacter is the same by character id (a death).
func endOpenMarketSearchForCharacter(characterID int64) {
	if rt := marketRT.Load(); rt != nil {
		rt.forgetCharacter(characterID)
	}
}

func (rt *marketRuntime) forget(session uint64) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if v := rt.views[session]; v != nil {
		if rt.open[v.character] == session {
			delete(rt.open, v.character)
		}
		delete(rt.views, session)
	}
}

// forgetCharacter closes a character's market when the caller only has its
// id (a death, s:0x529d0a).
func (rt *marketRuntime) forgetCharacter(characterID int64) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if session, ok := rt.open[characterID]; ok {
		delete(rt.open, characterID)
		delete(rt.views, session)
	}
}

func (rt *marketRuntime) isOpen(characterID int64) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	_, ok := rt.open[characterID]
	return ok
}

// marketBegin is COpenMarket's begin (s:0x51b580): refused 0x7016 under a
// trade ban (0x3405 tells it), else the character stands up and stops, and
// INTERACTMODE is 9.
func marketBegin(ctx context.Context, sess *gateway.Session, hub *world.Hub, e world.Entity) uint16 {
	rt := marketRT.Load()
	if rt == nil {
		return MarketErrFail
	}
	if restricted(ctx, sess, RestrictTrade, restrictedMarket, e.Name) {
		return MarketErrBanned
	}
	now := time.Now()
	if motions.state(e.CharacterID, now) == MotionSit {
		if v, ok := motions.request(e.CharacterID, MotionSit, now); ok {
			broadcastMotion(hub, e, v)
		}
	}
	haltForState(hub, e.CharacterID)
	// The same slot 0x6a8 empties the action queue (s:0x51b5b8 -> 0x4aa340:
	// 0x4ad320(1)): a running trace ends with 0xB074 {2, 0}.
	cancelActions(e.CharacterID)
	rt.mu.Lock()
	rt.open[e.CharacterID] = sess.ID()
	rt.views[sess.ID()] = &marketView{character: e.CharacterID}
	rt.mu.Unlock()
	return marketOK
}

func (rt *marketRuntime) close(sess *gateway.Session) {
	rt.forget(sess.ID())
	sendStall(sess, OpMarketCloseResult, []byte{1})
}

// who is the requester with the market open; a refusal of op otherwise.
func (rt *marketRuntime) who(sess *gateway.Session, op uint16) (e world.Entity, account int64, ok bool) {
	e, ok = rt.Hub.For(sess).EntityBySession(sess.ID())
	if !ok {
		return e, 0, false
	}
	account, ok = AuthenticatedAccountID(sess)
	if !ok {
		return e, 0, false
	}
	if !rt.isOpen(e.CharacterID) {
		sendStall(sess, op, stallResult(MarketErrNotOpen))
		return e, 0, false
	}
	return e, account, true
}

var errMarketRefused = errors.New("openmarket: refused")

// act runs one market action as one transaction. fn answers the refusal's
// code, or marketOK.
func (rt *marketRuntime) act(ctx context.Context, what string, characterID int64, fn func(ctx context.Context) (uint16, error)) uint16 {
	code := MarketErrFail
	key := "openmarket:" + stallLedgerKey(marketSeq.Add(1))
	run := txn.For(rt.Chars, rt.Inv, rt.Goods, rt.Store)
	err := run.Run(ctx, func(ctx context.Context) error {
		code = MarketErrFail
		if err := txn.Claim(ctx, key); err != nil {
			return err
		}
		c, err := fn(ctx)
		if err != nil {
			return err
		}
		if c != marketOK {
			code = c
			return errMarketRefused
		}
		code = marketOK
		return nil
	})
	switch {
	case err == nil:
		return marketOK
	case errors.Is(err, errMarketRefused):
		return code
	}
	if done, lerr := run.Applied(context.WithoutCancel(ctx), key); lerr == nil && done {
		return marketOK
	}
	slog.Warn("open market: the action failed", "action", what, "character_id", characterID, "err", err)
	return MarketErrFail
}

// marketPlace puts an item into an exact slot of st.
func marketPlace(ctx context.Context, st inventory.Store, owner int64, slot int, itemID int64, qty int, inst inventory.Instance) error {
	p, ok := st.(inventory.Placer)
	if !ok {
		return errors.New("openmarket: the store places no items")
	}
	return p.PlaceItemInstance(ctx, owner, slot, itemID, qty, inst)
}

// goodsOf is an entry's item.
func (rt *marketRuntime) goodsOf(ctx context.Context, e openmarket.Entry) (trade.Item, bool) {
	slots, err := rt.Goods.List(ctx, e.ID)
	if err != nil || len(slots) == 0 {
		return trade.Item{}, false
	}
	sl := slots[0]
	return trade.Item{Slot: sl.Index, ItemID: sl.ItemID, Quantity: sl.Quantity, Inst: sl.Instance()}, true
}

// moveOut takes e's item into a bag slot and answers its record.
func (rt *marketRuntime) moveOut(ctx context.Context, e openmarket.Entry, characterID int64, slot int) ([]byte, error) {
	g, ok := rt.goodsOf(ctx, e)
	if !ok {
		return nil, openmarket.ErrGone
	}
	inst, err := inventory.Take(ctx, rt.Goods, e.ID, g.Slot, g.Quantity, g.ItemID, g.Inst)
	if err != nil {
		return nil, err
	}
	if err := marketPlace(ctx, rt.Inv, characterID, slot, g.ItemID, g.Quantity, inst); err != nil {
		return nil, err
	}
	return exchangeRecord(ctx, rt.Items, trade.Item{Slot: slot, ItemID: g.ItemID, Quantity: g.Quantity, Inst: inst}), nil
}

func marketU32(out []byte, v int64) []byte { return binary.LittleEndian.AppendUint32(out, uint32(v)) }
func marketU64(out []byte, v int64) []byte { return binary.LittleEndian.AppendUint64(out, uint64(v)) }

// --- register --------------------------------------------------------------------

// MarketOffer is one item of 0x7508. Slot is the wire's: 13 is the bag's
// first.
type MarketOffer struct {
	Slot     byte
	Quantity uint32
	RefID    uint32
	Group    uint32
	Price    uint64
}

const marketOfferSize = 21

func decodeMarketRegister(b []byte) ([]MarketOffer, bool) {
	if len(b) < 1 || b[0] == 0 || int(b[0]) > marketRegisterMax || len(b) < 1+int(b[0])*marketOfferSize {
		return nil, false
	}
	out := make([]MarketOffer, b[0])
	seen := map[byte]bool{}
	for i := range out {
		r := b[1+i*marketOfferSize:]
		out[i] = MarketOffer{Slot: r[0], Quantity: binary.LittleEndian.Uint32(r[1:]), RefID: binary.LittleEndian.Uint32(r[5:]),
			Group: binary.LittleEndian.Uint32(r[9:]), Price: binary.LittleEndian.Uint64(r[13:])}
		if seen[r[0]] {
			return nil, false
		}
		seen[r[0]] = true
	}
	return out, true
}

// marketItemClass is the entry's class (s:0x4775a0): a piece of equipment's
// degree, another item's own class byte.
func marketItemClass(ref *refdata.Item) byte {
	if ref == nil {
		return 0
	}
	return byte(itemDegree(ref))
}

// checkMarketOffer is CheckPutonItemList (s:0x47aa80) in its order.
func checkMarketOffer(o MarketOffer, sl *inventory.Slot, ref *refdata.Item, petOut bool, now time.Time) uint16 {
	switch {
	case o.Slot < ItemWireBagOffset:
		return MarketErrWorn
	case sl == nil || ref == nil || sl.ItemID != int64(o.RefID):
		return MarketErrNoEntry
	case ref.TypeID1 == equipment.TypeItem && ref.TypeID2 == equipment.TypeExpendable && ref.TypeID3 == 8:
		return MarketErrItemKind
	case petOut:
		return MarketErrPet
	case avatar.IsDevilSpirit(ref) && avatar.Awake(sl.Durability, now), !ref.CanTrade:
		return MarketErrCannotTrade
	case o.Group == 0:
		// Unsearchable: the client's table has no line for the item (OURS).
		return MarketErrItemKind
	case o.Price < 1 || o.Price > uint64(openmarket.MaxPrice):
		return MarketErrPrice
	case int64(o.Quantity) != int64(sl.Quantity):
		return MarketErrQuantity
	}
	return marketOK
}

func (rt *marketRuntime) register(ctx context.Context, sess *gateway.Session, data []byte) {
	me, account, ok := rt.who(sess, OpMarketRegisterResult)
	if !ok {
		return
	}
	fail := func(code uint16) { sendStall(sess, OpMarketRegisterResult, stallResult(code)) }
	offers, ok := decodeMarketRegister(data)
	if !ok {
		fail(MarketErrFail)
		return
	}
	now := marketNow()
	ticket, hasTicket := rt.ticketOf(me.CharacterID)
	var added []openmarket.Entry
	code := rt.act(ctx, "register", me.CharacterID, func(ctx context.Context) (uint16, error) {
		added = nil
		bag, err := rt.Inv.List(ctx, me.CharacterID)
		if err != nil {
			return 0, err
		}
		var total int64
		var entries []openmarket.Entry
		for _, o := range offers {
			var sl *inventory.Slot
			for i := range bag {
				if bag[i].Index == int(o.Slot)-ItemWireBagOffset {
					sl = &bag[i]
				}
			}
			var ref *refdata.Item
			if sl != nil {
				ref, _ = rt.Items.GetItem(ctx, sl.ItemID)
			}
			if c := checkMarketOffer(o, sl, ref, sl != nil && cosItemOut(ctx, me.CharacterID, sl.Index), now); c != marketOK {
				return c, nil
			}
			price := int64(o.Price)
			e := openmarket.Entry{AccountID: account, CharacterID: me.CharacterID, Seller: me.Name, Status: openmarket.OnSale,
				ItemID: sl.ItemID, Group: o.Group, Class: marketItemClass(ref), Quantity: sl.Quantity, Registered: now,
				Ends: now.Add(openmarket.SaleTime), Price: price, Deposit: openmarket.Deposit(price), SellFee: openmarket.SellFee(price, -1)}
			if hasTicket {
				e.Ticket, e.Extra = ticket.refID, ticket.extra
				e.Ends = e.Ends.Add(time.Duration(ticket.extra) * time.Second)
				e.SellFee = openmarket.SellFee(price, ticket.feePct)
			}
			total += e.Deposit
			entries = append(entries, e)
		}
		mine, err := rt.Store.Entries(ctx, account)
		if err != nil {
			return 0, err
		}
		places := openmarket.FreePlaces
		if hasTicket {
			places += ticket.places
		}
		if len(mine)+len(entries) > places {
			return MarketErrNoPlace, nil
		}
		if total > 0 {
			if err := rt.Chars.DeductGold(ctx, me.CharacterID, total); err != nil {
				if errors.Is(err, character.ErrInsufficientGold) {
					return MarketErrGold, nil
				}
				return 0, err
			}
		}
		for i, e := range entries {
			e, err := rt.Store.Add(ctx, e)
			if err != nil {
				return 0, err
			}
			var seen inventory.Instance
			for _, sl := range bag {
				if sl.Index == int(offers[i].Slot)-ItemWireBagOffset {
					seen = sl.Instance()
				}
			}
			inst, err := inventory.Take(ctx, rt.Inv, me.CharacterID, int(offers[i].Slot)-ItemWireBagOffset, e.Quantity, e.ItemID, seen)
			if err != nil {
				if offerGone(err) {
					return MarketErrNoEntry, nil
				}
				return 0, err
			}
			if err := marketPlace(ctx, rt.Goods, e.ID, 0, e.ItemID, e.Quantity, inst); err != nil {
				return 0, err
			}
			added = append(added, e)
		}
		return marketOK, nil
	})
	if code != marketOK {
		fail(code)
		return
	}
	tellGold(ctx, rt.Chars, rt.Hub, me.CharacterID, false)
	out := []byte{1, byte(len(added))}
	for i, e := range added {
		out = append(out, offers[i].Slot, e.Status)
		out = marketU32(out, int64(e.PersonalID))
		out = marketU32(out, e.ItemID)
		out = marketU64(out, e.Deposit)
		out = marketU64(out, e.SellFee)
		out = marketU32(out, e.Ends.Unix())
		slog.Info("open market: put up", "character_id", me.CharacterID, "entry", e.ID, "item", e.ItemID, "count", e.Quantity,
			"price", e.Price, "deposit", e.Deposit, "sell_fee", e.SellFee, "group", e.Group, "class", e.Class, "ends", e.Ends)
	}
	sendStall(sess, OpMarketRegisterResult, out)
}

// --- take back -------------------------------------------------------------------

func (rt *marketRuntime) takeBack(ctx context.Context, sess *gateway.Session, data []byte) {
	me, account, ok := rt.who(sess, OpMarketTakeBackResult)
	if !ok {
		return
	}
	fail := func(code uint16) { sendStall(sess, OpMarketTakeBackResult, stallResult(code)) }
	if len(data) < 1 || (data[0] == marketTakeOne && len(data) < 5) {
		fail(MarketErrFail)
		return
	}
	one := data[0] == marketTakeOne
	var out []byte
	var n int
	code := rt.act(ctx, "take back", me.CharacterID, func(ctx context.Context) (uint16, error) {
		out, n = nil, 0
		free := stallEmptySlots(ctx, rt.Inv, me.CharacterID)
		if len(free) == 0 && one {
			return MarketErrBagFull, nil
		}
		mine, err := rt.Store.Entries(ctx, account)
		if err != nil {
			return 0, err
		}
		found := false
		for _, m := range mine {
			if one && m.PersonalID != binary.LittleEndian.Uint32(data[1:]) {
				continue
			}
			if !one && m.Status != openmarket.Expired {
				continue
			}
			if n >= len(free) || n >= 255 {
				break
			}
			e, err := rt.Store.Lock(ctx, m.ID)
			if errors.Is(err, openmarket.ErrGone) {
				continue
			}
			if err != nil {
				return 0, err
			}
			found = true
			if e.Status != openmarket.OnSale && e.Status != openmarket.Expired {
				if one {
					return MarketErrNotTakeable, nil
				}
				continue
			}
			rec, err := rt.moveOut(ctx, e, me.CharacterID, free[n])
			if err != nil {
				return 0, err
			}
			if err := rt.Store.Delete(ctx, e.ID); err != nil {
				return 0, err
			}
			out = marketU32(out, int64(e.PersonalID))
			out = append(out, byte(free[n]+ItemWireBagOffset))
			out = append(out, rec...)
			n++
		}
		switch {
		case one && !found:
			return MarketErrNoEntry, nil
		case n == 0:
			return MarketErrNoneExpired, nil
		}
		return marketOK, nil
	})
	if code != marketOK {
		fail(code)
		return
	}
	slog.Info("open market: taken back", "character_id", me.CharacterID, "entries", n)
	sendStall(sess, OpMarketTakeBackResult, append([]byte{1, byte(n)}, out...))
}

// --- search ------------------------------------------------------------------------

// MarketSearch is 0x750C. The server reads Name and uses it for nothing
// (READ); so does this one.
type MarketSearch struct {
	Mode, Page byte
	Group      uint32
	Class      byte
	Name       string
}

// Encode is 0x750C's body.
func (s MarketSearch) Encode() []byte {
	out := marketU32([]byte{s.Mode, s.Page}, int64(s.Group))
	return stallAppendString(append(out, s.Class), s.Name)
}

func (rt *marketRuntime) search(ctx context.Context, sess *gateway.Session, data []byte) {
	me, _, ok := rt.who(sess, OpMarketSearchResult)
	if !ok {
		return
	}
	fail := func(code uint16) { sendStall(sess, OpMarketSearchResult, stallResult(code)) }
	if len(data) < 7 || data[0] < MarketSearchFirst || data[0] > MarketSearchPage {
		fail(MarketErrSearch)
		return
	}
	mode, page := data[0], int(data[1])
	group, class := binary.LittleEndian.Uint32(data[2:]), data[6]
	rt.mu.Lock()
	v := rt.views[sess.ID()]
	rt.mu.Unlock()
	if v == nil {
		fail(MarketErrNotOpen)
		return
	}
	if mode != MarketSearchPage && page == 0 {
		if group == 0 {
			fail(MarketErrSearch)
			return
		}
		l, err := rt.Store.Search(ctx, group, class, marketNow())
		if err != nil {
			slog.Warn("open market: searching", "character_id", me.CharacterID, "err", err)
			fail(MarketErrFail)
			return
		}
		ids := make([]int64, len(l))
		for i, e := range l {
			ids[i] = e.ID
		}
		rt.mu.Lock()
		v.found = ids
		rt.mu.Unlock()
	}
	rt.mu.Lock()
	found := v.found
	rt.mu.Unlock()
	pages := (len(found) + openmarket.PageSize - 1) / openmarket.PageSize
	if pages == 0 {
		sendStall(sess, OpMarketSearchResult, []byte{1, 0, 0})
		return
	}
	if page >= pages {
		fail(MarketErrSearch)
		return
	}
	ids := found[page*openmarket.PageSize:]
	if len(ids) > openmarket.PageSize {
		ids = ids[:openmarket.PageSize]
	}
	rows, err := rt.Store.Get(ctx, ids)
	if err != nil {
		fail(MarketErrFail)
		return
	}
	byID := map[int64]openmarket.Entry{}
	for _, e := range rows {
		byID[e.ID] = e
	}
	out := []byte{1, 0, byte(pages)}
	for _, id := range ids {
		e, ok := byID[id]
		if !ok || e.Status != openmarket.OnSale {
			continue
		}
		out[1]++
		out = marketU32(out, int64(e.PersonalID))
		out = append(stallAppendString(out, e.Seller), e.Status)
		out = marketU32(out, e.ItemID)
		out = marketU32(out, int64(e.Quantity))
		out = marketU64(out, e.Price)
		out = marketU32(out, e.Ends.Unix())
	}
	sendStall(sess, OpMarketSearchResult, out)
}

// foundEntry is the entry of the last search a request names.
func (rt *marketRuntime) foundEntry(ctx context.Context, sess *gateway.Session, seller string, pid uint32) (openmarket.Entry, bool) {
	rt.mu.Lock()
	var ids []int64
	if v := rt.views[sess.ID()]; v != nil {
		ids = v.found
	}
	rt.mu.Unlock()
	l, err := rt.Store.Get(ctx, ids)
	if err != nil {
		return openmarket.Entry{}, false
	}
	for _, e := range l {
		if e.PersonalID == pid && e.Seller == seller {
			return e, true
		}
	}
	return openmarket.Entry{}, false
}

// detail is 0x7506: an entry's item for its tooltip.
func (rt *marketRuntime) detail(ctx context.Context, sess *gateway.Session, data []byte) {
	_, account, ok := rt.who(sess, OpMarketDetailResult)
	if !ok {
		return
	}
	fail := func(code uint16) { sendStall(sess, OpMarketDetailResult, stallResult(code)) }
	if len(data) < 1 {
		fail(MarketErrFail)
		return
	}
	seller, rest, ok := stallReadString(data[1:])
	if !ok || len(rest) < 8 {
		fail(MarketErrFail)
		return
	}
	pid, ref := binary.LittleEndian.Uint32(rest), int64(binary.LittleEndian.Uint32(rest[4:]))
	var e openmarket.Entry
	found := false
	if data[0] == MarketDetailOfSearch {
		e, found = rt.foundEntry(ctx, sess, seller, pid)
	} else if mine, err := rt.Store.Entries(ctx, account); err == nil {
		for _, m := range mine {
			if m.PersonalID == pid {
				e, found = m, true
			}
		}
	}
	g, held := trade.Item{}, false
	if found && e.ItemID == ref {
		g, held = rt.goodsOf(ctx, e)
	}
	if !held {
		fail(MarketErrNoEntry)
		return
	}
	out := marketU32(stallAppendString([]byte{1, data[0]}, seller), int64(pid))
	sendStall(sess, OpMarketDetailResult, append(out, exchangeRecord(ctx, rt.Items, g)...))
}

// --- buy and settle ------------------------------------------------------------------

func (rt *marketRuntime) buy(ctx context.Context, sess *gateway.Session, data []byte) {
	me, _, ok := rt.who(sess, OpMarketBuyResult)
	if !ok {
		return
	}
	fail := func(code uint16) { sendStall(sess, OpMarketBuyResult, stallResult(code)) }
	seller, rest, ok := stallReadString(data)
	if !ok || len(rest) < 8 {
		fail(MarketErrFail)
		return
	}
	seen, ok := rt.foundEntry(ctx, sess, seller, binary.LittleEndian.Uint32(rest))
	if !ok || seen.ItemID != int64(binary.LittleEndian.Uint32(rest[4:])) {
		fail(MarketErrNoEntry)
		return
	}
	now := marketNow()
	var e openmarket.Entry
	var rec []byte
	var slot int
	var inst inventory.Instance
	code := rt.act(ctx, "buy", me.CharacterID, func(ctx context.Context) (uint16, error) {
		var err error
		if e, err = rt.Store.Lock(ctx, seen.ID); errors.Is(err, openmarket.ErrGone) {
			return MarketErrSold, nil
		} else if err != nil {
			return 0, err
		}
		if e.Status != openmarket.OnSale {
			return MarketErrSold, nil
		}
		if !e.Ends.After(now) {
			return MarketErrEnded, nil
		}
		c, err := rt.Chars.GetByID(ctx, me.CharacterID)
		if err != nil {
			return 0, err
		}
		if c.Gold < e.Price {
			return MarketErrBuyGold, nil
		}
		free := stallEmptySlots(ctx, rt.Inv, me.CharacterID)
		if len(free) == 0 {
			return MarketErrBagFull, nil
		}
		slot = free[0]
		if err := rt.Chars.DeductGold(ctx, me.CharacterID, e.Price); err != nil {
			if errors.Is(err, character.ErrInsufficientGold) {
				return MarketErrBuyGold, nil
			}
			return 0, err
		}
		if g, ok := rt.goodsOf(ctx, e); ok {
			inst = g.Inst
		}
		if rec, err = rt.moveOut(ctx, e, me.CharacterID, slot); err != nil {
			return 0, err
		}
		e.Status, e.Ends = openmarket.Sold, now.Add(openmarket.KeepTime)
		return marketOK, rt.Store.SetStatus(ctx, e.ID, openmarket.OnSale, e.Status, e.Ends)
	})
	if code != marketOK {
		fail(code)
		return
	}
	tellGold(ctx, rt.Chars, rt.Hub, me.CharacterID, false)
	out := append(marketU32([]byte{1}, int64(e.PersonalID)), byte(slot+ItemWireBagOffset))
	sendStall(sess, OpMarketBuyResult, append(out, rec...))
	rt.notice(e.AccountID, []openmarket.Entry{e})
	slog.Info("open market: sold", "entry", e.ID, "seller", e.CharacterID, "buyer", me.CharacterID, "item", e.ItemID,
		"count", e.Quantity, "price", e.Price, "sell_fee", e.SellFee)
	sellerWho, buyerWho := whoOfID(ctx, rt.Hub, rt.Chars, e.CharacterID), whoOfID(ctx, rt.Hub, rt.Chars, me.CharacterID)
	it, price := itemOf(ctx, rt.Items, e.ItemID, e.Quantity, inst), e.Price
	events.Publish(events.Event{Kind: events.KindStallSold, Code: "open_market", Seller: &sellerWho, Buyer: &buyerWho, Item: &it, Price: &price})
}

// settle is 0x750B: each sold entry pays price + deposit - fee and is gone.
func (rt *marketRuntime) settle(ctx context.Context, sess *gateway.Session, data []byte) {
	me, account, ok := rt.who(sess, OpMarketSettleResult)
	if !ok {
		return
	}
	fail := func(code uint16) { sendStall(sess, OpMarketSettleResult, stallResult(code)) }
	if len(data) < 1 || data[0] == 0 || len(data) < 1+4*int(data[0]) {
		fail(MarketErrFail)
		return
	}
	n := int(data[0])
	want := map[uint32]bool{}
	for i := 0; i < n; i++ {
		want[binary.LittleEndian.Uint32(data[1+4*i:])] = true
	}
	if len(want) != n {
		fail(MarketErrFail)
		return
	}
	var paid int64
	code := rt.act(ctx, "settle", me.CharacterID, func(ctx context.Context) (uint16, error) {
		paid = 0
		mine, err := rt.Store.Entries(ctx, account)
		if err != nil {
			return 0, err
		}
		sort.Slice(mine, func(a, b int) bool { return mine[a].ID < mine[b].ID })
		got := 0
		for _, m := range mine {
			if !want[m.PersonalID] {
				continue
			}
			e, err := rt.Store.Lock(ctx, m.ID)
			if errors.Is(err, openmarket.ErrGone) {
				return MarketErrNoReceipt, nil
			} else if err != nil {
				return 0, err
			}
			if e.Status != openmarket.Sold {
				return MarketErrFail, nil
			}
			if err := rt.Store.Delete(ctx, e.ID); err != nil {
				return 0, err
			}
			paid += e.Proceeds()
			got++
		}
		if got != n {
			return MarketErrNoReceipt, nil
		}
		c, err := rt.Chars.GetByID(ctx, me.CharacterID)
		if err != nil {
			return 0, err
		}
		if c.Gold > math.MaxInt64-paid {
			return MarketErrFail, nil
		}
		return marketOK, rt.Chars.AddGold(ctx, me.CharacterID, paid)
	})
	if code != marketOK {
		fail(code)
		return
	}
	slog.Info("open market: settled", "character_id", me.CharacterID, "entries", n, "gold", paid)
	tellGold(ctx, rt.Chars, rt.Hub, me.CharacterID, false)
	sendStall(sess, OpMarketSettleResult, append([]byte{1}, data[:1+4*n]...))
}

// --- my entries, the ends, the notices ------------------------------------------------

// mine is 0x750E. It needs no open market: the client asks once it is in the
// world.
func (rt *marketRuntime) mine(ctx context.Context, sess *gateway.Session) {
	account, ok := AuthenticatedAccountID(sess)
	if !ok {
		return
	}
	l, err := rt.Store.Entries(ctx, account)
	if err != nil {
		slog.Warn("open market: reading an account's entries", "err", err)
		return
	}
	if len(l) > 255 {
		l = l[:255]
	}
	out := []byte{1, byte(len(l))}
	for _, e := range l {
		out = append(marketU32(out, int64(e.PersonalID)), e.Status)
		out = marketU32(out, e.ItemID)
		out = marketU32(out, int64(e.Quantity))
		out = marketU64(out, e.Price)
		out = marketU64(out, e.Deposit)
		out = marketU64(out, e.SellFee)
		out = marketU32(out, e.Ends.Unix())
	}
	sendStall(sess, OpMarketMineResult, out)
}

// notice tells an account's players in the world their entries' new states
// (0x350D).
func (rt *marketRuntime) notice(account int64, entries []openmarket.Entry) {
	if len(entries) == 0 {
		return
	}
	chars, err := rt.Chars.ListByAccount(context.Background(), account)
	if err != nil {
		return
	}
	var to []*gateway.Session
	for _, c := range chars {
		if e, ok := reachOf(rt.Hub, c.ID); ok && e.Session != nil {
			to = append(to, e.Session)
		}
	}
	for len(entries) > 0 && len(to) > 0 {
		n := min(len(entries), 255)
		out := []byte{byte(n)}
		for _, e := range entries[:n] {
			out = marketU32(marketU32(out, int64(e.PersonalID)), e.ItemID)
			out = marketU32(append(out, e.Status), e.Ends.Unix())
		}
		for _, s := range to {
			sendStall(s, OpMarketNotice, out)
		}
		entries = entries[n:]
	}
}

// expire moves one ended entry on (s:0x4789d0): on sale -> expired for 28
// days counted from its end, sold or expired -> gone with its item.
func (rt *marketRuntime) expire(ctx context.Context, id int64, now time.Time) (openmarket.Entry, bool) {
	var e openmarket.Entry
	code := rt.act(ctx, "expire", 0, func(ctx context.Context) (uint16, error) {
		var err error
		if e, err = rt.Store.Lock(ctx, id); errors.Is(err, openmarket.ErrGone) {
			return MarketErrNoEntry, nil
		} else if err != nil {
			return 0, err
		}
		if e.Ends.After(now) {
			return MarketErrNoEntry, nil
		}
		if e.Status == openmarket.OnSale {
			e.Status, e.Ends = openmarket.Expired, e.Ends.Add(openmarket.KeepTime)
			return marketOK, rt.Store.SetStatus(ctx, id, openmarket.OnSale, e.Status, e.Ends)
		}
		if g, ok := rt.goodsOf(ctx, e); ok {
			if err := rt.Goods.RemoveItem(ctx, id, g.Slot, g.Quantity); err != nil {
				return 0, err
			}
		}
		e.Status = openmarket.Gone
		return marketOK, rt.Store.Delete(ctx, id)
	})
	return e, code == marketOK
}

// tick runs the ended entries and tickets.
func (rt *marketRuntime) tick(ctx context.Context, now time.Time) {
	rt.ticketTick(ctx, now)
	due, err := rt.Store.Due(ctx, now, marketSweepBatch)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("open market: reading the ended entries", "err", err)
		}
		return
	}
	told := map[int64][]openmarket.Entry{}
	for _, d := range due {
		if e, ok := rt.expire(ctx, d.ID, now); ok {
			told[e.AccountID] = append(told[e.AccountID], e)
			slog.Info("open market: ended", "entry", e.ID, "seller", e.CharacterID, "item", e.ItemID, "status", e.Status)
		}
	}
	for account, l := range told {
		rt.notice(account, l)
	}
}

// --- the ticket -------------------------------------------------------------------------

// isMarketTicket reports a consignment ticket, 3/3/13/19.
func isMarketTicket(it *refdata.Item) bool {
	return it != nil && it.TypeID1 == equipment.TypeItem && it.TypeID2 == equipment.TypeExpendable &&
		it.TypeID3 == 13 && it.TypeID4 == 19
}

// newMarketTicket reads a ticket's row: Param1 its seconds, Param2 the places
// it adds, Param3 the seconds it adds to a sale, Param4 its sale fee in
// percent (refdata/item.go's columns, as goldtime.go's).
func newMarketTicket(it *refdata.Item, ends time.Time) *marketTicket {
	return &marketTicket{refID: it.ID, ends: ends, places: int(it.ReinforceRate1), extra: int64(it.ReinforceRate2),
		feePct: int64(it.ReinforceRate3)}
}

func (rt *marketRuntime) ticketOf(characterID int64) (marketTicket, bool) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if t := rt.tickets[characterID]; t != nil {
		return *t, true
	}
	return marketTicket{}, false
}

func sendMarketTicket(sess *gateway.Session, op uint16, t marketTicket, now time.Time) {
	if sess == nil {
		return
	}
	out := marketU32(nil, t.refID)
	if op != OpMarketTicketEnd {
		left := int64(t.ends.Sub(now) / time.Second)
		out = marketU32(out, max(left, 0))
	}
	sendStall(sess, op, out)
}

// useMarketTicket is a ticket's use: one at a time, as every timed job.
func useMarketTicket(ctx context.Context, sess *gateway.Session, fail func(string) error, inv inventory.Store,
	characterID int64, it *refdata.Item, held, have int) error {
	rt := marketRT.Load()
	if rt == nil || rt.Timed == nil {
		return fail("that cannot be used")
	}
	if _, ok := rt.ticketOf(characterID); ok {
		return sendUseResult(sess, &UseItemResult{Error: compositeOverlapRefusal, Code: marketTicketInUseCode, Remaining: int32(have)})
	}
	if err := inv.RemoveItem(ctx, characterID, held, 1); err != nil {
		return fail("using failed")
	}
	now := marketNow()
	t := newMarketTicket(it, now.Add(time.Duration(it.Param1)*time.Second))
	t.lastPush = now
	if err := rt.Timed.Put(ctx, timedjob.Job{CharID: characterID, Type: timedjob.TypeMarketTicket, Ref: it.ID, Key: it.ID,
		Start: now, End: t.ends}); err != nil {
		slog.Warn("open market: saving a ticket", "character_id", characterID, "err", err)
	}
	rt.mu.Lock()
	rt.tickets[characterID] = t
	rt.mu.Unlock()
	sendMarketTicket(sess, OpMarketTicketBegin, *t, now)
	slog.Info("open market: ticket started", "character_id", characterID, "item", it.ID, "places", t.places,
		"extra_s", t.extra, "fee_pct", t.feePct, "ends", t.ends)
	return sendUseResult(sess, &UseItemResult{Remaining: int32(have - 1), ItemID: uint32(it.ID)})
}

// marketArrived loads the arriving character's ticket and tells its client;
// one that ended meanwhile ends at the next tick.
func marketArrived(ctx context.Context, arrived world.Entity) {
	rt := marketRT.Load()
	if rt == nil || rt.Timed == nil {
		return
	}
	now := marketNow()
	t, ok := rt.ticketOf(arrived.CharacterID)
	if !ok {
		jobs, err := rt.Timed.List(ctx, arrived.CharacterID)
		if err != nil {
			return
		}
		for _, j := range jobs {
			if j.Type != timedjob.TypeMarketTicket {
				continue
			}
			it, err := rt.Items.GetItem(ctx, j.Ref)
			if err != nil || !isMarketTicket(it) {
				continue
			}
			n := newMarketTicket(it, j.End)
			n.lastPush = now
			rt.mu.Lock()
			rt.tickets[arrived.CharacterID] = n
			rt.mu.Unlock()
			t, ok = *n, true
			break
		}
	}
	if ok && t.ends.After(now) {
		sendMarketTicket(arrived.Session, OpMarketTicketBegin, t, now)
	}
}

// marketLeft drops a leaving character's ticket; its row stays.
func marketLeft(characterID int64) {
	if rt := marketRT.Load(); rt != nil {
		rt.mu.Lock()
		delete(rt.tickets, characterID)
		rt.mu.Unlock()
	}
}

// ticketTick ends the tickets whose time is up (s:0x6555f0, 0x655670) and
// tells the others their time every ten minutes (0x3531).
func (rt *marketRuntime) ticketTick(ctx context.Context, now time.Time) {
	type out struct {
		id  int64
		t   marketTicket
		end bool
	}
	var outs []out
	rt.mu.Lock()
	for id, t := range rt.tickets {
		switch {
		case !t.ends.After(now):
			delete(rt.tickets, id)
			outs = append(outs, out{id, *t, true})
		case now.Sub(t.lastPush) >= marketTicketPush:
			t.lastPush = now
			outs = append(outs, out{id, *t, false})
		}
	}
	rt.mu.Unlock()
	for _, o := range outs {
		e, ok := reachOf(rt.Hub, o.id)
		if !o.end {
			if ok {
				sendMarketTicket(e.Session, OpMarketTicketTime, o.t, now)
			}
			continue
		}
		if err := rt.Timed.Delete(ctx, o.id, timedjob.TypeMarketTicket, "", o.t.refID); err != nil {
			slog.Warn("open market: ending a ticket", "character_id", o.id, "err", err)
		}
		if ok {
			sendMarketTicket(e.Session, OpMarketTicketEnd, o.t, now)
			if e.Session != nil {
				rt.shorten(ctx, e.Session, o.id, o.t)
			}
		}
		slog.Info("open market: ticket ended", "character_id", o.id, "item", o.t.refID)
	}
}

// shorten takes an ended ticket's extra time off the entries it lengthened.
func (rt *marketRuntime) shorten(ctx context.Context, sess *gateway.Session, characterID int64, t marketTicket) {
	account, ok := AuthenticatedAccountID(sess)
	if !ok || t.extra <= 0 {
		return
	}
	mine, err := rt.Store.Entries(ctx, account)
	if err != nil {
		return
	}
	var told []openmarket.Entry
	for _, e := range mine {
		if e.Status != openmarket.OnSale || e.Ticket != t.refID || e.CharacterID != characterID {
			continue
		}
		e.Ends = e.Ends.Add(-time.Duration(e.Extra) * time.Second)
		if rt.Store.SetStatus(ctx, e.ID, openmarket.OnSale, openmarket.OnSale, e.Ends) == nil {
			told = append(told, e)
		}
	}
	rt.notice(account, told)
}
