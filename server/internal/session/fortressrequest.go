package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Fortress War's timetable and the guilds' sign-up at the fortress official
// (round 1055, docs/protocol/siege.md "Signing up").

// fortressTimes is the timetable, nil for no wars.
var fortressTimes atomic.Pointer[siege.Schedule]

// fortressNow is the timetable's clock.
var fortressNow = time.Now

// fortressPeriods is the periods now running. OURS: tax is always open.
func fortressPeriods() byte { return siege.PeriodTax | fortressTimes.Load().Periods(fortressNow()) }

// fortressClock tells everybody when a period opens or closes.
type fortressClock struct {
	mu   sync.Mutex
	last byte
	deps FortressDeps
	said time.Time // up to when the notices went out
}

// RunFortressWars keeps the timetable until ctx ends.
func RunFortressWars(ctx context.Context, times *siege.Schedule, deps FortressDeps) {
	fortressTimes.Store(times)
	fortressStores.Store(&deps.Regen)
	fortressPay.Store(&deps)
	c := &fortressClock{deps: deps}
	loadFortressStructs(ctx)
	loadFortressGuards(ctx)
	c.start(ctx)
	t := time.NewTicker(time.Second)
	defer t.Stop()
	quick := time.NewTicker(fortressAuraEvery)
	mapNews := &fortressMapNews{}
	defer quick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-quick.C:
			tendFortressItems(ctx)
		case <-t.C:
			c.tick(ctx)
			sendOutsidersOut(ctx, deps.Regen)
			reviveFortressDead(ctx, deps.Regen)
			if f := fortressStanding.Load(); f != nil {
				f.clearGround(ctx, deps.Regen, time.Now())
				f.keepGuards(ctx)
				f.keepWar(ctx, time.Now())
				f.tellMap(mapNews, time.Now())
			}
		}
	}
}

// start takes the running periods as they are, and drops the sign-ups of a war
// that ended while the server was down.
func (c *fortressClock) start(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last, c.said = fortressPeriods(), fortressNow()
	if s := fortressTimes.Load(); s != nil && !s.SignedUpFor(fortressNow()) {
		clearFortressRequests(ctx)
	}
	if c.last&siege.PeriodWar != 0 {
		startFortressBattles(ctx)
		if f := fortressStanding.Load(); f != nil {
			for _, d := range siege.Defs {
				f.rebuild(ctx, d.ID)
			}
		}
	} else {
		settleMissedWar(ctx)
	}
}

// tick sends the news of each period that changed (READ s:0x62ee90, the kind
// byte alone).
func (c *fortressClock) tick(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := fortressNow()
	for _, kind := range fortressTimes.Load().Notices(c.said, at) {
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: []byte{kind}})
	}
	c.said = at
	now := fortressPeriods()
	for _, p := range []struct{ bit, start, end byte }{
		{siege.PeriodRequest, siege.InfoRequestStart, siege.InfoRequestEnd},
		{siege.PeriodWar, siege.InfoWarStart, siege.InfoWarEnd},
	} {
		if (now^c.last)&p.bit == 0 {
			continue
		}
		kind := p.end
		if now&p.bit != 0 {
			kind = p.start
		}
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: []byte{kind}})
		slog.Info("fortress: period changed", "kind", kind, "periods", now)
		switch kind {
		case siege.InfoWarStart:
			startFortressBattles(ctx)
			if f := fortressStanding.Load(); f != nil {
				f.dropOldRanks()
			}
			sendFortressListToAll(ctx) // each now has a part in it or none
		case siege.InfoWarEnd:
			owners := endFortressBattles(ctx)
			for fortress, holder := range owners {
				payFortressRewards(ctx, c.deps, fortress, holder)
			}
			if f := fortressStanding.Load(); f != nil {
				f.clearAfterWar(owners, time.Now())
				f.quests.Clear()
			}
			clearFortressRequests(ctx)
		}
	}
	c.last = now
}

// clearFortressRequests ends every sign-up, as the war's end does.
func clearFortressRequests(ctx context.Context) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	if n, err := rt.store.ClearRequests(ctx); err != nil {
		slog.Warn("fortress: clearing the sign-ups", "err", err)
	} else if n > 0 {
		slog.Info("fortress: sign-ups cleared", "guilds", n)
	}
}

// requestOf is guildID's sign-up, nil for none.
func (rt *fortressRuntime) requestOf(ctx context.Context, guildID int64) (*siege.Request, error) {
	all, err := rt.store.Requests(ctx)
	for _, r := range all {
		if err == nil && r.GuildID == guildID {
			return &r, nil
		}
	}
	return nil, err
}

// official serves the fortress official's commands, body starting after the
// command byte.
func (rt *fortressRuntime) official(ctx context.Context, sess *gateway.Session, e world.Entity, npcCode string, cmd byte, body []byte) {
	reply := func(b []byte) { sendStall(sess, siege.ResponseOpcode, b) }
	refuse := func(code uint16) { reply(siege.EncodeRefusal(cmd, code)) }
	g := guildOfCharacter(ctx, e.CharacterID)
	if cmd == siege.CmdRequestInfo {
		times := fortressTimes.Load()
		switch {
		case g == nil:
			refuse(siege.ErrNotInGuild)
		case times == nil:
			// OURS: without a timetable there is nothing to show.
			refuse(siege.ErrRequestClosed)
		default:
			r, err := rt.requestOf(ctx, g.ID)
			if err != nil {
				slog.Warn("fortress: reading the sign-ups", "err", err)
				refuse(siege.ErrFailed)
				return
			}
			reply(times.EncodeRequestInfo(fortressNow(), r))
		}
		return
	}
	if len(body) < 4 || cmd == siege.CmdRequest && len(body) < 5 {
		refuse(siege.ErrFailed)
		return
	}
	id := int64(binary.LittleEndian.Uint32(body))
	var r siege.Request
	var code uint16
	if cmd == siege.CmdRequest {
		r, code = rt.signUp(ctx, g, e.CharacterID, npcCode, siege.Request{Fortress: id, AsUnion: body[4] != 0})
	} else {
		r, code = rt.withdraw(ctx, g, e.CharacterID, npcCode, id)
	}
	if code != 0 {
		refuse(code)
		return
	}
	news := siege.EncodeRequestRemoved(r)
	if cmd == siege.CmdRequest {
		news = siege.EncodeRequestAdded(r)
		if !r.AsUnion {
			tellGold(ctx, rt.chars, rt.hub, e.CharacterID, false)
		}
	}
	reply(append([]byte{cmd, 1}, news[1:]...))
	if d := guildOps.Load(); d != nil {
		d.toMembers(g, siege.OpInfo, news, 0)
	}
	slog.Info("fortress: sign-up", "command", cmd, "fortress", id, "guild_id", g.ID, "character_id", e.CharacterID, "as_union", r.AsUnion)
}

// signUp enters guild g for the war r names, in the order of the original's
// tests (READ s:0x633910).
func (rt *fortressRuntime) signUp(ctx context.Context, g *guild.Guild, characterID int64, npcCode string, r siege.Request) (siege.Request, uint16) {
	if fortressPeriods()&siege.PeriodRequest == 0 {
		return r, siege.ErrRequestClosed
	}
	all, err := rt.store.List(ctx)
	if err != nil {
		return r, siege.ErrFailed
	}
	def, ok := siege.DefOf(r.Fortress)
	switch {
	case !ok:
		return r, siege.ErrNotFound
	case !siege.OfficialServes(npcCode, r.Fortress):
		return r, siege.ErrRequestElsewhere
	case g == nil:
		return r, siege.ErrNotInGuild
	}
	r.GuildID = g.ID
	c, err := rt.chars.GetByID(ctx, characterID)
	if err != nil || c == nil {
		return r, siege.ErrFailed
	}
	mine, err := rt.requestOf(ctx, g.ID)
	if err != nil {
		return r, siege.ErrFailed
	}
	ask := siege.RegistrationRequest{
		InGuild: true, IsGuildMaster: g.LeaderID == characterID, GuildLevel: g.Level, GuildMembers: len(g.Members),
		EnoughGold: r.AsUnion || c.Gold >= def.RequestFee, AlreadyApplied: mine != nil,
	}
	holdersUnion := false
	for _, f := range all {
		ask.AlreadyOwnsFortress = ask.AlreadyOwnsFortress || f.Holder() == g.ID
		if f.ID == r.Fortress && f.Holder() != 0 {
			holdersUnion = unionOfGuild(ctx, f.Holder()).Has(g.ID)
		}
	}
	// The holder's union defends beside it, everybody else signs up alone.
	ask.AllianceMatches = holdersUnion == r.AsUnion
	if code := siege.CheckRegistration(ask); code != 0 {
		return r, uint16(code)
	}
	err = txn.For(rt.store, rt.chars).Run(ctx, func(ctx context.Context) error {
		if err := rt.store.AddRequest(ctx, r); err != nil || r.AsUnion {
			return err
		}
		return rt.chars.DeductGold(ctx, characterID, def.RequestFee)
	})
	switch {
	case errors.Is(err, siege.ErrRequested):
		return r, siege.ErrAlreadyApplied
	case errors.Is(err, character.ErrInsufficientGold):
		return r, siege.ErrNotEnoughMoney
	case err != nil:
		slog.Warn("fortress: signing up", "fortress", r.Fortress, "guild_id", g.ID, "err", err)
		return r, siege.ErrFailed
	}
	return r, 0
}

// withdraw takes guild g's sign-up for fortress id back (READ s:0x633c40). The
// fee is not returned: the original's removal touches no gold.
func (rt *fortressRuntime) withdraw(ctx context.Context, g *guild.Guild, characterID int64, npcCode string, id int64) (siege.Request, uint16) {
	none := siege.Request{}
	if fortressPeriods()&siege.PeriodRequest == 0 {
		return none, siege.ErrRequestClosed
	}
	f, err := rt.store.Get(ctx, id)
	switch {
	case err != nil:
		return none, siege.ErrNotFound
	case !siege.OfficialServes(npcCode, id):
		return none, siege.ErrWithdrawElsewhere
	case g == nil:
		return none, siege.ErrNotInGuild
	case g.LeaderID != characterID:
		return none, siege.ErrOnlyGuildMaster
	case f.Holder() == g.ID:
		return none, siege.ErrAlreadyPossessFort
	}
	r, err := rt.requestOf(ctx, g.ID)
	switch {
	case err != nil:
		return none, siege.ErrFailed
	case r == nil:
		return none, siege.ErrNoRequest
	case r.Fortress != id:
		return none, siege.ErrNotFound
	}
	if err := rt.store.RemoveRequest(ctx, g.ID); errors.Is(err, siege.ErrNotRequested) {
		return none, siege.ErrNoRequest
	} else if err != nil {
		slog.Warn("fortress: withdrawing", "fortress", id, "guild_id", g.ID, "err", err)
		return none, siege.ErrFailed
	}
	return *r, 0
}
