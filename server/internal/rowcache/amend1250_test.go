package rowcache

import (
	"context"
	"testing"
	"time"
)

// Round 1250: a write that knows what it changed keeps the value, and drops
// it when anything else changed the row meanwhile.
func TestAmendKeepsTheValueOnlyAlone(t *testing.T) {
	ctx := context.Background()
	c := New(func(v int) int { return v })
	add := func(v int) int { return v + 1 }
	put := func(v int) {
		_, ticket, _ := c.Get(ctx, 1)
		c.Put(ticket, v)
	}
	want := func(when string, v int, kept bool) {
		t.Helper()
		if got, _, ok := c.Get(ctx, 1); ok != kept || ok && got != v {
			t.Fatalf("%s: %d %v, want %d %v", when, got, ok, v, kept)
		}
	}
	c.Amend(ctx, 1)(add)
	want("nothing was kept", 0, false)
	put(5)
	done := c.Amend(ctx, 1)
	want("during the write", 0, false)
	done(add)
	want("after it", 6, true)
	c.Amend(ctx, 1)(nil)
	want("a write that failed", 0, false)
	put(5)
	want("a read right after it, which may have missed it", 0, false)
	now := time.Now().Add(unsure + time.Second)
	c.now = func() time.Time { return now }

	put(5)
	a, b := c.Amend(ctx, 1), c.Amend(ctx, 1)
	a(add)
	b(add)
	want("two at once", 0, false)

	put(5)
	a = c.Amend(ctx, 1)
	c.Writing(ctx, 1)()
	a(add)
	want("a plain write during it", 0, false)

	put(5)
	a = c.Amend(ctx, 1)
	c.Forget(1)
	a(add)
	want("forgotten during it", 0, false)

	var none *Cache[int]
	none.Amend(ctx, 1)(add)
}
