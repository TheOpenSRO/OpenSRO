package siege

import (
	"encoding/binary"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
)

// AppendStruct appends a structure's spawn record (READ c:0x534220, the
// client's CICATStruct): u32 RefObjID, u32 health, u32 structure, u16 state,
// then an NPC's record from its unique id on; a headquarters ends with u32
// guild and, unless that is 0, its name. body.RefID is the structure's object
// at its upgrade level.
func AppendStruct(out []byte, s *Struct, body npcspawn.Record, guildName string) []byte {
	out = binary.LittleEndian.AppendUint32(out, body.RefID)
	out = binary.LittleEndian.AppendUint32(out, uint32(s.HP))
	out = binary.LittleEndian.AppendUint32(out, uint32(s.ID))
	out = binary.LittleEndian.AppendUint16(out, s.State)
	out = append(out, npcspawn.AppendRecord(nil, body)[4:]...)
	if s.Kind != Headquarters {
		return out
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(s.Guild))
	if s.Guild != 0 {
		out = binary.LittleEndian.AppendUint16(out, uint16(len(guildName)))
		out = append(out, guildName...)
	}
	return out
}

// InfoStruct is a structure's new state.
const InfoStruct byte = 0x0b

// EncodeStructState is OpInfo's news of a structure's state (READ s:0x4cf9a0):
// {u32 fortress, u32 object, u32 structure, u16 state}. A headquarters' has its
// guild's name behind it; there is none to build yet.
func EncodeStructState(fortress int64, uid uint32, id int, state uint16) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{InfoStruct}, uint32(fortress))
	b = binary.LittleEndian.AppendUint32(b, uid)
	b = binary.LittleEndian.AppendUint32(b, uint32(id))
	return binary.LittleEndian.AppendUint16(b, state)
}
