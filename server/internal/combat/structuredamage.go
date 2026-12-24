package combat

import "math"

// Round 1058: a blow at a fortress's structure or flag (KindStructure), READ
// s:0x40f990: the weapon's own roll, no defence, times a factor by the
// weapon's TypeID4. Staffs, rods and the harp roll their magical attack.

type structureFactor struct {
	factor  float64
	magical bool
}

var structureFactors = map[int]structureFactor{
	2:                     {0.3, false},
	3:                     {0.9 * 0.3, false},
	4:                     {0.9 * 0.58, false},
	5:                     {0.9 * 0.9 * 0.58, false},
	6:                     {0.3 * 0.42, false},
	7:                     {0.66 * 0.66, false},
	8:                     {0.66, false},
	9:                     {0.66 * 0.38, false},
	10:                    {0.5 * 0.5 * 0.83, true},
	11:                    {0.5 * 0.5 * 0.83, true},
	12:                    {0.47 * 0.3, false},
	13:                    {0.66 * 0.25, false},
	14:                    {0.5 * 0.5, true},
	15:                    {0.5 * 0.5 * 0.83, true},
	FortressWeaponTypeID4: {1, false},
}

// StructureRollIsMagical reports which attack the weapon rolls at a structure.
func StructureRollIsMagical(weaponTypeID4 int) bool { return structureFactors[weaponTypeID4].magical }

// StructureDamage is one hit's damage for the weapon's roll; without a weapon
// it is 1.
func StructureDamage(weaponTypeID4, roll int) int {
	f, ok := structureFactors[weaponTypeID4]
	if !ok {
		return 1
	}
	return int(math.RoundToEven(float64(roll) * f.factor))
}
