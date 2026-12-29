package specialty

import (
	"context"
	"testing"
)

func TestBoardStockPersist(t *testing.T) {
	ctx := context.Background()
	rows := []QuoteRow{{ID: 1, Service: true, NPC: 10, Item: 100, BaseQuot: 1.1, LB: 1.1, UB: 1.1,
		BaseStock: 50000, Fluct: 250, CurStock: 40000}}
	b := NewBoard(rows, func(int64) int64 { return 4000 })
	var saved []StockRecord
	b.SetPersist(func(r []StockRecord) { saved = r })
	b.Sell(10, 100, 100)
	if len(saved) != 0 {
		t.Fatalf("a sale wrote %+v", saved)
	}
	b.RecoverAll()
	if len(saved) != 1 || saved[0].ID != 1 {
		t.Fatalf("the tick saved %+v", saved)
	}
	// A fresh board takes the saved stock back.
	b2 := NewBoard(rows, func(int64) int64 { return 4000 })
	b2.ApplyStock(saved)
	got := b2.StockSnapshot()
	if len(got) != 1 || got[0].CurStock != saved[0].CurStock {
		t.Errorf("the restored stock %+v, want %+v", got, saved)
	}
	// A different row id is ignored; a stock outside the bounds is held in.
	b2.ApplyStock([]StockRecord{{ID: 99, NPC: 10, Item: 100, CurStock: 1}})
	if b2.StockSnapshot()[0].CurStock != saved[0].CurStock {
		t.Error("a mismatched id was applied")
	}
	b2.ApplyStock([]StockRecord{{ID: 1, NPC: 10, Item: 100, CurStock: 999999999}})
	q, _ := b2.Quote(10, 100)
	if q.Row.CurStock > q.MaxStock {
		t.Errorf("stock %d past MaxStock %d", q.Row.CurStock, q.MaxStock)
	}
	// The store round-trips it.
	ms := NewMemStockStore()
	if err := ms.Save(ctx, saved); err != nil {
		t.Fatal(err)
	}
	recs, err := ms.Load(ctx)
	if err != nil || len(recs) != 1 || recs[0].CurStock != saved[0].CurStock {
		t.Errorf("the mem store %+v %v", recs, err)
	}
}
