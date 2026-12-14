package main

import (
	"strconv"
	"testing"
)

// Round 893: an item lies 180 s on the ground (MEASURED for a gold pile, an HP
// potion and a basic weapon), not the 10 / 20 / 40 s column 13 carries; the
// longer lifetimes pass through, and the record still loads (column 51).
func TestGroundDecay893(t *testing.T) {
	for _, c := range []struct{ col, want string }{
		{"10000", "180000"}, {"20000", "180000"}, {"40000", "180000"},
		{"180000", "180000"}, {"1800000", "1800000"}, {"3600000", "3600000"},
		{"0", "0"}, {"5000", "5000"},
	} {
		if got := groundDecayMs(c.col); got != c.want {
			t.Errorf("groundDecayMs(%s) = %s, want %s", c.col, got, c.want)
		}
	}
	for _, c := range []struct {
		col  string
		want int
	}{{"10000", 180000}, {"1800000", 1800000}} {
		cols := make([]string, fMax+1)
		for i := range cols {
			cols[i] = "0"
		}
		cols[fID] = "4242"
		cols[fDecayTime] = c.col
		rec, ok := itemRecord(cols)
		if !ok {
			t.Fatal("itemRecord rejected a valid row")
		}
		if rec[51] != strconv.Itoa(c.want) {
			t.Errorf("column 13 %s: record field 51 = %s, want %d", c.col, rec[51], c.want)
		}
	}
}
