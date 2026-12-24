package session

import (
	"context"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1058: fighting on a fortress's ground during its war, and the battle
// ranks (docs/protocol/siege.md, "The battle").

// fortressFoes is whether two characters on one fighting fortress's ground are
// enemies. READ c:0x998280: all but one's own guild and union are, two
// attacking guilds too. in is false off such ground and for one without a
// guild, whom the ordinary rules judge.
func fortressFoes(ctx context.Context, a, b world.Entity) (foes, in bool) {
	f := fortressStanding.Load()
	if f == nil {
		return false, false
	}
	fortress := f.fightingAt(a)
	if fortress == 0 || f.fightingAt(b) != fortress {
		return false, false
	}
	ga, gb := guildOfCharacter(ctx, a.CharacterID), guildOfCharacter(ctx, b.CharacterID)
	if ga == nil || gb == nil {
		return false, false
	}
	return ga.ID != gb.ID && !guildsAllied(ga.ID, gb.ID), true
}

// fightingAt is the fortress on whose ground e is while its war is on, else 0.
func (f *fortressField) fightingAt(e world.Entity) int64 {
	f.mu.Lock()
	quiet := len(f.battles) == 0
	f.mu.Unlock()
	if quiet {
		return 0
	}
	id := f.fortressAt(e.Zone, e.Pos)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.battles[id] == nil {
		return 0
	}
	return id
}

// fortressDeath reports a character on a fighting fortress's ground (READ
// s:0x4e6590: cause 6, before any other and whoever the killer is).
func fortressDeath(hub *world.Hub, characterID int64) bool {
	f := fortressStanding.Load()
	if f == nil || hub == nil || f.hub != hub {
		return false
	}
	e, ok := hub.EntityByCharacterID(characterID)
	return ok && f.fightingAt(e) != 0
}

// groundAttack is the attack rule of a place that has one of its own: a match
// of an event, else a fortress at war. ok is false anywhere else.
func groundAttack(ctx context.Context, d combatDeps, a, t world.Entity) (code uint16, ok bool) {
	if code, in := eventAttack(a.CharacterID, t.CharacterID); in {
		return code, true
	}
	foes, in := fortressFoes(ctx, a, t)
	switch {
	case !in:
		return 0, false
	case !foes:
		return siege.ErrCannotAttackAlly, true
	}
	if d.parties != nil {
		if p, ok := d.parties.Get(a.CharacterID); ok && p != nil && p.Has(t.CharacterID) {
			return jobs.ErrPartyMember, true
		}
	}
	if gateBetween(a.Zone, a.Pos, t.Pos, 0) {
		return jobs.ErrPathBlocked, true
	}
	return 0, true
}

// fortressRankReach is how near a member of the killer's party must be for the
// kill to count for it too (READ s:0x61f3c0, 0xb45c68).
const fortressRankReach = 1000.0

// fortressKill counts a kill on a fortress's ground: the death for the dead, the
// kill for the killer and for its party nearby (READ s:0x61f2d0, s:0x61f580).
func fortressKill(ctx context.Context, d combatDeps, killer, dead world.Entity) {
	f := fortressStanding.Load()
	if f == nil || d.hub == nil {
		return
	}
	fortress := f.fightingAt(killer)
	if fortress == 0 {
		return
	}
	f.countDeath(ctx, fortress, dead)
	f.countKill(ctx, fortress, killer)
	if d.parties == nil {
		return
	}
	p, ok := d.parties.Get(killer.CharacterID)
	if !ok || p == nil {
		return
	}
	for _, m := range p.Members {
		e, ok := d.hub.EntityByCharacterID(m.CharacterID)
		if ok && e.CharacterID != killer.CharacterID && e.Zone == killer.Zone && e.Life != world.LifeDead &&
			groundDistance(e.Pos, killer.Pos) <= fortressRankReach && f.fightingAt(e) == fortress {
			f.countKill(ctx, fortress, e)
		}
	}
}

func (f *fortressField) countDeath(ctx context.Context, fortress int64, e world.Entity) {
	f.mu.Lock()
	b := f.battles[fortress]
	if b == nil {
		f.mu.Unlock()
		return
	}
	b.Die(e.CharacterID)
	r, _ := b.Record(e.CharacterID)
	f.mu.Unlock()
	keepRecord(ctx, e, r)
}

// keepRecord stores a record and shows it to its character.
func keepRecord(ctx context.Context, e world.Entity, r siege.Record) {
	if rt := fortressRT.Load(); rt != nil {
		if err := rt.store.SaveRecord(ctx, r); err != nil {
			slog.Error("fortress: keeping a record", "fortress", r.Fortress, "character_id", r.Character, "err", err)
		}
	}
	if e.Session != nil {
		sendToPeer(e.Session, &proto.Packet{Opcode: siege.OpInfo, Data: r.Encode()})
	}
}

// sendRecords tells one who enters the world its records in the running wars
// (READ s:0x4df9e0).
func sendRecords(sess *gateway.Session, characterID int64) {
	f := fortressStanding.Load()
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.battles {
		if r, ok := b.Record(characterID); ok {
			sendStall(sess, siege.OpInfo, r.Encode())
		}
	}
}

func (f *fortressField) countKill(ctx context.Context, fortress int64, e world.Entity) {
	f.mu.Lock()
	b := f.battles[fortress]
	if b == nil {
		f.mu.Unlock()
		return
	}
	rank, up := b.Kill(e.CharacterID, f.ranks)
	r, _ := b.Record(e.CharacterID)
	f.mu.Unlock()
	keepRecord(ctx, e, r)
	if !up {
		return
	}
	slog.Info("fortress: battle rank", "fortress", fortress, "character_id", e.CharacterID, "rank", rank)
	f.wearRank(ctx, e.CharacterID, rank)
	if rank < len(f.ranks) {
		if e.Session != nil {
			sendToPeer(e.Session, &proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeRank(rank)})
		}
		return
	}
	// The last rank is news for the guild and its union.
	if g := guildOfCharacter(ctx, e.CharacterID); g != nil {
		tellUnion(ctx, g.ID, siege.EncodeTopRank(e.Name, rank))
	}
}

// wearRank puts rank's buff on a character in the place of the last one's.
func (f *fortressField) wearRank(ctx context.Context, characterID int64, rank int) {
	h := skillJobRefs.Load()
	if h == nil || rank < 1 || rank > len(f.ranks) {
		return
	}
	row, err := h.r.GetSkill(ctx, f.ranks[rank-1].Skill)
	if err != nil || row == nil {
		slog.Warn("fortress: a battle rank without its buff", "rank", rank, "skill", f.ranks[rank-1].Skill, "err", err)
		return
	}
	l := buffLock(characterID)
	l.Lock()
	defer l.Unlock()
	f.dropRanksLocked(characterID)
	startBuffOnLocked(f.hub, row, characterID, characterID, time.Now())
}

// dropOldRanks takes the last war's buffs from everybody on a fortress's ground
// as a new war starts (READ s:0x60128b, s:0x6204e0).
func (f *fortressField) dropOldRanks() {
	for _, e := range f.hub.AllEntities() {
		if e.Session == nil || f.fortressAt(e.Zone, e.Pos) == 0 {
			continue
		}
		l := buffLock(e.CharacterID)
		l.Lock()
		f.dropRanksLocked(e.CharacterID)
		l.Unlock()
	}
}

// dropRanksLocked ends every rank's buff. The caller holds buffLock.
func (f *fortressField) dropRanksLocked(characterID int64) {
	ended, sp := buffBooks.EndWhere(characterID, func(r buff.Record) bool {
		for _, k := range f.ranks {
			if r.SkillID == k.Skill {
				return true
			}
		}
		return false
	})
	if len(ended) > 0 {
		broadcastBuffEnd(zoneOf(f.hub, characterID), characterID, ended, sp)
	}
}
