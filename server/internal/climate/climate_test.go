package climate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRegionalCycle(t *testing.T) {
	dir := t.TempDir()
	put := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("climates.csv", climateHeader+"\n1,1,100,1,60,60000,100,6,3,20,100,20,50\n2,3,25,0,0,0,0,0,0,0,0,0,0\n")
	put("regions.csv", "RegionID,Climate\n5,1\n6,1\n-1,2\n")
	e, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	e.random = func() int { return 21 }
	start := time.Unix(100, 0)
	for sec := 0; sec <= 209; sec++ {
		e.Tick(start.Add(time.Duration(sec) * time.Second))
		got := e.At(5)
		if got != e.At(6) || e.At(65535) != (Weather{Snow, 25}) || e.At(8) != (Weather{Clear, 0}) {
			t.Fatalf("region separation at %d", sec)
		}
		want, ok := map[int]Weather{0: {Clear, 100}, 2: {Clear, 100}, 3: {Clear, 80}, 15: {Rain, 0}, 18: {Rain, 20}, 30: {Rain, 100}, 60: {Rain, 100}, 76: {Clear, 0}, 91: {Clear, 100}, 209: {Clear, 100}}[sec]
		if ok && got != want {
			t.Fatalf("at %ds got %v want %v", sec, got, want)
		}
	}
	e.random = func() int { return 0 }
	e.Tick(start.Add(210 * time.Second))
	if e.cycles[1].target != (Weather{Snow, 6}) {
		t.Fatal("second roll or division")
	}
	put("regions.csv", "RegionID,Climate\n5,3\n")
	if _, err := Load(dir); err == nil {
		t.Fatal("unknown climate accepted")
	}
}

func TestProbabilityBoundaries(t *testing.T) {
	for _, tc := range []struct {
		draw int
		kind byte
	}{{0, Snow}, {9, Snow}, {10, Rain}, {44, Rain}, {45, Clear}, {99, Clear}} {
		c := cycle{profile: profile{interval: time.Minute, snowChance: 10, rainChance: 35}}
		c.advance(time.Now(), func() int { return tc.draw })
		if c.target.Kind != tc.kind {
			t.Errorf("draw %d yielded %v", tc.draw, c.target)
		}
	}
}
