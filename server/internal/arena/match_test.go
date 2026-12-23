package arena

import (
	"math/rand"
	"testing"
)

type side int

func (s side) Intn(int) int { return int(s) }

func crowd(n, level int) []Player {
	out := make([]Player, n)
	for i := range out {
		out[i] = Player{ID: int64(level*1000 + i), Level: level}
	}
	return out
}

func TestBands(t *testing.T) {
	for lv, want := range map[int]uint8{19: 0, 20: 1, 35: 1, 36: 2, 50: 2, 51: 3, 65: 3, 66: 4, 80: 4, 81: 5, 90: 5, 91: 6, 110: 6} {
		if got := Band(lv); got != want {
			t.Errorf("Band(%d) = %d, want %d", lv, got, want)
		}
	}
}

func TestRandomDraftIsFair(t *testing.T) {
	var ps []Player
	for i := 0; i < 8; i++ {
		ps = append(ps, Player{ID: int64(i), Level: 40 - i})
	}
	ms, left := PairRandom(ps, side(1))
	if len(ms) != 1 || len(left) != 0 {
		t.Fatalf("%d matches, %d left", len(ms), len(left))
	}
	// By level the ids are 7..0; b, a, a, b, b, a, a, b.
	want := [2][]int64{{6, 5, 2, 1}, {7, 4, 3, 0}}
	for s := range want {
		for i, id := range want[s] {
			if ms[0].Teams[s][i].ID != id {
				t.Fatalf("team %d = %v, want %v", s, ms[0].Teams[s], want[s])
			}
		}
	}
	if d := levelSum(ms[0].Teams[0]) - levelSum(ms[0].Teams[1]); d != 0 {
		t.Errorf("the teams differ by %d levels", d)
	}
}

func TestRandomLimits(t *testing.T) {
	for _, c := range []struct{ n, level, matches, left int }{
		{1, 30, 0, 1}, {3, 30, 0, 3}, {4, 30, 1, 0}, {5, 30, 1, 1},
		{6, 100, 0, 6}, {7, 100, 0, 7}, {9, 100, 1, 1}, {16, 100, 1, 0},
		{17, 100, 1, 1}, {22, 100, 1, 6}, {24, 100, 2, 0}, {32, 30, 2, 0},
	} {
		ms, left := PairRandom(crowd(c.n, c.level), rand.New(rand.NewSource(1)))
		if len(ms) != c.matches || len(left) != c.left {
			t.Errorf("%d players of level %d: %d matches and %d left, want %d and %d", c.n, c.level, len(ms), len(left), c.matches, c.left)
		}
		for _, m := range ms {
			if len(m.Teams[0]) != len(m.Teams[1]) || m.Size != 1 {
				t.Errorf("%d players: %d against %d in size %d", c.n, len(m.Teams[0]), len(m.Teams[1]), m.Size)
			}
		}
	}
}

func TestGroupsMeetTheirLevel(t *testing.T) {
	low, mid, high := crowd(8, 30), crowd(5, 60), crowd(8, 100)
	ms, left := PairGroups(KindParty, [][]Player{high, low, mid}, side(0))
	if len(ms) != 1 || len(left) != 8 || left[0].Level != 100 {
		t.Fatalf("%d matches, left %v", len(ms), left)
	}
	if ms[0].Teams[0][0].Level != 30 || ms[0].Teams[1][0].Level != 60 {
		t.Error("the two lowest parties should meet")
	}
	ms, _ = PairGroups(KindGuild, [][]Player{crowd(11, 80), crowd(12, 81)}, side(0))
	if ms[0].Size != 2 {
		t.Errorf("a guild match of 23 got size %d", ms[0].Size)
	}
	ms, _ = PairGroups(KindGuild, [][]Player{crowd(8, 80), nil, crowd(8, 81)}, side(0))
	if len(ms) != 1 || ms[0].Size != 1 {
		t.Error("a guild match of sixteen has the small world, and an empty group is no group")
	}
}

func TestJobsFightInEvenNumbers(t *testing.T) {
	ms, left := PairJobs(crowd(39, 100), crowd(45, 100), side(0))
	var got []int
	for _, m := range ms {
		got = append(got, len(m.Teams[0]))
	}
	if len(got) != 2 || got[0] != 32 || got[1] != 4 || ms[0].Size != 3 || ms[1].Size != 1 || len(left) != 3+9 {
		t.Fatalf("fights of %v, %d left", got, len(left))
	}
	if ms, _ = PairJobs(crowd(2, 100), crowd(2, 100), side(0)); len(ms) != 0 {
		t.Error("two against two is only for low levels")
	}
	if ms, _ = PairJobs(crowd(3, 45), crowd(2, 45), side(0)); len(ms) != 1 {
		t.Error("two against two at level 45 should fight")
	}
}

func TestCoinsAndOutcome(t *testing.T) {
	if Coins(KindRandom, Win) != 5 || Coins(KindJob, Win) != 7 || Coins(KindParty, Draw) != 1 || Coins(KindGuild, Lose) != 2 {
		t.Error("coins")
	}
	if OutcomeOf(0, 3, 2) != Win || OutcomeOf(1, 3, 2) != Lose || OutcomeOf(1, 2, 2) != Draw || OutcomeOf(1, 2, 3) != Win {
		t.Error("outcome")
	}
}

func TestBoard(t *testing.T) {
	var b Board
	for i := 0; i < 7; i++ {
		b.Add(int64(i), uint8(i%2), 3)
	}
	b.Add(6, 0, KillPoints)
	b.Add(9, 2, 5)
	top := b.Top()
	if b.Total != [2]int{18, 9} || len(top) != 5 || top[0].Player != 6 || top[0].Points != 9 || top[1].Player != 0 {
		t.Errorf("total %v, top %v", b.Total, top)
	}
}
