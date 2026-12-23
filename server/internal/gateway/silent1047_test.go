package gateway

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Round 1047: a session under EndWhenSilent ends, with its bookkeeping, once
// its client stops sending; one that keeps sending, and one never put under
// it, stay.
func TestEndWhenSilent1047(t *testing.T) {
	const limit = 150 * time.Millisecond
	ended := make(chan byte, 4)
	names := make(chan *Session, 4)
	srv := &Server{
		Handle: func(_ context.Context, s *Session, p *proto.Packet) error {
			if _, known := s.Get("name"); !known {
				s.Set("name", p.Data[0])
				names <- s
			}
			if p.Data[0] != 'n' {
				s.EndWhenSilent(limit)
			}
			return nil
		},
		OnDisconnect: func(s *Session) {
			if n, ok := s.Get("name"); ok {
				ended <- n.(byte)
			}
		},
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv.Addr = ln.Addr().String()
	ln.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() { _ = srv.ListenAndServe(ctx) }()
	open := func(name byte) net.Conn {
		t.Helper()
		c, err := net.Dial("tcp", srv.Addr)
		for i := 0; err != nil && i < 100; i++ {
			time.Sleep(10 * time.Millisecond)
			c, err = net.Dial("tcp", srv.Addr)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := proto.Write(c, &proto.Packet{Opcode: 0x7001, Data: []byte{name}}, nil, nil); err != nil {
			t.Fatal(err)
		}
		<-names
		return c
	}
	open('n') // never under it
	open('s') // falls silent
	beating := open('b')
	for i := 0; i < 12; i++ {
		time.Sleep(limit / 3)
		if err := proto.Write(beating, &proto.Packet{Opcode: 0x7001, Data: []byte{'b'}}, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(ended) != 1 {
		t.Fatalf("%d sessions ended, want the silent one", len(ended))
	}
	if n := <-ended; n != 's' {
		t.Fatalf("session %c ended", n)
	}
	select {
	case n := <-ended:
		if n != 'b' {
			t.Fatalf("session %c ended, want the one that stopped", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the one that stopped sending is still open")
	}
}
