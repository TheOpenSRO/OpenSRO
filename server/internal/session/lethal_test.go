package session

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The first write kills, but its store response arrives last. The other
// worker has already read the zero and tried to claim the kill.
type delayedLethalStore struct {
	character.Store
	n                     atomic.Int32
	wrote, second, resume chan struct{}
}

func (s *delayedLethalStore) ApplyDamage(ctx context.Context, id int64, amount int) (int, bool, error) {
	hp, died, err := s.Store.ApplyDamage(ctx, id, amount)
	if amount > 0 {
		switch s.n.Add(1) {
		case 1:
			close(s.wrote)
			<-s.resume
		case 2:
			close(s.second)
		}
	}
	return hp, died, err
}

func TestLethalBlowOwnsCreditAndPenalty(t *testing.T) {
	for _, capeFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "cape", false: "monster"}[capeFirst], func(t *testing.T) {
			deadStateForTest(t, true)
			_, loss := penaltyTableForTest(t)
			ctx := context.Background()
			f := startBattleFixture(t, 71, 0, 0)
			c, _ := f.chars.GetByID(ctx, f.aria)
			const start = 30000
			if err := f.chars.SetLeveling(ctx, f.aria, 11, start, c.StatPoints, c.Str, c.Int); err != nil {
				t.Fatal(err)
			}
			victim, _ := f.hub.EntityByCharacterID(f.aria)
			attacker := world.Entity{CharacterID: 90232, Level: 11, Zone: victim.Zone}
			capes.mu.Lock()
			capes.worn[attacker.CharacterID], capes.worn[f.aria] = pvp.CapeRed, pvp.CapeBlue
			capes.mu.Unlock()
			t.Cleanup(func() { dropCape(attacker.CharacterID); dropCape(f.aria); noteCapeDeath(f.aria, false) })
			store := &delayedLethalStore{Store: f.chars, wrote: make(chan struct{}), second: make(chan struct{}), resume: make(chan struct{})}
			deps := f.a.deps
			deps.chars = store
			cd := combatDeps{chars: store, hub: f.hub, eq: deps.eq, items: deps.items}
			type result struct {
				cape, died bool
				err        error
			}
			done := make(chan result, 2)
			hit := func(cape bool) {
				if cape {
					o := settlePvP(ctx, cd, attacker, uint32(attacker.CharacterID), pcTarget(victim), []pvpHit{{damage: 100000}})
					done <- result{true, o.died, nil}
					return
				}
				m := *f.monsters.SpawnSpecies("jangan", chaseMangyang, 8, 0, 0, 100000, 0, 100000, 0)
				o, err := monsterStrike(ctx, deps, m, combat.MonsterSkill{}, f.aria, 11)
				done <- result{false, o.died, err}
			}
			go hit(capeFirst)
			select {
			case <-store.wrote:
			case <-time.After(4 * time.Second):
				close(store.resume)
				t.Fatal("missing lethal write")
			}
			go hit(!capeFirst)
			select {
			case <-store.second:
			case <-time.After(4 * time.Second):
				close(store.resume)
				t.Fatal("missing competing write")
			}
			// A losing worker must not announce a death while the actual
			// killing blow is still returning from its database write.
			var results []result
			select {
			case got := <-done:
				results = append(results, got)
			case <-time.After(20 * time.Millisecond):
			}
			close(store.resume)
			for len(results) < 2 {
				select {
				case got := <-done:
					results = append(results, got)
				case <-time.After(4 * time.Second):
					t.Fatal("damage settlement blocked")
				}
			}
			for _, got := range results {
				if got.err != nil || got.died != (got.cape == capeFirst) {
					t.Errorf("first cape=%v, result %+v", capeFirst, got)
				}
			}
			after, _ := f.chars.GetByID(ctx, f.aria)
			want := int64(start)
			if !capeFirst {
				want -= loss
			}
			if after.HP != 0 || after.Exp != want || diedToCape(f.aria) != capeFirst || !deadCharacter(f.hub, f.aria) {
				t.Errorf("hp=%d exp=%d (want %d) cape=%v (want %v)", after.HP, after.Exp, want, diedToCape(f.aria), capeFirst)
			}
		})
	}
}
