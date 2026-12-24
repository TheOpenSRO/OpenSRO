package combat

import "testing"

func TestStructureDamage1058(t *testing.T) {
	for weapon, want := range map[int]int{0: 1, 2: 300, 3: 270, 4: 522, 5: 470, 6: 126, 7: 436, 8: 660, 9: 251,
		10: 208, 11: 208, 12: 141, 13: 165, 14: 250, 15: 208, 16: 1000, 17: 1} {
		if got := StructureDamage(weapon, 1000); got != want {
			t.Errorf("weapon %d: %d, want %d", weapon, got, want)
		}
	}
	if !StructureRollIsMagical(14) || StructureRollIsMagical(16) || StructureRollIsMagical(0) {
		t.Error("which attack is rolled")
	}
}
