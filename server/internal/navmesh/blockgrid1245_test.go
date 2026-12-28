package navmesh

import (
	"math"
	"math/rand"
	"testing"
)

// firstCrossingAll is the search firstBlocking replaced (round 1245): every
// segment, in order, the first of the nearest.
func firstCrossingAll(segs []V2, from, to V2) int {
	best, bestD := -1, math.Inf(1)
	for i := 0; i+1 < len(segs); i += 2 {
		if hit, ok := segmentHit(from, to, segs[i], segs[i+1]); ok {
			if d := from.Dist2(hit); d < bestD {
				best, bestD = i, d
			}
		}
	}
	return best
}

// The grid finds the segment the full search finds: short steps and long
// legs, segments shared by cells, doubled ones (a tie goes to the first),
// and points on, along and outside the region's border.
func TestBlockGridFindsWhatTheFullSearchFinds(t *testing.T) {
	rng := rand.New(rand.NewSource(1245))
	const side = TileMapSide * TileSize
	snap := func(v float64) float64 { return math.Round(v/TileSize) * TileSize }
	for round := 0; round < 40; round++ {
		g := &Graph{}
		for i := 0; i < rng.Intn(900); i++ {
			a := V2{rng.Float64()*side*1.1 - side*0.05, rng.Float64()*side*1.1 - side*0.05}
			b := a.Add(V2{(rng.Float64()*2 - 1) * 90, (rng.Float64()*2 - 1) * 90})
			switch rng.Intn(4) {
			case 0: // a tile's side
				a = V2{snap(a.X), snap(a.Y)}
				b = a.Add(V2{TileSize, 0})
			case 1:
				a = V2{snap(a.X), snap(a.Y)}
				b = a.Add(V2{0, TileSize})
			}
			g.TerrainBlocking = append(g.TerrainBlocking, a, b)
			if rng.Intn(20) == 0 {
				g.TerrainBlocking = append(g.TerrainBlocking, a, b)
			}
		}
		g.fileBlocking()
		hits := 0
		for i := 0; i < 3000; i++ {
			from := V2{rng.Float64()*side*1.2 - side*0.1, rng.Float64()*side*1.2 - side*0.1}
			reach := []float64{2, 30, 300, side}[rng.Intn(4)]
			to := from.Add(V2{(rng.Float64()*2 - 1) * reach, (rng.Float64()*2 - 1) * reach})
			if rng.Intn(5) == 0 {
				from, to = V2{snap(from.X), snap(from.Y)}, V2{snap(to.X), snap(to.Y)}
			}
			want, got := firstCrossingAll(g.TerrainBlocking, from, to), g.firstBlocking(from, to)
			if got != want {
				t.Fatalf("round %d, %v to %v: segment %d, the full search finds %d", round, from, to, got, want)
			}
			if want >= 0 {
				hits++
			}
		}
		if len(g.TerrainBlocking) > 400 && hits == 0 {
			t.Fatalf("round %d: no leg crossed anything, the test proves nothing", round)
		}
	}
	if (&Graph{}).firstBlocking(V2{}, V2{5, 5}) != -1 {
		t.Fatal("a graph with no segments has a crossing")
	}
}
