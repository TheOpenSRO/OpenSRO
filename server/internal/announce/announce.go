// Package announce is the server's notice schedule (round 906, OURS): notices
// the server itself sends every N minutes, each optionally inside a start
// and an end, edited through the control API (internal/control,
// docs/CONTROL_API.md) and kept in its state file. The original has no such
// schedule in its game server; its operators raise notices by hand.
//
// An entry fires at its start and then every interval after it; without a
// start, one interval after it was added (or after the server booted, for an
// entry read back from the state file), so adding one never sends it at
// once. Missed slots are not caught up: after a stall, an entry fires once
// and its next slot is the first one still ahead. An entry past its end
// stays listed, with no next time, until it is removed.
package announce

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Limits (OURS).
const (
	// MaxEntries is the most entries the schedule holds.
	MaxEntries = 100
	// MaxEveryMinutes is the longest interval: a week.
	MaxEveryMinutes = 7 * 24 * 60
	// TickEvery is how often Run looks for due entries.
	TickEvery = time.Second
)

// Entry is one scheduled notice.
type Entry struct {
	// ID is the schedule's number for it, from 1; Add assigns it.
	ID int `json:"id"`
	// Text is the notice, held to the one notice rule
	// (settings.NoticeTextOK).
	Text string `json:"text"`
	// EveryMinutes is the interval, 1..MaxEveryMinutes.
	EveryMinutes int `json:"every_minutes"`
	// Start, when set, is the first time it fires; End, when set, is when it
	// stops (a slot at or after End does not fire).
	Start *time.Time `json:"start,omitempty"`
	End   *time.Time `json:"end,omitempty"`
}

// Status is an entry with its next time, nil when it will not fire again.
type Status struct {
	Entry
	Next *time.Time `json:"next"`
}

func (e Entry) every() time.Duration { return time.Duration(e.EveryMinutes) * time.Minute }

// Check is the rule an entry meets.
func (e Entry) Check() error {
	var errs []error
	if err := settings.NoticeTextOK("text", e.Text); err != nil {
		errs = append(errs, err)
	}
	if e.EveryMinutes < 1 || e.EveryMinutes > MaxEveryMinutes {
		errs = append(errs, fmt.Errorf("every_minutes %d: want 1..%d", e.EveryMinutes, MaxEveryMinutes))
	}
	if e.Start != nil && e.End != nil && !e.End.After(*e.Start) {
		errs = append(errs, errors.New("end: not after start"))
	}
	return errors.Join(errs...)
}

// slot is an entry with its timing.
type slot struct {
	e Entry
	// anchor is the first slot: Start, or the time it was added plus one
	// interval.
	anchor time.Time
	next   time.Time // zero: done
}

// nextAt is the first slot at or after t, zero when it is at or past End.
func (s *slot) nextAt(t time.Time) time.Time {
	n := s.anchor
	if t.After(n) {
		k := (t.Sub(n) + s.e.every() - 1) / s.e.every()
		n = n.Add(time.Duration(k) * s.e.every())
	}
	if s.e.End != nil && !n.Before(*s.e.End) {
		return time.Time{}
	}
	return n
}

// Schedule is the list and its clock. The zero value is not usable; New.
type Schedule struct {
	mu     sync.Mutex
	slots  []*slot
	nextID int
	now    func() time.Time
	send   func(text string) int
	// fired is called after each notice is sent (the audit and the tests).
	fired func(e Entry, reached int)
}

// New is an empty schedule that sends with send (the server-wide notice)
// and reads the time from now (nil: time.Now).
func New(send func(text string) int, now func() time.Time) *Schedule {
	if now == nil {
		now = time.Now
	}
	return &Schedule{send: send, now: now, nextID: 1}
}

// OnFire sets a function called after each notice the schedule sends.
func (s *Schedule) OnFire(f func(e Entry, reached int)) {
	s.mu.Lock()
	s.fired = f
	s.mu.Unlock()
}

func (s *Schedule) slotFor(e Entry, now time.Time) *slot {
	sl := &slot{e: e}
	if e.Start != nil {
		sl.anchor = *e.Start
	} else {
		sl.anchor = now.Add(e.every())
	}
	sl.next = sl.nextAt(now)
	return sl
}

// Add checks e, gives it the next id and schedules it; it returns it.
func (s *Schedule) Add(e Entry) (Entry, error) {
	if err := e.Check(); err != nil {
		return Entry{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.slots) >= MaxEntries {
		return Entry{}, fmt.Errorf("the schedule holds at most %d entries", MaxEntries)
	}
	e.ID = s.nextID
	s.nextID++
	s.slots = append(s.slots, s.slotFor(e, s.now()))
	return e, nil
}

// Replace checks every entry and, when all pass, makes them the schedule,
// numbered from 1 in their order (ids given are ignored). Nothing changes on
// a refusal.
func (s *Schedule) Replace(es []Entry) ([]Entry, error) {
	if len(es) > MaxEntries {
		return nil, fmt.Errorf("%d entries: the schedule holds at most %d", len(es), MaxEntries)
	}
	var errs []error
	for i, e := range es {
		if err := e.Check(); err != nil {
			errs = append(errs, fmt.Errorf("entry %d: %w", i+1, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.slots = s.slots[:0]
	out := make([]Entry, len(es))
	for i, e := range es {
		e.ID = i + 1
		out[i] = e
		s.slots = append(s.slots, s.slotFor(e, now))
	}
	s.nextID = len(es) + 1
	return out, nil
}

// Load puts entries read back from the state file in, keeping their ids;
// a later Add numbers past the highest. Entries that fail Check are skipped
// and reported.
func (s *Schedule) Load(es []Entry) error {
	var errs []error
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, e := range es {
		if err := e.Check(); err != nil || e.ID < 1 {
			errs = append(errs, fmt.Errorf("schedule entry %d skipped: %v", e.ID, err))
			continue
		}
		if len(s.slots) >= MaxEntries {
			errs = append(errs, fmt.Errorf("schedule entry %d skipped: more than %d", e.ID, MaxEntries))
			continue
		}
		s.slots = append(s.slots, s.slotFor(e, now))
		if e.ID >= s.nextID {
			s.nextID = e.ID + 1
		}
	}
	sort.SliceStable(s.slots, func(i, j int) bool { return s.slots[i].e.ID < s.slots[j].e.ID })
	return errors.Join(errs...)
}

// Remove drops the entry with id; false when there is none.
func (s *Schedule) Remove(id int) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, sl := range s.slots {
		if sl.e.ID == id {
			s.slots = append(s.slots[:i], s.slots[i+1:]...)
			return sl.e, true
		}
	}
	return Entry{}, false
}

// Entries are the entries, by id.
func (s *Schedule) Entries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, len(s.slots))
	for i, sl := range s.slots {
		out[i] = sl.e
	}
	return out
}

// List is the entries with their next times, by id.
func (s *Schedule) List() []Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Status, len(s.slots))
	for i, sl := range s.slots {
		out[i] = Status{Entry: sl.e}
		if !sl.next.IsZero() {
			n := sl.next
			out[i].Next = &n
		}
	}
	return out
}

// Tick sends every entry due at now (its next slot at or before now) once,
// moves it to its first slot after now, and returns the entries it sent.
func (s *Schedule) Tick(now time.Time) []Entry {
	s.mu.Lock()
	var due []Entry
	for _, sl := range s.slots {
		if sl.next.IsZero() || sl.next.After(now) {
			continue
		}
		due = append(due, sl.e)
		sl.next = sl.nextAt(now.Add(time.Nanosecond))
	}
	send, fired := s.send, s.fired
	s.mu.Unlock()
	for _, e := range due {
		n := 0
		if send != nil {
			n = send(e.Text)
		}
		if fired != nil {
			fired(e, n)
		}
	}
	return due
}

// Run ticks every TickEvery until ctx ends.
func (s *Schedule) Run(ctx context.Context) {
	t := time.NewTicker(TickEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Tick(s.now())
		}
	}
}
