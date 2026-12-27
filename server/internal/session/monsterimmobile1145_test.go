package session

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// CreditAttacker's immobile-monster guard (s:0x5473c0): a unique with no
// walk or run speed credits only an attacker inside its sight range (row
// +0x14); a farther blow leaves it IDLE and its seat hate is zero.
func TestThreatImmobileMonsterRefusesOutOfSightAttacker(t *testing.T) {
	battleForTest(t, true)
	s := &threatStage{f: startBattleFixture(t, 8946, 200, 0), now: aiT0}
	s.bram = s.addPlayer(t, "Bram", 50, 0)
	s.m = *s.f.monsters.SpawnHatched("jangan", combat.Species{Name: "Fixed", CodeName: "MOB_FIXED", Rarity: combat.RarityUnique}, 0, 0, 0, 100000, 0, 1, 0, combat.Hatch{Tactics: &combat.Tactics{SightRange: 100}})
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

// The guard is the unique's alone (GetMonsterClass 3, s:0x547416): an immobile
// monster of another class, and a unique that can move, engage an attacker
// from beyond their sight range.
func TestThreatOutOfSightGuardIsTheImmobileUniquesOnly(t *testing.T) {
	for i, sp := range []combat.Species{
		{Name: "Fixed", CodeName: "MOB_FIXED_GENERAL"},
		{Name: "Mover", CodeName: "MOB_MOVER_UNIQUE", Rarity: combat.RarityUnique, WalkSpeed: 8, RunSpeed: 22},
	} {
		t.Run(sp.Name, func(t *testing.T) {
			battleForTest(t, true)
			s := &threatStage{f: startBattleFixture(t, int64(8950+i), 200, 0), now: aiT0}
			s.m = *s.f.monsters.SpawnHatched("jangan", sp, 0, 0, 0, 100000, 0, 1, 0, combat.Hatch{Tactics: &combat.Tactics{SightRange: 100}})
			s.tick()
			s.blow(s.f.aria, 10)
			s.tick()
			if tt, target, _ := s.seats(t); stateOf(t, s.f.a, s.m.ID) != ai.StateBattle || target != s.f.aria {
				t.Fatalf("an out-of-sight blow did not engage: target %d, seat %+v, state %v", target, tt.Target, stateOf(t, s.f.a, s.m.ID))
			}
		})
	}
}

// An immobile unique already in BATTLE leaves it (IDLE) when a further blow
// comes from outside its sight range.
func TestThreatImmobileMonsterLeavesBattleOutOfSight(t *testing.T) {
	battleForTest(t, true)
	s := &threatStage{f: startBattleFixture(t, 8947, 50, 0), now: aiT0}
	s.m = *s.f.monsters.SpawnHatched("jangan", combat.Species{Name: "Fixed", CodeName: "MOB_FIXED", Rarity: combat.RarityUnique, Level: 1}, 0, 0, 0, 100000, 0, 1, 0, combat.Hatch{Tactics: &combat.Tactics{SightRange: 100}})
	s.tick()
	s.blow(s.f.aria, 10)
	s.tick()
	if stateOf(t, s.f.a, s.m.ID) != ai.StateBattle {
		t.Fatal("setup: the near blow did not engage")
	}
	e, _ := s.f.hub.EntityByCharacterID(s.f.aria)
	s.f.hub.Relocate(e.Session, world.Position{X: 300, Z: 0}, world.MoveRelocate, 0)
	s.blow(s.f.aria, 10)
	s.tick()
	tt, _, _ := s.seats(t)
	if st := stateOf(t, s.f.a, s.m.ID); st != ai.StateIdle || tt.Target.Hate != 0 {
		t.Fatalf("an out-of-sight blow in BATTLE left state %v, target hate %d; want IDLE and 0", st, tt.Target.Hate)
	}
}

// The non-BATTLE aggro link runs before CreditAttacker, so an immobile victim
// still alerts a mobile neighbour on an out-of-sight blow, while an immobile
// neighbour's own credit refuses it.
func TestThreatImmobileAggroLinkRespectsBothSides(t *testing.T) {
	for _, c := range []struct {
		name                        string
		neighbourImmobile, wantLink bool
	}{
		{"mobile neighbour links", false, true},
		{"immobile neighbour refuses", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			battleForTest(t, true)
			f := startBattleFixture(t, 8948, 200, 0)
			s := &linkStage{f: f, seed: 8948}
			s.parties = party.NewHub()
			f.a.parties = s.parties
			s.leader = party.Member{Session: f.ariaSession(t), CharacterID: f.aria, Name: "Aria", Level: party.MinCreatorLevel}
			s.addMate(t, "Bram", 0, 500)
			s.ids = append(s.ids, f.monsters.SpawnHatched("jangan", combat.Species{Name: "Fixed", CodeName: "MOB_FIXED", Rarity: combat.RarityUnique, Level: 1}, 30, 0, 0, 1000, 0, 15, 0, combat.Hatch{HomeX: 30, HomeZ: 0, Tactics: &combat.Tactics{SightRange: 100}}).ID)
			var nb combat.Species
			hatch := combat.Hatch{HomeX: 30, HomeZ: 30}
			if c.neighbourImmobile {
				nb = combat.Species{Name: "FixedB", CodeName: "MOB_FIXED_B", Rarity: combat.RarityUnique, Level: 1}
				hatch.Tactics = &combat.Tactics{SightRange: 100}
			} else {
				nb = chaseMangyang
			}
			s.ids = append(s.ids, f.monsters.SpawnHatched("jangan", nb, 30, 0, 30, 1000, 0, 15, 0, hatch).ID)
			s.strike(t)
			battle := stateOf(t, f.a, s.ids[1]) == ai.StateBattle
			if battle != c.wantLink {
				t.Fatalf("neighbour in BATTLE = %v, want %v", battle, c.wantLink)
			}
		})
	}
}
