package gateway

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/rand"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// linkClient1300 is a proxy's end of a link, written after
// docs/protocol/proxy_link.md and not with the server's own code.
type linkClient1300 struct {
	t  *testing.T
	c  net.Conn
	r  *bufio.Reader
	mu sync.Mutex
}

func dialLink1300(t *testing.T, path string) *linkClient1300 {
	t.Helper()
	if !waitFor901(func() bool { _, err := os.Stat(path); return err == nil }) {
		t.Fatal("no socket")
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := c.Write([]byte("OPENSRO-LINK/1\r\n")); err != nil {
		t.Fatal(err)
	}
	back := make([]byte, 16)
	if _, err := io.ReadFull(c, back); err != nil || string(back) != "OPENSRO-LINK/1\r\n" {
		t.Fatalf("the server answered %q, %v", back, err)
	}
	return &linkClient1300{t: t, c: c, r: bufio.NewReader(c)}
}

func (l *linkClient1300) send(id uint32, kind byte, p []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := binary.LittleEndian.AppendUint32(nil, uint32(len(p)))
	h = append(binary.LittleEndian.AppendUint32(h, id), kind)
	if _, err := l.c.Write(append(h, p...)); err != nil {
		l.t.Error("send:", err)
	}
}

func (l *linkClient1300) credit(id uint32, n int) {
	l.send(id, 4, binary.LittleEndian.AppendUint32(nil, uint32(n)))
}

func (l *linkClient1300) next() (id uint32, kind byte, p []byte, err error) {
	var h [9]byte
	if _, err = io.ReadFull(l.r, h[:]); err != nil {
		return
	}
	p = make([]byte, binary.LittleEndian.Uint32(h[:]))
	_, err = io.ReadFull(l.r, p)
	return binary.LittleEndian.Uint32(h[4:]), h[8], p, err
}

func packet1300(op uint16, data []byte) []byte {
	var b bytes.Buffer
	if err := proto.Write(&b, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Many players on one link: each is who its header names, hears only what is
// its own, whole and in order however its bytes were cut, and one who leaves
// takes nobody along.
func TestPlayersShareALink(t *testing.T) {
	path := socketPath1268(t)
	stop, ended := startProxySocket1268(t, path)
	l := dialLink1300(t, path)
	const players, rounds = 40, 30
	addr := func(id uint32) string { return net.JoinHostPort("203.0.113.7", itoa1300(4000+int(id))) }
	size := func(id uint32, k int) int { return (int(id)*7919 + k*104729) % 20000 }
	for id := uint32(1); id <= players; id++ {
		l.send(id, 1, nil)
		l.send(id, 2, proxyHeader901(addr(id), "192.0.2.1:15779"))
	}
	go func() {
		rng := rand.New(rand.NewSource(1300))
		rest := map[uint32][]byte{}
		for id := uint32(1); id <= players; id++ {
			for k := range rounds {
				rest[id] = append(rest[id], packet1300(uint16(0x1000+k), bytes.Repeat([]byte{byte(id)}, size(id, k)))...)
			}
		}
		for len(rest) > 0 {
			for id, b := range rest {
				n := min(len(b), 1+rng.Intn(30000))
				l.send(id, 2, b[:n])
				if rest[id] = b[n:]; len(rest[id]) == 0 {
					delete(rest, id)
				}
			}
		}
	}()
	got, done := map[uint32]*bytes.Buffer{}, map[uint32]int{}
	whole, over := 0, 0
	for over < players {
		id, kind, p, err := l.next()
		if err != nil {
			t.Fatalf("after %d whole streams: %v", whole, err)
		}
		switch kind {
		case 2:
			if got[id] == nil {
				got[id] = &bytes.Buffer{}
			}
			got[id].Write(p)
			l.credit(id, len(p))
			for {
				b := got[id].Bytes()
				if len(b) < 6 || len(b) < 6+int(binary.LittleEndian.Uint16(b)) {
					break
				}
				a, err := proto.Read(bufio.NewReader(got[id]), nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				// bufio took more than the packet: put the rest back.
				got[id] = bytes.NewBuffer(append([]byte(nil), b[6+len(a.Data):]...))
				k := done[id]
				want := append([]byte(addr(id)+" "), bytes.Repeat([]byte{byte(id)}, size(id, k))...)
				if a.Opcode != uint16(0x1000+k) || !bytes.Equal(a.Data, want) {
					t.Fatalf("player %d, answer %d: opcode %#x, %d bytes, want %d", id, k, a.Opcode, len(a.Data), len(want))
				}
				if done[id]++; done[id] == rounds {
					whole++
					l.send(id, 3, nil)
				}
			}
		case 3:
			if done[id] != rounds {
				t.Fatalf("player %d was closed after %d answers", id, done[id])
			}
			over++
		}
	}
	stop()
	if err := <-ended; err != nil {
		t.Error(err)
	}
}

func itoa1300(n int) string {
	return string([]byte{byte('0' + n/1000), byte('0' + n/100%10), byte('0' + n/10%10), byte('0' + n%10)})
}

// A player whose client reads nothing gets what its window holds and no more;
// the others on the link go on, and it goes on when it reads again.
func TestASlowPlayerHoldsUpNobody(t *testing.T) {
	path := socketPath1268(t)
	startProxySocket1268(t, path)
	l := dialLink1300(t, path)
	for id := uint32(1); id <= 2; id++ {
		l.send(id, 1, nil)
		l.send(id, 2, proxyHeader901("203.0.113.7:4321", "192.0.2.1:15779"))
	}
	big := make([]byte, 30000)
	const packets = 20 // 600 KB each way, over twice the window
	slow, sentBack := 0, make(chan int, 1000)
	go func() {
		left := 256 << 10
		for range packets {
			p := packet1300(0x1234, big)
			for left < len(p) {
				left += <-sentBack
			}
			left -= len(p)
			l.send(1, 2, p)
		}
	}()
	quick := 0
	ping := packet1300(0x0042, []byte("hello"))
	l.send(2, 2, ping)
	deadline := time.Now().Add(10 * time.Second)
	for (slow < 256<<10 || quick < 200) && time.Now().Before(deadline) {
		id, kind, p, err := l.next()
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case kind == 4 && id == 1:
			sentBack <- int(binary.LittleEndian.Uint32(p))
		case kind == 2 && id == 1:
			slow += len(p) // and no credit for it
		case kind == 2 && id == 2:
			quick++
			l.credit(2, len(p))
			l.send(2, 2, ping)
		}
	}
	if slow != 256<<10 || quick < 200 {
		t.Fatalf("the slow player was sent %d bytes, want its window's %d; the other had %d answers", slow, 256<<10, quick)
	}
	l.credit(1, slow)
	want := packets * (6 + len(big) + len("203.0.113.7:4321 "))
	for slow < want {
		id, kind, p, err := l.next()
		if err != nil {
			t.Fatalf("after %d of %d bytes: %v", slow, want, err)
		}
		switch {
		case kind == 4 && id == 1:
			sentBack <- int(binary.LittleEndian.Uint32(p))
		case kind == 2 && id == 1:
			slow += len(p)
			l.credit(1, len(p))
		}
	}
}

// A proxy that breaks the protocol loses the link; one that says nothing of
// it, or half the magic, is a player's own connection as before.
func TestALinkIsClosedForABadFrame(t *testing.T) {
	path := socketPath1268(t)
	startProxySocket1268(t, path)
	for name, bad := range map[string]func(*linkClient1300){
		"kind":   func(l *linkClient1300) { l.send(1, 9, nil) },
		"credit": func(l *linkClient1300) { l.send(1, 4, []byte{1}) },
		"wealth": func(l *linkClient1300) { l.credit(1, 1) },
		"number": func(l *linkClient1300) { l.send(1, 1, nil) },
		"length": func(l *linkClient1300) { l.c.Write([]byte{0, 0, 0, 1, 1, 0, 0, 0, 2}) },
	} {
		l := dialLink1300(t, path)
		l.send(1, 1, nil)
		bad(l)
		var err error
		for err == nil {
			_, _, _, err = l.next()
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("%s: the link stayed open", name)
		}
	}
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	c.Write([]byte("OPENSRO-"))
	time.Sleep(20 * time.Millisecond)
	c.Write([]byte("LINE/1\r\n12345678"))
	if n, _ := c.Read(make([]byte, 1)); n != 0 {
		t.Error("a connection without a header was answered")
	}
}

// What a proxy may send without credit is a window's worth, read or not.
func TestALinksPlayerTakesAWindow(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	go io.Copy(io.Discard, b)
	l := &proxyLink{conn: a, players: map[uint32]*linkConn{}, written: make(chan struct{})}
	l.wake = sync.NewCond(&l.mu)
	c := &linkConn{link: l, id: 1, credit: linkWindow}
	c.read.cond, c.write.cond = sync.NewCond(&c.mu), sync.NewCond(&c.mu)
	if !c.take(make([]byte, linkWindow)) || c.take([]byte{1}) {
		t.Fatal("the window is not what is taken")
	}
	// Reading a little gives none back yet, half the window does.
	if _, err := io.ReadFull(c, make([]byte, 100)); err != nil || c.take([]byte{1}) {
		t.Fatal("bytes were taken that no credit was given for", err)
	}
	if _, err := io.ReadFull(c, make([]byte, linkWindow/2-100)); err != nil || !c.take(make([]byte, linkWindow/2)) || c.take([]byte{1}) {
		t.Fatal("half a window read did not make room for as much", err)
	}
}

// The deadlines a session relies on hold on a link too.
func TestALinksPlayerHasDeadlines(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	l := &proxyLink{conn: a, players: map[uint32]*linkConn{}, written: make(chan struct{})}
	l.wake = sync.NewCond(&l.mu)
	c := &linkConn{link: l, id: 1, credit: 10}
	c.read.cond, c.write.cond = sync.NewCond(&c.mu), sync.NewCond(&c.mu)
	start := time.Now()
	c.SetReadDeadline(start.Add(30 * time.Millisecond))
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(start) < 30*time.Millisecond {
		t.Fatalf("read: %v after %v", err, time.Since(start))
	}
	c.SetWriteDeadline(time.Now().Add(30 * time.Millisecond))
	if n, err := c.Write(make([]byte, 11)); n != 10 || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("write: %d, %v; want the 10 allowed and the deadline", n, err)
	}
	// A deadline set in the past breaks off a write under way (a stall).
	c.SetWriteDeadline(time.Time{})
	done := make(chan error, 1)
	go func() { _, err := c.Write(make([]byte, 1)); done <- err }()
	time.Sleep(20 * time.Millisecond)
	c.SetWriteDeadline(time.Now())
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the write under way did not end")
	}
	// Close ends a read under way.
	c.SetReadDeadline(time.Time{})
	go func() { _, err := c.Read(make([]byte, 1)); done <- err }()
	time.Sleep(20 * time.Millisecond)
	c.Close()
	if err := <-done; !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
}

// A player whose frame was read before the link failed opens nothing.
func TestAFailedLinkOpensNobody(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	open := []byte{0, 0, 0, 0, 1, 0, 0, 0, 1}
	l := &proxyLink{conn: &headConn{a, open}, players: map[uint32]*linkConn{}, written: make(chan struct{})}
	l.wake = sync.NewCond(&l.mu)
	l.fail(io.ErrClosedPipe)
	if err := l.read(func(*linkConn) { t.Error("a player was served") }); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

// A stream that is read as fast as it comes, but never dry, holds no more than
// its window's worth.
func TestABusyStreamHoldsNoMoreThanItsWindow(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	l := &proxyLink{conn: a, players: map[uint32]*linkConn{}, written: make(chan struct{})}
	l.wake = sync.NewCond(&l.mu)
	c := &linkConn{link: l, id: 1, credit: linkWindow}
	c.read.cond, c.write.cond = sync.NewCond(&c.mu), sync.NewCond(&c.mu)
	next, want := byte(0), byte(0)
	chunk := make([]byte, 1000)
	put := func() {
		for i := range chunk {
			chunk[i] = next
			next++
		}
		if !c.take(chunk) {
			t.Fatal("refused")
		}
	}
	put()
	got := make([]byte, 1000)
	for range 5000 {
		put()
		if _, err := io.ReadFull(c, got); err != nil {
			t.Fatal(err)
		}
		for _, v := range got {
			if v != want {
				t.Fatalf("read %d, want %d", v, want)
			}
			want++
		}
	}
	if cap(c.in) > 16<<10 {
		t.Errorf("the stream holds %d bytes for 1000 unread", cap(c.in))
	}
}
