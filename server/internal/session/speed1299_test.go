package session

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1299: a param read from the three sources is what the merged table
// says, for every mix of them.
func TestStatSumsReadWhatAMergeSays(t *testing.T) {
	rng := rand.New(rand.NewSource(1299))
	some := func() map[int]buff.Totals {
		if rng.Intn(4) == 0 {
			return nil
		}
		m := map[int]buff.Totals{}
		for range rng.Intn(6) {
			v := buff.Totals{Flat: float64(rng.Intn(200) - 100), Pct: float64(rng.Intn(60) - 30)}
			if rng.Intn(2) == 0 {
				v.HasMult, v.Mult = true, float64(rng.Intn(30))/10
			}
			m[rng.Intn(8)] = v
		}
		return m
	}
	both := 0
	for range 5000 {
		s := statSums{some(), some(), some()}
		all := mergeTotals(mergeTotals(s.buffs, s.passives), s.avatars)
		for param := range 8 {
			want, has := all[param]
			if got, ok := s.of(param); ok != has || got != want {
				t.Fatalf("param %d of %+v: %+v %v, want %+v %v", param, s, got, ok, want, has)
			}
			if _, b := s.buffs[param]; b && has {
				if _, p := s.passives[param]; p {
					both++
				}
			}
		}
	}
	if both < 100 {
		t.Fatalf("only %d params had more than one source", both)
	}
}

// A brain given to another monster has nothing of the last one: it is what a
// new one is, field for field, and its states are its own.
func TestASpareBrainIsANewOne(t *testing.T) {
	monsters := combat.NewHub()
	first := monsters.SpawnSpecies("world", testMangyang, 0, 0, 0, 100, 1, 1, 1)
	second := monsters.SpawnSpecies("world", testMangyang, 500, 0, 500, 100, 1, 1, 1)
	a := newMonsterAI(world.NewHub(), monsters, nil, MonsterAIConfig{}, rand.New(rand.NewSource(1)), nil)
	a.now = time.Unix(1000, 0)
	old := a.newBrain(*first)
	a.dispatch(old, ai.MsgSpawned)
	old.target, old.seenTick, old.dwellMs, old.lastHP, old.hpSeen = 9, 77, 5, 3, true
	old.scanDueAt, old.trigFired, old.damageTaken = a.now, []bool{true}, 12
	fresh := a.newBrain(*second)
	a.spare = append(a.spare, old)
	again := a.newBrain(*second)
	if again != old || len(a.spare) != 0 {
		t.Fatalf("the spare brain was not used (%d left)", len(a.spare))
	}
	if st := again.machine.State(); st != ai.StateSpawn {
		t.Fatalf("it starts in %v, want SPAWN", st)
	}
	machine := again.machine
	x, y := *again, *fresh
	x.machine, y.machine = nil, nil
	if a, b := fmt.Sprintf("%+v", x), fmt.Sprintf("%+v", y); a != b {
		t.Fatalf("a spare brain:\n%s\na new one:\n%s", a, b)
	}
	again.machine = machine
	a.dispatch(again, ai.MsgSpawned)
	if again.machine.State() != ai.StateIdle || !again.enteredAt.Equal(a.now) {
		t.Fatalf("its states act on another brain: %v, entered %v", again.machine.State(), again.enteredAt)
	}
}
