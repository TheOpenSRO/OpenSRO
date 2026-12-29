package session

import (
	"math"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What stops a walker (READ s:0x4aac00, by the first parameter of the event zone
// a structure stands at): hearts, guard towers, defensive positions and
// headquarters always do, whoever walks in (type 1); a barricade while one is
// built (type 2); a gate while it is shut (type 3).
//
// Nothing about it looks at a guild or at the war, and neither its start nor its
// end works a gate: the holder opens it at its pulley.

// gateHalfWidth is half the line a closed gate shuts, along the object's own X.
// The gates' models are 46 to 77 wide on each side (MEASURED) and stand between
// walls, which the rest of the line falls into.
const gateHalfWidth = 80.0

// gateHeight is how far above its foot a gate stops anybody: the roof of the
// gatehouse and the top of the wall, 120 and more up, are walked freely
// (MEASURED: the doors are 98 to 120 high).
const gateHeight = 100.0

// gateLine is a gate's line in its bucket's frame, placed as a map object is
// (navmesh.Place).
func gateLine(bucket string, p gameworld.ZonePlace) [4]float64 {
	return lineAcross(bucket, p, gateHalfWidth)
}

// lineAcross is the line of an object half wide to each side.
func lineAcross(bucket string, p gameworld.ZonePlace, half float64) [4]float64 {
	dx, dz := half*math.Cos(p.Yaw), half*math.Sin(p.Yaw)
	ax, az := worldOfRegionLocal(bucket, p.Region, p.X-dx, p.Z-dz)
	bx, bz := worldOfRegionLocal(bucket, p.Region, p.X+dx, p.Z+dz)
	return [4]float64{ax, az, bx, bz}
}

// doorStop is where e's move from (x0, z0) to (x1, z1) in hub ends at a closed
// door: a layer's own (gameworld.DoorStop) or a fortress's gate.
func doorStop(hub *world.Hub, e world.Entity, x0, z0, x1, z1 float64) (x, z float64, blocked bool) {
	x, z = x1, z1
	near := false
	if gw := instanceOf(hub); gw != nil {
		x, z, blocked = gw.DoorStop(e.Zone, x0, z0, x1, z1)
		near = gw.WalkedDoorNear(e.Zone, x0, z0, x, z, gateReach)
	} else {
		f := fortressStanding.Load()
		if f == nil || hub == nil || f.hub != hub {
			return x1, z1, false
		}
		x, z, blocked = f.gateStop(e, x0, z0, x1, z1)
		near = f.walkedNear(e.Zone, x0, z0, x, z)
	}
	if !near {
		return x, z, blocked
	}
	from, kind := e.Pos, MoverMonster
	from.X, from.Z = x0, z0
	if e.CharacterID != 0 {
		kind = MoverPlayer
	}
	w, ok := navWalkGated(shutIn(hub), kind, e.Zone, from, x, z)
	if ok && w.Checked && w.Blocked && math.Hypot(w.X-x, w.Z-z) > claimReachSlack {
		return w.X, w.Z, true
	}
	return x, z, blocked
}

// gateReach is how far from its place a structure's or a door's cells reach at
// most (MEASURED: the longest are 198), and a leg's own rounding.
const gateReach = 260.0

// shutIn is what the walk asks in hub: which event zones let nobody in.
func shutIn(hub *world.Hub) navmesh.Shut {
	if gw := instanceOf(hub); gw != nil {
		return gw.EventShut
	}
	if f := fortressStanding.Load(); f != nil && hub != nil && f.hub == hub {
		return f.eventShut
	}
	return nil
}

// eventShut reports whether a structure at the event zone of that name keeps
// everybody out (READ s:0x4aac00, above); whoever is in it may go.
func (f *fortressField) eventShut(name string, in bool) bool {
	if !in {
		return false
	}
	for _, s := range f.byEvent[name] {
		if f.stops(s) {
			return true
		}
	}
	return false
}

func (f *fortressField) stops(s *fortressStruct) bool {
	if s.Kind == siege.Gate || s.Kind == siege.Barricade {
		return f.shut(s)
	}
	return s.foot != nil // whole or broken, in war and peace
}

// walkedNear reports a structure that stops a walk at its own cells by the way from (x0, z0) to (x1, z1).
func (f *fortressField) walkedNear(zone string, x0, z0, x1, z1 float64) bool {
	if !navWorld.Load().KnowsZones() {
		return false
	}
	for _, s := range f.structs {
		if s.zone == zone && s.pos.X > min(x0, x1)-gateReach && s.pos.X < max(x0, x1)+gateReach &&
			s.pos.Z > min(z0, z1)-gateReach && s.pos.Z < max(z0, z1)+gateReach && f.stops(s) {
			return true
		}
	}
	return false
}

func (f *fortressField) gateStop(e world.Entity, x0, z0, x1, z1 float64) (x, z float64, blocked bool) {
	x, z = x1, z1
	if navWorld.Load().KnowsZones() {
		return x, z, false // the walk itself stops there (eventShut)
	}
	for _, s := range f.structs {
		if s.zone != e.Zone || math.Abs(e.Pos.Y-s.pos.Y) > gateHeight {
			continue
		}
		var sides [][4]float64
		switch s.Kind {
		case siege.Gate, siege.Barricade:
			if !f.shut(s) {
				continue
			}
			sides = [][4]float64{s.line}
		default: // whole or broken, in war and peace; who is on it walks off
			if s.foot == nil || s.foot.Inside(x0, z0) {
				continue
			}
			for i, c := range s.foot {
				d := s.foot[(i+1)%4]
				sides = append(sides, [4]float64{c[0], c[1], d[0], d[1]})
			}
		}
		for _, side := range sides {
			if sx, sz, crosses := gameworld.LineStop(side, x0, z0, x, z); crosses {
				x, z, blocked = sx, sz, true
			}
		}
	}
	return x, z, blocked
}

// shut reports a gate that is closed, or a barricade that stands.
func (f *fortressField) shut(s *fortressStruct) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return s.State == 0 && !s.gone
}

// gateBetween reports a gate line between a and b, which keeps their blows
// from each other: a target with the way to it blocked is refused with 0x3010
// (READ s:0x528d70, s:0x58e52b). READ (s:0x98d880, s:0x9b51a4): edge flag 0x80
// blocks it when both stand on the ground, unless the mesh's header has bit 3;
// the gates' models have that flag, the barricades' the bit too and the others'
// neither (MEASURED). The test reads the static mesh flag, not the gate's
// state (READ s:0x4cf860: opening or breaking one touches no mesh), so a gate
// stops blows shut, open and broken.
func gateBetween(zone string, a, b world.Position, except uint32) bool {
	f := fortressStanding.Load()
	if f == nil || zone == "" {
		return false
	}
	for _, s := range f.structs {
		if s.Kind != siege.Gate || s.zone != zone || except != 0 && s.uid == except ||
			math.Abs(a.Y-s.pos.Y) > gateHeight || math.Abs(b.Y-s.pos.Y) > gateHeight {
			continue
		}
		if _, _, crosses := gameworld.LineStop(s.line, a.X, a.Z, b.X, b.Z); crosses {
			return true
		}
	}
	return false
}

// structHalves is the ground a structure's model covers, from its foot along
// its own axes: x0, z0, x1, z1 (MEASURED). A barricade's width is its line's.
var structHalves = map[siege.StructKind][4]float64{
	siege.Heart:        {-71.5, -70.3, 62.7, 44.8},
	siege.GuardTower:   {-66.6, -67.2, 66.9, 67.2},
	siege.Gate:         {-46.5, -8.3, 46.5, 8.3},
	siege.Position:     {-53.8, -53.6, 53.8, 53.4},
	siege.Headquarters: {-111, -102.3, 96.8, 97.4},
}

// footprintOf is the ground the structure of code covers at p; nil for a flag.
func footprintOf(bucket string, p gameworld.ZonePlace, kind siege.StructKind, code string) *combat.Footprint {
	h, ok := structHalves[kind]
	switch {
	case kind == siege.Barricade:
		w := math.Max(barricadeHalfWidths[structLevel(code)], 50)
		h, ok = [4]float64{-w, -9.4, w, 9.4}, true
	case kind == siege.Heart && strings.Contains(code, "_HT_"):
		h = [4]float64{-39.1, -34.3, 38.8, 34}
	case kind == siege.Heart && strings.Contains(code, "_BJ_"):
		h = [4]float64{-50, -49, 52.2, 52}
	case kind == siege.Position && strings.Contains(code, "_SMALL_"):
		h = [4]float64{-32, -32, 32, 32}
	}
	if !ok {
		return nil
	}
	sin, cos := math.Sincos(p.Yaw)
	out := &combat.Footprint{}
	for i, c := range [4][2]float64{{h[0], h[1]}, {h[2], h[1]}, {h[2], h[3]}, {h[0], h[3]}} {
		out[i][0], out[i][1] = worldOfRegionLocal(bucket, p.Region, p.X+c[0]*cos-c[1]*sin, p.Z+c[0]*sin+c[1]*cos)
	}
	return out
}

// fortressGateBetween is gateBetween for owner, or its COS at pos when known,
// and a monster or a structure, which its own line does not hide.
func fortressGateBetween(owner int64, pos world.Position, known bool, mob combat.Monster) bool {
	f := fortressStanding.Load()
	if f == nil {
		return false
	}
	if !known {
		e, ok := f.hub.EntityByCharacterID(owner)
		if !ok || e.Zone != mob.Zone {
			return false
		}
		pos = e.Pos
	}
	var except uint32
	if mob.Structure {
		except = uint32(mob.ID)
	}
	return gateBetween(mob.Zone, pos, world.Position{X: mob.X, Y: mob.Y, Z: mob.Z}, except)
}
