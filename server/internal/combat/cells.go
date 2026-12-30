package combat

import (
	"math"
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The hub's cell index (round 656; the cell is retail's message block since
// round 664): every live monster is filed under its zone and the cell its X/Z
// falls in, so a question about one part of the world -- which monsters a
// player can see, which lie near a monster struck -- reads the cells around
// that point instead of every monster alive. round 657+ places every field
// row of npcpos (10,195 monsters, docs/TODO.md); before this, InZone and All
// walked all of them for every list, every tick and every aggro scan.
//
// A cell is one of retail's message blocks (READ, round 664, SR_GameServer.exe;
// docs/protocol/monster_ai.md, "What a player is sent: retail's message
// blocks"): a field region (CRgnTerrain) holds 6 x 6 CMsgBlockTerrain -- the
// array of 0x24 blocks of 0x98 bytes built at +0x2c by 0x53a850 -- and a
// position's block is (x / 320, z / 320) of its region-local coordinates
// (CRgnTerrain::vslot_006 0x53ad30: `fdiv` by the double 320.0 at 0xb45ae8,
// each index asserted 0..5). So CellSpan = RegionSpan / 6 = 320. The frame's
// centre region's middle is the origin (worldmap.ToWorld), so the region
// lines 960 + k x 1920 are block lines too, and every block line is a
// multiple of 320. The cell's numbers are frame-relative, not the region's
// own x/y. That is all the index needs -- two positions in one zone are in
// one frame -- and it keeps the index free of which frame a zone is named in
// (-single-frame). (A point exactly on a line: this index files it in the
// cell above on both axes; retail's region-local z runs against world z, so
// on a z line retail files it in the cell below. INFERRED immaterial.)

// CellSpan is one cell's extent in world units, on both axes: retail's
// message block, RegionSpan / 6 = 320 (READ, above).
const CellSpan = worldmap.RegionSpan / 6

// Cell is one CellSpan square of a zone's world frame: the hub bucket
// (Monster.Zone) and the cell's column along world X and row along world Z.
type Cell struct {
	Zone string
	X, Z int
}

// CellOf is the cell world point (x, z) of zone falls in. A line belongs to
// the cell above it, on both axes (floor).
func CellOf(zone string, x, z float64) Cell {
	return Cell{Zone: zone, X: cellCoord(x), Z: cellCoord(z)}
}

func cellCoord(v float64) int {
	return int(math.Floor((v + worldmap.RegionSpan/2) / CellSpan))
}

// Near reports whether other is within radius cells of c on both axes (the
// Chebyshev distance, a square window) and in the same zone.
func (c Cell) Near(other Cell, radius int) bool {
	if c.Zone != other.Zone {
		return false
	}
	dx, dz := c.X-other.X, c.Z-other.Z
	return dx >= -radius && dx <= radius && dz >= -radius && dz <= radius
}

// CellsWithin is how many cells a radius of dist world units can reach past
// the cell a point stands in: ceil(dist / CellSpan), at least 0. A scan of
// every point within dist of a monster reads the square of that many cells
// around it.
func CellsWithin(dist float64) int {
	if !(dist > 0) {
		return 0
	}
	return int(math.Ceil(dist / CellSpan))
}

// CellChange is a monster whose cell changed in a step: StepCells reports one
// for each monster whose move carried it over a cell line.
type CellChange struct {
	ID       int64
	From, To Cell
}

// block is one cell's monsters. A list (round 1299): a pass reads thousands
// of blocks, and a monster looks through one only when it leaves it.
type block struct {
	cell Cell
	in   []Ref
	// step is the last StepCells that asked whether the cell is awake, and
	// times its answer (round 1299: asked for each monster, the answer cost
	// more than the step).
	step  uint64
	times float64
}

// monsters is the block's, none for the nil block.
func (b *block) monsters() []Ref {
	if b == nil {
		return nil
	}
	return b.in
}

// fileLocked puts m in the index under cell c. Called with h.mu held.
func (h *Hub) fileLocked(m *Monster, c Cell) {
	set := h.cells[c]
	if set == nil {
		set = &block{cell: c}
		h.cells[c] = set
		zc := h.zoneCells[c.Zone]
		if zc == nil {
			zc = map[Cell]struct{}{}
			h.zoneCells[c.Zone] = zc
		}
		zc[c] = struct{}{}
	}
	set.in = append(set.in, Ref{m.ID, m})
	h.cellOf[m.ID] = set
}

// unfileLocked takes monster id out of the index. Called with h.mu held.
func (h *Hub) unfileLocked(id int64) {
	set, ok := h.cellOf[id]
	if !ok {
		return
	}
	c := set.cell
	delete(h.cellOf, id)
	i := slices.IndexFunc(set.in, func(r Ref) bool { return r.ID == id })
	last := len(set.in) - 1
	set.in[i], set.in[last] = set.in[last], Ref{}
	set.in = set.in[:last]
	if len(set.in) == 0 {
		delete(h.cells, c)
		if zc := h.zoneCells[c.Zone]; zc != nil {
			delete(zc, c)
			if len(zc) == 0 {
				delete(h.zoneCells, c.Zone)
			}
		}
	}
}

// refileLocked moves m to the cell its position is in now, reporting the
// change when there was one. Called with h.mu held.
func (h *Hub) refileLocked(m *Monster) (CellChange, bool) {
	from := h.cellOf[m.ID].cell
	to := CellOf(m.Zone, m.X, m.Z)
	if from == to {
		return CellChange{}, false
	}
	h.unfileLocked(m.ID)
	h.fileLocked(m, to)
	return CellChange{ID: m.ID, From: from, To: to}, true
}

// CellOfMonster is the cell monster id is filed under, and whether it is
// alive.
func (h *Hub) CellOfMonster(id int64) (Cell, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	b, ok := h.cellOf[id]
	if !ok {
		return Cell{}, false
	}
	return b.cell, true
}

// Exists reports whether monster id is alive, without copying it.
func (h *Hub) Exists(id int64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.byID[id]
	return ok
}

// Count is how many monsters are alive.
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.byID)
}

// Facing is the way monster id faces now, in radians from +x toward +z: the
// heading it hatched with (Monster.Heading) until its first leg, then each
// leg's direction (SetMotion) -- what a monster AI brain keeps as its heading.
// A client that meets a standing monster for the first time (the area of
// interest's enter push, session/aoi.go) turns it this way. 0 for a monster
// that is gone.
func (h *Hub) Facing(id int64) float64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.facing[id]
}

// InWindow returns a copy of every live monster in the cells within radius of
// centre (Cell.Near), appended to dst. The order is the index's, not an id
// order; a caller that needs one sorts.
func (h *Hub) InWindow(dst []Monster, centre Cell, radius int) []Monster {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for x := centre.X - radius; x <= centre.X+radius; x++ {
		for z := centre.Z - radius; z <= centre.Z+radius; z++ {
			for _, r := range h.cells[Cell{Zone: centre.Zone, X: x, Z: z}].monsters() {
				dst = append(dst, *r.m)
			}
		}
	}
	return dst
}

// IDsInCells returns the ids of every live monster filed under one of cells,
// appended to dst.
func (h *Hub) IDsInCells(dst []int64, cells []Cell) []int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range cells {
		for _, r := range h.cells[c].monsters() {
			dst = append(dst, r.ID)
		}
	}
	return dst
}

// AppendAll returns a copy of every live monster appended to dst -- All
// without the allocation, for a caller that keeps its buffer between calls.
func (h *Hub) AppendAll(dst []Monster) []Monster {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, m := range h.byID {
		dst = append(dst, *m)
	}
	return dst
}

// Ref is a live monster as RefsInCells found it, to be read with Read: a pass
// over thousands of them copies each once, where it keeps it, and may do so
// from several goroutines (round 1246).
type Ref struct {
	ID int64
	m  *Monster
}

// RefsInCells appends every monster filed under one of cells to dst.
func (h *Hub) RefsInCells(dst []Ref, cells []Cell) []Ref {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range cells {
		dst = append(dst, h.cells[c].monsters()...)
	}
	return dst
}

// AllRefs appends every live monster to dst.
func (h *Hub) AllRefs(dst []Ref) []Ref {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for id, m := range h.byID {
		dst = append(dst, Ref{id, m})
	}
	return dst
}

// RefsOutside appends to dst those of ids that are alive and filed under a
// cell inside answers false for.
func (h *Hub) RefsOutside(dst []Ref, ids map[int64]struct{}, inside func(Cell) bool) []Ref {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for id := range ids {
		if b := h.cellOf[id]; b != nil && !inside(b.cell) {
			dst = append(dst, Ref{id, h.byID[id]})
		}
	}
	return dst
}

// Read shows do each monster of refs as it is now, under the hub's read lock:
// do copies what it wants, keeps no pointer and calls nothing of the hub. One
// that died since is shown as it was when it died.
func (h *Hub) Read(refs []Ref, do func(i int, m *Monster)) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for i := range refs {
		if i%stepStride == stepStride-1 {
			h.mu.RUnlock() // the blows that wait get their turn (round 1265)
			h.mu.RLock()
		}
		do(i, refs[i].m)
	}
}
