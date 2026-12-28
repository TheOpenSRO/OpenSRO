package gateway

import "time"

// A crowded session's writes are paced (round 1248). OURS: in a packed town
// each step of each player around was a write, and a packet on the wire, of
// its own: over half the server's time at 3,000 players in one place. A
// session that is written to more than paceBusy times in a paceWindow gets
// what is queued at most every paceGap, in one write. One with less to hear
// is written to at once, as before.
const (
	paceWindow = 100 * time.Millisecond
	paceBusy   = 5
	paceGap    = 20 * time.Millisecond
	// paceStay writes in a window keep a paced session paced: at one a
	// paceGap it makes five, and must not count as quiet for that.
	paceStay = 4
)

// writePace is the pacing of one session's writer, its goroutine's own.
type writePace struct {
	from, last time.Time // the window's start, the last write
	n          int       // writes in the window
	busy       bool      // the window before was a busy one
}

// wrote notes a write.
func (p *writePace) wrote(now time.Time) {
	p.roll(now)
	p.n++
	p.last = now
}

// wait is how long a write due now is held back.
func (p *writePace) wait(now time.Time) time.Duration {
	p.roll(now)
	if !p.busy && p.n <= paceBusy {
		return 0
	}
	return max(0, paceGap-now.Sub(p.last))
}

// roll starts a new window when the last one is over.
func (p *writePace) roll(now time.Time) {
	since := now.Sub(p.from)
	if since < paceWindow {
		return
	}
	p.busy = since < 2*paceWindow && (p.n > paceBusy || p.busy && p.n >= paceStay)
	p.from, p.n = now, 0
}
