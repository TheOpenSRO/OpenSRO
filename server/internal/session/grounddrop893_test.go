package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 893: the drop's wire, as the client sends it and the server answers.
func TestDropWire893(t *testing.T) {
	if got := EncodeDropItemResult(24); !bytes.Equal(got, []byte{1, 7, 24}) {
		t.Errorf("item result % x", got)
	}
	if got := EncodeDropGoldResult(1); !bytes.Equal(got, []byte{1, 0x0a, 1, 0, 0, 0, 0, 0, 0, 0}) {
		t.Errorf("gold result % x", got)
	}
	if s, ok := DecodeDropItem([]byte{24}); !ok || s != 24 {
		t.Errorf("decode item = %d %v", s, ok)
	}
	if _, ok := DecodeDropItem(nil); ok {
		t.Error("a short item drop decoded")
	}
	if a, ok := DecodeDropGold([]byte{0x10, 0x27, 0, 0, 0, 0, 0, 0}); !ok || a != 10000 {
		t.Errorf("decode gold = %d %v", a, ok)
	}
	if _, ok := DecodeDropGold([]byte{1, 0, 0}); ok {
		t.Error("a short gold drop decoded")
	}
	for _, c := range []struct{ amount, want int64 }{{1, 1}, {999, 1}, {1000, 2}, {9999, 2}, {10000, 3}, {DropGoldMax, 3}} {
		if got := GoldPileItem(c.amount); got != c.want {
			t.Errorf("GoldPileItem(%d) = %d, want %d", c.amount, got, c.want)
		}
	}
}

// Round 893 end to end: a stack and gold put down, each refusal, and what
// the zone is told.
func TestDropFlow893(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if err := chars.AddGold(ctx, c.ID, 5000); err != nil {
		t.Fatal(err)
	}
	items := stubShopItems{
		100: {ID: 100, MaxStack: 50, CanDrop: true, CanTrade: true, CanPick: true, TypeID1: 3, TypeID2: 3, TypeID3: 1},
		101: {ID: 101, MaxStack: 10, CanDrop: false, CanTrade: true, CanPick: true, TypeID1: 3, TypeID2: 3, TypeID3: 3},
	}
	inv := inventory.NewMemStore(items)
	if err := inv.AddItem(ctx, c.ID, 100, 7); err != nil { // bag slot 0
		t.Fatal(err)
	}
	if err := inv.AddItem(ctx, c.ID, 101, 2); err != nil { // bag slot 1
		t.Fatal(err)
	}
	hub := world.NewHub()
	ground := grounditem.NewHub()
	deps := ItemOpDeps{Hub: hub, Inv: inv, Items: items, Chars: chars, Ground: ground}
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub), ItemOpHandler(deps))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	read := func() *proto.Packet {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return p
	}
	write := func(op uint16, data []byte) {
		t.Helper()
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	// drop sends a 0x7034 and returns what came before its 0xB034, and the
	// 0xB034's body.
	drop := func(body []byte) ([]*proto.Packet, []byte) {
		t.Helper()
		write(OpItemMove, body)
		var before []*proto.Packet
		for {
			p := read()
			if p.Opcode == OpItemMoveResult {
				return before, p.Data
			}
			before = append(before, p)
		}
	}
	write(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(read().Data); err != nil || !lr.OK {
		t.Fatalf("login: %+v %v", lr, err)
	}
	write(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	for {
		p := read()
		if p.Opcode == OpEnterWorldResult {
			if ewr, err := DecodeEnterWorldResult(p.Data); err != nil || !ewr.OK {
				t.Fatalf("enter world: %+v %v", ewr, err)
			}
			break
		}
	}
	fail := func(code uint16) []byte { return EncodeItemFail(code) }
	bagHas := func(slot int) (int64, int) {
		list, _ := inv.List(ctx, c.ID)
		for _, s := range list {
			if s.Index == slot {
				return s.ItemID, s.Quantity
			}
		}
		return 0, 0
	}
	gold := func() int64 { ch, _ := chars.GetByID(ctx, c.ID); return ch.Gold }

	// The refusals first: a worn slot, past the bag, an empty slot, an
	// item that cannot be dropped -- nothing leaves the bag.
	for _, k := range []struct {
		what string
		wire byte
		want uint16
	}{
		{"worn", 6, DropErrEquipped},
		{"past the bag", 13 + 200, DropErrBadSlot},
		{"empty", 13 + 5, ItemErrEmptySource},
		{"indisposable", 13 + 1, DropErrCannotDrop},
	} {
		if before, got := drop([]byte{ItemMoveDropItem, k.wire}); !bytes.Equal(got, fail(k.want)) || len(before) != 0 {
			t.Errorf("%s: % x after %d packets, want % x", k.what, got, len(before), fail(k.want))
		}
	}
	if id, n := bagHas(1); id != 101 || n != 2 {
		t.Fatalf("the indisposable stack left the bag: %d x%d", id, n)
	}

	// The whole stack of slot 0 goes down; the zone (the dropper too) is told.
	before, got := drop([]byte{ItemMoveDropItem, 13})
	if !bytes.Equal(got, []byte{1, 7, 13}) {
		t.Fatalf("drop: % x", got)
	}
	if len(before) != 1 || before[0].Opcode != OpGroundItemSpawned {
		t.Fatalf("drop: %d packets before the answer, want the spawn", len(before))
	}
	snap, err := DecodeGroundItemSpawned(before[0].Data)
	if err != nil || snap.ItemID != 100 || snap.Quantity != 7 || snap.Gold || snap.OwnerID != 0 {
		t.Fatalf("spawn: %+v %v", snap, err)
	}
	if id, n := bagHas(0); id != 0 || n != 0 {
		t.Fatalf("slot 0 still holds %d x%d", id, n)
	}
	it, ok := ground.Get(snap.ID)
	if !ok || it.Instance == nil || it.OwnerID != 0 || it.Bound {
		t.Fatalf("ground item: %+v %v", it, ok)
	}
	// Anyone may pick it at once (owner 0): someone else, standing on it.
	if _, code := ground.PickCheck(it.ID, c.ID+99, it.X, it.Y, it.Z, nil); code != 0 {
		t.Fatalf("another player's pick: %#x", code)
	}
	ground.Release(it.ID)
	me, _ := hub.FindByName("Aria")
	if d := math.Hypot(float64(it.X)-me.Pos.X, float64(it.Z)-me.Pos.Z); d < grounditem.ScatterMinRadius-0.01 || d > grounditem.ScatterMaxRadius+0.01 {
		t.Errorf("the stack lies %.2f from the dropper, want the 8..20 ring", d)
	}

	// Gold: the refusals, then 1,500 down as ITEM_ETC_GOLD_02.
	g0 := gold()
	for _, k := range []struct {
		what   string
		amount int64
		want   uint16
	}{
		{"zero", 0, ItemErrCountBelowOne},
		{"negative", -5, ItemErrCountBelowOne},
		{"past the cap", DropGoldMax + 1, DropErrRefused},
		{"more than carried", g0 + 1, ItemErrNotEnoughGold},
	} {
		body := binary.LittleEndian.AppendUint64([]byte{ItemMoveDropGold}, uint64(k.amount))
		if _, got := drop(body); !bytes.Equal(got, fail(k.want)) {
			t.Errorf("gold %s: % x, want % x", k.what, got, fail(k.want))
		}
	}
	if gold() != g0 {
		t.Fatalf("a refused gold drop spent gold: %d", gold())
	}
	before, got = drop(binary.LittleEndian.AppendUint64([]byte{ItemMoveDropGold}, 1500))
	if !bytes.Equal(got, EncodeDropGoldResult(1500)) {
		t.Fatalf("gold drop: % x", got)
	}
	if len(before) != 2 || before[0].Opcode != OpGroundItemSpawned || before[1].Opcode != charmsg.OpCharInfo {
		t.Fatalf("gold drop: %d packets before the answer, want the spawn and the purse", len(before))
	}
	gs, err := DecodeGroundItemSpawned(before[0].Data)
	if err != nil || !gs.Gold || gs.Quantity != 1500 || gs.ItemID != 2 || gs.OwnerID != 0 {
		t.Fatalf("gold spawn: %+v %v", gs, err)
	}
	if gold() != g0-1500 {
		t.Fatalf("gold after the drop: %d, want %d", gold(), g0-1500)
	}

	// A dead character drops nothing (StorageOperation's 2).
	e, _ := hub.FindByName("Aria")
	hub.SetLifeState(e.CharacterID, world.LifeAlive, world.LifeDead, time.Now())
	if _, got := drop(binary.LittleEndian.AppendUint64([]byte{ItemMoveDropGold}, 10)); !bytes.Equal(got, fail(DropErrRefused)) {
		t.Errorf("dead gold drop: % x", got)
	}
	if _, got := drop([]byte{ItemMoveDropItem, 14}); !bytes.Equal(got, fail(DropErrRefused)) {
		t.Errorf("dead item drop: % x", got)
	}
}

var _ = refdata.Item{}

// Round 893: a kill's drop carries its monster after the creator (OURS
// framing; READ: the 0x3015 trailer's source 5 and dropper id, CIItem::vslot_026
// c:0x9e1a30); any other drop carries none, so its payload is the round-805
// one byte for byte, and a reader of the fixed snapshot still reads both.
func TestKillDropNamesItsMonster893(t *testing.T) {
	now := time.Now()
	kill := snapshotOf(grounditem.Item{ID: 21, ItemID: grounditem.GoldItemID, Quantity: 40, Gold: true, X: 5, Z: 6}, now)
	kill.DropperID = 9001
	plain := snapshotOf(grounditem.Item{ID: 22, ItemID: 100, Quantity: 3}, now)
	got, err := DecodeGroundItemSpawned(kill.EncodeSpawned())
	if err != nil || got.DropperID != 9001 || got.ID != 21 || !got.Gold || got.Quantity != 40 || got.Creator != "" {
		t.Fatalf("a kill's drop: %+v %v", got, err)
	}
	if old, rest, err := decodeGroundItemSnapshot(kill.EncodeSpawned()); err != nil || old.ID != 21 || len(rest) != 2+8 {
		t.Fatalf("a fixed-snapshot reader: %+v rest %d %v", old, len(rest), err)
	}
	if got, err := DecodeGroundItemSpawned(plain.EncodeSpawned()); err != nil || got.DropperID != 0 {
		t.Fatalf("a player's drop: %+v %v", got, err)
	}
	if !bytes.Equal(plain.EncodeSpawned(), append(plain.Encode(), encodeStrings("")...)) {
		t.Error("a drop with no dropper changed its payload")
	}
	data := kill.EncodeSpawned()
	if _, err := DecodeGroundItemSpawned(data[:len(data)-3]); err == nil {
		t.Error("a truncated dropper decoded")
	}
}
