package navmesh

import (
	"encoding/gob"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The export's layout (cmd/export-navmesh): dir/nvm/nv_xxxx.nvm, the user's
// own .nvm files as they are in Data.pk2's navmesh\ folder, and
// dir/objects.gob, every object index entry's navigation mesh by type id
// (NavObjectSource.load_collision's choice of mesh). Never committed.
const (
	NvmSubdir   = "nvm"
	ObjectsFile = "objects.gob"
	// StructuresFile (round 879, optional) is the navigation mesh of every
	// characterdata STRUCTURE_* row's model by its codename (upper case):
	// the runtime structures -- the trigger doors -- no region lists.
	StructuresFile = "structures.gob"
)

// NvmName is a region's .nvm file name: its packed id in hex
// (navmesh\nv_62a8.nvm for region 98/168, worldmap.RegionID).
func NvmName(regionID int) string { return fmt.Sprintf("nv_%04x.nvm", regionID&0xFFFF) }

// World is the navigation mesh of every region, read on first use.
type World struct {
	dir        string
	objects    map[uint32]*CollisionMesh
	structures map[string]*CollisionMesh
	mu         sync.Mutex
	graphs     map[int]*Graph // nil: the region has no .nvm (or it did not parse)
	dungeonSet *DungeonSet    // round 1042, dungeon.go
	dungeons   map[int]*DungeonGraph
	zones      Zones
	// Loaded counts graphs built, for the boot and QA lines.
	Loaded int
}

// Open reads dir's object meshes; the regions load on first use.
func Open(dir string) (*World, error) {
	f, err := os.Open(filepath.Join(dir, ObjectsFile))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	objs := map[uint32]*CollisionMesh{}
	if err := gob.NewDecoder(f).Decode(&objs); err != nil {
		return nil, fmt.Errorf("%s: %w", ObjectsFile, err)
	}
	if _, err := os.Stat(filepath.Join(dir, NvmSubdir)); err != nil {
		return nil, err
	}
	w := &World{dir: dir, objects: objs, graphs: map[int]*Graph{}}
	if sf, err := os.Open(filepath.Join(dir, StructuresFile)); err == nil {
		st := map[string]*CollisionMesh{}
		err := gob.NewDecoder(sf).Decode(&st)
		sf.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", StructuresFile, err)
		}
		w.structures = st
	}
	if w.zones, err = readZones(dir); err != nil {
		return nil, err
	}
	ds, err := readDungeons(filepath.Join(dir, DungeonsFile))
	if err != nil {
		return nil, err
	}
	w.SetDungeons(ds)
	return w, nil
}

// Structure is the navigation mesh of the characterdata structure code
// (StructuresFile), nil when the export has none.
func (w *World) Structure(code string) *CollisionMesh {
	if w == nil {
		return nil
	}
	return w.structures[strings.ToUpper(code)]
}

// Structures is how many structure meshes the export holds.
func (w *World) Structures() int { return len(w.structures) }

// NewWorld is a World over meshes already in memory (tests): regions come
// from `regions` by id.
func NewWorld(objects map[uint32]*CollisionMesh, regions map[int]*Region) *World {
	w := &World{objects: objects, graphs: map[int]*Graph{}}
	w.zones.Placed = map[string]bool{}
	for _, r := range regions {
		w.zones.PlacedZones(r, objects)
	}
	for id, r := range regions {
		closeSides(id, r, regions)
		w.graphs[id] = w.build(id, r)
	}
	return w
}

// closeSides gives a made-up region the open edges every real file has where
// two of its cells, or a cell and the next region, meet and no edge is named.
func closeSides(id int, r *Region, regions map[int]*Region) {
	named := func(ax, az, bx, bz float32) bool {
		for _, list := range [][]Edge{r.InternalEdges, r.GlobalEdges} {
			for _, e := range list {
				if min(e.AX, e.BX) <= ax && max(e.AX, e.BX) >= bx && min(e.AZ, e.BZ) <= az && max(e.AZ, e.BZ) >= bz {
					return true
				}
			}
		}
		return false
	}
	join := func(i int, a Cell, j int, b Cell, dx, dz float32, to int) {
		// b as a's region sees it.
		b.MinX, b.MaxX, b.MinZ, b.MaxZ = b.MinX+dx, b.MaxX+dx, b.MinZ+dz, b.MaxZ+dz
		x0, x1, z0, z1 := max(a.MinX, b.MinX), min(a.MaxX, b.MaxX), max(a.MinZ, b.MinZ), min(a.MaxZ, b.MaxZ)
		if x0 > x1 || z0 > z1 || (x0 == x1) == (z0 == z1) || named(x0, z0, x1, z1) {
			return
		}
		e := Edge{AX: x0, AZ: z0, BX: x1, BZ: z1, CellFrom: int16(i), CellTo: int16(j), RegionFrom: -1, RegionTo: -1}
		if to >= 0 {
			e.RegionFrom, e.RegionTo = int32(id), int32(to)
			r.GlobalEdges = append(r.GlobalEdges, e)
			return
		}
		r.InternalEdges = append(r.InternalEdges, e)
	}
	for i, a := range r.Cells {
		for j := i + 1; j < len(r.Cells); j++ {
			join(i, a, j, r.Cells[j], 0, 0, -1)
		}
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			to := (id>>8+d[1])<<8 | (id&0xFF + d[0])
			if n := regions[to]; n != nil {
				for j, b := range n.Cells {
					join(i, a, j, b, float32(d[0])*RegionSpan, float32(d[1])*RegionSpan, to)
				}
			}
		}
	}
}

// Objects is how many object meshes the export holds.
func (w *World) Objects() int { return len(w.objects) }

// Graph is region id's graph, loading it on first use; nil without one.
func (w *World) Graph(regionID int) *Graph {
	w.mu.Lock()
	defer w.mu.Unlock()
	if g, ok := w.graphs[regionID]; ok {
		return g
	}
	var g *Graph
	if w.dir != "" {
		if data, err := os.ReadFile(filepath.Join(w.dir, NvmSubdir, NvmName(regionID))); err == nil {
			if r, err := ParseNVM(data); err == nil {
				g = w.build(regionID, r)
				w.Loaded++
			}
		}
	}
	w.graphs[regionID] = g
	return g
}

// build places every object the region lists that has a mesh
// (World3D._prepare_nav_graph).
func (w *World) build(id int, r *Region) *Graph {
	var placed []*Placed
	for i, o := range r.Objects {
		c := w.objects[o.ResourceID]
		if c == nil || len(c.Cells) == 0 {
			continue
		}
		p := Place(c, i, V3{float64(o.X), float64(o.Y), float64(o.Z)}, float64(o.Yaw))
		if own := w.zones.ByObject[o.zoneKey()]; own != "" {
			p.nameEvents(c, own)
		}
		placed = append(placed, p)
	}
	return buildRegion(id, r, placed)
}

// The frame conversion. A region's local plan (x, z) is the .nvm's own; the
// world frame centred on region (ox, oy) is worldmap's (FromWorld/ToWorld:
// region y drives world X, region x drives world Z, Z mirrored). So a world
// step (dx, dz) is a local step (dx, -dz).
func toLocal(x, z float64, ox, oy int) (rid int, lx, lz float64) {
	rx, ry, lx, lz := worldmap.FromWorld(x, z, ox, oy)
	return worldmap.RegionID(rx, ry), lx, lz
}

// Height is the surface a mover at height refY stands on at world (x, z):
// NaN where no region graph covers the point.
func (w *World) Height(ox, oy int, x, z, refY float64) float64 {
	rid, lx, lz := toLocal(x, z, ox, oy)
	g := w.Graph(rid)
	if g == nil {
		return math.NaN()
	}
	if math.IsNaN(refY) {
		return g.LandingHeightAt(lx, lz)
	}
	r, _ := g.Resolve(rid, lx, refY, lz)
	return r.Y
}

// WalkResult is where a walk ended.
type WalkResult struct {
	X, Y, Z float64
	// Blocked: a wall stopped it short of the destination.
	Blocked bool
	// Checked: a region graph covered the whole walk (false: some of it ran
	// where there is no navigation mesh, which is not tested).
	Checked bool
	// On is the footing it ended with: OnTerrain, or an object of the end's
	// region.
	On int
	// Foot is that footing whole, for the walk that goes on from there.
	Foot Foot
}

// WalkStep is the longest step a leg takes near anything (OURS; the
// original's steps are its ticks').
const WalkStep = 1.0
