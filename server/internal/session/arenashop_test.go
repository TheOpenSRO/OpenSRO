package session

import (
	"bufio"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mall"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/shop"
)

// coinItems is an item table that also finds an item by its code.
type coinItems map[int64]*refdata.Item

func (c coinItems) GetItem(_ context.Context, id int64) (*refdata.Item, error) {
	if it, ok := c[id]; ok {
		return it, nil
	}
	return nil, errors.New("no such item")
}
func (c coinItems) GetMaxStack(_ context.Context, id int64) (int, error) { return 100, nil }
func (c coinItems) ListAll(_ context.Context) ([]*refdata.Item, error)   { return nil, nil }
func (c coinItems) GetItemByCode(_ context.Context, code string) (*refdata.Item, error) {
	for _, it := range c {
		if it.CodeName == code {
			return it, nil
		}
	}
	return nil, errors.New("no such item")
}

// Round 1040: a ring of the arena's exchanger asks its gold and its coins.
func TestArenaCoinShop(t *testing.T) {
	const ring, coin = 71, 72
	ctx := context.Background()
	items := coinItems{ring: {ID: ring, CodeName: "ITEM_T_RING", Price: 100}, coin: {ID: coin, CodeName: ArenaCoinCode}}
	accounts := account.NewMemStore()
	acct, err := accounts.Register(ctx, "alice", "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	chars := character.NewMemStore()
	aria, err := chars.Create(ctx, acct.ID, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if err := chars.AddGold(ctx, aria.ID, 10_000); err != nil {
		t.Fatal(err)
	}
	inv := inventory.NewMemStore(items)
	SetGuildGoodsCatalogue(&mall.Catalogue{NPCCoin: map[int64]int64{ring: 30}})
	t.Cleanup(func() { SetGuildGoodsCatalogue(nil) })
	svc := &shop.Service{Gold: chars, Inv: inv, Items: items}
	addr, cleanup := startTestServer(t, gateway.Chain(LoginHandler(accounts), ShopHandler(chars, svc, nil, nil)))
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	send := func(op uint16, data []byte) *proto.Packet {
		t.Helper()
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatal(err)
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	send(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	buy := func() *ShopBuyResult {
		t.Helper()
		res, err := DecodeShopBuyResult(send(OpShopBuy, (&ShopBuyRequest{CharacterName: "Aria", ItemID: ring, Quantity: 1}).Encode()).Data)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	has := func(gold int64, coins, rings int) {
		t.Helper()
		got := map[int64]int{}
		slots, _ := inv.List(ctx, aria.ID)
		for _, s := range slots {
			got[s.ItemID] += s.Quantity
		}
		if c, _ := chars.GetByID(ctx, aria.ID); c.Gold != gold || got[coin] != coins || got[ring] != rings {
			t.Fatalf("%d gold, %d coins, %d rings; want %d, %d, %d", c.Gold, got[coin], got[ring], gold, coins, rings)
		}
	}
	price := shop.Price(items[ring])
	if err := inv.AddItem(ctx, aria.ID, coin, 40); err != nil {
		t.Fatal(err)
	}
	had := aria.Gold + 10_000
	if res := buy(); !res.OK {
		t.Fatalf("40 coins for a ring of 30: %+v", res)
	}
	has(had-price, 10, 1)
	if res := buy(); res.OK || res.Reason != CoinLackReason {
		t.Fatalf("10 coins for a ring of 30: %+v", res)
	}
	has(had-price, 10, 1)
}
