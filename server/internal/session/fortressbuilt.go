package session

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What the guilds built and called in a war outlives a restart of the server
// (round 1073, docs/protocol/siege.md "The battle record").

// builtOn is what stands on a fortress's ground now. f.mu is held.
func (f *fortressField) builtOn(fortress int64) []siege.Built {
	var out []siege.Built
	for _, s := range f.structs {
		if s.fortress == fortress && (s.Kind == siege.Barricade && !s.gone || s.Kind == siege.Headquarters && s.Level > 0) {
			out = append(out, siege.Built{Kind: s.Kind, ID: s.ID, Guild: s.Guild, HP: s.HP})
		}
	}
	for _, s := range f.flags {
		if s.fortress == fortress {
			out = append(out, siege.Built{Kind: s.Kind, Code: s.codeName, Guild: s.Guild, HP: s.HP, Zone: s.zone,
				X: s.pos.X, Y: s.pos.Y, Z: s.pos.Z, Until: s.until.Unix()})
		}
	}
	ids := make([]int64, 0, len(f.guards))
	for id, g := range f.guards {
		if g.fortress == fortress && !g.posted() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		if m, ok := f.monsters.Get(id); ok && m.HP > 0 {
			g := f.guards[id]
			// Where it was called, not where a fight has taken it.
			out = append(out, siege.Built{Code: m.CodeName, Guild: g.guild, HP: m.HP, Zone: m.Zone,
				X: g.home.X, Y: g.home.Y, Z: g.home.Z, Until: g.until.Unix()})
		}
	}
	return out
}

// rebuild stands what a running war had before the server went down. The time
// of flags and guards has run on.
func (f *fortressField) rebuild(ctx context.Context, fortress int64) {
	rt, box := fortressRT.Load(), guildPlateStore.Load()
	if rt == nil || rt.store == nil || box == nil {
		return
	}
	all, err := rt.store.Built(ctx, fortress)
	if err != nil {
		slog.Error("fortress: reading what was built", "fortress", fortress, "err", err)
		return
	}
	now, n := time.Now(), 0
	for _, b := range all {
		g, err := box.s.Get(ctx, b.Guild)
		timed := b.Kind == 0 || b.Kind == siege.Flag
		if err != nil || g == nil || b.HP <= 0 || timed && !now.Before(b.Ends()) {
			continue
		}
		pos := world.Position{X: b.X, Y: b.Y, Z: b.Z}
		f.mu.Lock()
		switch b.Kind {
		case 0:
			spec := calledSpec(&fortressGuardSpecs, b.Code)
			if spec == nil {
				spec = calledSpec(&fortressScrollSpecs, b.Code)
			}
			if spec != nil {
				f.standCalled(fortress, g, spec, b.Zone, pos, b.Ends(), b.HP)
				n++
			}
		case siege.Flag:
			if o, ok := f.objects[b.Code]; ok {
				region, x, z := regionLocalOf(b.Zone, pos)
				s := f.standFlag(fortress, g, o, b.Zone, pos, gameworld.ZonePlace{Region: region, X: x, Y: pos.Y, Z: z}, b.Ends())
				f.setBuiltHP(s, b.HP)
				n++
			}
		default:
			for _, s := range f.structs {
				if s.fortress == fortress && s.ID == b.ID && s.Kind == b.Kind && f.battles[fortress] != nil && (s.gone || s.Kind == siege.Headquarters && s.Level == 0) {
					f.raise(f.battles[fortress], g, s)
					f.setBuiltHP(s, b.HP)
					n++
				}
			}
		}
		f.mu.Unlock()
	}
	if len(all) > 0 {
		slog.Info("fortress: what the guilds built stands again", "fortress", fortress, "things", n, "of", len(all))
	}
}

// setBuiltHP gives a thing that stands again its health. f.mu is held.
func (f *fortressField) setBuiltHP(s *fortressStruct, hp int) {
	s.HP = min(hp, s.MaxHP)
	f.monsters.SetStructureHP(int64(s.uid), s.HP, s.MaxHP)
}

// standCalled stands a called guard. f.mu is held.
func (f *fortressField) standCalled(fortress int64, g *guild.Guild, spec *combat.MinionSpec, zone string, pos world.Position, until time.Time, hp int) *combat.Monster {
	tactics := guardTactics
	m := f.monsters.SpawnHatched(zone, spec.Species, pos.X, pos.Y, pos.Z, spec.MaxHP, spec.Defense, spec.Attack, 0,
		combat.Hatch{HomeX: pos.X, HomeZ: pos.Z, Tactics: &tactics, HasHeight: true, HP: hp})
	f.guards[m.ID] = &fortressGuard{fortress: fortress, guild: g.ID, name: g.Name, until: until, home: pos}
	f.countGuards()
	return m
}
