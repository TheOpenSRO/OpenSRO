package siege

import (
	"encoding/binary"
	"strings"
)

// Round 1066: a fortress's gates are worked by their pulleys
// (docs/protocol/siege.md, "Gates").

// PulleyInteraction is the interaction id of a gate's pulley.
const PulleyInteraction byte = 0x1f

// StateOpen is a structure's state bit of a gate that stands open.
const StateOpen uint16 = 2

// CmdOperate {u32 fortress, u16 state}: 0 shuts the pulley's gate, StateOpen
// opens it.
const CmdOperate byte = 0x15

// Its refusals (READ s:0x634c90).
const (
	ErrPulleyCannotOpen = 0x2827 // the pulley has no gate
	ErrPulleyCannotShut = 0x2828
	ErrPulleyElsewhere  = 0x2829 // another fortress's
	ErrGateBroken       = 0x283c
)

// MayOperate reports a guild position that works a pulley (READ c:0x700086).
func MayOperate(position uint8) bool {
	return position == SiegeCommander || position == SiegeDeputy || position == SiegeBattleManager
}

// GateOfPulley is the event zone of a pulley's gate, "" for another NPC. The
// pulley's own row names it (READ s:0x4cc460); the codes say the same.
func GateOfPulley(code string) string {
	rest, ok := strings.CutPrefix(code, "STRUCTURE_GATE_PULLEY_")
	fort, number, two := strings.Cut(rest, "_")
	if !ok || !two {
		return ""
	}
	return "STRUCTURE_POS_" + fort + "_GATE_" + number
}

// EncodeOperated answers CmdOperate (READ c:0x878b40).
func EncodeOperated(fortress int64, id int, state uint16) []byte {
	return binary.LittleEndian.AppendUint16(appendID(appendID([]byte{CmdOperate, 1}, fortress), int64(id)), state)
}
