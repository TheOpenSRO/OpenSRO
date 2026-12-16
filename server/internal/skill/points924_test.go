package skill

// Round 924: the skill points changed inside a transaction, kept by its
// commit and undone by its rollback, on both stores.

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

func TestPointsTx924Mem(t *testing.T) { checkPointsTx924(t, NewMemStore(), txn.For(NewMemStore())) }

func TestPointsTx924SQL(t *testing.T) {
	s := openTestSQLStore(t)
	checkPointsTx924(t, s, txn.Runner{DB: sqlDB924(s)})
}

func sqlDB924(s *SQLStore) *sql.DB { return s.db }

func checkPointsTx924(t *testing.T, s interface {
	Store
	PointsTxer
}, run txn.Runner) {
	t.Helper()
	ctx := context.Background()
	const id = 92401
	if _, err := s.AddSkillPoints(ctx, id, 10); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := run.Run(ctx, func(ctx context.Context) error {
		if n, err := s.AddSkillPointsTx(ctx, id, 5); err != nil || n != 15 {
			t.Errorf("inside: %d %v", n, err)
		}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if n, _ := s.SkillPoints(ctx, id); n != 10 {
		t.Fatalf("after the rollback %d, want 10", n)
	}
	if err := run.Run(ctx, func(ctx context.Context) error {
		_, err := s.AddSkillPointsTx(ctx, id, -4)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.SkillPoints(ctx, id); n != 6 {
		t.Fatalf("after the commit %d, want 6", n)
	}
}
