package buff

import (
	"testing"
	"time"
)

// Round 1265: a cast that ends nothing, an attacker with no summon and a state
// that changes no speed only look, beside others that read.
func TestCastsThatEndNothingOnlyLook(t *testing.T) {
	b := NewBooks(16)
	b.SetStatusSpeed(3, 50)
	b.mu.RLock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.EndCategory(1, 0xff, 0, false)
		b.MarkSummon(1, 2, false, time.Now())
		if sp := b.SetStatusSpeed(1, 100); sp.Changed {
			t.Error("no state changed a speed")
		}
		if sp := b.SetStatusSpeed(3, 50); sp.Changed {
			t.Error("the same state changed the speed")
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("a cast that ends nothing waited for a reader")
	}
	b.mu.RUnlock()
	<-done
	if sp := b.SetStatusSpeed(3, 100); !sp.Changed {
		t.Error("the end of the state left the speed")
	}
}
