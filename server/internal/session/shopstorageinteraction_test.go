package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/shop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/storage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

type interactionShopRig struct {
	ctx        context.Context
	hub        *world.Hub
	sess       *gateway.Session
	sink       *honorSink
	chars      character.Store
	charID     int64
	shopNPC    npcspawn.NPC
	storageNPC npcspawn.NPC
	shopSvc    *shop.Service
	bag        *inventory.MemStore
	warehouse  *inventory.MemStore
	itemDeps   ItemOpDeps
	trades     *trade.Hub
}

func newInteractionShopRig(t *testing.T) *interactionShopRig {
	t.Helper()
	ctx := context.Background()
	hub := world.NewHub()
	shopNPC := npcAt(5, 100, 0, npcspawn.FromNest)
	shopNPC.Code = "NPC_CH_POTION"
	shopNPC.Flags, shopNPC.Interact = npcspawn.FlagInteractions, []byte{1}
	storageNPC := npcAt(6, 120, 0, npcspawn.FromNest)
	storageNPC.Code = "NPC_WC_WAREHOUSE_M"
	storageNPC.Flags, storageNPC.Interact = npcspawn.FlagInteractions, []byte{1, 3}
	installNPCsForTest(t, shopNPC, storageNPC)
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	items := stubShopItems{100: {ID: 100, Price: 5, SellPrice: 2, CanSell: true, MaxStack: 500, TypeID1: 3, TypeID2: 3, TypeID3: 1, StoreFlags: refdata.StoreFlagPersonal | refdata.StoreFlagGuild}}
	bag := inventory.NewMemStore(items)
	if err := bag.AddItem(ctx, c.ID, 100, 5); err != nil {
		t.Fatal(err)
	}
	warehouse := inventory.NewMemStore(items)
	sink := &honorSink{}
	sess := gateway.NewRemoteSession(917777, sink, nil)
	authenticate(sess, 1, "Aria")
	hub.Enter(sess, c.ID, "Aria", 1, "jangan", world.Position{X: 50, Z: 0})
	t.Cleanup(func() { ForgetNPCInteraction(sess.ID()) })
	shopSvc := &shop.Service{Gold: chars, Inv: bag, Items: items}
	storageSvc := &storage.Service{Bag: bag, Warehouse: warehouse, Gold: chars, Items: items}
	trades := trade.NewHub()
	return &interactionShopRig{ctx: ctx, hub: hub, sess: sess, sink: sink, chars: chars, charID: c.ID,
		shopNPC: shopNPC, storageNPC: storageNPC, shopSvc: shopSvc, bag: bag, warehouse: warehouse, trades: trades,
		itemDeps: ItemOpDeps{Hub: hub, Inv: bag, Shop: shopSvc, Storage: storageSvc, Trades: trades, Chars: chars}}
}

func (r *interactionShopRig) open(t *testing.T, npc npcspawn.NPC, service byte, x float64) {
	t.Helper()
	r.hub.Relocate(r.sess, world.Position{X: x, Z: 0}, world.MoveRelocate, 0)
	npcInteractions.mu.Lock()
	npcInteractions.m[r.sess.ID()] = &npcInteraction{entity: npc.UID, mode: 6, service: service}
	npcInteractions.mu.Unlock()
}

func (r *interactionShopRig) last(t *testing.T) *proto.Packet {
	t.Helper()
	r.sink.mu.Lock()
	defer r.sink.mu.Unlock()
	if len(r.sink.ps) == 0 {
		t.Fatal("no packet sent")
	}
	return r.sink.ps[len(r.sink.ps)-1]
}

func (r *interactionShopRig) clearSink() {
	r.sink.mu.Lock()
	r.sink.ps = nil
	r.sink.mu.Unlock()
}

func TestShopBuyNeedsOpenServiceInRange(t *testing.T) {
	r := newInteractionShopRig(t)
	buy := func() *ShopBuyResult {
		t.Helper()
		r.clearSink()
		p := &proto.Packet{Opcode: OpShopBuy, Data: (&ShopBuyRequest{CharacterName: "Aria", ItemID: 100, Quantity: 1}).Encode()}
		if err := handleShopBuy(r.ctx, r.sess, p, r.chars, r.shopSvc, r.trades, r.hub); err != nil {
			t.Fatal(err)
		}
		res, err := DecodeShopBuyResult(r.last(t).Data)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := buy(); res.OK {
		t.Fatal("a buy with no open interaction was accepted")
	}
	r.open(t, r.storageNPC, 3, 50)
	if res := buy(); res.OK {
		t.Fatal("a buy at a warehouse interaction was accepted")
	}
	r.open(t, r.shopNPC, 1, 500)
	if res := buy(); res.OK {
		t.Fatal("a buy 400 away was accepted")
	}
	r.open(t, r.shopNPC, 1, 50)
	if res := buy(); !res.OK {
		t.Fatalf("a buy at the open shop in reach was refused: %+v", res)
	}
}

func TestItemOpSellDepositAndBuybackCheckInteraction(t *testing.T) {
	r := newInteractionShopRig(t)
	sell := func(npc uint32) []byte {
		t.Helper()
		r.clearSink()
		data := encodeItemMove(ItemMoveRequest{Type: ItemMoveSell, Src: 0, Count: 1, NPC: npc})
		if err := handleItemMove(r.ctx, r.sess, data, r.itemDeps); err != nil {
			t.Fatal(err)
		}
		return r.last(t).Data
	}
	// No interaction: 0x1C0D.
	if got := sell(r.shopNPC.UID); !bytes.Equal(got, EncodeItemFail(0x1c0d)) {
		t.Fatalf("sell without interaction: % x", got)
	}
	// Out of range: npcTarget's code.
	r.open(t, r.shopNPC, 1, 500)
	if e, ok := r.hub.EntityBySession(r.sess.ID()); !ok {
		t.Fatal("Aria not in the world")
	} else if _, code := npcTarget(e, r.shopNPC.UID); code == 0 {
		t.Fatal("setup: the shop is still in reach")
	} else if got := sell(r.shopNPC.UID); !bytes.Equal(got, EncodeItemFail(code)) {
		t.Fatalf("sell out of range: % x, want code %#x", got, code)
	}
	// The warehouse interaction does not offer the sale.
	r.open(t, r.storageNPC, 3, 50)
	if got := sell(r.shopNPC.UID); !bytes.Equal(got, EncodeItemFail(0x1c0d)) {
		t.Fatalf("sell at another NPC: % x", got)
	}
	// The shop NPC opened as a warehouse does not offer the sale: 3.
	r.open(t, r.shopNPC, 3, 50)
	if got := sell(r.shopNPC.UID); !bytes.Equal(got, EncodeItemFail(3)) {
		t.Fatalf("sell with the wrong service: % x", got)
	}
	// Open and near: the sale lands.
	r.open(t, r.shopNPC, 1, 50)
	if got := sell(r.shopNPC.UID); len(got) == 0 || got[0] != itemOpOK {
		t.Fatalf("sell at the open shop: % x", got)
	}
	// Deposit uses the warehouse service and its NPC.
	r.open(t, r.storageNPC, 3, 50)
	r.clearSink()
	dep := encodeItemMove(ItemMoveRequest{Type: ItemMoveDeposit, Src: 0, Dst: 0, NPC: r.storageNPC.UID})
	if err := handleItemMove(r.ctx, r.sess, dep, r.itemDeps); err != nil {
		t.Fatal(err)
	}
	if got := r.last(t).Data; len(got) == 0 || got[0] != itemOpOK {
		t.Fatalf("deposit at the open warehouse: % x", got)
	}
	// Buy back: same shop service and NPC; after a sale, index 0 is there.
	r.open(t, r.shopNPC, 1, 50)
	r.clearSink()
	bb := binary.LittleEndian.AppendUint32(nil, r.shopNPC.UID)
	bb = append(bb, 0)
	if err := handleItemBuyback(r.ctx, r.sess, bb, r.itemDeps); err != nil {
		t.Fatal(err)
	}
	if got := r.last(t); got.Opcode != OpItemMoveResult || len(got.Data) == 0 || got.Data[0] != itemOpOK {
		t.Fatalf("buyback at the open shop: %#04x % x", got.Opcode, got.Data)
	}
	// And the same request without the interaction is refused 0x1C0D.
	if err := func() error {
		ForgetNPCInteraction(r.sess.ID())
		r.clearSink()
		return handleItemBuyback(r.ctx, r.sess, bb, r.itemDeps)
	}(); err != nil {
		t.Fatal(err)
	}
	if got := r.last(t); got.Opcode != OpItemBuybackFail || !bytes.Equal(got.Data, EncodeItemFail(0x1c0d)) {
		t.Fatalf("buyback without interaction: %#04x % x", got.Opcode, got.Data)
	}
}
