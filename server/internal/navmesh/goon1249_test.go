package navmesh

import (
	"math"
	"math/rand"
	"os"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Round 1249: a walk taken in stages, each from where the last one ended at
// the footing it ended on, ends where the walk in one go does. On the user's
// own data (NAVMESH_DIR=<export dir>), over towns and fields.
func TestAWalkInStagesEndsAtTheSameHeight(t *testing.T) {
	dir := os.Getenv("NAVMESH_DIR")
	if dir == "" {
		t.Skip("NAVMESH_DIR unset: no data")
	}
	w, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const ox, oy = 97, 168
	rng := rand.New(rand.NewSource(1249))
	walks, apart, blocked, objects := 0, 0, 0, 0
	for _, at := range [][2]int{{97, 168}, {98, 168}, {97, 167}, {96, 168}, {97, 165}, {99, 171}, {107, 131}, {113, 103}, {114, 103}, {113, 102}, {90, 143}, {103, 128}} {
		g := w.Graph(worldmap.RegionID(at[0], at[1]))
		if g == nil {
			continue
		}
		for i := 0; i < 4000; i++ {
			lx, lz := rng.Float64()*RegionSpan, rng.Float64()*RegionSpan
			y := g.LandingHeightAt(lx, lz)
			if math.IsNaN(y) {
				continue
			}
			if g.SurfaceAt(lx, lz, y).Object != OnTerrain {
				objects++
			}
			x, z := worldmap.ToWorld(at[0], at[1], lx, lz, ox, oy)
			a, d := rng.Float64()*2*math.Pi, 20+rng.Float64()*400
			tx, tz := x+math.Cos(a)*d, z+math.Sin(a)*d
			whole := w.Walk(ox, oy, x, y, z, tx, tz)
			if whole.Blocked {
				blocked++
				continue
			}
			sx, sy, sz, foot := x, y, z, Foot{}
			stages, ok := 2+rng.Intn(5), true
			for s := 1; s <= stages; s++ {
				f := float64(s) / float64(stages)
				r := w.WalkFrom(ox, oy, foot, true, sx, sy, sz, x+(tx-x)*f, z+(tz-z)*f)
				if r.Blocked {
					ok = false
					break
				}
				sx, sy, sz, foot = x+(tx-x)*f, r.Y, z+(tz-z)*f, r.Foot
			}
			walks++
			if !ok || math.Abs(sy-whole.Y) > 0.01 {
				apart++
				if apart <= 8 {
					t.Logf("region %v from (%.1f, %.1f, %.1f) to (%.1f, %.1f): %v at %.3f, in one go %.3f", at, lx, y, lz, tx-x, tz-z, ok, sy, whole.Y)
				}
			}
		}
	}
	t.Logf("%d walks (%d more met a wall), %d began on an object, %d ended apart", walks, blocked, objects, apart)
	if apart > 0 {
		t.Fail()
	}
}
