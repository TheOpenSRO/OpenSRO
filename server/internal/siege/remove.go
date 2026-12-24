package siege

// Round 1068: a guild's officers send its guards away and take its barricades
// down, from the target window (docs/protocol/siege.md, "Taking away"). These
// two commands name the object where the others name the NPC.
const (
	CmdDismiss      byte = 0x16 // {u32 fortress}
	CmdTakeDown     byte = 0x17 // {u32 fortress}
	ErrNotAGuard         = 0x282a
	ErrNotBuilt          = 0x282b // not a barricade
	ErrNotGuilds         = 0x282c // another guild's
	ErrDismissRank       = 0x282e
	ErrTakeDownRank      = 0x282f
)

// MayDismiss reports a guild position that sends guards away (READ s:0x633ec0).
func MayDismiss(position uint8) bool {
	return position == SiegeCommander || position == SiegeBattleManager
}

// EncodeTakenDown answers CmdTakeDown (READ c:0x878b40).
func EncodeTakenDown(id int) []byte { return appendID([]byte{CmdTakeDown, 1}, int64(id)) }
