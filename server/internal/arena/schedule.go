package arena

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// The clock of a window (READ).
const (
	// ReminderEvery is how often an open sign-up is called out again
	// (m:0x678066).
	ReminderEvery = 10 * time.Minute
	// OneMinuteAt and GoAt are when a match window gives its second warning
	// and when the teams are made; it gives the five-minute warning as it
	// opens (m:0x678325, m:0x678330).
	OneMinuteAt = 240 * time.Second
	GoAt        = 300 * time.Second
)

// Window is one row of the schedule: something that opens every day, or on one
// weekday, for a while.
type Window struct {
	// Weekday is -1 for every day.
	Weekday  int
	Start    time.Duration
	Length   time.Duration
	From, To time.Time
}

// openedAt is when the window that covers now opened.
func (w Window) openedAt(now time.Time) (time.Time, bool) {
	for _, back := range []int{0, 1} {
		d := time.Date(now.Year(), now.Month(), now.Day()-back, 0, 0, 0, 0, now.Location())
		if w.Weekday >= 0 && int(d.Weekday()) != w.Weekday {
			continue
		}
		at := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, int(w.Start/time.Second), 0, now.Location())
		if now.Before(at) || !now.Before(at.Add(w.Length)) {
			continue
		}
		if !w.From.IsZero() && at.Before(w.From) || !w.To.IsZero() && at.After(w.To) {
			continue
		}
		return at, true
	}
	return time.Time{}, false
}

// Schedule is when each kind takes names and plays, and when each goal is on.
type Schedule struct {
	SignUp [Kinds][]Window
	Play   [Kinds][]Window
	Goal   [Goals][]Window
}

// Empty is whether nothing would ever be played.
func (s *Schedule) Empty() bool {
	for k := range s.SignUp {
		if len(s.SignUp[k]) > 0 && len(s.Play[k]) > 0 {
			return false
		}
	}
	return true
}

func open(ws []Window, now time.Time) (Window, time.Time, bool) {
	for _, w := range ws {
		if at, ok := w.openedAt(now); ok {
			return w, at, true
		}
	}
	return Window{}, time.Time{}, false
}

// Goals is the goal bits that are on.
func (s *Schedule) Goals(now time.Time) (bits uint16) {
	for g := range s.Goal {
		if _, _, ok := open(s.Goal[g], now); ok {
			bits |= Goal(g).Bit()
		}
	}
	return bits
}

// SigningUp is when the sign-up for a kind opened, if it is open.
func (s *Schedule) SigningUp(k Kind, now time.Time) (time.Time, bool) {
	_, at, ok := open(s.SignUp[k], now)
	return at, ok
}

// Playing is when a kind's match window opened and when it closes.
func (s *Schedule) Playing(k Kind, now time.Time) (from, to time.Time, ok bool) {
	w, at, ok := open(s.Play[k], now)
	return at, at.Add(w.Length), ok
}

// The names in the schedule's definition table.
var scheduleNames = map[string]func(*Schedule) *[]Window{
	"SCHEDULE_DEF_BATTLE_ARENA_RANDOM_PARTICIPATION": func(s *Schedule) *[]Window { return &s.SignUp[KindRandom] },
	"SCHEDULE_DEF_BATTLE_ARENA_RANDOM":               func(s *Schedule) *[]Window { return &s.Play[KindRandom] },
	"SCHEDULE_DEF_BATTLE_ARENA_PARTY_PARTICIPATION":  func(s *Schedule) *[]Window { return &s.SignUp[KindParty] },
	"SCHEDULE_DEF_BATTLE_ARENA_PARTY":                func(s *Schedule) *[]Window { return &s.Play[KindParty] },
	"SCHEDULE_DEF_BATTLE_ARENA_GUILD_PARTICIPATION":  func(s *Schedule) *[]Window { return &s.SignUp[KindGuild] },
	"SCHEDULE_DEF_BATTLE_ARENA_GUILD":                func(s *Schedule) *[]Window { return &s.Play[KindGuild] },
	"SCHEDULE_DEF_BATTLE_ARENA_JOB_PARTICIPATION":    func(s *Schedule) *[]Window { return &s.SignUp[KindJob] },
	"SCHEDULE_DEF_BATTLE_ARENA_JOB":                  func(s *Schedule) *[]Window { return &s.Play[KindJob] },
	"SCHEDULE_DEF_BATTLE_ARENA_MATCH_POINT":          func(s *Schedule) *[]Window { return &s.Goal[GoalScore] },
	"SCHEDULE_DEF_BATTLE_ARENA_MATCH_FLAG":           func(s *Schedule) *[]Window { return &s.Goal[GoalFlag] },
}

// ReadSchedule reads the arena's rows: a header, then
// name,from,to,interval,weekday,hour,minute,second,length. The interval is the
// table's: 1 every day, 3 every week, whose weekday counts from Sunday as 1.
// Rows of other names are passed over.
func ReadSchedule(r io.Reader) (*Schedule, error) {
	c := csv.NewReader(r)
	c.FieldsPerRecord = 9
	rows, err := c.ReadAll()
	if err != nil {
		return nil, err
	}
	s := &Schedule{}
	for i, row := range rows {
		slot := scheduleNames[strings.TrimSpace(row[0])]
		if i == 0 || slot == nil {
			continue
		}
		w := Window{Weekday: -1}
		for j, t := range []*time.Time{&w.From, &w.To} {
			if *t, err = time.ParseInLocation("2006-01-02", row[1+j], time.Local); err != nil {
				return nil, fmt.Errorf("arena schedule row %d: %w", i, err)
			}
		}
		var n [6]int
		for j := range n {
			if n[j], err = strconv.Atoi(row[3+j]); err != nil {
				return nil, fmt.Errorf("arena schedule row %d: %w", i, err)
			}
		}
		switch n[0] {
		case 1:
		case 3:
			if n[1] < 1 || n[1] > 7 {
				return nil, fmt.Errorf("arena schedule row %d: weekday %d", i, n[1])
			}
			w.Weekday = n[1] - 1
		default:
			return nil, fmt.Errorf("arena schedule row %d: interval %d", i, n[0])
		}
		w.Start = time.Duration(n[2])*time.Hour + time.Duration(n[3])*time.Minute + time.Duration(n[4])*time.Second
		w.Length = time.Duration(n[5]) * time.Second
		p := slot(s)
		*p = append(*p, w)
	}
	return s, nil
}

// Event is something the schedule makes happen for a kind.
type Event uint8

// The events, in the order of a round.
const (
	SignUpOpens Event = iota
	SignUpReminder
	SignUpCloses
	FiveMinutes
	OneMinute
	Go
	StopRevive
	EndPlay
	RoundOver
)

// Happening is one event of one kind.
type Happening struct {
	Kind  Kind
	Event Event
	// Length is what is left of the window at Go: the clock of the match.
	Length time.Duration
}

type progress struct {
	signUp   time.Time
	reminded time.Time
	play     time.Time
	until    time.Time
	stage    Event
}

// Clock walks a schedule and tells what happens.
type Clock struct {
	s  *Schedule
	at [Kinds]progress
}

// NewClock is a clock at the start of a server's life. A window that is already
// open by then is joined: a sign-up opens late, but a match whose teams should
// have been made is let go.
func NewClock(s *Schedule) *Clock { return &Clock{s: s} }

// Tick is what happened since the last call.
func (c *Clock) Tick(now time.Time) (out []Happening) {
	for i := range c.at {
		k, p := Kind(i), &c.at[i]
		say := func(e Event) { out = append(out, Happening{Kind: k, Event: e, Length: p.until.Sub(now)}) }
		at, isOpen := c.s.SigningUp(k, now)
		if !p.signUp.IsZero() && (!isOpen || !at.Equal(p.signUp)) {
			p.signUp = time.Time{}
			say(SignUpCloses)
		}
		if isOpen && p.signUp.IsZero() {
			p.signUp, p.reminded = at, now
			say(SignUpOpens)
		}
		if isOpen && now.Sub(p.reminded) > ReminderEvery {
			p.reminded = now
			say(SignUpReminder)
		}
		if p.play.IsZero() {
			from, to, ok := c.s.Playing(k, now)
			if !ok || now.Sub(from) >= GoAt {
				continue
			}
			p.play, p.until, p.stage = from, to, FiveMinutes
			say(FiveMinutes)
		}
		for _, step := range []struct {
			e  Event
			at time.Time
		}{
			{OneMinute, p.play.Add(OneMinuteAt)}, {Go, p.play.Add(GoAt)},
			{StopRevive, p.until.Add(-StopReviveBefore)}, {EndPlay, p.until.Add(-EndBefore)}, {RoundOver, p.until},
		} {
			if p.stage < step.e && !now.Before(step.at) {
				p.stage = step.e
				say(step.e)
			}
		}
		if p.stage == RoundOver {
			p.play = time.Time{}
		}
	}
	return out
}
