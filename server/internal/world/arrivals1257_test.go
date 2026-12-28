package world

import (
	"fmt"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// Round 1257: a wave of logins between two passes of an interest index does
// not turn its lookups into copies of the whole zone.
func TestZoneCandidatesThroughAWaveOfArrivals(t *testing.T) {
	h := NewHub()
	for i := 0; i < 500; i++ {
		h.Enter(gateway.NewTestSession(uint64(i+1)), int64(i+1), fmt.Sprintf("old%d", i), 1, "z", Position{})
	}
	_, through := h.SnapshotWithArrival()
	for i := 0; i < 1000; i++ {
		h.Enter(gateway.NewTestSession(uint64(i+1001)), int64(i+1001), fmt.Sprintf("new%d", i), 1, "z", Position{})
	}
	got := h.ZoneCandidates("z", nil, through)
	if len(got) != 1000 {
		t.Fatalf("%d candidates, want the 1000 that arrived since", len(got))
	}
	for _, e := range got {
		if e.CharacterID <= 1000 {
			t.Fatalf("character %d was there before the index", e.CharacterID)
		}
	}
	// Past the history the whole zone is the answer, so nobody is missed.
	for i := 0; i < arrivalsKept; i++ {
		h.Enter(gateway.NewTestSession(uint64(i+10001)), int64(i+10001), fmt.Sprintf("more%d", i), 1, "z", Position{})
	}
	if got := h.ZoneCandidates("z", nil, through); len(got) != 1500+arrivalsKept {
		t.Fatalf("%d candidates, want the whole zone", len(got))
	}
}
