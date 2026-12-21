package charlock

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// countingStore counts the wrong entries the service recorded: one for every
// wrong PIN it compared with the stored one.
type countingStore struct {
	Store
	compared atomic.Int32
}

func (c *countingStore) RecordFailure(ctx context.Context, accountID int64, max int, until time.Time) (int, time.Time, error) {
	c.compared.Add(1)
	return c.Store.RecordFailure(ctx, accountID, max, until)
}

// Round 1021: many logins guessing at the same moment get MaxFailures tries
// between them. What counts is how many PINs were compared, not how many were
// answered "wrong": a right one among those compared after the lock landed
// would open the account.
func TestServiceGuessesAtOnceShareTheTries(t *testing.T) {
	eachStore(t, func(t *testing.T, s Store) {
		ctx := context.Background()
		cs := &countingStore{Store: s}
		svc, _ := newService(cs, false)
		svc.Create(ctx, 1, "1234")
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range 40 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if i%2 == 0 {
					svc.Verify(ctx, 1, "0000", false, "")
				} else {
					svc.Remove(ctx, 1, "0000")
				}
			}()
		}
		close(start)
		wg.Wait()
		if n := cs.compared.Load(); n != MaxFailures {
			t.Fatalf("40 guesses at once: %d PINs were compared, want %d", n, MaxFailures)
		}
		if c, _ := svc.Verify(ctx, 1, "1234", false, ""); c != Locked {
			t.Fatalf("the right PIN afterwards: %d, want Locked", c)
		}
	})
}
