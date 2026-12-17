package session

// Round 945: GET /v1/characters/{name} of a character in the world whose
// berserk tracker has not been seeded yet reads the stored orbs, not 0, and
// the read seeds nothing. (/v1/players' `berserk` is a running berserk,
// which the seeding does not touch: every activation seeds first.)

import (
	"context"
	"net/http"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
)

func TestControl945BerserkReadUnseeded(t *testing.T) {
	w := startDeadWorldFixture(t)
	ctx := context.Background()
	zerk := berserk.NewTracker()
	prevZerk := playerBerserk.Load()
	SetBerserkTracker(zerk)
	t.Cleanup(func() { SetBerserkTracker(prevZerk) })
	// Aria entered with four orbs stored and has not earned, spent or asked
	// for any since: the tracker has not seen her.
	if err := w.chars.SetHwanCount(ctx, w.aria, 4); err != nil {
		t.Fatal(err)
	}
	// Bram's tracker holds 2 while his row still says 5 (spent since, the
	// row written later): the tracker is the live count.
	if err := w.chars.SetHwanCount(ctx, w.bram, 5); err != nil {
		t.Fatal(err)
	}
	zerk.EnsureSeeded(w.bram, 2)
	a := startAPI944(t, w, zerk)

	m := a.get945(t, "Aria")
	b, _ := m["berserk"].(map[string]any)
	if m["source"] != "live" || b == nil || b["orbs"] != 4.0 || b["active"] != false || m["berserk_orbs"] != 4.0 {
		t.Fatalf("Aria, unseeded: berserk %v berserk_orbs %v (want the stored 4)", m["berserk"], m["berserk_orbs"])
	}
	if _, seen := zerk.Peek(w.aria); seen {
		t.Fatal("the read seeded the tracker")
	}
	m = a.get945(t, "Bram")
	if b := m["berserk"].(map[string]any); b["orbs"] != 2.0 || m["berserk_orbs"] != 2.0 {
		t.Fatalf("Bram, seeded: berserk %v berserk_orbs %v (want the tracker's 2)", m["berserk"], m["berserk_orbs"])
	}
	// The game's own first touch seeds from the same row: the read and the
	// game agree.
	zerk.EnsureSeeded(w.aria, 4)
	if b := a.get945(t, "Aria")["berserk"].(map[string]any); b["orbs"] != 4.0 {
		t.Fatalf("Aria, seeded: %v", b)
	}
}

// get945 is a GET of name's character.
func (a *api944) get945(t *testing.T, name string) map[string]any {
	t.Helper()
	code, m, _ := a.do(http.MethodGet, "/v1/characters/"+name, "")
	if code != 200 {
		t.Fatalf("GET %s: %d %v", name, code, m)
	}
	return m
}
