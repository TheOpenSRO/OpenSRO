package leveldata

import "testing"

// Round 904: an operator's level cap holds EXP the way the table's last
// level does (just below the requirement), and 0 or a cap past the table's is
// Advance itself.
func TestAdvanceCappedHoldsAtTheCap(t *testing.T) {
	tbl := mustParse(t)
	need2 := tbl.expToNext[2]
	if need2 <= 0 {
		t.Fatalf("the test table has no level 2 requirement")
	}
	level, exp, gained := tbl.AdvanceCapped(1, 0, 1<<40, 2)
	if level != 2 || exp != need2-1 || gained != 1 {
		t.Fatalf("capped at 2: (%d, %d, %d), want (2, %d, 1)", level, exp, gained, need2-1)
	}
	// At the cap already: nothing is gained and the bar stays held.
	level, exp, gained = tbl.AdvanceCapped(2, need2-1, 5000, 2)
	if level != 2 || exp != need2-1 || gained != 0 {
		t.Fatalf("at the cap: (%d, %d, %d)", level, exp, gained)
	}
	// A character above a cap lowered later is not taken down.
	level, _, gained = tbl.AdvanceCapped(3, 0, 10, 2)
	if level != 3 || gained != 0 {
		t.Fatalf("above the cap: level %d gained %d", level, gained)
	}
	// 0 and a cap past the table's are Advance.
	for _, c := range []int{0, 255} {
		l1, e1, g1 := tbl.AdvanceCapped(1, 0, 1<<40, c)
		l2, e2, g2 := tbl.Advance(1, 0, 1<<40)
		if l1 != l2 || e1 != e2 || g1 != g2 {
			t.Fatalf("cap %d: (%d,%d,%d) != Advance (%d,%d,%d)", c, l1, e1, g1, l2, e2, g2)
		}
	}
}

// Round 904: the SP's own rate; the same rate for both is ApplyRateBonus.
func TestApplyRateBonusSP(t *testing.T) {
	for _, r := range []float64{1, 1.005, 1.5, 2.5, 10, 100} {
		e1, s1 := ApplyRateBonus(12345, 678, r)
		e2, s2 := ApplyRateBonusSP(12345, 678, r, r)
		if e1 != e2 || s1 != s2 {
			t.Fatalf("rate %v: (%d,%d) != (%d,%d)", r, e1, s1, e2, s2)
		}
	}
	e, s := ApplyRateBonusSP(1000, 1000, 2, 5)
	if e != 2000 || s != 5000 {
		t.Fatalf("2x EXP, 5x SP: %d %d", e, s)
	}
	// The floor holds per side.
	e, s = ApplyRateBonusSP(1000, 1000, 1, 3)
	if e != 1000 || s != 3000 {
		t.Fatalf("1x EXP, 3x SP: %d %d", e, s)
	}
}
