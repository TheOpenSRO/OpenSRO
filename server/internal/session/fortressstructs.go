package session

import (
	"log/slog"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The fortresses' structures in the world (round 1058, docs/protocol/siege.md,
// "The battle"). They stand in the open world, where the fortresses' NPCs and
// gates are too. OURS: the original has a game world for each fortress.

// fortressUIDBase numbers them by their zone (OURS range, above the gates').
const fortressUIDBase uint32 = 0x7d800000

func isFortressStructUID(uid uint32) bool {
	return uid >= fortressUIDBase && uid < fortressUIDBase+0x10000
}

// fortressStruct is one structure and where it stands.
type fortressStruct struct {
	siege.Struct
	fortress int64
	uid      uint32
	refID    uint32
	zone     string
	pos      world.Position
	place    gameworld.ZonePlace
}

// single is its 0x3015 payload.
func (s *fortressStruct) single() []byte {
	b := siege.AppendStruct(nil, &s.Struct, npcspawn.Record{RefID: s.refID, UID: s.uid, Region: s.place.Region,
		X: float32(s.place.X), Y: float32(s.place.Y), Z: float32(s.place.Z), Angle: s.place.Angle}, "")
	return append(b, 1)
}

type fortressField struct {
	hub     *world.Hub
	structs []*fortressStruct
}

var fortressStanding atomic.Pointer[fortressField]

// StandFortresses stands every fortress's structures at their first level.
// Barricades and what nobody has built stay away.
func StandFortresses(hub *world.Hub, ref *gameworld.Ref, logger *slog.Logger) {
	f := &fortressField{hub: hub}
	for _, d := range siege.Defs {
		zones, lost := ref.FortressZones(d.World)
		n := 0
		for _, z := range zones {
			o, ok := ref.FortressObjects[z.Structure()]
			kind := siege.StructKind(o.Kind)
			if !ok {
				lost = append(lost, z.Zone)
				continue
			}
			if kind == siege.Barricade {
				continue
			}
			_, bucket, pos, _, ok := placeRegion(int(z.Place.Region), z.Place.X, z.Place.Y, z.Place.Z, false)
			if !ok {
				lost = append(lost, z.Zone)
				continue
			}
			level := 1
			if o.MaxHP == 0 {
				level = 0
			}
			f.structs = append(f.structs, &fortressStruct{fortress: d.ID, uid: fortressUIDBase + uint32(z.ID), refID: o.ID,
				zone: bucket, pos: pos, place: z.Place,
				Struct: siege.Struct{ID: z.ID, Kind: kind, Level: level, HP: o.MaxHP, MaxHP: o.MaxHP}})
			n++
		}
		logger.Info("fortress structures", "fortress", d.Code, "standing", n, "not_placed", lost)
	}
	fortressStanding.Store(f)
}

// standingStructs is the structures in hub's world, for the gates' window.
func standingStructs(hub *world.Hub) []doorView {
	f := fortressStanding.Load()
	if f == nil || f.hub != hub {
		return nil
	}
	out := make([]doorView, len(f.structs))
	for i, s := range f.structs {
		out[i] = doorView{uid: s.uid, zone: s.zone, pos: s.pos, structure: s}
	}
	return out
}
