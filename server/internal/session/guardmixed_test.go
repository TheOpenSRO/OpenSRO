package session

import "testing"

func TestGuardMixedComponents(t *testing.T) {
	// The area share changed the total. Each link still uses the
	// unscaled component, and the party divides what remains only once.
	v := response{
		physical: protectedShare{percent: 30},
		magical:  protectedShare{percent: 40},
		reflect:  []int32{100, 20, 70, 150},
		divide:   50, party: make([]protectedShare, 2),
	}
	got := v.hitParts(75, 101, 59)
	if got != 11 || v.physical.amount != 30 || v.magical.amount != 23 ||
		v.reflected != 61 || v.party[0].amount != 5 || v.party[1].amount != 5 {
		t.Fatalf("damage %d, response %+v", got, v)
	}
	v = response{physical: protectedShare{percent: 30}, magical: protectedShare{percent: 40}}
	if got := v.hitParts(32, 101, 59); got != 0 || v.physical.amount != 30 || v.magical.amount != 2 {
		t.Fatalf("redirect exceeded reduced damage: %d %+v", got, v)
	}
	v = response{physical: protectedShare{percent: 100}, magical: protectedShare{percent: 100}}
	if got := v.hitParts(198, 101, 59); got != 0 || v.physical.amount+v.magical.amount != 198 {
		t.Fatalf("full guard must take exactly the total: %d %+v", got, v)
	}
}

func TestLifeDrainAreaCapBoundary(t *testing.T) {
	c := &castContext{level: 110, row: lifeDrainRow()}
	for hp, want := range map[int]int{38: 24, 37: 24, 36: 36, 0: 0} {
		if got, ok := c.drainDamage(110, hp, 65); !ok || got != want {
			t.Fatalf("target HP %d, got %d, want %d", hp, got, want)
		}
	}
}
