package openmarket

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testdb"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

func testDSN() string {
	if v := os.Getenv("OPENSRO_TEST_POSTGRES_DSN"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@localhost:5432/opensro_test?sslmode=disable"
}

func TestMain(m *testing.M) {
	release := testdb.Lock(testDSN())
	code := m.Run()
	release()
	os.Exit(code)
}

func TestFees(t *testing.T) {
	for _, c := range []struct{ price, pct, deposit, fee int64 }{
		{999_999, -1, 0, 0},
		{1_000_000, -1, 10_000, 30_000},
		{1_000_099, -1, 10_000, 30_000}, // price / 100 first
		{50_000_000, 1, 500_000, 500_000},
		{MaxPrice, 0, 99_999_999, 0},
		{999_999, 1, 0, 0}, // a ticket does not tax the free tier
	} {
		if d, f := Deposit(c.price), SellFee(c.price, c.pct); d != c.deposit || f != c.fee {
			t.Errorf("price %d ticket %d%%: deposit %d fee %d, want %d %d", c.price, c.pct, d, f, c.deposit, c.fee)
		}
	}
}

func stores(t *testing.T) map[string]Store {
	db, err := sql.Open("pgx", testDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := NewSQLStore(db)
	if err != nil {
		t.Fatalf("NewSQLStore: %v (is postgres running?)", err)
	}
	if err := s.TruncateForTest(context.Background()); err != nil {
		t.Fatal(err)
	}
	return map[string]Store{"mem": NewMemStore(), "sql": s}
}

func TestStores(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	for name, s := range stores(t) {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			add := func(account int64, group uint32, class byte, ends time.Time) Entry {
				t.Helper()
				e, err := s.Add(ctx, Entry{AccountID: account, CharacterID: 9, Seller: "Aria", ItemID: 100, Group: group,
					Class: class, Quantity: 3, Registered: now, Ends: ends, Price: 5, Deposit: 1, SellFee: 2, Ticket: 7, Extra: 8})
				if err != nil {
					t.Fatal(err)
				}
				return e
			}
			a := add(1, 7, 2, now.Add(time.Hour))
			b := add(1, 7, 3, now.Add(time.Hour))
			c := add(2, 7, 2, now.Add(-time.Second))
			if a.PersonalID != 0 || b.PersonalID != 1 || c.PersonalID != 0 {
				t.Fatalf("personal ids %d %d %d", a.PersonalID, b.PersonalID, c.PersonalID)
			}
			mine, err := s.Entries(ctx, 1)
			if err != nil || len(mine) != 2 || mine[0].ID != a.ID || mine[1].ID != b.ID {
				t.Fatalf("entries %+v %v", mine, err)
			}
			got := mine[0]
			if !got.Ends.Equal(a.Ends) || !got.Registered.Equal(now) {
				t.Fatalf("times %v %v", got.Ends, got.Registered)
			}
			got.Ends, got.Registered = a.Ends, a.Registered
			if got != a {
				t.Fatalf("round trip %+v want %+v", got, a)
			}
			if l, _ := s.Search(ctx, 7, 0, now); len(l) != 2 || l[0].ID != b.ID {
				t.Fatalf("search newest first, the ended one left out: %+v", l)
			}
			if l, _ := s.Search(ctx, 7, 2, now); len(l) != 1 || l[0].ID != a.ID {
				t.Fatalf("search by class: %+v", l)
			}
			if l, _ := s.Due(ctx, now, 10); len(l) != 1 || l[0].ID != c.ID {
				t.Fatalf("due: %+v", l)
			}
			if err := s.SetStatus(ctx, a.ID, OnSale, Sold, now.Add(KeepTime)); err != nil {
				t.Fatal(err)
			}
			if err := s.SetStatus(ctx, a.ID, OnSale, Sold, now); !errors.Is(err, ErrGone) {
				t.Fatalf("a second sale: %v", err)
			}
			if l, _ := s.Get(ctx, []int64{a.ID, c.ID}); len(l) != 2 {
				t.Fatalf("get: %+v", l)
			}
			// A failed action leaves no trace.
			boom := errors.New("boom")
			if err := txn.For(s).Run(ctx, func(ctx context.Context) error {
				if err := s.Delete(ctx, a.ID); err != nil {
					return err
				}
				if err := s.SetStatus(ctx, b.ID, OnSale, Expired, now); err != nil {
					return err
				}
				if _, err := s.Add(ctx, Entry{AccountID: 1, Seller: "x", Registered: now, Ends: now}); err != nil {
					return err
				}
				return boom
			}); !errors.Is(err, boom) {
				t.Fatal(err)
			}
			if l, _ := s.Entries(ctx, 1); len(l) != 2 || l[0].Status != Sold || l[1].Status != OnSale {
				t.Fatalf("after the rollback: %+v", l)
			}
			if err := s.Delete(ctx, a.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Lock(ctx, a.ID); !errors.Is(err, ErrGone) {
				t.Fatalf("deleted: %v", err)
			}
		})
	}
}
