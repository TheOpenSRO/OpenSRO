package combat

import "testing"

func TestDamageOrder999(t *testing.T) {
	// ((121 / 1.2 - 10.5) x 1.4) x 1.1 x 2 x 0.75 x 0.8.
	mods := HitModifiers{Power: 1.1, Balance: 0.75, Final: 0.8}
	got := ResolveModifiedBlow(121, 140, 20, 10.5, 100, 0, 1, 1, nil, nil, mods)
	if got.Damage != 166 || !got.Critical {
		t.Fatalf("fractional critical %+v", got)
	}
	// Apply skill % before the low-damage threshold, with the final
	// multiplier after it. A nil roll picks the upper endpoint.
	mods = HitModifiers{Power: 1, Balance: 1, Final: 0.5}
	if h := ResolveModifiedBlow(1000, 25, 0, 900, 0, 0, 1, 1, nil, nil, mods); h.Damage != 50 {
		t.Fatalf("floor %+v", h)
	}
	if h := ResolveModifiedBlow(1000, SkillPercentZero, 0, 0, 0, 0, 1, 1, nil, nil, mods); h.Damage != 1 {
		t.Fatalf("explicit floor %+v", h)
	}
}

func TestMonsterFinalDamage999(t *testing.T) {
	for _, tc := range []struct {
		party      bool
		rank, want int
	}{
		{false, 1, 21}, {true, 1, 27}, {true, 4, 40}, {false, 6, 31}, {false, 7, 37}, {true, 8, 27}, {true, 2, 21},
	} {
		if got := MonsterFinalDamage(21, tc.party, tc.rank); got != tc.want {
			t.Errorf("%+v got %d", tc, got)
		}
		if got := MonsterFinalDamage(0, tc.party, tc.rank); got != 0 {
			t.Fatal("blocked hit dealt damage")
		}
	}
}
