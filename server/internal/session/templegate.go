package session

import (
	"context"
	"encoding/binary"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1173: who is inside the Job Temple, on its gates' talk windows
// (docs/protocol/job_temple.md, "The gates' windows").

// The two desert gates' counts. The original puts them on its select reply
// (s:0x52b510); OpenSRO's client places those gates itself and never selects
// them, so it asks (OURS).
const (
	OpTempleSides       uint16 = 0x00CC // client -> server, empty
	OpTempleSidesResult uint16 = 0x00CD // server -> client: u16 merchants and hunters, u16 thieves
)

// handleTempleSides answers who asks from inside the game.
func handleTempleSides(ctx context.Context, sess *gateway.Session, hub *world.Hub) error {
	if _, ok := hub.For(sess).EntityBySession(sess.ID()); !ok {
		return nil
	}
	mh, th := templeCounts(ctx)
	b := binary.LittleEndian.AppendUint16(nil, uint16(min(mh, 0xffff)))
	return sess.Send(&proto.Packet{Opcode: OpTempleSidesResult, Data: binary.LittleEndian.AppendUint16(b, uint16(min(th, 0xffff)))})
}

// withRoomCount puts the players inside and the most it takes, a byte each,
// before the ids of the select reply of the gate into Seth's room (READ
// s:0x52b3e5: the gate's object is INS_TEMPLE_SETH_TELEPORT).
func withRoomCount(g *fgwGate, reply []byte) []byte {
	ref := gameworld.StructureRef(gameworld.TempleSethGateCode, 0)
	const head = 5 // the result and the gate
	if ref == 0 || g.Ref != ref || len(reply) < head {
		return reply
	}
	out := append([]byte(nil), reply[:head]...)
	out = append(out, uint8(min(len(g.World.Members()), 0xff)), uint8(min(max(g.World.Ref.MaxUsers, 0), 0xff)))
	return append(out, reply[head:]...)
}
