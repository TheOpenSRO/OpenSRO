package session

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// serveForTest runs srv until ctx ends and has the test wait for its leaves.
func serveForTest(t testing.TB, ctx context.Context, srv *gateway.Server) {
	t.Helper()
	endSessionsWithTest(t, srv)
	go srv.ListenAndServe(ctx)
}

// endSessionsWithTest ends srv's sessions with the test and waits for their
// OnDisconnect (round 1143). A leave clears what the package keeps by
// character id, and every test's first character is 1: one still running took
// the next test's buffs, quest log and transport. (A live login waits for the
// old session's end: the account is released after the leave.)
func endSessionsWithTest(t testing.TB, srv *gateway.Server) {
	t.Helper()
	var mu sync.Mutex
	seen := map[*gateway.Session]bool{}
	handle := srv.Handle
	srv.Handle = func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		mu.Lock()
		seen[sess] = true
		mu.Unlock()
		return handle(ctx, sess, p)
	}
	t.Cleanup(func() {
		mu.Lock()
		open := make([]*gateway.Session, 0, len(seen))
		for sess := range seen {
			open = append(open, sess)
		}
		mu.Unlock()
		for _, sess := range open {
			sess.Close()
		}
		late := time.After(10 * time.Second)
		for _, sess := range open {
			select {
			case <-sess.Gone():
			case <-late:
				t.Error("a session's leave outlived its test")
				return
			}
		}
	})
}
