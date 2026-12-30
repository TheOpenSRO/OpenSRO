package gateway

import (
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// countedConn1303 counts the writes and the bytes in them.
type countedConn1303 struct {
	net.Conn
	writes, bytes atomic.Int64
}

func (c *countedConn1303) Write(p []byte) (int, error) {
	c.writes.Add(1)
	c.bytes.Add(int64(len(p)))
	return len(p), nil
}

func (c *countedConn1303) Close() error { return nil }

// Players who have something to say at the same time say it in few writes,
// and one who is alone does not wait for anybody.
func TestALinkGathersWhatIsReady(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	conn := &countedConn1303{}
	l := &proxyLink{conn: conn, players: map[uint32]*linkConn{}, written: make(chan struct{})}
	l.wake = sync.NewCond(&l.mu)
	go l.write()
	runtime.Gosched() // it waits for work now

	const players, rounds, size = 50, 20, 100
	for k := range rounds {
		var said sync.WaitGroup
		for id := range uint32(players) {
			said.Add(1)
			go func() {
				defer said.Done()
				l.sendLocked(&linkConn{link: l, id: id}, linkData, make([]byte, size))
			}()
		}
		said.Wait()
		want := int64((k + 1) * players * (size + linkHeader))
		if !waitFor901(func() bool { return conn.bytes.Load() == want }) {
			t.Fatalf("round %d: %d bytes written, want %d", k, conn.bytes.Load(), want)
		}
	}
	if n := conn.writes.Load(); n > 3*rounds {
		t.Errorf("%d players wrote %d times in %d rounds", players, n, rounds)
	}

	before := conn.writes.Load()
	at := time.Now()
	l.sendLocked(&linkConn{link: l, id: 1}, linkData, make([]byte, size))
	for conn.writes.Load() == before && time.Since(at) < 5*time.Second {
		runtime.Gosched()
	}
	if took := time.Since(at); took > 50*time.Millisecond {
		t.Errorf("a player alone waited %v", took)
	}

	l.mu.Lock()
	l.last = true
	l.wake.Signal()
	l.mu.Unlock()
	<-l.written
}
