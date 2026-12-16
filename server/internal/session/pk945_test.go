package session

// Round 945: the PenaltyKeeper starts when the penalty ends (pvp.KeeperAfter,
// READ s:0x4eae70): a murder starts none, working the penalty off starts it,
// a running one goes on; a TotalPK set alone through the control API starts
// it at once, in the world and in the stored record.

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestControl945KeeperFromTheAPI(t *testing.T) {
	w := startDeadWorldFixture(t)
	ctx := context.Background()
	a := startAPI944(t, w, nil)
	book944(t, w.chars, w.aria, &pkRec{})
	book944(t, w.chars, w.bram, &pkRec{})
	cyra, err := w.chars.Create(ctx, 3, "Cyra")
	if err != nil {
		t.Fatal(err)
	}

	// TotalPK set alone, no penalty: the keeper starts at once (round 944
	// left it for the next login).
	if _, ch := a.ok("Aria", `{"pk":{"total":{"set":2}}}`); len(ch) != 1 || ch["pk.total"].([]any)[1] != 2.0 {
		t.Fatalf("total: %v", ch)
	}
	if _, keeper, state, _ := pkBookOf(w.aria); keeper != pvp.KeeperSeconds || state != pvp.StateNeutral {
		t.Fatalf("Aria's book: keeper %d state %d", keeper, state)
	}
	if rec, _ := w.chars.PK(ctx, w.aria); rec.Total != 2 || rec.Keeper != pvp.KeeperSeconds {
		t.Fatalf("Aria stored %+v", rec)
	}
	if pk := a.get945(t, "Aria")["pk"].(map[string]any); pk["keeper_seconds"] != float64(pvp.KeeperSeconds) {
		t.Fatalf("the read: %v", pk)
	}

	// A murderer: no keeper while the penalty lasts; its end starts one.
	a.ok("Bram", `{"pk":{"penalty":{"set":1200},"total":{"set":1}}}`)
	if _, keeper, state, _ := pkBookOf(w.bram); keeper != 0 || state != pvp.StateMurderer {
		t.Fatalf("Bram the murderer: keeper %d state %d", keeper, state)
	}
	if _, ch := a.ok("Bram", `{"pk":{"state":"neutral"}}`); ch["pk.penalty"].([]any)[1] != 0.0 {
		t.Fatalf("Bram cleared: %v", ch)
	}
	if _, keeper, state, _ := pkBookOf(w.bram); keeper != pvp.KeeperSeconds || state != pvp.StateNeutral {
		t.Fatalf("Bram after the penalty: keeper %d state %d", keeper, state)
	}

	// Not in the world: the stored record gets the same keeper.
	m, _ := a.ok("Cyra", `{"pk":{"total":{"set":3}}}`)
	if m["source"] != "stored" {
		t.Fatalf("Cyra: %v", m)
	}
	if rec, _ := w.chars.PK(ctx, cyra.ID); rec.Total != 3 || rec.Keeper != pvp.KeeperSeconds {
		t.Fatalf("Cyra stored %+v", rec)
	}
	if err := w.chars.SetPK(ctx, cyra.ID, character.PK{Total: 3, Penalty: 600}); err != nil {
		t.Fatal(err)
	}
	a.ok("Cyra", `{"pk":{"total":{"set":4}}}`)
	if rec, _ := w.chars.PK(ctx, cyra.ID); rec.Total != 4 || rec.Keeper != 0 {
		t.Fatalf("Cyra, a penalty left: stored %+v", rec)
	}
}

// The game's own path: a murder starts no keeper, working the penalty off
// starts one, a later murder leaves a running keeper alone.
func TestPK945KeeperStartsWhenThePenaltyEnds(t *testing.T) {
	ctx := context.Background()
	chars, a, _ := pkFixture(t)
	pkArrived(ctx, chars, nil, world.Entity{CharacterID: a})
	keeperOf := func() int {
		pks.mu.Lock()
		defer pks.mu.Unlock()
		return pks.m[a].keeper
	}
	pkChange(ctx, nil, a, func(c *pvp.Counters) pvp.Changed { return c.KillCredit(40, 30) })
	if c := pkCountersOf(a); c.Total != 1 || c.Penalty != pvp.PenaltyUnit || keeperOf() != 0 {
		t.Fatalf("after the murder: %+v keeper %d (want none)", c, keeperOf())
	}
	// Monster kills: the last one brings the penalty to 0.
	for i := 0; pkCountersOf(a).Penalty > 0 && i < 1000; i++ {
		pkWorkOff(ctx, nil, a, 40, 45)
		if pkCountersOf(a).Penalty > 0 && keeperOf() != 0 {
			t.Fatalf("a keeper at penalty %d", pkCountersOf(a).Penalty)
		}
	}
	if c := pkCountersOf(a); c.Penalty != 0 || keeperOf() != pvp.KeeperSeconds || pkStateOf(a) != pvp.StateNeutral {
		t.Fatalf("worked off: %+v keeper %d state %d", c, keeperOf(), pkStateOf(a))
	}
	if rec, _ := chars.PK(ctx, a); rec.Keeper != pvp.KeeperSeconds {
		t.Fatalf("saved %+v", rec)
	}
	// It runs; a second murder and its end leave it running.
	pkTick(nil, time.Now())
	running := keeperOf()
	pkChange(ctx, nil, a, func(c *pvp.Counters) pvp.Changed { return c.KillCredit(40, 30) })
	pkChange(ctx, nil, a, func(c *pvp.Counters) pvp.Changed { return pvp.Changed{Penalty: c.AddPenalty(-c.Penalty)} })
	if keeperOf() != running || running != pvp.KeeperSeconds-1 {
		t.Fatalf("keeper %d, want the running %d", keeperOf(), running)
	}
}

// KeeperAfter's table.
func TestPK945KeeperAfter(t *testing.T) {
	k := pvp.KeeperSeconds
	for _, tc := range []struct {
		c      pvp.Counters
		keeper int
		ch     pvp.Changed
		want   int
	}{
		{pvp.Counters{Total: 1, Penalty: 1200}, 0, pvp.Changed{Total: true, Penalty: true}, 0}, // a murder
		{pvp.Counters{Total: 1}, 0, pvp.Changed{Penalty: true}, k},                             // the penalty's end
		{pvp.Counters{Total: 1}, 500, pvp.Changed{Penalty: true}, 500},                         // one running goes on
		{pvp.Counters{Total: 2}, 0, pvp.Changed{Total: true}, k},                               // TotalPK alone (the API)
		{pvp.Counters{Total: 2}, 0, pvp.Changed{Daily: true}, 0},                               // DailyPK alone starts nothing
		{pvp.Counters{}, 500, pvp.Changed{Total: true}, 0},                                     // no TotalPK, no keeper
	} {
		if got := pvp.KeeperAfter(tc.c, tc.keeper, tc.ch); got != tc.want {
			t.Errorf("KeeperAfter(%+v, %d, %+v) = %d, want %d", tc.c, tc.keeper, tc.ch, got, tc.want)
		}
	}
}
