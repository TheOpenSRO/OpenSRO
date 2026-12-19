package session

import (
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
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

// groundWireLock is sess's ground wire lock, made on first use. It is held
// while a ground-item list is built and sent, while a view move's items are
// checked and sent (deliverGroundMoves), and around each send of an item's
// news, so that for one session a message about an item never overtakes an
// older truth: a removal broadcast after the hub's Remove cannot arrive
// before a list or an enter that was built while the item still lay there.
// It is its own lock, not the monsters' wire lock: a kill drops its items
// from inside paths that may hold that one.
func groundWireLock(sess *gateway.Session) *sync.Mutex {
	if v, ok := sess.Get(groundWireKey); ok {
		if l, ok := v.(*sync.Mutex); ok {
			return l
		}
	}
	groundWireMu.Lock()
	defer groundWireMu.Unlock()
	if v, ok := sess.Get(groundWireKey); ok {
		if l, ok := v.(*sync.Mutex); ok {
			return l
		}
	}
	l := &sync.Mutex{}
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
// under its ground wire lock. appearing is true for a message that puts the
// item on the client's ground: it is dropped when the session's view has
// moved off the cell since the watchers were read, since the leave for that
// cell may already have been sent and nothing would take the item away
// again. Every other message is harmless about an item the client does not
// hold, and is always sent.
func sendGroundNews(v *monsterAOI, cell combat.Cell, sess *gateway.Session, p *proto.Packet, appearing bool) {
	if sess == nil {
		return
	}
	wire := groundWireLock(sess)
	wire.Lock()
	defer wire.Unlock()
	if appearing && v != nil {
		if vc, ok := v.viewCell(sess.ID()); ok && !vc.Near(cell, AOIRadius) {
			return
		}
	}
	_ = sess.Send(p)
}

// groundCellOf is the cell an item lies in.
func groundCellOf(it grounditem.Item) combat.Cell {
	return combat.CellOf(it.Zone, float64(it.X), float64(it.Z))
}

// groundItemsNear is what lies in the window centred on cell, in id order.
func groundItemsNear(ground *grounditem.Hub, cell combat.Cell) []grounditem.Item {
	return ground.Where(func(it grounditem.Item) bool {
		return cell.Near(groundCellOf(it), AOIRadius)
	})
}

// sendGroundItemList answers sess's OpGroundItemList: the items of its
// window under the area of interest (the view's, or where it stands when it
// has no view yet), else its zone's; capped to one frame either way
// (groundItemListFor). Built and sent under the ground wire lock.
func sendGroundItemList(sess *gateway.Session, hub *world.Hub, ground *grounditem.Hub, entity world.Entity) error {
	wire := groundWireLock(sess)
	wire.Lock()
	defer wire.Unlock()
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
	return sess.Send(&proto.Packet{Opcode: OpGroundItemListResult, Data: res.Encode()})
}

// groundViewMove is one view's move within a zone: the cells its window gained
// and lost (reconcile).
type groundViewMove struct {
	sess         *gateway.Session
	viewer       int64
	gained, lost []combat.Cell
}

// groundBatchMax is the most frames of one view move queued as one batch.
const groundBatchMax = 64

// deliverGroundMoves sends each moved view the ground items of the cells its
// window gained and the removal of those in the cells it lost, each only if
// it is still true at the send: an item is sent only while it still lies
// there and the view still holds its cell, a removal only while the view
// does not. One pass over the hub serves every move of the tick.
func (v *monsterAOI) deliverGroundMoves(moves []groundViewMove) {
	if len(moves) == 0 {
		return
	}
	ground := groundOfWorld(v.world)
	if ground == nil || ground.Count() == 0 {
		return
	}
	wanted := map[combat.Cell]struct{}{}
	for _, mv := range moves {
		for _, c := range mv.gained {
			wanted[c] = struct{}{}
		}
		for _, c := range mv.lost {
			wanted[c] = struct{}{}
		}
	}
	byCell := map[combat.Cell][]grounditem.Item{}
	for _, it := range ground.Where(func(it grounditem.Item) bool {
		_, ok := wanted[groundCellOf(it)]
		return ok
	}) {
		c := groundCellOf(it)
		byCell[c] = append(byCell[c], it)
	}
	if len(byCell) == 0 {
		return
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
	if !ok {
		return // it left the world: nothing is owed
	}
	var frames []*proto.Packet
	flush := func(force bool) bool {
		if len(frames) == 0 || (!force && len(frames) < groundBatchMax) {
			return true
		}
		err := mv.sess.SendBatch(frames...)
		frames = frames[:0]
		return err == nil
	}
	for _, c := range mv.lost {
		if centre.Near(c, AOIRadius) {
			continue // back in the window since
		}
		for _, it := range byCell[c] {
			frames = append(frames, &proto.Packet{Opcode: OpGroundItemRemoved,
				Data: (&GroundItemRemoved{ID: it.ID, Reason: GroundItemRemovedLeft}).Encode()})
			if !flush(false) {
				return
			}
		}
	}
	now := time.Now()
	for _, c := range mv.gained {
		if !centre.Near(c, AOIRadius) {
			continue // out of the window again
		}
		for _, seen := range byCell[c] {
			it, there := ground.Get(seen.ID)
			if !there {
				continue // picked or expired since
			}
			snap := snapshotOf(it, now).forViewer(mv.viewer)
			snap.Lying = true
			frames = append(frames, &proto.Packet{Opcode: OpGroundItemSpawned, Data: snap.EncodeSpawned()})
			if !flush(false) {
				return
			}
		}
	}
	flush(true)
}
