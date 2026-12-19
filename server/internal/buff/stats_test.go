package buff

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

func runsOf(codes ...[]int32) skillparam.Runs {
	var w []int32
	for _, c := range codes {
		w = append(w, c...)
	}
	return skillparam.WalkRuns(w)
}

func code(c string, v ...int32) []int32 {
	return append([]int32{skillparam.WordOf(skillparam.Code(c))}, v...)
}

// TestStatContributions pins the corrected join (READ, ApplySkillParamsToChar
// 0x594ac0): 'hr' writes p11 only, 'defp' p5/p6 flat, 'cr' only on a
// passive, 'odar' a multiplier on 174..177 by mask.
func TestStatContributions(t *testing.T) {
	cs := StatContributions(runsOf(code("hr", 20, 10), code("defp", 50, 30, 0), code("cr", 5, 0)), 3, 2)
	want := map[int]bool{ParamHitRate: true, ParamPhysDefFlat: true, ParamMagDefFlat: true}
	for _, c := range cs {
		if !want[c.Param] {
			t.Fatalf("unexpected write %+v", c)
		}
	}
	if cs := StatContributions(runsOf(code("cr", 5, 0)), 0, 0); len(cs) != 1 || cs[0].Param != ParamCritical {
		t.Fatalf("passive 'cr': %+v", cs)
	}
	cs = StatContributions(runsOf(code("odar", 5, 20)), 3, 2) // mask 4|1: physical, axis 1
	if len(cs) != 1 || cs[0].Param != ParamDefenderMult || cs[0].Slot != skillparam.SlotMult || cs[0].Value != -20 {
		t.Fatalf("odar %+v", cs)
	}
}

// TestParamTotals: EvaluateParam's (base + flat)(1 + pct/100) x mult.
func TestParamTotals(t *testing.T) {
	b := NewBooks(50)
	now := time.Now()
	b.Start(1, Spec{SkillID: 10, CasterID: 1, DuraMs: 60000, Stats: StatContributions(runsOf(code("defp", 100, 0, 0), code("defr", 10, 0)), 3, 2)}, now)
	tot := b.ParamTotals(1)[ParamPhysDefFlat]
	if got := tot.Apply(200); got != 330 {
		t.Fatalf("(200 + 100) x 1.1 = %v", got)
	}
	b.EndAll(1)
	if len(b.ParamTotals(1)) != 0 {
		t.Fatal("an ended buff still counts")
	}
}

func TestAbsorptionMaskDefaults(t *testing.T) {
	for _, tc := range []struct {
		mask int32
		bits int
	}{
		{0, 0}, {4, 3}, {8, 12}, {12, 15}, {1, 5}, {2, 10}, {3, 15}, {5, 1}, {6, 2}, {9, 4}, {10, 8}, {15, 15},
	} {
		cs := StatContributions(runsOf(code("odar", tc.mask, 25)), 3, 2)
		got := 0
		for _, c := range cs {
			if c.Param < ParamDefenderMult || c.Param > ParamDefenderMult+3 || c.Value != -25 {
				t.Fatalf("mask %d: %+v", tc.mask, c)
			}
			got |= 1 << (c.Param - ParamDefenderMult)
		}
		if got != tc.bits {
			t.Errorf("odar %d wrote %04b, want %04b", tc.mask, got, tc.bits)
		}
	}
}

// One hit can read both halves of a blessing while a new cast replaces it.
// Every snapshot must agree, including snapshots held across a recast.
func TestResistSnapshotDuringRecast(t *testing.T) {
	b := NewBooks(0)
	const owner = 4
	cast := func(prob int32) {
		runs := runsOf(code("real", 64, prob, 8), code("bgra", 1, prob))
		_, _, refused, _ := b.Start(owner, Spec{GroupID: 7, CasterID: 5, Level: 8, TargetRequired: true,
			Stats: StatContributions(runs, 3, 2), Resists: StateResists(runs)}, time.Unix(1, 0))
		if refused != NotRefused {
			t.Errorf("recast refused: %v", refused)
		}
	}
	cast(30)
	first, stats, _ := b.ResistSnapshot(owner)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 256; i++ {
			cast(40 + int32(i%2))
		}
	}()
	for i := 0; i < 256; i++ {
		rs, totals, _ := b.ResistSnapshot(owner)
		if len(rs) != 1 || rs[0].Prob != int(totals[ParamResistPercent].Flat) {
			t.Errorf("mixed snapshot: %+v and %+v", rs, totals)
			break
		}
	}
	<-done
	if len(first) != 1 || first[0].Prob != 30 || stats[ParamResistPercent].Flat != 30 {
		t.Fatalf("old snapshot changed: %v %v", first, stats)
	}
	b.EndAll(owner)
	if rs, totals, _ := b.ResistSnapshot(owner); rs != nil || totals != nil {
		t.Fatal("removed buff still contributes")
	}
}
