package session

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
)

// OURS: only paired field rotations carry this gate. Compare permanent
// stats so changing a weapon, pet, buff or attack type cannot bypass it.
// An evenly split character qualifies for either side.
func uniqueBuildAllows(characterID int64, m combat.Monster) bool {
	if m.UniqueBuild == combat.UniqueAny {
		return true
	}
	str, intel, ok := character.BaseStats(characterID)
	return ok && (m.UniqueBuild == combat.UniqueSTR && str >= intel || m.UniqueBuild == combat.UniqueINT && intel >= str)
}

func uniqueBuildRefusal(m combat.Monster) string {
	if m.UniqueBuild == combat.UniqueSTR {
		return "This unique requires STR at least as high as INT."
	}
	return "This unique requires INT at least as high as STR."
}
