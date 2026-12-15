package inventory

// Round 923: Peek, the read that writes nothing. A row from before
// durability existed is shown as stored by Peek, and stays so, where List
// gives it its instance and stores it.

import (
	"context"
	"testing"
)

// durStub is a DurabilityLookup: every item has 10..20.
type durStub struct{}

func (durStub) DurabilityRange(context.Context, int64) (float64, float64, bool, error) {
	return 10, 20, true, nil
}

func TestRound923PeekMem(t *testing.T) {
	ctx := context.Background()
	m := NewMemStore(stubMaxStacks{100: 1})
	if err := m.AddItemInstance(ctx, 7, 100, 1, Instance{Durability: -1, OptLevel: 3, MagParams: []uint64{MagParam(11, 4)}}); err != nil {
		t.Fatal(err)
	}
	m.SetDurabilityLookup(durStub{})
	for i := 0; i < 2; i++ {
		got, err := m.Peek(ctx, 7)
		if err != nil || len(got) != 1 || got[0].Durability != -1 || got[0].OptLevel != 3 || len(got[0].MagParams) != 1 {
			t.Fatalf("Peek %d: %+v %v", i, got, err)
		}
		got[0].MagParams[0] = 0 // a copy: the store's is untouched
	}
	if got, _ := m.Peek(ctx, 7); got[0].MagParams[0] != MagParam(11, 4) {
		t.Fatal("Peek handed out the store's own options")
	}
	if got, _ := m.List(ctx, 7); got[0].Durability == -1 {
		t.Fatal("List did not give the legacy row its instance (the contrast this test relies on)")
	}
}

func TestRound923PeekSQL(t *testing.T) {
	ctx := context.Background()
	s := openTestSQLStore(t, stubMaxStacks{100: 1})
	if err := s.AddItemInstance(ctx, 7, 100, 1, Instance{Durability: 15, OptLevel: 3, MagParams: []uint64{MagParam(11, 4)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE inventory_slots SET durability = -1 WHERE character_id = 7`); err != nil {
		t.Fatal(err)
	}
	s.SetDurabilityLookup(durStub{})
	for i := 0; i < 2; i++ {
		got, err := s.Peek(ctx, 7)
		if err != nil || len(got) != 1 || got[0].Durability != -1 || got[0].OptLevel != 3 || got[0].MagParams[0] != MagParam(11, 4) {
			t.Fatalf("Peek %d: %+v %v", i, got, err)
		}
	}
	var stored int
	if err := s.db.QueryRow(`SELECT durability FROM inventory_slots WHERE character_id = 7`).Scan(&stored); err != nil || stored != -1 {
		t.Fatalf("Peek wrote the row: %d %v", stored, err)
	}
	if got, _ := s.List(ctx, 7); got[0].Durability == -1 {
		t.Fatal("List did not give the legacy row its instance (the contrast this test relies on)")
	}
	if got, err := s.Peek(ctx, 8); err != nil || len(got) != 0 {
		t.Fatalf("an empty bag: %+v %v", got, err)
	}
}
