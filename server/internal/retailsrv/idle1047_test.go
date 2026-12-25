package retailsrv

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/retailgw"
)

// Round 1047: a retail listener closes a session that has sent nothing for
// IdleTimeout (retail sweeps every 10 s and closes past 60 s idle, the 60 s
// INFERRED; the client's keep-alive, one packet every 5 s of silence, keeps a
// live one open).
func TestRetailListenersCloseAnIdleSession(t *testing.T) {
	old := IdleTimeout
	IdleTimeout = 250 * time.Millisecond
	t.Cleanup(func() { IdleTimeout = old })
	h := newHarness(t)
	for _, tc := range []struct{ name, addr string }{
		{"gateway", h.gwAddr},
		{"agent", h.agAddr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := h.dial(tc.addr)
			if _, err := c.ReadIdentity(); err != nil {
				t.Fatalf("identity: %v", err)
			}
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			start := time.Now()
			if _, err := c.Recv(); err == nil {
				t.Fatal("the server sent a message to an idle client")
			} else {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					t.Fatalf("still open after 3 s (our own deadline): %v", err)
				}
			}
			if el := time.Since(start); el < 150*time.Millisecond {
				t.Errorf("closed after %v, before the idle timeout", el)
			}
		})
	}
}

// A keep-alive (0x2002) inside the idle timeout keeps the session open.
func TestRetailListenerKeepsAnAliveSessionOpen(t *testing.T) {
	old := IdleTimeout
	IdleTimeout = 300 * time.Millisecond
	t.Cleanup(func() { IdleTimeout = old })
	h := newHarness(t)
	c := h.dial(h.gwAddr)
	if _, err := c.ReadIdentity(); err != nil {
		t.Fatalf("identity: %v", err)
	}
	for range 8 {
		time.Sleep(100 * time.Millisecond)
		if err := c.Send(OpKeepAlive, nil, false); err != nil {
			t.Fatalf("keep-alive: %v", err)
		}
	}
	// 800 ms above a 300 ms timeout; a request still answered proves it open.
	if err := c.Send(OpIdentity, retailgw.EncodeIdentity(retailgw.ClientModule, 0), true); err != nil {
		t.Fatalf("after keep-alives: %v", err)
	}
	if _, err := c.ReadIdentity(); err != nil {
		t.Fatalf("the session was closed despite keep-alives: %v", err)
	}
}
