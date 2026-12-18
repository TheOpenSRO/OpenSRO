package main

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// The untagged fixture intentionally still places just its normal rotation.
func TestUniqueVariantHives(t *testing.T) {
	npcs, tab, lookup, db := uniqueWorld661(t)
	tab.Rows[0].Name = "Synthetic [INT]"
	slots, _ := fullMapSlots(npcs, tab, lookup, db)
	if len(slots) != 3 || slots[0].Data.(*hatchData).species.UniqueBuild != combat.UniqueAny {
		t.Fatal("a lone tag restricted a unique")
	}
	tab.Rows[1].Name = "Synthetic [STR]"
	slots, report := fullMapSlots(npcs, tab, lookup, db)
	if len(slots) != 6 || len(report.uniques) != 2 || report.cappedHives != 2 {
		t.Fatalf("placed %d slots across %d hives: %+v", len(slots), report.cappedHives, report.uniques)
	}
	monsters := combat.NewHub()
	s := newRespawnScheduler(monsters, slog.New(slog.NewTextHandler(io.Discard, nil)), func(int64) {})
	s.uniqueOverride = 60 * time.Second
	for _, sl := range slots {
		s.addSlot(sl)
	}
	now := time.Now()
	for i := 0; i < 5; i++ {
		s.check(now.Add(time.Duration(i) * time.Second))
	}
	alive := monsters.AppendAll(nil)
	if len(alive) != 2 {
		t.Fatalf("expected one of each: %+v", alive)
	}
	before := map[combat.UniqueBuild]int64{}
	for _, m := range alive {
		before[m.UniqueBuild] = m.ID
		if m.UniqueBuild == combat.UniqueSTR {
			monsters.ApplyDamage(m.ID, m.HP)
		}
	}
	if before[combat.UniqueSTR] == 0 || before[combat.UniqueINT] == 0 || monsters.Count() != 1 {
		t.Fatal("both rotations did not hatch independently")
	}
	for _, sec := range []int{10, 70, 71} {
		s.check(now.Add(time.Duration(sec) * time.Second))
	}
	if monsters.Count() != 2 {
		t.Fatal("missing STR respawn")
	}
	for _, m := range monsters.AppendAll(nil) {
		if (m.UniqueBuild == combat.UniqueINT) != (before[m.UniqueBuild] == m.ID) {
			t.Fatal("the wrong unique respawned")
		}
	}
}
