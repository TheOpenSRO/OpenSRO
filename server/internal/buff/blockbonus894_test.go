package buff

import "testing"

// Round 894: SelectParamByDamageType_136_139 (s:0x410c20, READ) picks ONE
// param -- physical before magical, axis 1 before axis 2 -- and nothing for
// a mask naming no damage bit or no axis bit.
func TestRound894BlockBonusParamSelectsOne(t *testing.T) {
	for _, c := range []struct {
		mask int32
		want int
		ok   bool
	}{
		{4 | 1, 136, true},
		{4 | 2, 137, true},
		{8 | 1, 138, true},
		{8 | 2, 139, true},
		{4 | 8 | 2, 137, true}, // physical first
		{4 | 1 | 2, 136, true}, // axis 1 first
		{4, 0, false},
		{8, 0, false},
		{1, 0, false},
		{0, 0, false},
	} {
		got, ok := BlockBonusParam(c.mask)
		if got != c.want || ok != c.ok {
			t.Errorf("mask %#x: %d %v, want %d %v", c.mask, got, ok, c.want, c.ok)
		}
	}
}
