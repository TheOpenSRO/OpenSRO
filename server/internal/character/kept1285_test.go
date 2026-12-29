package character

// Round 1285: a character deleted for good keeps its record. To the game it
// is gone and its name is free, on both stores.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
)

type keptStore1285 interface {
	Store
	LobbyStore
	OwnerStore
	Searcher
	ServiceStore
	QuickSlotStore
}

// exerciseKept1285 deletes Aria for good by the purge and Bram by Delete, and
// returns their ids. The account is full before, so the freed places show.
func exerciseKept1285(t *testing.T, s keptStore1285) (aria, bram int64) {
	t.Helper()
	ctx := context.Background()
	const acct = 9
	nc := func(n string) NewCharacter {
		return NewCharacter{Name: n, RefObjID: 1909, Scale: 34, Gender: DefaultGender}
	}
	made := map[string]int64{}
	for _, n := range []string{"Aria", "Bram", "Cyra", "Dain"} {
		c, err := s.CreateCharacter(ctx, acct, nc(n))
		if err != nil {
			t.Fatal(err)
		}
		made[n] = c.ID
	}
	aria, bram = made["Aria"], made["Bram"]
	if err := s.SetQuickSlot(ctx, aria, QuickSlot{Slot: 3, Kind: 1, Data: 77}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddGold(ctx, aria, 500); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCharacter(ctx, acct, nc("Edda")); !errors.Is(err, ErrAccountFull) {
		t.Fatalf("a fifth character: %v", err)
	}
	at := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	if err := s.MarkDeleted(ctx, acct, aria, at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCharacter(ctx, acct+1, nc("aria")); !errors.Is(err, ErrNameTaken) {
		t.Errorf("a pending character's name: %v", err)
	}
	if ids, err := s.PurgeDeleted(ctx, at); err != nil || len(ids) != 1 || ids[0] != aria {
		t.Fatalf("purged %v %v, want %d", ids, err, aria)
	}
	if ids, err := s.PurgeDeleted(ctx, at.Add(time.Hour)); err != nil || len(ids) != 0 {
		t.Errorf("a second purge took %v %v", ids, err)
	}
	if err := s.Delete(ctx, acct, bram); err != nil {
		t.Fatal(err)
	}
	for n, id := range map[string]int64{"Aria": aria, "Bram": bram} {
		if _, err := s.GetByID(ctx, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s by id: %v", n, err)
		}
		if _, err := s.ByName(ctx, n); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s by name: %v", n, err)
		}
		if taken, err := s.NameTaken(ctx, n); err != nil || taken {
			t.Errorf("%s's name is taken: %v %v", n, taken, err)
		}
		if err := s.Restore(ctx, acct, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s restored: %v", n, err)
		}
		if err := s.MarkDeleted(ctx, acct, id, at); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrAlreadyDeleting) {
			t.Errorf("%s deleted again: %v", n, err)
		}
		if err := s.Delete(ctx, acct, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s deleted for good twice: %v", n, err)
		}
		if err := s.AddGold(ctx, id, 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("gold to %s: %v", n, err)
		}
		if err := s.DeductGold(ctx, id, 1); !errors.Is(err, ErrNotFound) {
			t.Errorf("gold from %s: %v", n, err)
		}
		if err := s.Rename(ctx, id, n+"x"); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s renamed: %v", n, err)
		}
		if rows, total, err := s.Search(ctx, n, 10, 0); err != nil || total != 0 || len(rows) != 0 {
			t.Errorf("a search finds %s: %v %d %v", n, rows, total, err)
		}
	}
	if l, err := s.ListByAccount(ctx, acct); err != nil || len(l) != 2 || l[0].Name != "Cyra" || l[1].Name != "Dain" {
		t.Errorf("the account lists %v %v", l, err)
	}
	// The places and the name are free, and the new Aria is another character.
	again, err := s.CreateCharacter(ctx, acct, nc("ARIA"))
	if err != nil || again.ID == aria {
		t.Fatalf("the name again: %+v %v", again, err)
	}
	if c, err := s.ByName(ctx, "aria"); err != nil || c.ID != again.ID {
		t.Errorf("Aria is %+v %v, want the new one", c, err)
	}
	if _, err := s.CreateCharacter(ctx, acct+1, nc("Aria")); !errors.Is(err, ErrNameTaken) {
		t.Errorf("the name a third time: %v", err)
	}
	if _, err := s.CreateCharacter(ctx, acct, nc("Edda")); err != nil {
		t.Errorf("the second free place: %v", err)
	}
	if _, err := s.CreateCharacter(ctx, acct, nc("Finn")); !errors.Is(err, ErrAccountFull) {
		t.Errorf("a fifth living character: %v", err)
	}
	return aria, bram
}

func TestDeletedForGoodIsKept1285(t *testing.T) {
	m := NewMemStore()
	aria, bram := exerciseKept1285(t, m)
	if a, b := m.purged[aria], m.purged[bram]; a == nil || a.Name != "Aria" || a.Gold != StartingGold+500 || b == nil || b.Name != "Bram" {
		t.Errorf("the memory store kept %+v and %+v", a, b)
	}

	acc, err := account.OpenSQLStore(testDSN()) // Search joins the accounts
	if err != nil {
		t.Fatal(err)
	}
	defer acc.Close()
	for _, cached := range []bool{false, true} {
		s := openTestSQLStore(t)
		if cached {
			s.CacheRows()
		}
		aria, bram := exerciseKept1285(t, s)
		var name string
		var gold int64
		var slots int
		if err := s.db.QueryRow(`SELECT name, gold, (SELECT count(*) FROM character_quick_slots WHERE character_id = c.id)
			FROM characters c WHERE id = $1 AND deleted_at = '2026-12-01 12:00:00+00' AND purged_at IS NOT NULL`, aria).Scan(&name, &gold, &slots); err != nil {
			t.Fatalf("Aria's row: %v", err)
		}
		if name != "Aria" || gold != StartingGold+500 || slots != 1 {
			t.Errorf("Aria's row holds %q %d gold %d slots", name, gold, slots)
		}
		if err := s.db.QueryRow(`SELECT name FROM characters WHERE id = $1 AND deleted_at IS NOT NULL AND purged_at IS NOT NULL`, bram).Scan(&name); err != nil || name != "Bram" {
			t.Errorf("Bram's row: %q %v", name, err)
		}
	}
}

// The unique index of a database made before the round, over every name,
// gives way to the one over the living names.
func TestNameIndexMigrates1285(t *testing.T) {
	dsn, db := openMigrationDB(t)
	if _, err := db.Exec(schemaBefore682); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for pass := 1; pass <= 2; pass++ {
		s, err := OpenSQLStore(dsn)
		if err != nil {
			t.Fatalf("pass %d: %v", pass, err)
		}
		c, err := s.CreateCharacter(ctx, 1, NewCharacter{Name: "Aria", RefObjID: 1909, Scale: 34, Gender: DefaultGender})
		if err != nil {
			t.Fatalf("pass %d: %v", pass, err)
		}
		if err := s.Delete(ctx, 1, c.ID); err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
	var old, rows int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM pg_indexes WHERE schemaname = 'mig682' AND indexname = 'characters_name_lower'),
		(SELECT count(*) FROM characters WHERE name = 'Aria')`).Scan(&old, &rows); err != nil || old != 0 || rows != 2 {
		t.Errorf("%d old indexes, %d rows named Aria (%v), want 0 and 2", old, rows, err)
	}
}
