package charlock

import (
	"context"
	"testing"
	"time"
)

// Round 1022: locks in a row last 30 minutes, 2 hours, then 24 hours each;
// waiting one out does not shorten the next, and a right entry starts over.
func TestServiceLocksInARowLastLonger(t *testing.T) {
	eachStore(t, func(t *testing.T, s Store) {
		ctx := context.Background()
		svc, clk := newService(s, false)
		svc.Create(ctx, 1, "1234")
		lock := func(want time.Duration) {
			t.Helper()
			for i := 1; i < MaxFailures; i++ {
				if c, err := svc.Verify(ctx, 1, "0000", false, ""); c != WrongPin {
					t.Fatalf("wrong %d: %d %v", i, c, err)
				}
			}
			if c, err := svc.Verify(ctx, 1, "0000", false, ""); c != Locked {
				t.Fatalf("the last wrong one: %d %v, want Locked", c, err)
			}
			if st, _, _ := svc.Query(ctx, 1, "", false); st.LockedFor != want {
				t.Fatalf("locked for %v, want %v", st.LockedFor, want)
			}
			clk.t = clk.t.Add(want - time.Second)
			if c, _ := svc.Verify(ctx, 1, "1234", false, ""); c != Locked {
				t.Fatalf("1 s before the end: %d, want Locked", c)
			}
			clk.t = clk.t.Add(time.Second)
		}
		for _, want := range []time.Duration{30 * time.Minute, 2 * time.Hour, 24 * time.Hour, 24 * time.Hour} {
			lock(want)
		}
		// A right entry, with no wrong one since the lock, starts over.
		if c, _ := svc.Verify(ctx, 1, "1234", false, ""); c != OK {
			t.Fatalf("the right PIN after the lock: %d", c)
		}
		lock(30 * time.Minute)
	})
}

// A table from before round 1022 has no locks column: opening the store adds
// it, and a lock already running keeps its end.
func TestSQLStoreAddsTheLocksColumn(t *testing.T) {
	ctx := context.Background()
	s := openTestSQLStore(t)
	until := t0.Add(LockFor)
	if _, err := s.db.Exec(`ALTER TABLE character_locks DROP COLUMN locks`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO character_locks (account_id, pin_hash, failures, locked_until) VALUES (1, 'x', 3, $1)`, until); err != nil {
		t.Fatal(err)
	}
	again, err := NewSQLStore(s.db)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := again.Get(ctx, 1)
	if err != nil || rec.Locks != 0 || rec.Failures != 3 || !rec.LockedUntil.Equal(until) {
		t.Fatalf("after the migration: %+v, %v", rec, err)
	}
}
