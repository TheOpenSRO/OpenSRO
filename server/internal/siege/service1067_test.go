package siege

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestCaves1067(t *testing.T) {
	day := time.Date(2026, 3, 4, 23, 0, 0, 0, time.UTC)
	f := Fortress{Caves: 2, CaveMade: day}
	if f.CavesToday(day.Add(59*time.Minute)) != 2 || f.CavesToday(day.Add(time.Hour)) != 0 {
		t.Error("the count holds for its day alone")
	}
	for _, c := range []struct {
		open, paid bool
		want       []byte
	}{{false, false, []byte{0x1d, 1, 2, 0, 0}}, {true, false, []byte{0x1d, 1, 2, 1, 7, 0}}, {true, true, []byte{0x1d, 1, 2, 1, 7, 1}}} {
		if got := EncodeCaveInfo(2, c.open, 7, c.paid); !bytes.Equal(got, c.want) {
			t.Errorf("open %v paid %v: % x, want % x", c.open, c.paid, got, c.want)
		}
	}
	s, err := ParseSchedule("10:00-12:00 20:00-21:00")
	if err != nil {
		t.Fatal(err)
	}
	for at, want := range map[string]bool{"19:29": false, "19:30": true, "20:30": true, "21:00": false} {
		h, _ := time.ParseInLocation("2006-01-02 15:04", "2026-03-04 "+at, time.Local)
		if s.CavesShut(h) != want {
			t.Errorf("shut at %s: want %v", at, want)
		}
	}
	if (*Schedule)(nil).CavesShut(day) {
		t.Error("without a war no cave is shut")
	}
	testCaves(t, NewMemStore(Fortress{ID: 1, GuildID: 5}))
}

// testCaves counts fortress 1's caves for guild 5, then a new holder's.
func testCaves(t *testing.T, s Store) {
	t.Helper()
	ctx, day := context.Background(), time.Now()
	if err := s.SetCaves(ctx, 1, 2, day); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		owner int64
		want  int
	}{{5, 2}, {6, 0}} {
		if err := s.SetOwner(ctx, 1, c.owner); err != nil {
			t.Fatal(err)
		}
		if f, _ := s.Get(ctx, 1); f.CavesToday(day) != c.want {
			t.Errorf("owner %d has %d caves, want %d", c.owner, f.CavesToday(day), c.want)
		}
	}
}
