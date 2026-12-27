package session

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// huntForMinutes has one hunter keep to a circle for that long, over four
// nests of a made-up field: it kills the nearest monster it sees in the
// circle, one in three seconds at most, and walks back to the centre when it
// sees none. The kills of each minute.
func huntForMinutes(t *testing.T, seed int64, minutes int, circle float64) []int {
	t.Helper()
	hub, monsters := world.NewHub(), newAIHub(seed)
	monsters.LogDeaths(true)
	sess := gateway.NewTestSession(1)
	hub.Enter(sess, 1, "hunter", 1, "jangan", world.Position{})
	a := newMonsterAI(hub, monsters, nil, MonsterAIConfig{Sleep: true}, rand.New(rand.NewSource(seed)), (&pushRecorder{}).push)
	monsterAIRuntime.Store(a)
	t.Cleanup(func() { monsterAIRuntime.Store(nil) })

	sched := nest.NewScheduler(rand.New(rand.NewSource(seed)), func(sl *nest.Slot, _ nest.HatchRoll, dx, dz float64) (int64, bool, bool) {
		home := sl.Data.([2]float64)
		m := monsters.SpawnHatched("jangan", combat.Species{Name: "m", Level: 1, WalkSpeed: 16, RunSpeed: 50}, home[0]+dx, 0, home[1]+dz,
			10, 1, 1, 0, combat.Hatch{HomeX: home[0], HomeZ: home[1], Tactics: &combat.Tactics{RoamRadius: 700}})
		return m.ID, true, false
	})
	for _, home := range [][2]float64{{350, 200}, {-400, 300}, {-250, -450}, {500, -500}} {
		sched.Add(&nest.Slot{Cap: 12, Respawn: true, Active: true, DelayMin: 1, DelayMax: 3, GenerateRadius: 600, Data: home})
	}

	kills := make([]int, minutes)
	now, at, busy := aiT0, world.Position{}, 0.0
	for i := 0; i < minutes*600; i++ {
		if i%5 == 0 {
			for _, id := range monsters.DrainDeaths(nil) {
				sched.Died(id, now)
			}
			sched.Pass(now, nil)
		}
		a.tick(now)
		now = now.Add(MonsterAITick)
		busy -= MonsterAITick.Seconds()
		var target *combat.Monster
		best := math.Inf(1)
		here := combat.CellOf("jangan", at.X, at.Z)
		for _, m := range monsters.AppendAll(nil) {
			if d := math.Hypot(m.X-at.X, m.Z-at.Z); d < best && math.Hypot(m.X, m.Z) <= circle &&
				here.Near(combat.CellOf(m.Zone, m.X, m.Z), AOIRadius) {
				best, target = d, &m
			}
		}
		to := world.Position{}
		if target != nil {
			to = world.Position{X: target.X, Z: target.Z}
			if best <= 60 && busy <= 0 {
				monsters.ApplyDamage(target.ID, 1000)
				kills[i/600]++
				busy = 3
			}
		}
		if d := math.Hypot(to.X-at.X, to.Z-at.Z); d > 40 {
			k := 50 * MonsterAITick.Seconds() / d
			at.X, at.Z = at.X+(to.X-at.X)*k, at.Z+(to.Z-at.Z)*k
			hub.Relocate(sess, at, world.MoveRelocate, 0)
		}
	}
	return kills
}

func sum(v []int) (n int) {
	for _, k := range v {
		n += k
	}
	return n
}

// Round 1195: a place hunted in for long does not run dry. The monsters of
// its nests that hatched out of sight wander back into it.
func TestAHuntedPlaceDoesNotRunDry(t *testing.T) {
	const minutes = 12
	was := wanderRadius
	t.Cleanup(func() { wanderRadius = was })
	late := func(radius int) int {
		wanderRadius = radius
		n := 0
		for seed := int64(1); seed <= 3; seed++ {
			start := time.Now()
			kills := huntForMinutes(t, seed, minutes, 400)
			t.Logf("awake %d cell(s) around the hunter, seed %d: kills a minute %v (%v)", radius, seed, kills, time.Since(start).Round(time.Millisecond))
			n += sum(kills[minutes/2:])
		}
		return n
	}
	seenOnly, wide, all := late(AOIRadius), late(was), late(40)
	t.Logf("kills in the later half: %d with only the seen awake, %d as it is, %d with every monster awake", seenOnly, wide, all)
	if wide*4 < all*3 {
		t.Errorf("%d kills in the later half, %d with every monster awake", wide, all)
	}
	if wide <= seenOnly {
		t.Errorf("%d kills in the later half, no more than the %d with only the seen monsters awake", wide, seenOnly)
	}
}
