package worldmap

import (
	"math"
	"testing"
)

// Round 927: LocalOf is ToWorld's inverse in every frame a place is held in
// (a zone's own, the -single-frame bucket's, a stored row's frame), on and
// next to a region's edges and far from the frame; a dungeon's point is its
// own space; a zone with no frame has none.
func TestLocalOfRoundTrip927(t *testing.T) {
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	for _, c := range []struct {
		zone, frame string
		ox, oy      int // the frame the world point is made in
		rx, ry      int
		x, z        float64
	}{
		{"jangan", "", 97, 168, 97, 168, 960, 960},
		{"jangan", "", 97, 168, 97, 168, 0, 0},
		{"jangan", "", 97, 168, 97, 168, 1919.75, 0.25},
		{"jangan", "", 97, 168, 97, 169, 0.25, 1919.75},
		{"jangan", "", 97, 168, 96, 167, 1919.999, 1919.999},
		{"jangan", "", 97, 168, 98, 168, 0.001, 0.001},
		{WorldBucket, "", WorldOrigin[0], WorldOrigin[1], 88, 250, 1919.5, 0.5},
		{"donwhang", "97/168", 97, 168, 101, 190, 4.5, 1915.5},
		{"12/34", "", 12, 34, 12, 35, 1000, 1},
	} {
		wx, wz := ToWorld(c.rx, c.ry, c.x, c.z, c.ox, c.oy)
		l, ok := LocalOf(c.zone, c.frame, wx, 7.5, wz)
		if !ok || l.Region != RegionID(c.rx, c.ry) || !near(l.X, c.x) || !near(l.Z, c.z) || l.Y == nil || *l.Y != 7.5 {
			t.Errorf("%+v: %+v %v", c, l, ok)
		}
		if l.X < 0 || l.X >= RegionSpan || l.Z < 0 || l.Z >= RegionSpan {
			t.Errorf("%+v: local out of [0, %g): %+v", c, RegionSpan, l)
		}
	}

	// A point a rounding error short of an edge far from the frame reads
	// as the edge, never below 0.
	wx, wz := ToWorld(97, 250, 0, 0, 97, 168)
	for _, d := range []float64{-1e-11, 0, 1e-11} {
		l, ok := LocalOf("jangan", "", wx+d, 0, wz-d)
		if !ok || l.X < 0 || l.Z < 0 || l.X >= RegionSpan || l.Z >= RegionSpan {
			t.Errorf("edge %g: %+v", d, l)
		}
	}

	// A dungeon: its region id (bit 15) and its own space, (x, y, -z).
	if l, ok := LocalOf(DungeonZone(0x8001), "", 12, 3, -40); !ok || l.Region != 0x8001 || l.X != 12 || *l.Y != 3 || l.Z != 40 {
		t.Errorf("dungeon: %+v %v", l, ok)
	}
	// No frame, no dungeon: nothing.
	if l, ok := LocalOf("instance-without-frame", "", 1, 2, 3); ok {
		t.Errorf("no frame: %+v", l)
	}
	if rx, ry, ok := BucketFrame(WorldBucket); !ok || rx != WorldOrigin[0] || ry != WorldOrigin[1] {
		t.Errorf("BucketFrame(world) %d %d %v", rx, ry, ok)
	}
}
