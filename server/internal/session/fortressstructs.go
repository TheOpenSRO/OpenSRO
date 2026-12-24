package session

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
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
	codeName string
	line     [4]float64 // where a gate shuts the way
	made     time.Time  // of its last upgrade
}

// single is its 0x3015 payload.
func (s *fortressStruct) single() []byte {
	if f := fortressStanding.Load(); f != nil {
		f.mu.Lock()
		defer f.mu.Unlock()
	}
	b := siege.AppendStruct(nil, &s.Struct, npcspawn.Record{RefID: s.refID, UID: s.uid, Region: s.place.Region,
		X: float32(s.place.X), Y: float32(s.place.Y), Z: float32(s.place.Z), Angle: s.place.Angle}, "")
	return append(b, 1)
}

type fortressField struct {
	hub      *world.Hub
	monsters *combat.Hub
	structs  []*fortressStruct
	objects  map[string]gameworld.FortressObject
	// worlds are the fortresses' worlds, whose regions are their ground.
	worlds map[int64]*gameworld.WorldRef
	// mu guards the structures' health and the battles.
	mu      sync.Mutex
	battles map[int64]*siege.Battle
	ranks   []siege.Rank // lowest first
	rewards []gameworld.FortressReward
	forge   []gameworld.FortressMade
	// lying is how many seconds each dead fighter has lain on the ground.
	lying map[int64]int
}

var fortressStanding atomic.Pointer[fortressField]

// StandFortresses stands every fortress's structures at their first level.
// Barricades and what nobody has built stay away.
func StandFortresses(hub *world.Hub, monsters *combat.Hub, ref *gameworld.Ref, logger *slog.Logger) {
	f := &fortressField{hub: hub, monsters: monsters, objects: ref.FortressObjects, battles: map[int64]*siege.Battle{}, worlds: map[int64]*gameworld.WorldRef{}, rewards: ref.FortressRewards, forge: ref.FortressForge}
	for _, r := range ref.FortressRanks {
		f.ranks = append(f.ranks, siege.Rank{Kills: r.Kills, Skill: r.Skill})
	}
	for _, d := range siege.Defs {
		if w := ref.WorldByCode(d.World); w != nil {
			f.worlds[d.ID] = w
		}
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
			s := &fortressStruct{fortress: d.ID, uid: fortressUIDBase + uint32(z.ID), refID: o.ID, codeName: o.Code,
				zone: bucket, pos: pos, place: z.Place, line: gateLine(bucket, z.Place),
				Struct: siege.Struct{ID: z.ID, Kind: kind, Level: level, HP: o.MaxHP, MaxHP: o.MaxHP}}
			f.structs = append(f.structs, s)
			monsters.SpawnStructure(combat.Monster{ID: int64(s.uid), Name: o.Code, CodeName: o.Code, RefObjID: int64(o.ID),
				Zone: bucket, X: pos.X, Y: pos.Y, Z: pos.Z, HasHeight: true, HP: o.MaxHP, MaxHP: o.MaxHP})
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
