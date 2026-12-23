package arena

import (
	"sort"
	"time"
)

// The clock of a match (READ).
const (
	// GateTime is how long the teams stand at their gates before play
	// (s:0x667660).
	GateTime = 15 * time.Second
	// ClockEvery is how often a player gets the match clock (s:0x662890).
	ClockEvery = 10 * time.Second
	// BoardEvery is the least time between two score boards (s:0x663bb0).
	BoardEvery = 3 * time.Second
	// ReviveAfter is how long a dead player lies before standing up at the
	// team's gate, fully healed (s:0x662680, s:0x662a20).
	ReviveAfter = 10 * time.Second
	// StopReviveBefore is how long before the end of the window nobody is
	// revived any more, and EndBefore when play ends (m:0x678664..0x6786b1).
	StopReviveBefore = 25 * time.Second
	EndBefore        = 15 * time.Second
	// PlaceTime is how long a flag takes to pull off a pole or to set on one (s:0x664f10).
	PlaceTime = 5 * time.Second
	// CarryTime is how long a flag can be carried before it falls (s:0x665510).
	CarryTime = 60 * time.Second
)

// Points (READ).
const (
	// KillPoints is what a killed opponent gives in a score match
	// (s:0x663dc0).
	KillPoints = 6
	// FlagPoints is what each standing flag of a team counts, beside one
	// point for every killed opponent (s:0x665990).
	FlagPoints = 1000
	// BoardRows is how many names the score board shows.
	BoardRows = 5
)

// Outcome is how a match went for one player: the second byte of the result.
type Outcome uint8

// The outcomes (s:0x668e20).
const (
	Win  Outcome = 1
	Lose Outcome = 2
	Draw Outcome = 3
)

// Coins is what an outcome pays in arena coins (READ, s:0x669070).
func Coins(k Kind, o Outcome) int {
	big := k == KindGuild || k == KindJob
	switch {
	case o == Win && big:
		return 7
	case o == Win:
		return 5
	case big:
		return 2
	}
	return 1
}

// OutcomeOf is a team's result from both totals.
func OutcomeOf(team int, a, b int) Outcome {
	if a == b {
		return Draw
	}
	if (a > b) == (team == 0) {
		return Win
	}
	return Lose
}

// Row is one line of the score board.
type Row struct {
	Player int64
	Team   uint8
	Points int
}

// Board counts a score match.
type Board struct {
	Total [2]int
	rows  map[int64]*Row
	order []*Row
}

// Add gives a player points, for them and the team.
func (b *Board) Add(player int64, team uint8, points int) {
	if team > 1 || points <= 0 {
		return
	}
	if b.rows == nil {
		b.rows = map[int64]*Row{}
	}
	r := b.rows[player]
	if r == nil {
		r = &Row{Player: player, Team: team}
		b.rows[player] = r
		b.order = append(b.order, r)
	}
	r.Points += points
	b.Total[team] += points
}

// Top is the best five, the earlier scorer first among equals.
func (b *Board) Top() []Row {
	o := append([]*Row(nil), b.order...)
	sort.SliceStable(o, func(i, j int) bool { return o[i].Points > o[j].Points })
	out := make([]Row, 0, BoardRows)
	for _, r := range o[:min(BoardRows, len(o))] {
		out = append(out, *r)
	}
	return out
}
