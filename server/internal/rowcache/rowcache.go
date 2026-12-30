// Package rowcache keeps a character's rows in memory between a store's
// reads (round 1245). OURS: on a full server four of five database reads
// asked for a worn set or a character row nothing had changed.
//
// A cache is only right while every write of its rows goes through the store
// that owns it, in this process: the server switches it on when it runs as
// one process, never as a front or a world of a cluster. What a write
// outside the server changes is seen after Age, or at the character's next
// entry (Forget).
//
// Not covered: a Writing outside a transaction whose connection breaks under
// its statement while its context lives. Writing does not hear of the error,
// so a read right after it may keep the row without a write the database
// still finishes, until Age or the next entry.
package rowcache

import (
	"context"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Age is how long a value is used before it is read again. Round 1262: five
// minutes, not half a one. Every player's five values were read again each
// time, a sixth of all the database did at 3,000 players.
const Age = 5 * time.Minute

// unsure is how long nothing is kept of a row after a write that may or may
// not have happened: one that answered an error, a transaction whose commit
// did. The database may still finish it, after a read that saw the
// row without it (round 1262).
const unsure = 10 * time.Second

// Cache holds one value per character. The nil Cache keeps nothing.
type Cache[T any] struct {
	clone func(T) T
	now   func() time.Time

	parts [parts]part[T]
}

// parts is how many locks share the characters (round 1265): every blow
// reads several kept rows, and one lock had them all in one line.
const parts = 64

type part[T any] struct {
	mu    sync.Mutex
	rows  map[int64]*row[T]
	swept time.Time
}

func (c *Cache[T]) part(id int64) *part[T] { return &c.parts[uint64(id)%parts] }

type row[T any] struct {
	val   T
	valid bool
	at    time.Time // when val was read, or the row made
	// gen counts the changes; writes is the ones under way, a transaction's
	// until it ends.
	gen    uint64
	writes int
	hold   time.Time // nothing is kept before it (unsure)
}

// Ticket is a read that missed: Put takes its answer only if nothing changed
// the row since.
type Ticket[T any] struct {
	id  int64
	row *row[T]
	gen uint64
}

// New makes a cache. clone copies a value, so no caller holds the cache's own;
// where every caller only reads, it answers the value itself, and an Amend's
// change makes the copy it changes.
func New[T any](clone func(T) T) *Cache[T] {
	c := &Cache[T]{clone: clone, now: time.Now}
	for i := range c.parts {
		c.parts[i].rows = map[int64]*row[T]{}
	}
	return c
}

// Get answers id's value, or a ticket for Put. Inside a transaction it
// answers neither: the caller reads what its own transaction sees.
func (c *Cache[T]) Get(ctx context.Context, id int64) (val T, t *Ticket[T], ok bool) {
	if c == nil || txn.InSQL(ctx) {
		return val, nil, false
	}
	now, p := c.now(), c.part(id)
	p.mu.Lock()
	r := p.rows[id]
	if r == nil {
		p.sweep(now)
		r = &row[T]{at: now}
		p.rows[id] = r
	}
	if r.valid && now.Sub(r.at) < Age {
		val = r.val
		p.mu.Unlock()
		return c.clone(val), nil, true // a value kept is never changed, only replaced
	}
	defer p.mu.Unlock()
	if r.writes > 0 || now.Before(r.hold) {
		return val, nil, false
	}
	return val, &Ticket[T]{id: id, row: r, gen: r.gen}, false
}

// Put keeps what the read of ticket t answered.
func (c *Cache[T]) Put(t *Ticket[T], val T) {
	if c == nil || t == nil {
		return
	}
	val = c.clone(val)
	now, p := c.now(), c.part(t.id)
	p.mu.Lock()
	defer p.mu.Unlock()
	r := t.row
	if p.rows[t.id] != r || r.writes > 0 || r.gen != t.gen {
		return
	}
	r.val, r.valid, r.at = val, true, now
}

// Writing is called before a write of id's rows, inside its transaction if it
// has one, and the function it answers after the write. The value is dropped
// at once, and nothing is kept until the write is done: until the whole
// transaction has ended, so a read beside it never keeps the state it
// replaces.
func (c *Cache[T]) Writing(ctx context.Context, id int64) (done func()) {
	if c == nil {
		return func() {}
	}
	var zero T
	p := c.part(id)
	p.mu.Lock()
	r := p.rows[id]
	if r == nil {
		r = &row[T]{at: c.now()}
		p.rows[id] = r
	}
	r.val, r.valid = zero, false
	r.gen++
	r.writes++
	p.mu.Unlock()
	end := func(sure bool) {
		p.mu.Lock()
		defer p.mu.Unlock()
		r.gen++
		r.writes--
		if !sure {
			r.hold = c.now().Add(unsure)
		}
	}
	if txn.AfterOutcome(ctx, func(o txn.Outcome) { end(o != txn.Unsure) }) {
		return func() {}
	}
	return func() { end(ctx.Err() == nil) }
}

// Amend is Writing for a write that knows what it changes: the function it
// answers takes the change and keeps the value with it, nil after a write
// that failed. Where anything else changed the row meanwhile the value is
// dropped as Writing drops it. Inside a transaction the change is made when it
// has ended, and only if everything written in it stands (round 1262).
func (c *Cache[T]) Amend(ctx context.Context, id int64) (done func(change func(T) T)) {
	if c == nil {
		return func(func(T) T) {}
	}
	var zero T
	p := c.part(id)
	p.mu.Lock()
	r := p.rows[id]
	if r == nil {
		r = &row[T]{at: c.now()}
		p.rows[id] = r
	}
	val, valid := r.val, r.valid
	r.val, r.valid = zero, false
	r.gen++
	r.writes++
	gen := r.gen
	p.mu.Unlock()
	end := func(change func(T) T, sure bool) {
		if valid = valid && change != nil; valid {
			val = change(c.clone(val)) // a reader may still be copying the old one
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if valid && r.gen == gen && r.writes == 1 {
			r.val, r.valid = val, true // as old as it was: Age counts from the read
		}
		if !sure {
			r.hold = c.now().Add(unsure)
		}
		r.gen++
		r.writes--
	}
	var made func(T) T // the writer's, on its own goroutine as its transaction is
	if txn.AfterOutcome(ctx, func(o txn.Outcome) {
		if o != txn.Stands {
			made = nil
		}
		end(made, o != txn.Unsure)
	}) {
		return func(change func(T) T) { made = change }
	}
	return func(change func(T) T) { end(change, change != nil) }
}

// Forget drops id's value, so the next read asks the database.
func (c *Cache[T]) Forget(id int64) {
	if c == nil {
		return
	}
	var zero T
	p := c.part(id)
	p.mu.Lock()
	defer p.mu.Unlock()
	if r := p.rows[id]; r != nil {
		r.val, r.valid = zero, false
		r.gen++
	}
}

// sweep removes the rows nobody has read for a while, once per Age. A row
// being written stays: its writer holds it.
func (p *part[T]) sweep(now time.Time) {
	if now.Sub(p.swept) < Age {
		return
	}
	p.swept = now
	for id, r := range p.rows {
		if r.writes == 0 && now.Sub(r.at) >= Age && !now.Before(r.hold) {
			delete(p.rows, id)
		}
	}
}
