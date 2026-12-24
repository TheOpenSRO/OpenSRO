package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What the fortress's blacksmith and trainer make (round 1063,
// docs/protocol/siege.md "The blacksmith").

// forgeCommand splits a command of either maker's into the blacksmith's and
// whose it is.
func forgeCommand(cmd byte) (base byte, trainer, ok bool) {
	switch {
	case cmd >= siege.CmdForgeInfo && cmd <= siege.CmdForgeCollect:
		return cmd, false, true
	case cmd >= siege.CmdForgeInfo+siege.CmdTrainer && cmd <= siege.CmdForgeCollect+siege.CmdTrainer:
		return cmd - siege.CmdTrainer, true, true
	}
	return 0, false, false
}

// forge serves one of them, body starting at the fortress.
func (rt *fortressRuntime) forge(ctx context.Context, sess *gateway.Session, e world.Entity, cmd byte, body []byte) {
	reply := func(b []byte) { sendStall(sess, siege.ResponseOpcode, b) }
	base, trainer, _ := forgeCommand(cmd)
	rt.forgeMu.Lock()
	defer rt.forgeMu.Unlock()
	done, code := rt.forgeAnswer(ctx, sess, e.CharacterID, base, trainer, body)
	if code != 0 {
		reply(siege.EncodeRefusal(cmd, code))
		return
	}
	reply(done)
}

// forgeAnswer does what the command asks, in the order of the original's tests
// (READ s:0x6324a0, s:0x632660, s:0x632e50, s:0x633170). forgeMu is held.
func (rt *fortressRuntime) forgeAnswer(ctx context.Context, sess *gateway.Session, characterID int64, cmd byte, trainer bool, body []byte) ([]byte, uint16) {
	need := map[byte]int{siege.CmdForgeInfo: 4, siege.CmdForgeOrder: 10, siege.CmdForgeCancel: 8, siege.CmdForgeCollect: 10}[cmd]
	if len(body) < need {
		return nil, siege.ErrFailed
	}
	if cmd != siege.CmdForgeInfo && fortressPeriods()&siege.PeriodWar != 0 {
		return nil, siege.ErrWarRunning
	}
	id := int64(binary.LittleEndian.Uint32(body))
	fort, err := rt.store.Get(ctx, id)
	if err != nil {
		return nil, siege.ErrNotFound
	}
	o, err := rt.store.Order(ctx, id, trainer)
	if err != nil {
		slog.Warn("fortress: reading an order", "fortress", id, "err", err)
		return nil, siege.ErrFailed
	}
	if cmd == siege.CmdForgeInfo {
		return siege.EncodeForgeInfo(o, fortressNow()), 0
	}
	if cmd == siege.CmdForgeOrder && o.Count > 0 {
		return nil, siege.ErrForgeBusy
	}
	g := guildOfCharacter(ctx, characterID)
	if g == nil || fort.Holder() != g.ID {
		return nil, siege.ErrNotOwner
	}
	post := siege.SiegeProducer
	if trainer {
		post = siege.SiegeTrainerAdmin
	}
	may, admin := characterID == g.LeaderID, false
	for _, m := range g.Members {
		if m.SiegeAuthority == post {
			admin = true
			may = may || m.CharacterID == characterID
		}
	}
	if !may {
		return nil, siege.ErrForgeRank
	}
	item, count := int64(binary.LittleEndian.Uint32(body[4:])), 0
	if need == 10 {
		count = int(binary.LittleEndian.Uint16(body[8:]))
	}
	if cmd == siege.CmdForgeOrder {
		o.Item, o.Count = item, count
		return rt.forgeOrder(ctx, g, characterID, o, admin)
	}
	if o.Count == 0 {
		return nil, siege.ErrForgeEmpty
	}
	if o.Item != item {
		return nil, siege.ErrNotFound
	}
	if cmd == siege.CmdForgeCollect {
		return rt.forgeCollect(ctx, sess, characterID, o, count)
	}
	// What was paid stays paid.
	gone := o
	gone.Count = 0
	if err := rt.store.SaveOrder(ctx, gone); err != nil {
		slog.Warn("fortress: cancelling an order", "fortress", id, "err", err)
		return nil, siege.ErrFailed
	}
	slog.Info("fortress: order cancelled", "fortress", id, "trainer", trainer, "character_id", characterID, "item_id", o.Item, "count", o.Count)
	return siege.EncodeForgeCancelled(o), 0
}

// forgeMakes finds what the order's maker takes for a piece. The trainer makes
// the scrolls that call a monster (READ s:0x6327c4: TypeID 3/3/3/2), the
// blacksmith the rest.
func (rt *fortressRuntime) forgeMakes(ctx context.Context, o siege.Order) (siege.ForgeItem, bool) {
	f := fortressStanding.Load()
	if f == nil || rt.items == nil {
		return siege.ForgeItem{}, false
	}
	for _, m := range f.forge {
		if m.Fortress != o.Fortress || m.Item != o.Item {
			continue
		}
		it, err := rt.items.GetItem(ctx, m.Item)
		if err != nil || it == nil {
			return siege.ForgeItem{}, false
		}
		calls := it.TypeID1 == 3 && it.TypeID2 == 3 && it.TypeID3 == 3 && it.TypeID4 == 2
		return siege.ForgeItem(m), calls == o.Trainer
	}
	return siege.ForgeItem{}, false
}

// forgeOrder has o made for the character's gold and the guild's points.
func (rt *fortressRuntime) forgeOrder(ctx context.Context, g *guild.Guild, characterID int64, o siege.Order, admin bool) ([]byte, uint16) {
	makes, ok := rt.forgeMakes(ctx, o)
	switch {
	case !ok:
		return nil, siege.ErrNotFound
	case o.Count > siege.MaxForgeCount:
		return nil, siege.ErrForgeCount
	case o.Count < 1:
		return nil, siege.ErrFailed
	}
	gold, gp, takes := makes.Price(o.Count, admin)
	c, err := rt.chars.GetByID(ctx, characterID)
	d := guildOps.Load()
	if err != nil || c == nil || d == nil {
		return nil, siege.ErrFailed
	}
	spender, ok := d.guilds.(guild.GPSpendStore)
	switch {
	case !ok:
		return nil, siege.ErrFailed
	case c.Gold < gold:
		return nil, siege.ErrNotEnoughMoney
	case int64(g.GatheredSP) < gp:
		return nil, siege.ErrNotEnoughGP
	}
	now := fortressNow()
	o.Ready = now.Add(takes)
	after, err := spender.SpendPoints(ctx, g.LeaderID, gp, func() error {
		return txn.For(rt.store, rt.chars).Run(ctx, func(ctx context.Context) error {
			if err := rt.chars.DeductGold(ctx, characterID, gold); err != nil {
				return err
			}
			return rt.store.SaveOrder(ctx, o)
		})
	})
	switch {
	case errors.Is(err, guild.ErrGuildStoreLackGP):
		return nil, siege.ErrNotEnoughGP
	case errors.Is(err, character.ErrInsufficientGold):
		return nil, siege.ErrNotEnoughMoney
	case err != nil:
		slog.Warn("fortress: ordering", "fortress", o.Fortress, "item_id", o.Item, "err", err)
		return nil, siege.ErrFailed
	}
	d.toMembers(after, guild.OpUpdate, guild.EncodeGuildFields(guild.GuildFieldGP, after), 0)
	logGPUse(ctx, d.guilds, g.ID, c.Name, gp, guild.GPUseFortressItem)
	tellGold(ctx, rt.chars, rt.hub, characterID, false)
	slog.Info("fortress: ordered", "fortress", o.Fortress, "trainer", o.Trainer, "character_id", characterID, "item_id", o.Item, "count", o.Count, "gold", gold, "gp", gp, "takes", takes)
	return siege.EncodeForgeOrdered(o, now), 0
}

// forgeCollect hands count finished pieces over, a stack at most.
func (rt *fortressRuntime) forgeCollect(ctx context.Context, sess *gateway.Session, characterID int64, o siege.Order, count int) ([]byte, uint16) {
	if o.Left(fortressNow()) > 0 {
		return nil, siege.ErrForgeNotReady
	}
	if rt.bag == nil || rt.items == nil || count < 1 {
		return nil, siege.ErrFailed
	}
	it, err := rt.items.GetItem(ctx, o.Item)
	if err != nil || it == nil {
		return nil, siege.ErrFailed
	}
	if count > o.Count || count > it.MaxStack {
		return nil, siege.ErrForgeTooMany
	}
	left := o
	left.Count -= count
	err = txn.For(rt.store, rt.bag).Run(ctx, func(ctx context.Context) error {
		if err := rt.bag.AddItem(ctx, characterID, o.Item, count); err != nil {
			return err
		}
		return rt.store.SaveOrder(ctx, left)
	})
	if errors.Is(err, inventory.ErrNoRoom) {
		return nil, siege.ErrForgeNoRoom
	} else if err != nil {
		slog.Warn("fortress: collecting", "fortress", o.Fortress, "item_id", o.Item, "err", err)
		return nil, siege.ErrFailed
	}
	if slots, err := rt.bag.List(ctx, characterID); err == nil {
		sendToPeer(sess, bagListPacket(ctx, rt.bag, characterID, slots, rt.items))
	}
	slog.Info("fortress: collected", "fortress", o.Fortress, "trainer", o.Trainer, "character_id", characterID, "item_id", o.Item, "count", count, "left", left.Count)
	return siege.EncodeForgeCollected(o, count), 0
}
