package session

import (
	"context"
	"math"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1058: a fortress's closed gates stop whoever is not of its holder's
// side while the war is on; a broken one stops nobody. OURS: the original's
// gates are worked by their pulleys, which are not built, and are shut outside
// a war too; here the ground behind them is open country then.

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
	x, z = x1, z1
	f.mu.Lock()
	fighting := len(f.battles) > 0
	f.mu.Unlock()
	if !fighting {
		return x, z, false
	}
	for _, s := range f.structs {
		if s.Kind != siege.Gate && s.Kind != siege.Barricade || s.zone != e.Zone || math.Abs(e.Pos.Y-s.pos.Y) > gateHeight {
			continue
		}
		sx, sz, crosses := gameworld.LineStop(s.line, x0, z0, x, z)
		if !crosses {
			continue
		}
		f.mu.Lock()
		shut := s.State == 0 && !s.gone
		f.mu.Unlock()
		if !shut {
			continue
		}
		if s.Kind == siege.Barricade { // nobody walks through one
			x, z, blocked = sx, sz, true
			continue
		}
		if side, on := f.sideIn(context.Background(), s.fortress, e.CharacterID); on && side != siege.Defender {
			x, z, blocked = sx, sz, true
		}
	}
	return x, z, blocked
}
