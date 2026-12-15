package announce

// Round 906: the notice schedule on a fake clock.

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

type fake struct {
	now  time.Time
	sent []string
}

func newFake() (*fake, *Schedule) {
	f := &fake{now: t0}
	s := New(func(text string) int { f.sent = append(f.sent, text); return 3 }, func() time.Time { return f.now })
	return f, s
}

// tickTo moves the clock in one-second ticks, as Run does, to t.
func (f *fake) tickTo(s *Schedule, t time.Time) {
	for f.now.Before(t) {
		f.now = f.now.Add(time.Second)
		s.Tick(f.now)
	}
}

func at(d time.Duration) *time.Time { t := t0.Add(d); return &t }

// Without a start an entry fires one interval after it was added, then every
// interval; never at once.
func TestScheduleEveryInterval(t *testing.T) {
	f, s := newFake()
	var fired []int
	s.OnFire(func(e Entry, n int) {
		if n != 3 {
			t.Errorf("reached %d", n)
		}
		fired = append(fired, e.ID)
	})
	e, err := s.Add(Entry{Text: "Vote for us!", EveryMinutes: 10})
	if err != nil || e.ID != 1 {
		t.Fatalf("%+v %v", e, err)
	}
	if got := s.Tick(t0); len(got) != 0 {
		t.Fatal("fired at once")
	}
	f.tickTo(s, t0.Add(10*time.Minute-time.Second))
	if len(f.sent) != 0 {
		t.Fatalf("fired early: %v", f.sent)
	}
	f.tickTo(s, t0.Add(10*time.Minute))
	f.tickTo(s, t0.Add(35*time.Minute))
	if len(f.sent) != 3 || f.sent[0] != "Vote for us!" || len(fired) != 3 {
		t.Fatalf("sent %v fired %v, want 3 (at 10, 20 and 30 min)", f.sent, fired)
	}
	if l := s.List(); len(l) != 1 || l[0].Next == nil || !l[0].Next.Equal(t0.Add(40*time.Minute)) {
		t.Fatalf("next %+v", l)
	}
}

// A start: the first at the start, then every interval; an end: none at or
// after it, and the entry stays with no next time.
func TestScheduleStartEnd(t *testing.T) {
	f, s := newFake()
	if _, err := s.Add(Entry{Text: "Event!", EveryMinutes: 5, Start: at(2 * time.Minute), End: at(12 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	f.tickTo(s, t0.Add(time.Hour))
	if len(f.sent) != 2 {
		t.Fatalf("sent %d, want 2 (at 2 and 7 min; 12 is the end)", len(f.sent))
	}
	if l := s.List(); len(l) != 1 || l[0].Next != nil {
		t.Fatalf("after the end %+v", l)
	}
}

// A start already past (a restart): no burst for the missed slots, the next
// slot on the grid.
func TestScheduleNoCatchUp(t *testing.T) {
	f, s := newFake()
	if _, err := s.Add(Entry{Text: "x", EveryMinutes: 10, Start: at(-95 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if l := s.List(); !l[0].Next.Equal(t0.Add(5 * time.Minute)) {
		t.Fatalf("next %v, want the grid's 12:05", l[0].Next)
	}
	// A stall of 25 minutes: one notice, then back on the grid.
	f.now = t0.Add(30 * time.Minute)
	if got := s.Tick(f.now); len(got) != 1 {
		t.Fatalf("after a stall %d", len(got))
	}
	if l := s.List(); !l[0].Next.Equal(t0.Add(35 * time.Minute)) {
		t.Fatalf("next %v", l[0].Next)
	}
}

// The rules: the notice's text rule, 1..a week, end after start, at most
// MaxEntries; Replace is all or nothing and renumbers; Load keeps ids;
// Remove.
func TestScheduleRules(t *testing.T) {
	_, s := newFake()
	for _, bad := range []Entry{
		{Text: "", EveryMinutes: 5},
		{Text: strings.Repeat("x", 513), EveryMinutes: 5},
		{Text: "x", EveryMinutes: 0},
		{Text: "x", EveryMinutes: MaxEveryMinutes + 1},
		{Text: "x", EveryMinutes: 5, Start: at(time.Hour), End: at(time.Hour)},
	} {
		if _, err := s.Add(bad); err == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
	if _, err := s.Replace([]Entry{{Text: "a", EveryMinutes: 1}, {Text: "", EveryMinutes: 1}}); err == nil || !strings.Contains(err.Error(), "entry 2") {
		t.Fatalf("replace with a bad entry: %v", err)
	}
	if len(s.Entries()) != 0 {
		t.Fatal("a refused replace changed the schedule")
	}
	got, err := s.Replace([]Entry{{ID: 9, Text: "a", EveryMinutes: 1}, {ID: 4, Text: "b", EveryMinutes: 2}})
	if err != nil || got[0].ID != 1 || got[1].ID != 2 {
		t.Fatalf("replace %+v %v", got, err)
	}
	if e, ok := s.Remove(1); !ok || e.Text != "a" {
		t.Fatal("remove")
	}
	if _, ok := s.Remove(1); ok {
		t.Fatal("removed twice")
	}
	_, s2 := newFake()
	if err := s2.Load([]Entry{{ID: 7, Text: "c", EveryMinutes: 3}, {ID: 2, Text: "d", EveryMinutes: 3}, {ID: 3, Text: ""}}); err == nil {
		t.Fatal("a bad loaded entry was not reported")
	}
	es := s2.Entries()
	if len(es) != 2 || es[0].ID != 2 || es[1].ID != 7 {
		t.Fatalf("loaded %+v", es)
	}
	if e, _ := s2.Add(Entry{Text: "e", EveryMinutes: 1}); e.ID != 8 {
		t.Fatalf("next id %d, want 8", e.ID)
	}
	for i := len(s2.Entries()); i < MaxEntries; i++ {
		if _, err := s2.Add(Entry{Text: "f", EveryMinutes: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s2.Add(Entry{Text: "g", EveryMinutes: 1}); err == nil {
		t.Fatal("over MaxEntries")
	}
}
