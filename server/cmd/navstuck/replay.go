package main

import (
	"bufio"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// runReplay walks every line of a file of recorded walks ("region x y z
// object tx tz | flags ex ey ez object region steps", region-local, in the
// start region's frame) and reports where this walk ends elsewhere.
func runReplay(w *navmesh.World, path string, careful bool, show int) {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	type miss struct {
		kind, line string
		d          float64
	}
	var misses []miss
	total, same := 0, 0
	var spent time.Duration
	kinds := map[string]int{}
	in := bufio.NewScanner(f)
	for in.Scan() {
		if k, ok, dungeon := replayDungeon(w, in.Text()); dungeon {
			total++
			if ok {
				same++
			} else {
				kinds[k]++
				misses = append(misses, miss{kind: k, line: in.Text()})
			}
			continue
		}
		var rid, on, eon, er, steps int
		var flags uint32
		var x, y, z, tx, tz, ex, ey, ez float64
		if _, err := fmt.Sscanf(in.Text(), "%x %f %f %f %d %f %f | %x %f %f %f %d %x %d",
			&rid, &x, &y, &z, &on, &tx, &tz, &flags, &ex, &ey, &ez, &eon, &er, &steps); err != nil {
			continue
		}
		total++
		rx, ry := rid>>8, rid&255
		g := w.Graph(worldmap.RegionID(rx, ry))
		if g == nil {
			kinds["no graph"]++
			continue
		}
		x0, z0 := worldmap.ToWorld(rx, ry, x, z, rx, ry)
		x1, z1 := worldmap.ToWorld(rx, ry, tx, tz, rx, ry)
		s, _ := g.Resolve(rid, x, y, z)
		r := w.WalkFrom(rx, ry, navmesh.Foot{}, careful, x0, y, z0, x1, z1)
		began := time.Now() // the second walk: the first loads its regions
		w.WalkFrom(rx, ry, navmesh.Foot{}, careful, x0, y, z0, x1, z1)
		spent += time.Since(began)
		ox, oz := x+(r.X-x0), z-(r.Z-z0)
		d := math.Hypot(ox-ex, oz-ez)
		blocked, refused := flags&1 != 0, flags&0x10000000 != 0
		var why []string
		if int(s.Object)+1 != on {
			why = append(why, "start")
		} else if math.Abs(s.Y-y) > 0.07 {
			why = append(why, "starty")
		}
		if !r.Checked {
			why = append(why, "unchecked")
		}
		if refused {
			why = append(why, "refused")
		}
		switch {
		case d > 0.5 && math.Hypot(ox-x, oz-z) > math.Hypot(ex-x, ez-z):
			why = append(why, "further")
		case d > 0.5:
			why = append(why, "shorter")
		case blocked != r.Blocked:
			why = append(why, fmt.Sprintf("blocked-%v-%v", blocked, r.Blocked))
		}
		if d <= 0.5 && math.Abs(r.Y-ey) > 0.5 {
			why = append(why, "height")
		} else if d <= 0.5 && r.On+1 != eon {
			why = append(why, "footing")
		}
		if len(why) == 0 {
			same++
			continue
		}
		k := strings.Join(why, "+")
		kinds[k]++
		misses = append(misses, miss{k, fmt.Sprintf("%s || ours %v %.3f %.3f %.3f on %d", in.Text(), r.Blocked, ox, r.Y, oz, r.On+1), d})
	}
	fmt.Printf("%d walks, %d the same (%.3f%%), %.1f us each\n", total, same, 100*float64(same)/float64(max(total, 1)), spent.Seconds()*1e6/float64(max(total, 1)))
	names := make([]string, 0, len(kinds))
	for k := range kinds {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return kinds[names[i]] > kinds[names[j]] })
	for _, k := range names {
		fmt.Printf("%6d %s\n", kinds[k], k)
		n := 0
		for _, m := range misses {
			if m.kind == k && n < show {
				fmt.Println("        ", m.line)
				n++
			}
		}
	}
}
