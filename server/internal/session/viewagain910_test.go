package session

// Round 910: the view sent again (viewagain.go). A session in the world asks
// and is sent the players its client holds, as a group spawn, after the
// answer; nobody else hears of it; a second request within the interval is
// refused; a session with no character, and an unreadable request, get what
// the doc says. NEGATIVE: before round 910 a 0x000E is dropped by the
// handler chain like any opcode nobody handles (no answer).

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func viewAgainFixture(t *testing.T) *deadWorldFixture {
	t.Helper()
	return startDeadWorldFixtureWith(t, func(_ character.Store, hub *world.Hub) gateway.Handler {
		return ViewAgainHandler(hub, nil)
	})
}

func expectViewAgainAnswer(t *testing.T, f *deadWorldFixture, want byte) {
	t.Helper()
	p := f.read(t, f.connA, f.rA)
	if p.Opcode != OpViewAgainAnswer || len(p.Data) != 2 || p.Data[0] != ViewAgainVersion || p.Data[1] != want {
		t.Fatalf("got %#04x % x, want 0x000f 01 %02x", p.Opcode, p.Data, want)
	}
}

func TestViewAgain910SendsTheHeldPlayersToTheAskerOnly(t *testing.T) {
	f := viewAgainFixture(t)
	known := func() int {
		v := playerViewOf(f.aria)
		v.mu.Lock()
		defer v.mu.Unlock()
		return len(v.known)
	}
	if known() != 1 {
		t.Fatalf("Aria holds %d player(s) before, want 1 (Bram)", known())
	}
	f.send(t, f.connA, OpViewAgain, []byte{ViewAgainVersion})
	expectViewAgainAnswer(t, f, ViewAgainSent)
	// Bram again, as a group spawn (the arrival's form), to Aria.
	first := f.read(t, f.connA, f.rA)
	recs := playerSpawnsIn(t, first, func() *proto.Packet { return f.read(t, f.connA, f.rA) })
	if first.Opcode != 0x3017 || len(recs) != 1 || int64(recs[0].UID) != f.bram {
		t.Fatalf("after the answer: %#04x with %d record(s), want one group spawn of Bram", first.Opcode, len(recs))
	}
	// The known set is as it was, and Bram hears nothing.
	if known() != 1 {
		t.Errorf("Aria holds %d player(s) after, want 1", known())
	}
	if !f.nothing(t, f.connB, f.rB) {
		t.Error("Bram was sent something for Aria's request")
	}
	if !f.nothing(t, f.connA, f.rA) {
		t.Error("Aria was sent more than the answer and the one group")
	}
}

func TestViewAgain910IsLimitedPerSession(t *testing.T) {
	f := viewAgainFixture(t)
	f.send(t, f.connA, OpViewAgain, []byte{ViewAgainVersion})
	expectViewAgainAnswer(t, f, ViewAgainSent)
	first := f.read(t, f.connA, f.rA)
	playerSpawnsIn(t, first, func() *proto.Packet { return f.read(t, f.connA, f.rA) })
	// At once again: refused, nothing sent.
	f.send(t, f.connA, OpViewAgain, []byte{ViewAgainVersion})
	expectViewAgainAnswer(t, f, ViewAgainTooSoon)
	if !f.nothing(t, f.connA, f.rA) {
		t.Error("a request refused as too soon was followed by frames")
	}
	if ViewAgainInterval < time.Second {
		t.Errorf("the interval is %v, want a few seconds", ViewAgainInterval)
	}
}

func TestViewAgain910UnreadableOrOutOfTheWorld(t *testing.T) {
	f := viewAgainFixture(t)
	// Not the version byte alone: ignored, no answer.
	for _, bad := range [][]byte{nil, {2}, {1, 0}} {
		f.send(t, f.connA, OpViewAgain, bad)
	}
	if !f.nothing(t, f.connA, f.rA) {
		t.Error("an unreadable request was answered")
	}
	// A session with no character in the world.
	if v, _, _ := viewAgainVerdict(f.hub, gateway.NewTestSession(91001), time.Now()); v != ViewAgainNotInWorld {
		t.Errorf("out of the world: verdict %d, want %d", v, ViewAgainNotInWorld)
	}
	// After the interval the same session is served again.
	sa, _ := f.hub.EntityByCharacterID(f.aria)
	if v, _, _ := viewAgainVerdict(f.hub, sa.Session, time.Now()); v != ViewAgainSent {
		t.Fatalf("first: verdict %d", v)
	}
	if v, _, _ := viewAgainVerdict(f.hub, sa.Session, time.Now().Add(ViewAgainInterval-time.Millisecond)); v != ViewAgainTooSoon {
		t.Errorf("inside the interval: verdict %d, want too soon", v)
	}
	if v, _, _ := viewAgainVerdict(f.hub, sa.Session, time.Now().Add(ViewAgainInterval+time.Second)); v != ViewAgainSent {
		t.Errorf("after the interval: verdict %d, want sent", v)
	}
}
