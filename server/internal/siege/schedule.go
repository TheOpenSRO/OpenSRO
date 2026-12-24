package siege

import (
	"fmt"
	"strings"
	"time"
)

// clock is a time of day, in minutes.
type clock int

// span is a period of one day. end may be 24:00.
type span struct{ start, end clock }

func (s span) on(day time.Time) (start, end time.Time) {
	at := func(c clock) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), 0, int(c), 0, 0, day.Location())
	}
	return at(s.start), at(s.end)
}

// Schedule is when guilds sign up and when they fight. Both happen on the same
// day, on every day in days.
type Schedule struct {
	days    [7]bool
	request span
	war     span
}

// DefaultTimes is the game's own timetable: sign-up from midnight to noon and
// the war from 13:30 to 15:30, every day (READ, the schedule's rows for the
// request and siege periods).
const DefaultTimes = "0:00-12:00 13:30-15:30"

var dayNames = map[string]time.Weekday{
	"sun": time.Sunday, "mon": time.Monday, "tue": time.Tuesday, "wed": time.Wednesday,
	"thu": time.Thursday, "fri": time.Friday, "sat": time.Saturday,
}

// ParseSchedule reads "[days] sign-up war", as in "0:00-12:00 13:30-15:30" or
// "sat,sun 0:00-12:00 13:30-15:30". "off" and "" are no schedule, nil.
func ParseSchedule(s string) (*Schedule, error) {
	f := strings.Fields(strings.ToLower(s))
	if len(f) == 0 || len(f) == 1 && f[0] == "off" {
		return nil, nil
	}
	out := &Schedule{}
	switch len(f) {
	case 2:
		out.days = [7]bool{true, true, true, true, true, true, true}
	case 3:
		for _, name := range strings.Split(f[0], ",") {
			d, ok := dayNames[name]
			if !ok {
				return nil, fmt.Errorf("siege: %q is not a day (mon, tue, ...)", name)
			}
			out.days[d] = true
		}
		f = f[1:]
	default:
		return nil, fmt.Errorf("siege: %q is not \"[days] sign-up war\"", s)
	}
	var err error
	if out.request, err = parseSpan(f[0]); err != nil {
		return nil, err
	}
	if out.war, err = parseSpan(f[1]); err != nil {
		return nil, err
	}
	if out.war.start < out.request.end {
		return nil, fmt.Errorf("siege: the war at %q starts before the sign-up %q ends", f[1], f[0])
	}
	return out, nil
}

func parseSpan(s string) (span, error) {
	a, b, ok := strings.Cut(s, "-")
	start, err1 := parseClock(a)
	end, err2 := parseClock(b)
	if !ok || err1 != nil || err2 != nil || end <= start {
		return span{}, fmt.Errorf("siege: %q is not a period like 13:30-15:30", s)
	}
	return span{start, end}, nil
}

func parseClock(s string) (clock, error) {
	if s == "24:00" {
		return 24 * 60, nil
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, err
	}
	return clock(t.Hour()*60 + t.Minute()), nil
}

// Occurrence is one run of a period.
type Occurrence struct{ Start, End time.Time }

// Holds reports whether t lies in the run.
func (o Occurrence) Holds(t time.Time) bool { return !t.Before(o.Start) && t.Before(o.End) }

// find is the first run, step days apart from now's day, that ok accepts.
func (s *Schedule) find(p span, now time.Time, step int, ok func(Occurrence) bool) Occurrence {
	for i := 0; i <= 7; i++ {
		day := time.Date(now.Year(), now.Month(), now.Day()+i*step, 12, 0, 0, 0, now.Location())
		if !s.days[day.Weekday()] {
			continue
		}
		var o Occurrence
		if o.Start, o.End = p.on(day); ok(o) {
			return o
		}
	}
	return Occurrence{}
}

func (s *Schedule) next(p span, now time.Time) Occurrence {
	return s.find(p, now, 1, func(o Occurrence) bool { return o.End.After(now) })
}

// War is the running war, or the next one.
func (s *Schedule) War(now time.Time) Occurrence { return s.next(s.war, now) }

// Request is the running sign-up, or the next one.
func (s *Schedule) Request(now time.Time) Occurrence { return s.next(s.request, now) }

// LastWar is the war that ended last.
func (s *Schedule) LastWar(now time.Time) Occurrence {
	return s.find(s.war, now, -1, func(o Occurrence) bool { return !o.End.After(now) })
}

// SignedUpFor reports whether the sign-up for the running or the next war has
// opened, so that sign-ups kept are for that war.
func (s *Schedule) SignedUpFor(now time.Time) bool {
	start, _ := s.request.on(s.War(now).Start)
	return !now.Before(start)
}

// notices is what is said how long before the war starts or ends.
var notices = []struct {
	before time.Duration
	end    bool
	kind   byte
}{
	{firstNotice, false, InfoStartIn30}, {30 * time.Minute, true, InfoEndIn30},
	{20 * time.Minute, true, InfoEndIn20}, {10 * time.Minute, true, InfoEndIn10}, {time.Minute, true, InfoEndIn1},
}

// firstNotice is how long before the war its first notice goes out.
const firstNotice = 30 * time.Minute

// CavesShut is from the war's first notice to its end, when no cave opens and
// none is entered (READ s:0x62ee90, kinds 1 and 6).
func (s *Schedule) CavesShut(now time.Time) bool {
	if s == nil {
		return false
	}
	w := s.War(now)
	return !now.Before(w.Start.Add(-firstNotice)) && now.Before(w.End)
}

// Notices is the kinds that fell due after last, up to now, but none a minute
// late.
func (s *Schedule) Notices(last, now time.Time) (due []byte) {
	if s == nil {
		return nil
	}
	war := s.War(now)
	for _, n := range notices {
		at := war.Start
		if n.end {
			at = war.End
		}
		if at = at.Add(-n.before); at.After(last) && !at.After(now) && now.Sub(at) < time.Minute && (!n.end || at.After(war.Start)) {
			due = append(due, n.kind)
		}
	}
	return due
}

// Periods is the running periods, PeriodWar and PeriodRequest. No schedule has
// neither.
func (s *Schedule) Periods(now time.Time) (p byte) {
	if s == nil {
		return 0
	}
	if s.War(now).Holds(now) {
		p |= PeriodWar
	}
	if s.Request(now).Holds(now) {
		p |= PeriodRequest
	}
	return p
}

// EncodeTimetable is the answer to CmdTimetable: the last war and the next,
// each {u8 month, day, weekday, hour, minute}, then u8 whether a guild signed up
// to attack (READ s:0x6322a0, s:0x61d980, c:0x878b40).
func (s *Schedule) EncodeTimetable(now time.Time, attacked bool) []byte {
	b := []byte{CmdTimetable, 1}
	for _, t := range []time.Time{s.LastWar(now).Start, s.War(now).Start} {
		b = append(b, byte(t.Month()), byte(t.Day()), byte(t.Weekday()), byte(t.Hour()), byte(t.Minute()))
	}
	if attacked {
		return append(b, 1)
	}
	return append(b, 0)
}

// EncodeRequestInfo is the answer to CmdRequestInfo: the war's start and end
// and the sign-up's, each {u8 month, day, hour, minute}, then u8 1 and the
// reader's sign-up {u32 fortress, u8 as union}, or u8 0 (READ s:0x633610,
// c:0x878b40).
func (s *Schedule) EncodeRequestInfo(now time.Time, signedUp *Request) []byte {
	b := []byte{CmdRequestInfo, 1}
	war, request := s.War(now), s.Request(now)
	for _, t := range []time.Time{war.Start, war.End, request.Start, request.End} {
		b = append(b, byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()))
	}
	if signedUp == nil {
		return append(b, 0)
	}
	return append(append(b, 1), EncodeRequestAdded(*signedUp)[1:]...)
}
