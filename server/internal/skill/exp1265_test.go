package skill

import (
	"context"
	"math/rand"
	"sync"
	"testing"
)

// Round 1265: the one statement answers what the memory store does, kill for
// kill, and kills at the same time lose nothing.
func TestSkillExpInOneStatement(t *testing.T) {
	s, m, ctx := openTestSQLStore(t), NewMemStore(), context.Background()
	const id = 1265
	for i := range 300 {
		sexp := rand.Int63n(1300)
		if i%50 == 0 {
			sexp = int64(i / 50 * 400)
		}
		g1, t1, err := s.AddSkillExp(ctx, id, sexp)
		if err != nil {
			t.Fatal(err)
		}
		g2, t2, _ := m.AddSkillExp(ctx, id, sexp)
		if g1 != g2 || t1 != t2 {
			t.Fatalf("kill %d of %d: gained %d total %d, want %d and %d", i, sexp, g1, t1, g2, t2)
		}
	}
	before, _ := s.SkillPoints(ctx, id+1)
	var all sync.WaitGroup
	var mu sync.Mutex
	gained := 0
	for range 8 {
		all.Go(func() {
			for range 50 {
				g, _, err := s.AddSkillExp(ctx, id+1, 130)
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				gained += g
				mu.Unlock()
			}
		})
	}
	all.Wait()
	if after, _ := s.SkillPoints(ctx, id+1); after-before != 130 || gained != 130 {
		t.Errorf("8 x 50 kills of 130: %d points, %d told, want 130", after-before, gained)
	}
}
