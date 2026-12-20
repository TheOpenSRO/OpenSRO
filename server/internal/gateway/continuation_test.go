package gateway

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// A continuation can run after the command has returned, even if no
// next packet arrives. It must never race another command or outlive
// disconnect bookkeeping.
func TestSessionContinuationOrdering(t *testing.T) {
	conn, peer := net.Pipe()
	defer peer.Close()
	entered := make(chan *Session, 1)
	resume := make(chan struct{})
	resumed := make(chan struct{}, 1)
	srv := Server{Handle: func(ctx context.Context, s *Session, p *proto.Packet) error {
		s.AfterDispatch(0, func() { resumed <- struct{}{} })
		entered <- s
		<-resume
		return nil
	}}
	go srv.serveConn(context.Background(), conn, slog.Default())
	if err := proto.Write(peer, &proto.Packet{Opcode: 1, Data: []byte{1}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	var s *Session
	select {
	case s = <-entered:
	case <-time.After(2 * time.Second):
		close(resume)
		t.Fatal("handler didn't start")
	}
	select {
	case <-resumed:
		close(resume)
		t.Fatal("continuation overlapped handler")
	case <-time.After(20 * time.Millisecond):
		close(resume)
	}
	select {
	case <-resumed:
	case <-time.After(2 * time.Second):
		t.Fatal("continuation blocked behind read")
	}
	peer.Close()
	select {
	case <-s.Gone():
	case <-time.After(2 * time.Second):
		t.Fatal("disconnect blocked")
	}
	s.AfterDispatch(0, func() { resumed <- struct{}{} })
	select {
	case <-resumed:
		t.Fatal("continuation ran after disconnect")
	case <-time.After(20 * time.Millisecond):
	}
}
