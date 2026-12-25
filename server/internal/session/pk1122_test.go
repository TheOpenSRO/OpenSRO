package session

// Round 1122: a server stop saves the PK books of the players still in the
// world, before the store closes.

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
)

func TestSaveAllPKAtAStop(t *testing.T) {
	chars, a, v := pkFixture(t)
	ctx := context.Background()
	if err := chars.SetPK(ctx, v, character.PK{Total: 7}); err != nil {
		t.Fatal(err)
	}
	pks.mu.Lock()
	pks.m = map[int64]*pkRec{
		a: {c: pvp.Counters{Daily: 1, Total: 2, Penalty: 345}, store: chars},
		v: {store: chars}, // empty: not written
	}
	pks.mu.Unlock()
	SaveAllPK(ctx)
	if got, _ := chars.PK(ctx, a); got != (character.PK{Daily: 1, Total: 2, Penalty: 345}) {
		t.Fatalf("the murderer's book: %+v", got)
	}
	if got, _ := chars.PK(ctx, v); got.Total != 7 {
		t.Fatalf("an empty book was written: %+v", got)
	}
	// A leave after it finds no book, so it writes to no closed store.
	if err := chars.SetPK(ctx, a, character.PK{Total: 9}); err != nil {
		t.Fatal(err)
	}
	pkLeft(a)
	if got, _ := chars.PK(ctx, a); got.Total != 9 {
		t.Fatalf("the late leave wrote: %+v", got)
	}
}
