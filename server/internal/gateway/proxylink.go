package gateway

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
)

// Shared links to the proxy (round 1300, OURS; docs/protocol/proxy_link.md).
// A proxy that opens a connection of the proxy's socket with linkMagic instead
// of a PROXY header carries many players over it. Each is a linkConn, a
// net.Conn like any other to the session it serves: what every session writes
// while the link's last write is under way leaves in the next one, so a server
// with thousands of players makes a few writes where it made one for each.
// Nothing is held back for it.
//
// A frame is u32 length of the payload, u32 player, u8 kind, the payload,
// little-endian. The proxy numbers the players of a link and never uses a
// number twice.
const (
	linkMagic  = "OPENSRO-LINK/1\r\n" // 16 bytes, the least a PROXY v2 header has
	linkHeader = 9

	linkOpen   = 1 // proxy: a new player; its data opens with the PROXY header
	linkData   = 2 // either: bytes of its stream
	linkClose  = 3 // either: the stream is over
	linkCredit = 4 // either: u32, how many more bytes the other may send

	// linkWindow is how many bytes of one player's stream may be under way in
	// each direction: what a connection of its own holds (proxySocketBuffer).
	linkWindow = proxySocketBuffer
	// linkFrameMax is the most one data frame carries.
	linkFrameMax = 64 << 10
	// linkQueueMax is how much may wait for a link's writer before the
	// sessions wait too: a proxy that reads nothing at all.
	linkQueueMax = 32 << 20
)

var errLinkFrame = errors.New("gateway: the proxy broke the link's protocol")

// headConn is a connection some bytes of which were read already.
type headConn struct {
	net.Conn
	head []byte
}

func (c *headConn) Read(p []byte) (int, error) {
	if len(c.head) > 0 {
		n := copy(p, c.head)
		c.head = c.head[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// fromProxy is whether conn came in on the proxy's socket.
func fromProxy(conn net.Conn) bool {
	switch conn.(type) {
	case *headConn, *linkConn:
		return true
	}
	return false
}

// serveProxy serves one connection of the proxy's socket: a link, or a player's
// own.
func (s *Server) serveProxy(ctx context.Context, conn net.Conn, logger *slog.Logger) {
	if sock, ok := conn.(*net.UnixConn); ok {
		_ = sock.SetWriteBuffer(proxySocketBuffer)
		_ = sock.SetReadBuffer(proxySocketBuffer)
	}
	head := make([]byte, len(linkMagic))
	_ = conn.SetReadDeadline(time.Now().Add(ProxyHeaderTimeout))
	n, err := io.ReadFull(conn, head)
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil || string(head) != linkMagic {
		s.serveConn(ctx, &headConn{conn, head[:n]}, logger)
		return
	}
	if _, err := conn.Write([]byte(linkMagic)); err != nil {
		conn.Close()
		return
	}
	l := &proxyLink{conn: conn, players: map[uint32]*linkConn{}, written: make(chan struct{})}
	l.wake = sync.NewCond(&l.mu)
	s.links.Store(l, struct{}{})
	metrics.ProxyLinks.Inc()
	logger.Info("the proxy opened a shared link")
	go l.write()
	err = l.read(func(c *linkConn) { s.serveConn(ctx, c, logger) })
	l.fail(err)
	s.links.Delete(l)
	metrics.ProxyLinks.Dec()
	logger.Info("a shared link ended", "err", err)
}

// drainLinks gives the links' writers up to limit for what is queued: the last
// words of a server that stops.
func (s *Server) drainLinks(limit time.Duration) {
	end := time.Now().Add(limit)
	s.links.Range(func(k, _ any) bool {
		l := k.(*proxyLink)
		l.mu.Lock()
		l.last = true
		l.wake.Signal()
		l.mu.Unlock()
		select {
		case <-l.written:
		case <-time.After(time.Until(end)):
		}
		return true
	})
}

// proxyLink is one shared connection. Its lock is taken under a linkConn's,
// never the other way round.
type proxyLink struct {
	conn    net.Conn
	written chan struct{} // closed when the writer has ended

	mu      sync.Mutex
	wake    *sync.Cond // the writer's
	out     []byte
	last    bool // end once out is written
	err     error
	players map[uint32]*linkConn
	// waiting is who found out full; the writer wakes them.
	waiting []*linkConn
}

// write is the link's writer: all that is queued, in one write. Whoever queues
// the first frame has it run next, before the others that are about to queue
// theirs; so it lets every goroutine that is ready go first, once. It waits
// for nothing: with nobody ready it goes straight on.
func (l *proxyLink) write() {
	defer close(l.written)
	var spare []byte
	for {
		l.mu.Lock()
		for len(l.out) == 0 && l.err == nil && !l.last {
			l.wake.Wait()
		}
		if l.err == nil && !l.last {
			l.mu.Unlock()
			runtime.Gosched()
			l.mu.Lock()
		}
		if l.err != nil || len(l.out) == 0 {
			l.mu.Unlock()
			return
		}
		buf := l.out
		l.out = spare[:0]
		waiting := l.waiting
		l.waiting = nil
		l.mu.Unlock()
		for _, c := range waiting {
			c.mu.Lock()
			c.linkFull = false
			c.write.wake()
			c.mu.Unlock()
		}
		metrics.ProxyLinkWrites.Inc()
		if _, err := l.conn.Write(buf); err != nil {
			l.fail(err)
			return
		}
		if spare = buf; cap(spare) > 4<<20 {
			spare = nil // a crowd's burst, not what is usual
		}
	}
}

// sendLocked queues a frame. It is false, and c listed for a wake, when a data
// frame finds the queue full. c.mu is held.
func (l *proxyLink) sendLocked(c *linkConn, kind byte, payload []byte) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return true // c hears of it from fail
	}
	if kind == linkData && len(l.out) > linkQueueMax {
		l.waiting = append(l.waiting, c)
		c.linkFull = true
		return false
	}
	var h [linkHeader]byte
	binary.LittleEndian.PutUint32(h[:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(h[4:], c.id)
	h[8] = kind
	l.out = append(append(l.out, h[:]...), payload...)
	if kind == linkClose {
		delete(l.players, c.id)
	}
	l.wake.Signal()
	return true
}

func (l *proxyLink) player(id uint32) *linkConn {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.players[id]
}

// read is the link's reader, until the connection ends or the proxy breaks the
// protocol. Frames of a player who is gone are passed over: they crossed the
// close.
func (l *proxyLink) read(serve func(*linkConn)) error {
	r := bufio.NewReaderSize(l.conn, proxySocketBuffer)
	var h [linkHeader]byte
	payload := make([]byte, linkFrameMax)
	newest := int64(-1)
	for {
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return err
		}
		n, id := binary.LittleEndian.Uint32(h[:]), binary.LittleEndian.Uint32(h[4:])
		if n > linkFrameMax {
			return fmt.Errorf("%w: a frame of %d bytes", errLinkFrame, n)
		}
		p := payload[:n]
		if _, err := io.ReadFull(r, p); err != nil {
			return err
		}
		c := l.player(id)
		switch kind := h[8]; {
		case kind == linkOpen:
			if int64(id) <= newest {
				return fmt.Errorf("%w: player %d opened after %d", errLinkFrame, id, newest)
			}
			newest = int64(id)
			c = &linkConn{link: l, id: id, credit: linkWindow}
			c.read.cond, c.write.cond = sync.NewCond(&c.mu), sync.NewCond(&c.mu)
			l.mu.Lock()
			err := l.err // the writer may have failed with this frame read already
			if err == nil {
				l.players[id] = c
			}
			l.mu.Unlock()
			if err != nil {
				return err
			}
			go serve(c)
		case kind != linkData && kind != linkClose && kind != linkCredit:
			return fmt.Errorf("%w: kind %d", errLinkFrame, kind)
		case c == nil:
		case kind == linkData:
			if !c.take(p) {
				return fmt.Errorf("%w: player %d sent past its window", errLinkFrame, id)
			}
		case kind == linkClose:
			c.end(io.EOF)
		case n != 4:
			return fmt.Errorf("%w: a credit of %d bytes", errLinkFrame, n)
		default:
			if !c.allow(int64(binary.LittleEndian.Uint32(p))) {
				return fmt.Errorf("%w: too much credit for player %d", errLinkFrame, id)
			}
		}
	}
}

// fail ends the link and every player on it.
func (l *proxyLink) fail(err error) {
	l.mu.Lock()
	if l.err != nil {
		l.mu.Unlock()
		return
	}
	l.err = err
	players := l.players
	l.players, l.out, l.waiting = nil, nil, nil
	l.wake.Signal()
	l.mu.Unlock()
	l.conn.Close()
	for _, c := range players {
		c.end(io.EOF)
	}
}

// linkConn is one player of a link, as a net.Conn.
type linkConn struct {
	link *proxyLink
	id   uint32

	mu     sync.Mutex
	in     []byte // received and not read, from at on
	at     int
	taken  int   // read since the last credit
	credit int64 // what may still be sent
	gone   error // the other side is over
	closed bool
	// linkFull: the link's queue took no more.
	linkFull    bool
	read, write linkWait
}

// linkWait is who waits in one direction, and until when. The timer runs only
// while somebody waits: a session sets a deadline for every write.
type linkWait struct {
	cond    *sync.Cond
	waiting int
	until   time.Time
	timer   *time.Timer
}

func (w *linkWait) wake() {
	if w.waiting > 0 {
		w.cond.Broadcast()
	}
}

func (w *linkWait) passed() bool { return !w.until.IsZero() && !time.Now().Before(w.until) }

// wait waits for a wake or the deadline. The conn's lock is held.
func (w *linkWait) wait() {
	if !w.until.IsZero() {
		if left := time.Until(w.until); w.timer == nil {
			w.timer = time.AfterFunc(left, func() {
				w.cond.L.Lock()
				w.cond.Broadcast()
				w.cond.L.Unlock()
			})
		} else {
			w.timer.Reset(left)
		}
	}
	w.waiting++
	w.cond.Wait()
	w.waiting--
	if w.timer != nil {
		w.timer.Stop()
	}
}

// take is a data frame's bytes; false when there were more than allowed.
func (c *linkConn) take(p []byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.in)-c.at+c.taken+len(p) > linkWindow {
		return false
	}
	if c.closed || c.gone != nil {
		return true
	}
	if c.at > 0 && c.at >= len(c.in)-c.at {
		// What was read makes room, for a stream that never runs dry too.
		c.in = c.in[:copy(c.in, c.in[c.at:])]
		c.at = 0
	}
	c.in = append(c.in, p...)
	c.read.wake()
	return true
}

func (c *linkConn) allow(n int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.credit += n
	c.write.wake()
	return c.credit <= linkWindow
}

func (c *linkConn) end(err error) {
	c.mu.Lock()
	if c.gone == nil {
		c.gone = err
	}
	c.read.wake()
	c.write.wake()
	c.mu.Unlock()
}

// Read implements net.Conn.
func (c *linkConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		switch {
		case c.closed:
			return 0, net.ErrClosed
		case c.read.passed():
			return 0, os.ErrDeadlineExceeded
		case len(p) == 0:
			return 0, nil
		case c.at < len(c.in):
			n := copy(p, c.in[c.at:])
			if c.at += n; c.at == len(c.in) {
				if c.in, c.at = c.in[:0], 0; cap(c.in) > 16<<10 {
					c.in = nil
				}
			}
			if c.taken += n; c.taken >= linkWindow/2 && c.gone == nil {
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], uint32(c.taken))
				c.taken = 0
				c.link.sendLocked(c, linkCredit, b[:])
			}
			return n, nil
		case c.gone != nil:
			return 0, c.gone
		}
		c.read.wait()
	}
}

// Write implements net.Conn: it returns when the link has taken all of p.
func (c *linkConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	written := 0
	for len(p) > 0 {
		switch {
		case c.closed:
			return written, net.ErrClosed
		case c.gone != nil:
			return written, io.ErrClosedPipe
		case c.write.passed():
			return written, os.ErrDeadlineExceeded
		case c.credit > 0 && !c.linkFull:
			n := int(min(c.credit, linkFrameMax, int64(len(p))))
			if c.link.sendLocked(c, linkData, p[:n]) {
				c.credit -= int64(n)
				written += n
				p = p[n:]
			}
			continue
		}
		c.write.wait()
	}
	return written, nil
}

// Close implements net.Conn. What was written before still goes out.
func (c *linkConn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return net.ErrClosed
	}
	c.closed, c.in = true, nil
	c.link.sendLocked(c, linkClose, nil)
	c.read.wake()
	c.write.wake()
	return nil
}

// LocalAddr implements net.Conn.
func (c *linkConn) LocalAddr() net.Addr { return c.link.conn.LocalAddr() }

// RemoteAddr implements net.Conn: the proxy's. The session has the player's.
func (c *linkConn) RemoteAddr() net.Addr { return c.link.conn.RemoteAddr() }

// SetDeadline implements net.Conn.
func (c *linkConn) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}

// SetReadDeadline implements net.Conn.
func (c *linkConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.read.until = t
	c.read.wake()
	return nil
}

// SetWriteDeadline implements net.Conn.
func (c *linkConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.write.until = t
	c.write.wake()
	return nil
}
