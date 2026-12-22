package gameworld

import (
	"math"
	"time"
)

// The Job Temple (round 1029, docs/protocol/job_temple.md): the hall, one
// shared world that is always open, and its six rooms, layers the schedule
// opens. Labels: READ (s: the game server), INFERRED, OURS, OPEN.
const (
	TempleHall     = "INS_TEMPLE_DEFAULT"
	TempleSelkis   = "INS_TEMPLE_SELK"
	TempleNeith    = "INS_TEMPLE_NEIT"
	TempleAnubis   = "INS_TEMPLE_ANUB"
	TempleIsis     = "INS_TEMPLE_ISIS"
	TempleHaroeris = "INS_TEMPLE_HARO"
	TempleSeth     = "INS_TEMPLE_SETH"

	// The gates' objects: the rooms' and, in Haroeris' room, Seth's.
	TempleGateCode     = "INS_TEMPLE_TELEPORT"
	TempleSethGateCode = "INS_TEMPLE_SETH_TELEPORT"

	// NoticeTempleSoon {u8 rooms, u8 minutes} and NoticeTempleOpen {u8 rooms,
	// u8 side} are the 0x300C words of a room pair's opening.
	NoticeTempleSoon uint16 = 0x0C17
	NoticeTempleOpen uint16 = 0x0C18
)

// The sides a pair of rooms opens to (READ s:0x67a820's state byte) and the
// gate access each gives (s:0x4865a0's rules).
const (
	TempleSideNone            uint8 = 0
	TempleSideMerchantHunters uint8 = 1
	TempleSideThieves         uint8 = 2
	TempleSideAll             uint8 = 3

	AccessEveryone       uint8 = 1
	AccessMerchant       uint8 = 2
	AccessThief          uint8 = 3
	AccessHunter         uint8 = 4
	AccessMerchantHunter uint8 = 5
)

// TempleAccess is the access rule of a side's gates.
func TempleAccess(side uint8) uint8 {
	switch side {
	case TempleSideMerchantHunters:
		return AccessMerchantHunter
	case TempleSideThieves:
		return AccessThief
	}
	return AccessEveryone
}

// The jobs as a worn suit names them.
const (
	JobMerchant uint8 = 1
	JobThief    uint8 = 2
	JobHunter   uint8 = 3
)

// JobMayUse is the job rules of a gate's access (READ s:0x4865a0, 2..5); any
// other access is not this function's to refuse.
func JobMayUse(access, job uint8) bool {
	switch access {
	case AccessMerchant:
		return job == JobMerchant
	case AccessThief:
		return job == JobThief
	case AccessHunter:
		return job == JobHunter
	case AccessMerchantHunter:
		return job == JobMerchant || job == JobHunter
	}
	return true
}

// TempleOpening is one scheduled pair of rooms.
type TempleOpening struct {
	Name  string
	Rooms []string
	// Notice is the pair's byte in the two notices.
	Notice uint8
	// Times are the daily openings after midnight, server time.
	Times []time.Duration
}

// TempleOpenings is the schedule (READ: the shard's schedule rows).
var TempleOpenings = []TempleOpening{
	{Name: "selkis", Rooms: []string{TempleSelkis, TempleNeith}, Notice: 2, Times: []time.Duration{11 * time.Hour, 16 * time.Hour}},
	{Name: "anubis", Rooms: []string{TempleAnubis, TempleIsis}, Notice: 0, Times: []time.Duration{13 * time.Hour, 19 * time.Hour}},
	{Name: "haroeris", Rooms: []string{TempleHaroeris}, Notice: 1, Times: []time.Duration{15 * time.Hour, 20 * time.Hour}},
}

// GatePlaces is a room's two gates as its config names them: Enter stands in
// the world before it and leads in, Leave stands inside and leads out.
type GatePlaces struct {
	EnterAt, EnterTo, LeaveAt, LeaveTo StartPos
}

// GatesOf reads a config's ENTER_GATE_* and LEAVE_GATE_* rows (the rows spell
// the destination's TARGAET); ok is false with any of the four missing.
func GatesOf(raw map[string][]string) (g GatePlaces, ok bool) {
	at := func(prefix string) (StartPos, bool) {
		var v [4]float64
		for i, k := range []string{"REGION", "X", "Y", "Z"} {
			f, ok := firstFloat(raw[prefix+k])
			if !ok {
				return StartPos{}, false
			}
			v[i] = f
		}
		if v[0] < math.MinInt16 || v[0] > math.MaxUint16 {
			return StartPos{}, false
		}
		return StartPos{Region: uint16(int32(v[0])), X: v[1], Y: v[2], Z: v[3]}, true
	}
	for _, p := range []struct {
		to     *StartPos
		prefix string
	}{{&g.EnterAt, "ENTER_GATE_"}, {&g.EnterTo, "ENTER_GATE_TARGAET_"}, {&g.LeaveAt, "LEAVE_GATE_"}, {&g.LeaveTo, "LEAVE_GATE_TARGAET_"}} {
		if *p.to, ok = at(p.prefix); !ok {
			return GatePlaces{}, false
		}
	}
	return g, true
}

// TempleHaroerisScript is Haroeris' room's script (READ s:0x67c6e0): the boss,
// whose death opens Seth's room (the original asks the shard for it).
func TempleHaroerisScript(openSeth func()) (defs []ActorDef, start []string) {
	const boss, seth = "Temple_Of_Haroeris", "Temple_Of_Seth_Create_Msg"
	return []ActorDef{
		{Name: boss, Steps: []ActorStep{{Monster: "MOB_SD_HAROERIS", Count: 1, Region: 0x800E, X: 9919, Y: 100, Z: 24, Trigger: seth}}},
		{Name: seth, Steps: []ActorStep{{Do: openSeth}}},
	}, []string{boss}
}

// supplementTemple gives the temple's worlds the start position their tables
// do not carry (OURS: the original warps straight to the gates' points; a
// layer's frame, a GM's entry and /unstuck need one): a room's is its gate's
// destination, the hall's the place Selkis' room leads back to.
func supplementTemple(ref *Ref) {
	add := func(w *WorldRef, at StartPos) {
		if w != nil && len(w.Starts) == 0 && w.HasRegion(at.Region) {
			w.Starts = []StartPos{at}
		}
	}
	for _, code := range []string{TempleSelkis, TempleNeith, TempleAnubis, TempleIsis, TempleHaroeris, TempleSeth} {
		w := ref.WorldByCode(code)
		if w == nil {
			continue
		}
		if g, ok := GatesOf(w.Config.Raw); ok {
			add(w, g.EnterTo)
			add(ref.WorldByCode(TempleHall), g.LeaveTo)
		}
	}
}

// Association is a world's limit on the two sides' balance (READ
// ENTER_LIMIT_CONDITION_TEMPLE_ASSOCIATION*, s:0x609c30): from Minimum users
// in the temple's worlds on, a side holding its rate of them or more takes no
// more.
type Association struct {
	On                               bool
	RateMerchantHunter, RateThief, N int
}

// Full reports whether job's side takes no more, with mh merchants and
// hunters and th thieves inside.
func (a Association) Full(job uint8, mh, th int) bool {
	all := mh + th
	if !a.On || all == 0 || all < a.N {
		return false
	}
	if job == JobThief {
		return th*100/all >= a.RateThief
	}
	return (job == JobMerchant || job == JobHunter) && mh*100/all >= a.RateMerchantHunter
}
