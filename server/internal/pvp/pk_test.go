package pvp

import "testing"

func TestCountersClamp(t *testing.T) {
	c := Counters{Penalty: 199000}
	if !c.AddPenalty(5000) || c.Penalty != MaxPenalty {
		t.Fatalf("penalty %d", c.Penalty)
	}
	if c.AddPenalty(1) {
		t.Fatal("a clamped add changed nothing yet reported a change")
	}
	if !c.AddPenalty(-300000) || c.Penalty != 0 {
		t.Fatalf("penalty %d", c.Penalty)
	}
	c = Counters{Daily: 3}
	if !c.AddDaily(40) || c.Daily != MaxDaily {
		t.Fatalf("daily %d", c.Daily)
	}
	c = Counters{Total: 15}
	if c.AddTotal(1) || c.Total != 15 {
		t.Fatalf("total %d", c.Total)
	}
}

func TestKillCredit(t *testing.T) {
	var c Counters
	// First kill: total 1, penalty (2/2) x 1200, daily 1.
	c.KillCredit(40, 40)
	if c != (Counters{Daily: 1, Total: 1, Penalty: 1200}) {
		t.Fatalf("first %+v", c)
	}
	// Second: total 2, + (3/2) x 1200 = 1200.
	c.KillCredit(40, 41)
	if c != (Counters{Daily: 2, Total: 2, Penalty: 2400}) {
		t.Fatalf("second %+v", c)
	}
	// Third: total 3, + (4/2) x 1200 = 2400; the killer 12 levels above:
	// daily + 1 + 2 x 2 = 5.
	c.KillCredit(52, 40)
	if c != (Counters{Daily: 7, Total: 3, Penalty: 4800}) {
		t.Fatalf("third %+v", c)
	}
	for _, g := range []struct{ k, v, want int }{{40, 40, 1}, {44, 40, 1}, {45, 40, 3}, {49, 40, 3}, {50, 40, 5}, {30, 40, 1}} {
		if got := DailyCredit(g.k, g.v); got != g.want {
			t.Errorf("DailyCredit(%d, %d) = %d, want %d", g.k, g.v, got, g.want)
		}
	}
}

func TestDeathTail(t *testing.T) {
	c := Counters{Daily: 2, Total: 1, Penalty: 1200}
	c.DeathTail(CauseMonster)
	if c.Penalty != 600 || c.Daily != 1 {
		t.Fatalf("monster %+v", c)
	}
	c.DeathTail(CausePK)
	if c.Penalty != 400 || c.Daily != 0 {
		t.Fatalf("pk %+v", c)
	}
	c = Counters{Daily: 2, Penalty: 1200}
	for _, cause := range []int{CauseJob, CauseCape, CauseWar} {
		if ch := c.DeathTail(cause); ch != (Changed{}) || c.Penalty != 1200 || c.Daily != 2 {
			t.Fatalf("cause %d changed %+v", cause, c)
		}
	}
	// No penalty: only the daily counter falls.
	c = Counters{Daily: 1}
	c.DeathTail(CauseMonster)
	if c.Penalty != 0 || c.Daily != 0 {
		t.Fatalf("no penalty %+v", c)
	}
}

func TestWorkOff(t *testing.T) {
	for _, g := range []struct{ gap, want int }{{10, 10}, {4, 10}, {3, 7}, {1, 7}, {0, 5}, {-3, 5}, {-4, 3}, {-6, 3}, {-7, 1}, {-40, 1}} {
		if got := WorkOff(g.gap); got != g.want {
			t.Errorf("WorkOff(%d) = %d, want %d", g.gap, got, g.want)
		}
	}
}

func TestStates(t *testing.T) {
	if s, ok := StateAfterPenalty(1, true, false); !ok || s != StateMurderer {
		t.Fatal("penalty")
	}
	if s, ok := StateAfterPenalty(0, false, false); !ok || s != StateAssaulter {
		t.Fatal("map")
	}
	if s, ok := StateAfterPenalty(0, true, false); !ok || s != StateNeutral {
		t.Fatal("none")
	}
	if _, ok := StateAfterPenalty(0, true, true); ok {
		t.Fatal("dead keeps its state")
	}
	if LoginState(0, true) != StateNeutral || LoginState(5, true) != StateMurderer || LoginState(0, false) != StateAssaulter {
		t.Fatal("login")
	}
	if Flagged(CauseWar, 100) || !Flagged(CausePK, 1) || Flagged(CauseMonster, 0) {
		t.Fatal("flagged")
	}
}

// One blow, then silence: the state ends 19 ticks later, one tick before the
// entry itself expires.
func TestRelationsDecay(t *testing.T) {
	var r Relations
	r.Put(7)
	ended := 0
	for i := 1; i <= 25; i++ {
		s, set := r.Tick(nil, 0, false)
		if set && ended == 0 {
			if s != StateNeutral {
				t.Fatalf("tick %d: state %d", i, s)
			}
			ended = i
		}
	}
	if ended != 19 {
		t.Fatalf("ended at tick %d, want 19", ended)
	}
	if r.Len() != 0 {
		t.Fatal("entry left")
	}
	// A murderer's fight ends in the murderer state.
	r.Put(7)
	for i := 0; i < 19; i++ {
		if s, set := r.Tick(nil, 1200, false); set {
			if s != StateMurderer {
				t.Fatalf("state %d", s)
			}
			break
		}
	}
	// A party member's entry is dropped at once.
	var p Relations
	p.Put(9)
	p.Put(10)
	p.Tick(func(uid uint32) bool { return uid == 9 }, 0, false)
	if p.Has(9) || !p.Has(10) {
		t.Fatal("party entry")
	}
}

func TestAssault(t *testing.T) {
	a := Side{Level: 40}
	tg := Side{Level: 40}
	var rel Relations
	// A plain hit on a neutral player: a murder attack.
	if !Assault(&rel, a, tg, 5, false, false, true) || !rel.Has(5) {
		t.Fatal("plain")
	}
	// A hit on a murderer is lawful.
	rel = Relations{}
	if Assault(&rel, a, Side{Level: 40, State: StateMurderer}, 5, false, false, true) || rel.Has(5) {
		t.Fatal("murderer target")
	}
	// Cape enemies: lawful; the same team: not.
	if Assault(&rel, Side{Level: 40, Cape: CapeRed}, Side{Level: 40, Cape: CapeBlue}, 5, false, false, true) {
		t.Fatal("cape enemies")
	}
	if !Assault(&rel, Side{Level: 40, Cape: CapeRed}, Side{Level: 40, Cape: CapeRed}, 5, false, false, true) {
		t.Fatal("same team")
	}
	// A caped attacker on an uncaped player: a murder attack.
	rel = Relations{}
	if !Assault(&rel, Side{Level: 40, Cape: CapeRed}, tg, 5, false, false, true) {
		t.Fatal("caped on uncaped")
	}
	// Job enemies and guild-war enemies: lawful.
	if Assault(&rel, Side{Level: 40, InJob: true}, Side{Level: 40, InJob: true}, 6, true, false, true) {
		t.Fatal("job enemies")
	}
	if Assault(&rel, Side{Level: 40, Guild: true}, Side{Level: 40, Guild: true}, 6, false, true, true) {
		t.Fatal("war")
	}
	// An assaulter stays one (no second state change); the entry refreshes.
	if Assault(&rel, Side{Level: 40, State: StateAssaulter}, tg, 5, false, false, true) {
		t.Fatal("already an assaulter")
	}
	// The same party: only an existing entry is refreshed.
	var pr Relations
	if Assault(&pr, Side{Level: 40, PartyID: 3}, Side{Level: 40, PartyID: 3}, 8, false, false, true) || pr.Has(8) {
		t.Fatal("party")
	}
}
