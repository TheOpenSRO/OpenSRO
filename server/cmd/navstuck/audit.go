package main

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The audit (round 1282): walks from points all over the world in several
// directions, each to its end or its wall, and asks of the end what a player
// would: does the next leg start on the footing this one ended on, and does
// the way back lead back? A walk that ends where neither holds is a place
// where someone is stopped by nothing, or stuck.

const (
	auditSide = 6    // start points a region, each way
	auditDirs = 8    // walks a point
	auditLen  = 140. // a walk's length
	auditBack = 1.0  // a way back that gets less far than this went nowhere
)

type auditFind struct {
	region         int
	kind, obj      string
	lx, lz, y      float64 // where the walk ended
	fromX, fromZ   float64
	backX, backZ   float64
	carried, again int
}

func runAudit(w *navmesh.World, dir string, list int) {
	entries, err := os.ReadDir(filepath.Join(dir, navmesh.NvmSubdir))
	if err != nil {
		log.Fatal(err)
	}
	ids := make(chan int)
	var mu sync.Mutex
	var finds []auditFind
	starts, walks, walls, regions := 0, 0, 0, 0
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range ids {
				f, s, n, b := auditRegion(w, id)
				mu.Lock()
				finds, starts, walks, walls, regions = append(finds, f...), starts+s, walks+n, walls+b, regions+1
				mu.Unlock()
			}
		}()
	}
	for _, e := range entries {
		var id int
		if _, err := fmt.Sscanf(e.Name(), "nv_%x.nvm", &id); err == nil {
			ids <- id
		}
	}
	close(ids)
	wg.Wait()
	fmt.Printf("%d regions, %d starts, %d walks, %d ended at a wall\n", regions, starts, walks, walls)
	kinds, objects := map[string]int{}, map[string]int{}
	for _, f := range finds {
		kinds[f.kind]++
		objects[f.kind+" "+f.obj]++
	}
	for k, n := range kinds {
		fmt.Printf("%-10s %d\n", k, n)
	}
	names := make([]string, 0, len(objects))
	for k := range objects {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		return objects[names[i]] > objects[names[j]] || objects[names[i]] == objects[names[j]] && names[i] < names[j]
	})
	for i, k := range names {
		if i == list {
			break
		}
		fmt.Printf("  %6d  %s", objects[k], k)
		for _, f := range finds {
			if f.kind+" "+f.obj == k {
				fmt.Printf("   e.g. %d/%d (%.2f, %.2f) -> (%.2f, %.2f, %.2f) footing %d, then %d, back to (%.2f, %.2f)",
					f.region>>8, f.region&0xff, f.fromX, f.fromZ, f.lx, f.lz, f.y, f.carried, f.again, f.backX, f.backZ)
				break
			}
		}
		fmt.Println()
	}
}

func auditRegion(w *navmesh.World, id int) (finds []auditFind, starts, walks, walls int) {
	g := w.Graph(id)
	if g == nil {
		return
	}
	rx, ry := id>>8, id&0xff
	step := navmesh.RegionSpan / auditSide
	for i := 0; i < auditSide*auditSide; i++ {
		lx, lz := (float64(i%auditSide)+0.5)*step+0.37, (float64(i/auditSide)+0.5)*step+0.59
		c := g.CellIndexAt(lx, lz)
		if c < 0 || c >= int(g.Region.WalkableCells) {
			continue
		}
		starts++
		x0, z0 := worldmap.ToWorld(rx, ry, lx, lz, rx, ry)
		y0 := g.Region.TerrainHeight(lx, lz)
		for d := 0; d < auditDirs; d++ {
			a := (float64(d) + 0.13) * 2 * math.Pi / auditDirs
			out := w.Walk(rx, ry, x0, y0, z0, x0+math.Cos(a)*auditLen, z0+math.Sin(a)*auditLen)
			walks++
			if !out.Checked {
				continue
			}
			if out.Blocked {
				walls++
			}
			if math.Hypot(out.X-x0, out.Z-z0) < 2 {
				continue
			}
			nx, ny, ex, ez := worldmap.FromWorld(out.X, out.Z, rx, ry)
			ng := w.Graph(worldmap.RegionID(nx, ny))
			if ng == nil {
				continue
			}
			f := auditFind{region: worldmap.RegionID(nx, ny), lx: ex, lz: ez, y: out.Y, fromX: lx, fromZ: lz,
				carried: out.On, again: ng.SurfaceAt(ex, ez, out.Y).Object}
			back := w.Walk(rx, ry, out.X, out.Y, out.Z, x0, z0)
			_, _, f.backX, f.backZ = worldmap.FromWorld(back.X, back.Z, rx, ry)
			gone := math.Hypot(back.X-out.X, back.Z-out.Z)
			switch {
			case back.Blocked && gone < auditBack && auditHeld(w, rx, ry, out):
				f.kind = "stuck"
			case back.Blocked && gone < auditBack:
				f.kind = "noreturn"
			case back.Blocked:
				f.kind = "cutback"
			case f.carried != f.again:
				f.kind = "refooted"
			case math.Abs(back.Y-y0) > 1:
				f.kind = "level"
			default:
				continue
			}
			f.obj = "terrain"
			for _, o := range []int{f.again, f.carried} {
				if o != navmesh.OnTerrain && o < len(ng.Region.Objects) {
					f.obj = nameOf(ng.Region.Objects[o].ResourceID)
					break
				}
			}
			finds = append(finds, f)
		}
	}
	return
}

// auditHeld: no direction leads anywhere from p.
func auditHeld(w *navmesh.World, rx, ry int, p navmesh.WalkResult) bool {
	for d := 0; d < 24; d++ {
		a := float64(d) * math.Pi / 12
		r := w.Walk(rx, ry, p.X, p.Y, p.Z, p.X+math.Cos(a)*10, p.Z+math.Sin(a)*10)
		if math.Hypot(r.X-p.X, r.Z-p.Z) >= auditBack {
			return false
		}
	}
	return true
}
