package navmesh

import "math"

// Round 962, OURS. Match NavGraph._passage_cells and _passage_at. At
// Karakoram a correction can put the mover on terrain up to 25 below
// the road. The next order then meets a wall of the walk 623 above it.
// Only a low through passage can replace a terrain footing.
const passageReach = 30.0

type passage struct {
	object *Placed
	cells  []int
}

// Index components with at least two open ends and a blocking outline
// overhead. Don't flood through side walls into sealed footprints.
func passageCells(p *Placed) []int {
	var doors, walls []int
	for e, flags := range p.EdgeFlags {
		if !p.EdgeOutline[e] {
			break
		}
		if flags&EdgeIgnoredFromOut != 0 {
			continue
		}
		if flags&EdgeBlocksFromOutside != 0 {
			walls = append(walls, e)
		} else if flags&EdgeBlocksFromInside == 0 {
			doors = append(doors, e)
		}
	}
	if len(doors) < 2 || len(walls) == 0 {
		return nil
	}
	var result []int
	seen := make([]bool, len(p.CellEdges))
	for _, door := range doors {
		first := max(p.EdgeCellFrom[door], p.EdgeCellTo[door])
		if seen[first] {
			continue
		}
		seen[first] = true
		cells := []int{first}
		openings := 0
		for i := 0; i < len(cells); i++ {
			cell := cells[i]
			for _, e := range p.CellEdges[cell] {
				if p.EdgeFlags[e]&(EdgeBlocksFromInside|EdgeBlocksFromOutside) != 0 {
					continue
				}
				if p.EdgeOutline[e] {
					if p.EdgeFlags[e]&EdgeIgnoredFromOut == 0 {
						openings++
					}
					continue
				}
				other := p.EdgeCellFrom[e]
				if other == cell {
					other = p.EdgeCellTo[e]
				}
				if other >= 0 && !seen[other] {
					seen[other] = true
					cells = append(cells, other)
				}
			}
		}
		if openings >= 2 && underWall(p, cells, walls) {
			result = append(result, cells...)
		}
	}
	return result
}

// Require a wall above the entire component so that a road winding
// up to its own parapet cannot qualify. A wall can span a narrow road
// off-centre: check both its midpoint and crossings of interior edges.
func underWall(p *Placed, cells, walls []int) bool {
	high := math.Inf(-1)
	for _, cell := range cells {
		a, b, c := p.tri(cell)
		high = max(high, a.Y, b.Y, c.Y)
	}
	for _, e := range walls {
		v, w := p.Vertices[p.EdgeV0[e]], p.Vertices[p.EdgeV1[e]]
		if min(v.Y, w.Y) <= high+passageReach {
			continue
		}
		for _, cell := range cells {
			a, b, c := p.tri(cell)
			if !math.IsNaN(triangleHeight(a, b, c, (v.X+w.X)/2, (v.Z+w.Z)/2)) {
				return true
			}
			for _, j := range p.CellEdges[cell] {
				if p.EdgeOutline[j] || p.EdgeCellFrom[j] != cell || p.EdgeFlags[j]&(EdgeBlocksFromInside|EdgeBlocksFromOutside) != 0 {
					continue
				}
				if _, ok := segmentHit(v.Plan(), w.Plan(), p.Edges[2*j], p.Edges[2*j+1]); ok {
					return true
				}
			}
		}
	}
	return false
}

func (g *Graph) passageAt(x, z, y, ground float64) (Surface, bool) {
	if math.Abs(y-ground) > SurfaceReachUp {
		return Surface{}, false
	}
	best := Surface{Height: math.Inf(1), Object: OnTerrain}
	for _, pass := range g.passages {
		p := pass.object
		if x < p.Min.X || x > p.Max.X || z < p.Min.Y || z > p.Max.Y {
			continue
		}
		for _, cell := range pass.cells {
			a, b, c := p.tri(cell)
			// No barycentric slack across a side wall (round 857).
			if triangleMargin(a, b, c, x, z) < 0 {
				continue
			}
			h := planeHeight(a, b, c, x, z)
			if h >= ground && h <= ground+passageReach && h < best.Height {
				best = Surface{h, p.Index}
			}
		}
	}
	return best, best.Object != OnTerrain
}
