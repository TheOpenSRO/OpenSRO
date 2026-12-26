package session

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

var playerBerserk atomic.Pointer[berserk.Tracker]

// SetBerserkTracker shares the live body modes with movement, combat
// and the control API. The buff book calculates the final run speed.
func SetBerserkTracker(t *berserk.Tracker) {
	playerBerserk.Store(t)
	buffBooks.SetBerserkSource(berserkActive)
}

func berserkActive(id int64) bool {
	t := playerBerserk.Load()
	return t != nil && t.Active(id)
}

func footWalkSpeed(id int64) float64 {
	if berserkActive(id) {
		return PlayerWalkSpeed * 2
	}
	if sp, ok := shapeOf(id); ok && sp.WalkSpeed > 0 {
		return sp.WalkSpeed // a monster's shape (round 1152)
	}
	return PlayerWalkSpeed
}

// _RefHWANLevel.DABR. Rows beyond the six ranks are private-server
// titles and explicitly use 15, including the custom title slot.
func berserkAbsorption(level uint8) int {
	switch {
	case level == 0:
		return 0
	case level <= 6:
		return 5 + int(level)*5
	default:
		return 15
	}
}

// The party check at 0x52aebe tests both sharing flags, a nonzero
// title and body mode 1 on each PC, then 3D distance in the same world.
// 0xb45d68 is 200 in the server's decimetres.
const berserkLinkRange = 200

func linkPartner(h *world.Hub, p *party.Party, t *berserk.Tracker, id int64) bool {
	if p == nil || !p.Flags.ExpShare() || !p.Flags.ItemShare() || hwanLevelOf(id) == 0 || !t.Active(id) {
		return false
	}
	a, ok := h.EntityByCharacterID(id)
	if !ok {
		return false
	}
	for _, m := range p.Members {
		other := m.CharacterID
		if other == id || hwanLevelOf(other) == 0 || !t.Active(other) {
			continue
		}
		b, ok := h.EntityByCharacterID(other)
		if ok && b.Zone == a.Zone && dist3(a.Pos, b.Pos) <= berserkLinkRange {
			return true
		}
	}
	return false
}

func linkPacket(id int64, linked bool) *proto.Packet {
	s := StateChange{ObjectID: uint32(id), Kind: StateKindBodyMode, Value: 1}
	if linked {
		s.Extra = 1
	}
	return &proto.Packet{Opcode: OpStateChange, Data: s.Encode()}
}

func updateBerserkLinks(hub *world.Hub, parties *party.Hub, t *berserk.Tracker, now time.Time) {
	for _, id := range t.ActiveIDs(now) {
		release := t.Turn(id)
		h := hubOfChar(hub, id)
		p, _ := parties.Get(id)
		linked := h != nil && linkPartner(h, p, t, id)
		if t.SetLinked(id, linked) && h != nil {
			packet := linkPacket(id, linked)
			bumpPlayerState(id)
			sendAboutPlayerPacket(h, id, true, packet.Opcode, packet.Data)
		}
		release()
	}
}

// RunBerserkLinks rechecks movers, title changes, departures and staggered
// activations. The polling interval is OpenSRO's, independent of orb drain.
func RunBerserkLinks(ctx context.Context, h *world.Hub, p *party.Hub, t *berserk.Tracker) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			updateBerserkLinks(h, p, t, now)
		}
	}
}
