package combat

import (
	"math"
	"sort"
	"testing"
)

// Round 656: the cell index; since round 664 its cell is retail's 320-unit
// message block (RegionSpan / 6, READ). The frame's centre region's middle is
// the origin (worldmap.ToWorld), so the region lines 960 + 1920k are block
// lines and every block line is a multiple of 320; a line belongs to the cell
// above it.
func TestCellOfFollowsTheBlockLines(t *testing.T) {
	for _, c := range []struct {
		x, z   float64
		cx, cz int
	}{
		{0, 0, 3, 3}, {319.9, -0.1, 3, 2}, {320, 0, 4, 3}, {959.9, -960, 5, 0}, {960, -960.1, 6, -1},
		{-960.1, 2880, -1, 12},
	} {
		if got := CellOf("z", c.x, c.z); got != (Cell{"z", c.cx, c.cz}) {
			t.Errorf("CellOf(%v, %v) = %+v, want (%d, %d)", c.x, c.z, got, c.cx, c.cz)
		}
	}
	if CellSpan != 320 {
		t.Errorf("CellSpan %v, want retail's 320 (1920 / 6)", CellSpan)
	}
	if CellsWithin(0) != 0 || CellsWithin(111) != 1 || CellsWithin(320) != 1 || CellsWithin(321) != 2 || CellsWithin(1920) != 6 {
		t.Error("CellsWithin is ceil(dist / 320)")
	}
}

func ids(ms []Monster) []int64 {
	out := make([]int64, len(ms))
	for i, m := range ms {
		out[i] = m.ID
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// The index follows a monster: filed at the spawn, re-filed when a step
// carries it over a line (reported as a CellChange), dropped at the kill; the
// window and zone reads see exactly that, and a step skips a sleeping cell.
func TestCellIndexFollowsSpawnStepAndKill(t *testing.T) {
	h := NewHub()
	a := h.Spawn("jangan", "A", 900, 0, 0, 10, 1, 1, 1)
	b := h.Spawn("jangan", "B", 1920*3, 0, 0, 10, 1, 1, 1)
	c := h.Spawn("donwhang", "C", 0, 0, 0, 10, 1, 1, 1)
	if got := ids(h.InWindow(nil, CellOf("jangan", 0, 0), 2)); len(got) != 1 || got[0] != a.ID {
		t.Fatalf("window around the origin: %v, want [%d]", got, a.ID)
	}
	if got := ids(h.InZone("jangan")); len(got) != 2 {
		t.Fatalf("InZone(jangan) = %v, want A and B", got)
	}
	h.SetMotion(a.ID, 1100, 0, 1000, 1)
	h.SetMotion(b.ID, 1920*3+100, 0, 1000, 1)
	// B's cell asleep: only A moves, over the line at x = 960 (cell 5 -> 6).
	changes := h.StepCells(0.5, &Awake{Times: awakeBelow10, Always: nobody}, nil)
	if len(changes) != 1 || changes[0].ID != a.ID || changes[0].From != (Cell{"jangan", 5, 3}) || changes[0].To != (Cell{"jangan", 6, 3}) {
		t.Fatalf("changes %+v, want A from (5,3) to (6,3)", changes)
	}
	if m, _ := h.Get(b.ID); m.X != 1920*3 || !m.Moving {
		t.Fatalf("the sleeping cell's monster stepped: %+v", m)
	}
	if cell, _ := h.CellOfMonster(a.ID); cell != (Cell{"jangan", 6, 3}) {
		t.Fatalf("A is filed under %+v", cell)
	}
	if got := ids(h.InWindow(nil, Cell{"jangan", 14, 3}, 8)); len(got) != 2 {
		t.Fatalf("window around (14,3) after the step: %v, want A and B", got)
	}
	if h.Facing(a.ID) != 0 {
		t.Errorf("A walks along +x, facing %v, want 0", h.Facing(a.ID))
	}
	h.ApplyDamage(c.ID, 10)
	if h.Exists(c.ID) || len(h.InZone("donwhang")) != 0 || len(h.InWindow(nil, CellOf("donwhang", 0, 0), 0)) != 0 {
		t.Fatal("a killed monster is still in the index")
	}
	if _, filed := h.CellOfMonster(c.ID); filed {
		t.Fatal("a killed monster still has a cell")
	}
	if h.Count() != 2 {
		t.Fatalf("Count %d, want 2", h.Count())
	}
}

// awakeBelow10 steps the cells left of x 10 by one step's time.
func awakeBelow10(cell Cell) float64 {
	if cell.X < 10 {
		return 1
	}
	return 0
}

func nobody(int64) bool { return false }

// A step asks once for a cell, however many walk in it, and again in the next
// step; one that always walks does so in a sleeping cell, by one step's time
// (round 1299).
func TestStepCellsAsksOnceForACell(t *testing.T) {
	h := NewHub()
	var all []int64
	for range 5 {
		m := h.SpawnSpecies("jangan", Species{Name: "m"}, 0, 0, 0, 10, 1, 1, 0)
		h.SetMotion(m.ID, 100, 0, 16, 1)
		all = append(all, m.ID)
	}
	asked, times := 0, 0.0
	awake := &Awake{Times: func(Cell) float64 { asked++; return times }, Always: func(id int64) bool { return id == all[2] }}
	at := func(id int64) float64 { m, _ := h.Get(id); return m.X }
	h.StepCells(0.1, awake, nil)
	if asked != 1 {
		t.Fatalf("asked %d times for one cell, want once", asked)
	}
	if at(all[0]) != 0 || math.Abs(at(all[2])-1.6) > 1e-6 {
		t.Fatalf("asleep at %v, the one that always walks at %v; want 0 and 1.6", at(all[0]), at(all[2]))
	}
	times = 20
	h.StepCells(0.1, awake, nil)
	if asked != 2 || math.Abs(at(all[0])-32) > 1e-6 || math.Abs(at(all[2])-3.2) > 1e-6 {
		t.Fatalf("second step: asked %d, at %v and %v; want 2, 32 and 3.2", asked, at(all[0]), at(all[2]))
	}
}

// A cell can be given several steps' time at once (round 1195), and still ends
// at the leg's end.
func TestStepCellsGivesACellMoreTime(t *testing.T) {
	h := NewHub()
	m := h.SpawnSpecies("jangan", Species{Name: "m"}, 0, 0, 0, 10, 1, 1, 0)
	h.SetMotion(m.ID, 100, 0, 16, 1)
	times := func(n float64) *Awake { return &Awake{Times: func(Cell) float64 { return n }, Always: nobody} }
	for _, step := range []struct{ times, x float64 }{{0, 0}, {1, 1.6}, {20, 33.6}, {60, 100}} {
		h.StepCells(0.1, times(step.times), nil)
		if at, _ := h.Get(m.ID); math.Abs(at.X-step.x) > 1e-6 {
			t.Fatalf("after %v steps' time at x %v, want %v", step.times, at.X, step.x)
		}
	}
}
