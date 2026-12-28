package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// A player's frostbite and slow now move its run speed (statuseffect's
// SpeedPercent): frostbite halves it, slow takes it to 75 %, and the end of
// the state restores the base. The server reads the same buffBooks.RunSpeed
// for its own leg and claim bound, so both ends agree.
func TestPlayerStatusSpeedSlowsTheRun(t *testing.T) {
	fx := statusFXForTest(t)
	const id int64 = 424242
	t.Cleanup(func() {
		fx.mu.Lock()
		delete(fx.pcs, id)
		fx.mu.Unlock()
		buffBooks.SetStatusSpeed(id, 100)
	})
	base := buffBooks.RunSpeed(id)
	if base == 0 {
		t.Fatal("base run speed is 0")
	}
	nowMs := fx.ms(time.Now())
	put := func(code string, values []int) {
		rec, ok := statuseffect.Resolve(statuseffect.Run{Code: code, Values: values},
			statuseffect.Target{Level: 1}, nowMs, func(int, int) bool { return true })
		if !ok {
			t.Fatalf("resolve %s %v", code, values)
		}
		h := &statuseffect.Holder{}
		h.Put(rec)
		fx.mu.Lock()
		fx.pcs[id] = h
		fx.mu.Unlock()
	}

	put("fb", []int{40000, 100})
	fx.syncPlayerSpeed(nil, id)
	if got, want := buffBooks.RunSpeed(id), base*50/100; got != want {
		t.Fatalf("frostbite run speed %d, want %d (base %d)", got, want, base)
	}

	put("sl", []int{4000, 100, 0})
	fx.syncPlayerSpeed(nil, id)
	if got, want := buffBooks.RunSpeed(id), uint32(float64(base)*0.75+0.5); got != want {
		t.Fatalf("slow run speed %d, want %d (base %d)", got, want, base)
	}

	fx.mu.Lock()
	delete(fx.pcs, id)
	fx.mu.Unlock()
	fx.syncPlayerSpeed(nil, id)
	if got := buffBooks.RunSpeed(id); got != base {
		t.Fatalf("after the states end run speed %d, want the base %d", got, base)
	}
}

// syncPlayerSpeed takes its own lock, not buffLock: a cast holds the
// target's buffLock while applySupport -> cureCharacter runs, and the speed
// sync called from there must not block on the lock its caller holds.
func TestPlayerStatusSpeedDoesNotTakeTheBuffLock(t *testing.T) {
	fx := statusFXForTest(t)
	const id int64 = 424243
	t.Cleanup(func() { buffBooks.SetStatusSpeed(id, 100) })
	l := buffLock(id)
	l.Lock()
	defer l.Unlock()
	done := make(chan struct{})
	go func() {
		fx.syncPlayerSpeed(nil, id)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("syncPlayerSpeed blocked on the buffLock the caster holds")
	}
}
