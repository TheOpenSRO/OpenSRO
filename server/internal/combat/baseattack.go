package combat

// The plain swing is a SKILL in the real game: every weapon type has one
// `_BASE_01` row in skilldata, and the SERVER picks it by the weapon's
// TypeID4 from a table it builds at load -- SkillGlobal::PostLoadSkillTable
// (0x005893e0, SkillGlobal.cpp) matches every row's Basic_Code against the
// literals below and stores the id at g_DefaultAttackSkillByTID4[TypeID4]
// (0xc82638); SkillBook::DefaultAttackSkillIDForWeaponTID (0x0059e650) reads
// it back, treating no weapon as TypeID4 1. Round 255 derived the same map
// from the rows' ReqCast_Weapon1 bytes; round 256 read the engine's own
// table, and the two agree row for row (docs/protocol/auto_command.md). The
// attack tick re-resolves it before every swing, and its ReuseDelay is the
// attack cadence -- read from the retail table 2026-09-19 (round 255):
//
//	SKILL_PUNCH_01              (1)  1500 ms      SKILL_EU_TSWORD_BASE_01    (8)  2000 ms
//	SKILL_CH_SWORD_BASE_01    (2,3)  1200 ms      SKILL_EU_AXE_BASE_01       (9)  1500 ms
//	SKILL_CH_SPEAR_BASE_01    (4,5)  1166 ms      SKILL_EU_WAND_WARLOCK_BASE (10) 1666 ms
//	SKILL_CH_BOW_BASE_01        (6)   840 ms      SKILL_EU_STAFF_BASE_01     (11) 1666 ms
//	SKILL_EU_SWORD_BASE_01      (7)  1333 ms      SKILL_EU_CROSSBOW_BASE_01  (12) 1333 ms
//	SKILL_EU_DAGGER_BASE_01    (13)  1000 ms      SKILL_EU_HARP_BASE_01      (14) 2000 ms
//	SKILL_EU_WAND_CLERIC_BASE  (15)  1666 ms
//
// Basic_Code identifies an attack across catalogs. Legacy numbers only
// apply when the store lacks skill codes.
var baseAttacks = [...]struct {
	legacy int64
	code   string
}{
	1:  {1, "SKILL_PUNCH_01"},
	2:  {2, "SKILL_CH_SWORD_BASE_01"},
	3:  {2, "SKILL_CH_SWORD_BASE_01"},
	4:  {40, "SKILL_CH_SPEAR_BASE_01"},
	5:  {40, "SKILL_CH_SPEAR_BASE_01"},
	6:  {70, "SKILL_CH_BOW_BASE_01"},
	7:  {8419, "SKILL_EU_SWORD_BASE_01"},
	8:  {8420, "SKILL_EU_TSWORD_BASE_01"},
	9:  {8421, "SKILL_EU_AXE_BASE_01"},
	10: {10625, "SKILL_EU_WAND_WARLOCK_BASE_01"},
	11: {9944, "SKILL_EU_STAFF_BASE_01"},
	12: {9354, "SKILL_EU_CROSSBOW_BASE_01"},
	13: {9355, "SKILL_EU_DAGGER_BASE_01"},
	14: {11162, "SKILL_EU_HARP_BASE_01"},
	15: {11526, "SKILL_EU_WAND_CLERIC_BASE_01"},
	// A fortress weapon's is its wielder's race's (READ 0x59e6cc).
	FortressWeaponTypeID4:     {21228, "SKILL_CH_FORTRESSWEAPON"},
	fortressWeaponOfEuropeans: {21229, "SKILL_EU_FORTRESSWEAPON"},
}

const fortressWeaponOfEuropeans = FortressWeaponTypeID4 + 1

// BaseAttackType is typeID4 for the two functions below: a fortress weapon in
// a European's hands has an entry of its own.
func BaseAttackType(typeID4 int, european bool) int {
	if typeID4 == FortressWeaponTypeID4 && european {
		return fortressWeaponOfEuropeans
	}
	return typeID4
}

// BaseAttackSkillFor returns the legacy number for an uncoded table.
func BaseAttackSkillFor(typeID4 int) int64 {
	if typeID4 < 1 || typeID4 >= len(baseAttacks) {
		return 0
	}
	return baseAttacks[typeID4].legacy
}

// BaseAttackCode is the weapon's default attack key in the active catalog.
func BaseAttackCode(typeID4 int) string {
	if typeID4 < 1 || typeID4 >= len(baseAttacks) {
		return ""
	}
	return baseAttacks[typeID4].code
}

// IsBaseAttack rejects a recycled numeric ID when a code is present.
func IsBaseAttack(id int64, code string) bool {
	for _, entry := range baseAttacks[1:] {
		if code == entry.code || (code == "" && id == entry.legacy) {
			return true
		}
	}
	return false
}

// BareHandTypeID4 is the weapon type the engine reports for an empty hand:
// DefaultAttackSkillIDForWeaponTID maps a TID4 of 0 to 1 (0x800 >> 11), the
// slot SKILL_PUNCH_01 was stored in.
const BareHandTypeID4 = 1
