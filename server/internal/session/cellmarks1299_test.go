package session

import (
	"math/rand"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// Round 1299: the marks say what a map of the pass's cells says, over many
// passes, on both sides of the origin and in several zones.
func TestCellMarksAreAMap(t *testing.T) {
	rng := rand.New(rand.NewSource(1299))
	var marks cellMarks
	zones := []string{"world", "cave", "tomb"}
	cell := func() combat.Cell {
		return combat.Cell{Zone: zones[rng.Intn(len(zones))], X: rng.Intn(300) - 150, Z: rng.Intn(300) - 150}
	}
	if marks.marked(cell()) {
		t.Fatal("a cell is marked before the first pass")
	}
	for pass := range 60 {
		marks.begin()
		want := map[combat.Cell]float64{}
		for range rng.Intn(3000) {
			c := cell()
			if rng.Intn(2) == 0 {
				marks.near(c)
				want[c] = 1
			} else {
				marks.far(c)
				if want[c] == 0 {
					want[c] = farEvery
				}
			}
		}
		if len(marks.cells) != len(want) {
			t.Fatalf("pass %d: %d cells listed, want %d", pass, len(marks.cells), len(want))
		}
		for _, c := range marks.cells {
			if want[c] == 0 {
				t.Fatalf("pass %d: %v is listed and was not marked", pass, c)
			}
		}
		for range 3000 {
			if c := cell(); marks.times(c) != want[c] || marks.marked(c) != (want[c] != 0) {
				t.Fatalf("pass %d, %v: %v, want %v", pass, c, marks.times(c), want[c])
			}
		}
		for c, n := range want {
			if marks.times(c) != n {
				t.Fatalf("pass %d, %v: %v, want %v", pass, c, marks.times(c), n)
			}
		}
	}
}
