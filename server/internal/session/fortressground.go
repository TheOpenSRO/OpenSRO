package session

import (
	"context"
	"log/slog"
	"math"
	"math/rand/v2"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Who may stand in a fortress during its war, and where its dead come back
// (round 1058). READ s:0x601170, s:0x601700: a war's start sends everybody out
// who is on no side, an attacker comes back at one of the fortress's gate
// points and a defender inside. OURS: the original's fortress is a world of its
// own with an entrance; here it is ground anybody can walk onto, so the rule is
// asked every second.

// fortressAt is the fortress on whose ground pos is, 0 for none.
func (f *fortressField) fortressAt(zone string, pos world.Position) int64 {
	region, _, _ := regionLocalOf(zone, pos)
	for id, w := range f.worlds {
		if w.HasRegion(region) {
			return id
		}
	}
	return 0
}

// sideIn is the side of a character in the battle over a fortress; fighting is
// false when there is none.
func (f *fortressField) sideIn(ctx context.Context, fortress, characterID int64) (side siege.Side, fighting bool) {
	f.mu.Lock()
	fighting = f.battles[fortress] != nil
	f.mu.Unlock()
	if !fighting {
		return siege.Outsider, false
	}
	var guildID int64
	if g := guildOfCharacter(ctx, characterID); g != nil {
		guildID = g.ID
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.battles[fortress]
	if b == nil {
		return siege.Outsider, false
	}
	return b.SideOf(guildID), true
}

// sendOutsidersOut returns everybody on a fighting fortress's ground who is on
// no side there to its return point. The dead are left to their own return.
func sendOutsidersOut(ctx context.Context, deps RegenDeps) {
	f, rt := fortressStanding.Load(), fortressRT.Load()
	if f == nil || rt == nil {
		return
	}
	f.mu.Lock()
	quiet := len(f.battles) == 0
	f.mu.Unlock()
	if quiet {
		return
	}
	for _, e := range f.hub.AllEntities() {
		if e.Session == nil || e.Life == world.LifeDead || arrivalHeld(e.CharacterID) {
			continue
		}
		fortress := f.fortressAt(e.Zone, e.Pos)
		if fortress == 0 {
			continue
		}
		if side, fighting := f.sideIn(ctx, fortress, e.CharacterID); !fighting || side != siege.Outsider {
			continue
		}
		if _, err := warpHome(ctx, e.Session, deps.Equipment, rt.chars, f.hub, deps.Berserk, "fortress war: no part in it"); err != nil {
			slog.Warn("fortress: sending an outsider out", "character_id", e.CharacterID, "err", err)
			continue
		}
		slog.Info("fortress: outsider sent out", "fortress", fortress, "character_id", e.CharacterID)
	}
}

// fortressReturn is where a fighter that died on a fortress's ground comes
// back; false for anybody else.
func fortressReturn(ctx context.Context, e world.Entity) (arrivalPlace, bool) {
	f := fortressStanding.Load()
	if f == nil {
		return arrivalPlace{}, false
	}
	fortress := f.fortressAt(e.Zone, e.Pos)
	if fortress == 0 {
		return arrivalPlace{}, false
	}
	side, _ := f.sideIn(ctx, fortress, e.CharacterID)
	switch side {
	case siege.Defender:
		return f.besideHeart(fortress)
	case siege.Attacker:
		if at, ok := f.atCamp(ctx, fortress, e.CharacterID); ok {
			return at, true
		}
		return f.atGate(fortress)
	}
	return arrivalPlace{}, false
}

// heartDistance is how far from the heart a defender comes back. OURS.
const heartDistance = 80.0

func (f *fortressField) besideHeart(fortress int64) (arrivalPlace, bool) {
	for _, s := range f.structs {
		if s.fortress == fortress && s.Kind == siege.Heart {
			return s.beside()
		}
	}
	return arrivalPlace{}, false
}

// beside is a place round a structure, at a random angle.
func (s *fortressStruct) beside() (arrivalPlace, bool) {
	zone, bucket, pos, frame, ok := placeRegion(int(s.place.Region), s.place.X, s.place.Y, s.place.Z, false)
	a := rand.Float64() * 2 * math.Pi
	pos.X, pos.Z = pos.X+heartDistance*math.Cos(a), pos.Z+heartDistance*math.Sin(a)
	return arrivalPlace{zone, bucket, pos, frame}, ok
}

// atCamp is beside the headquarters of the character's own guild (READ
// s:0x61faf0), false without one.
func (f *fortressField) atCamp(ctx context.Context, fortress, characterID int64) (arrivalPlace, bool) {
	g := guildOfCharacter(ctx, characterID)
	if g == nil {
		return arrivalPlace{}, false
	}
	f.mu.Lock()
	camp := f.campOf(fortress, g.ID)
	f.mu.Unlock()
	if camp == nil {
		return arrivalPlace{}, false
	}
	return camp.beside()
}

// fortressGate is in the code of a fortress's gate points.
const fortressGate = "_FORT_GATE"

func (f *fortressField) atGate(fortress int64) (arrivalPlace, bool) {
	network, w := recallNetwork.Load(), f.worlds[fortress]
	if network == nil || w == nil {
		return arrivalPlace{}, false
	}
	gates := network.PointsOfWorld(int(w.ID), fortressGate)
	if len(gates) == 0 {
		return arrivalPlace{}, false
	}
	zone, bucket, pos, frame, ok := teleportArrival(gates[rand.IntN(len(gates))])
	return arrivalPlace{zone, bucket, pos, frame}, ok
}
