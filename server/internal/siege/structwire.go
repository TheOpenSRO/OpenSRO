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
// {u32 fortress, u32 object, u32 structure, u16 state}.
func EncodeStructState(fortress int64, uid uint32, id int, state uint16) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{InfoStruct}, uint32(fortress))
	b = binary.LittleEndian.AppendUint32(b, uid)
	b = binary.LittleEndian.AppendUint32(b, uint32(id))
	return binary.LittleEndian.AppendUint16(b, state)
}

// EncodeCampFallen is a headquarters' news when it is broken: its guild's name
// behind a state of 0 (READ s:0x4cf860, s:0x4cf9a0).
func EncodeCampFallen(fortress int64, uid uint32, id int, guild string) []byte {
	b := EncodeStructState(fortress, uid, id, 0)
	return append(binary.LittleEndian.AppendUint16(b, uint16(len(guild))), guild...)
}

// InfoRank is a battle rank earned.
const InfoRank byte = 0x0e

// EncodeRank tells a character its new rank (READ s:0x61f580): u8 1, u8 rank.
func EncodeRank(rank int) []byte { return []byte{InfoRank, 1, byte(rank)} }

// EncodeTopRank tells the guild and its union who reached the last rank (READ
// s:0x61f580): u8 0, the name, u8 rank.
func EncodeTopRank(name string, rank int) []byte {
	b := binary.LittleEndian.AppendUint16([]byte{InfoRank, 0}, uint16(len(name)))
	return append(append(b, name...), byte(rank))
}
