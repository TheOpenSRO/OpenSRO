package gameworld

import (
	"fmt"
	"testing"
	"time"
)

// rocStub is a summit that records what the fight does.
type rocStub struct {
	next  int64
	alive map[int64]string
	did   []string
}

func (s *rocStub) Spawn(st ActorStep) (int64, bool) {
	s.next++
	s.alive[s.next] = st.Monster
	return s.next, true
}
func (s *rocStub) Alive(id int64) bool { return s.alive[id] != "" }
func (s *rocStub) Notice(p []byte)     { s.did = append(s.did, fmt.Sprintf("% x", p[:3])) }
func (s *rocStub) Scene(script string, length time.Duration) {
	s.did = append(s.did, fmt.Sprint(script, " ", length))
}
func (s *rocStub) CloseGate() { s.did = append(s.did, "gate") }
func (s *rocStub) Frenzy(_ int64, n int) {
	s.did = append(s.did, fmt.Sprint("frenzy ", n))
}
func (s *rocStub) ExitGate()    { s.did = append(s.did, "exit") }
func (s *rocStub) End(w string) { s.did = append(s.did, "end") }
func (s *rocStub) count(prefix string) (n int) {
	for _, c := range s.alive {
		if len(c) >= len(prefix) && c[:len(prefix)] == prefix {
			n++
		}
	}
	return n
}

type rocRun struct {
	*testing.T
	s   *rocStub
	f   *RocFight
	now time.Time
}

func newRocRun(t *testing.T) *rocRun {
	s := &rocStub{alive: map[int64]string{}}
	r := &rocRun{T: t, s: s, f: NewRocFight(s), now: time.Unix(1_700_000_000, 0)}
	r.f.Tick(r.now)
	return r
}

// pass runs the fight on by d, a pass each second, and wants exactly did.
func (r *rocRun) pass(d time.Duration, did ...string) {
	r.Helper()
	r.s.did = nil
	for end := r.now.Add(d); r.now.Before(end); {
		r.now = r.now.Add(time.Second)
		r.f.Tick(r.now)
	}
	if fmt.Sprint(r.s.did) != fmt.Sprint(did) {
		r.Fatalf("over %s: %v, want %v", d, r.s.did, did)
	}
}

// breakStones breaks every stone; each brings one monster.
func (r *rocRun) breakStones() (brought []int64) {
	for id, code := range r.s.alive {
		if IsSealStone(code) {
			delete(r.s.alive, id)
			m, _ := r.s.Spawn(ActorStep{Monster: "MINION"})
			r.f.Brought(id, []int64{m})
			brought = append(brought, m)
		}
	}
	return brought
}

func (r *rocRun) toRoc() {
	r.Helper()
	for _, id := range r.breakStones() {
		delete(r.s.alive, id)
	}
	r.pass(time.Second, "16 0c 1e")
	r.pass(RocWait, "gate", "roc_entrance 42s")
	r.pass(RocScene)
	if r.f.Stage() != RocStageRoc || r.s.count(RocCode) != 1 {
		r.Fatalf("stage %s, want Roc", r.f.Stage())
	}
}

func TestRocFightToHisDeath(t *testing.T) {
	r := newRocRun(t)
	if r.s.count(SealStonePrefix) != 8 {
		t.Fatalf("%d stones, want 8", r.s.count(SealStonePrefix))
	}
	brought := r.breakStones()
	for _, id := range brought[1:] {
		delete(r.s.alive, id)
	}
	// One of what they brought still stands: nothing moves but the gate.
	r.pass(RocWindow+time.Minute, "gate")
	delete(r.s.alive, brought[0])
	r.pass(time.Second, "16 0c 1e")
	r.pass(RocWait - time.Second)
	if r.s.count(RocCode) != 0 {
		t.Fatal("Roc came early")
	}
	r.pass(RocScene+time.Second, "roc_entrance 42s")
	if r.s.count(RocCode) != 1 {
		t.Fatal("no Roc")
	}
	for id, code := range r.s.alive {
		if code == RocCode {
			delete(r.s.alive, id)
		}
	}
	r.pass(time.Second, "exit")
	r.pass(RocAfter - time.Second)
	r.pass(time.Second, "end")
	r.pass(time.Hour)
}

func TestRocFightItsClock(t *testing.T) {
	r := newRocRun(t)
	r.toRoc()
	r.pass(RocSpiritsStep - time.Second)
	if n := r.s.count("MOB_RM_SPIRITS"); n != 0 {
		t.Fatalf("%d spirits before their time", n)
	}
	r.pass(time.Second)
	if n := r.s.count("MOB_RM_SPIRITS"); n != 3 {
		t.Fatalf("%d spirits, want 3", n)
	}
	for id, code := range r.s.alive {
		if code != RocCode {
			delete(r.s.alive, id)
			break
		}
	}
	r.pass(RocSpiritsStep)
	if n := r.s.count("MOB_RM_SPIRITS"); n != 3 {
		t.Fatalf("%d spirits after one fell, want 3 again", n)
	}
	r.pass(50*time.Minute-time.Second, "14 0c 1e", "14 0c 0f", "14 0c 0a", "14 0c 05", "14 0c 03", "14 0c 01")
	r.pass(time.Second, "14 0c 00", "frenzy 1")
	r.pass(29*time.Minute, "frenzy 2", "frenzy 3")
	r.pass(time.Minute, "14 0c ff", "frenzy 4")
	r.pass(90*time.Minute, "frenzy 5", "frenzy 6", "14 0c ff", "14 0c ff", "14 0c ff")
	r.pass(30*time.Minute-time.Second, "15 0c 1e", "15 0c 0f", "15 0c 0a", "15 0c 05", "15 0c 03", "15 0c 01")
	r.pass(time.Second, "end")
}

func TestRocFightStonesHold(t *testing.T) {
	r := newRocRun(t)
	r.pass(RocWindow - time.Second)
	r.pass(time.Second, "gate")
	r.pass(50*time.Minute - time.Second)
	r.pass(time.Second, "end")
}

// A stone nobody reported still counts as broken after a moment, and Skip
// moves the clock.
func TestRocFightUnreportedStones(t *testing.T) {
	r := newRocRun(t)
	r.s.alive = map[int64]string{}
	r.pass(rocStoneGrace)
	r.pass(time.Second, "16 0c 1e")
	r.f.Skip(RocWait)
	r.pass(time.Second, "gate", "roc_entrance 42s")
	if r.f.Stage() != RocStageScene {
		t.Fatalf("stage %s", r.f.Stage())
	}
}
