package jobs

import "testing"

// Round 897: the cape rule and the murder half of vslot_394 (s:0x5293a0).
func TestAttackCodeCapeAndMurder(t *testing.T) {
	plain := Fighter{Job: StateNone, Level: 40}
	caped := func(c byte) Fighter { f := plain; f.Cape = c; return f }
	on := Murder{On: true}
	cases := []struct {
		name string
		a, t Fighter
		m    Murder
		want uint16
	}{
		{"cape enemies", caped(1), caped(3), Murder{}, 0},
		{"yellow against yellow", caped(5), caped(5), Murder{}, 0},
		{"same team, murder off", caped(1), caped(1), Murder{}, ErrPKProhibited},
		{"same team, murder on", caped(1), caped(1), on, 0},
		{"caped on uncaped, murder off", caped(2), plain, Murder{}, ErrPKProhibited},
		{"caped on uncaped, murder on", caped(2), plain, on, 0},
		{"plain murder", plain, plain, on, 0},
		{"town before the cape", func() Fighter { f := caped(1); f.InTown = true; return f }(), caped(2), Murder{}, ErrNoBattleField},
		{"party before the cape", func() Fighter { f := caped(1); f.PartyID = 7; return f }(), func() Fighter { f := caped(2); f.PartyID = 7; return f }(), Murder{}, ErrPartyMember},
		{"cape enemies under level 20", func() Fighter { f := caped(1); f.Level = 5; return f }(), caped(2), Murder{}, 0},
		{"murder, attacker under 20", Fighter{Job: StateNone, Level: 19}, plain, on, ErrYourLevelLow},
		{"murder, target under 20", plain, Fighter{Job: StateNone, Level: 19}, on, ErrTargetLevelLow},
		{"murder, penalty limit", func() Fighter { f := plain; f.Penalty = 200000; return f }(), plain, on, ErrTotalPKLimit},
		{"murder, penalty under the limit", func() Fighter { f := plain; f.Penalty = 199999; return f }(), plain, on, 0},
		{"murder, daily limit", func() Fighter { f := plain; f.DailyPK = 15; return f }(), plain, on, ErrDailyPKLimit},
		{"penalty before daily", func() Fighter { f := plain; f.Penalty = 200000; f.DailyPK = 15; return f }(), plain, on, ErrTotalPKLimit},
		{"a fight going skips the limits", func() Fighter { f := plain; f.Level = 10; f.DailyPK = 15; return f }(), plain, Murder{On: true, Holds: true}, 0},
		{"both in a job, not opposed", Fighter{Job: StateHunter, Level: 40}, Fighter{Job: StateTrader, Level: 40}, on, ErrWrongTarget},
		{"job opposed, murder on", Fighter{Job: StateThief, Level: 40}, Fighter{Job: StateTrader, Level: 40}, on, 0},
	}
	for _, c := range cases {
		if got := AttackCodeWith(c.a, c.t, false, false, false, c.m); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
	// Area secondary targets never start a murder.
	if got := AttackCodeWith(plain, plain, false, true, false, on); got != SilentRefusal {
		t.Errorf("area: %#x", got)
	}
	// AttackCode is murder off.
	if got := AttackCode(plain, plain, false, false, false); got != ErrPKProhibited {
		t.Errorf("AttackCode: %#x", got)
	}
}
