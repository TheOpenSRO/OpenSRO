package session

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Round 904: the logout countdown (logout.go).

// loggingOut reports whether characterID's countdown is running.
func loggingOut(characterID int64) bool {
	logouts.mu.Lock()
	defer logouts.mu.Unlock()
	for _, j := range logouts.m {
		if j.characterID == characterID {
			return true
		}
	}
	return false
}

func setupLogoutTest(t *testing.T) *tradeTestFixture {
	t.Helper()
	tick, grace := logoutTick, logoutCloseGrace
	logoutTick, logoutCloseGrace = 20*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { logoutTick, logoutCloseGrace = tick, grace })
	return setupTradeTestWith(t, func(d tradeFixtureDeps) []gateway.Handler {
		return []gateway.Handler{LogoutHandler(d.hub)}
	})
}

// TestLogoutCountdownAndDone: 0xB005 {1, 5, mode}, then 0x300A after the
// count, then the server closes the connection.
func TestLogoutCountdownAndDone(t *testing.T) {
	f := setupLogoutTest(t)
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeRestart})
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, []byte{1, 5, LogoutModeRestart}) {
		t.Fatalf("0xB005 % x, want 01 05 02", got)
	}
	if !loggingOut(f.ariaID) {
		t.Fatal("no countdown")
	}
	start := time.Now()
	f.next(t, "A", OpLogoutDone)
	if el := time.Since(start); el < 3*logoutTick {
		t.Fatalf("0x300A after %v: the count did not run", el)
	}
	if loggingOut(f.ariaID) {
		t.Fatal("the countdown outlived 0x300A")
	}
	// The server closes the connection after the grace.
	f.connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadAll(f.rA); err != nil {
		t.Fatalf("the connection was not closed: %v", err)
	}
}

// TestLogoutCancel: 0x7006 while counting answers {1} and nothing follows;
// without a count it answers {2, 0}.
func TestLogoutCancel(t *testing.T) {
	f := setupLogoutTest(t)
	withSettings(t, func(s *settings.Settings) { s.LogoutSeconds = 50 })
	f.send(t, "A", OpLogoutCancel, nil)
	if got := f.next(t, "A", OpLogoutCancelResponse); !bytes.Equal(got, []byte{2, 0, 0}) {
		t.Fatalf("cancel with no count: % x", got)
	}
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, []byte{1, 50, LogoutModeExit}) {
		t.Fatalf("0xB005 % x (the setting's 50)", got)
	}
	// A second request while counting: no answer, the count unchanged.
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	f.none(t, "A", proto.OpLogoutResponse)
	f.send(t, "A", OpLogoutCancel, nil)
	if got := f.next(t, "A", OpLogoutCancelResponse); !bytes.Equal(got, []byte{1}) {
		t.Fatalf("cancel: % x", got)
	}
	if loggingOut(f.ariaID) {
		t.Fatal("still counting after the cancel")
	}
	f.none(t, "A", OpLogoutDone)
}

// TestLogoutRefusedInBattle: the battle state refuses 0x0801.
func TestLogoutRefusedInBattle(t *testing.T) {
	f := setupLogoutTest(t)
	markBattle(f.hub, f.ariaID, time.Now())
	t.Cleanup(func() { battleStates.Delete(f.ariaID) })
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, []byte{2, 0x01, 0x08}) {
		t.Fatalf("in battle: % x, want 02 01 08", got)
	}
	if loggingOut(f.ariaID) {
		t.Fatal("a refused request started a count")
	}
}

// Exercise both system-menu requests and the actual gate. Only a completed
// arrival clears the lock. The other player and the next fight are independent.
func TestTeleportEndsBattleForLogout(t *testing.T) {
	rig := newTeleportRig(t, teleportRigOpts{network: teleportFixture(t), level: 30, gold: 10000, observer: true})
	withSettings(t, func(s *settings.Settings) { s.LogoutSeconds = 50 })
	id, other := rig.players["Aria"].charID, rig.players["Bram"].charID
	for _, who := range []int64{id, other} {
		markBattle(rig.hub, who, time.Now())
		t.Cleanup(func() { forgetBattle(who) })
	}
	battleTold.Store(id, struct{}{})
	request := func(mode byte, want []byte) {
		t.Helper()
		got := rig.roundTrip("Aria", proto.OpLogoutRequest, []byte{mode})
		if got.Opcode != proto.OpLogoutResponse || !bytes.Equal(got.Data, want) {
			t.Fatalf("mode %d: got %#x %x, want %x", mode, got.Opcode, got.Data, want)
		}
	}
	if res := rig.use(1, 65535); res.OK {
		t.Fatal("invalid gate succeeded")
	}
	request(LogoutModeExit, encodeLogoutRefused(LogoutErrBattle))
	if res := rig.use(1, 2); !res.OK {
		t.Fatalf("gate refused: %+v", res)
	}
	rig.arrival()
	if inBattle(id, time.Now()) || !inBattle(other, time.Now()) {
		t.Fatal("arrival must clear only the traveler's combat state")
	}
	e, ok := rig.hub.EntityByCharacterID(id)
	if !ok {
		t.Fatal("traveler missing after warp")
	}
	if code, why := capeRefusalCode(context.Background(), e, 1, time.Now()); code != 0 {
		t.Fatalf("cape change after landing: %s (%#x)", why, code)
	}
	if _, ok := battleTold.Load(id); ok {
		t.Fatal("the next battle would have no start notification")
	}
	for _, mode := range []byte{LogoutModeExit, LogoutModeRestart} {
		request(mode, EncodeLogoutStarted(50, mode))
		if got := rig.roundTrip("Aria", OpLogoutCancel, nil); got.Opcode != OpLogoutCancelResponse || !bytes.Equal(got.Data, []byte{1}) {
			t.Fatalf("cancel: %+v", got)
		}
	}
	markBattle(rig.hub, id, time.Now())
	request(LogoutModeRestart, encodeLogoutRefused(LogoutErrBattle))
}

// TestLogoutCancelsAnExchange: the count's start ends a running exchange
// with 0x182b to both sides.
func TestLogoutCancelsAnExchange(t *testing.T) {
	f := setupLogoutTest(t)
	withSettings(t, func(s *settings.Settings) { s.LogoutSeconds = 50 })
	startTrade(t, f)
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	for _, who := range []string{"A", "B"} {
		if got := f.next(t, who, OpExchangeClosed); !bytes.Equal(got, u16(ExchangeErrCancel)) {
			t.Fatalf("%s: % x, want 0x182b", who, got)
		}
	}
	f.next(t, "A", proto.OpLogoutResponse)
}

// TestLogoutZeroSeconds: a countdown of 0 ends at the next tick.
func TestLogoutZeroSeconds(t *testing.T) {
	f := setupLogoutTest(t)
	withSettings(t, func(s *settings.Settings) { s.LogoutSeconds = 0 })
	f.send(t, "A", proto.OpLogoutRequest, []byte{LogoutModeExit})
	if got := f.next(t, "A", proto.OpLogoutResponse); !bytes.Equal(got, []byte{1, 0, 1}) {
		t.Fatalf("% x", got)
	}
	f.next(t, "A", OpLogoutDone)
}
