package world

import (
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// BenchmarkLookupsBesideMoves: 7,000 characters in a field; one call in ten
// a move, the rest questions about who stands where.
func BenchmarkLookupsBesideMoves(b *testing.B) {
	h := NewHub()
	ss := make([]*gateway.Session, 7000)
	for i := range ss {
		ss[i] = gateway.NewTestSession(uint64(i + 1))
		h.Enter(ss[i], int64(i+1), fmt.Sprint(i), 1, "z", Position{X: float64(i%84) * 30, Z: float64(i/84) * 30})
	}
	var n atomic.Uint64
	b.SetParallelism(16)
	b.RunParallel(func(pb *testing.PB) {
		i := n.Add(1) * 977
		for pb.Next() {
			i++
			s := ss[i*31%7000]
			if i%10 == 0 {
				h.StartMove(s, MoveOrder{Dest: Position{X: float64(i % 2500), Z: float64(i * 7 % 2500)}, Speed: 50})
			} else {
				h.EntityByCharacterID(int64(i*17%7000 + 1))
			}
		}
	})
}
