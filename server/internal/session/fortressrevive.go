package session

import (
	"context"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What a fortress's war does to the dead and to the guilds in it (round 1058).

// The seconds a death on a fighting fortress's ground lasts (READ s:0x52cdb0,
// the counter set to 180 by the death; s:0x50fee0, the wish to come back is
// passed over while it is above 165; s:0x52d9b0, at 0 the character is sent to
// its return point and revived). OURS: counted on the ground alone.
const (
	fortressDeadSeconds   = 180
	fortressReviveSeconds = 15
	reviveRefusedFortress = "you can resurrect 15 seconds after death during the fortress war"
)

// countDead counts one second for everybody dead on fighting ground and gives
// the characters whose time is up.
func (f *fortressField) countDead(entities []world.Entity) (due []world.Entity) {
	lying := map[int64]int{}
	for _, e := range entities {
		if e.Session == nil || e.Life != world.LifeDead || f.fightingAt(e) == 0 {
			continue
		}
		f.mu.Lock()
		n := f.lying[e.CharacterID] + 1
		f.mu.Unlock()
		lying[e.CharacterID] = n
		if n >= fortressDeadSeconds {
			due = append(due, e)
		}
	}
	f.mu.Lock()
	f.lying = lying
	f.mu.Unlock()
	return due
}

// mustLie reports a character whose wish to come back is too early.
func (f *fortressField) mustLie(e world.Entity) bool {
	if f == nil || f.fightingAt(e) == 0 {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lying[e.CharacterID] < fortressReviveSeconds
}

// reviveFortressDead revives everybody whose time is up.
func reviveFortressDead(ctx context.Context, deps RegenDeps) {
	f, rt := fortressStanding.Load(), fortressRT.Load()
	if f == nil || rt == nil {
		return
	}
	for _, e := range f.countDead(f.hub.AllEntities()) {
		c, mp, moved, err := reviveAtReturnPoint(ctx, e.Session, e.CharacterID, rt.chars, f.hub, deps)
		if err != nil || !moved {
			slog.Warn("fortress: reviving a dead fighter", "character_id", e.CharacterID, "moved", moved, "err", err)
			continue
		}
		endBerserk(f.hub.For(e.Session), deps.Berserk, e.CharacterID)
		_ = sendRevived(ctx, e.Session, c, mp, deps)
		slog.Info("fortress: revived at the end of its time", "character_id", e.CharacterID)
	}
}

// fortressForbidsScroll reports a return scroll used on fighting ground (READ
// s:0x4a0380, s:0x4a00c0).
func fortressForbidsScroll(hub *world.Hub, characterID int64) bool {
	return fortressDeath(hub, characterID)
}

// guildFrozen reports a guild that holds a fortress or signed up for one while
// the war is on: its members and its union stay as they are (READ s:0x635470,
// asked by s:0x514f10, s:0x515070, s:0x5151d0, s:0x5170b0, s:0x5171d0 and
// s:0x517250).
func guildFrozen(guildID int64) bool {
	f := fortressStanding.Load()
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, b := range f.battles {
		if b.HasPart(guildID) {
			return true
		}
	}
	return false
}

// fortressGrounds is the regions of every fortress's ground, for the client.
func fortressGrounds() []siege.Ground {
	f := fortressStanding.Load()
	if f == nil {
		return nil
	}
	var out []siege.Ground
	for id, w := range f.worlds {
		out = append(out, siege.Ground{Fortress: id, Regions: w.Regions})
	}
	return out
}
