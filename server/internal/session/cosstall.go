package session

import (
	"math"

	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A COS that gets nowhere (round 1056, READ SR_GameServer.exe;
// docs/protocol/pets.md "Round 1056").
//
// The AI's move (s:0x541730) notes where the object stands when it sets out
// from a stand (+0x184; one already moving keeps the older place, slot 0x4c0
// at 0x5417ad). Every end of a move, a wall's stop among them, is the
// character stop s:0x4a9430, which tells a non-player's AI message 8. Its
// handler (s:0x559010) adds one to the byte +0x148 when the object is nearer
// than 20.0 (the float at s:0xb45b20, 3-D) to the noted place, and at 10
// raises event 0x28 (s:0x5599c0): a pet (IsPet, slot 14) is put on its leader
// by the same 0x7022 a pet two regions behind gets (s:0x541110) and goes to
// IDLE. A ride or transport is not a pet: it only goes back to IDLE, sets out
// again and stays at its wall. A change of state clears the count (0x53ff6a).
//
// FOLLOW passes every 100 ms, so a pet stands at a wall for about a second.
//
// In BATTLE the event does nothing for a pet (s:0x55a250), which stands at the
// wall until its target dies. OURS: it gives the target up at the same count,
// goes back to following and so to its owner. OURS too: a pick a wall ends
// does not clear the count, so a pet asked for one unreachable item after
// another still comes back.
const (
	cosStallReach = 20.0
	cosStallLimit = 10
)

// moveBegins notes where o sets out from.
func (o *cosObj) moveBegins(pos world.Position) {
	if !o.moving {
		o.stallFrom = pos
	}
}

// moveEnded counts a move of o that ended at pos.
func (o *cosObj) moveEnded(pos world.Position) {
	dx, dy, dz := pos.X-o.stallFrom.X, pos.Y-o.stallFrom.Y, pos.Z-o.stallFrom.Z
	if math.Sqrt(dx*dx+dy*dy+dz*dz) < cosStallReach && o.stalls < cosStallLimit {
		o.stalls++
	}
}

// stalled reports that o's moves have got it nowhere.
func (o *cosObj) stalled() bool { return o.stalls >= cosStallLimit }
