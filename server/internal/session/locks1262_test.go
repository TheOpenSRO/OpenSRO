package session

import (
	"math/rand"
	"sync"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// Round 1262: a blow is noted while a monster pass holds the pass's own lock.
func TestBlowsDoNotWaitForTheMonsterPass(t *testing.T) {
	was := monsterBattle.Load()
	monsterBattle.Store(true)
	defer monsterBattle.Store(was)
	monsters := combat.NewHub()
	a := &monsterAI{monsters: monsters, struck: map[int64]struckEvent{}}
	old := monsterAIRuntime.Swap(a)
	defer monsterAIRuntime.Store(old)
	a.mu.Lock() // the pass under way
	defer a.mu.Unlock()
	done := make(chan struct{})
	go func() { defer close(done); noteBlow(monsters, 7, 1, blowRecord{attacker: 1, damage: 3}) }()
	<-done
	a.struckMu.Lock()
	defer a.struckMu.Unlock()
	if n := len(a.struck[7].blows); n != 1 {
		t.Fatalf("%d blows noted, want 1", n)
	}
}

// The game's dice are rolled by many at once without a lock, over the whole
// range (run with -race).
func TestSharedDiceNeedNoLock(t *testing.T) {
	dice := rand.New(sharedDice{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var seen [101]int
			for range 40000 {
				seen[dice.Intn(101)]++
			}
			for v, n := range seen { // 396 expected, deviation 20
				if n < 250 || n > 560 {
					t.Errorf("%d came up %d times of 40000", v, n)
				}
			}
		}()
	}
	wg.Wait()
}

// A chain of its own number each, however many start at once; ending one
// leaves the others.
func TestChainGenerationsAreUnique(t *testing.T) {
	const n = 500
	gens := make([]uint64, n)
	var wg sync.WaitGroup
	for i := range gens {
		wg.Add(1)
		go func() { defer wg.Done(); gens[i] = nextChain(int64(-1000 - i)) }()
	}
	wg.Wait()
	seen := map[uint64]bool{}
	for i, g := range gens {
		if seen[g] || !chainCurrent(int64(-1000-i), g) {
			t.Fatalf("generation %d is shared or not current", g)
		}
		seen[g] = true
		cancelChain(int64(-1000 - i))
		if chainCurrent(int64(-1000-i), g) {
			t.Fatal("a cancelled chain is still current")
		}
	}
}
