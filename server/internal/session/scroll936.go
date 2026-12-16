package session

// Round 936 (scopedrules936.go, OURS): where a scroll's cast would arrive,
// for a scoped rule's "to".

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// castDest is where cast would take characterID if it ended now: the
// return point (a plain return scroll), the stored recall or death point,
// the map point, the thief den's gate, the add-on's party member or saved
// slot. ok is false when there is no such place (begin refuses it on its
// own).
func (s *ScrollCaster) castDest(ctx context.Context, characterID int64, cast *scrollCast) (ruleDest, bool) {
	var (
		bucket, frame string
		pos           world.Position
		ok            bool
	)
	switch cast.option {
	case 0:
		_, bucket, pos, frame = returnPointFor(ctx, s.chars, characterID)
		ok = true
	case ReverseOptionRecall, ReverseOptionDeath:
		kind := character.RecallPoint
		if cast.option == ReverseOptionDeath {
			kind = character.DeathPoint
		}
		p, found := s.storedPoint(ctx, characterID, kind)
		if !found {
			return ruleDest{}, false
		}
		_, bucket, pos, frame, ok = placeArrival(p.Region, p.X, p.Y, p.Z, p.WorldID)
	case ReverseOptionMap:
		p := cast.point
		_, bucket, pos, frame, ok = placeArrival(p.Region, float64(p.X), float64(p.Y), float64(p.Z), p.WorldID)
	case ScrollOptionThiefDen:
		p := cast.den
		_, bucket, pos, frame, ok = placeArrival(p.Region, float64(p.X), float64(p.Y), float64(p.Z), p.WorldID)
	case ReverseOptionParty, ReverseOptionSaved:
		p, found, _ := s.addOnPoint(ctx, characterID, cast.option, cast.target)
		if !found {
			return ruleDest{}, false
		}
		_, bucket, pos, frame, ok = placeArrival(p.Region, p.X, p.Y, p.Z, p.WorldID)
	}
	if !ok {
		return ruleDest{}, false
	}
	return destAt(bucket, frame, pos), true
}
