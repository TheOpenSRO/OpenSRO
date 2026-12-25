package session

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
)

// Whole-number views of the strike's terms, for the tests.

// attackerDamage resolves characterID's raw physical attack power from
// their equipped weapon (falling back to unarmedDamage if none), before
// the target's defense is subtracted.
// str is the attacker's Strength, which contributes a real term to both ends
// of the range (see below); passing 0 is safe and simply omits it.
func attackerDamage(ctx context.Context, characterID int64, str int, eq equipment.Store, items combat.ItemLookup) (int, error) {
	// A caller with no skill in hand is swinging a weapon, which is physical.
	// No defender, so no centre: the uniform roll, as before round 378.
	return attackerDamageOf(ctx, characterID, str, 0, eq, items, combat.AttackPhysical, 0, 0, 0)
}

// plainSwingOf is plainSwingFor on the weapon in hand.
func plainSwingOf(ctx context.Context, characterID int64, eq equipment.Store, items combat.ItemLookup) plainSwing {
	ref, _ := baseAttackOf(ctx, characterID, eq, items)
	return plainSwingFor(ref)
}

// applyPlayerTaken is a player defender's damage-taken factor on a whole blow.
func applyPlayerTaken(characterID int64, magical bool, dmg int) int {
	if dmg <= 0 {
		return dmg
	}
	return scaleMonsterHit(dmg, playerAbsorption(characterID, magical, 0)*statusFX.takenFactor(characterID))
}
