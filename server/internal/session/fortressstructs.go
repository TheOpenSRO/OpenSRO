package session

import (
	"log/slog"
	"strings"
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

// flagUIDBase numbers the flags, in the order they are put down.
const flagUIDBase = fortressUIDBase + 0x10000

func isFortressStructUID(uid uint32) bool {
	return uid >= fortressUIDBase && uid < fortressUIDBase+0x20000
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
	post     string     // its event zone
	event    string     // that in lower case, as the meshes name it
	line     [4]float64 // where a gate or a barricade shuts the way
	foot     *combat.Footprint
	made     time.Time // of its last upgrade
	// gone is a barricade nobody has built, and a flag taken away.
	gone bool
	// What a flag has beside: the time it goes and its guild's name. A
	// headquarters has the name too.
	until     time.Time
	guildName string
	// aura is the skill a flag or a headquarters keeps on its guild.
	aura *fortressAura
	// pulseAt is when a heart's or a tower's own skill works again.
	pulseAt time.Time
}

// single is its 0x3015 payload.
func (s *fortressStruct) single() []byte {
	if f := fortressStanding.Load(); f != nil {
		f.mu.Lock()
		defer f.mu.Unlock()
	}
	body := npcspawn.Record{RefID: s.refID, UID: s.uid, Region: s.place.Region,
		X: float32(s.place.X), Y: float32(s.place.Y), Z: float32(s.place.Z), Angle: s.place.Angle}
	if s.Kind == siege.Flag {
		return append(siege.AppendObject(nil, &s.Struct, body, s.guildName), 1)
	}
	return append(siege.AppendStruct(nil, &s.Struct, body, s.guildName), 1)
}

type fortressField struct {
	hub      *world.Hub
	monsters *combat.Hub
	structs  []*fortressStruct
	byEvent  map[string][]*fortressStruct // them by their event zone (fortressStruct.event)
	objects  map[string]gameworld.FortressObject
	// worlds are the fortresses' worlds, whose regions are their ground.
	worlds map[int64]*gameworld.WorldRef
	// flags stand where they were put (round 1064), guards are the called
	// ones, by monster id. nextFlag numbers the flags.
	flags    []*fortressStruct
	guards   map[int64]*fortressGuard
	nextFlag uint32
	// mu guards the structures' health, the battles and those.
	mu      sync.Mutex
	battles map[int64]*siege.Battle
	ranks   []siege.Rank // lowest first
	rewards []gameworld.FortressReward
	forge   []gameworld.FortressMade
	quests  siege.Quests
	// blessings by id, caves by fortress.
	blessings map[int64]siege.Blessing
	caves     map[int64]siege.Cave
	// mends are the repair kits at work, by who used them.
	mends map[int64]*mending
	// lying is how many seconds each dead fighter has lain on the ground.
	lying map[int64]int
	// kept is what keepWar stored last, by structure uid; keptHeart each heart's.
	kept      map[uint32]siege.Saved
	keptHeart map[int64]int64
	keptBuilt map[int64][]siege.Built
	keptAt    time.Time
	// clearances are the times people are sent off a ground (fortressentry.go).
	clearances []clearance
	// coming are those an entrance let in who are not on the ground yet, by
	// the order they asked in (fortressentry.go).
	coming   map[uint64]comer
	lastCome uint64
}

var fortressStanding atomic.Pointer[fortressField]

// StandFortresses stands every fortress's structures at their first level. A
// barricade's place is known, and stays empty until one is built.
func StandFortresses(hub *world.Hub, monsters *combat.Hub, ref *gameworld.Ref, logger *slog.Logger) {
	f := &fortressField{hub: hub, monsters: monsters, byEvent: map[string][]*fortressStruct{}, objects: ref.FortressObjects, battles: map[int64]*siege.Battle{}, guards: map[int64]*fortressGuard{}, worlds: map[int64]*gameworld.WorldRef{}, rewards: ref.FortressRewards, forge: ref.FortressForge,
		blessings: map[int64]siege.Blessing{}, caves: map[int64]siege.Cave{}}
	for _, b := range ref.FortressBlessings {
		f.blessings[b.ID] = siege.Blessing(b)
	}
	for _, c := range ref.FortressCaves {
		f.caves[c.Fortress] = siege.Cave(c)
	}
	for _, r := range ref.FortressRanks {
		f.ranks = append(f.ranks, siege.Rank{Kills: r.Kills, Skill: r.Skill})
	}
	f.quests.SetRewards(ref.FortressQuests)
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
			_, bucket, pos, _, ok := placeRegion(int(z.Place.Region), z.Place.X, z.Place.Y, z.Place.Z, false)
			if !ok {
				lost = append(lost, z.Zone)
				continue
			}
			level := 1
			if o.MaxHP == 0 {
				level = 0
			}
			s := &fortressStruct{fortress: d.ID, uid: fortressUIDBase + uint32(z.ID), refID: o.ID, codeName: o.Code, post: z.Zone, event: strings.ToLower(z.Zone),
				zone: bucket, pos: pos, place: z.Place, line: gateLine(bucket, z.Place), foot: footprintOf(bucket, z.Place, kind, o.Code),
				Struct: siege.Struct{ID: z.ID, Kind: kind, Level: level, HP: o.MaxHP, MaxHP: o.MaxHP}}
			f.structs = append(f.structs, s)
			f.byEvent[s.event] = append(f.byEvent[s.event], s)
			if kind == siege.Barricade {
				s.gone, s.Level, s.line = true, structLevel(o.Code), barricadeLine(bucket, z.Place, o.Code)
				continue
			}
			monsters.SpawnStructure(combat.Monster{ID: int64(s.uid), Name: o.Code, CodeName: o.Code, RefObjID: int64(o.ID),
				Zone: bucket, X: pos.X, Y: pos.Y, Z: pos.Z, HasHeight: true, HP: o.MaxHP, MaxHP: o.MaxHP, Footprint: s.foot})
			n++
		}
		logger.Info("fortress structures", "fortress", d.Code, "standing", n, "not_placed", lost)
	}
	fortressStanding.Store(f)
}

// standing is every structure and flag there is now. f.mu is held.
func (f *fortressField) standing() []*fortressStruct {
	out := make([]*fortressStruct, 0, len(f.structs)+len(f.flags))
	for _, s := range f.structs {
		if !s.gone {
			out = append(out, s)
		}
	}
	return append(out, f.flags...)
}

// standingStructs is the structures in hub's world, for the gates' window.
func standingStructs(hub *world.Hub) []doorView {
	f := fortressStanding.Load()
	if f == nil || f.hub != hub {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	all := f.standing()
	out := make([]doorView, len(all))
	for i, s := range all {
		out[i] = doorView{uid: s.uid, zone: s.zone, pos: s.pos, structure: s}
	}
	return out
}
