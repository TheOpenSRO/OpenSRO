package refdata

import (
	"math"
	"math/rand"
	"testing"
)

// TestDropRollScale pins the recovered denominator. It is a literal in the
// binary (`mov ecx,0xf4240`) and the same figure scales both ratios, so a
// change here means the recovery was misread.
func TestDropRollScale(t *testing.T) {
	if DropRollScale != 1000000 {
		t.Fatalf("DropRollScale = %d, want the recovered 1000000 (0xf4240)", DropRollScale)
	}
}

// TestRollAssignedDropIsPerAttempt is the point of the whole file: the engine
// rolls DropRatio once PER ATTEMPT, so the distribution is binomial over the
// attempt count -- not "one roll, then a quantity".
//
// The two models differ sharply, which is what makes this testable: with 3
// attempts at ratio 0.5 the engine's mean yield is 1.5 and zero comes up about
// an eighth of the time, whereas a roll-then-quantity model would yield 0 half
// the time and 1..3 otherwise.
func TestRollAssignedDropIsPerAttempt(t *testing.T) {
	rnd := rand.New(rand.NewSource(20260915))
	d := MonsterDrop{DropAmountMin: 3, DropAmountMax: 3, DropRatio: 0.5}

	const runs = 200000
	var total, zeros int
	for i := 0; i < runs; i++ {
		got := d.RollAssignedDrop(rnd)
		if got < 0 || got > 3 {
			t.Fatalf("RollAssignedDrop returned %d, outside 0..3", got)
		}
		total += got
		if got == 0 {
			zeros++
		}
	}

	// Binomial(3, 0.5): mean 1.5.
	mean := float64(total) / runs
	if math.Abs(mean-1.5) > 0.02 {
		t.Errorf("mean yield = %.3f, want ~1.5 (binomial 3 x 0.5)", mean)
	}
	// P(zero) = 0.5^3 = 0.125. A roll-then-quantity model would give 0.5,
	// so this is the assertion that separates the two mechanics.
	zeroRate := float64(zeros) / runs
	if math.Abs(zeroRate-0.125) > 0.01 {
		t.Errorf("zero-yield rate = %.3f, want ~0.125; ~0.5 would mean the roll "+
			"is happening once instead of per attempt", zeroRate)
	}
}

// TestRollAssignedDropEdges covers the shapes real rows take and the degenerate
// ones a hand-made CSV can produce.
func TestRollAssignedDropEdges(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))

	// A certain drop of exactly one.
	if got := (MonsterDrop{DropAmountMin: 1, DropAmountMax: 1, DropRatio: 1.0}).RollAssignedDrop(rnd); got != 1 {
		t.Errorf("certain single drop: got %d, want 1", got)
	}
	// Ratio at or above 1 always fires, for every attempt.
	if got := (MonsterDrop{DropAmountMin: 4, DropAmountMax: 4, DropRatio: 1.0}).RollAssignedDrop(rnd); got != 4 {
		t.Errorf("certain 4 attempts: got %d, want 4", got)
	}
	// A zero attempt count yields nothing regardless of ratio.
	if got := (MonsterDrop{DropAmountMin: 0, DropAmountMax: 0, DropRatio: 1.0}).RollAssignedDrop(rnd); got != 0 {
		t.Errorf("zero attempts: got %d, want 0", got)
	}
	// A negative ratio never fires.
	if got := (MonsterDrop{DropAmountMin: 5, DropAmountMax: 5, DropRatio: -1}).RollAssignedDrop(rnd); got != 0 {
		t.Errorf("negative ratio: got %d, want 0", got)
	}
	// Reversed bounds are tolerated rather than panicking on Intn(negative).
	if got := (MonsterDrop{DropAmountMin: 3, DropAmountMax: 1, DropRatio: 1.0}).RollAssignedDrop(rnd); got < 1 || got > 3 {
		t.Errorf("reversed bounds: got %d, want 1..3", got)
	}
	// A nil source must not panic.
	if got := (MonsterDrop{DropAmountMin: 1, DropAmountMax: 1, DropRatio: 1.0}).RollAssignedDrop(nil); got != 1 {
		t.Errorf("nil rand source: got %d, want 1", got)
	}
}

// A group row rolls its ratio once and then gives its whole count: three pieces
// or none, never one or two.
func TestAGroupRowGivesItsWholeCountOrNothing(t *testing.T) {
	rnd := rand.New(rand.NewSource(7))
	d := MonsterDrop{DropAmountMin: 3, DropAmountMax: 3, DropRatio: 0.5}
	// The ratios need not reach 1: a miss draws again.
	entries := []*DropGroupEntry{nil, {ItemID: 9}, {ItemID: 10, SelectRatio: 0.35}, {ItemID: 20, SelectRatio: 0.1}, {ItemID: 30, SelectRatio: 0.05}}
	const runs = 60000
	counts := map[int64]int{}
	hits := 0
	for i := 0; i < runs; i++ {
		got := d.RollGroupDrop(entries, rnd)
		if len(got) != 0 && len(got) != 3 {
			t.Fatalf("a kill gave %d pieces, want 0 or 3", len(got))
		}
		if len(got) == 3 {
			hits++
		}
		for _, e := range got {
			counts[e.ItemID]++
		}
	}
	if rate := float64(hits) / runs; math.Abs(rate-0.5) > 0.01 {
		t.Errorf("the row hit %.3f of the time, want 0.5", rate)
	}
	for item, want := range map[int64]float64{9: 0, 10: 0.7, 20: 0.2, 30: 0.1} {
		if got := float64(counts[item]) / float64(3*hits); math.Abs(got-want) > 0.01 {
			t.Errorf("item %d is %.3f of the draws, want %.2f", item, got, want)
		}
	}
}

func TestAnOverlapGroupRowDrawsEachEntryOnce(t *testing.T) {
	entries := []*DropGroupEntry{{ItemID: 1, SelectRatio: 0.9}, {ItemID: 2, SelectRatio: 0.05}, {ItemID: 3, SelectRatio: 0.05}}
	for i := 0; i < 200; i++ {
		// Five of three entries: the list runs out, and the row stops.
		got := MonsterDrop{Overlap: true, DropAmountMin: 5, DropAmountMax: 5, DropRatio: 1}.RollGroupDrop(entries, nil)
		seen := map[int64]bool{}
		for _, e := range got {
			seen[e.ItemID] = true
		}
		if len(got) != 3 || len(seen) != 3 {
			t.Fatalf("drew %d pieces, %d different, want each of the 3 once", len(got), len(seen))
		}
	}
	for name, d := range map[string]MonsterDrop{"no count": {DropRatio: 1}, "no ratio": {DropAmountMin: 1, DropAmountMax: 1, DropRatio: -1}} {
		if got := d.RollGroupDrop(entries, nil); len(got) != 0 {
			t.Errorf("%s: drew %d", name, len(got))
		}
	}
	if got := (MonsterDrop{DropAmountMin: 1, DropAmountMax: 1, DropRatio: 1}).RollGroupDrop(nil, nil); len(got) != 0 {
		t.Error("an empty group gave something")
	}
}
