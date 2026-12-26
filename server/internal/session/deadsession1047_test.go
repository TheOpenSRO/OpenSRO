package session

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Round 1047: a right password takes the place of the account's old
// connection once that has been silent, over real sockets.
func TestDeadSession1047(t *testing.T) {
	f := newLogin788(t, LoginRules{})
	heard := make(chan *gateway.Session, 8)
	saved := make(chan uint64, 8)
	srv := &gateway.Server{
		Handle: func(_ context.Context, s *gateway.Session, _ *proto.Packet) error {
			heard <- s
			return nil
		},
		OnDisconnect: func(s *gateway.Session) {
			time.Sleep(30 * time.Millisecond) // the character's save
			saved <- s.ID()
			f.svc.SessionEnded(s)
		},
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	srv.Addr = addr
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	endSessionsWithTest(t, srv)
	go func() { _ = srv.ListenAndServe(ctx) }()
	connect := func() (net.Conn, *gateway.Session) {
		t.Helper()
		c, err := net.Dial("tcp", addr)
		for i := 0; err != nil && i < 100; i++ { // the listener is coming up
			time.Sleep(10 * time.Millisecond)
			c, err = net.Dial("tcp", addr)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := proto.Write(c, &proto.Packet{Opcode: 0x7001}, nil, nil); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-heard:
			return c, s
		case <-time.After(5 * time.Second):
			t.Fatal("not connected")
			return nil, nil
		}
	}

	oldConn, old := connect()
	if out := f.login("alice", "pw", old, ""); !out.Ack.OK {
		t.Fatalf("first login: %s", ackHex(out))
	}
	_, next := connect()

	// Heard a moment ago: refused, as in the original.
	f.svc.DeadAfter = time.Hour
	if out := f.login("alice", "pw", next, ""); ackHex(out) != "0203" {
		t.Fatalf("a live connection gave way: %s", ackHex(out))
	}
	f.svc.DeadAfter = 40 * time.Millisecond
	time.Sleep(60 * time.Millisecond)
	// A wrong password ends nothing.
	if out := f.login("alice", "no", next, ""); out.Ack.Code != LoginErrPassword {
		t.Fatalf("wrong password: %s", ackHex(out))
	}
	if got, on := f.svc.Online.Session(1); !on || got != old {
		t.Fatal("a wrong password ended the old connection")
	}
	// Silent: the right password takes its place, after its save.
	if out := f.login("alice", "pw", next, ""); !out.Ack.OK {
		t.Fatalf("still locked out: %s", ackHex(out))
	}
	select {
	case id := <-saved:
		if id != old.ID() {
			t.Fatalf("session %d ended, want the old one", id)
		}
	default:
		t.Fatal("let in before the old session was saved")
	}
	if got, _ := f.svc.Online.Session(1); got != next {
		t.Fatal("the new connection does not hold the account")
	}
	_ = oldConn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := oldConn.Read(make([]byte, 64)); err == nil {
		t.Fatal("the old connection is still open")
	}
}
