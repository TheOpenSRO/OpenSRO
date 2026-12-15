package events

// Round 908: the ring, the reader's place (after, limit, latest), the long
// poll, a restart's reset and a slow reader's gap, and the rate limit.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func ids(p Page) []uint64 {
	var out []uint64
	for _, e := range p.Events {
		out = append(out, e.ID)
	}
	return out
}

func eqIDs(t *testing.T, what string, got []uint64, want ...uint64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: ids %v, want %v", what, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: ids %v, want %v", what, got, want)
		}
	}
}

func TestEvents908RingAfterLimit(t *testing.T) {
	l := New(4)
	p, _ := l.Read(0, "", 100)
	if len(p.Events) != 0 || p.Next != 0 || p.Reset || p.Missed != 0 || len(p.Boot) != 16 {
		t.Fatalf("empty %+v", p)
	}
	for i := 0; i < 3; i++ {
		l.Publish(Event{Kind: KindKicked, Code: KickByHand})
	}
	p, _ = l.Read(0, l.Boot(), 2)
	eqIDs(t, "the first two", ids(p), 1, 2)
	if p.Next != 2 {
		t.Fatalf("next %d", p.Next)
	}
	p, _ = l.Read(p.Next, l.Boot(), 2)
	eqIDs(t, "the rest", ids(p), 3)
	p, _ = l.Read(3, l.Boot(), 2)
	if len(p.Events) != 0 || p.Next != 3 {
		t.Fatalf("caught up %+v", p)
	}
	// Three more: the ring holds 3..6, ids 1 and 2 are gone.
	for i := 0; i < 3; i++ {
		l.Publish(Event{Kind: KindKicked})
	}
	p, _ = l.Read(0, l.Boot(), 100)
	eqIDs(t, "from the start after the wrap", ids(p), 3, 4, 5, 6)
	if p.Missed != 2 || p.Reset {
		t.Fatalf("a reader from 0 missed %d (want 2), reset %v", p.Missed, p.Reset)
	}
	p, _ = l.Read(4, l.Boot(), 100)
	eqIDs(t, "after 4", ids(p), 5, 6)
	if p.Missed != 0 {
		t.Fatalf("missed %d", p.Missed)
	}
	// latest: nothing now, the place is the newest id.
	p, _ = l.Read(Latest, "", 100)
	if len(p.Events) != 0 || p.Next != 6 {
		t.Fatalf("latest %+v", p)
	}
	// A resize keeps the newest.
	l.Resize(2)
	p, _ = l.Read(0, "", 100)
	eqIDs(t, "after the resize", ids(p), 5, 6)
}

// A restart: another boot id, or an id past the newest, starts the reader
// over from the oldest event held, with reset set.
func TestEvents908RestartGap(t *testing.T) {
	l := New(10)
	l.Publish(Event{Kind: KindBanned})
	l.Publish(Event{Kind: KindUnbanned})
	p, _ := l.Read(1, "0123456789abcdef", 100)
	if !p.Reset {
		t.Fatal("another boot id: no reset")
	}
	eqIDs(t, "another boot", ids(p), 1, 2)
	p, _ = l.Read(57, "", 100)
	if !p.Reset {
		t.Fatal("an id past the newest: no reset")
	}
	eqIDs(t, "past the newest", ids(p), 1, 2)
	p, _ = l.Read(1, l.Boot(), 100)
	if p.Reset {
		t.Fatal("this boot's id: reset")
	}
	eqIDs(t, "this boot", ids(p), 2)
	if New(1).Boot() == l.Boot() {
		t.Fatal("two logs with one boot id")
	}
}

// The long poll returns as soon as an event comes, and at the end of the
// wait when none does.
func TestEvents908Wait(t *testing.T) {
	l := New(10)
	l.Publish(Event{Kind: KindKicked})
	start := time.Now()
	go func() {
		time.Sleep(150 * time.Millisecond)
		l.Publish(Event{Kind: KindMuted, Character: "Aria"})
	}()
	p := l.Wait(context.Background(), nil, 1, l.Boot(), 10, 5*time.Second)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the wait took %v", took)
	}
	eqIDs(t, "woken", ids(p), 2)
	if p.Events[0].Character != "Aria" {
		t.Fatalf("event %+v", p.Events[0])
	}
	// Nothing comes: the empty page after the wait, the place kept.
	start = time.Now()
	p = l.Wait(context.Background(), nil, 2, l.Boot(), 10, 200*time.Millisecond)
	if took := time.Since(start); took < 150*time.Millisecond || len(p.Events) != 0 || p.Next != 2 {
		t.Fatalf("an idle wait: %v, %+v", took, p)
	}
	// Events already there: no wait at all.
	start = time.Now()
	p = l.Wait(context.Background(), nil, 0, l.Boot(), 10, 5*time.Second)
	if time.Since(start) > time.Second || len(p.Events) != 2 {
		t.Fatalf("a wait with events there: %+v", p)
	}
	// The request's end and the server's end stop it.
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start = time.Now()
	l.Wait(ctx, nil, 2, l.Boot(), 10, 5*time.Second)
	done := make(chan struct{})
	close(done)
	l.Wait(context.Background(), done, 2, l.Boot(), 10, 5*time.Second)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the cancelled waits took %v", took)
	}
	// "latest" with a wait: only what comes after the call.
	go func() {
		time.Sleep(100 * time.Millisecond)
		l.Publish(Event{Kind: KindUnmuted})
	}()
	p = l.Wait(context.Background(), nil, Latest, "", 10, 5*time.Second)
	eqIDs(t, "latest, woken", ids(p), 3)
}

// The rate limit: one event a key a RateWindow; the next carries how many
// were held back. Other keys are not held.
func TestEvents908RateLimit(t *testing.T) {
	l := New(100)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	l.SetClock(func() time.Time { return now })
	key := "chat|1"
	if !l.PublishLimited(key, Event{Kind: KindChatDropped, AccountID: 1}) {
		t.Fatal("the first was held")
	}
	for i := 0; i < 50; i++ {
		now = now.Add(time.Second)
		if l.PublishLimited(key, Event{Kind: KindChatDropped, AccountID: 1}) {
			t.Fatalf("line %d inside the minute went out", i)
		}
	}
	if !l.PublishLimited("chat|2", Event{Kind: KindChatDropped, AccountID: 2}) {
		t.Fatal("another account was held")
	}
	now = now.Add(RateWindow)
	if !l.PublishLimited(key, Event{Kind: KindChatDropped, AccountID: 1}) {
		t.Fatal("the line after the minute was held")
	}
	p, _ := l.Read(0, "", 100)
	eqIDs(t, "limited", ids(p), 1, 2, 3)
	if p.Events[0].Suppressed != 0 || p.Events[2].Suppressed != 50 {
		t.Fatalf("suppressed %d, %d", p.Events[0].Suppressed, p.Events[2].Suppressed)
	}
	if !p.Events[2].Time.Equal(now) {
		t.Fatalf("time %v", p.Events[2].Time)
	}
}

// The JSON: RFC 3339 times, the empty fields left out, a device as its tag.
func TestEvents908JSON(t *testing.T) {
	l := New(10)
	at := time.Date(2026, 5, 6, 7, 8, 9, 0, time.FixedZone("X", 3600))
	e := Event{Time: at, Kind: KindBanned, Code: "device", Device: strings.Repeat("ab", 32), By: "control:panel"}
	e.SetEnd(time.Time{})
	l.Publish(e)
	p, _ := l.Read(0, "", 10)
	b, _ := json.Marshal(p.Events[0])
	got := string(b)
	for _, want := range []string{`"time":"2026-05-06T06:08:09Z"`, `"device":"abababababab"`, `"forever":true`, `"by":"control:panel"`, `"code":"device"`} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	for _, not := range []string{"until", "character", "message", "suppressed", strings.Repeat("ab", 7)} {
		if strings.Contains(got, not) {
			t.Errorf("%s in %s", not, got)
		}
	}
	var e2 Event
	e2.SetEnd(at)
	if e2.Forever || e2.Until == nil || !e2.Until.Equal(at) || e2.Until.Location() != time.UTC {
		t.Fatalf("SetEnd %+v", e2)
	}
}
