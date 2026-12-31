package main

// The war simulation's map: a grid over a fortress's ground, walked once with
// the server's own navigation mesh, and the shortest ways over it. OURS.

import (
	"container/heap"
	"math"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

const (
	warStep   = 50.0 // the grid's step
	warLevel  = 60.0 // heights this far apart are different floors
	gateHalf  = 80.0 // half of a gate's line (session's gateHalfWidth)
	closeBy   = 170.0
	shutPrice = 1500.0 // what breaking a gate costs a way, in distance
)

type warPoint struct{ X, Y, Z float64 }

func (p warPoint) flat(q warPoint) float64 { return math.Hypot(p.X-q.X, p.Z-q.Z) }

// warStruct is a structure of the fortress and what the bots know of it.
type warStruct struct {
	UID    uint32
	Kind   siege.StructKind
	Name   string
	At     warPoint
	Line   [4]float64
	Broken bool
}

type warEdge struct {
	to   int32
	gate int16 // the gate it leads through, -1 for none
	cost float32
}

type warNav struct {
	mesh    *navmesh.World
	dungeon *navmesh.DungeonGraph // the ground is this dungeon's, in its own space
	near    float64               // a way ends this near its goal
	tall    float64               // how far over or under its own point a gate stops one
	mu      sync.Mutex
	nodes   []warPoint
	edges   [][]warEdge
	cells   map[[2]int][]int32
	gates   []*warStruct
	solids  []*warStruct
	regions map[uint16]bool
	fields  map[string][]int32
}

func (n *warNav) walk(a, b warPoint) (warPoint, bool) {
	if n.dungeon != nil {
		r := n.dungeon.Walk(navmesh.Foot{}, a.X, a.Y, a.Z, b.X, b.Z)
		return arrived(warPoint{r.X, r.Y, r.Z}, b, r.Blocked, r.Checked)
	}
	r := n.mesh.Walk(worldmap.WorldOrigin[0], worldmap.WorldOrigin[1], a.X, a.Y, a.Z, b.X, b.Z)
	return arrived(warPoint{r.X, r.Y, r.Z}, b, r.Blocked, r.Checked)
}

// arrived is a walk's end and whether it came to b. One that ends on a line
// between two cells stops a hair before it, and still may go on over it.
func arrived(end, b warPoint, blocked, checked bool) (warPoint, bool) {
	return end, checked && (!blocked || end.flat(b) < 1)
}

func cellOf(p warPoint) [2]int {
	return [2]int{int(math.Round(p.X / warStep)), int(math.Round(p.Z / warStep))}
}

func crosses(a, b warPoint, l [4]float64) bool {
	side := func(ax, az, bx, bz, px, pz float64) float64 { return (bx-ax)*(pz-az) - (bz-az)*(px-ax) }
	return side(a.X, a.Z, b.X, b.Z, l[0], l[1])*side(a.X, a.Z, b.X, b.Z, l[2], l[3]) < 0 &&
		side(l[0], l[1], l[2], l[3], a.X, a.Z)*side(l[0], l[1], l[2], l[3], b.X, b.Z) < 0
}

// solid reports a way that runs into a structure nobody walks through.
func (n *warNav) solid(a, b warPoint) bool {
	for _, s := range n.solids {
		if math.Abs(s.At.Y-a.Y) > 100 {
			continue
		}
		dx, dz := b.X-a.X, b.Z-a.Z
		t := 0.0
		if l := dx*dx + dz*dz; l > 0 {
			t = math.Max(0, math.Min(1, ((s.At.X-a.X)*dx+(s.At.Z-a.Z)*dz)/l))
		}
		if math.Hypot(a.X+dx*t-s.At.X, a.Z+dz*t-s.At.Z) < 45 {
			return true
		}
	}
	return false
}

func (n *warNav) gateOn(a, b warPoint) int16 {
	for i, g := range n.gates {
		if math.Abs(g.At.Y-a.Y) <= n.tall && crosses(a, b, g.Line) {
			return int16(i)
		}
	}
	return -1
}

func newWarNav(mesh *navmesh.World, regions []uint16, seeds []warPoint, structs []*warStruct) *warNav {
	return newNavIn(mesh, nil, regions, seeds, structs, closeBy, 100)
}

func newNavIn(mesh *navmesh.World, dungeon *navmesh.DungeonGraph, regions []uint16, seeds []warPoint, structs []*warStruct, near, tall float64) *warNav {
	n := &warNav{mesh: mesh, dungeon: dungeon, near: near, tall: tall, cells: map[[2]int][]int32{}, regions: map[uint16]bool{}, fields: map[string][]int32{}}
	for _, r := range regions {
		n.regions[r] = true
	}
	for _, s := range structs {
		switch s.Kind {
		case siege.Gate:
			n.gates = append(n.gates, s)
		case siege.Barricade:
		default:
			n.solids = append(n.solids, s)
		}
	}
	add := func(p warPoint) (int32, bool) {
		c := cellOf(p)
		for _, id := range n.cells[c] {
			if math.Abs(n.nodes[id].Y-p.Y) < warLevel {
				return id, false
			}
		}
		id := int32(len(n.nodes))
		n.nodes, n.edges = append(n.nodes, p), append(n.edges, nil)
		n.cells[c] = append(n.cells[c], id)
		return id, true
	}
	var queue []int32
	for _, s := range seeds {
		c := cellOf(s)
		if p, ok := n.walk(s, warPoint{float64(c[0]) * warStep, 0, float64(c[1]) * warStep}); ok {
			if id, fresh := add(p); fresh {
				queue = append(queue, id)
			}
		}
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		from := n.nodes[id]
		c := cellOf(from)
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			to := warPoint{float64(c[0]+d[0]) * warStep, 0, float64(c[1]+d[1]) * warStep}
			rx, ry, _, _ := worldmap.FromWorld(to.X, to.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
			if dungeon == nil && !n.regions[uint16(worldmap.RegionID(rx, ry))] {
				continue
			}
			p, ok := n.walk(from, to)
			if !ok || n.solid(from, p) {
				continue
			}
			at, fresh := add(p)
			if fresh {
				queue = append(queue, at)
			}
			n.edges[id] = append(n.edges[id], warEdge{at, n.gateOn(from, p), float32(from.flat(p))})
		}
	}
	return n
}

type warQueue []struct {
	id   int32
	cost float32
}

func (q warQueue) Len() int           { return len(q) }
func (q warQueue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q warQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *warQueue) Push(x any) {
	*q = append(*q, x.(struct {
		id   int32
		cost float32
	}))
}
func (q *warQueue) Pop() any { o := *q; v := o[len(o)-1]; *q = o[:len(o)-1]; return v }

// field is, for every node, the next one on the way to within near of at.
// A shut gate costs shutPrice, or cannot be passed at all by the holder's side.
func (n *warNav) field(key string, at warPoint, holder bool) []int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	shut := make([]bool, len(n.gates))
	for i, g := range n.gates {
		if shut[i] = !g.Broken; shut[i] {
			key += "#" + g.Name
		}
	}
	if holder {
		key += "#own"
	}
	if f, ok := n.fields[key]; ok {
		return f
	}
	back := make([][]warEdge, len(n.nodes))
	for i, es := range n.edges {
		for _, e := range es {
			back[e.to] = append(back[e.to], warEdge{int32(i), e.gate, e.cost})
		}
	}
	type item = struct {
		id   int32
		cost float32
	}
	dist := make([]float32, len(n.nodes))
	next := make([]int32, len(n.nodes))
	q := &warQueue{}
	for i, p := range n.nodes {
		dist[i], next[i] = math.MaxFloat32, -1
		if d := p.flat(at); d < n.near && math.Abs(p.Y-at.Y) < 100 {
			dist[i], next[i] = float32(d), int32(i)
			heap.Push(q, item{int32(i), dist[i]})
		}
	}
	for q.Len() > 0 {
		it := heap.Pop(q).(item)
		if it.cost > dist[it.id] {
			continue
		}
		for _, e := range back[it.id] {
			c := it.cost + e.cost
			if e.gate >= 0 && shut[e.gate] {
				if holder {
					continue
				}
				c += shutPrice
			}
			if c < dist[e.to] {
				dist[e.to], next[e.to] = c, it.id
				heap.Push(q, item{e.to, c})
			}
		}
	}
	n.fields[key] = next
	return next
}

// step is where a bot at p goes next on the way to at, and the shut gate that
// is in its way. ok is false when there is no way.
func (n *warNav) step(key string, p, at warPoint, holder bool) (to warPoint, gate *warStruct, ok bool) {
	f := n.field(key, at, holder)
	c := cellOf(p)
	best, near := int32(-1), math.MaxFloat64
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for _, id := range n.cells[[2]int{c[0] + dx, c[1] + dz}] {
				q := n.nodes[id]
				if d := q.flat(p); d < near && math.Abs(q.Y-p.Y) < 90 && f[id] >= 0 {
					if g := n.gateOn(p, q); g >= 0 && !n.gates[g].Broken {
						continue
					}
					if _, open := n.walk(p, q); open || d < 5 {
						best, near = id, d
					}
				}
			}
		}
	}
	if best < 0 {
		return to, nil, false
	}
	to = n.nodes[best]
	for i := 0; i < 7; i++ {
		nx := f[best]
		if nx == best {
			break
		}
		q := n.nodes[nx]
		if g := n.gateOn(n.nodes[best], q); g >= 0 && !n.gates[g].Broken {
			return to, n.gates[g], true
		}
		if _, open := n.walk(p, q); !open || n.solid(p, q) {
			if to.flat(p) <= 6 { // it stands there: on from the place itself
				to = q
			}
			break
		}
		best, to = nx, q
	}
	return to, nil, true
}
