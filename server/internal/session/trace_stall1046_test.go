package session

import (
	"testing"
	"time"
)

// The stall and open-market handlers empty the action queue (0x4ad320(1),
// READ): a running trace ends when either opens.
func TestTraceEndsOnStallOpen(t *testing.T) {
	f := setupStallTest(t)
	f.send(t, "A", OpCharacterActionRequest, encodeTraceRequest(uint32(f.bramID)))
	expectResults(t, "the trace", actionResults(t, f.connA, f.rA, 1, time.Second), started)
	f.send(t, "A", OpStallOpen, stallStr("Aria's stall"))
	if got := f.next(t, "A", OpStallOpenResult); len(got) == 0 || got[0] != 1 {
		t.Fatalf("stall open % x", got)
	}
	if _, ok := traces.running(f.ariaID); ok {
		t.Fatal("opening a stall left the trace running")
	}
}

// The queue is emptied before the stall's name is tested (s:0x51606e, then
// 0x474210): a stall refused for its name ends the trace too.
func TestTraceEndsOnRefusedStall(t *testing.T) {
	f := setupStallTest(t)
	f.send(t, "A", OpCharacterActionRequest, encodeTraceRequest(uint32(f.bramID)))
	expectResults(t, "the trace", actionResults(t, f.connA, f.rA, 1, time.Second), started)
	f.send(t, "A", OpStallOpen, stallStr(""))
	if got := f.next(t, "A", OpStallOpenResult); len(got) == 0 || got[0] == 1 {
		t.Fatalf("a stall without a name: % x, want a refusal", got)
	}
	if _, ok := traces.running(f.ariaID); ok {
		t.Fatal("the refused stall left the trace running")
	}
}

func TestTraceEndsOnOpenMarket(t *testing.T) {
	f := setupMarketTest(t)
	f.send(t, "A", OpCharacterActionRequest, encodeTraceRequest(uint32(f.bramID)))
	expectResults(t, "the trace", actionResults(t, f.connA, f.rA, 1, time.Second), started)
	f.open(t, "A")
	if _, ok := traces.running(f.ariaID); ok {
		t.Fatal("opening the market left the trace running")
	}
}
