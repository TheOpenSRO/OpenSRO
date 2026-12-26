// Package temple keeps the Job Temple's reputation (round 1144,
// docs/protocol/job_temple.md, "The reputation"): the points merchants and
// hunters, and thieves, win for a temple with its quests, and the side its
// rooms open to. Addresses are the shard manager's (m:), the game server's
// (s:) and the client's (c:). READ unless marked.
package temple

import (
	"context"
	"encoding/binary"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
)

// ID is a temple that keeps a reputation. Selkis' keeps none (no job of its
// gate asks for a side, and no quest names it).
type ID int

const (
	Anubis ID = iota
	Haroeris
	Count
)

// codes are the association names the quests give (m:0x434b70).
var codes = [Count]string{Anubis: "TEMPLE_ANUBIS", Haroeris: "TEMPLE_HAROERIS"}

// Code is the temple's association name.
func (id ID) Code() string { return codes[id] }

// ByCode is the temple a quest's association name means.
func ByCode(code string) (ID, bool) {
	for i, c := range codes {
		if c == code {
			return ID(i), true
		}
	}
	return 0, false
}

const (
	// OpBoard asks for the window: {0, u32 npc} at an associate, {1} from
	// the icon; OpBoardAck answers {0, two records} or {1, u8 Refusal}.
	OpBoard    uint16 = 0x74DF
	OpBoardAck uint16 = 0xB4DF
	// OpPoints asks for the points alone; OpPointsAck is {u32, u32} twice.
	OpPoints    uint16 = 0x74E0
	OpPointsAck uint16 = 0xB4E0
	// OpIcon {u8 on} shows or hides the reputation icon.
	OpIcon uint16 = 0x34E1

	// MinLevel is the level the window and the icon need (s:0x51ad80).
	MinLevel = 105
)

// Refusal is OpBoardAck's reason (s:0x51ad80). The client has a line for
// RefuseSide only (c:0x89a310).
type Refusal uint8

const (
	RefuseError Refusal = 0
	RefuseSide  Refusal = 1 // the other side's associate
	RefusePlace Refusal = 2
	RefuseJob   Refusal = 3 // no job suit on
	RefuseLevel Refusal = 4
)

// Standing is one temple's state: the side of the last opening and the points
// won since. Opened is that opening's hour in Unix seconds (OURS: a server
// started again inside an opening must not settle it twice).
type Standing struct {
	Side                     uint8
	MerchantHunters, Thieves uint32
	Opened                   int64
}

// Store keeps the standings over a restart.
type Store interface {
	Load(ctx context.Context) ([Count]Standing, error)
	Save(ctx context.Context, id ID, s Standing) error
}

// Board is the running reputation.
type Board struct {
	mu    sync.Mutex
	store Store
	all   [Count]Standing
}

// NewBoard takes up what store kept.
func NewBoard(ctx context.Context, store Store) (*Board, error) {
	all, err := store.Load(ctx)
	if err != nil {
		return nil, err
	}
	return &Board{store: store, all: all}, nil
}

// All is every temple's standing.
func (b *Board) All() [Count]Standing {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.all
}

// Add gives points to job's side (m:0x416440: jobs 1 and 3 share one, 2 has
// the other, any other job none) and reports whether it did. The points stand
// even when the save fails; the next one carries them.
func (b *Board) Add(ctx context.Context, id ID, job uint8, points uint32) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch s := &b.all[id]; job {
	case gameworld.JobMerchant, gameworld.JobHunter:
		s.MerchantHunters += points
	case gameworld.JobThief:
		s.Thieves += points
	default:
		return false, nil
	}
	return true, b.store.Save(ctx, id, b.all[id])
}

// Settle is the opening of the hour at (m:0x434d60): the side with more points
// gets the rooms, a tie opens Anubis' to all and Haroeris' to nobody, and both
// sides start again from 0.
func (b *Board) Settle(ctx context.Context, id ID, at time.Time) (uint8, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := &b.all[id]
	if s.Opened == at.Unix() {
		return s.Side, nil
	}
	s.Opened = at.Unix()
	switch {
	case s.MerchantHunters > s.Thieves:
		s.Side = gameworld.TempleSideMerchantHunters
	case s.MerchantHunters < s.Thieves:
		s.Side = gameworld.TempleSideThieves
	case id == Anubis:
		s.Side = gameworld.TempleSideAll
	default:
		s.Side = gameworld.TempleSideNone
	}
	s.MerchantHunters, s.Thieves = 0, 0
	return s.Side, b.store.Save(ctx, id, *s)
}

// Period is when a temple last opened and opens next: what the window shows
// as the time the points are counted over.
type Period struct{ Last, Next time.Time }

// Append writes the last and the next opening as u8 month, day, hour, minute
// each.
func (p Period) Append(b []byte) []byte {
	for _, t := range []time.Time{p.Last, p.Next} {
		b = append(b, byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()))
	}
	return b
}

// EncodeBoard is OpBoardAck's success (m:0x416590 -> s:0x51ad80): for each
// temple u8 side, the last and the next opening as {month, day, hour,
// minute}, u32 the merchants' and hunters' points, u32 the thieves'.
func EncodeBoard(all [Count]Standing, when [Count]Period) []byte {
	out := []byte{0}
	for i, s := range all {
		out = append(out, s.Side)
		out = when[i].Append(out)
		out = appendPoints(out, s)
	}
	return out
}

// EncodeRefusal is OpBoardAck's failure.
func EncodeRefusal(r Refusal) []byte { return []byte{1, byte(r)} }

// EncodePoints is OpPointsAck (s:0x51b240).
func EncodePoints(all [Count]Standing) []byte {
	var out []byte
	for _, s := range all {
		out = appendPoints(out, s)
	}
	return out
}

func appendPoints(b []byte, s Standing) []byte {
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(b, s.MerchantHunters), s.Thieves)
}

// DecodeBoard reads OpBoard: the NPC asked, 0 from the icon.
func DecodeBoard(p []byte) (npc uint32, icon, ok bool) {
	switch {
	case len(p) >= 5 && p[0] == 0:
		return binary.LittleEndian.Uint32(p[1:]), false, true
	case len(p) >= 1 && p[0] == 1:
		return 0, true, true
	}
	return 0, false, false
}
