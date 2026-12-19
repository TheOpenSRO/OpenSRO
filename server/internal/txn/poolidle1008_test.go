package txn

import (
	"context"
	"sync"
	"testing"
)

// Round 1008: a pool whose use swings between a few and all of its
// connections keeps them, and does not close one on every release above
// half of the cap to open it again on the next burst.
func TestABusyPoolKeepsItsConnections(t *testing.T) {
	const size = 8
	db, err := OpenPool(testDSN(), size)
	if err != nil {
		t.Skipf("no test postgres: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	for round := 0; round < 20; round++ {
		// A burst that takes every connection at once, then lets them all go.
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < size; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				conn, err := db.Conn(ctx)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				<-start
				if _, err := conn.ExecContext(ctx, `SELECT 1`); err != nil {
					t.Error(err)
				}
			}()
		}
		// Every goroutine holds its connection before any lets go.
		for db.Stats().InUse < size {
			if t.Failed() {
				break
			}
		}
		close(start)
		wg.Wait()
	}
	st := db.Stats()
	if st.MaxIdleClosed != 0 {
		t.Errorf("%d connections were closed for being idle above the limit; want none", st.MaxIdleClosed)
	}
	if st.OpenConnections != size {
		t.Errorf("%d connections open after the bursts, want %d kept", st.OpenConnections, size)
	}
}
