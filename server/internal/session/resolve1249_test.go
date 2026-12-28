package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// Round 1249: the character resolved before is found by its row, and only
// while that row still has the name and the account.
func TestResolvedCharacterIsCheckedAgain(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	mine, err := chars.Create(ctx, 1, "Mine")
	if err != nil {
		t.Fatal(err)
	}
	other, err := chars.Create(ctx, 1, "Other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chars.Create(ctx, 2, "Theirs"); err != nil {
		t.Fatal(err)
	}
	sess := gateway.NewRemoteSession(1, dropSink1245{}, nil)
	authenticate(sess, 1, "one")
	want := func(name string, id int64) {
		t.Helper()
		got, msg := resolveCharacterID(ctx, sess, chars, name)
		if got != id || (id < 0) != (msg != "") {
			t.Fatalf("%s: %d %q, want %d", name, got, msg, id)
		}
	}
	want("Mine", mine.ID)
	want("Mine", mine.ID)
	want("Other", other.ID)
	want("Theirs", -1)
	want("Other", other.ID)
	authenticate(sess, 2, "two")
	want("Other", -1)
	authenticate(sess, 1, "one")
	if err := chars.Delete(ctx, 1, other.ID); err != nil {
		t.Fatal(err)
	}
	want("Other", -1)
}
