package session

import (
	"math"
	"strings"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/trigger"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The trigger zones a walk crosses (round 1039). READ: the conditions
// POSITION_EVENTZONE_IN and _OUT (s:0x690230, s:0x690510) take the event
// {1, 3, 1, the player, the zone, in or out}. MEASURED: such a zone is a
// trigger of the floor's navigation mesh, laid at a doorway -- the Zealots
// Hideout's rooms name POS_STRUCTURE_JUPITER_HIDE_E1 and its fellows -- so it
// is heard when a player walks in through the opened door, and the next
// room's monsters wake then. INFERRED: the walk raises it, as it raises the
// teleport zones' (zonesCrossed, s:0x4aac00's event 0x19).
//
// OURS: with a navigation export from before round 1286 a zone is a circle about
// the door's named position, tested along the path between two samples of a walk;
// and a closed door's zone is not heard, since nobody can stand in its
// doorway.

// doorZoneRadius is the circle's radius (OURS: half a doorway).
const doorZoneRadius = 60.0

// doorZoneHeight is how far off the door's floor still counts (OURS).
const doorZoneHeight = 40.0

// doorZoneState is where one player's last sample was, and the zones the
// player stands in.
type doorZoneState struct {
	bucket string
	pos    world.Position
	in     map[string]bool
}

// doorZoneStates is an instance's players' states, held by its runtime.
type doorZoneStates struct {
	sync.Mutex
	by map[int64]*doorZoneState
}

// doorZonePass tests the players who moved in hub's layer against its
// watched zones and fires the ones they came into or left. jump is the
// farthest two samples of one walk can be apart; past it only the new
// position counts.
func doorZonePass(hub *world.Hub, moved []world.Entity, jump float64) {
	w := instanceOf(hub)
	if w == nil || w.Open() || len(moved) == 0 || w.Closed() {
		return
	}
	watched, rt := w.WatchedZones(), runtimeOfWorld(w)
	if len(watched) == 0 || rt == nil {
		return
	}
	var fires []trigger.Event
	rt.doors.Lock()
	if rt.doors.by == nil {
		rt.doors.by = map[int64]*doorZoneState{}
	}
	states := rt.doors.by
	for _, e := range moved {
		if e.Session == nil || e.Life == world.LifeDead {
			continue
		}
		st := states[e.CharacterID]
		if st == nil {
			st = &doorZoneState{bucket: e.Zone, pos: e.Pos, in: map[string]bool{}}
			states[e.CharacterID] = st
		}
		from := st.pos
		if st.bucket != e.Zone || math.Hypot(e.Pos.X-from.X, e.Pos.Z-from.Z) > jump {
			from = e.Pos
		}
		st.bucket, st.pos = e.Zone, e.Pos
		for _, z := range watched {
			zone, at, ok := InstancePlace(w, z.Place.Region, z.Place.X, z.Place.Y, z.Place.Z)
			if !ok {
				continue
			}
			name := z.Name
			near := zone == e.Zone && math.Abs(e.Pos.Y-at.Y) <= doorZoneHeight
			ev := trigger.Event{Kind: trigger.EventPositionZone, User: e.CharacterID, UserLevel: e.Level, Zone: name}
			if zoneWalked(name) {
				if zone != e.Zone || !zoneNear(from, e.Pos, at, gateReach) {
					continue
				}
				for _, m := range zonesCrossed(zone, from, e.Pos) {
					if m.zone == strings.ToLower(name) && (!m.in || !z.Closed()) {
						ev.In = m.in
						fires = append(fires, ev)
					}
				}
				continue
			}
			if near && !st.in[name] && !z.Closed() && pathNear(from, e.Pos, at) <= doorZoneRadius {
				st.in[name] = true
				ev.In = true
				fires = append(fires, ev)
			}
			if st.in[name] && (!near || math.Hypot(e.Pos.X-at.X, e.Pos.Z-at.Z) > doorZoneRadius) {
				delete(st.in, name)
				ev.In = false
				fires = append(fires, ev)
			}
		}
	}
	rt.doors.Unlock()
	for _, ev := range fires {
		w.Fire(ev)
	}
}

// pathNear is how near the walk from a to b comes to c, on the ground plane.
func pathNear(a, b, c world.Position) float64 {
	dx, dz := b.X-a.X, b.Z-a.Z
	t := 0.0
	if l2 := dx*dx + dz*dz; l2 > 0 {
		t = math.Max(0, math.Min(1, ((c.X-a.X)*dx+(c.Z-a.Z)*dz)/l2))
	}
	return math.Hypot(a.X+t*dx-c.X, a.Z+t*dz-c.Z)
}
