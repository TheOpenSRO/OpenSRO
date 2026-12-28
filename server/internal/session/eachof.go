package session

import (
	"sync"
	"sync/atomic"
)

// passWorkers is how many characters a pass that waits on the database works
// on at once (round 1247). OURS: one after another, thousands of them took
// longer than the pass's period, most of it spent waiting for an answer.
const passWorkers = 8

// eachOf runs do for every item, up to passWorkers at a time, and returns when
// all are done. For passes whose items have nothing to do with one another.
func eachOf[T any](items []T, do func(T)) {
	if len(items) < 2 {
		for _, it := range items {
			do(it)
		}
		return
	}
	var next atomic.Int64
	work := func() {
		for {
			i := int(next.Add(1)) - 1
			if i >= len(items) {
				return
			}
			do(items[i])
		}
	}
	var wg sync.WaitGroup
	for range min(passWorkers, len(items)) - 1 {
		wg.Go(work)
	}
	work()
	wg.Wait()
}
