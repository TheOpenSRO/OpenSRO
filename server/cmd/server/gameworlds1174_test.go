package main

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

// Round 1174: a world that caps its monsters at the service's level files no
// nest above it; any other world files both.
func TestServiceLevelCap(t *testing.T) {
	tab := synthSpeciesSkills(t, [][6]string{
		{"7401", "MOB_SYN_CAPPED", "0", "110", "1000", "1"},
		{"7402", "MOB_SYN_OVER", "0", "111", "1000", "1"},
	}, [][species.NumSkills]int64{{1}, {1}})
	lookup := func(id int64) (species.SkillRow, bool) { return species.SkillRow{ReuseMs: 3000, Range: 200}, id == 1 }
	const region = 32778
	db := nest.NewDB(map[int64]*nest.TacticsRow{1: {ID: 1, ObjID: 7401}, 2: {ID: 2, ObjID: 7402}},
		[]nest.NestRow{{ID: 1, HiveID: 1, TacticsID: 1, Region: region, MaxCount: 1}, {ID: 2, HiveID: 1, TacticsID: 2, Region: region, MaxCount: 1}},
		map[int64]*nest.HiveRow{1: {ID: 1, WorldID: 9}})
	b := &gameWorldBuild{logger: slog.Default(), db: db, table: tab, lookup: lookup}
	for _, c := range []struct {
		capped bool
		want   int
	}{{true, 1}, {false, 2}} {
		ref := &gameworld.WorldRef{ID: 9, Type: gameworld.TypeInstanced, MaxCount: 1, Config: gameworld.Config{ServiceLevelCap: c.capped}}
		mgr := gameworld.NewManager(gameworld.ManagerConfig{Ref: &gameworld.Ref{Worlds: map[uint16]*gameworld.WorldRef{9: ref}}})
		w, err := mgr.OpenEvent(context.Background(), 9, time.Minute, 0)
		if err != nil {
			t.Fatal(err)
		}
		b.build(w)
		if got := w.Nests().Nests(); got != c.want {
			t.Errorf("capped %v: %d nests, want %d", c.capped, got, c.want)
		}
		w.CloseManually()
	}
}
