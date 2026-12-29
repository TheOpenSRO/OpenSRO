package main

import (
	"bufio"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
)

// runSteps walks every line of a -replay file with the record walk
// (navmesh.World.Step), step units at a time (0: in one piece), and lists
// where it ends elsewhere.
func runSteps(w *navmesh.World, path string, step float64, careful bool, show int) {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	total, same, worst := 0, 0, 0.0
	kinds, lines := map[string]int{}, map[string][]string{}
	in := bufio.NewScanner(f)
	for in.Scan() {
		var rid, on, eon, er, steps int
		var flags uint32
		var x, y, z, tx, tz, ex, ey, ez float64
		if _, err := fmt.Sscanf(in.Text(), "%x %f %f %f %d %f %f | %x %f %f %f %d %x %d",
			&rid, &x, &y, &z, &on, &tx, &tz, &flags, &ex, &ey, &ez, &eon, &er, &steps); err != nil {
			continue
		}
		total++
		var why []string
		p, ok := w.Record(rid, x, y, z)
		if !ok || int(p.Object)+1 != on || math.Abs(p.Y-y) > 0.07 {
			why = append(why, "start")
		}
		blocked, refused, k := false, false, 0
		dx, dz := 0.0, 0.0
		for k <= 4000 {
			dx = float64(int(p.Region)&0xFF-rid&0xFF) * navmesh.RegionSpan
			dz = float64(int(p.Region)>>8-rid>>8) * navmesh.RegionSpan
			mx, mz := tx-(p.X+dx), tz-(p.Z+dz)
			d := math.Hypot(mx, mz)
			if d < 1e-4 {
				break
			}
			if step > 0 && d > step {
				mx, mz = mx*step/d, mz*step/d
			}
			q := p
			p, blocked, refused = w.Step(careful, p, p.X+mx, p.Z+mz)
			if show < 0 {
				fmt.Printf("  %04x (%.5f %.5f %.5f) o%d c%d -> (%.5f %.5f) = %v %v %04x (%.5f %.5f %.5f) o%d c%d\n", q.Region, q.X, q.Y, q.Z, q.Object+1, q.Cell, q.X+mx, q.Z+mz, blocked, refused, p.Region, p.X, p.Y, p.Z, p.Object+1, p.Cell)
			}
			k++
			if blocked || refused || step == 0 && k > 8 {
				break
			}
		}
		dx = float64(int(p.Region)&0xFF-rid&0xFF) * navmesh.RegionSpan
		dz = float64(int(p.Region)>>8-rid>>8) * navmesh.RegionSpan
		d := math.Hypot(p.X+dx-ex, p.Z+dz-ez)
		if wr := flags&0x10000000 != 0; wr != refused {
			why = append(why, fmt.Sprintf("refused-%v-%v", wr, refused))
		} else if wb := flags&1 != 0; wb != blocked && !wr {
			why = append(why, fmt.Sprintf("blocked-%v-%v", wb, blocked))
		}
		if d > 0.02 {
			why = append(why, "place")
		} else if math.Abs(p.Y-ey) > 0.05 {
			why = append(why, "height")
		}
		if int(p.Object)+1 != eon || int(p.Region) != er {
			why = append(why, "footing")
		}
		if len(why) == 0 {
			same++
			worst = max(worst, d)
			continue
		}
		s := strings.Join(why, "+")
		kinds[s]++
		if len(lines[s]) < show {
			lines[s] = append(lines[s], fmt.Sprintf("%s || ours %v %v %.4f %.4f %.4f on %d of %04x", in.Text(), blocked, refused, p.X+dx, p.Y, p.Z+dz, p.Object+1, p.Region))
		}
	}
	fmt.Printf("%d walks, %d the same (%.3f%%), farthest of those %.5f\n", total, same, 100*float64(same)/float64(max(total, 1)), worst)
	names := make([]string, 0, len(kinds))
	for k := range kinds {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool { return kinds[names[i]] > kinds[names[j]] })
	for _, k := range names {
		fmt.Printf("%6d %s\n", kinds[k], k)
		for _, l := range lines[k] {
			fmt.Println("        ", l)
		}
	}
}
