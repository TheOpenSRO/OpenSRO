package session

import (
	"maps"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The ground items' area of interest (round 1008). Until it, every message
// about a ground item -- it appeared, it is gone, somebody bent to pick it
// up, its owner's window passed -- went to every player of the item's zone,
// and under -full-map a zone is the whole world: a crowd hunting cost a
// number of packets that grew with the square of the players (measured,
// docs/SWARM_HUNT.md). Now the news of an item goes to the players whose
// window holds the item's cell, the window the monsters use (aoi.go: the
// 3 x 3 message blocks around the block the player's view is centred on).
//
// What a player is owed, as for a monster:
//
//   - The list (OpGroundItemList) names the items of the window, no more.
//   - An item dropped or removed in the window is told as before.
//   - A view that moves (monsterAOI.reconcile) is sent the items of the cells
//     its window gained, each as an OpGroundItemSpawned marked Lying (it was
//     there already: no drop sound, no wait for a dying monster), and an
//     OpGroundItemRemoved with the reason GroundItemRemovedLeft for each item
//     of the cells it lost.
//
// The owner and party rules of a drop are untouched: who may pick an item is
// the hub's PickCheck, and the owner a viewer is shown is forViewer's.
//
// OURS: the framing (the Lying byte, the reason 2). INFERRED: that an item
// coming into view is not a fresh drop to the client -- the engine's spawn
// trailer carries a source byte only for a drop (GroundItemSnapshot.DropperID
// has the chain), and the list this protocol already had shows its items
// silently.
//
// With no area-of-interest runtime serving the world (a unit test, a tool)
// everything is as before: the whole zone is told, the list is the zone's.

// GroundItemRemovedLeft is OpGroundItemRemoved's reason for an item that is
// still on the ground but no longer in the viewer's window.
const GroundItemRemovedLeft int32 = 2

// groundHubs is the ground-item hub of each world hub that has one bound
// (bindGround): how the area of interest, which is handed a world, finds the
// items to tell a moving view about.
var groundHubs sync.Map // *world.Hub -> *grounditem.Hub

// bindGround records ground as hub's ground-item hub.
func bindGround(hub *world.Hub, ground *grounditem.Hub) {
	if hub != nil && ground != nil {
		groundHubs.Store(hub, ground)
	}
}

// groundOfWorld is hub's ground-item hub: the one bound to it, else its game
// world's own (an instance), else nil.
func groundOfWorld(hub *world.Hub) *grounditem.Hub {
	if g, ok := groundHubs.Load(hub); ok {
		return g.(*grounditem.Hub)
	}
	if w := gameworld.Of(hub); w != nil {
		return w.Ground
	}
	return nil
}

// aoiOfWorld is the area-of-interest runtime serving hub: an instance's own,
// else the installed one when it serves this hub; nil for none.
func aoiOfWorld(hub *world.Hub) *monsterAOI {
	if hub == nil {
		return nil
	}
	if w := instanceOf(hub); w != nil {
		if rt := runtimeOfWorld(w); rt != nil {
			return rt.aoi
		}
		return nil
	}
	if v := monsterAOIRuntime.Load(); v != nil && v.world == hub {
		return v
	}
	return nil
}

// groundWireMu guards the creation of a session's ground wire lock.
var groundWireMu sync.Mutex

// groundWireKey is the session value the ground wire lock is kept under.
const groundWireKey = "session.groundWire"

// A move can leave a cell just as an item expires. By the time the
// move is delivered the hub may already be empty, and the expiry broadcast
// may already use the new watcher set. Remember what this client was shown
// so a leave does not depend on the item still being on the ground.
type groundWire struct {
	sync.Mutex
	world   *world.Hub
	visible map[int64]combat.Cell
	// left is when items went out of a sampled session's view, in Unix
	// milliseconds, for ground_view_sample_total only (round 1269); nil for
	// the others. No pointers in it: the garbage collector skips it.
	left map[int64]int64
}

const (
	groundBackWithin = 10 * time.Second
	groundLeftMax    = 1024
)

// groundSampleEvery: one session in this many keeps a groundWire.left. A
// variable for the tests.
var groundSampleEvery uint64 = 16

// countLeft notes an item that went out of the view of session id; countIn
// counts one that came into it. The caller holds the wire lock.
func (w *groundWire) countLeft(session uint64, item int64, now time.Time) {
	metrics.GroundViewOut.Inc()
	if session%groundSampleEvery != 0 {
		return
	}
	if w.left == nil {
		w.left = map[int64]int64{}
	}
	if len(w.left) >= groundLeftMax {
		old := now.Add(-groundBackWithin).UnixMilli()
		maps.DeleteFunc(w.left, func(_, at int64) bool { return at <= old })
		if len(w.left) >= groundLeftMax {
			clear(w.left)
		}
	}
	w.left[item] = now.UnixMilli()
}

func (w *groundWire) countIn(session uint64, item int64, now time.Time) {
	metrics.GroundViewIn.Inc()
	if session%groundSampleEvery != 0 {
		return
	}
	at, was := w.left[item]
	delete(w.left, item)
	metrics.GroundViewSample(was && now.UnixMilli()-at < groundBackWithin.Milliseconds())
}

// Ground IDs are local to a world. Reject messages from a previous
// layer and begin a fresh set even if a spawn beats the arrival list.
// The caller holds the wire lock.
func (w *groundWire) forWorld(sess *gateway.Session, hub *world.Hub) bool {
	if current := sessionHub(sess); current != nil && current != hub {
		return false
	}
	if w.world != hub {
		clear(w.visible)
		clear(w.left)
		w.world = hub
	}
	return true
}

// groundWireLock is sess's ground wire lock, made on first use. It is held
// while a ground-item list is built and sent, while a view move's items are
// checked and sent (deliverGroundMoves), and around each send of an item's
// news, so that for one session a message about an item never overtakes an
// older truth: a removal broadcast after the hub's Remove cannot arrive
// before a list or an enter that was built while the item still lay there.
// It is its own lock, not the monsters' wire lock: a kill drops its items
// from inside paths that may hold that one.
func groundWireLock(sess *gateway.Session) *groundWire {
	if v, ok := sess.Get(groundWireKey); ok {
		if l, ok := v.(*groundWire); ok {
			return l
		}
	}
	groundWireMu.Lock()
	defer groundWireMu.Unlock()
	if v, ok := sess.Get(groundWireKey); ok {
		if l, ok := v.(*groundWire); ok {
			return l
		}
	}
	l := &groundWire{visible: make(map[int64]combat.Cell)}
	sess.Set(groundWireKey, l)
	return l
}

// groundWatchers is the players told the news of a ground item at (x, z) of
// zone: those whose window holds its cell, as monsterWatchers finds them (a
// player's reconciled view, or where it stands when it has no view yet). The
// whole zone when no area-of-interest runtime serves hub; then v is nil.
func groundWatchers(hub *world.Hub, zone string, x, z float64) (to []world.Entity, v *monsterAOI, cell combat.Cell) {
	cell = combat.CellOf(zone, x, z)
	if hub == nil {
		return nil, nil, cell
	}
	v = aoiOfWorld(hub)
	if v == nil {
		return hub.EntitiesInZone(zone), nil, cell
	}
	// One view generation across the lookup, as monsterWatchers pins it. No
	// sends under the lock.
	v.mu.RLock()
	defer v.mu.RUnlock()
	views := v.watchers[cell]
	ids := make([]uint64, len(views))
	for i, view := range views {
		ids[i] = view.sess.ID()
	}
	candidates := hub.ZoneCandidates(zone, ids, v.through)
	to = candidates[:0]
	for _, e := range candidates {
		if e.Session == nil {
			continue
		}
		centre := world.CellOf(e.Zone, e.Pos)
		if view := v.views[e.Session.ID()]; view != nil {
			centre = view.cell
		}
		if centre.Near(cell, AOIRadius) {
			to = append(to, e)
		}
	}
	return to, v, cell
}

// sendGroundNews sends p, a message about a ground item in cell, to sess
// under its ground wire lock. Only spawns and removals need id.
func sendGroundNews(hub *world.Hub, v *monsterAOI, cell combat.Cell, sess *gateway.Session, p *proto.Packet, id int64) {
	sendGroundBatch(hub, v, sess, []groundMsg{{cell, p, id}})
}

// groundMsg is one message about the ground item id lying in cell.
type groundMsg struct {
	cell combat.Cell
	p    *proto.Packet
	id   int64
}

// sendGroundBatch sends sess what msgs tell it, in their order and as one
// batch, under its ground wire lock. A spawn is checked again under that
// lock, so a delayed spawn cannot undo a removal.
func sendGroundBatch(hub *world.Hub, v *monsterAOI, sess *gateway.Session, msgs []groundMsg) {
	if sess == nil {
		return
	}
	wire := groundWireLock(sess)
	wire.Lock()
	defer wire.Unlock()
	if !wire.forWorld(sess, hub) {
		return
	}
	out := make([]*proto.Packet, 0, len(msgs))
	for _, m := range msgs {
		switch m.p.Opcode {
		case OpGroundItemSpawned:
			if v != nil {
				if vc, ok := v.viewCell(sess.ID()); ok && !vc.Near(m.cell, AOIRadius) {
					continue
				}
			}
			if ground := groundOfWorld(hub); ground != nil {
				if _, ok := ground.Get(m.id); !ok {
					continue
				}
			}
			if _, shown := wire.visible[m.id]; shown {
				continue
			}
			wire.visible[m.id] = m.cell
			metrics.GroundDropped.Inc()
		case OpGroundItemRemoved:
			if _, shown := wire.visible[m.id]; !shown {
				metrics.GroundUnseen.Inc()
			} else if r, err := DecodeGroundItemRemoved(m.p.Data); err == nil && r.Reason == GroundItemRemovedExpired {
				metrics.GroundExpired.Inc()
			} else {
				metrics.GroundPicked.Inc()
			}
			delete(wire.visible, m.id)
		case OpGroundItemOwnerReleased:
			metrics.GroundReleased.Inc()
		}
		out = append(out, m.p)
	}
	if len(out) > 0 {
		_ = sess.SendBatch(out...)
	}
}

// groundStep gathers what one step of the server -- a kill's stacks, a pass
// of the sweep -- tells each player about items on the ground, and sends each
// of them all of it at once (round 1262, OURS). Nothing waits for it: a
// session's news leaves when the step is done. Before, every stack of a kill
// was a write to every player near, and a lookup of who they are.
type groundStep struct {
	hub   *world.Hub
	near  map[combat.Cell]groundNear
	order []*gateway.Session
	msgs  map[*gateway.Session][]groundMsg
	v     *monsterAOI
}

type groundNear struct {
	to   []world.Entity
	cell combat.Cell
}

func newGroundStep(hub *world.Hub) *groundStep {
	return &groundStep{hub: hub, near: map[combat.Cell]groundNear{}, msgs: map[*gateway.Session][]groundMsg{}}
}

// watchers is groundWatchers, asked once a block.
func (g *groundStep) watchers(zone string, x, z float64) groundNear {
	c := combat.CellOf(zone, x, z)
	n, ok := g.near[c]
	if !ok {
		n.to, g.v, n.cell = groundWatchers(g.hub, zone, x, z)
		g.near[c] = n
	}
	return n
}

func (g *groundStep) add(sess *gateway.Session, m groundMsg) {
	if sess == nil {
		return
	}
	if g.msgs[sess] == nil {
		g.order = append(g.order, sess)
	}
	g.msgs[sess] = append(g.msgs[sess], m)
}

// spawn tells of an item that appeared, to each with the owner it may be
// shown.
func (g *groundStep) spawn(zone string, s GroundItemSnapshot) {
	pkt := &proto.Packet{Opcode: OpGroundItemSpawned, Data: s.EncodeSpawned()}
	n := g.watchers(zone, float64(s.X), float64(s.Z))
	for _, e := range n.to {
		p := pkt
		if masked := s.forViewer(e.CharacterID); masked.OwnerID != s.OwnerID {
			p = &proto.Packet{Opcode: OpGroundItemSpawned, Data: masked.EncodeSpawned()}
		}
		g.add(e.Session, groundMsg{n.cell, p, s.ID})
	}
}

// tell sends p about an item to whoever has it in view.
func (g *groundStep) tell(it grounditem.Item, p *proto.Packet) {
	n := g.watchers(it.Zone, float64(it.X), float64(it.Z))
	for _, e := range n.to {
		g.add(e.Session, groundMsg{n.cell, p, it.ID})
	}
}

func (g *groundStep) send() {
	for _, sess := range g.order {
		sendGroundBatch(g.hub, g.v, sess, g.msgs[sess])
	}
	g.order, g.msgs = nil, map[*gateway.Session][]groundMsg{}
}

// groundItemsNear is what lies in the window centred on cell, in id order.
func groundItemsNear(ground *grounditem.Hub, cell combat.Cell) []grounditem.Item {
	cells := make([]combat.Cell, 0, aoiWindow*aoiWindow)
	for x := cell.X - AOIRadius; x <= cell.X+AOIRadius; x++ {
		for z := cell.Z - AOIRadius; z <= cell.Z+AOIRadius; z++ {
			cells = append(cells, combat.Cell{Zone: cell.Zone, X: x, Z: z})
		}
	}
	return ground.InCells(cells...)
}

// sendGroundItemList answers sess's OpGroundItemList: the items of its
// window under the area of interest (the view's, or where it stands when it
// has no view yet), else its zone's; capped to one frame either way
// (groundItemListFor). Built and sent under the ground wire lock.
func sendGroundItemList(sess *gateway.Session, hub *world.Hub, ground *grounditem.Hub, entity world.Entity) error {
	wire := groundWireLock(sess)
	wire.Lock()
	defer wire.Unlock()
	if !wire.forWorld(sess, hub) {
		return nil
	}
	var items []grounditem.Item
	if v := aoiOfWorld(hub); v != nil {
		cell, ok := v.viewCell(sess.ID())
		if !ok || cell.Zone != entity.Zone {
			cell = world.CellOf(entity.Zone, entity.Pos)
		}
		items = groundItemsNear(ground, cell)
	} else {
		items = ground.InZone(entity.Zone)
	}
	res := groundItemListFor(items, entity, time.Now())
	clear(wire.visible)
	for _, it := range res.Items {
		wire.visible[it.ID] = combat.CellOf(entity.Zone, float64(it.X), float64(it.Z))
	}
	return sess.Send(&proto.Packet{Opcode: OpGroundItemListResult, Data: res.Encode()})
}

// groundViewMove is one view's move within a zone: the cells its window gained
// (reconcile). The wire keeps the items of cells it lost.
type groundViewMove struct {
	sess   *gateway.Session
	viewer int64
	gained []combat.Cell
}

// groundBatchMax is the most frames of one view move queued as one batch.
const groundBatchMax = 64

// deliverGroundMoves sends each moved view the ground items of the cells its
// window gained and the removal of those in the cells it lost, each only if
// it is still true at the send: an item is sent only while it still lies
// there and the view still holds its cell. Remove previously shown items
// that left view or disappeared. A cell several views gained is read once.
func (v *monsterAOI) deliverGroundMoves(moves []groundViewMove) {
	if len(moves) == 0 {
		return
	}
	ground := groundOfWorld(v.world)
	if ground == nil {
		return
	}
	byCell := map[combat.Cell][]grounditem.Item{}
	for _, mv := range moves {
		for _, c := range mv.gained {
			if _, read := byCell[c]; !read {
				byCell[c] = ground.InCells(c)
			}
		}
	}
	for _, mv := range moves {
		v.deliverGroundMove(ground, mv, byCell)
	}
}

func (v *monsterAOI) deliverGroundMove(ground *grounditem.Hub, mv groundViewMove, byCell map[combat.Cell][]grounditem.Item) {
	wire := groundWireLock(mv.sess)
	wire.Lock()
	defer wire.Unlock()
	centre, ok := v.viewCell(mv.sess.ID())
	if !ok || !wire.forWorld(mv.sess, v.world) {
		return // it left the world: nothing is owed
	}
	now := time.Now()
	var frames []*proto.Packet
	flush := func(force bool) bool {
		if len(frames) == 0 || (!force && len(frames) < groundBatchMax) {
			return true
		}
		err := mv.sess.SendBatch(frames...)
		frames = frames[:0]
		return err == nil
	}
	for id, c := range wire.visible {
		if centre.Near(c, AOIRadius) {
			// A rapid return may have restored the cell while the item
			// was removed out of sight. Retain only stacks still there.
			if _, there := ground.Get(id); there {
				continue
			}
		}
		frames = append(frames, &proto.Packet{Opcode: OpGroundItemRemoved,
			Data: (&GroundItemRemoved{ID: id, Reason: GroundItemRemovedLeft}).Encode()})
		delete(wire.visible, id)
		wire.countLeft(mv.sess.ID(), id, now)
		if !flush(false) {
			return
		}
	}
	for _, c := range mv.gained {
		if !centre.Near(c, AOIRadius) {
			continue // out of the window again
		}
		for _, seen := range byCell[c] {
			if _, shown := wire.visible[seen.ID]; shown {
				continue
			}
			it, there := ground.Get(seen.ID)
			if !there {
				continue // picked or expired since
			}
			snap := snapshotOf(it, now).forViewer(mv.viewer)
			snap.Lying = true
			wire.visible[it.ID] = c
			wire.countIn(mv.sess.ID(), it.ID, now)
			frames = append(frames, &proto.Packet{Opcode: OpGroundItemSpawned, Data: snap.EncodeSpawned()})
			if !flush(false) {
				return
			}
		}
	}
	flush(true)
}
