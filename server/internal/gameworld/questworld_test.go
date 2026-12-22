package gameworld

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

type fakeQuestHost struct {
	log    []string
	id     int64
	alive  map[int64]bool
	living int
	broken bool
	there  bool
}

func (h *fakeQuestHost) add(f string, a ...any) { h.log = append(h.log, fmt.Sprintf(f, a...)) }
func (h *fakeQuestHost) Spawn(code string, asleep bool) (int64, bool) {
	if h.broken {
		return 0, false
	}
	h.id++
	h.alive[h.id] = true
	h.add("spawn %s %v", code, asleep)
	return h.id, true
}
func (h *fakeQuestHost) Wake(id int64)         { h.add("wake") }
func (h *fakeQuestHost) Alive(id int64) bool   { return h.alive[id] }
func (h *fakeQuestHost) Remove(id int64)       { h.add("remove"); delete(h.alive, id) }
func (h *fakeQuestHost) Say(_ int64, k string) { h.add("say %s", k) }
func (h *fakeQuestHost) Notice(k string)       { h.add("notice %s", k) }
func (h *fakeQuestHost) Clock(d time.Duration) { h.add("clock %d", int(d.Minutes())) }
func (h *fakeQuestHost) Safe(d time.Duration)  { h.add("safe %d", int(d.Seconds())) }
func (h *fakeQuestHost) Hold(on bool)          { h.add("hold %v", on) }
func (h *fakeQuestHost) Living() int           { return h.living }
func (h *fakeQuestHost) Passed()               { h.add("passed") }
func (h *fakeQuestHost) Gate()                 { h.add("gate") }
func (h *fakeQuestHost) End(why string)        { h.add("end %s", why) }
func (h *fakeQuestHost) Escort(code string)    { h.add("escort %s", code) }
func (h *fakeQuestHost) EscortSays(k string)   { h.add("escort says %s", k) }
func (h *fakeQuestHost) There() bool           { return h.there }
func (h *fakeQuestHost) Failed()               { h.add("failed") }
func (h *fakeQuestHost) Onward()               { h.add("onward") }

type questRun1037 struct {
	t *testing.T
	h *fakeQuestHost
	f *QuestFight
	n int
}

func runQuest(t *testing.T, s *QuestScript) *questRun1037 {
	h := &fakeQuestHost{alive: map[int64]bool{}, living: 1}
	r := &questRun1037{t: t, h: h, f: NewQuestFight(s, h)}
	r.f.Tick(r.now())
	return r
}
func (r *questRun1037) now() time.Time { return time.Unix(1000+int64(r.n), 0) }
func (r *questRun1037) secs(n int) {
	for range n {
		r.n++
		r.f.Tick(r.now())
	}
}
func (r *questRun1037) want(log ...string) {
	r.t.Helper()
	if !reflect.DeepEqual(r.h.log, log) && len(r.h.log)+len(log) > 0 {
		r.t.Fatalf("after %d s: %q, want %q", r.n, r.h.log, log)
	}
	r.h.log = nil
}

func testScript() *QuestScript {
	return &QuestScript{Shape: QuestWorldTest, Boss: "CAPTAIN", Add: "SOLDIER", AddEvery: 30 * time.Second, Five: "five", Pass: "pass", Fail: "fail"}
}

// The captain's test: killed, survived, or failed.
func TestRound1037QuestTest(t *testing.T) {
	r := runQuest(t, testScript())
	r.secs(9)
	r.want()
	r.secs(1)
	r.want("spawn CAPTAIN false", "clock 10")
	r.secs(1)
	r.want("spawn SOLDIER false")
	r.secs(29)
	r.want()
	r.secs(1)
	r.want("spawn SOLDIER false")
	r.f.Died(2, r.now(), false) // a soldier's death is nothing
	r.want()
	r.f.Died(1, r.now(), false)
	r.want("passed", "clock 0", "notice pass", "end passed")
	r.secs(60)
	r.want()

	r = runQuest(t, testScript())
	r.secs(309)
	r.h.log = nil
	r.secs(1)
	r.want("clock 5", "notice five")
	r.secs(299)
	r.want() // no more soldiers
	r.secs(1)
	r.want("passed", "clock 0", "notice pass", "end time")

	r = runQuest(t, testScript())
	r.secs(20)
	r.h.log, r.h.living = nil, 0
	r.secs(1)
	r.want("remove", "clock 0", "notice fail")
	r.secs(14)
	r.want()
	r.secs(1)
	r.want("end done")
	if !r.f.Over() {
		t.Fatal("still running")
	}
}

// The second test's soldier comes back only once the last one is dead.
func TestRound1037QuestTestHealer(t *testing.T) {
	s := testScript()
	s.AddEvery, s.AddAfterDeath = time.Minute, true
	r := runQuest(t, s)
	r.secs(11)
	r.want("spawn CAPTAIN false", "clock 10", "spawn SOLDIER false")
	r.secs(10)
	delete(r.h.alive, 2)
	r.secs(60)
	r.want()
	r.secs(1)
	r.want("spawn SOLDIER false")
}

func TestRound1037QuestGhost(t *testing.T) {
	s := &QuestScript{Shape: QuestWorldGhost, Boss: "GHOST", Five: "five", Fail: "fail"}
	for _, berserk := range []bool{true, false} {
		r := runQuest(t, s)
		r.want("safe 12")
		r.secs(12)
		r.want("spawn GHOST false", "clock 10")
		r.h.living = 0 // a death ends nothing here
		r.secs(5)
		r.want()
		r.f.Died(1, r.now(), berserk)
		if berserk {
			r.want("clock 0", "passed")
		} else {
			r.want("clock 0", "notice fail")
		}
		r.secs(9)
		r.want()
		r.secs(1)
		r.want("end done")
	}
	r := runQuest(t, s)
	r.secs(12 + 600)
	if got := r.h.log[len(r.h.log)-1]; got != "end time" {
		t.Fatalf("ended with %q", got)
	}
}

func bossScript(n int, fight time.Duration) *QuestScript {
	s := &QuestScript{Shape: QuestWorldBoss, Fight: fight, Begin: "begin", Ten: "ten", Five: "five"}
	for i := range n {
		k := fmt.Sprint(i + 1)
		s.Stages = append(s.Stages, QuestStage{Monster: "BOSS" + k, Says: []string{"hello" + k}, Dies: "dies" + k, Wins: "wins" + k})
	}
	return s
}

func TestRound1037QuestBoss(t *testing.T) {
	r := runQuest(t, bossScript(1, 20*time.Minute))
	r.secs(30)
	r.want("spawn BOSS1 true", "hold true")
	r.secs(2)
	r.want("say hello1")
	if !r.f.over && r.f.step == questRun {
		t.Fatal("a kill counts while it speaks")
	}
	r.secs(5)
	r.want("hold false", "wake", "clock 20", "notice begin")
	r.secs(100)
	r.f.Died(1, r.now(), false)
	r.want("say dies1", "hold false", "clock 0", "passed", "gate")
	r.secs(59)
	r.want()
	r.secs(1)
	r.want("end done")

	// The time is up.
	r = runQuest(t, bossScript(1, 20*time.Minute))
	r.secs(37)
	r.h.log = nil
	r.secs(600)
	r.want("notice ten")
	r.secs(300)
	r.want("notice five")
	r.secs(300)
	r.want("clock 0", "say wins1", "hold true")
	r.f.Died(1, r.now(), false) // too late
	r.secs(10)
	r.want("end done")

	// Everyone fell: it says so once, and again after a resurrection.
	r = runQuest(t, bossScript(1, 20*time.Minute))
	r.secs(40)
	r.h.log, r.h.living = nil, 0
	r.secs(5)
	r.want("say wins1")
	r.h.living = 2
	r.secs(5)
	r.want()
}

// Four in turn, under one clock.
func TestRound1037QuestFourBosses(t *testing.T) {
	r := runQuest(t, bossScript(4, 30*time.Minute))
	for i := int64(1); i <= 4; i++ {
		r.secs(30)
		r.want(fmt.Sprintf("spawn BOSS%d true", i), "hold true")
		r.secs(7)
		if i == 1 {
			r.want("say hello1", "hold false", "wake", "clock 30", "notice begin")
		} else {
			r.want(fmt.Sprintf("say hello%d", i), "hold false", "wake")
		}
		r.f.Died(i, r.now(), false)
		if i < 4 {
			r.want(fmt.Sprintf("say dies%d", i), "hold false")
		} else {
			r.want("say dies4", "hold false", "clock 0", "passed", "gate")
		}
	}
	r.secs(60)
	r.want("end done")
}

func TestRound1037QuestNoMonster(t *testing.T) {
	h := &fakeQuestHost{alive: map[int64]bool{}, living: 1, broken: true}
	f := NewQuestFight(testScript(), h)
	f.Tick(time.Unix(0, 1))
	f.Tick(time.Unix(11, 0))
	if !f.Over() {
		t.Fatal("a world without its captain stays open")
	}
}
