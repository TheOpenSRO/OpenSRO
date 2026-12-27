package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// CreditAttacker's immobile-monster guard (s:0x5473c0): a monster with no
// walk or run speed credits only an attacker inside its sight range (row
// +0x14); a farther blow leaves it IDLE and its seat hate is zero.
func TestThreatImmobileMonsterRefusesOutOfSightAttacker(t *testing.T) {
	battleForTest(t, true)
	s := &threatStage{f: startBattleFixture(t, 8946, 200, 0), now: aiT0}
	s.bram = s.addPlayer(t, "Bram", 50, 0)
	s.m = *s.f.monsters.SpawnHatched("jangan", combat.Species{Name: "Fixed", CodeName: "MOB_FIXED"}, 0, 0, 0, 100000, 0, 1, 0, combat.Hatch{Tactics: &combat.Tactics{SightRange: 100}})
	s.tick()
	s.blow(s.f.aria, 10) // Aria is 200 away, outside sight
	s.tick()
	if tt, target, _ := s.seats(t); stateOf(t, s.f.a, s.m.ID) != ai.StateIdle || target != 0 || tt.Target.ID != 0 {
		t.Fatalf("an out-of-sight blow engaged: target %d, seat %+v, state %v", target, tt.Target, stateOf(t, s.f.a, s.m.ID))
	}
	s.blow(s.bram, 10) // Bram is 50 away, inside sight
	s.tick()
	if tt, target, _ := s.seats(t); stateOf(t, s.f.a, s.m.ID) != ai.StateBattle || target != s.bram || tt.Target.ID != s.bram || tt.Target.Hate <= 0 {
		t.Fatalf("an inside-sight blow did not engage: target %d, seat %+v, state %v", target, tt.Target, stateOf(t, s.f.a, s.m.ID))
	}
}
