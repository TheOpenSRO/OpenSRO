package session

import (
	"math"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A fortress's shut gates stop everybody while the war is on, its holder's side
// too, which opens them at their pulleys (round 1066, INFERRED: nothing about a
// gate looks at a guild); an open or a broken one stops nobody. OURS: outside a
// war none does, the ground behind them is open country then.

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
	if gw := instanceOf(hub); gw != nil {
		return gw.DoorStop(e.Zone, x0, z0, x1, z1)
	}
	f := fortressStanding.Load()
	if f == nil || hub == nil || f.hub != hub {
		return x1, z1, false
	}
	return f.gateStop(e, x0, z0, x1, z1)
}

func (f *fortressField) gateStop(e world.Entity, x0, z0, x1, z1 float64) (x, z float64, blocked bool) {
	return f.shutBetween(e.Zone, world.Position{X: x0, Y: e.Pos.Y, Z: z0}, world.Position{X: x1, Y: e.Pos.Y, Z: z1}, 0)
}

// shutBetween is where the way from a to b first ends at a shut gate or a
// barricade other than the one named except.
func (f *fortressField) shutBetween(zone string, a, b world.Position, except uint32) (x, z float64, blocked bool) {
	x, z = b.X, b.Z
	if !f.fighting() {
		return x, z, false
	}
	for _, s := range f.structs {
		if s.Kind != siege.Gate && s.Kind != siege.Barricade || s.zone != zone || except != 0 && s.uid == except ||
			math.Abs(a.Y-s.pos.Y) > gateHeight || math.Abs(b.Y-s.pos.Y) > gateHeight {
			continue
		}
		sx, sz, crosses := gameworld.LineStop(s.line, a.X, a.Z, x, z)
		if !crosses {
			continue
		}
		f.mu.Lock()
		shut := s.State == 0 && !s.gone
		f.mu.Unlock()
		if !shut {
			continue
		}
		x, z, blocked = sx, sz, true
	}
	return x, z, blocked
}

// gateBetween reports a shut gate or barricade between a and b, which keeps
// their blows from each other (READ s:0x528d70, s:0x58e52b: a target with the
// way to it blocked is refused with 0x3010; INFERRED: a shut gate blocks it).
// Who stands higher than a gate shoots over it.
func gateBetween(zone string, a, b world.Position, except uint32) bool {
	f := fortressStanding.Load()
	if f == nil || zone == "" {
		return false
	}
	_, _, blocked := f.shutBetween(zone, a, b, except)
	return blocked
}

// fortressGateBetween is gateBetween for owner, or its COS at pos when known,
// and a monster or a structure, which its own line does not hide.
func fortressGateBetween(owner int64, pos world.Position, known bool, mob combat.Monster) bool {
	f := fortressStanding.Load()
	if f == nil || !f.fighting() {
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

// fighting reports a war at any fortress.
func (f *fortressField) fighting() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.battles) > 0
}
