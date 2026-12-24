package session

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The guards a tablet calls (round 1064): a monster of the guild's, which fights
// whoever on the ground is neither of that guild nor of its union (READ
// s:0x52caf0) for 20 minutes at most.

type fortressGuard struct {
	fortress, guild int64
	name            string
	until           time.Time // zero for a posted one, which stays

	saved   int64 // a posted one's row
	savedHP int
}

func (g *fortressGuard) posted() bool { return g.until.IsZero() }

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

// postedTactics are a posted guard's (round 1065). OURS too, but that one line
// of them stands guard and the other walks a patrol is said by their items.
var (
	defenceTactics = combat.Tactics{SightRange: 300, TraceData: 300, RoamRadius: 20}
	patrolTactics  = combat.Tactics{SightRange: 300, TraceData: 700, RoamRadius: 300}
)

func postedTactics(code string) combat.Tactics {
	if strings.HasSuffix(siege.LineOf(code), "_02") {
		return patrolTactics
	}
	return defenceTactics
}

// postGuard stands a new guard for as long as it lives.
func (f *fortressField) postGuard(ctx context.Context, fortress int64, g *guild.Guild, spec *combat.MinionSpec, zone string, pos world.Position) uint16 {
	rt := fortressRT.Load()
	if rt == nil || rt.store == nil {
		return siege.ErrUseWrongFort
	}
	most, _ := siege.Limits(fortress)
	f.mu.Lock()
	n := 0
	for _, v := range f.guards {
		if v.fortress == fortress && v.posted() {
			n++
		}
	}
	f.mu.Unlock()
	if n >= most {
		return siege.ErrUseTooMany
	}
	row := siege.Posted{Fortress: fortress, Guild: g.ID, Code: spec.Species.CodeName, Zone: zone, X: pos.X, Y: pos.Y, Z: pos.Z}
	id, err := rt.store.AddGuard(ctx, row)
	if err != nil {
		slog.Error("fortress: posting a guard", "fortress", fortress, "guild_id", g.ID, "err", err)
		return siege.ErrUseWrongFort
	}
	row.ID = id
	m := f.standGuard(row, g.Name, spec)
	f.tellGuards()
	BroadcastMonsterSpawned(f.hub, f.monsters, m.ID)
	slog.Info("fortress: guard posted", "fortress", fortress, "guild_id", g.ID, "monster", m.ID, "code", m.CodeName)
	return 0
}

func (f *fortressField) standGuard(row siege.Posted, guildName string, spec *combat.MinionSpec) *combat.Monster {
	tactics := postedTactics(row.Code)
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.monsters.SpawnHatched(row.Zone, spec.Species, row.X, row.Y, row.Z, spec.MaxHP, spec.Defense, spec.Attack, 0,
		combat.Hatch{HomeX: row.X, HomeZ: row.Z, Tactics: &tactics, HasHeight: true, HP: row.HP})
	f.guards[m.ID] = &fortressGuard{fortress: row.Fortress, guild: row.Guild, name: guildName, saved: row.ID, savedHP: m.HP}
	f.countGuards()
	return m
}

// loadFortressGuards stands the posted guards again at the server's start.
func loadFortressGuards(ctx context.Context) {
	f, rt, box := fortressStanding.Load(), fortressRT.Load(), guildPlateStore.Load()
	if f == nil || rt == nil || rt.store == nil || box == nil {
		return
	}
	rows, err := rt.store.Guards(ctx)
	if err != nil {
		slog.Error("fortress: reading the posted guards", "err", err)
		return
	}
	for _, row := range rows {
		spec := calledSpec(&fortressGuardSpecs, row.Code)
		if spec == nil {
			slog.Warn("fortress: a posted guard's row is not there", "fortress", row.Fortress, "code", row.Code)
			continue
		}
		g, err := box.s.Get(ctx, row.Guild)
		if errors.Is(err, guild.ErrGuildNotFound) || err == nil && g == nil {
			_ = rt.store.RemoveGuard(ctx, row.ID)
			continue
		}
		name := ""
		if g != nil {
			name = g.Name
		}
		f.standGuard(row, name, spec)
	}
	if len(rows) > 0 {
		slog.Info("fortress: posted guards stand", "guards", guardsOut.Load())
	}
}

// guardHPStep is how much a posted guard's health changes before it is kept
// (READ s:0x4cd290).
const guardHPStep = 100

// keepGuards keeps the posted guards' health.
func (f *fortressField) keepGuards(ctx context.Context) {
	rt := fortressRT.Load()
	if rt == nil || rt.store == nil || guardsOut.Load() == 0 {
		return
	}
	changed := map[int64]int{}
	f.mu.Lock()
	for id, g := range f.guards {
		if !g.posted() {
			continue
		}
		if m, ok := f.monsters.Get(id); ok && m.HP > 0 && (m.HP-g.savedHP > guardHPStep || g.savedHP-m.HP > guardHPStep) {
			g.savedHP = m.HP
			changed[g.saved] = m.HP
		}
	}
	f.mu.Unlock()
	for id, hp := range changed {
		if err := rt.store.SetGuardHP(ctx, id, hp); err != nil {
			slog.Error("fortress: keeping a guard's health", "err", err)
		}
	}
}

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
	war := fortressPeriods()&siege.PeriodWar != 0
	switch {
	case mine != nil && mine.ID == g.guild:
		return siege.ErrCannotAttackGuild
	case mine != nil && guildsAllied(mine.ID, g.guild):
		return siege.ErrCannotAttackAlly
	case !war && pkStateOf(characterID) == pvp.StateNeutral:
		// In peace a guard and a murderer or an assaulter are enemies, nobody
		// else (READ s:0x52c6a0, s:0x52caf0).
		return siege.ErrOnlyDuringWar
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
	var rows []int64
	f.mu.Lock()
	for _, id := range ids {
		if g := f.guards[id]; g != nil && g.posted() {
			rows = append(rows, g.saved)
		}
		delete(f.guards, id)
	}
	f.countGuards()
	f.mu.Unlock()
	if rt := fortressRT.Load(); rt != nil && rt.store != nil {
		for _, id := range rows {
			if err := rt.store.RemoveGuard(context.Background(), id); err != nil {
				slog.Error("fortress: a posted guard's row stays", "err", err)
			}
		}
	}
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
