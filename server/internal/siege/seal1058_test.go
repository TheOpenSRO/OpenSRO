package siege

import (
	"slices"
	"testing"
	"time"
)

func TestHeartSeal1058(t *testing.T) {
	now := time.Unix(1000, 0)
	b, heart, gate := testBattle()
	if c := b.HeartSealed(now); c != 0 {
		t.Errorf("sealed without towers: %#x", c)
	}
	one, two := &Struct{ID: 8, Kind: GuardTower, Guild: 10, HP: 1, MaxHP: 1}, &Struct{ID: 9, Kind: GuardTower, Guild: 10, HP: 1, MaxHP: 1}
	b.Structs = append(b.Structs, one, two)
	b.Hit(gate, 20, 500, true)
	b.Hit(one, 20, 1, true)
	if b.Unseal(one, now) || b.HeartSealed(now) != ErrTowersStand {
		t.Error("a standing tower does not seal the heart")
	}
	b.Hit(two, 20, 1, true)
	if b.Unseal(gate, now) || !b.Unseal(two, now) || b.Unseal(two, now.Add(time.Second)) {
		t.Error("the seal's time does not start once")
	}
	if b.HeartSealed(now.Add(SealTime-1)) != ErrSealOpening || b.HeartSealed(now.Add(SealTime)) != 0 {
		t.Error("the seal's time")
	}
	b.Hit(heart, 20, 500, true)
	if b.HeartSealed(now.Add(time.Hour)) != ErrTowersStand {
		t.Error("the new holder's towers do not seal the heart")
	}
}

func TestNotices1058(t *testing.T) {
	s, err := ParseSchedule("0:00-12:00 13:30-15:30")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.Local)
	got := map[string]byte{}
	last := day
	for at := day; at.Before(day.Add(24 * time.Hour)); at = at.Add(time.Second) {
		for _, kind := range s.Notices(last, at) {
			got[at.Format("15:04:05")] = kind
		}
		last = at
	}
	want := map[string]byte{"13:00:00": 1, "15:00:00": 3, "15:10:00": 4, "15:20:00": 5, "15:29:00": 9}
	if len(got) != len(want) {
		t.Errorf("notices %v", got)
	}
	for at, kind := range want {
		if got[at] != kind {
			t.Errorf("%s: %d, want %d", at, got[at], kind)
		}
	}
	if (*Schedule)(nil).Notices(day, last) != nil || !slices.Equal(EncodeUnsealed(3), []byte{10, 3, 0, 0, 0}) {
		t.Error("no schedule, or the seal's news")
	}
}
