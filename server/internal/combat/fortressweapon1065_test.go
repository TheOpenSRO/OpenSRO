package combat

import "testing"

func TestFortressWeaponAttack1065(t *testing.T) {
	for european, want := range map[bool]string{false: "SKILL_CH_FORTRESSWEAPON", true: "SKILL_EU_FORTRESSWEAPON"} {
		if got := BaseAttackCode(BaseAttackType(FortressWeaponTypeID4, european)); got != want {
			t.Errorf("european %v: %q, want %q", european, got, want)
		}
	}
	if BaseAttackType(4, true) != 4 {
		t.Error("another weapon's attack does not go by race")
	}
}
