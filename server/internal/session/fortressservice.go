package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The blessings and the Cave of Discipline a fortress's manager offers
// (round 1067, docs/protocol/siege.md).

// timedJobBlessing is a blessing's wait, kept across a relog (OURS number); Ref
// is the skill.
const timedJobBlessing = 0x60

// openCave is a fortress's cave while it stands.
type openCave struct {
	w *gameworld.World
	// paid are the characters who may come back in for nothing.
	paid map[int64]bool
}

type fortressCaves struct {
	mu   sync.Mutex
	open map[int64]*openCave // by fortress
}

// of is id's open cave, nil for none. mu is held.
func (c *fortressCaves) of(id int64) *openCave {
	if o := c.open[id]; o != nil && !o.w.Closed() {
		return o
	}
	return nil
}

// holders tells whether characterID is of the guild that holds f or of its
// union, with that character's guild.
func holders(ctx context.Context, f siege.Fortress, characterID int64) (*guild.Guild, uint16) {
	g := guildOfCharacter(ctx, characterID)
	switch {
	case f.Holder() == 0:
		return g, siege.ErrNotOwner
	case g == nil:
		return nil, siege.ErrNotInGuild
	case g.ID != f.Holder() && !guildsAllied(g.ID, f.Holder()):
		return g, siege.ErrNotHolders
	}
	return g, 0
}

// mayCommand reports the guild's master, commander, deputy or administrator.
func mayCommand(g *guild.Guild, characterID int64) bool {
	return positioned(g, characterID, siege.MayOperate)
}

// positioned reports the guild's master or a member whose position may.
func positioned(g *guild.Guild, characterID int64, may func(uint8) bool) bool {
	if characterID == g.LeaderID {
		return true
	}
	for _, m := range g.Members {
		if m.CharacterID == characterID && may(m.SiegeAuthority) {
			return true
		}
	}
	return false
}

// charge takes gold from the character and points from its guild, or neither;
// it answers how to give both back.
func (rt *fortressRuntime) charge(ctx context.Context, g *guild.Guild, characterID, gold, gp int64, kind uint8) (undo func(), code uint16) {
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
	after, err := spender.SpendPoints(ctx, g.LeaderID, gp, func() error { return rt.chars.DeductGold(ctx, characterID, gold) })
	switch {
	case errors.Is(err, guild.ErrGuildStoreLackGP):
		return nil, siege.ErrNotEnoughGP
	case errors.Is(err, character.ErrInsufficientGold):
		return nil, siege.ErrNotEnoughMoney
	case err != nil:
		slog.Warn("fortress: charging", "guild_id", g.ID, "character_id", characterID, "gold", gold, "gp", gp, "err", err)
		return nil, siege.ErrFailed
	}
	tell := func(g *guild.Guild) {
		d.toMembers(g, guild.OpUpdate, guild.EncodeGuildFields(guild.GuildFieldGP, g), 0)
		tellGold(ctx, rt.chars, rt.hub, characterID, false)
	}
	tell(after)
	logGPUse(ctx, d.guilds, g.ID, c.Name, gp, kind)
	return func() {
		back, err := spender.SpendPoints(ctx, g.LeaderID, -gp, func() error { return rt.chars.AddGold(ctx, characterID, gold) })
		if err != nil {
			slog.Error("fortress: giving a charge back", "guild_id", g.ID, "character_id", characterID, "gold", gold, "gp", gp, "err", err)
			return
		}
		tell(back)
	}, 0
}

// bless serves CmdBless in the order of the original's tests (READ s:0x62fe70).
// It answers 0 when the blessing is on.
func (rt *fortressRuntime) bless(ctx context.Context, sess *gateway.Session, e world.Entity, id int64, body []byte) uint16 {
	if len(body) < 4 {
		return siege.ErrFailed
	}
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		return siege.ErrNotFound
	}
	g, code := holders(ctx, f, e.CharacterID)
	if code != 0 {
		return code
	}
	field, refs := fortressStanding.Load(), skillJobRefs.Load()
	if field == nil || refs == nil {
		return siege.ErrFailed
	}
	b, ok := field.blessings[int64(binary.LittleEndian.Uint32(body))]
	switch {
	case !ok:
		return siege.ErrBlessingUnknown
	case b.Fortress != id:
		return siege.ErrNotFound
	}
	row, err := refs.r.GetSkill(ctx, b.Skill)
	if err != nil || row == nil || row.DuraMs <= 0 {
		slog.Warn("fortress: a blessing without its skill", "blessing", b.ID, "skill", b.Skill, "err", err)
		return siege.ErrBlessingFailed
	}
	l := buffLock(e.CharacterID)
	l.Lock()
	defer l.Unlock()
	now := time.Now()
	timed := gameWorldDeps().Timed
	if timed != nil {
		jobs, err := timed.List(ctx, e.CharacterID)
		if err != nil {
			slog.Warn("fortress: reading a blessing's wait", "character_id", e.CharacterID, "err", err)
			return siege.ErrBlessingFailed
		}
		for _, j := range jobs {
			if j.Type == timedJobBlessing && j.Ref == b.Skill && now.Before(j.End) {
				return siege.ErrBlessingWait
			}
		}
	}
	if hasBuffOf(e.CharacterID, row.ID) || buffBooks.CheckOverlap(e.CharacterID, buffSpec(row, e.CharacterID)) != buff.NotRefused {
		return siege.ErrBlessed
	}
	undo, code := rt.charge(ctx, g, e.CharacterID, b.Gold, b.GP, guild.GPUseFortressBuff)
	if code != 0 {
		return code
	}
	lasts := time.Duration(row.DuraMs) * time.Millisecond
	if !startSkillJobLocked(ctx, rt.hub.For(sess), row, lasts, e.CharacterID, 0, now) {
		undo()
		return siege.ErrBlessingFailed
	}
	if timed != nil && row.ReuseDelayMs > 0 {
		if err := timed.Put(ctx, timedjob.Job{CharID: e.CharacterID, Type: timedJobBlessing, Ref: b.Skill, Start: now,
			End: now.Add(time.Duration(row.ReuseDelayMs) * time.Millisecond)}); err != nil {
			slog.Warn("fortress: keeping a blessing's wait", "character_id", e.CharacterID, "err", err)
		}
	}
	slog.Info("fortress: blessed", "fortress", id, "blessing", b.ID, "skill", b.Skill, "character_id", e.CharacterID, "guild_id", g.ID,
		"gold", b.Gold, "gp", b.GP, "lasts", lasts)
	return 0
}

// cave serves CmdCaveInfo, CmdCaveOpen and CmdCaveEnter. An entry that worked
// has no answer.
func (rt *fortressRuntime) cave(ctx context.Context, sess *gateway.Session, e world.Entity, cmd byte, id int64) ([]byte, uint16) {
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		return nil, siege.ErrNotFound
	}
	g, code := holders(ctx, f, e.CharacterID)
	if code != 0 {
		return nil, code
	}
	field, worlds := fortressStanding.Load(), GameWorlds()
	if field == nil || worlds == nil {
		return nil, siege.ErrCaveUnknown
	}
	row, ok := field.caves[id]
	if !ok || worlds.Ref().World(row.World) == nil {
		return nil, siege.ErrCaveUnknown
	}
	now := fortressNow()
	c := &rt.caves
	c.mu.Lock()
	defer c.mu.Unlock()
	open := c.of(id)
	switch cmd {
	case siege.CmdCaveInfo:
		if open == nil {
			return siege.EncodeCaveInfo(f.CavesToday(now), false, 0, false), 0
		}
		return siege.EncodeCaveInfo(f.CavesToday(now), true, len(open.w.Members()), open.paid[e.CharacterID]), 0
	case siege.CmdCaveOpen:
		switch {
		case g.ID != f.Holder():
			return nil, siege.ErrNotOwner
		case !mayCommand(g, e.CharacterID):
			return nil, siege.ErrCaveRank
		case open != nil:
			return nil, siege.ErrCaveOpen
		case row.PerDay > 0 && f.CavesToday(now) >= row.PerDay:
			return nil, siege.ErrCaveSpent
		case fortressTimes.Load().CavesShut(now):
			return nil, siege.ErrCaveNotNow
		}
		w, err := worlds.OpenEvent(ctx, row.World, worlds.Ref().World(row.World).Duration, 0)
		if err != nil {
			slog.Warn("fortress: opening the cave", "fortress", id, "world", row.World, "err", err)
			return nil, siege.ErrCaveOpenFailed
		}
		if c.open == nil {
			c.open = map[int64]*openCave{}
		}
		c.open[id] = &openCave{w: w, paid: map[int64]bool{}}
		used := f.CavesToday(now) + 1
		if err := rt.store.SetCaves(ctx, id, used, now); err != nil {
			slog.Error("fortress: counting the cave", "fortress", id, "err", err)
		}
		slog.Info("fortress: cave opened", "fortress", id, "guild_id", g.ID, "character_id", e.CharacterID, "today", used, "layer", w.ID.Layer)
		tellUnion(ctx, f.Holder(), siege.EncodeInfoOf(siege.InfoCaveOpened, id))
		return []byte{cmd, 1}, 0
	}
	switch {
	case open == nil:
		return nil, siege.ErrCaveShut
	case fortressTimes.Load().CavesShut(now):
		return nil, siege.ErrCaveNotNow
	}
	en := entrantOf(ctx, e, false, now)
	if e.Life != world.LifeAlive || en.JobSuit || en.Riding || en.TradeCOS || en.Voucher || en.Busy {
		return nil, siege.ErrCaveUnfit
	}
	switch gameworld.CanEnter(open.w, en, now) {
	case 0:
	case gameworld.CodeMaxUsers:
		return nil, siege.ErrCaveFull
	default:
		return nil, siege.ErrCaveUnfit
	}
	undo := func() {}
	if !open.paid[e.CharacterID] {
		if undo, code = rt.charge(ctx, g, e.CharacterID, row.Gold, row.GP, guild.GPUseFortressDungeon); code != 0 {
			return nil, code
		}
	}
	if err := EnterInstance(ctx, sess, open.w, "fortress cave"); err != nil {
		slog.Warn("fortress: entering the cave", "fortress", id, "character_id", e.CharacterID, "err", err)
		undo()
		return nil, siege.ErrCaveEnterFailed
	}
	again := open.paid[e.CharacterID]
	open.paid[e.CharacterID] = true
	slog.Info("fortress: cave entered", "fortress", id, "character_id", e.CharacterID, "guild_id", g.ID, "again", again)
	return nil, 0
}

// leaveCave takes who asks at the cave's exit back to where they came from.
// OURS: whoever is inside may, also one who left the guild there.
func (rt *fortressRuntime) leaveCave(ctx context.Context, sess *gateway.Session, e world.Entity) uint16 {
	hub := sessionHub(sess)
	if instanceOf(hub) == nil || e.Life != world.LifeAlive {
		return siege.ErrFailed
	}
	if err := returnFromInstance(ctx, sess, hub, "fortress cave"); err != nil {
		slog.Warn("fortress: leaving the cave", "character_id", e.CharacterID, "err", err)
		return siege.ErrFailed
	}
	return 0
}

// caveClosed tells the holder's guild and union that their cave is gone.
func caveClosed(w *gameworld.World) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	c := &rt.caves
	var id int64
	c.mu.Lock()
	for fortress, o := range c.open {
		if o.w == w {
			id = fortress
			delete(c.open, fortress)
		}
	}
	c.mu.Unlock()
	if id == 0 {
		return
	}
	ctx := context.Background()
	f, err := rt.store.Get(ctx, id)
	if err != nil {
		slog.Warn("fortress: a cave's end", "fortress", id, "err", err)
		return
	}
	slog.Info("fortress: cave closed", "fortress", id)
	tellUnion(ctx, f.Holder(), siege.EncodeInfoOf(siege.InfoCaveClosed, id))
}

// tellUnion sends news to a guild and the others of its union.
func tellUnion(ctx context.Context, guildID int64, news []byte) {
	d := guildOps.Load()
	if d == nil || guildID == 0 {
		return
	}
	ids := []int64{guildID}
	if u := unionOfGuild(ctx, guildID); u != nil {
		for _, id := range u.Slots {
			if id != 0 && id != guildID {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		if g, err := d.guilds.Get(ctx, id); err == nil && g != nil {
			d.toMembers(g, siege.OpInfo, news, 0)
		}
	}
}

// answerService serves the manager's blessings and cave.
func (rt *fortressRuntime) answerService(ctx context.Context, sess *gateway.Session, e world.Entity, cmd byte, id int64, body []byte) {
	var done []byte
	var code uint16
	if cmd == siege.CmdBless {
		done, code = []byte{cmd, 1}, rt.bless(ctx, sess, e, id, body)
	} else {
		done, code = rt.cave(ctx, sess, e, cmd, id)
	}
	if code != 0 {
		done = siege.EncodeRefusal(cmd, code)
	}
	if done != nil {
		_ = sess.Send(&proto.Packet{Opcode: siege.ResponseOpcode, Data: done})
	}
}
