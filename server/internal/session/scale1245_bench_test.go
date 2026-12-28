package session

import (
	"fmt"
	"math/rand"
	"os"
	"runtime/pprof"
	"strconv"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// dropSink1245 takes a session's packets and drops them: the benchmark is of
// the pass, not of ten thousand sockets.
type dropSink1245 struct{}

func (dropSink1245) SendRemote([]*proto.Packet) error { return nil }
func (dropSink1245) CloseRemote() error               { return nil }

// Round 1245's benchmark: one monster AI tick of a full field, 55,000
// monsters in 420 hunting grounds, with 1,000 to 10,000 players who stand 25
// to a ground and each strike a monster of it every 1.5 s, battle and aggro
// on. OPENSRO_BENCH_PROF names a CPU profile of the measured ticks alone.
func BenchmarkMonsterAIScale(b *testing.B) {
	for _, players := range []int{1000, 2500, 5000, 10000} {
		b.Run(fmt.Sprintf("players=%d", players), func(b *testing.B) { benchAIScale(b, players) })
	}
}

func benchAIScale(b *testing.B, nPlayers int) {
	const (
		zone    = "world"
		grounds = 420
		each    = 131
		radius  = 850.0
	)
	monsterBattle.Store(true)
	monsterAggro.Store(true)
	defer monsterBattle.Store(false)
	defer monsterAggro.Store(false)

	rng := rand.New(rand.NewSource(1245))
	monsters := combat.NewHub()
	var gx, gz [grounds]float64
	var at [grounds][]int64
	near := func(c float64) float64 { return c + (rng.Float64()*2-1)*radius }
	for g := range gx {
		gx[g], gz[g] = float64(g%24-12)*2*1920, float64(g/24-9)*2*1920
		for i := 0; i < each; i++ {
			m := monsters.SpawnSpecies(zone, testMangyang, near(gx[g]), 0, near(gz[g]), 1<<30, 1, 1, 1)
			at[g] = append(at[g], m.ID)
		}
	}
	hub := world.NewHub()
	ground := make([]int, nPlayers)
	for i := range ground {
		g := i / 25 % grounds
		ground[i] = g
		sess := gateway.NewRemoteSession(uint64(i+1), dropSink1245{}, nil)
		hub.Enter(sess, int64(i+1), fmt.Sprintf("p%d", i), 1, zone, world.Position{X: near(gx[g]), Z: near(gz[g])})
	}
	a := newMonsterAI(hub, monsters, nil, MonsterAIConfig{Lanes: benchLanes1245()}, rand.New(rand.NewSource(1245)), nil)
	monsterAIRuntime.Store(a)
	defer monsterAIRuntime.Store(nil)
	perTick := benchSetup656(b, a, hub, monsters)

	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	n := 0
	step := func() {
		b.StopTimer()
		if perTick != nil {
			perTick()
		}
		for i := n % 15; i < nPlayers; i += 15 {
			ids := at[ground[i]]
			noteStruck(monsters, ids[(i*7+n/15)%len(ids)], int64(i+1))
		}
		n++
		b.StartTimer()
		a.tick(now)
		now = now.Add(MonsterAITick)
	}
	for i := 0; i < 60; i++ {
		step()
	}
	if p := os.Getenv("OPENSRO_BENCH_PROF"); p != "" {
		f, err := os.Create(fmt.Sprintf("%s.%d", p, nPlayers))
		if err != nil {
			b.Fatal(err)
		}
		defer f.Close()
		if err := pprof.StartCPUProfile(f); err == nil {
			defer pprof.StopCPUProfile()
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		step()
	}
	b.ReportMetric(float64(b.Elapsed().Microseconds())/1000/float64(b.N), "ms/tick")
	a.mu.Lock()
	b.ReportMetric(float64(len(a.brains)), "brains")
	a.mu.Unlock()
}

// benchLanes1245 is the pass's lanes, OPENSRO_AI_LANES or one.
func benchLanes1245() int {
	n, _ := strconv.Atoi(os.Getenv("OPENSRO_AI_LANES"))
	return max(1, n)
}
