package session

// The imbue (round 785): an action-kind-3 row with Basic_Activity 1 and
// 'att' -- the China *_GIGONGTA_* Forces. EngageSkill files its record at
// book+0x1e4 and every action dispatched while it runs carries its row
// (0x59b480 -> ctx+0x78), skills and plain swings alike; Combat_ResolveDamage
// adds its damage per hit (0x58f28d..0x58f491, READ).
// docs/protocol/skill_attack.md "The imbue".

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
)

// isImbueRow reports whether ref is an imbue: kind 3, Activity 1, 'att'.
func isImbueRow(ref *refdata.Skill) bool {
	if ref == nil || ref.ActionKind != 3 || ref.Activity != 1 {
		return false
	}
	if ref.HasParams() {
		return ref.Runs().Has("att")
	}
	return ref.AttackPercent > 0
}

// imbueOf is characterID's running imbue row, nil for none: the row of an
// active record that is an imbue (one at a time, book+0x1e4; the recast
// rule's state byte 1 keeps two from running, round 636).
func imbueOf(characterID int64) *refdata.Skill {
	for _, r := range buffBooks.Active(characterID) {
		if row := rowOf(false, characterID, r.SkillID); isImbueRow(row) {
			return row
		}
	}
	return nil
}

// attValue is the row's 'att' value[i], 0 without it (or an old export).
func attValue(ref *refdata.Skill, i int) int {
	if ref == nil || !ref.HasParams() {
		return 0
	}
	return int(ref.Runs().Value("att", i))
}

// imbueTerms is what one cast needs to add its imbue to each hit.
type imbueTerms struct {
	row     *refdata.Skill
	mastery int // ClampMasteryPercent(MAAT(blow), MAAT(imbue))
	scale   int // the blow row's att value[4]
}

// imbueFor resolves the imbue that applies to a blow of blowRow, or nil:
// only a blow whose row carries a non-zero 'att' value[4] takes it
// (0x58f28d, READ). China rows carry value[4] = value[1]; most Europe rows 0.
func imbueFor(ctx context.Context, skills skill.Store, characterID int64, blowRow *refdata.Skill) *imbueTerms {
	scale := attValue(blowRow, 4)
	if scale == 0 {
		return nil
	}
	row := imbueOf(characterID)
	if row == nil {
		return nil
	}
	p1 := skillMasteryPercent(ctx, skills, characterID, blowRow)
	p2 := skillMasteryPercent(ctx, skills, characterID, row)
	return &imbueTerms{row: row, mastery: combat.ClampMasteryPercent(p1, p2), scale: scale}
}

// READ 0x58f93e..0x58fb39. The extra magical component rolls its own
// attack, sharing the primary blow's block decision and defense bypass.
// Its own type selects the attack bonuses, the original weapon class
// selects the defender's absorption (0x40e99b..0x40e9b1).
func (c *castContext) imbueHit(level int, parry float64, armor combat.Mitigation, unique, bypass bool, absorb, taken float64) (int, error) {
	it := c.imbue
	atk := combat.AttackType(attValue(it.row, 0))
	if !atk.Known() {
		atk = combat.AttackMagical
	}
	r := attackRoll{low: attValue(it.row, 2), high: attValue(it.row, 3), mastery: it.mastery}
	base, err := c.rollAttack(it.row, atk, r, level, parry)
	if err != nil {
		return 0, err
	}
	if bypass {
		armor = combat.Mitigation{}
	}
	// Neither a second block nor a magical critical can occur.
	mods := c.modifiers(true, unique, atk, absorb, taken)
	hit := resolveModifiedBlow(base, attValue(it.row, 1), armor.Percent, armor.Flat, 0, 0, c.level, level, c.casterID, 0, mods)
	return hit.Damage, nil
}

// The downed-target bonus applies separately before the final att[4]
// scaling. The integer conversion at 0x58fb21 truncates.
func (c *castContext) scaleImbue(dmg, down int) int {
	if down != 0 {
		dmg = dmg * down / 100
	}
	return dmg * c.imbue.scale / 100
}
