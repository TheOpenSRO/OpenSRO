package rowcache

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1262: a change made in a transaction is kept when all of it stands,
// and in every other case the value is dropped.
func TestAmendInATransaction(t *testing.T) {
	dsn := os.Getenv("OPENSRO_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("no test database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, run := context.Background(), txn.Runner{DB: db}
	boom := errors.New("half-way")
	add := func(v int) int { return v + 1 }
	cases := []struct {
		name string
		do   func(ctx context.Context, c *Cache[int]) error
		kept bool
	}{
		{"committed", func(ctx context.Context, c *Cache[int]) error { c.Amend(ctx, 1)(add); return nil }, true},
		{"rolled back", func(ctx context.Context, c *Cache[int]) error { c.Amend(ctx, 1)(add); return boom }, false},
		{"the write failed", func(ctx context.Context, c *Cache[int]) error { c.Amend(ctx, 1)(nil); return nil }, false},
		{"two writes", func(ctx context.Context, c *Cache[int]) error { c.Amend(ctx, 1)(add); c.Amend(ctx, 1)(add); return nil }, false},
		{"nested, committed", func(ctx context.Context, c *Cache[int]) error {
			return run.Run(ctx, func(ctx context.Context) error { c.Amend(ctx, 1)(add); return nil })
		}, true},
		{"nested, undone and carried on", func(ctx context.Context, c *Cache[int]) error {
			_ = run.Run(ctx, func(ctx context.Context) error { c.Amend(ctx, 1)(add); return boom })
			return nil
		}, false},
	}
	for _, tc := range cases {
		c := New(func(v int) int { return v })
		_, ticket, _ := c.Get(ctx, 1)
		c.Put(ticket, 5)
		_ = run.Run(ctx, func(in context.Context) error {
			err := tc.do(in, c)
			if _, _, ok := c.Get(ctx, 1); ok {
				t.Errorf("%s: a value was answered before the end", tc.name)
			}
			return err
		})
		if v, _, ok := c.Get(ctx, 1); ok != tc.kept || ok && v != 6 {
			t.Errorf("%s: %d %v afterwards, want kept %v", tc.name, v, ok, tc.kept)
		}
		// After one that did not clearly stand, a read is not kept either.
		if _, ticket, ok := c.Get(ctx, 1); !ok && (ticket == nil) != (tc.name != "two writes") {
			t.Errorf("%s: a ticket %v right afterwards", tc.name, ticket != nil)
		}
	}
}

// A plain write whose context ended may have happened or not, and a sweep
// does not make that forgotten.
func TestNothingIsKeptAfterAnUnsureWrite(t *testing.T) {
	c := New(func(v int) int { return v })
	now := time.Now()
	c.now = func() time.Time { return now }
	c.Get(context.Background(), 1)
	now = now.Add(2 * Age)
	ctx, cancel := context.WithCancel(context.Background())
	done := c.Writing(ctx, 1)
	cancel()
	done()
	c.Get(context.Background(), 2) // sweeps
	if _, ticket, _ := c.Get(context.Background(), 1); ticket != nil {
		t.Error("kept right after a write nobody knows the end of")
	}
	now = now.Add(unsure)
	if _, ticket, _ := c.Get(context.Background(), 1); ticket == nil {
		t.Error("still not kept long after it")
	}
	c.Writing(context.Background(), 1)()
	if _, ticket, _ := c.Get(context.Background(), 1); ticket == nil {
		t.Error("not kept after a write that went well")
	}
}
