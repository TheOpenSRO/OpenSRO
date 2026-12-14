package combat

// SkillKnock is what a monster's attack skill can do to the player it lands
// on besides its damage (round 894, session/monsterknock.go): the row's 'ko'
// and 'kb' params, its 'da' and its ActionDuration. Filled from the skill
// row's Param block where a species' skills are built (species.RefdataLookup,
// cmd/server's unique.go); the zero value knocks nothing.
//
// READ (SR_GameServer.exe, Combat_ResolveDamage s:0x58e5f0, the rolls at
// s:0x58fef0..0x590350): the same rolls as a player's skill on a monster
// (session/skillknock.go) -- any attacker, any target.
type SkillKnock struct {
	// KO is 'ko' [level, chance base]: the knockdown's chance is
	// min(75, round(KO[1] x 2 KO[0] / (targetLevel + KO[0]))) % (FUN_0040fcb0).
	KO    [2]int
	HasKO bool
	// KB is 'kb' [chance %, distance]: the knockback's flat chance and how far
	// it pushes.
	KB    [2]int
	HasKB bool
	// Da is 'da' value[0] (skill+0x240): a skill without it (0) cannot be used
	// on a knocked-down target (FUN_0058d7a0 answers 0x3006, READ), and one
	// with it lands that percentage on one.
	Da int
	// ActionDurationMs is the row's ActionDuration (skilldata col 9): a
	// knockdown holds its target KO_RecoverTime + this + 500 ms (READ).
	ActionDurationMs int
}

// Knocks reports whether the skill can knock its target at all.
func (k SkillKnock) Knocks() bool { return k.HasKO || k.HasKB }
