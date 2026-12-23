package navmesh

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
)

// The grid answers as the search over every cell does, on a rough floor with
// a second one above it.
func TestCellGridFindsWhatTheWholeMeshHas(t *testing.T) {
	rnd := rand.New(rand.NewSource(7))
	c := &CollisionMesh{}
	const side = 24
	for level := 0; level < 2; level++ {
		base := len(c.Vertices)
		for z := 0; z <= side; z++ {
			for x := 0; x <= side; x++ {
				c.Vertices = append(c.Vertices, CVertex{X: float32(x)*13 - 150, Y: float32(level)*60 + rnd.Float32()*4, Z: float32(z)*13 - 150})
			}
		}
		at := func(x, z int) int { return base + z*(side+1) + x }
		for z := 0; z < side; z++ {
			for x := 0; x < side; x++ {
				cell := CCell{}
				cell.A, cell.B, cell.C = as(cell.A, at(x, z)), as(cell.B, at(x+1, z)), as(cell.C, at(x+1, z+1))
				c.Cells = append(c.Cells, cell)
				cell.B, cell.C = as(cell.B, at(x+1, z+1)), as(cell.C, at(x, z+1))
				c.Cells = append(c.Cells, cell)
			}
		}
	}
	plain := Place(c, 0, V3{500, 10, -700}, 0.7)
	grid := Place(c, 0, V3{500, 10, -700}, 0.7)
	grid.buildGrid()
	if grid.grid == nil {
		t.Fatal("no grid")
	}
	hits := 0
	for i := 0; i < 4000; i++ {
		x, z, y := 500+rnd.Float64()*500-250, -700+rnd.Float64()*500-250, rnd.Float64()*100
		a, b := surfaceNear(plain, x, z, y), surfaceNear(grid, x, z, y)
		if a != b && !(math.IsNaN(a) && math.IsNaN(b)) {
			t.Fatalf("(%v, %v) at %v: %v and %v", x, z, y, a, b)
		}
		if u, v := cellsUnder(plain, x, z, y), cellsUnder(grid, x, z, y); !reflect.DeepEqual(u, v) {
			t.Fatalf("(%v, %v) at %v: cells %v and %v", x, z, y, u, v)
		}
		if !math.IsNaN(a) {
			hits++
		}
	}
	if hits < 1000 {
		t.Fatalf("only %d points over the mesh", hits)
	}
}

func as[T ~int | ~int32 | ~uint16 | ~uint32](_ T, v int) T { return T(v) }
