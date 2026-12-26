package session

import (
	"fmt"
	"testing"
	"time"
)

// Round 1177: the counters of s:0x4ddae0.
func TestChatFloodCounters(t *testing.T) {
	base := time.Now()
	for _, c := range []struct {
		name string
		at   []int // ms
		want []chatVerdict
	}{
		{"the fourth at 4 s", []int{0, 1000, 2000, 4000}, []chatVerdict{0, 0, 0, chatTooMany}},
		{"the fourth later", []int{0, 1000, 2000, 4001}, []chatVerdict{0, 0, 0, 0}},
		{"the sixth at 10 s", []int{0, 1500, 4000, 5500, 8000, 10000}, []chatVerdict{0, 0, 0, 0, 0, chatTooMany}},
		{"the sixth later", []int{0, 1500, 4000, 5500, 8000, 10001}, []chatVerdict{0, 0, 0, 0, 0, 0}},
		{"shut for 10 s, then open", []int{0, 1, 2, 3, 4, 10003, 10004}, []chatVerdict{0, 0, 0, chatTooMany, chatIsShut, chatIsShut, 0}},
	} {
		var f chatFlood
		for i, ms := range c.at {
			if got := f.line(base.Add(time.Duration(ms) * time.Millisecond)); got != c.want[i] {
				t.Errorf("%s: line %d is %d, want %d", c.name, i+1, got, c.want[i])
			}
		}
	}
}

// A player's fourth plain line at once is not heard and shuts the chat; the
// next is refused; a whisper still goes, and a GM is never shut out.
func TestChatFloodShutsThePlayer(t *testing.T) {
	w := newChatWorld(t)
	for i := 1; i <= 3; i++ {
		w.b.say(ChatAll, byte(i), "", fmt.Sprint("line ", i))
		if r := w.b.result(); !r.OK {
			t.Fatalf("line %d: %+v", i, r)
		}
		w.a.update()
	}
	w.b.say(ChatAllGM, 4, "", "line 4") // a GM's byte does not get a player past
	if p := w.b.next(OpChatShut); len(p.Data) != 1 || p.Data[0] != 10 {
		t.Fatalf("shut % x, want 10 seconds", p.Data)
	}
	w.b.say(ChatAll, 5, "", "line 5")
	if r := w.b.result(); r.OK || r.Code != ChatErrCantChat || r.Index != 5 {
		t.Fatalf("a line while shut: %+v", r)
	}
	w.b.say(ChatWhisper, 6, "Aria", "psst")
	if r := w.b.result(); !r.OK {
		t.Fatalf("a whisper while shut: %+v", r)
	}
	if u := w.a.update(); u.Type != ChatWhisper {
		t.Fatalf("heard %+v, want only the whisper", u)
	}
	for i := 1; i <= 7; i++ {
		w.a.say(ChatAllGM, byte(i), "", "notice")
		if r := w.a.result(); !r.OK {
			t.Fatalf("a GM's line %d: %+v", i, r)
		}
	}
}
