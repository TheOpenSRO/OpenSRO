package specialty

import (
	"path/filepath"
	"testing"
)

func TestBoardStockPersist(t *testing.T) {
	rows := []QuoteRow{{ID: 1, Service: true, NPC: 10, Item: 100, BaseQuot: 1.1, LB: 1.1, UB: 1.1,
		BaseStock: 50000, Fluct: 250, CurStock: 40000}}
	b := NewBoard(rows, func(int64) int64 { return 4000 })
	var saved []StockRecord
	b.SetPersist(func(r []StockRecord) { saved = r })
	b.Sell(10, 100, 100)
	if len(saved) != 1 || saved[0].CurStock != 40100 {
		t.Fatalf("the saved stock: %+v", saved)
	}
	// A fresh board takes the saved stock back.
	b2 := NewBoard(rows, func(int64) int64 { return 4000 })
	b2.ApplyStock(saved)
	q, ok := b2.Quote(10, 100)
	if !ok || q.Row.CurStock != 40100 {
		t.Errorf("the restored stock: %+v", q.Row)
	}
	// The file store round-trips it.
	path := filepath.Join(t.TempDir(), "stock.json")
	fs := FileStockStore{Path: path}
	if err := fs.Save(saved); err != nil {
		t.Fatal(err)
	}
	recs, err := fs.Load()
	if err != nil || len(recs) != 1 || recs[0].CurStock != 40100 {
		t.Errorf("the file store: %+v %v", recs, err)
	}
}
