package world

import (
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
	// newest is the hub's latest arrival (Entity.Arrival).
	newest atomic.Uint64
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
	if e := h.bySession[sessionID]; e != nil {
		publishLocked(e)
		h.pub.sessions.Store(sessionID, e.slot)
	} else {
		h.pub.sessions.Delete(sessionID)
	}
	for _, id := range characterIDs {
		if e := h.byChar[id]; e != nil {
			publishLocked(e)
			h.pub.chars.Store(id, e.slot)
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

// watchers is everyone in the ViewRadius window of c but self.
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
		r.Watchers = h.pub.watchers(r.Entity.Cell, r.Entity.Session.ID())
	}
}
