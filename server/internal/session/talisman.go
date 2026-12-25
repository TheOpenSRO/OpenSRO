package session

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// The collection book (round 1095, quest/collection.go).

// talismanFiled is 0x1818, a talisman the book has already.
const talismanFiled uint16 = 0x1818

// useTalisman files a talisman used from the bag (READ s:0x4a0780): one the
// book has is refused and kept; one filed is spent, and the client files it in
// its own copy from the answer (READ c:0x87b4da). OURS: it leaves the book
// again when the bag would not give it up.
func useTalisman(ctx context.Context, sess *gateway.Session, inv inventory.Store, characterID int64,
	it *refdata.Item, held inventory.Slot, have int, fail func(string) error) (bool, error) {
	rt := questRT.Load()
	if rt == nil {
		return false, nil
	}
	t, ok := rt.cat.Talismans[it.CodeName]
	if !ok {
		return false, nil
	}
	fresh, err := rt.deps.Store.File(ctx, characterID, t)
	if err != nil {
		rt.deps.Logger.Warn("collection book: filing failed", "character_id", characterID, "err", err)
		return true, fail("lookup failed")
	}
	if !fresh {
		return true, sess.Send(&proto.Packet{Opcode: OpUseItemResult, Data: (&UseItemResult{Code: talismanFiled,
			Error: "That is already in the collection book."}).Encode()})
	}
	if err := inv.RemoveItem(ctx, characterID, held.Index, 1); err != nil {
		_ = rt.deps.Store.Unfile(ctx, characterID, t)
		return true, fail("that item cannot be used")
	}
	rt.deps.Logger.Info("collection book: filed", "character_id", characterID, "item", it.CodeName, "theme", t.Theme, "slot", t.Slot)
	if err := sendUseOK(sess, have-1, it.ID); err != nil {
		return true, err
	}
	if ql, err := rt.logOf(ctx, characterID); err == nil {
		for _, q := range rt.cat.ByTheme[t.Theme] {
			rt.stepTalisman(ctx, sess, characterID, ql, q)
		}
	}
	return true, nil
}

// stepTalisman finishes an open talisman quest whose theme is accomplished: at
// a use, and at the accept for a theme filled before it.
func (rt *questRuntime) stepTalisman(ctx context.Context, sess *gateway.Session, characterID int64, ql *questLog, q *quest.Quest) {
	book, err := rt.deps.Store.Book(ctx, characterID)
	if err != nil {
		return
	}
	for _, m := range q.Missions {
		if m.Type == quest.MissionTalisman && book.Full(rt.cat.Themes[m.Theme]) {
			rt.stepRule(ctx, sess, characterID, ql, q, quest.MissionTalisman)
			return
		}
	}
}

// bookAfterEnter tells an arriving character its book.
func bookAfterEnter(ctx context.Context, sess *gateway.Session, characterID int64) {
	rt := questRT.Load()
	if rt == nil || len(rt.cat.Talismans) == 0 {
		return
	}
	if book, err := rt.deps.Store.Book(ctx, characterID); err == nil {
		sess.Send(&proto.Packet{Opcode: quest.OpBook, Data: quest.EncodeBook(book)})
	}
}
