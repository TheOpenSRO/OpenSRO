package specialty

import (
	"context"
	"errors"
	"testing"
)

func TestBoardStockPersist(t *testing.T) {
	ctx := context.Background()
	rows := []QuoteRow{{ID: 1, Service: true, NPC: 10, Item: 100, BaseQuot: 1.1, LB: 1.0, UB: 1.2,
		BaseStock: 50000, Fluct: 250, CurStock: 40000}}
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
	b.Sell(10, 100, 100)
	b.RecoverAll() // makes 39850 and marks
	if err := b.WriteStock(ctx); err == nil {
		t.Fatal("the first write should have failed")
	}
	if len(saved) != 0 {
		t.Fatal("the first write failed but wrote")
	}
	b.RecoverAll() // makes 39600
	if err := b.WriteStock(ctx); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 {
		t.Fatalf("the retry wrote %+v", saved)
	}
	// Another tick that changes the stock writes again.
	b.RecoverAll() // 47500
	if err := b.WriteStock(ctx); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].CurStock != 47500 {
		t.Errorf("the last tick's stock %+v, want 47500", saved)
	}
	// A fresh board takes the saved stock back; a different row id is
	// ignored and a stock outside the bounds is held in.
	b2 := NewBoard(rows, func(int64) int64 { return 4000 })
	b2.ApplyStock(saved)
	if got := b2.StockSnapshot(); len(got) != 1 || got[0].CurStock != 47500 {
		t.Errorf("the restored stock %+v", got)
	}
	b2.ApplyStock([]StockRecord{{ID: 99, NPC: 10, Item: 100, CurStock: 1}})
	if b2.StockSnapshot()[0].CurStock != 47500 {
		t.Error("a mismatched id was applied")
	}
	b2.ApplyStock([]StockRecord{{ID: 1, NPC: 10, Item: 100, CurStock: 999999999}})
	q, _ := b2.Quote(10, 100)
	if q.Row.CurStock > q.MaxStock {
		t.Errorf("stock %d past MaxStock %d", q.Row.CurStock, q.MaxStock)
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
