package siege

import (
	"bytes"
	"testing"
	"time"
)

func TestRepairPrice1062(t *testing.T) {
	for _, c := range []struct {
		full    int64
		hp, max int
		gold    int64
		ok      bool
	}{
		{150, 1000, 1000, 0, false}, // whole
		{150, 0, 0, 0, false},       // an empty place
		{150, 400, 1000, 600, true}, // never under one gold a point
		{2500, 400, 1000, 1500, true},
		{2000, 0, 1000, 1998, true},           // a broken one's first point is free
		{1 << 40, 1, 1000, 100_000_000, true}, // the most it costs
		{1, 1, 5_000_000, 0, false},
	} {
		if gold, ok := RepairPrice(c.full, c.hp, c.max); gold != c.gold || ok != c.ok {
			t.Errorf("%+v: %d %v", c, gold, ok)
		}
	}
	at := time.Unix(100000, 0)
	if UpgradeWait(time.Time{}, 60, at) != 0 || UpgradeWait(at, 2, at.Add(time.Minute)) != time.Minute || UpgradeWait(at, 2, at.Add(time.Hour)) != 0 {
		t.Error("the wait")
	}
	if b := EncodeUpgrades(1, []Wait{{85, 1500 * time.Millisecond}}); !bytes.Equal(b, []byte{0x18, 1, 1, 0, 0, 0, 1, 85, 0, 0, 0, 2, 0, 0, 0}) {
		t.Errorf("the list: % x", b)
	}
}

func TestEncodeStructs1062(t *testing.T) {
	got := EncodeStructs(1, []StructRow{{ID: 88, Object: 7, HP: 300, State: 1}})
	want := []byte{0x0f, 1, 0, 0, 0, 1, 88, 0, 0, 0, 7, 0, 0, 0, 0x2c, 1, 0, 0, 1, 0, 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
	// Round 1161: a camp's guild behind it.
	got = EncodeStructs(1, []StructRow{{ID: 88, Object: 7, HP: 300, State: 1, Guild: "Ab"}})
	if want = append(want[:len(want)-1], 1, 2, 0, 'A', 'b'); !bytes.Equal(got, want) {
		t.Fatalf("a camp: got % x, want % x", got, want)
	}
}
