package combine

import (
	"runtime"
	"sync"
	"testing"
)

func TestEveryWorkRunsOnceUnderTheLock(t *testing.T) {
	var mu sync.RWMutex
	var n Line
	var all sync.WaitGroup
	count, in := 0, false // the race detector watches these
	seen := make([]int, 64)
	for g := range 64 {
		all.Go(func() {
			for i := range 500 {
				ran := false
				n.Do(&mu, func() {
					if in {
						t.Error("two at once")
					}
					in = true
					count++
					if seen[g] != i {
						t.Errorf("goroutine %d: work %d after %d", g, i, seen[g])
					}
					seen[g]++
					ran = true
					in = false
				})
				if !ran {
					t.Error("back before the work was done")
				}
				if i%50 == 0 { // others beside the line
					mu.Lock()
					count++
					mu.Unlock()
					mu.RLock()
					_ = count
					mu.RUnlock()
				}
			}
		})
	}
	all.Wait()
	if count != 64*510 {
		t.Errorf("%d works done, want %d", count, 64*510)
	}
}

// A panic goes to the one whose work it was; the line and the lock go on.
func TestAPanicIsItsOwners(t *testing.T) {
	var mu sync.Mutex
	var n Line
	mu.Lock()
	var all sync.WaitGroup
	for i := range 10 {
		all.Go(func() {
			defer func() {
				if got := recover(); (got != nil) != (i == 3) {
					t.Errorf("work %d: %v", i, got)
				}
			}()
			n.Do(&mu, func() {
				if i == 3 {
					panic("three")
				}
			})
		})
	}
	for runtime.NumGoroutine() < 12 {
		runtime.Gosched()
	}
	mu.Unlock()
	all.Wait()
	n.Do(&mu, func() {})
}
