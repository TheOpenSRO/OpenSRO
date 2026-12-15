package account

// Round 923: PeekSilk reads the balances and never gives the starting
// grant, which Silk gives on an account's first read.

import (
	"context"
	"errors"
	"testing"
)

type silkPeekStore interface {
	SilkStore
	SilkPeeker
	Registerer
}

func exercisePeekSilk(t *testing.T, s silkPeekStore) {
	t.Helper()
	ctx := context.Background()
	acc, err := s.Register(ctx, "peeker", "pw-peeker-923")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if b, err := s.PeekSilk(ctx, acc.ID); err != nil || b != (Silk{}) {
			t.Fatalf("PeekSilk before the grant: %+v %v", b, err)
		}
	}
	if b, err := s.Silk(ctx, acc.ID); err != nil || b.Own != 100 {
		t.Fatalf("Silk gives the grant: %+v %v", b, err)
	}
	if _, err := s.AddSilk(ctx, acc.ID, SilkGift, 7); err != nil {
		t.Fatal(err)
	}
	if b, err := s.PeekSilk(ctx, acc.ID); err != nil || b != (Silk{Own: 100, Gift: 7}) {
		t.Fatalf("PeekSilk after: %+v %v", b, err)
	}
	if _, err := s.PeekSilk(ctx, acc.ID+1000); !errors.Is(err, ErrNoSuchAccount) {
		t.Fatalf("an unknown account: %v", err)
	}
}

func TestRound923PeekSilkMem(t *testing.T) {
	m := NewMemStore()
	m.SetStartingSilk(100)
	exercisePeekSilk(t, m)
}

func TestRound923PeekSilkSQL(t *testing.T) {
	s := openTestSQLStore(t)
	s.SetStartingSilk(100)
	exercisePeekSilk(t, s)
}
