package session

import (
	"encoding/binary"
	"errors"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// OpMonsterShape tells the players who see a monster which shape it stands in
// (round 1031, docs/protocol/monster_ai.md "The bosses that change shape").
// OURS, the message: the original client learns a change from the skill's own
// broadcast (c:0xa54be0 reads the row's 'msch') and a shape already taken from
// the spawn record's extra block (c:0x9d15a0, kind 2). A client that does not
// know the number ignores it and keeps drawing the first shape.
//
//	i64 monster id
//	u8  shape    (5 or 6)
//	u32 skill id (the skill that changed it just now; 0: it came into view so)
const OpMonsterShape uint16 = 0x00CB

// MonsterShape is OpMonsterShape's payload.
type MonsterShape struct {
	MonsterID int64
	Shape     uint8
	SkillID   uint32
}

// Encode writes the payload.
func (m *MonsterShape) Encode() []byte {
	out := binary.LittleEndian.AppendUint64(nil, uint64(m.MonsterID))
	out = append(out, m.Shape)
	return binary.LittleEndian.AppendUint32(out, m.SkillID)
}

// DecodeMonsterShape reads the payload.
func DecodeMonsterShape(data []byte) (*MonsterShape, error) {
	if len(data) < 13 {
		return nil, errors.New("monster shape: short")
	}
	return &MonsterShape{MonsterID: int64(binary.LittleEndian.Uint64(data)), Shape: data[8],
		SkillID: binary.LittleEndian.Uint32(data[9:])}, nil
}

func (m *MonsterShape) packet() *proto.Packet {
	return &proto.Packet{Opcode: OpMonsterShape, Data: m.Encode()}
}

// monsterShapePacket is what follows a monster into a player's window when it
// no longer stands in its first shape, or nil.
func monsterShapePacket(m combat.Monster) *proto.Packet {
	if m.Shape == 0 {
		return nil
	}
	return (&MonsterShape{MonsterID: m.ID, Shape: m.Shape}).packet()
}
