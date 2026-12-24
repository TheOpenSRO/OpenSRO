package siege

import (
	"encoding/binary"
	"time"
)

// Round 1071: the action window's "Return to fortress" (id 1015): the holder's
// member is taken to its fortress's Gate of Resurrection, once in ten minutes
// (READ s:0x51a5b0, s:0x61d350).

const (
	// OpReturn asks {u32 fortress}; only a refusal is answered, {2, u16 code}.
	OpReturn       uint16 = 0x705d
	OpReturnResult uint16 = 0xb05d

	// ReturnWait is how long until the next one, a timed job of its own.
	ReturnWait     = 600 * time.Second
	ReturnJobKind  = 2
	ReturnJobIndex = 5
)

// Why not.
const (
	ErrReturnInSuit  uint16 = 0x7c06 // FORT_PORTALSTONE_FAIL_02
	ErrReturnNotHeld uint16 = 0x7c07 // FORT_PORTALSTONE_FAIL_03
	ErrReturnTooSoon uint16 = 0x7c08 // FORT_PORTALSTONE_FAIL_01
	ErrReturnNotHere uint16 = 0x7c09 // FORT_STRUCTURE_ACTION_ERROR_06
)

func EncodeReturnRefusal(code uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{2}, code)
}

// EncodeReturnWait is the timed-job push of what is left of the wait (READ
// c:0x88dad0).
func EncodeReturnWait(left time.Duration) []byte {
	return binary.LittleEndian.AppendUint32([]byte{ReturnJobKind, ReturnJobIndex}, uint32(max(0, (left+time.Second-1)/time.Second)))
}
