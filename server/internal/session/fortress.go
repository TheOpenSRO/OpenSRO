package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/shop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/wiretext"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The fortresses in peace (round 1055, docs/protocol/siege.md): the list a
// player gets on entering the world, the manager's tax and notice commands,
// and the tax on a town gate's fee.

// fortressRuntime is FortressHandler's state.
type fortressRuntime struct {
	store siege.Store
	chars character.Store
	hub   *world.Hub
	bag   inventory.Store
	items ItemLookup
	// forgeMu keeps two orders or two collections apart.
	forgeMu sync.Mutex
	caves   fortressCaves
}

var fortressRT atomic.Pointer[fortressRuntime]

// FortressHandler serves 0x705e and 0x705d. A nil store has no fortresses.
func FortressHandler(store siege.Store, chars character.Store, hub *world.Hub, bag inventory.Store, items ItemLookup) gateway.Handler {
	if store == nil {
		fortressRT.Store(nil)
		return func(context.Context, *gateway.Session, *proto.Packet) error { return nil }
	}
	rt := &fortressRuntime{store: store, chars: chars, hub: hub, bag: bag, items: items}
	fortressRT.Store(rt)
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		switch p.Opcode {
		case siege.OpCommand:
			rt.command(ctx, sess, p.Data)
		case siege.OpReturn:
			rt.returnToFortress(ctx, sess, p.Data)
		}
		return nil
	}
}

// npcOffers reports whether npc is in e's reach and offers interaction id.
func npcOffers(e world.Entity, npc uint32, id byte) (inReach, offers bool) {
	pl, code := npcTarget(e, npc)
	if code != 0 || pl.npc == nil {
		return false, false
	}
	for _, i := range pl.npc.Interact {
		if i == id {
			return true, true
		}
	}
	return true, false
}

func (rt *fortressRuntime) command(ctx context.Context, sess *gateway.Session, data []byte) {
	e, ok := rt.hub.For(sess).EntityBySession(sess.ID())
	if !ok || len(data) < 5 {
		return
	}
	cmd, body := data[4], data[5:]
	reply := func(b []byte) { sendStall(sess, siege.ResponseOpcode, b) }
	refuse := func(code uint16) { reply(siege.EncodeRefusal(cmd, code)) }
	switch cmd {
	case siege.CmdTaxInfo, siege.CmdSetTaxRatio, siege.CmdTaxCollect, siege.CmdNPCInfo, siege.CmdHireNPC,
		siege.CmdNoticeRead, siege.CmdNoticeWrite, siege.CmdTimetable,
		siege.CmdBless, siege.CmdCaveInfo, siege.CmdCaveOpen, siege.CmdCaveEnter:
	case siege.CmdRequestInfo, siege.CmdRequest, siege.CmdUnrequest:
		npc := binary.LittleEndian.Uint32(data)
		if _, offers := npcOffers(e, npc, siege.OfficialInteraction); !offers {
			refuse(siege.ErrNotFound)
			return
		}
		pl, _ := npcTarget(e, npc)
		rt.official(ctx, sess, e, pl.npc.Code, cmd, body)
		return
	case siege.CmdUpgrade, siege.CmdRepair, siege.CmdUpgrades:
		if _, offers := npcOffers(e, binary.LittleEndian.Uint32(data), siege.BattleAideInteraction); !offers {
			refuse(siege.ErrNotFound)
			return
		}
		rt.aide(ctx, sess, e, cmd, body)
		return
	case siege.CmdCaveLeave:
		if _, offers := npcOffers(e, binary.LittleEndian.Uint32(data), siege.CaveExitInteraction); !offers {
			refuse(siege.ErrNotFound)
			return
		}
		if code := rt.leaveCave(ctx, sess, e); code != 0 {
			refuse(code)
		}
		return
	case siege.CmdDismiss, siege.CmdTakeDown:
		rt.remove(ctx, sess, e, binary.LittleEndian.Uint32(data), cmd, body)
		return
	case siege.CmdOperate:
		npc := binary.LittleEndian.Uint32(data)
		if _, offers := npcOffers(e, npc, siege.PulleyInteraction); !offers {
			refuse(siege.ErrNotFound)
			return
		}
		pl, _ := npcTarget(e, npc)
		rt.operate(ctx, sess, e, pl.npc.Code, body)
		return
	default:
		if _, trainer, ok := forgeCommand(cmd); ok {
			maker := siege.SmithInteraction
			if trainer {
				maker = siege.TrainerInteraction
			}
			if _, offers := npcOffers(e, binary.LittleEndian.Uint32(data), maker); !offers {
				refuse(siege.ErrNotFound)
				return
			}
			rt.forge(ctx, sess, e, cmd, body)
			return
		}
		refuse(siege.ErrUnknownCommand)
		return
	}
	if _, offers := npcOffers(e, binary.LittleEndian.Uint32(data), siege.ManagerInteraction); !offers {
		refuse(siege.ErrNotFound)
		return
	}
	if len(body) < 4 {
		refuse(siege.ErrFailed)
		return
	}
	id := int64(binary.LittleEndian.Uint32(body))
	body = body[4:]
	switch cmd {
	case siege.CmdBless, siege.CmdCaveInfo, siege.CmdCaveOpen, siege.CmdCaveEnter:
		rt.answerService(ctx, sess, e, cmd, id, body)
	case siege.CmdTaxInfo:
		f, err := rt.store.Get(ctx, id)
		if err != nil {
			refuse(siege.ErrNotFound)
			return
		}
		reply(siege.EncodeTaxInfo(f))
	case siege.CmdSetTaxRatio:
		if len(body) < 2 {
			refuse(siege.ErrFailed)
			return
		}
		ratio := int16(binary.LittleEndian.Uint16(body))
		if !siege.ValidTaxRatio(ratio) {
			refuse(siege.ErrTaxRejected)
			return
		}
		f, code := rt.taxable(ctx, id)
		if code == 0 {
			// The owner and its master are asked after (READ s:0x62f640).
			code = uint16(siege.TaxChangeAccepted(f.TaxRatio, ratio, true))
		}
		if code == 0 {
			code = rt.master(ctx, f, e.CharacterID)
		}
		if code != 0 {
			refuse(code)
			return
		}
		if err := rt.store.SetTaxRatio(ctx, id, ratio); err != nil {
			slog.Warn("fortress: setting the tax ratio", "fortress", id, "err", err)
			refuse(siege.ErrFailed)
			return
		}
		reply(binary.LittleEndian.AppendUint16([]byte{cmd, 1}, uint16(ratio)))
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeTaxRatio(id, ratio)})
		rt.tellHolders(ctx, f.Holder())
		slog.Info("fortress: tax ratio", "fortress", id, "character_id", e.CharacterID, "before", f.TaxRatio, "after", ratio)
	case siege.CmdTaxCollect:
		if len(body) < 8 {
			refuse(siege.ErrFailed)
			return
		}
		amount := max(int64(binary.LittleEndian.Uint64(body)), 0)
		f, code := rt.taxable(ctx, id)
		if code == 0 {
			code = rt.master(ctx, f, e.CharacterID)
		}
		if code != 0 {
			refuse(code)
			return
		}
		if amount > 0 {
			err := txn.For(rt.store, rt.chars).Run(ctx, func(ctx context.Context) error {
				if err := rt.store.TakeTax(ctx, id, amount); err != nil {
					return err
				}
				return rt.chars.AddGold(ctx, e.CharacterID, amount)
			})
			if err != nil {
				if !errors.Is(err, siege.ErrTaxShort) {
					slog.Warn("fortress: collecting tax", "fortress", id, "character_id", e.CharacterID, "err", err)
				}
				refuse(siege.ErrFailed)
				return
			}
			tellGold(ctx, rt.chars, rt.hub, e.CharacterID, true)
		}
		reply(binary.LittleEndian.AppendUint64([]byte{cmd, 1}, uint64(amount)))
		slog.Info("fortress: tax collected", "fortress", id, "character_id", e.CharacterID, "gold", amount)
	case siege.CmdNPCInfo:
		f, err := rt.store.Get(ctx, id)
		if err != nil {
			refuse(siege.ErrNotFound)
			return
		}
		reply([]byte{cmd, 1, f.NPCHired})
	case siege.CmdHireNPC:
		if len(body) < 1 || !siege.CanHire(body[0]) {
			refuse(siege.ErrFailed)
			return
		}
		f, code := rt.hire(ctx, id, e.CharacterID, body[0])
		if code != 0 {
			refuse(code)
			return
		}
		tellGold(ctx, rt.chars, rt.hub, e.CharacterID, false)
		reply([]byte{cmd, 1, f.NPCHired})
		if d := guildOps.Load(); d != nil {
			d.toMembers(guildOfCharacter(ctx, e.CharacterID), siege.OpInfo, siege.EncodeNPCHired(f), 0)
		}
	case siege.CmdTimetable:
		times := fortressTimes.Load()
		if _, err := rt.store.Get(ctx, id); err != nil || times == nil {
			refuse(siege.ErrNotFound)
			return
		}
		all, err := rt.store.Requests(ctx)
		if err != nil {
			slog.Warn("fortress: reading the sign-ups", "err", err)
			refuse(siege.ErrFailed)
			return
		}
		attacked := slices.ContainsFunc(all, func(r siege.Request) bool { return r.Fortress == id && !r.AsUnion })
		reply(times.EncodeTimetable(fortressNow(), attacked))
	case siege.CmdNoticeRead:
		f, err := rt.store.Get(ctx, id)
		if err != nil {
			refuse(siege.ErrNotFound)
			return
		}
		if g := guildOfCharacter(ctx, e.CharacterID); g == nil || f.Holder() != g.ID {
			refuse(siege.ErrNotOwner)
			return
		}
		reply(siege.EncodeNotice(f))
	case siege.CmdNoticeWrite:
		if len(body) < 2 || len(body)-2 < int(binary.LittleEndian.Uint16(body)) {
			refuse(siege.ErrFailed)
			return
		}
		notice := wiretext.String(body[2 : 2+int(binary.LittleEndian.Uint16(body))])
		f, err := rt.store.Get(ctx, id)
		if err != nil {
			refuse(siege.ErrNotFound)
			return
		}
		if code := rt.master(ctx, f, e.CharacterID); code != 0 {
			refuse(code)
			return
		}
		if len(notice) > siege.NoticeMax {
			refuse(siege.ErrNoticeTooLong)
			return
		}
		if err := rt.store.SetNotice(ctx, id, notice); err != nil {
			slog.Warn("fortress: writing the notice", "fortress", id, "err", err)
			refuse(siege.ErrFailed)
			return
		}
		// The client has a text for this answer (READ c:0x878b40).
		reply([]byte{cmd, 1})
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeNoticeChange(id, f.Holder(), notice)})
	}
}

// hire has the master characterID hire npc's bits at fortress id, in the order
// of the original's tests (READ s:0x632100), and returns the fortress after.
func (rt *fortressRuntime) hire(ctx context.Context, id, characterID int64, npc uint8) (siege.Fortress, uint16) {
	if fortressPeriods()&siege.PeriodWar != 0 {
		return siege.Fortress{}, siege.ErrWarRunning
	}
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		return f, siege.ErrNotFound
	}
	if code := rt.master(ctx, f, characterID); code != 0 {
		return f, code
	}
	if f.NPCHired&npc != 0 {
		return f, siege.ErrAlreadyHired
	}
	c, err := rt.chars.GetByID(ctx, characterID)
	if err != nil || c == nil {
		return f, siege.ErrFailed
	}
	if c.Gold < siege.HireGold {
		return f, siege.ErrNotEnoughMoney
	}
	d := guildOps.Load()
	if d == nil {
		return f, siege.ErrFailed
	}
	spender, ok := d.guilds.(guild.GPSpendStore)
	if !ok {
		return f, siege.ErrFailed
	}
	g, err := spender.SpendPoints(ctx, characterID, siege.HireGP, func() error {
		return txn.For(rt.store, rt.chars).Run(ctx, func(ctx context.Context) error {
			if err := rt.store.HireNPC(ctx, id, npc); err != nil {
				return err
			}
			return rt.chars.DeductGold(ctx, characterID, siege.HireGold)
		})
	})
	switch {
	case errors.Is(err, guild.ErrGuildStoreLackGP):
		return f, siege.ErrNotEnoughGP
	case errors.Is(err, guild.ErrGuildStoreNotMaster):
		return f, siege.ErrOnlyGuildMaster
	case errors.Is(err, siege.ErrHired):
		return f, siege.ErrAlreadyHired
	case errors.Is(err, character.ErrInsufficientGold):
		return f, siege.ErrNotEnoughMoney
	case err != nil:
		slog.Warn("fortress: hiring an NPC", "fortress", id, "character_id", characterID, "npc", npc, "err", err)
		return f, siege.ErrFailed
	}
	f.NPCHired |= npc
	d.toMembers(g, guild.OpUpdate, guild.EncodeGuildFields(guild.GuildFieldGP, g), 0)
	logGPUse(ctx, d.guilds, g.ID, c.Name, siege.HireGP, guild.GPUseFortressNPC)
	slog.Info("fortress: NPC hired", "fortress", id, "guild_id", g.ID, "character_id", characterID, "npc", npc, "hired", f.NPCHired)
	return f, 0
}

// tellHolders sends the guild holding a fortress and its union the rates they
// pay, after everybody was told the new ratio.
func (rt *fortressRuntime) tellHolders(ctx context.Context, holder int64) {
	d := guildOps.Load()
	if d == nil || holder == 0 {
		return
	}
	ids := []int64{holder}
	if u := unionOfGuild(ctx, holder); u != nil {
		for _, id := range u.Slots {
			if id != 0 && id != holder {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		if g, err := d.guilds.Get(ctx, id); err == nil && g != nil {
			d.toMembers(g, siege.OpInfo, siege.EncodeRates(fortressRates(ctx, g.LeaderID)), 0)
		}
	}
}

// taxable is fortress id while its tax may be touched.
func (rt *fortressRuntime) taxable(ctx context.Context, id int64) (siege.Fortress, uint16) {
	if fortressPeriods()&siege.PeriodTax == 0 {
		return siege.Fortress{}, siege.ErrTaxUnavailable
	}
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		return f, siege.ErrNotFound
	}
	return f, 0
}

// master is 0 when the character is the master of the guild holding f.
func (rt *fortressRuntime) master(ctx context.Context, f siege.Fortress, characterID int64) uint16 {
	g := guildOfCharacter(ctx, characterID)
	switch {
	case g == nil || g.ID != f.Holder():
		return siege.ErrNotOwner
	case g.LeaderID != characterID:
		return siege.ErrOnlyGuildMaster
	}
	return 0
}

// guildOfCharacter is the character's guild, nil for none.
func guildOfCharacter(ctx context.Context, characterID int64) *guild.Guild {
	box := guildPlateStore.Load()
	if box == nil {
		return nil
	}
	g, err := box.s.GetByCharacter(ctx, characterID)
	if err != nil {
		return nil
	}
	return g
}

// guildIDOfCharacter is guildOfCharacter's id alone, 0 without a guild.
func guildIDOfCharacter(ctx context.Context, characterID int64) int64 {
	box := guildPlateStore.Load()
	if box == nil {
		return 0
	}
	id, err := box.s.GuildIDOf(ctx, characterID)
	if err != nil {
		return 0
	}
	return id
}

// toEveryone sends p to every character of every world and process.
func toEveryone(p *proto.Packet) {
	for _, e := range localEveryone() {
		if e.Session != nil {
			sendToPeer(e.Session, p)
		}
	}
	sendEverywhere(0, p)
}

// fortressRow is a fortress and the guild that has it, for the client.
func fortressRow(ctx context.Context, f siege.Fortress) siege.Row {
	box := guildPlateStore.Load()
	r := siege.Row{Fortress: f.ID, GuildID: f.Holder()}
	if r.GuildID != 0 && box != nil {
		if g, err := box.s.Get(ctx, r.GuildID); err == nil && g != nil {
			r.Guild, r.Notice, r.CrestRev = g.Name, f.Notice, g.CrestRev
			for _, m := range g.Members {
				if m.CharacterID == g.LeaderID {
					r.Master = m.Name
				}
			}
			union, crest := unionFieldsOf(ctx, g)
			r.UnionID, r.UnionCrst = int64(union), uint32(crest)
		}
	}
	return r
}

// sendFortressList is the world entry's fortress list.
func sendFortressList(ctx context.Context, sess *gateway.Session, characterID int64) {
	rt := fortressRT.Load()
	if rt == nil || sess == nil {
		return
	}
	fs, err := rt.store.List(ctx)
	if err != nil {
		slog.Warn("fortress: reading the list", "err", err)
		return
	}
	mine := guildOfCharacter(ctx, characterID)
	var own, part int64
	field := fortressStanding.Load()
	if field != nil && mine != nil {
		part = field.warPart(mine.ID)
	}
	rows := make([]siege.Row, 0, len(fs))
	for _, f := range fs {
		if mine != nil && (f.GuildID == mine.ID || f.TempGuildID == mine.ID) {
			own = f.ID
		}
		row := fortressRow(ctx, f)
		if field != nil {
			row.EntryWait, row.SealWait = field.warWaits(f.ID, time.Now())
		}
		rows = append(rows, row)
	}
	sendStall(sess, siege.OpInfo, siege.EncodeList(rows, fortressPeriods(), own, part))
	sendStall(sess, siege.OpInfo, siege.EncodeRates(fortressRates(ctx, characterID)))
	if grounds := fortressGrounds(); len(grounds) > 0 {
		sendStall(sess, siege.OpInfo, siege.EncodeGrounds(grounds))
	}
	sendGuards(sess)
	sendRecords(sess, characterID)
	for _, f := range fs {
		if mine != nil && f.Holder() == mine.ID {
			sendStall(sess, siege.OpInfo, siege.EncodeNPCHired(f))
		}
	}
}

// fortressRate is what fortress id adds to a character's prices, in percent;
// under 0 is a discount (READ s:0x4862a0). ok is false for no fortress.
func fortressRate(ctx context.Context, id, characterID int64) (ok bool, percent int16) {
	rt := fortressRT.Load()
	if rt == nil || id == 0 {
		return false, 0
	}
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		return false, 0
	}
	own := false
	if f.TaxRatio > 0 && f.Holder() != 0 {
		if g := guildOfCharacter(ctx, characterID); g != nil {
			own = g.ID == f.Holder() || unionOfGuild(ctx, f.Holder()).Has(g.ID)
		}
	}
	return true, siege.RatioFor(f, own)
}

// fortressLevy is what fortress id adds to price for a character; under 0 is
// a discount.
func fortressLevy(ctx context.Context, id, characterID, price int64) int64 {
	if price <= 0 {
		return 0
	}
	_, percent := fortressRate(ctx, id, characterID)
	return siege.Levy(price, percent)
}

// fortressRates is what a character pays at each fortress.
func fortressRates(ctx context.Context, characterID int64) []siege.Rate {
	rates := make([]siege.Rate, 0, len(siege.Defs))
	for _, d := range siege.Defs {
		if ok, percent := fortressRate(ctx, d.ID, characterID); ok {
			rates = append(rates, siege.Rate{Fortress: d.ID, Percent: percent})
		}
	}
	return rates
}

// payFortress puts a levy into fortress id's tax; a discount costs it nothing
// (READ s:0x486330).
func payFortress(ctx context.Context, id, levy int64) {
	rt := fortressRT.Load()
	if rt == nil || id == 0 || levy <= 0 {
		return
	}
	if err := rt.store.AddTax(context.WithoutCancel(ctx), id, levy); err != nil {
		slog.Warn("fortress: adding tax", "fortress", id, "gold", levy, "err", err)
	}
}

// fortressMenu is what of ids a fortress's NPC offers characterID: all of it to
// the guild that holds the fortress and hired the NPC, the manager's to its
// union as well, nothing to anybody else (READ s:0x4c93d0, s:0x61d300).
func fortressMenu(ctx context.Context, code string, ids []byte, characterID int64) []byte {
	rt, id := fortressRT.Load(), siege.IDOfStaff(code)
	need, staff := siege.MenuRole(ids)
	if rt == nil || id == 0 || !staff {
		return ids
	}
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		return nil
	}
	g := guildOfCharacter(ctx, characterID)
	switch {
	case g == nil || f.Holder() == 0:
	case g.ID == f.Holder() && f.NPCHired&need == need:
		return ids
	case need == 0 && unionOfGuild(ctx, f.Holder()).Has(g.ID):
		return ids
	}
	return nil
}

// npcFortress is the fortress the trade of NPC uid pays tax to, 0 for none.
func npcFortress(e world.Entity, uid uint32) int64 {
	if uid == 0 {
		return 0
	}
	pl, ok := npcInWorld(world.HubOf(nil, e.CharacterID), uid, e.Zone)
	if !ok || pl.npc == nil {
		return 0
	}
	return siege.IDByCode(pl.npc.Fortress)
}

// taxedTrade is one trade at NPC uid: the tax to charge by, and what puts it
// into the fortress once the trade is made. tax is nil where none is due.
func taxedTrade(ctx context.Context, sess *gateway.Session, uid uint32) (tax shop.Tax, pay func()) {
	rt := fortressRT.Load()
	if rt == nil {
		return nil, func() {}
	}
	e, ok := rt.hub.For(sess).EntityBySession(sess.ID())
	if !ok {
		return nil, func() {}
	}
	id := npcFortress(e, uid)
	if id == 0 {
		return nil, func() {}
	}
	var levy int64
	return func(price int64) int64 {
		levy = fortressLevy(ctx, id, e.CharacterID, price)
		return levy
	}, func() { payFortress(ctx, id, levy) }
}

// fortressOfNPCRef is npcFortress for the NPC of reference row ref in zone, a
// ferry's ticket seller.
func fortressOfNPCRef(hub *world.Hub, zone string, ref int64) int64 {
	w := npcWorldFor(hub)
	if w == nil || ref == 0 {
		return 0
	}
	w.idx.RLock()
	defer w.idx.RUnlock()
	for _, ps := range w.byUID {
		for _, p := range ps {
			if p.zone == zone && int64(p.npc.RefID) == ref {
				return siege.IDByCode(p.npc.Fortress)
			}
		}
	}
	return 0
}
