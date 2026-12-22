package session

import (
	"encoding/binary"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// OpScriptScene plays a scene of the client's own (round 1034): {str script,
// u32 seconds}, the script a file of Media.pk2's script\q_script (READ
// s:0x4f12b0, c:0x8abcc0; docs/protocol/scenes.md).
const OpScriptScene uint16 = 0x3CA2

// EncodeScene is OpScriptScene's payload.
func EncodeScene(script string, length time.Duration) []byte {
	b := binary.LittleEndian.AppendUint16(nil, uint16(len(script)))
	b = append(b, script...)
	return binary.LittleEndian.AppendUint32(b, uint32(length/time.Second))
}

// playScene shows one player a scene: body mode 2, which nothing can hurt, for
// its length, then the script (READ s:0x4f12b0, CGObjPC::EnterScriptMode).
func playScene(hub *world.Hub, characterID int64, sess *gateway.Session, script string, length time.Duration) {
	if sess == nil || arrivalHeld(characterID) {
		return
	}
	protectFor(hub, characterID, sess, "scene "+script, length)
	_ = sess.Send(&proto.Packet{Opcode: OpScriptScene, Data: EncodeScene(script, length)})
}
