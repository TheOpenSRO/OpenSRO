package session

// Round 1040: buying the arena exchanger's goods, which cost gold AND arena
// coins from the bag (READ: CheckCurrencyRequirement s:0x617360: gold first,
// then flag 0x400, the coins in the bag summed, 0x184d
// UIIT_MGS_ARENA_NOT_ENOUGH_COIN when they are short). The prices come from the mall catalogue's NPC store
// prices (mall/coingoods.go; cmd/server's -mall-csv with its "npccoin" rows).

import (
	"context"
	"errors"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/shop"
)

// CoinLackReason is the refusal's words: the client's own text for
// UIIT_MGS_ARENA_NOT_ENOUGH_COIN, which it maps back to the key.
const CoinLackReason = "Not enough coin to purchase that item"

// coinGoodsPrice is an item's price in arena coins at an NPC store (0 none).
func coinGoodsPrice(itemID int64) int64 { return guildGoods.Load().CoinPrice(itemID) }

// arenaCoinID is the coin's item id, 0 when the item table has none.
func arenaCoinID(ctx context.Context, items any) int64 {
	lookup, ok := items.(interface {
		GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
	})
	if !ok {
		return 0
	}
	it, err := lookup.GetItemByCode(ctx, ArenaCoinCode)
	if err != nil || it == nil {
		return 0
	}
	return it.ID
}

// buyCoinGoods is a purchase of an item with a coin price.
func buyCoinGoods(ctx context.Context, sess *gateway.Session, svc *shop.Service, characterID, itemID int64, quantity int, coins int64) error {
	result := &ShopBuyResult{OK: true}
	cost := coins * int64(quantity)
	err := shop.ErrTooFewToPay
	if coin := arenaCoinID(ctx, svc.Items); coin != 0 {
		err = svc.BuyFor(ctx, characterID, itemID, quantity, coin, cost)
	}
	switch {
	case errors.Is(err, character.ErrInsufficientGold):
		result.OK, result.Reason = false, "insufficient gold"
	case errors.Is(err, shop.ErrTooFewToPay):
		result.OK, result.Reason = false, CoinLackReason
	case errors.Is(err, shop.ErrItemNotFound):
		result.OK, result.Reason = false, "no such item"
	case err != nil:
		result.OK, result.Reason = false, "purchase failed"
	default:
		slog.Info("arena goods bought", "character_id", characterID, "item", itemID, "quantity", quantity, "coins", cost)
	}
	return sess.Send(&proto.Packet{Opcode: OpShopBuyResult, Data: result.Encode()})
}
