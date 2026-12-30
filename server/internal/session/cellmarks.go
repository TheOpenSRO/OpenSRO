package session

import "github.com/TheOpenSRO/OpenSRO/server/internal/combat"

// cellMarks is which cells the monsters' pass runs, and how many passes' time
// each walks. OURS, round 1299: it was a map by cell, and at 10,000 players a
// sixth of the pass went into hashing the cells' zone names. A page holds a
// square of cells, a mark the pass that set it, so a new pass clears nothing.
type cellMarks struct {
	pass  uint32
	pages map[markKey]*markPage
	// key and page are the last ones asked for: neighbours mostly share them.
	key  markKey
	page *markPage
	// cells is the marked ones, each once.
	cells []combat.Cell
}

const (
	markBits = 6
	markSide = 1 << markBits // cells along a page's edge
)

type markKey struct {
	zone string
	x, z int
}

// markPage holds pass<<1 for each cell, plus one for a far one.
type markPage [markSide * markSide]uint32

// begin forgets every mark.
func (c *cellMarks) begin() {
	c.pass++
	c.cells = c.cells[:0]
}

// slot is cell's mark; nil when its page was never written and make is false.
func (c *cellMarks) slot(cell combat.Cell, make bool) *uint32 {
	key := markKey{cell.Zone, cell.X >> markBits, cell.Z >> markBits}
	if c.page == nil || key != c.key {
		p := c.pages[key]
		if p == nil {
			if !make {
				return nil
			}
			if c.pages == nil {
				c.pages = map[markKey]*markPage{}
			}
			p = new(markPage)
			c.pages[key] = p
		}
		c.key, c.page = key, p
	}
	return &c.page[(cell.X&(markSide-1))<<markBits|cell.Z&(markSide-1)]
}

// near marks a cell in some player's window.
func (c *cellMarks) near(cell combat.Cell) {
	m := c.slot(cell, true)
	if *m>>1 != c.pass {
		c.cells = append(c.cells, cell)
	}
	*m = c.pass << 1
}

// far marks a cell whose turn it is, unless it is marked already.
func (c *cellMarks) far(cell combat.Cell) {
	if m := c.slot(cell, true); *m>>1 != c.pass {
		c.cells = append(c.cells, cell)
		*m = c.pass<<1 | 1
	}
}

// times is how many passes' time a monster standing in cell walks this pass:
// 1 near, farEvery far, 0 where it sleeps.
func (c *cellMarks) times(cell combat.Cell) float64 {
	m := c.slot(cell, false)
	switch {
	case m == nil || *m>>1 != c.pass:
		return 0
	case *m&1 != 0:
		return farEvery
	}
	return 1
}

// marked is whether the pass runs cell.
func (c *cellMarks) marked(cell combat.Cell) bool { return c.times(cell) != 0 }
