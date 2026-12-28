package character

import (
	"context"
	"sync"
	"testing"
)

// Round 1254: a blow's and a heal's own write change the kept row's HP
// instead of dropping it, and the row stays what the table says.
func TestKeptHPFollowsBlowsAndHeals(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	plain := &SQLStore{db: s.db}
	ctx := context.Background()
	c, err := s.Create(ctx, 1, "KeptHP")
	if err != nil {
		t.Fatal(err)
	}
	same := func(after string, kept bool) {
		t.Helper()
		if _, _, ok := s.rows.Get(ctx, c.ID); ok != kept {
			t.Fatalf("after %s: the row is kept %v, want %v", after, ok, kept)
		}
		if err := s.FlushHP(ctx); err != nil { // written behind (round 1258)
			t.Fatal(err)
		}
		a, errA := s.GetByID(ctx, c.ID)
		b, errB := plain.GetByID(ctx, c.ID)
		if errA != nil || errB != nil || *a != *b {
			t.Fatalf("after %s: %+v (%v), the table says %+v (%v)", after, a, errA, b, errB)
		}
	}
	same("nothing", false)
	step := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		same(name, true)
	}
	_, _, err = s.ApplyDamage(ctx, c.ID, 5)
	step("a blow", err)
	_, err = s.Heal(ctx, c.ID, 3, 1000)
	step("a heal", err)
	_, err = s.Heal(ctx, c.ID, 5000, 40)
	step("a heal past the maximum", err)
	_, _, err = s.ApplyDamage(ctx, c.ID, 1<<20)
	step("the last blow", err)
	if _, _, err := s.ApplyDamage(ctx, c.ID, 5); err != nil {
		t.Fatal(err)
	}
	same("a blow on a body", true)
	if _, err := s.Heal(ctx, c.ID+1000, 1, 10); err != ErrNotFound {
		t.Fatalf("healing nobody: %v", err)
	}

	// Blows and heals at once, from many hands.
	if _, err := s.Heal(ctx, c.ID, 1000, 1000); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for range 40 {
				var err error
				if i%2 == 0 {
					_, _, err = s.ApplyDamage(ctx, c.ID, 3)
				} else {
					_, err = s.Heal(ctx, c.ID, 2, 1000)
				}
				if err != nil {
					t.Error(err)
				}
				if _, err := s.GetByID(ctx, c.ID); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if err := s.FlushHP(ctx); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetByID(ctx, c.ID)
	b, _ := plain.GetByID(ctx, c.ID)
	if *a != *b {
		t.Fatalf("after all of them: %+v, the table says %+v", a, b)
	}
}
