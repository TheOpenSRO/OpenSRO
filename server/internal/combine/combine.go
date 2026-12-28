// Package combine lets those who wait for a lock have their work done by the
// one who gets it (round 1265, OURS).
//
// A lock that is held for a microsecond is still handed on only as fast as
// the next in line wakes up, and on a busy machine that takes many times as
// long: at 7,000 players hundreds stood in line for work that was nothing.
// Here the first of a line waits for the lock and does everybody's work in
// one hold; the others wake up with theirs done. Nobody waits for more to
// come: who finds the lock free takes it, as before.
package combine

import "sync/atomic"

// Locker is a sync.Mutex or a sync.RWMutex.
type Locker interface {
	TryLock() bool
	Lock()
	Unlock()
}

// Line is the line at one lock. Others may take the lock directly beside it.
// The zero Line is ready.
type Line struct{ last atomic.Pointer[work] }

type work struct {
	f      func()
	before *work
	done   chan struct{}
	failed any
	bad    bool
}

// Do runs f while l is held, perhaps on another goroutine, and returns when
// it has run. Works run in the order they came. f must be short, must not
// take l or end its goroutine (a test's FailNow), and a panic in it is its
// caller's.
func (n *Line) Do(l Locker, f func()) {
	if n.last.Load() == nil && l.TryLock() {
		defer l.Unlock()
		f()
		return
	}
	w := &work{f: f, done: make(chan struct{})}
	ahead := n.last.Load()
	for w.before = ahead; !n.last.CompareAndSwap(ahead, w); w.before = ahead {
		ahead = n.last.Load()
	}
	// From here on w.before is whoever's who does the work.
	if ahead != nil { // somebody ahead is waiting for the lock already
		<-w.done
		w.settle()
		return
	}
	l.Lock()
	var first *work
	for at := n.last.Swap(nil); at != nil; {
		next := at.before
		at.before, first = first, at
		at = next
	}
	for at := first; at != nil; at = at.before {
		at.run()
	}
	l.Unlock()
	for at := first; at != nil; {
		next := at.before // at is its owner's again once told
		if at != w {
			close(at.done)
		}
		at = next
	}
	w.settle()
}

func (w *work) run() {
	w.bad = true
	defer func() {
		if w.bad {
			w.failed = recover()
		}
	}()
	w.f()
	w.bad = false
}

func (w *work) settle() {
	if w.bad {
		panic(w.failed)
	}
}
