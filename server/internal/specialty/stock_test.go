package specialty

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/testdb"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestBoardStockPersist(t *testing.T) {
	ctx := context.Background()
	rows := []QuoteRow{{ID: 1, Service: true, NPC: 10, Item: 100, BaseQuot: 1.1, LB: 1.0, UB: 1.2,
		BaseStock: 50000, Fluct: 250, CurStock: 50000}}
	b := NewBoard(rows, func(int64) int64 { return 4000 })
	var saved []StockRecord
	fail := true
	b.SetPersist(func(_ context.Context, r []StockRecord) error {
		if fail {
			fail = false
			return errors.New("down")
		}
		saved = r
		return nil
	})
	b.Sell(10, 100, 1000) // 51000
	if len(saved) != 0 || !fail {
		t.Fatal("a sale wrote")
	}
	b.RecoverAll() // 50750, within [47500, 52500]
	if err := b.WriteStock(ctx); err == nil {
		t.Fatal("the first write should have failed")
	}
	if len(saved) != 0 {
		t.Fatal("the first write failed but wrote")
	}
	b.RecoverAll() // 50500
	if err := b.WriteStock(ctx); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].CurStock != 50500 {
		t.Fatalf("the retry wrote %+v", saved)
	}
	// The next tick's fall alone, with no sale before it, is written too.
	b.RecoverAll() // 50250
	if err := b.WriteStock(ctx); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].CurStock != 50250 {
		t.Errorf("the last tick's stock %+v, want 50250", saved)
	}
	// A fresh board takes the saved stock back; a different row id is
	// ignored and a stock outside the bounds is held in.
	b2 := NewBoard(rows, func(int64) int64 { return 4000 })
	b2.ApplyStock(saved)
	if q, ok := b2.Quote(10, 100); !ok || q.Row.CurStock != 50250 {
		t.Errorf("the restored stock %d", q.Row.CurStock)
	}
	b2.ApplyStock([]StockRecord{{ID: 99, NPC: 10, Item: 100, CurStock: 1}})
	if q, _ := b2.Quote(10, 100); q.Row.CurStock != 50250 {
		t.Error("a mismatched id was applied")
	}
	b2.ApplyStock([]StockRecord{{ID: 1, NPC: 10, Item: 100, CurStock: 999999999}})
	q, _ := b2.Quote(10, 100)
	if q.Row.CurStock != q.MaxStock {
		t.Errorf("stock %d, want MaxStock %d", q.Row.CurStock, q.MaxStock)
	}
	// An unchanged row is not written.
	b2.SetPersist(func(_ context.Context, r []StockRecord) error {
		t.Errorf("an unchanged board wrote %+v", r)
		return nil
	})
	if err := b2.WriteStock(ctx); err != nil {
		t.Fatal(err)
	}
}

// Round 1291: both stores keep a row per quotation row, replace it on a second
// save and leave the others alone. The SQL one is opened a second time, as a
// restart does.
func TestStockStores(t *testing.T) {
	ctx := context.Background()
	check := func(t *testing.T, s StockStore, again func() StockStore) {
		if got, err := s.Load(ctx); err != nil || len(got) != 0 {
			t.Fatalf("a new store: %v %+v", err, got)
		}
		if err := s.Save(ctx, []StockRecord{{ID: 1, NPC: 10, Item: 100, CurStock: 50750}, {ID: 2, NPC: 10, Item: 101, CurStock: 7}}); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(ctx, []StockRecord{{ID: 1, NPC: 10, Item: 100, CurStock: 47500}}); err != nil {
			t.Fatal(err)
		}
		got, err := again().Load(ctx)
		if err != nil || len(got) != 2 {
			t.Fatalf("after two saves: %v %+v", err, got)
		}
		by := map[int64]StockRecord{}
		for _, r := range got {
			by[r.ID] = r
		}
		if by[1] != (StockRecord{ID: 1, NPC: 10, Item: 100, CurStock: 47500}) || by[2] != (StockRecord{ID: 2, NPC: 10, Item: 101, CurStock: 7}) {
			t.Errorf("the rows %+v", by)
		}
	}
	t.Run("mem", func(t *testing.T) {
		m := NewMemStockStore()
		check(t, m, func() StockStore { return m })
	})
	t.Run("sql", func(t *testing.T) {
		dsn := os.Getenv("OPENSRO_TEST_POSTGRES_DSN")
		if dsn == "" {
			dsn = "postgres://postgres:postgres@localhost:5432/opensro_test?sslmode=disable"
		}
		release := testdb.Lock(dsn)
		defer release()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Skip(err)
		}
		defer db.Close()
		if err := db.PingContext(ctx); err != nil {
			t.Skipf("no test database: %v", err)
		}
		open := func() StockStore {
			s, err := NewSQLStockStore(db)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		s := open()
		if _, err := db.Exec(`TRUNCATE TABLE quotation_stock`); err != nil {
			t.Fatal(err)
		}
		check(t, s, open)
	})
}
