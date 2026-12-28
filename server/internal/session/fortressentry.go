package session

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The ways into a fortress and out of it (round 1072, docs/protocol/siege.md
// "Coming and going").

// fortressOfPoint is the fortress whose world a teleport point is in, 0 for
// another point. That ground is part of the open world here.
func fortressOfPoint(p teleport.Point) int64 {
	if f := fortressStanding.Load(); f != nil && !inOpenWorld(p) {
		for id, w := range f.worlds {
			if w != nil && int(w.ID) == p.WorldID {
				return id
			}
		}
	}
	return 0
}

// comer is somebody on the way in, whose place on the ground is held.
type comer struct{ fortress, character, guild int64 }

// comeIn holds a place for c until done, and says who asked before and is
// still on the way. Whoever is gone from that list by then has arrived, so a
// count of the ground made after it misses nobody (round 1271).
func (f *fortressField) comeIn(c comer) (before []comer, done func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.coming {
		if o.fortress == c.fortress && o.character != c.character {
			before = append(before, o)
		}
	}
	if f.coming == nil {
		f.coming = map[uint64]comer{}
	}
	f.lastCome++
	n := f.lastCome
	f.coming[n] = c
	return before, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.coming, n)
	}
}

// enterFortress is why e may not go to a fortress's point, 0 when it may. Only
// the entrances ask, and only during its war (READ s:0x4f2fb0, s:0x61d3d0).
// Its place is held until done, which the caller calls once e has moved, or
// will not. The places are this process's: the entrances stand in the open
// world, so nobody comes in from another one.
func enterFortress(ctx context.Context, dest teleport.Point, e world.Entity) (code uint16, done func()) {
	done = func() {}
	id, f := fortressOfPoint(dest), fortressStanding.Load()
	if id == 0 || !strings.Contains(dest.Code, fortressGate) {
		return 0, done
	}
	if inJobMode(ctx, e.CharacterID) {
		return siege.ErrEntryJobSuit, done
	}
	guildID := guildIDOfCharacter(ctx, e.CharacterID)
	side, fighting := f.sideOfGuild(id, guildID)
	if !fighting {
		return 0, done
	}
	counted := false
	var defenders, attackers int
	sides := map[int64]siege.Side{} // by guild
	if side != siege.Outsider {
		var before []comer
		before, done = f.comeIn(comer{id, e.CharacterID, guildID})
		defer func() {
			if !counted || code != 0 { // a panic on its way out, or refused
				done()
			}
		}()
		guilds := map[int64]int64{} // by character, whoever has or will have a place
		for _, o := range before {
			guilds[o.character] = o.guild
		}
		for _, o := range f.hub.AllEntities() {
			if o.Session != nil && o.CharacterID != e.CharacterID && f.fortressAt(o.Zone, o.Pos) == id {
				if g := guildIDOfCharacter(ctx, o.CharacterID); g != 0 {
					guilds[o.CharacterID] = g
				}
			}
		}
		for _, g := range guilds {
			s, known := sides[g]
			if !known {
				s, _ = f.sideOfGuild(id, g)
				sides[g] = s
			}
			switch s {
			case siege.Defender:
				defenders++
			case siege.Attacker:
				attackers++
			}
		}
	}
	code = f.askBattle(id, guildID, defenders, attackers)
	counted = true
	return code, done
}

// askBattle asks the battle over a fortress whether a member of guild may come
// in, with so many inside.
func (f *fortressField) askBattle(fortress, guild int64, defenders, attackers int) uint16 {
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.battles[fortress]
	if b == nil {
		return 0
	}
	return b.Enter(guild, defenders, attackers, f.worlds[fortress].MaxUsers, time.Now())
}

// outside is one of the entrances in the open world that lead to a fortress
// (READ s:0x601c90).
func (f *fortressField) outside(fortress int64) (arrivalPlace, bool) {
	network, w := recallNetwork.Load(), f.worlds[fortress]
	if network == nil || w == nil {
		return arrivalPlace{}, false
	}
	var out []teleport.Point
	for _, inner := range network.PointsOfWorld(int(w.ID), fortressGate) {
		for _, l := range network.LinksFrom(inner.ID) {
			if p, ok := network.PointByID(l.To); ok && inOpenWorld(p) {
				out = append(out, p)
			}
		}
	}
	if len(out) == 0 {
		return arrivalPlace{}, false
	}
	zone, bucket, pos, frame, ok := teleportArrival(out[rand.IntN(len(out))])
	return arrivalPlace{zone, bucket, pos, frame}, ok
}

// town is the town gate the war's start and end send people to (READ
// s:0x601690, siegefortress.txt).
func (f *fortressField) town(fortress int64) (arrivalPlace, bool) {
	network := recallNetwork.Load()
	def, ok := siege.DefOf(fortress)
	if network == nil || !ok {
		return arrivalPlace{}, false
	}
	for _, p := range network.Points {
		if p.Code == def.Town && inOpenWorld(p) {
			zone, bucket, pos, frame, ok := teleportArrival(p)
			return arrivalPlace{zone, bucket, pos, frame}, ok
		}
	}
	return arrivalPlace{}, false
}

// clearance sends people off a fortress's ground once, at a time.
type clearance struct {
	fortress int64
	at       time.Time
	place    func(int64) (arrivalPlace, bool)
	stays    func(guildID int64) bool
	why      string
}

// clearAfterCapture shuts the attackers out: those inside go to the entrances
// (READ s:0x601400).
func (f *fortressField) clearAfterCapture(fortress int64) {
	now := time.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.battles[fortress]
	if b == nil {
		return
	}
	b.CloseEntry(now)
	f.clearances = append(f.clearances, clearance{fortress, now, f.outside, func(guildID int64) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		b := f.battles[fortress]
		return b == nil || b.SideOf(guildID) == siege.Defender
	}, "fortress war: captured"})
}

// clearAfterWar leaves the ground to its owner's guild (READ s:0x601306).
func (f *fortressField) clearAfterWar(owners map[int64]int64, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for fortress, owner := range owners {
		f.clearances = append(f.clearances, clearance{fortress, now.Add(siege.ClearWait), f.town,
			func(guildID int64) bool { return guildID != 0 && guildID == owner }, "fortress war: over"})
	}
}

// clearGround does the clearances that are due. The dead are left to their own
// return.
func (f *fortressField) clearGround(ctx context.Context, deps RegenDeps, now time.Time) {
	var due []clearance
	f.mu.Lock()
	kept := f.clearances[:0]
	for _, c := range f.clearances {
		if now.Before(c.at) {
			kept = append(kept, c)
		} else {
			due = append(due, c)
		}
	}
	f.clearances = kept
	f.mu.Unlock()
	for _, c := range due {
		for _, e := range f.hub.AllEntities() {
			if e.Session == nil || e.Life == world.LifeDead || f.fortressAt(e.Zone, e.Pos) != c.fortress {
				continue
			}
			if !c.stays(guildIDOfCharacter(ctx, e.CharacterID)) {
				f.sendOff(ctx, deps, e, c.fortress, c.place, c.why)
			}
		}
	}
}

// sendOff moves e off a fortress's ground.
func (f *fortressField) sendOff(ctx context.Context, deps RegenDeps, e world.Entity, fortress int64, place func(int64) (arrivalPlace, bool), why string) {
	rt := fortressRT.Load()
	at, ok := place(fortress)
	if rt == nil {
		return
	}
	var err error
	if ok {
		_, err = warpGuarded(ctx, e.Session, deps.Equipment, rt.chars, f.hub, deps.Berserk, at, "off a fortress's ground")
	} else {
		_, err = warpHome(ctx, e.Session, deps.Equipment, rt.chars, f.hub, deps.Berserk, "fortress war: no part in it")
	}
	if err != nil {
		slog.Warn("fortress: sending somebody out", "character_id", e.CharacterID, "why", why, "err", err)
		return
	}
	slog.Info("fortress: sent out", "fortress", fortress, "character_id", e.CharacterID, "why", why)
}

// warPart is the fortress whose war guildID has a part in, 0 for none.
func (f *fortressField) warPart(guildID int64) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, b := range f.battles {
		if b.SideOf(guildID) != siege.Outsider {
			return id
		}
	}
	return 0
}

// waits is a fortress's two waits, for the list.
func (f *fortressField) warWaits(fortress int64, now time.Time) (entry, seal time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b := f.battles[fortress]; b != nil {
		entry, seal = b.EntryLeft(now), b.SealLeft(now)
	}
	return entry, seal
}
