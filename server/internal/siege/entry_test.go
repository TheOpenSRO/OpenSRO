package siege

import (
	"testing"
	"time"
)

func TestEnter1072(t *testing.T) {
	now := time.Now()
	b := NewBattle(Fortress{ID: 1, GuildID: 10}, nil, []Request{{Fortress: 1, GuildID: 20}}, nil, func(x, y int64) bool { return x == 20 && y == 21 || x == 21 && y == 20 })
	for _, c := range []struct {
		name                 string
		guild                int64
		defenders, attackers int
		want                 uint16
	}{
		{"no guild", 0, 0, 0, ErrEntryNoPart},
		{"a guild without a part", 30, 0, 0, ErrEntryNoPart},
		{"the holder", 10, 149, 300, 0},
		{"the holder's half is full", 10, 150, 0, ErrEntryFull},
		{"an attacker", 20, 300, 149, 0},
		{"its union", 21, 0, 0, 0},
		{"the attackers' half is full", 20, 0, 150, ErrEntryFull},
	} {
		if got := b.Enter(c.guild, c.defenders, c.attackers, 300, now); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
	b.capture(20)
	b.CloseEntry(now)
	if got := b.Enter(10, 0, 0, 300, now.Add(EntryWait-time.Second)); got != ErrEntryClosed {
		t.Errorf("the owner that lost it: %#x", got)
	}
	if got := b.Enter(20, 0, 0, 300, now); got != 0 {
		t.Errorf("the new holder: %#x", got)
	}
	if got := b.Enter(10, 0, 0, 300, now.Add(EntryWait)); got != 0 {
		t.Errorf("after the wait: %#x", got)
	}
	if b.EntryLeft(now.Add(time.Minute)) != 4*time.Minute || b.SealLeft(now) != 0 {
		t.Error("the waits")
	}
	free := NewBattle(Fortress{ID: 1}, nil, []Request{{Fortress: 1, GuildID: 20}}, nil, nil)
	if got := free.Enter(20, 0, 299, 300, now); got != 0 {
		t.Errorf("a fortress nobody owns: %#x", got)
	}
}
