package gameworld

import (
	"testing"
	"time"
)

// A scene, then the quest is done; the next quest's world follows.
func TestQuestScene(t *testing.T) {
	s := &QuestScript{Shape: QuestWorldScene, Scene: 39 * time.Second}
	r := runQuest(t, s)
	r.want("safe 39")
	r.secs(38)
	r.want()
	r.secs(1)
	r.want("passed", "end done")

	s.Onward = true
	r = runQuest(t, s)
	r.secs(39)
	r.want("safe 39", "passed", "onward")
	if !r.f.Leaving() {
		t.Error("nobody leaves")
	}
	r.secs(29)
	r.want()
	r.secs(1)
	r.want("end done")
}

func escortScript() *QuestScript {
	return &QuestScript{Shape: QuestWorldEscort, Scene: 81 * time.Second, Escort: "FRIEND", Add: "THIEF", AddEvery: time.Minute,
		Lines: []QuestLine{{"one", 5 * time.Second}, {"two", 10 * time.Second}}, Begin: "begin", Ten: "ten", Five: "five", Fail: "fail"}
}

func TestQuestEscort(t *testing.T) {
	r := runQuest(t, escortScript())
	r.secs(81)
	r.want("safe 81", "escort FRIEND", "clock 30", "notice begin")
	r.secs(59)
	r.want()
	r.secs(1)
	r.want("spawn THIEF false", "spawn THIEF false")
	r.h.there = true
	r.secs(1)
	r.want("clock 0")
	r.secs(1)
	r.want("escort says one")
	r.secs(5)
	r.want("escort says two")
	r.secs(9)
	r.want()
	r.secs(1)
	r.want("passed", "end done")

	// A scene at the end, and a word at the start.
	s := escortScript()
	s.Scene, s.After, s.Lines, s.Hello = 0, 200*time.Second, nil, "hello"
	r = runQuest(t, s)
	r.secs(1)
	r.want("escort FRIEND", "escort says hello", "clock 30", "notice begin")
	r.h.there = true
	r.secs(1)
	r.want("clock 0", "safe 200")
	r.secs(199)
	r.want()
	r.secs(1)
	r.want("passed", "end done")
}

// Half an hour, and it is lost.
func TestQuestEscortLate(t *testing.T) {
	s := escortScript()
	s.Scene = 0
	r := runQuest(t, s)
	at := map[string]int{}
	adds := 0
	for !r.f.Over() && r.n < 4000 {
		r.secs(1)
		for _, l := range r.h.log {
			at[l] = r.n - 1
			if l == "spawn THIEF false" {
				adds++
			}
		}
		r.h.log = nil
	}
	for l, want := range map[string]int{"notice ten": 1200, "notice five": 1500, "notice fail": 1800, "failed": 1800, "end time": 1800} {
		if at[l] != want {
			t.Errorf("%q at %d s, want %d", l, at[l], want)
		}
	}
	if adds < 56 || adds > 60 {
		t.Errorf("%d attackers", adds)
	}
}

// A boss's world that leads on: no gate, a minute, the next world.
func TestQuestBossOnward(t *testing.T) {
	s := bossScript(1, 20*time.Minute)
	s.Onward = true
	r := runQuest(t, s)
	r.secs(37)
	r.h.log = nil
	r.f.Died(1, r.now(), false)
	r.want("say dies1", "hold false", "clock 0")
	r.secs(59)
	r.want()
	r.secs(1)
	r.want("onward")
	r.secs(30)
	r.want("end done")
}
