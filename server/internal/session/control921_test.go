package session

// Round 921: the session layer's half of the control API's grants over real
// connections: each message kind on its packet to one player, the silk push
// to an account in the world, and an item into a bag (the bag sent, the
// plus set, a full bag refused whole, a claim granted once, also after a
// lost commit acknowledgement).

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mall"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestControl921Messages(t *testing.T) {
	w := newUniqueWorld(t)
	ctx := context.Background()
	send := ControlMessage(w.hub)

	res, err := send(ctx, control.MessageRequest{Character: "Bram", Text: "Your reward is waiting.", As: control.AsSystem})
	if err != nil || res != (control.MessageResult{Character: "Bram", Account: "bob"}) {
		t.Fatalf("system: %+v %v", res, err)
	}
	u, err := DecodeChatUpdate(w.b.next(OpChatUpdate).Data)
	if err != nil || u.Type != ChatNotice || u.Message != "Your reward is waiting." || u.Sender != "" {
		t.Fatalf("Bram's line %+v %v", u, err)
	}
	// Nobody else hears it.
	w.c.none(OpChatUpdate)

	// By account, a whisper.
	res, err = send(ctx, control.MessageRequest{Account: "carol", Text: "psst", As: control.AsWhisper, From: "OpenSRO"})
	if err != nil || res.Character != "Cato" || res.Account != "carol" {
		t.Fatalf("whisper: %+v %v", res, err)
	}
	u, err = DecodeChatUpdate(w.c.next(OpChatUpdate).Data)
	if err != nil || u.Type != ChatWhisper || u.Sender != "OpenSRO" || u.Message != "psst" {
		t.Fatalf("Cato's whisper %+v %v", u, err)
	}

	// The banner: the big notice.
	if _, err := send(ctx, control.MessageRequest{Character: "aria", Text: "Double drops tonight", As: control.AsBanner}); err != nil {
		t.Fatal(err)
	}
	if p := w.a.next(OpBigNotice); !bytes.Equal(p.Data, EncodeBigNotice("Double drops tonight")) {
		t.Fatalf("Aria's 0x00D8 % x", p.Data)
	}

	for _, m := range []control.MessageRequest{{Character: "Nobody", Text: "x"}, {Account: "nobody", Text: "x"}} {
		if _, err := send(ctx, m); err == nil || !strings.Contains(err.Error(), "in the world") {
			t.Errorf("%+v: %v", m, err)
		}
	}

	// The silk push: 0x3154, then the balances, to the account in the world
	// only.
	online := NewOnlineAccounts()
	ea, _ := w.hub.EntityByCharacterID(1)
	online.Claim(1, ea.Session, nil)
	told := ControlSilkChanged(w.hub, online)
	ch := gm.SilkChange{Reason: 2, CashType: 0, Offset: 500, After: account.Silk{Own: 500}}
	if !told(1, ch) {
		t.Fatal("alice was not told")
	}
	if p := w.a.next(mall.OpSilkChange); !bytes.Equal(p.Data, mall.EncodeSilkChange(2, 0, 500)) {
		t.Fatalf("0x3154 % x", p.Data)
	}
	if told(2, ch) {
		t.Fatal("bob, not claimed online, was told")
	}
}

// itemWorld921 is one character, Aria (alice), in the world with an empty
// bag over a real item table.
type itemWorld921 struct {
	hub   *world.Hub
	inv   *inventory.MemStore
	items *refdata.MemStore
	a     *chatClient
	aria  int64
}

const (
	blade921  = 9001
	potion921 = 9002
)

func newItemWorld921(t *testing.T) *itemWorld921 {
	t.Helper()
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "pw")
	chars := character.NewMemStore()
	c, _ := chars.Create(ctx, 1, "Aria")
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: blade921, CodeName: "ITEM_TEST_BLADE", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, CanPick: true},
		{ID: potion921, CodeName: "ITEM_TEST_POTION", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, CanPick: true},
	}); err != nil {
		t.Fatal(err)
	}
	w := &itemWorld921{hub: world.NewHub(), inv: inventory.NewMemStore(items), items: items, aria: c.ID}
	addr, cleanup := startTestServer(t, gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, w.hub)))
	t.Cleanup(cleanup)
	conn := dialTestServer(t, addr)
	t.Cleanup(func() { conn.Close() })
	w.a = &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	w.a.send(OpLogin, (&LoginRequest{Username: "alice", Password: "pw"}).Encode())
	w.a.next(OpLoginResult)
	w.a.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	w.a.next(OpEnterWorldResult)
	return w
}

func (w *itemWorld921) held(t *testing.T, id int64) (n int, slots []inventory.Slot) {
	t.Helper()
	list, err := w.inv.List(context.Background(), w.aria)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.ItemID == id {
			n += s.Quantity
			slots = append(slots, s)
		}
	}
	return n, slots
}

func TestControl921GiveItem(t *testing.T) {
	w := newItemWorld921(t)
	ctx := context.Background()
	give := ControlGiveItem(w.hub, w.inv, w.items)

	res, err := give(ctx, control.ItemRequest{Character: "Aria", Item: "item_test_blade", Count: 1, Plus: 3})
	if err != nil || res.ItemID != blade921 || res.Code != "ITEM_TEST_BLADE" || res.Account != "alice" || len(res.Slots) != 1 {
		t.Fatalf("the blade: %+v %v", res, err)
	}
	if _, slots := w.held(t, blade921); len(slots) != 1 || slots[0].OptLevel != 3 || slots[0].Index != res.Slots[0] {
		t.Fatalf("the bag %+v", slots)
	}
	w.a.next(OpInventoryListResult)

	// By id, a stack, with a claim: its retry gives nothing.
	res, err = give(ctx, control.ItemRequest{Character: "Aria", Item: "9002", Count: 20, Claim: "control921:items:panel:t1"})
	if err != nil || res.Duplicate || res.Count != 20 {
		t.Fatalf("potions: %+v %v", res, err)
	}
	res, err = give(ctx, control.ItemRequest{Character: "Aria", Item: "9002", Count: 20, Claim: "control921:items:panel:t1"})
	if err != nil || !res.Duplicate || res.Slots != nil {
		t.Fatalf("the retry: %+v %v", res, err)
	}
	// The commit's acknowledgement lost: the ledger says it stands; the
	// retry gives nothing.
	restore := txn.SetAfterCommitHookForTest(func(context.Context) error { return errors.New("timeout after the commit") })
	res, err = give(ctx, control.ItemRequest{Character: "Aria", Item: "ITEM_TEST_POTION", Count: 5, Claim: "control921:items:panel:t2"})
	restore()
	if err != nil || res.Duplicate {
		t.Fatalf("the lost acknowledgement: %+v %v", res, err)
	}
	if res, err = give(ctx, control.ItemRequest{Character: "Aria", Item: "ITEM_TEST_POTION", Count: 5, Claim: "control921:items:panel:t2"}); err != nil || !res.Duplicate {
		t.Fatalf("its retry: %+v %v", res, err)
	}
	if n, _ := w.held(t, potion921); n != 25 {
		t.Fatalf("%d potions, want 25 (each claim once)", n)
	}

	// Refusals: the table, the stack, the plus, offline.
	for _, r := range []control.ItemRequest{
		{Character: "Aria", Item: "NOPE", Count: 1},
		{Character: "Aria", Item: "12345", Count: 1},
		{Character: "Aria", Item: "9002", Count: 51},
		{Character: "Aria", Item: "9002", Count: 1, Plus: 1},
		{Character: "Aria", Item: "9001", Count: 2},
		{Character: "Aria", Item: "9001", Count: 1, Plus: 251},
		{Character: "Nobody", Item: "9001", Count: 1},
	} {
		if _, err := give(ctx, r); err == nil {
			t.Errorf("%+v was given", r)
		}
	}

	// A full bag: refused whole, nothing given, nothing dropped.
	for i := 0; ; i++ {
		if err := w.inv.AddItem(ctx, w.aria, blade921, 1); errors.Is(err, inventory.ErrNoRoom) {
			break
		} else if err != nil || i > 500 {
			t.Fatalf("filling the bag: %v", err)
		}
	}
	before, _ := w.held(t, blade921)
	if _, err := give(ctx, control.ItemRequest{Character: "Aria", Item: "9001", Count: 1}); err == nil ||
		!strings.Contains(err.Error(), "nothing was given") {
		t.Fatalf("a full bag: %v", err)
	}
	if after, _ := w.held(t, blade921); after != before {
		t.Fatalf("blades %d -> %d", before, after)
	}
}
