package leveldata

import "testing"

// A death in a fortress's war costs a fifth of the ordinary one, under the
// same cap, and nothing at level 10.
func TestFortressDeathPenalty1058(t *testing.T) {
	tbl := &Table{expUnit: map[int]int64{10: 50, 20: 50}, expToNext: map[int]int64{10: 1000000, 20: 1000000}}
	for _, c := range []struct {
		level    int
		byPlayer bool
		want     int64
	}{{10, true, 0}, {20, true, 200}, {20, false, 1000}} {
		if got, ok := tbl.FortressDeathPenaltyExp(c.level, c.byPlayer); !ok || got != ApplyDeathPenaltyReduction(c.want, DeathPenaltyReductionPercent) {
			t.Errorf("level %d by a player %v: %d %v, want %d", c.level, c.byPlayer, got, ok, c.want)
		}
	}
	tbl.expToNext[20] = 10000
	if got, _ := tbl.FortressDeathPenaltyExp(20, true); got > 40 {
		t.Errorf("uncapped: %d", got)
	}
}
