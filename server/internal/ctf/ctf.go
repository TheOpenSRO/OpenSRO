// Package ctf holds the rules of the Capture the Flag event without its world:
// who plays whom (Pair), when it runs (Times) and the bytes of its one message
// (wire.go). It is an event of its own, signed up for at Event So-Ok in the
// towns; the battle arena's flag match (internal/arena) is another thing. The
// running match is internal/session's capflag*.go.
//
// See docs/protocol/capture_the_flag.md.
package ctf

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
)

// The two teams. Red starts in the east and plants on the red pole, blue in the
// west and on the blue one (READ s:0x645740, s:0x647880).
const (
	Red  uint8 = 0
	Blue uint8 = 1
)

// Limits and times (READ).
const (
	// MinLevel is the lowest level that may sign up (s:0x645c90).
	MinLevel = 20
	// MatchPlayers is where a match is full (m:0x669df0).
	MatchPlayers = 16
	// Standby is how long the sign-up is open, FiveMinutes and OneMinute when
	// the start is called out again (m:0x66d582, m:0x66d6c0).
	Standby     = 10 * time.Minute
	FiveMinutes = 5 * time.Minute
	OneMinute   = time.Minute
	// GatherTime is from the entry to the monsters (s:0x5f0c90), Length what
	// is played after it (s:0x5f0d40, c:0x4f8890).
	GatherTime = 10 * time.Second
	Length     = 20 * time.Minute
	// HomeAfter is how long after the result everyone is sent back: the
	// winner's text says a minute.
	HomeAfter = time.Minute
	// ClockEvery is how often the clock is said again.
	ClockEvery = 10 * time.Second
	// WorkTime is spent at a pole, CarryTime the longest a flag is carried
	// (s:0x647460, s:0x647880, s:0x5f0d40).
	WorkTime  = 5 * time.Second
	CarryTime = 60 * time.Second
	// ReviveAfter is from the wish to stand up to the camp (s:0x644980).
	ReviveAfter = 30 * time.Second
	// PrizeGap is the level gap at which a kill stops paying (s:0x5f1870).
	PrizeGap = 10
	// SideMonsters is how many stand on each side (s:0x646510).
	SideMonsters = 10
)

// monsters by the band of the match (s:0x644690).
var monsters = [7]string{"MOB_EV_BEAR_25", "MOB_EV_BEAR_25", "MOB_EV_FOX_45", "MOB_EV_RAVEN_60",
	"MOB_EV_PENGUIN_75", "MOB_EV_KANGAROO_85", "MOB_EV_JINN_95"}

// Monster is the species of a match's band.
func Monster(band uint8) string {
	if int(band) >= len(monsters) {
		band = uint8(len(monsters) - 1)
	}
	return monsters[band]
}

// Match is the players of one match by team.
type Match struct {
	Band  uint8
	Teams [2][]arena.Player
}

// minPlayers is the fewest a match starts with: four in the two lowest bands,
// eight above (m:0x66a19e).
func minPlayers(band uint8) int {
	if band > 2 {
		return 8
	}
	return 4
}

// Pair makes the matches (READ m:0x669c20): everyone by level, the highest
// first, sixteen to a match; a coin says which team the first joins and from
// there on they go a, b, b, a, a, b, b. The band is the highest player's. A
// match short of its minimum is called off: its players are left.
func Pair(ps []arena.Player, dice arena.Dice) (matches []Match, left []arena.Player) {
	all := append([]arena.Player(nil), ps...)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Level > all[j].Level })
	for start := 0; start < len(all); start += MatchPlayers {
		group := all[start:min(start+MatchPlayers, len(all))]
		m := Match{Band: arena.Band(group[0].Level)}
		if len(group) < minPlayers(m.Band) {
			left = append(left, group...)
			continue
		}
		first := dice.Intn(2)
		for i, p := range group {
			side := first
			if (i+1)/2%2 == 1 {
				side = 1 - first
			}
			m.Teams[side] = append(m.Teams[side], p)
		}
		matches = append(matches, m)
	}
	return matches, left
}

var _ arena.Dice = (*rand.Rand)(nil)

// Times is when the event starts each day, from midnight. The original's
// schedule table defines the event and gives it no hour, so these are OURS.
type Times []time.Duration

// ParseTimes reads "08:00,20:00". Two starts closer than one round takes, or
// an empty list, are an error.
func ParseTimes(s string) (Times, error) {
	var out Times
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		at, err := time.Parse("15:04", f)
		if err != nil {
			return nil, fmt.Errorf("capture the flag: %q is no HH:MM", f)
		}
		out = append(out, time.Duration(at.Hour())*time.Hour+time.Duration(at.Minute())*time.Minute)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("capture the flag: no times")
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	round := Standby + GatherTime + Length + HomeAfter
	for i, at := range out {
		next := out[(i+1)%len(out)]
		if i == len(out)-1 {
			next += 24 * time.Hour
		}
		if next-at < round {
			return nil, fmt.Errorf("capture the flag: two starts within %s", round)
		}
	}
	return out, nil
}

// Next is the first start after now.
func (t Times) Next(now time.Time) time.Time {
	for day := 0; day < 3; day++ {
		for _, d := range t {
			at := time.Date(now.Year(), now.Month(), now.Day()+day, 0, int(d/time.Minute), 0, 0, now.Location())
			if at.After(now) {
				return at
			}
		}
	}
	return time.Time{}
}

// Event is something the clock makes happen.
type Event uint8

// The events of a round, in order.
const (
	SignUpOpens Event = iota + 1
	FiveLeft
	OneLeft
	Start
)

// Clock walks the times.
type Clock struct {
	t     Times
	start time.Time
	stage Event
}

// NewClock is a clock at the start of a server's life.
func NewClock(t Times) *Clock { return &Clock{t: t} }

// Open is whether names are taken.
func (c *Clock) Open() bool { return c.stage >= SignUpOpens }

// Tick is what happened since the last call. A server that comes up in the
// middle of a sign-up opens it late, with the news of the time that is left.
func (c *Clock) Tick(now time.Time) []Event {
	if c.start.IsZero() {
		c.start = c.t.Next(now)
	}
	left := c.start.Sub(now)
	reached := Event(0)
	switch {
	case left <= 0:
		reached = Start
	case left <= OneMinute:
		reached = OneLeft
	case left <= FiveMinutes:
		reached = FiveLeft
	case left <= Standby:
		reached = SignUpOpens
	}
	if reached <= c.stage {
		return nil
	}
	c.stage = reached
	if reached == Start {
		c.start, c.stage = time.Time{}, 0
	}
	return []Event{reached}
}
