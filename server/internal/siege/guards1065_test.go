package siege

import (
	"context"
	"testing"
)

func testGuards(t *testing.T, s Store) {
	ctx := context.Background()
	a, err := s.AddGuard(ctx, Posted{Fortress: 1, Guild: 7, Code: "G_001", Zone: "z", X: -5.5, Y: 2, Z: 9, HP: 100})
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.AddGuard(ctx, Posted{Fortress: 3, Guild: 8, Code: "G_002", Zone: "z", HP: 50})
	if err != nil || a == b {
		t.Fatal(a, b, err)
	}
	if err := s.SetGuardHP(ctx, a, 40); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveGuard(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveGuard(ctx, b); err != nil {
		t.Errorf("a guard that is gone: %v", err)
	}
	got, err := s.Guards(ctx)
	if err != nil || len(got) != 1 || got[0] != (Posted{ID: a, Fortress: 1, Guild: 7, Code: "G_001", Zone: "z", X: -5.5, Y: 2, Z: 9, HP: 40}) {
		t.Errorf("%+v %v", got, err)
	}
}

func TestGuards1065(t *testing.T) { testGuards(t, NewMemStore()) }
