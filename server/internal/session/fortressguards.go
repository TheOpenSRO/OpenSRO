package session

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The guards a tablet calls (round 1064): a monster of the guild's, which fights
// whoever on the ground is neither of that guild nor of its union (READ
// s:0x52caf0) for 20 minutes at most.

type fortressGuard struct {
	fortress, guild int64
	name            string
	until           time.Time
}

type minionSpecs = atomic.Pointer[func(string) *combat.MinionSpec]

// The rows of the guards, by code, and of the monsters a scroll calls.
var fortressGuardSpecs, fortressScrollSpecs minionSpecs

// SetFortressGuards gives both.
func SetFortressGuards(guards, monsters func(string) *combat.MinionSpec) {
	fortressGuardSpecs.Store(&guards)
	fortressScrollSpecs.Store(&monsters)
}

func calledSpec(from *minionSpecs, code string) *combat.MinionSpec {
	if p := from.Load(); p != nil && *p != nil {
		return (*p)(code)
	}
	return nil
}

// guardTactics are the called guards' ways. OURS: the original's tactics row
// for them is not known; they see as far as their place's defence takes, and
// go back to it.
var guardTactics = combat.Tactics{SightRange: 300, TraceData: 500, RoamRadius: 60}

func (f *fortressField) callGuard(fortress int64, g *guild.Guild, spec *combat.MinionSpec, zone string, pos world.Position) uint16 {
	f.mu.Lock()
	if f.battles[fortress] == nil {
		f.mu.Unlock()
		return siege.ErrUseOnlyWar
	}
	tactics := guardTactics
	m := f.monsters.SpawnHatched(zone, spec.Species, pos.X, pos.Y, pos.Z, spec.MaxHP, spec.Defense, spec.Attack, 0,
		combat.Hatch{HomeX: pos.X, HomeZ: pos.Z, Tactics: &tactics, HasHeight: true})
	f.guards[m.ID] = &fortressGuard{fortress: fortress, guild: g.ID, name: g.Name, until: time.Now().Add(siege.GuardTime)}
	f.countGuards()
	f.mu.Unlock()
	f.tellGuards()
	BroadcastMonsterSpawned(f.hub, f.monsters, m.ID)
	slog.Info("fortress: guard called", "fortress", fortress, "guild_id", g.ID, "monster", m.ID, "code", m.CodeName)
	return 0
}

// guardsOut spares the monsters' every step the look at the guards while there
// are none.
var guardsOut atomic.Int64

func (f *fortressField) countGuards() { guardsOut.Store(int64(len(f.guards))) }

// guardOf is the called guard with a monster's id, nil for any other monster.
func guardOf(id int64) *fortressGuard {
	f := fortressStanding.Load()
	if f == nil || guardsOut.Load() == 0 {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.guards[id]
}

// guardStrikeCode is why characterID may not hit monster id for being a guard
// of its own people's, 0 when it may.
func guardStrikeCode(characterID, id int64) int {
	g := guardOf(id)
	if g == nil {
		return 0
	}
	mine := guildOfCharacter(context.Background(), characterID)
	switch {
	case mine == nil:
		return 0
	case mine.ID == g.guild:
		return siege.ErrCannotAttackGuild
	case guildsAllied(mine.ID, g.guild):
		return siege.ErrCannotAttackAlly
	}
	return 0
}

// guardMinds reports a character monster id goes for: anybody for a common
// monster, for a guard an enemy on its ground.
func guardMinds(id, characterID int64) bool {
	g := guardOf(id)
	if g == nil {
		return true
	}
	f := fortressStanding.Load()
	if f == nil {
		return true
	}
	e, ok := f.hub.EntityByCharacterID(characterID)
	return ok && f.fortressAt(e.Zone, e.Pos) == g.fortress && guardStrikeCode(characterID, id) == 0
}

// dismiss sends guards away.
func (f *fortressField) dismiss(ids []int64) {
	if len(ids) == 0 {
		return
	}
	a := monsterAIRuntime.Load()
	for _, id := range ids {
		if a == nil || !a.removeNow(id) {
			f.monsters.Remove(id)
		}
	}
	f.mu.Lock()
	for _, id := range ids {
		delete(f.guards, id)
	}
	f.countGuards()
	f.mu.Unlock()
	f.tellGuards()
}

func (f *fortressField) guardRows() []siege.GuardRow {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := make([]siege.GuardRow, 0, len(f.guards))
	for id, g := range f.guards {
		rows = append(rows, siege.GuardRow{ID: id, Guild: g.guild, Name: g.name})
	}
	slices.SortFunc(rows, func(a, b siege.GuardRow) int { return cmp.Compare(b.ID, a.ID) })
	return rows[:min(len(rows), 255)]
}

// tellGuards tells everybody whose the guards are.
func (f *fortressField) tellGuards() {
	data := siege.EncodeGuards(f.guardRows())
	for _, e := range f.hub.AllEntities() {
		if e.Session != nil {
			sendStall(e.Session, siege.OpInfo, data)
		}
	}
}

// sendGuards gives one player that list at its entry, when there are any.
func sendGuards(sess *gateway.Session) {
	if f := fortressStanding.Load(); f != nil && guardsOut.Load() > 0 {
		sendStall(sess, siege.OpInfo, siege.EncodeGuards(f.guardRows()))
	}
}
