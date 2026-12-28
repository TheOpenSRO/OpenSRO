package session

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// field1246 is a full field: monsters around players who strike them.
func field1246(lanes int) (*monsterAI, []int64) {
	rng := rand.New(rand.NewSource(1246))
	monsters, hub := combat.NewHub(), world.NewHub()
	var ids []int64
	for g := 0; g < 12; g++ {
		x, z := float64(g%4)*4000, float64(g/4)*4000
		for i := 0; i < 160; i++ {
			m := monsters.SpawnSpecies("world", testMangyang, x+rng.Float64()*1200-600, 0, z+rng.Float64()*1200-600, 1<<30, 1, 1, 1)
			ids = append(ids, m.ID)
		}
		for i := 0; i < 8; i++ {
			hub.Enter(gateway.NewRemoteSession(uint64(1000+g*8+i), dropSink1245{}, nil), int64(1000+g*8+i), "p", 0, "world", world.Position{X: x + float64(i)*20, Z: z})
		}
	}
	a := newMonsterAI(hub, monsters, nil, MonsterAIConfig{Lanes: lanes}, rand.New(rand.NewSource(1)), nil)
	return a, ids
}

// run1246 ticks the field and counts what the monsters did.
func run1246(t *testing.T, lanes, ticks int) (moved, battles int) {
	t.Helper()
	monsterBattle.Store(true)
	monsterAggro.Store(true)
	defer monsterBattle.Store(false)
	defer monsterAggro.Store(false)
	a, ids := field1246(lanes)
	now := time.Unix(1_700_000_000, 0)
	old := tickPushHook
	defer func() { tickPushHook = old }()
	rng := rand.New(rand.NewSource(7))
	for tick := 0; tick < ticks; tick++ {
		now = now.Add(MonsterAITick)
		a.mu.Lock()
		for i := 0; i < 20; i++ {
			id := ids[rng.Intn(len(ids))]
			a.struck[id] = struckEvent{blows: []blowRecord{{attacker: int64(1000 + rng.Intn(96)), damage: 1}}}
			a.kills[ids[rng.Intn(len(ids))]] = struct{}{}
		}
		a.mu.Unlock()
		last := int64(0)
		a.push = nil
		sent := 0
		a.testPending = func(p []monsterPush) {
			seen := map[int64]bool{}
			for _, push := range p {
				// One monster's pushes stay together, in the order it made them.
				if push.id != last && seen[push.id] {
					t.Fatalf("tick %d, %d lanes: monster %d's pushes are apart", tick, lanes, push.id)
				}
				seen[push.id], last = true, push.id
			}
			sent = len(p)
		}
		a.tick(now)
		moved += sent
		for _, id := range ids {
			b := a.brains[id]
			if b == nil || b.seenTick != a.tickN {
				t.Fatalf("tick %d, %d lanes: monster %d was left out", tick, lanes, id)
			}
			if b.on != a {
				t.Fatalf("tick %d: monster %d is still a lane's", tick, id)
			}
			if m, _ := a.monsters.Get(id); m.X != b.m.X || m.Z != b.m.Z || m.Moving != b.m.Moving {
				t.Fatalf("tick %d, %d lanes: monster %d's brain has another place than the hub", tick, lanes, id)
			}
			if b.machine.State() == ai.StateBattle {
				battles++
			}
		}
		for i, l := range a.lanes {
			if len(l.missed)+len(l.pending)+len(l.handoffs)+len(l.retire)+len(l.minions)+len(l.killsRead) != 0 {
				t.Fatalf("lane %d kept something after the pass", i)
			}
		}
	}
	return moved, battles
}

// A pass on eight lanes leaves out no monster, keeps each one's pushes together,
// and has them do as much as a pass on one goroutine.
func TestLanesDoWhatOnePassDoes(t *testing.T) {
	const ticks = 150
	moved1, battles1 := run1246(t, 1, ticks)
	moved8, battles8 := run1246(t, 8, ticks)
	t.Logf("legs and stops %d and %d, monsters in battle %d and %d", moved1, moved8, battles1, battles8)
	if moved1 == 0 || battles1 == 0 {
		t.Fatal("the field stood still: the test proves nothing")
	}
	alike := func(a, b int) bool { return math.Abs(float64(a-b)) <= 0.1*float64(a) }
	if !alike(moved1, moved8) || !alike(battles1, battles8) {
		t.Fatalf("on eight lanes %d legs and %d in battle, on one %d and %d", moved8, battles8, moved1, battles1)
	}
}

// fan hands out every index once and joins the queues in order, whichever
// lane took which run.
func TestFanJoinsInOrder(t *testing.T) {
	for _, n := range []int{0, 1, aiFanMin - 1, aiFanMin, aiFanMin + 1, 5000} {
		a := newMonsterAI(world.NewHub(), combat.NewHub(), nil, MonsterAIConfig{Lanes: 6}, rand.New(rand.NewSource(1)), nil)
		for i := 0; i < n; i++ {
			a.kills[int64(i)] = struct{}{}
		}
		a.minions = append(a.minions, -1)
		a.fan(n, func(l *monsterAI, lo, hi int) {
			for i := lo; i < hi; i++ {
				l.minions = append(l.minions, int64(i))
				if !l.takeKill(int64(i)) {
					t.Errorf("no kill for %d", i)
				}
				l.summons++
			}
		})
		if len(a.minions) != n+1 || a.summons != int64(n) || len(a.kills) != 0 {
			t.Fatalf("n=%d: %d joined, %d summons, %d kills left", n, len(a.minions)-1, a.summons, len(a.kills))
		}
		for i, id := range a.minions {
			if id != int64(i-1) {
				t.Fatalf("n=%d: %d at place %d", n, id, i)
			}
		}
	}
}
