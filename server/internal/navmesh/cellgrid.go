package navmesh

import "math"

// cellGrid files a placed mesh's cells by the plan square their bounds touch
// (round 1045, OURS): a dungeon room has up to thousands of cells, and the
// walk asks which lie under a point at every step. A square lists its cells
// in their own order, so a search over it answers as one over all of them.
type cellGrid struct {
	min    V2
	nx, nz int
	cells  [][]int32
}

const (
	cellGridSize = 40.0
	// cellGridMin: fewer cells than this are searched as they are.
	cellGridMin = 24
	// cellGridSlack is more than triangleHeight's own tolerance.
	cellGridSlack = 0.5
)

func (p *Placed) buildGrid() {
	n := p.cellCount()
	if n < cellGridMin {
		return
	}
	g := &cellGrid{min: p.Min}
	g.nx = int((p.Max.X-p.Min.X)/cellGridSize) + 1
	g.nz = int((p.Max.Y-p.Min.Y)/cellGridSize) + 1
	g.cells = make([][]int32, g.nx*g.nz)
	for c := 0; c < n; c++ {
		a, b, d := p.tri(c)
		x0, z0 := g.square(math.Min(a.X, math.Min(b.X, d.X))-cellGridSlack, math.Min(a.Z, math.Min(b.Z, d.Z))-cellGridSlack)
		x1, z1 := g.square(math.Max(a.X, math.Max(b.X, d.X))+cellGridSlack, math.Max(a.Z, math.Max(b.Z, d.Z))+cellGridSlack)
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				g.cells[z*g.nx+x] = append(g.cells[z*g.nx+x], int32(c))
			}
		}
	}
	p.grid = g
}

// square is the grid square of a point, the nearest one for a point outside.
func (g *cellGrid) square(x, z float64) (int, int) {
	return min(max(int(math.Floor((x-g.min.X)/cellGridSize)), 0), g.nx-1),
		min(max(int(math.Floor((z-g.min.Y)/cellGridSize)), 0), g.nz-1)
}

// near is the cells that can lie under (x, z), in order, and how many; a nil
// list is every cell of the mesh.
func (p *Placed) near(x, z float64) ([]int32, int) {
	if p.grid == nil {
		return nil, p.cellCount()
	}
	gx, gz := p.grid.square(x, z)
	l := p.grid.cells[gz*p.grid.nx+gx]
	if l == nil {
		return []int32{}, 0
	}
	return l, len(l)
}
