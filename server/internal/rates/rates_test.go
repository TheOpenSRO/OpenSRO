package rates

import (
	"math"
	"strconv"
	"testing"
)

// TestResolveMatchesTheEngineShape walks the three steps the config loader
// takes: percentage/100, floor at 1.0, clamp at the cap.
func TestResolveMatchesTheEngineShape(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		cap  float64
		want float64
	}{
		{"unset is 1x", "", MaxRatio, 1.0},
		{"100 is exactly 1x -- the setting is a percentage", "100", MaxRatio, 1.0},
		{"150 is 1.5x", "150", MaxRatio, 1.5},
		{"250, the engine's own exp cap, is 2.5x", "250", MaxRatio, 2.5},
		{"past the engine's cap is honoured since round 904", "1000", MaxRatio, 10},
		{"10000 is 100x", "10000", MaxRatio, 100},
		{"100000 hits OpenSRO's cap exactly", "100000", MaxRatio, MaxRatio},
		{"above the cap is clamped, not rejected", "999999", MaxRatio, MaxRatio},
		{"the hwan cap is the engine's", "9999", MaxHwanGainFactor, 10.0},

		// The floor is the engine's "system default" branch, not input
		// validation: anything under 1x becomes 1x rather than being honoured.
		{"below 1x falls back to the default", "50", MaxRatio, 1.0},
		{"zero falls back", "0", MaxRatio, 1.0},
		{"negative falls back", "-500", MaxRatio, 1.0},
		{"99 is still below 1x", "99", MaxRatio, 1.0},

		// atol yields 0 for nonsense, and 0/100 is below the floor.
		{"nonsense falls back", "fast", MaxRatio, 1.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Resolve(tc.raw, tc.cap); math.Abs(got-tc.want) > 1e-9 {
				t.Errorf("Resolve(%q, %v) = %v, want %v", tc.raw, tc.cap, got, tc.want)
			}
		})
	}
}

// TestRatesCannotGoBelowOne is the property worth stating on its own: the
// engine has no way to express a slower-than-retail server, so neither does
// this. A future change that lets a 0.5x rate through breaks it here.
func TestRatesCannotGoBelowOne(t *testing.T) {
	for _, c := range []float64{MaxRatio, MaxHwanGainFactor} {
		for n := -1000; n <= 20000; n += 7 {
			got := Resolve(strconv.Itoa(n), c)
			if got < MinRatio {
				t.Fatalf("Resolve(%d, %v) = %v, below the floor %v", n, c, got, MinRatio)
			}
			if got > c {
				t.Fatalf("Resolve(%d, %v) = %v, above the cap", n, c, got)
			}
		}
	}
}

// TestEngineCapsAreRecorded keeps the READ ceilings: the raise is OpenSRO's
// and the engine's numbers stay on record next to it.
func TestEngineCapsAreRecorded(t *testing.T) {
	if EngineMaxExpRatio != 2.5 || EngineMaxPartyExpRatio != 2.5 || EngineMaxDropItemRatio != 3.0 ||
		EngineMaxGoldRatio != 2.5 || EngineMaxHwanGainFactor != 10.0 {
		t.Fatal("the engine's caps changed")
	}
	for _, c := range []float64{EngineMaxExpRatio, EngineMaxPartyExpRatio, EngineMaxDropItemRatio, EngineMaxGoldRatio} {
		if MaxRatio < c {
			t.Fatalf("MaxRatio %v is below an engine cap %v: a setting that worked before would be cut", MaxRatio, c)
		}
	}
}

// TestMaxRatioCannotOverflow is the bound's reason: the largest kill reward
// the reference tables can hold (an int32) times MaxRatio stays an exact
// float64 integer and far inside int64, so the rate step's arithmetic
// (leveldata.ApplyRateBonusSP, the gold multiply) cannot wrap or round.
func TestMaxRatioCannotOverflow(t *testing.T) {
	const biggest = float64(math.MaxInt32)
	p := biggest * MaxRatio
	if p >= 1<<53 {
		t.Fatalf("%v x %v = %v is past float64's exact integers", biggest, MaxRatio, p)
	}
	if p >= math.MaxInt64/2 {
		t.Fatalf("%v x %v = %v is near int64's limit", biggest, MaxRatio, p)
	}
	if float32(MaxRatio) != MaxRatio {
		t.Fatalf("MaxRatio %v is not exact as the engine's float32", MaxRatio)
	}
}

// TestExpForPicksOneKnob covers the selection recovered from
// GObjPC_ReceiveKillReward: the engine takes ExpRatio OR ExpRatioParty by party
// membership. It never multiplies them, which is the mistake this guards.
func TestExpForPicksOneKnob(t *testing.T) {
	r := Rates{Exp: 1.5, PartyExp: 2.0}
	if got := r.ExpFor(false); got != 1.5 {
		t.Errorf("solo: got %v, want the ExpRatio 1.5", got)
	}
	if got := r.ExpFor(true); got != 2.0 {
		t.Errorf("in a party: got %v, want the ExpRatioParty 2.0", got)
	}
	// If the two were ever multiplied this would be 3.0.
	if got := r.ExpFor(true); got == r.Exp*r.PartyExp {
		t.Error("the two exp knobs must not be multiplied together")
	}
}

// TestSPFollowsExpUnlessSet: unset SP knobs are the engine's coupling, exactly;
// a set one replaces it for its case only.
func TestSPFollowsExpUnlessSet(t *testing.T) {
	r := Rates{Exp: 1.5, PartyExp: 2.0}
	if r.SPFor(false) != 1.5 || r.SPFor(true) != 2.0 {
		t.Fatalf("unset SP: got %v / %v, want the EXP knobs 1.5 / 2.0", r.SPFor(false), r.SPFor(true))
	}
	r.SP = 3
	if r.SPFor(false) != 3 || r.SPFor(true) != 2.0 {
		t.Fatalf("solo SP set: got %v / %v, want 3 / 2.0", r.SPFor(false), r.SPFor(true))
	}
	r.PartySP = 4
	if r.SPFor(true) != 4 {
		t.Fatalf("party SP set: got %v, want 4", r.SPFor(true))
	}
}

// TestFromRawSPUnsetFollows: the SP variables unset resolve to 0 (follow),
// set ones as any knob, below 100 included (1x).
func TestFromRawSPUnsetFollows(t *testing.T) {
	r := FromRaw("200", "300", "", "", "", "", "")
	if r.SP != 0 || r.PartySP != 0 || r.SPFor(false) != 2 || r.SPFor(true) != 3 {
		t.Fatalf("unset SP: %+v", r)
	}
	r = FromRaw("200", "300", "500", "50", "", "", "")
	if r.SP != 5 || r.PartySP != 1 {
		t.Fatalf("set SP: %+v", r)
	}
}

// TestDefaultIsEverythingAtOne pins the engine's pre-config state: the globals
// are statically initialised to 1.0f before any setting is read.
func TestDefaultIsEverythingAtOne(t *testing.T) {
	d := Default()
	for name, v := range map[string]float64{
		"Exp": d.Exp, "PartyExp": d.PartyExp, "DropItem": d.DropItem,
		"Gold": d.Gold, "HwanGain": d.HwanGain,
	} {
		if v != 1 {
			t.Errorf("Default().%s = %v, want 1", name, v)
		}
	}
	if d.ExpFor(false) != 1 || d.ExpFor(true) != 1 || d.SPFor(false) != 1 || d.SPFor(true) != 1 {
		t.Error("the default must be 1x whether or not the character is partied")
	}
	if FromRaw("", "", "", "", "", "", "") != d {
		t.Error("nothing set must resolve to the default")
	}
}
