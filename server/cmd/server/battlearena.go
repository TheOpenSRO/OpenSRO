package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
)

// arenaScheduleFile is the arena's rows of the schedule table, beside the
// other game world tables (docs/protocol/battle_arena.md, "Data").
const arenaScheduleFile = "arenaschedule.csv"

// startBattleArena opens the battle arena (round 1040): the schedule file and
// the teams' gates join what the caller filled in.
func startBattleArena(ctx context.Context, dir string, network *teleport.Table, levels *leveldata.Table, d session.ArenaDeps, logger *slog.Logger) error {
	f, err := os.Open(filepath.Join(dir, arenaScheduleFile))
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("no " + arenaScheduleFile)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if d.Schedule, err = arena.ReadSchedule(f); err != nil {
		return err
	}
	gates := map[string]gameworld.StartPos{}
	if network != nil {
		for _, p := range network.Points {
			gates[p.Code] = gameworld.StartPos{Region: uint16(p.Region), X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
	}
	d.Gates = func(code string) (gameworld.StartPos, bool) { p, ok := gates[code]; return p, ok }
	if levels != nil {
		d.SkillExp = func(level int) int64 { v, _ := levels.ExpUnit(level); return v }
	}
	if lookup, ok := d.Items.(interface {
		GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
	}); ok {
		if it, err := lookup.GetItemByCode(ctx, session.ArenaCoinCode); err == nil && it != nil {
			d.CoinID = it.ID
		}
	}
	if d.CoinID == 0 {
		logger.Warn("the arena pays no coins: no item " + session.ArenaCoinCode)
	}
	d.Logger = logger
	return session.StartBattleArena(ctx, d)
}

// arenaMonster stands one monster of the arena at its place, of the class its
// row names, hunting by its species' own tactics.
func (b *gameWorldBuild) arenaMonster(w *gameworld.World, p gameworld.WorldNPC, rank int) (int64, bool) {
	if b.table == nil {
		return 0, false
	}
	row, ok := b.table.ByCode(p.Code)
	if !ok {
		return 0, false
	}
	bucket, pos, ok := session.InstancePlace(w, p.Region, p.X, p.Y, p.Z)
	if !ok {
		return 0, false
	}
	spec, _ := specFromRow(monsterSpec{}, row, b.lookup)
	spec.Rarity = nest.ClampClassByLevel(nest.Class(rank), spec.Level).Rank()
	spec.Zone, spec.X, spec.Z = bucket, pos.X, pos.Z
	d := hatchDataOf(spec)
	h := combat.Hatch{HomeX: pos.X, HomeZ: pos.Z, HasHeight: true}
	if b.db != nil {
		h.Tactics = combatTactics(b.db.OwnTactics(row.ID), actorRoam)
	}
	m := w.Monsters.SpawnHatched(bucket, d.species, pos.X, session.SurfaceNear(bucket, pos.X, pos.Y, pos.Z), pos.Z, d.maxHP, d.defense, d.attack, d.gold, h)
	return m.ID, true
}
