package txn

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Round 1262: while the next block is on its way the drops go on with what is
// left, and one that finds nothing left ends with its own context.
func TestSerialsNeverWaitWhileSomeAreLeft(t *testing.T) {
	db := openDB(t)
	s := &Serials{DB: db, buf: []int64{5, 6}, next: &serialFetch{done: make(chan struct{})}}
	for want := int64(5); want <= 6; want++ {
		if v, err := s.Next(context.Background()); err != nil || v != want {
			t.Fatalf("Next = %d, %v; want %d", v, err, want)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.Next(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Next with none left = %v, want the caller's deadline", err)
	}
	// The block that arrives serves whoever waits; one that fails says so.
	late := s.next
	go s.fetch(late)
	a, err := s.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Next(context.Background())
	if err != nil || a == b {
		t.Fatalf("serials %d and %d, %v", a, b, err)
	}
	failed := &serialFetch{done: make(chan struct{}), err: errors.New("no database")}
	close(failed.done)
	if _, err := (&Serials{DB: db, next: failed}).Next(context.Background()); err == nil {
		t.Fatal("a failed block gave a serial")
	}
}
