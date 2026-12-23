package session

// The ping counter (round 832, OURS): the Extra option tab's Ping / FPS box,
// a private-server add-on the user asked for -- retail has no such message.
// The client sends OpPing {u32 token} every few seconds and times the echo.

import (
	"context"
	"encoding/binary"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

const (
	// OpPing is the client's ping, {u32 token} (OURS).
	OpPing uint16 = 0x00FC
	// OpPingEcho is the server's answer: the same four bytes (OURS).
	OpPingEcho uint16 = 0x00FD
)

// PingHeartbeat is the token of a client's own heartbeat (round 1047, OURS),
// sent every ten seconds from the login on, standing still or not. After the
// first one a session silent for HeartbeatTimeout is dead -- its line dropped,
// its program hung -- and ends as any other does, the character saved. The
// time leaves room for a slow PC's loading screen. A client that sends none is
// not judged.
const (
	PingHeartbeat    uint32 = 0xffffffff
	HeartbeatTimeout        = 60 * time.Second
)

// PingHandler echoes OpPing's token at once.
func PingHandler() gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpPing || len(p.Data) != 4 {
			return nil
		}
		if binary.LittleEndian.Uint32(p.Data) == PingHeartbeat {
			sess.EndWhenSilent(HeartbeatTimeout)
		}
		return sess.Send(&proto.Packet{Opcode: OpPingEcho, Data: append([]byte(nil), p.Data...)})
	}
}
