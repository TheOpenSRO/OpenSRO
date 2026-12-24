package session

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// The fortress's hammers and axes (round 1065), TypeID 3/1/6/16.

// mayWieldFortressWeapon reports a guild position the weapon's row allows (READ
// s:0x5251f1; the real rows: commander, deputy and military engineer).
func mayWieldFortressWeapon(ctx context.Context, characterID int64, item *refdata.Item) bool {
	g := guildOfCharacter(ctx, characterID)
	if g == nil {
		return false
	}
	for _, m := range g.Members {
		if m.CharacterID == characterID {
			return siege.MayUse(item.Param5, m.SiegeAuthority, characterID == g.LeaderID)
		}
	}
	return false
}

// fortressEuropean reports the race that picks a fortress weapon's basic attack.
func fortressEuropean(ctx context.Context, characterID int64) bool {
	rt := fortressRT.Load()
	if rt == nil || rt.chars == nil {
		return false
	}
	c, err := rt.chars.GetByID(ctx, characterID)
	return err == nil && c != nil && character.RaceOf(c.Gender) == character.RaceEurope
}
