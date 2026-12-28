package grounditem

import (
	"math/rand/v2"
	"testing"
	"time"
)

// Round 1269: the queues give back what a look through the whole ground did,
// at every step of a long run of drops, pick-ups and items no longer busy.
func TestTheDueQueuesAgreeWithTheWholeGround(t *testing.T) {
	h := NewHub()
	now := time.Now()
	h.now = func() time.Time { return now }
	h.SetRulesLookup(func(id int64) DropRules {
		return DropRules{Bound: id%5 == 0, DecayTimeMs: int(20000 + id%7*15000)}
	})
	rng := rand.New(rand.NewPCG(12, 69))
	var ids []int64
	released, expired := 0, 0
	for range 4000 {
		now = now.Add(time.Duration(rng.IntN(400)) * time.Millisecond)
		for range rng.IntN(4) {
			ids = append(ids, h.Drop("z", int64(rng.IntN(40)+1), 1, false, 0, 0, 0, int64(rng.IntN(3))).ID)
		}
		if len(ids) > 0 && rng.IntN(2) == 0 {
			id := ids[max(0, len(ids)-1-rng.IntN(60))]
			if rng.IntN(2) == 0 {
				h.Remove(id)
			} else {
				h.Release(id)
			}
		}
		if rng.IntN(3) > 0 {
			continue
		}
		wantFree, wantGone := map[int64]bool{}, map[int64]bool{}
		for id, it := range h.items {
			if !now.Before(it.ExpiresAt) {
				wantGone[id] = true
			} else if !it.Bound && it.OwnerID != 0 && !now.Before(it.DroppedAt.Add(OwnershipWindow)) {
				wantFree[id] = true
			}
		}
		for what, c := range map[string]struct {
			got  []Item
			want map[int64]bool
		}{"released": {h.ReleaseOwnerships(), wantFree}, "expired": {h.Expire(), wantGone}} {
			if len(c.got) != len(c.want) {
				t.Fatalf("%s: %d items, want %d", what, len(c.got), len(c.want))
			}
			for i, it := range c.got {
				if !c.want[it.ID] || i > 0 && c.got[i-1].ID >= it.ID {
					t.Fatalf("%s: item %d is wrong or out of order", what, it.ID)
				}
			}
		}
		released, expired = released+len(wantFree), expired+len(wantGone)
	}
	if released < 100 || expired < 100 {
		t.Fatalf("only %d released and %d expired: the run shows nothing", released, expired)
	}
}

func BenchmarkSweep(b *testing.B) {
	h := NewHub()
	now := time.Now()
	h.now = func() time.Time { return now }
	for i := range 100000 {
		now = now.Add(time.Millisecond)
		h.Drop("z", 1, 1, false, float32(i%4000), 0, 0, 7)
	}
	b.ResetTimer()
	for range b.N {
		h.ReleaseOwnerships()
		h.Expire()
	}
}
