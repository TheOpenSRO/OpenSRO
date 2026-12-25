package session

import (
	"log/slog"
	"math"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1103: the event NPCs stand in the towns while their event's
// decorations are on (seasonal_decorations, its switch and its schedule).
//
// The archive holds their bodies, names and greetings; neither npcpos nor a
// nest places any of them, so where they stand is OURS: Santa So-Ok in Event
// So-Ok's place in every town (the same person in her Christmas dress, whose
// stand is a dance), the others beside her. The text of the carnival names a
// manager "in each town" (UIIT_MSG_CH_EVENT_CLOWN_START); which of the two
// stands where, and that the carnival is the summer's, is INFERRED from
// their codes and from object_festival_summer.bsr.

// eventNPCSeat is one event NPC by Event So-Ok's stand.
type eventNPCSeat struct {
	season string
	code   string
	// name is sent with the NPC when the archive has no English one (OURS).
	name string
	// replaces: it stands in So-Ok's place and answers as her. Else side is
	// how far to her left it stands.
	replaces bool
	side     float64
	// towns limits it: east, west, or Jangan only.
	towns func(region uint16) bool
}

func eastTown(region uint16) bool   { return region&0xff >= 120 }
func westTown(region uint16) bool   { return region&0xff < 120 }
func janganTown(region uint16) bool { return region == 25000 }

var eventNPCSeats = []eventNPCSeat{
	{season: "christmas", code: "NPC_CH_EVENT_SANTA_KISAENG1", replaces: true},
	{season: "summer", code: "NPC_CH_EVENT_CLOWN", side: 18, towns: eastTown},
	{season: "summer", code: "NPC_EU_EVENT_CARNIVAL", side: 18, towns: westTown},
	{season: "newyear", code: "NPC_CH_EVENT_GRANDFATHER", name: "Grandfather", side: 18, towns: janganTown},
	{season: "newyear", code: "NPC_CH_EVENT_GRANDMOTHER", name: "Grandmother", side: 32, towns: janganTown},
	{season: "newyear", code: "NPC_CH_EVENT_CHILD", name: "Child", side: -18, towns: janganTown},
	{season: "newyear", code: "NPC_CH_EVENT_YUTNORI", name: "Yutnori Player", side: 46, towns: janganTown},
}

// eventNPC is one seat filled: the NPC and, for one that stands in another's
// place, that NPC's unique id.
type eventNPC struct {
	season   byte
	npc      npcspawn.NPC
	replaces uint32
}

var eventNPCs struct {
	mu   sync.Mutex
	list []eventNPC
	// shown is the seasons whose NPCs stand now; away the placements of the
	// NPCs whose place is taken.
	shown byte
	away  map[uint32][]npcPlacement
}

// InstallEventNPCs fills the seats by the placed npcs' Event So-Oks. refs
// names an NPC code's reference id; a code it does not know is left out. The
// unique ids follow npcs'. It returns how many there are.
func InstallEventNPCs(npcs []npcspawn.NPC, refs func(code string) (int64, bool), logger *slog.Logger) int {
	uid := npcspawn.UIDBase
	for _, n := range npcs {
		uid = max(uid, n.UID+1)
	}
	var list []eventNPC
	for _, seat := range eventNPCSeats {
		id, ok := refs(seat.code)
		if !ok {
			logger.Info("event NPC: not in the NPC table", "code", seat.code)
			continue
		}
		for _, at := range npcs {
			if at.Code != ctfManager || seat.towns != nil && !seat.towns(at.Region) {
				continue
			}
			n := at
			n.RefID, n.UID = uint32(id), uid
			uid++
			e := eventNPC{season: settings.SeasonBit(seat.season)}
			if seat.replaces {
				// Her code stays: what she answers for is asked by it.
				e.replaces = at.UID
			} else {
				a := npcspawn.NestRadians(at.Angle)
				n.X += float32(math.Sin(a) * seat.side)
				n.Z -= float32(math.Cos(a) * seat.side)
				n.Code, n.Shop, n.Fortress = seat.code, false, ""
				n.Flags, n.Interact = 0, nil
			}
			if seat.name != "" {
				n.Flags |= npcspawn.FlagName
				n.Name = seat.name
			}
			e.npc = n
			list = append(list, e)
		}
	}
	eventNPCs.mu.Lock()
	eventNPCs.list, eventNPCs.shown, eventNPCs.away = list, 0, map[uint32][]npcPlacement{}
	eventNPCs.mu.Unlock()
	return len(list)
}

// syncEventNPCs brings the event NPCs of the seasons in mask into the open
// world and takes the others out, telling the players in view.
func syncEventNPCs(mask byte, ents func() []world.Entity) {
	eventNPCs.mu.Lock()
	defer eventNPCs.mu.Unlock()
	w := npcWorldRuntime.Load()
	if w == nil || mask == eventNPCs.shown {
		return
	}
	in, out := 0, 0
	all := ents()
	put := func(places []npcPlacement) {
		for _, p := range places {
			w.add(p.npc, p.zone, p.x, p.z, all)
		}
	}
	for i := range eventNPCs.list {
		e := &eventNPCs.list[i]
		switch now, was := mask&e.season != 0, eventNPCs.shown&e.season != 0; {
		case now && !was:
			if e.replaces != 0 {
				eventNPCs.away[e.replaces] = w.placementsOf(e.replaces)
				w.remove(e.replaces, all)
			}
			put(newNPCWorld([]npcspawn.NPC{e.npc}, w.logger).placementsOf(e.npc.UID))
			in++
		case was && !now:
			w.remove(e.npc.UID, all)
			put(eventNPCs.away[e.replaces])
			delete(eventNPCs.away, e.replaces)
			out++
		}
	}
	eventNPCs.shown = mask
	if in+out > 0 {
		slog.Info("event NPCs", "came", in, "left", out)
	}
}

// placementsOf copies uid's placements.
func (w *npcWorld) placementsOf(uid uint32) []npcPlacement {
	w.idx.RLock()
	defer w.idx.RUnlock()
	return append([]npcPlacement(nil), w.byUID[uid]...)
}
