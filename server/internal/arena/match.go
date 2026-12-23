package arena

import (
	"math/rand"
	"sort"
)

// Kind is who may enter a match: the type byte of every arena message.
type Kind uint8

// The four kinds (READ, m:0x66e990's switch and c:0x89f860's four names).
const (
	KindRandom Kind = iota
	KindParty
	KindGuild
	KindJob
	kindCount
)

// Kinds is how many there are.
const Kinds = int(kindCount)

// Goal is how a match is won: the mode byte.
type Goal uint8

// The goals. Occupy exists in every table and in both programs, but no
// schedule opens it and the client's rule window has no line for it.
const (
	GoalOccupy Goal = iota
	GoalScore
	GoalFlag
	goalCount
)

// Goals is how many there are.
const Goals = int(goalCount)

// Bit is the goal's bit in the word the NPC and the announcements carry
// (m:0x66e5b0): 0x10 occupy, 0x20 score, 0x40 flag.
func (g Goal) Bit() uint16 { return 0x10 << g }

// Bit is the kind's bit in the same word (s:0x669dd0).
func (k Kind) Bit() uint16 { return 1 << k }

// Limits (READ).
const (
	// MinLevel is the lowest level that may sign up (s:0x669480).
	MinLevel = 20
	// MatchPlayers is where a random match is full: eight against eight
	// (m:0x672571).
	MatchPlayers = 16
	// MinParty is the fewest members a party signs up with (m:0x66e990).
	MinParty = 5
	// MinGuildNames is the fewest guild members named beside the master.
	MinGuildNames = 10
	// MaxGuildNames is the most the sign-up reads.
	MaxGuildNames = 16
)

// Band is the level band of a match (m:0x66aa40). It picks the monsters of a
// score match; 0 is below the arena.
func Band(level int) uint8 {
	switch {
	case level < 20:
		return 0
	case level <= 35:
		return 1
	case level <= 50:
		return 2
	case level <= 65:
		return 3
	case level <= 80:
		return 4
	case level <= 90:
		return 5
	}
	return 6
}

// minPlayers is the fewest a random match starts with: four up to level 50,
// eight above (m:0x6728a7).
func minPlayers(band uint8) int {
	if band > 2 {
		return 8
	}
	return 4
}

// Size is which of a goal's three worlds a match gets: 1, 2 or 3 for the
// worlds named _8, _16 and _32.
type Size uint8

// Player is one who signed up and passed the check before the match.
type Player struct {
	ID    int64
	Level int
}

// Match is one pairing. Team 0 enters by the A gate, team 1 by the B gate.
type Match struct {
	Size  Size
	Band  uint8
	Teams [2][]Player
}

// Players is how many play.
func (m Match) Players() int { return len(m.Teams[0]) + len(m.Teams[1]) }

func levelSum(ps []Player) int {
	n := 0
	for _, p := range ps {
		n += p.Level
	}
	return n
}

func (m *Match) setBand() {
	if n := m.Players(); n > 0 {
		m.Band = Band((levelSum(m.Teams[0]) + levelSum(m.Teams[1])) / n)
	}
}

// Dice is the coin that decides which side comes first.
type Dice interface{ Intn(n int) int }

var _ Dice = (*rand.Rand)(nil)

func byLevel(ps []Player) []Player {
	out := append([]Player(nil), ps...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Level < out[j].Level })
	return out
}

// PairRandom builds the matches of the random arena (READ, m:0x6723b0): all by
// level, sixteen to a match, the teams drawn a, b, b, a, a, b, b... from a
// coin. An odd last player and a match short of its minimum stay out.
func PairRandom(ps []Player, dice Dice) (matches []Match, left []Player) {
	all := byLevel(ps)
	for start := 0; start < len(all); start += MatchPlayers {
		group := all[start:min(start+MatchPlayers, len(all))]
		if len(group)%2 == 1 {
			left = append(left, group[len(group)-1])
			group = group[:len(group)-1]
		}
		if len(group) == 0 {
			continue
		}
		m := Match{Size: 1, Band: Band(levelSum(group) / len(group))}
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

// PairGroups builds the matches of the party and guild arenas (READ,
// m:0x672d40 and m:0x673730): the groups by average level, each against the
// next, the last of an odd number out. A guild match of more than sixteen
// gets the middle world; a party match always has the small one.
func PairGroups(kind Kind, groups [][]Player, dice Dice) (matches []Match, left []Player) {
	var gs [][]Player
	for _, g := range groups {
		if len(g) > 0 {
			gs = append(gs, g)
		}
	}
	avg := func(g []Player) int { return levelSum(g) / len(g) }
	sort.SliceStable(gs, func(i, j int) bool { return avg(gs[i]) < avg(gs[j]) })
	for i := 0; i+1 < len(gs); i += 2 {
		m := Match{Size: 1}
		if kind == KindGuild && len(gs[i])+len(gs[i+1]) > MatchPlayers {
			m.Size = 2
		}
		side := dice.Intn(2)
		m.Teams[side], m.Teams[1-side] = gs[i], gs[i+1]
		m.setBand()
		matches = append(matches, m)
	}
	if len(gs)%2 == 1 {
		left = append(left, gs[len(gs)-1]...)
	}
	return matches, left
}

// PairJobs builds the matches of the job arena (READ, m:0x674120): both sides
// by level, the largest even fights first -- 32 a side, then 16, 8, 4, and two
// a side only while the lowest one waiting is no higher than level 50.
func PairJobs(a, b []Player, dice Dice) (matches []Match, left []Player) {
	a, b = byLevel(a), byLevel(b)
	for n := 32; n >= 2; n /= 2 {
		for len(a) >= n && len(b) >= n {
			if n == 2 && a[0].Level > 50 {
				break
			}
			m := Match{Size: 1}
			switch {
			case n >= 32:
				m.Size = 3
			case n >= 16:
				m.Size = 2
			}
			side := dice.Intn(2)
			m.Teams[side], m.Teams[1-side] = a[:n:n], b[:n:n]
			m.setBand()
			matches = append(matches, m)
			a, b = a[n:], b[n:]
		}
	}
	return matches, append(append(left, a...), b...)
}
