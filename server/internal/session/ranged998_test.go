package session

import (
	"context"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"testing"
)

// A physical ranged absorption passive must reduce bow attacks, not
// ordinary melee attacks or ranged spells.
func TestRanged998Absorption(t *testing.T) {
	z, d := defenseWorld(t)
	actor, _ := d.hub.EntityByCharacterID(z.bramChar)
	defender, _ := d.hub.EntityByCharacterID(z.ariaChar)
	target := pvpTarget{owner: defender, char: defender.CharacterID}
	hit := func(mask combat.AttackType) int {
		t.Helper()
		hits, err := pvpStrike(context.Background(), d, actor, &refdata.Skill{ID: 998771}, skillBlowTerms{damageBonus: 1000, damagePercent: 100, hits: 1, attackType: mask}, target)
		if err != nil || len(hits) != 1 || hits[0].damage < 1 {
			t.Fatalf("attack %d: %+v %v", mask, hits, err)
		}
		return hits[0].damage
	}
	melee, ranged, spell := hit(5), hit(6), hit(10)
	defenseRecord(t, 998772, target.char, target.char, run("odar", 6, 50))
	if got := hit(6); got != ranged/2 {
		t.Errorf("ranged hit %d after absorption, want %d", got, ranged/2)
	}
	if hit(5) != melee || hit(10) != spell {
		t.Error("melee or spell was absorbed")
	}
}
