package session

import (
	"bytes"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1049: the arena and flag worlds refuse a stall (0x3c16) now that
// both exist (rounds 1040-1041); stallWorldRefuses reads the match tables.
func TestStallWorldRefusesInTheArenaAndFlagWorlds(t *testing.T) {
	e := world.Entity{CharacterID: 7}
	if stallWorldRefuses(e) {
		t.Fatal("refused outside a match")
	}
	arenaRuntime.Store(&arenaRun{playing: map[int64]*arenaMatch{7: {}}})
	if !stallWorldRefuses(e) {
		t.Fatal("not refused in an arena match")
	}
	arenaRuntime.Store(nil)
	ctfRuntime.Store(&ctfRun{playing: map[int64]*ctfMatch{7: {}}})
	t.Cleanup(func() { ctfRuntime.Store(nil) })
	if !stallWorldRefuses(e) {
		t.Fatal("not refused in a flag match")
	}
}

// The stall open in an arena match answers 0xB0B1 with 0x3c16 (IM_BUSY).
func TestStallOpenRefusedInAnArenaMatch(t *testing.T) {
	f := setupRestrictionTest(t)
	arenaRuntime.Store(&arenaRun{playing: map[int64]*arenaMatch{f.ariaID: {}}})
	t.Cleanup(func() { arenaRuntime.Store(nil) })
	f.send(t, "A", OpStallOpen, stallStr("Aria's stall"))
	if got := f.next(t, "A", OpStallOpenResult); !bytes.Equal(got, stallResult(StallErrBusy)) {
		t.Fatalf("0xB0B1 % x, want 0x3c16", got)
	}
}
