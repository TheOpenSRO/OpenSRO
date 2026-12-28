package world

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
)

// BenchmarkStartMoveRush: more people than cores start moves, and between two
// each does the given microseconds of other work.
func BenchmarkStartMoveRush(b *testing.B) {
	for _, us := range []int{0, 5, 20, 100} {
		b.Run(fmt.Sprint(us), func(b *testing.B) { startMoveRush(b, us) })
	}
}

func startMoveRush(b *testing.B, us int) {
	h := NewHub()
	const people = 4000
	sess := make([]*gateway.Session, people)
	for i := range sess {
		sess[i] = gateway.NewTestSession(uint64(i + 1))
		h.Enter(sess[i], int64(i+1), fmt.Sprint("p", i), 1, "z", Position{X: float64(i%60) * 100, Z: float64(i/60) * 100})
	}
	b.ResetTimer()
	var all sync.WaitGroup
	for i, s := range sess {
		all.Go(func() {
			for n := range b.N/people + 1 {
				for from := time.Now(); time.Since(from) < time.Duration(us)*time.Microsecond; {
				}
				h.StartMove(s, MoveOrder{Dest: Position{X: float64((i+n*7)%60) * 100, Z: float64(i/60) * 100}, Speed: 50})
			}
		})
	}
	all.Wait()
}
