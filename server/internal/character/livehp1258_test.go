package character

import (
	"context"
	"math/rand"
	"sync"
	"testing"
	"time"
)

// Round 1258: the hit points kept in memory are what the row's own
// arithmetic gives, step for step, and the row holds them after a flush.
func TestLiveHPIsTheRowsArithmetic(t *testing.T) {
	s := openTestSQLStore(t)
	ctx := context.Background()
	plain := &SQLStore{db: s.db}
	live := &SQLStore{db: s.db}
	live.CacheRows()
	a, err := s.Create(ctx, 1, "RowHP")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Create(ctx, 1, "LiveHP")
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(1258))
	for step := 0; step < 400; step++ {
		n, limit := r.Intn(90), 60+r.Intn(200)
		var ha, hb int
		var da, db bool
		var ea, eb error
		switch r.Intn(8) {
		case 0, 1, 2:
			ha, da, ea = plain.ApplyDamage(ctx, a.ID, n)
			hb, db, eb = live.ApplyDamage(ctx, b.ID, n)
		case 3, 4:
			ha, ea = plain.Heal(ctx, a.ID, n, limit)
			hb, eb = live.Heal(ctx, b.ID, n, limit)
		case 5, 6:
			// The maximum the client is shown (MaxHP): the row's own formula
			// rounds the Str chain where MaxHP cuts it, so it could give one
			// point more.
			c, err := live.GetByID(ctx, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			want := c.MaxHP()
			if r.Intn(2) == 0 {
				eb = live.ResetHP(ctx, b.ID)
			} else {
				eb, want = live.RespawnHP(ctx, b.ID), respawnHP(want)
			}
			_, ea = s.db.Exec(`UPDATE characters SET hp = $1 WHERE id = $2`, want, a.ID)
		case 7:
			lv := 1 + r.Intn(100)
			ea = plain.SetLeveling(ctx, a.ID, lv, 5, 1, 20+lv, 20)
			eb = live.SetLeveling(ctx, b.ID, lv, 5, 1, 20+lv, 20)
			if r.Intn(2) == 0 {
				if err := live.FlushHP(ctx); err != nil {
					t.Fatal(err)
				}
			}
		}
		if ea != nil || eb != nil || ha != hb || da != db {
			t.Fatalf("step %d: row %d %v %v, live %d %v %v", step, ha, da, ea, hb, db, eb)
		}
		ca, err := plain.GetByID(ctx, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		cb, err := live.GetByID(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if ca.HP != cb.HP || ca.Level != cb.Level || ca.MaxLevel != cb.MaxLevel || ca.Str != cb.Str {
			t.Fatalf("step %d: row %+v, live %+v", step, ca, cb)
		}
	}
	if err := live.FlushHP(ctx); err != nil {
		t.Fatal(err)
	}
	ca, _ := plain.GetByID(ctx, a.ID)
	cb, _ := plain.GetByID(ctx, b.ID)
	if ca.HP != cb.HP {
		t.Fatalf("the row holds %d after a flush, want %d", cb.HP, ca.HP)
	}
	if _, _, err := live.ApplyDamage(ctx, 987654321, 1); err != ErrNotFound {
		t.Fatalf("a missing character: %v, want ErrNotFound", err)
	}
}

// A flush leaves a row another transaction holds, does not wait for it, and
// writes it later; a character's next entry finds what was owed.
func TestLiveHPFlushNeverWaits(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	ctx := context.Background()
	c, err := s.Create(ctx, 1, "Held")
	if err != nil {
		t.Fatal(err)
	}
	hp, _, err := s.ApplyDamage(ctx, c.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	row := func() (v int) {
		t.Helper()
		if err := s.db.QueryRow(`SELECT hp FROM characters WHERE id = $1`, c.ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE characters SET gold = gold + 1 WHERE id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.FlushHP(short); err != nil {
		t.Fatal(err)
	}
	if got := row(); got != c.HP {
		t.Fatalf("the held row was written: %d", got)
	}
	s.ForgetRow(c.ID)
	if got, _ := s.GetByID(ctx, c.ID); got.HP != hp {
		t.Fatalf("%d HP after an entry with the row held, want %d", got.HP, hp)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := s.FlushHP(ctx); err != nil {
		t.Fatal(err)
	}
	if got := row(); got != hp {
		t.Fatalf("the row holds %d, want %d", got, hp)
	}
	// What a tool wrote while the character was away is seen at its entry.
	if _, err := s.db.Exec(`UPDATE characters SET hp = 7 WHERE id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	s.ForgetRow(c.ID)
	if got, _ := s.GetByID(ctx, c.ID); got.HP != 7 {
		t.Fatalf("%d HP at the next entry, want the row's 7", got.HP)
	}
}

// Blows, heals, flushes and entries beside each other lose nothing: exactly
// one blow makes the death, and the row ends at the value in memory.
func TestLiveHPUnderManyHands(t *testing.T) {
	s := openTestSQLStore(t)
	s.CacheRows()
	s.live.now = func() time.Time { return time.Now().Add(time.Duration(rand.Intn(200)) * time.Second) } // sweeps at every flush
	ctx := context.Background()
	c, err := s.Create(ctx, 1, "Many")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Heal(ctx, c.ID, 100000, 100000); err != nil {
		t.Fatal(err)
	}
	start, _ := s.GetByID(ctx, c.ID)
	var wg sync.WaitGroup
	var mu sync.Mutex
	deaths := 0
	for w := 0; w < 8; w++ {
		wg.Go(func() {
			for i := 0; i < 250; i++ {
				_, died, err := s.ApplyDamage(ctx, c.ID, start.HP/1500)
				if err != nil {
					t.Error(err)
				}
				if died {
					mu.Lock()
					deaths++
					mu.Unlock()
				}
				if i%20 == 0 {
					s.ForgetRow(c.ID)
				}
			}
		})
	}
	stop := make(chan struct{})
	var fl sync.WaitGroup
	fl.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				if err := s.FlushHP(ctx); err != nil {
					t.Error(err)
				}
			}
		}
	})
	wg.Wait()
	close(stop)
	fl.Wait()
	if deaths != 1 {
		t.Fatalf("%d blows made the death, want 1", deaths)
	}
	if err := s.FlushHP(ctx); err != nil {
		t.Fatal(err)
	}
	var hp int
	if err := s.db.QueryRow(`SELECT hp FROM characters WHERE id = $1`, c.ID).Scan(&hp); err != nil || hp != 0 {
		t.Fatalf("the row holds %d (%v), want 0", hp, err)
	}
}
