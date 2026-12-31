package friend

// Letters and the whisper block list (round 895): the messenger's other two
// parts, beside the friend list. docs/protocol/friends.md has the reading;
// the store keeps what retail's `_Memo` and `_BlockedWhisperers` tables
// keep (gs:DB_Bind__Memo 0x84fdb0, gs:DB_Bind__BlockedWhisperers 0x85ccd0).

import (
	"context"
	"errors"
	"time"
)

// MaxLetters is a mailbox's size: 20. READ: the read and delete handlers
// refuse an index above 0x13 (gs:0x5d79c0 / 0x5d7a90), a load is capped at
// 20 (gs:0x5d6550), the ShardManager hands `_Memo_Add` 0x14 (sm:0x446c00),
// and the client counts " : %d / 20" (c:0x5c32b0).
const MaxLetters = 20

// MaxLetterText is a letter's longest text: 1000 (gs:0x5d7890, sm:0x446c00
// truncates to it, the client's edit holds 1000). OURS (round 1314): letters,
// not bytes, so that a text the edit holds is taken in every language.
const MaxLetterText = 1000

// MaxBlocked is the whisper block list's size: 20 (gs:GObjPC::0x4356f0,
// `count < 0x14`).
const MaxBlocked = 20

// ErrBoxFull is `_Memo_Add`'s -2: the recipient's box holds MaxLetters.
var ErrBoxFull = errors.New("friend: the letter box is full")

// ErrNoLetter is a letter id the owner does not have.
var ErrNoLetter = errors.New("friend: no such letter")

// ErrAlreadyBlocked, ErrBlockListFull and ErrNotBlocked are the block list's
// refusals (gs:0x4356f0, gs:0x435ae0).
var (
	ErrAlreadyBlocked = errors.New("friend: the name is already blocked")
	ErrBlockListFull  = errors.New("friend: the block list is full")
	ErrNotBlocked     = errors.New("friend: the name is not blocked")
)

// Letter is one row of a mailbox (`_Memo`: ID64, FromCharName, Message,
// Date, Status, RefObjID).
type Letter struct {
	ID             int64
	Sender         string
	SenderRefObjID uint32
	Text           string
	Sent           time.Time
	// Read is status 1; a new letter is 0 (gs:0x5d7270 counts +0x68 == 0 as
	// unread, gs:0x5d6f80 sets 1).
	Read bool
}

// LetterStore keeps the mailboxes. Both MemStore and SQLStore implement it.
type LetterStore interface {
	// AddLetter appends a letter to ownerID's box and returns its id;
	// ErrBoxFull when the box already holds MaxLetters (`_Memo_Add`).
	AddLetter(ctx context.Context, ownerID int64, l Letter) (int64, error)
	// Letters is ownerID's box in the order the letters arrived: the order
	// the client addresses them by (gs:0x5d8c90 appends, gs:0x5d71c0 shifts
	// down on a delete).
	Letters(ctx context.Context, ownerID int64) ([]Letter, error)
	// MarkRead sets a letter's status to read; ErrNoLetter when absent.
	MarkRead(ctx context.Context, ownerID, id int64) error
	// DeleteLetter removes a letter (`_Memo_Delete`); ErrNoLetter when absent.
	DeleteLetter(ctx context.Context, ownerID, id int64) error
}

// BlockStore keeps the whisper block lists. Both MemStore and SQLStore
// implement it. Names compare without case, as character names are unique
// without case (OURS: retail's compare, gs:0x435db0, was not read for case).
type BlockStore interface {
	// Blocked is ownerID's list in the order the names were added.
	Blocked(ctx context.Context, ownerID int64) ([]string, error)
	// Block adds name: ErrAlreadyBlocked, ErrBlockListFull.
	Block(ctx context.Context, ownerID int64, name string) error
	// Unblock removes name: ErrNotBlocked.
	Unblock(ctx context.Context, ownerID int64, name string) error
}

// PackLetterDate is the letter's u32 date (sm:0x43f8c0, from GetLocalTime):
// bits 0-5 the year - 2000, 6-9 the month, 10-14 the day, 15-19 the hour,
// 20-25 the minute, 26-31 the second.
func PackLetterDate(t time.Time) uint32 {
	y := uint32(t.Year()-2000) & 63
	return y | uint32(t.Month())&15<<6 | uint32(t.Day())&31<<10 | uint32(t.Hour())&31<<15 |
		uint32(t.Minute())&63<<20 | uint32(t.Second())&63<<26
}
