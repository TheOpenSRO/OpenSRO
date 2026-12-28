package gateway

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

func TestPaceHoldsBackOnlyABusySession(t *testing.T) {
	start := time.Unix(1000, 0)
	run := func(every time.Duration, sends int) (writes int, longest time.Duration) {
		var p writePace
		free := start // when the writer can write again
		for i := 0; i < sends; i++ {
			due := start.Add(time.Duration(i) * every)
			if due.Before(free) {
				continue // goes out with the write held back
			}
			d := p.wait(due)
			longest = max(longest, d)
			free = due.Add(d)
			p.wrote(free)
			writes++
		}
		return writes, longest
	}
	if writes, longest := run(25*time.Millisecond, 400); writes != 400 || longest != 0 {
		t.Fatalf("40 sends a second: %d writes for 400, held back up to %v", writes, longest)
	}
	writes, longest := run(time.Millisecond, 10000)
	if writes > 560 || writes < 450 {
		t.Fatalf("1,000 sends a second for 10 s: %d writes, want about 500", writes)
	}
	if longest > paceGap {
		t.Fatalf("a write was held back %v, at most %v", longest, paceGap)
	}
	// A busy session that falls silent is answered at once again.
	var p writePace
	now := start
	for i := 0; i < 300; i++ {
		now = now.Add(time.Millisecond)
		p.wrote(now)
	}
	if p.wait(now) == 0 {
		t.Fatal("a busy session is not held back")
	}
	if d := p.wait(now.Add(3 * paceWindow)); d != 0 {
		t.Fatalf("after a silence a write is held back %v", d)
	}
}

// countConn counts the writes and keeps their bytes.
type countConn struct {
	net.Conn
	mu     sync.Mutex
	writes int
	data   bytes.Buffer
}

func (c *countConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes++
	return c.data.Write(b)
}
func (c *countConn) SetWriteDeadline(time.Time) error { return nil }
func (c *countConn) Close() error                     { return nil }

// A stream of small messages goes out whole, in order and in few writes.
func TestABusySessionsMessagesGoOutTogether(t *testing.T) {
	conn := &countConn{}
	s := &Session{conn: conn}
	s.startWriter()
	const sends = 600
	for i := 0; i < sends; i++ {
		if err := s.Send(&proto.Packet{Opcode: 0xB023, Data: []byte{byte(i), byte(i >> 8)}}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Microsecond)
	}
	s.outMu.Lock()
	s.closing = true
	s.outCond.Broadcast()
	s.outMu.Unlock()
	<-s.writerDone
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if conn.writes > sends/4 {
		t.Errorf("%d writes for %d messages", conn.writes, sends)
	}
	in := bufio.NewReader(&conn.data)
	for i := 0; i < sends; i++ {
		p, err := proto.Read(in, nil, nil)
		if err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
		if p.Opcode != 0xB023 || len(p.Data) != 2 || int(p.Data[0])|int(p.Data[1])<<8 != i {
			t.Fatalf("message %d arrived as %04x %v", i, p.Opcode, p.Data)
		}
	}
	if _, err := proto.Read(in, nil, nil); err != io.EOF {
		t.Fatalf("more than was sent: %v", err)
	}
}
