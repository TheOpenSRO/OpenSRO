package grounditem

import (
	"math/rand"
	"reflect"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// Round 1257: InCells answers what looking through the whole ground does,
// through drops, picks and expiries, and keeps no block that is empty.
func TestInCellsIsTheWholeGroundsAnswer(t *testing.T) {
	r := rand.New(rand.NewSource(1257))
	h := NewHub()
	now := time.Unix(1000, 0)
	h.now = func() time.Time { return now }
	var ids []int64
	for step := 0; step < 4000; step++ {
		if len(ids) > 0 && r.Intn(3) == 0 {
			i := r.Intn(len(ids))
			h.Remove(ids[i])
			ids = append(ids[:i], ids[i+1:]...)
		} else {
			it := h.Drop([]string{"a", "b"}[r.Intn(2)], 5, 1, false, r.Float32()*2400-1200, 0, r.Float32()*2400-1200, 7)
			ids = append(ids, it.ID)
		}
		now = now.Add(time.Duration(r.Intn(200)) * time.Millisecond)
		if step%50 == 0 {
			h.Expire()
		}
		cells := []combat.Cell{}
		for i := 0; i < 1+r.Intn(4); i++ {
			cells = append(cells, combat.Cell{Zone: []string{"a", "b"}[r.Intn(2)], X: r.Intn(9) - 4, Z: r.Intn(9) - 4})
		}
		want := h.Where(func(it *Item) bool {
			for _, c := range cells {
				if CellOf(it) == c {
					return true
				}
			}
			return false
		})
		if got := h.InCells(append(cells, cells[0])...); !reflect.DeepEqual(got, want) {
			t.Fatalf("step %d: %d items, want %d", step, len(got), len(want))
		}
	}
	now = now.Add(time.Hour)
	h.Expire()
	if len(h.items) != 0 || len(h.byCell) != 0 {
		t.Fatalf("%d items and %d blocks left", len(h.items), len(h.byCell))
	}
}
