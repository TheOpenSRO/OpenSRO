package session

import (
	"slices"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Round 1262: a pass's pushes in one batch are, for each player, the ones it
// got one by one, in the same order.
func TestAPassInOneBatchSaysTheSame(t *testing.T) {
	monsters := combat.NewHub()
	a1 := spawnAt(t, monsters, "jangan", cellX(1), 0)  // seen by the first
	mid := spawnAt(t, monsters, "jangan", cellX(1), 9) // by the first, until it dies
	b1 := spawnAt(t, monsters, "jangan", cellX(6), 0)  // by the second
	far := spawnAt(t, monsters, "jangan", cellX(12), 0)
	r := newListRig(t, monsters)
	v := installAOIForTest(t, r.hub, monsters)
	near, away := r.join(t, 1, 0, 0), r.join(t, 2, cellX(6), 0)
	v.reconcile()
	a := installMonsterAIForTest(t, r.hub, monsters, 1, nil) // nil: the production push
	a.tick(aiT0)
	near.quiet(t, 100*time.Millisecond)
	away.quiet(t, 100*time.Millisecond)

	push := func(id int64, cell int, speed float32) monsterPush {
		return monsterPush{zone: "jangan", id: id, cell: combat.CellOf("jangan", cellX(cell), 0), packet: &proto.Packet{
			Opcode: OpMonsterMoved, Data: (&MonsterMoved{MonsterID: id, Speed: speed}).Encode()}}
	}
	toldToo := push(b1, 6, 4)
	r.mu.Lock()
	toldToo.also = []*gateway.Session{r.sessions[1], r.sessions[2]} // named beside the window
	r.mu.Unlock()
	pushes := []monsterPush{push(a1, 1, 1), push(b1, 6, 2), push(mid, 1, 3), push(far, 12, 9), toldToo, push(a1, 1, 5)}
	pushes[4].id = 0 // sent as it is, whatever is in view
	pushes[2].id = 987654
	read := func(c *listClient) (out []float32) {
		_, _, legs := aoiFrames(t, c.quiet(t, 150*time.Millisecond))
		for _, l := range legs {
			out = append(out, l.Speed)
		}
		return out
	}
	for _, p := range pushes {
		a.emit(p, nil)
	}
	one, two := read(near), read(away)
	if !slices.Equal(one, []float32{1, 4, 5}) || !slices.Equal(two, []float32{2, 4}) {
		t.Fatalf("one by one: %v and %v", one, two)
	}
	a.emitAll(pushes)
	if got := read(near); !slices.Equal(got, one) {
		t.Errorf("the first player: %v in a batch, %v one by one", got, one)
	}
	if got := read(away); !slices.Equal(got, two) {
		t.Errorf("the second player: %v in a batch, %v one by one", got, two)
	}
}
