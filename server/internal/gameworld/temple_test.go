package gameworld

import (
	"testing"
	"time"
)

func TestTempleGates(t *testing.T) {
	raw := map[string][]string{}
	for p, v := range map[string][4]string{"ENTER_GATE_": {"-32752", "1.5", "2", "-3"}, "ENTER_GATE_TARGAET_": {"-32758", "4", "5", "6"},
		"LEAVE_GATE_": {"-32758", "7", "8", "9"}, "LEAVE_GATE_TARGAET_": {"-32752", "1", "1", "1"}} {
		for i, k := range []string{"REGION", "X", "Y", "Z"} {
			raw[p+k] = []string{v[i]}
		}
	}
	g, ok := GatesOf(raw)
	if !ok || g.EnterAt != (StartPos{Region: 0x8010, X: 1.5, Y: 2, Z: -3}) || g.EnterTo.Region != 0x800A || g.LeaveTo.Region != 0x8010 {
		t.Fatalf("%+v %v", g, ok)
	}
	delete(raw, "LEAVE_GATE_Z")
	if _, ok := GatesOf(raw); ok {
		t.Error("a missing coordinate was taken")
	}
}

func TestTempleEntryLimits(t *testing.T) {
	a := Association{On: true, RateMerchantHunter: 70, RateThief: 70, N: 30}
	for _, c := range []struct {
		job    uint8
		mh, th int
		full   bool
	}{{JobHunter, 20, 9, false}, {JobHunter, 21, 9, true}, {JobMerchant, 20, 10, false}, {JobThief, 21, 9, false}, {JobThief, 9, 21, true}, {JobThief, 0, 0, false}} {
		if got := a.Full(c.job, c.mh, c.th); got != c.full {
			t.Errorf("job %d with %d/%d: %v", c.job, c.mh, c.th, got)
		}
	}
	w := &World{Ref: &WorldRef{ID: 60, Config: Config{JobSuitOn: true, LevelMin: 105, Association: a}}}
	e := Entrant{Level: 110, JobSuit: true, Job: JobHunter, MerchantHunters: 30}
	if c := CanEnter(w, e, time.Now()); c != CodeAssociation {
		t.Errorf("a full side: %#x", c)
	}
	e.Counted = true
	if c := CanEnter(w, e, time.Now()); c != 0 {
		t.Errorf("from a room: %#x", c)
	}
	if e.JobSuit = false; CanEnter(w, e, time.Now()) != CodeNoJobSuit {
		t.Error("no suit was let in")
	}
	for access, jobs := range map[uint8][4]bool{AccessEveryone: {true, true, true, true}, AccessThief: {false, false, true, false}, AccessMerchantHunter: {false, true, false, true}} {
		for job, want := range jobs {
			if JobMayUse(access, uint8(job)) != want {
				t.Errorf("access %d job %d", access, job)
			}
		}
	}
}
