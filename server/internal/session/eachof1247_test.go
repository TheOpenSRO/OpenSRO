package session

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestEachOfRunsEveryItemOnceAndAFewAtATime(t *testing.T) {
	for _, n := range []int{0, 1, 2, passWorkers, 500} {
		items := make([]int, n)
		for i := range items {
			items[i] = i
		}
		var mu sync.Mutex
		seen := map[int]int{}
		var now, most atomic.Int64
		eachOf(items, func(i int) {
			most.Store(max(most.Load(), now.Add(1)))
			mu.Lock()
			seen[i]++
			mu.Unlock()
			now.Add(-1)
		})
		if len(seen) != n {
			t.Fatalf("%d of %d items ran", len(seen), n)
		}
		for i, times := range seen {
			if times != 1 {
				t.Fatalf("item %d ran %d times", i, times)
			}
		}
		if most.Load() > passWorkers {
			t.Fatalf("%d items at once, at most %d", most.Load(), passWorkers)
		}
	}
}

// One character's slow answer holds up nobody else's.
func TestEachOfDoesNotWaitForASlowItem(t *testing.T) {
	release := make(chan struct{})
	var others atomic.Int64
	done := make(chan struct{})
	go func() {
		eachOf([]int{0, 1, 2, 3, 4, 5}, func(i int) {
			if i == 0 {
				<-release
				return
			}
			others.Add(1)
		})
		close(done)
	}()
	for deadline := time.Now().Add(5 * time.Second); others.Load() < 5; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d of 5 others ran beside a slow one", others.Load())
		}
	}
	select {
	case <-done:
		t.Fatal("the pass ended before its slow item")
	default:
	}
	close(release)
	<-done
}
