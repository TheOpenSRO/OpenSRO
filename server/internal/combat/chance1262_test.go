package combat

import (
	"math/rand"
	"testing"
)

// Round 1262: a roll waits for no other actor's, and forgetting an actor
// drops its own streaks only.
func TestChanceRollsWaitForNoOtherActor(t *testing.T) {
	tr, r := NewChanceTracker(), rand.New(rand.NewSource(1))
	other := tr.shard(2)
	other.mu.Lock() // another actor's roll under way
	done := make(chan struct{})
	go func() { defer close(done); RollChanceTracked(30, r, tr, 1, ChanceCritical); tr.Forget(1) }()
	<-done
	other.mu.Unlock()
	for id := int64(1); id <= 2*chanceShards; id++ {
		RollChanceTracked(30, r, tr, id, ChanceCritical)
		RollChanceTracked(30, r, tr, id, ChanceBlock)
	}
	tr.Forget(1)
	if _, ok := tr.Accumulated(1, ChanceBlock); ok {
		t.Fatal("actor 1's streak outlived Forget")
	}
	for id := int64(2); id <= 2*chanceShards; id++ { // 65 shares 1's shard
		if _, ok := tr.Accumulated(id, ChanceCritical); !ok {
			t.Fatalf("actor %d lost its streak to another's Forget", id)
		}
	}
}
