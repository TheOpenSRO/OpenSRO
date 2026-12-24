package siege

import (
	"time"
)

// Round 1067: what a fortress gives the guild that holds it and its union
// (docs/protocol/siege.md, "Blessings", "The Cave of Discipline").

// CmdBless {u32 fortress, u32 blessing} buys one of the manager's blessings.
const CmdBless byte = 0x1c

// The cave's commands, each {u32 fortress}. The first three are the manager's,
// the last the cave's own exit's.
const (
	CmdCaveInfo  byte = 0x1d
	CmdCaveOpen  byte = 0x1e
	CmdCaveEnter byte = 0x1f
	CmdCaveLeave byte = 0x20
)

// CaveExitInteraction is the interaction id of the cave's exit.
const CaveExitInteraction byte = 0x28

// The cave's news to the holder's guild and its union (READ c:0x895bb0).
const (
	InfoCaveOpened byte = 0x15
	InfoCaveClosed byte = 0x16
)

// Their refusals (READ s:0x62fe70, s:0x630450, s:0x630760).
const (
	ErrNotHolders      = 0x283d // neither the holder's guild nor one of its union
	ErrCaveRank        = 0x283e
	ErrBlessingUnknown = 0x2840
	ErrBlessingFailed  = 0x2841
	ErrCaveUnknown     = 0x2842
	ErrCaveSpent       = 0x2843 // the day's caves are used up
	ErrCaveOpen        = 0x2844
	ErrCaveOpenFailed  = 0x2845
	ErrCaveEnterFailed = 0x2846
	ErrCaveShut        = 0x2847
	ErrCaveUnfit       = 0x2848 // dead, in a job, riding, trading
	ErrCaveFull        = 0x2849
	ErrBlessingWait    = 0x284a
	ErrCaveNotNow      = 0x284b // from the war's first notice to its end
	ErrBlessed         = 0x300c // an equal or stronger effect is on
)

// Blessing is one a fortress's manager sells: a skill for the buyer's gold and
// the guild's points.
type Blessing struct {
	ID, Fortress, Skill, Gold, GP int64
}

// Cave is a fortress's instance: its world, how many the day has, and what the
// first entry into each takes.
type Cave struct {
	Fortress int64
	World    uint16
	PerDay   int
	Gold, GP int64
}

// CavesToday is how many of the day's caves f has used. The count of another
// day no longer holds (READ s:0x62e230). OURS: from the first cave on; the
// original looks at the day only once the most are used.
func (f Fortress) CavesToday(now time.Time) int {
	y, m, d := f.CaveMade.In(now.Location()).Date()
	if ny, nm, nd := now.Date(); y != ny || m != nm || d != nd {
		return 0
	}
	return f.Caves
}

// EncodeCaveInfo answers CmdCaveInfo (READ s:0x6301a0, c:0x878b40): u8 caves
// used today, u8 open {u8 people inside}, u8 the asker has paid.
func EncodeCaveInfo(used int, open bool, inside int, paid bool) []byte {
	b := []byte{CmdCaveInfo, 1, byte(used), 0}
	if open {
		b[3] = 1
		b = append(b, byte(min(inside, 255)))
	}
	if paid {
		return append(b, 1)
	}
	return append(b, 0)
}

// EncodeInfoOf is a piece of news about one fortress.
func EncodeInfoOf(kind byte, fortress int64) []byte { return appendID([]byte{kind}, fortress) }
