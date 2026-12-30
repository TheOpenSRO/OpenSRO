package world

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// What a hub publishes of its entities, read without the hub's lock (round
// 1262, OURS). Who somebody is, where they stand and whether they live is
// asked many times at every blow, step and message. Under the hub's lock
// those questions queued behind every move, and at 7,000 players over a
// thousand sessions waited there at once (MEASURED).
//
// Every method that changes an entity publishes a copy before it lets the
// lock go (publishLocked, or syncLocked where the entity enters or leaves an
// index), so a caller sees its own change at once. A published copy is never
// written again, and neither is a Mover once an entity has it: the leg is
// replaced, not changed. A copy's Pos is that of the last change; whoever
// reads it gets the leg's position at that moment, as from outLocked.
// TestPublishedIsWhatTheLockHolds goes through every method.
type published struct {
	chars    sync.Map // character id -> *atomic.Pointer[Entity]
	sessions sync.Map // session id -> *atomic.Pointer[Entity]
	cells    sync.Map // combat.Cell -> []Watcher, everyone in the block
	// crossing is odd while somebody is between two blocks: out of the one
	// and not yet in the other (watchers).
	crossing atomic.Uint64
	// newest is the hub's latest arrival (Entity.Arrival).
	newest atomic.Uint64
	// lately is the last arrivals, oldest first, a slice never written again
	// once stored: at most latelyKept of them.
	lately atomic.Pointer[[]arrival]
	// pending is the list with a newcomer on it who is not published yet. The
	// hub's lock guards it.
	pending *[]arrival
	size    atomic.Int64 // sessions, about
	// clock is the hub's when it is not time.Now.
	clock atomic.Pointer[func() time.Time]
}

func (p *published) now() time.Time {
	if f := p.clock.Load(); f != nil {
		return (*f)()
	}
	return time.Now()
}

func (p *published) read(index *sync.Map, id any) (Entity, bool) {
	v, ok := index.Load(id)
	if !ok {
		return Entity{}, false
	}
	return outLocked(v.(*atomic.Pointer[Entity]).Load(), p.now()), true
}

// nobody is no session's id.
const nobody = ^uint64(0)

// latelyKept is how many arrivals are published. An index is a tenth of a
// second old, at most a few seconds on a server in trouble.
const latelyKept = 256

// arrivedLocked publishes an arrival. The one who arrives is not published
// yet; until then readers of the old list find newest ahead of it and ask
// under the lock. Caller must hold the hub's lock for writing.
func (p *published) arrivedLocked(a arrival) {
	var had []arrival
	if l := p.lately.Load(); l != nil {
		had = *l
	}
	if len(had) >= latelyKept {
		had = had[len(had)-latelyKept+1:]
	}
	list := append(append(make([]arrival, 0, len(had)+1), had...), a)
	p.pending = &list
}

// arrivedSince is the arrivals after through, where the published list holds
// them all, up to newest.
func (p *published) arrivedSince(through, newest uint64) ([]arrival, bool) {
	l := p.lately.Load()
	if l == nil || len(*l) == 0 || (*l)[len(*l)-1].seq < newest {
		return nil, false
	}
	list := *l
	if len(list) >= latelyKept && list[0].seq > through {
		return nil, false // older ones may be missing
	}
	i := len(list)
	for i > 0 && list[i-1].seq > through {
		i--
	}
	return list[i:], true
}

// all is everyone in the hub that keep takes, nil for everyone. It copies
// thousands, several times a second: under the hub's lock every step taken
// meanwhile waited for it (round 1265).
func (p *published) all(keep func(*Entity) bool) []Entity {
	return p.appendAll(nil, keep)
}

// appendAll is all, appended to out.
func (p *published) appendAll(out []Entity, keep func(*Entity) bool) []Entity {
	now := p.now()
	if keep == nil {
		out = slices.Grow(out, int(p.size.Load()))
	}
	p.sessions.Range(func(_, v any) bool {
		if e := v.(*atomic.Pointer[Entity]).Load(); keep == nil || keep(e) {
			out = append(out, outLocked(e, now))
		}
		return true
	})
	return out
}

// candidates is ZoneCandidates when nobody has arrived since the index.
func (p *published) candidates(zone string, sessionIDs []uint64, through uint64) []Entity {
	now := p.now()
	out := make([]Entity, 0, len(sessionIDs))
	for _, id := range sessionIDs {
		v, ok := p.sessions.Load(id)
		if !ok {
			continue
		}
		if e := v.(*atomic.Pointer[Entity]).Load(); e.Zone == zone && e.Arrival <= through {
			out = append(out, outLocked(e, now))
		}
	}
	return out
}

// publishLocked makes e as it is now what readers get. Caller must hold the
// hub's lock for writing.
func publishLocked(e *Entity) {
	c := *e
	if e.slot == nil {
		e.slot = &atomic.Pointer[Entity]{}
	}
	c.slot = nil
	e.slot.Store(&c)
}

// syncLocked brings the published indexes in line with the hub's own for a
// session and the characters it held or holds, in one step each: a character
// changing zones is never missing in between. Caller must hold h.mu for
// writing.
func (h *Hub) syncLocked(sessionID uint64, characterIDs ...int64) {
	defer func() { h.pub.size.Store(int64(len(h.bySession))) }()
	if e := h.bySession[sessionID]; e != nil {
		publishLocked(e)
		h.pub.sessions.Store(sessionID, e.slot)
		if l := h.pub.pending; l != nil {
			h.pub.lately.Store(l) // the newcomer can be read now
			h.pub.pending = nil
		}
	} else {
		h.pub.sessions.Delete(sessionID)
	}
	for _, id := range characterIDs {
		if e := h.byChar[id]; e != nil {
			publishLocked(e)
			h.pub.chars.Store(id, e.slot)
			presence.Store(id, h) // whoever Locate sends here finds them
		} else {
			h.pub.chars.Delete(id)
		}
	}
}

// fileLocked publishes who stands in a block. Caller must hold the hub's
// lock for writing.
func (p *published) fileLocked(c combat.Cell, in map[uint64]*Entity) {
	if len(in) == 0 {
		p.cells.Delete(c)
		return
	}
	who := make([]Watcher, 0, len(in))
	for _, e := range in {
		who = append(who, Watcher{Session: e.Session, CharacterID: e.CharacterID})
	}
	p.cells.Store(c, who)
}

// watchers is everyone in the ViewRadius window of c but self. The blocks are
// read one by one, so somebody crossing from one to the other meanwhile could
// be missed in both, and would never hear of this move: a reading that
// overlaps a crossing is taken again, at last under the lock.
func (h *Hub) watchers(c combat.Cell, self uint64) []Watcher {
	for range 4 {
		before := h.pub.crossing.Load()
		if before%2 != 0 {
			continue
		}
		if out := h.pub.watchers(c, self); h.pub.crossing.Load() == before {
			return out
		}
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.pub.watchers(c, self)
}

// crossLocked runs f, which takes somebody out of one block and files them in
// another, as one step for watchers. Caller must hold h.mu for writing.
func (h *Hub) crossLocked(f func()) {
	h.pub.crossing.Add(1)
	defer h.pub.crossing.Add(1)
	f()
}

func (p *published) watchers(c combat.Cell, self uint64) []Watcher {
	var blocks [(2*ViewRadius + 1) * (2*ViewRadius + 1)][]Watcher
	n, total := 0, 0
	for x := c.X - ViewRadius; x <= c.X+ViewRadius; x++ {
		for z := c.Z - ViewRadius; z <= c.Z+ViewRadius; z++ {
			if v, ok := p.cells.Load(combat.Cell{Zone: c.Zone, X: x, Z: z}); ok {
				blocks[n] = v.([]Watcher)
				total += len(blocks[n])
				n++
			}
		}
	}
	out := make([]Watcher, 0, total)
	for _, b := range blocks[:n] {
		for _, w := range b {
			if w.Session.ID() != self {
				out = append(out, w)
			}
		}
	}
	return out
}

// unlockAndWatch lets go of the hub's lock and only then lists who sees the
// entity that r placed: in a crowd that list was most of what a move did
// under the lock. Who gains and who loses the entity (crossingLocked) stays
// under it, so that two crossing each other's edge at once both see it.
func (h *Hub) unlockAndWatch(r *MoveResult) {
	h.mu.Unlock()
	if r.refiled {
		r.Watchers = h.watchers(r.Entity.Cell, r.Entity.Session.ID())
	}
}
