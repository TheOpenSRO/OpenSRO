package session

import (
	"math"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What a walk sets off besides a stop (round 1288). READ s:0x9b4cd0,
// s:0x9b5380: a mover that comes into the cells of an event zone or goes out of
// them, over their edges, raises the zone with the way it went, as far as the
// zone's own marks allow that way (navmesh.Shut). The walk-in teleports
// (walkin.go) and an instance's watched doorways (doorzones.go) hear it here.

// zoneCrossing is one event zone, in lower case, a walk came into or left.
type zoneCrossing struct {
	zone string
	in   bool
}

// zonesCrossed is what the walk from from to to in bucket sets off, each zone
// once each way, in the order it was met.
func zonesCrossed(bucket string, from, to world.Position) (out []zoneCrossing) {
	navWalkGated(func(zone string, in bool) bool {
		c := zoneCrossing{zone, in}
		for _, o := range out {
			if o == c {
				return false
			}
		}
		out = append(out, c)
		return false
	}, MoverPlayer, bucket, from, to.X, to.Z)
	return out
}

// zoneWalked reports an event zone the meshes carry, so that the walk raises it.
func zoneWalked(name string) bool { return navWorld.Load().HasZone(strings.ToLower(name)) }

// zoneNear reports whether the walk from a to b comes within reach of c, higher
// or lower.
func zoneNear(a, b, c world.Position, reach float64) bool {
	return math.Min(math.Abs(a.Y-c.Y), math.Abs(b.Y-c.Y)) <= reach && pathNear(a, b, c) <= reach
}
