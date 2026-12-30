package session

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// The monster AI's lanes (round 1246). OURS: the pass was one goroutine's
// work, and a full map with thousands of players needs more than one core
// can do in MonsterAITick. What a pass does for one monster at a time -- the
// snapshot it starts from, and its brain's update -- touches that monster's
// brain, reads the pass's indexes, takes the hubs' own locks, and appends to
// the pass's queues. So the pass hands those two steps out in short runs of
// monsters, each lane with queues, scratch space and dice of its own, and
// joins the queues in the order the monsters were handed out. Everything else in the pass,
// and all of it when few monsters are awake, stays on the pass's goroutine.
const (
	// aiRun is how many monsters a lane takes at a time.
	aiRun = 64
	// aiFanMin is the fewest monsters worth handing out.
	aiFanMin = 4 * aiRun
)

// aiQueues is how long a lane's queues are.
type aiQueues struct{ pending, handoffs, retire, minions, missed int }

func (a *monsterAI) queues() aiQueues {
	return aiQueues{len(a.pending), len(a.handoffs), len(a.retire), len(a.minions), len(a.missed)}
}

// aiPart is what one run added to its lane's queues.
type aiPart struct {
	lane     *monsterAI
	from, to aiQueues
}

// newLane makes a lane of a: a monsterAI that holds what is fixed at a's
// construction, and that beginPass gives the rest.
func (a *monsterAI) newLane() *monsterAI {
	return &monsterAI{
		laneOf: a, deps: a.deps, monsters: a.monsters, world: a.world, parties: a.parties, push: a.push,
		logger: a.logger, trace: a.trace, posTrace: a.posTrace, roamRadius: a.roamRadius, sleep: a.sleep,
		rng: rand.New(rand.NewSource(a.rng.Int63())),
	}
}

// beginPass gives the lane what a's pass reads. The maps are a's own: no lane
// writes one.
func (l *monsterAI) beginPass() {
	a := l.laneOf
	l.now, l.last, l.dt, l.tickN, l.battle, l.aggro = a.now, a.last, a.dt, a.tickN, a.battle, a.aggro
	l.brains, l.kills, l.players, l.untouchable = a.brains, a.kills, a.players, a.untouchable
	l.marked, l.targets = a.marked, a.targets
}

// fans reports whether n monsters are handed out to lanes.
func (a *monsterAI) fans(n int) bool { return a.maxLanes >= 2 && n >= aiFanMin }

// fan runs do over 0..n-1, on lanes when there are enough of them, and
// answers when all are done. The caller holds a.mu.
func (a *monsterAI) fan(n int, do func(l *monsterAI, lo, hi int)) {
	if !a.fans(n) {
		do(a, 0, n)
		return
	}
	for len(a.lanes) < a.maxLanes {
		a.lanes = append(a.lanes, a.newLane())
	}
	runs := (n + aiRun - 1) / aiRun
	parts := make([]aiPart, runs)
	var next atomic.Int64
	work := func(l *monsterAI) {
		for {
			i := int(next.Add(1)) - 1
			if i >= runs {
				return
			}
			from := l.queues()
			do(l, i*aiRun, min(n, (i+1)*aiRun))
			parts[i] = aiPart{l, from, l.queues()}
		}
	}
	var wg sync.WaitGroup
	for i, l := range a.lanes {
		l.beginPass()
		if i > 0 {
			wg.Go(func() { work(l) })
		}
	}
	work(a.lanes[0])
	wg.Wait()
	for _, p := range parts {
		a.pending = append(a.pending, p.lane.pending[p.from.pending:p.to.pending]...)
		a.handoffs = append(a.handoffs, p.lane.handoffs[p.from.handoffs:p.to.handoffs]...)
		a.retire = append(a.retire, p.lane.retire[p.from.retire:p.to.retire]...)
		a.minions = append(a.minions, p.lane.minions[p.from.minions:p.to.minions]...)
		a.missed = append(a.missed, p.lane.missed[p.from.missed:p.to.missed]...)
	}
	for _, l := range a.lanes {
		l.endPass()
	}
}

// endPass takes back what the lane noted besides its queues, and empties it.
func (l *monsterAI) endPass() {
	a := l.laneOf
	for _, id := range l.killsRead {
		delete(a.kills, id)
	}
	for _, id := range l.hot {
		a.insistent[id] = struct{}{}
	}
	a.gone = append(a.gone, l.gone...)
	clear(l.gone)
	l.hot, l.gone = l.hot[:0], l.gone[:0]
	a.summons += l.summons
	l.killsRead, l.summons = l.killsRead[:0], 0
	clear(l.pending)
	clear(l.handoffs)
	clear(l.retire)
	l.pending, l.handoffs, l.retire, l.minions = l.pending[:0], l.handoffs[:0], l.retire[:0], l.minions[:0]
	l.missed = l.missed[:0]
}

// takeKill answers whether a strike worker killed the brain's target since
// the last pass, once.
func (a *monsterAI) takeKill(id int64) bool {
	if _, killed := a.kills[id]; !killed {
		return false
	}
	if a.laneOf != nil {
		a.killsRead = append(a.killsRead, id)
	} else {
		delete(a.kills, id)
	}
	return true
}

// findInsistent notes those of some that are in BATTLE or HOMING.
func (a *monsterAI) findInsistent(some []*brain) {
	for _, b := range some {
		if st := b.machine.State(); st != ai.StateBattle && st != ai.StateHoming {
			continue
		}
		if a.laneOf != nil {
			a.hot = append(a.hot, b.id)
		} else {
			a.insistent[b.id] = struct{}{}
		}
	}
}

// findGone notes those of some that this pass did not see.
func (a *monsterAI) findGone(some []*brain) {
	for _, b := range some {
		if b.seenTick != a.tickN {
			a.gone = append(a.gone, b)
		}
	}
}

// refresh is the pass's step 2 for the monsters that have a brain: this
// pass's snapshot into it. The others are put on the missed list.
func (a *monsterAI) refresh(order []combat.Ref) {
	a.monsters.Read(order, func(i int, m *combat.Monster) {
		b := a.brains[order[i].ID]
		if b == nil {
			a.missed = append(a.missed, order[i].ID)
			return
		}
		// Round 813: where the step started it (b.m is still the last
		// pass's snapshot: its leg start, or where a stop left it).
		b.stepFromX, b.stepFromZ, b.stepMoving, b.stepTick = b.m.X, b.m.Z, b.m.Moving, a.tickN
		// Round 853 (QA): where the step put a monster that moved, each
		// pass (OPENSRO_AI_POS_TRACE), against which a client's drawn body
		// is measured.
		if a.posTrace && a.logger != nil && (b.m.Moving || m.Moving) {
			a.logger.Info(fmt.Sprintf("aipos %d %.3f %.3f %t", m.ID, m.X, m.Z, m.Moving))
		}
		b.m = *m
		b.seenTick = a.tickN
	})
}

// updateAll is the pass's step 4: each brain of order once.
func (a *monsterAI) updateAll(order []combat.Ref) {
	for _, ref := range order {
		if b := a.brains[ref.ID]; b != nil && b.seenTick == a.tickN {
			on := b.on
			b.on = a
			a.update(b)
			b.on = on
		}
	}
}

// markMonsters notes, once a pass, the monsters heldByStatus and startLeg must
// ask about. Every monster used to ask on every pass, under the state
// runtime's lock and the hub's, and the lanes stood in line for the answer
// "nothing". A state that lands during the pass is seen by the next one, as
// it was for a monster whose turn had passed.
func (a *monsterAI) markMonsters() {
	if a.marked == nil {
		a.marked = map[int64]struct{}{}
	}
	clear(a.marked)
	a.monsters.AddStill(a.marked)
	statusFX.mu.RLock()
	defer statusFX.mu.RUnlock()
	for id := range statusFX.mobs {
		a.marked[id] = struct{}{}
	}
	for id := range statusFX.legPct {
		a.marked[id] = struct{}{}
	}
}

// isMarked reports whether a state or a hold may bear on the monster.
func (a *monsterAI) isMarked(id int64) bool {
	if a.marked == nil {
		return true
	}
	_, ok := a.marked[id]
	return ok
}
