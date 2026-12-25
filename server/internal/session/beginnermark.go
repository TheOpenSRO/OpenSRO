package session

import (
	"context"
	"encoding/binary"
	"log/slog"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1094: the beginner's mark over a character's name (icon_rudiment.ddj),
// which the option window's Game tab switches (READ, s:0x518b50, 0x518b80).
const (
	// OpBeginnerMark is client -> server {u8 flags}: bit 1 the mark.
	OpBeginnerMark uint16 = 0x7402
	// OpBeginnerMarkSet is server -> client {u32 uid, u8 flags}, to everyone
	// who sees the character and itself.
	OpBeginnerMarkSet uint16 = 0xB402
	beginnerMarkBit   byte   = 1
	// beginnerMaxLevel: from here on the mark cannot be put on (`< 0x14`).
	beginnerMaxLevel = 20
)

// beginnerMarks holds the characters in the world whose mark is on.
var beginnerMarks sync.Map

// beginnerFlag is the spawn record's byte. OURS: the mark goes with the
// level that could not put it on.
func beginnerFlag(characterID int64, level int) byte {
	if _, on := beginnerMarks.Load(characterID); on && level < beginnerMaxLevel {
		return beginnerMarkBit
	}
	return 0
}

func noteBeginnerMark(characterID int64, on bool) {
	if on {
		beginnerMarks.Store(characterID, true)
	} else {
		beginnerMarks.Delete(characterID)
	}
}

func encodeBeginnerMark(characterID int64, flag byte) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, uint32(characterID)), flag)
}

// beginnerAtEntry reads characterID's mark before the character is placed.
func beginnerAtEntry(ctx context.Context, chars character.Store, characterID int64) {
	st, ok := chars.(character.BeginnerStore)
	if !ok {
		return
	}
	on, err := st.BeginnerMark(ctx, characterID)
	if err != nil {
		slog.Warn("beginner's mark: reading at entry failed", "character_id", characterID, "err", err)
		return
	}
	noteBeginnerMark(characterID, on)
}

// beginnerAfterEnter tells the arrival that its own mark is on.
func beginnerAfterEnter(sess *gateway.Session, characterID int64, level int) {
	if f := beginnerFlag(characterID, level); f != 0 {
		sendTo(sess, OpBeginnerMarkSet, encodeBeginnerMark(characterID, f))
	}
}

// BeginnerMarkHandler answers 0x7402.
func BeginnerMarkHandler(chars character.Store, hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		hub := hub.For(sess)
		if p.Opcode != OpBeginnerMark || hub == nil || len(p.Data) < 1 {
			return nil
		}
		e, ok := hub.EntityBySession(sess.ID())
		st, can := chars.(character.BeginnerStore)
		if !ok || !can {
			return nil
		}
		on := p.Data[0]&beginnerMarkBit != 0
		if on && e.Level >= beginnerMaxLevel || on == (beginnerFlag(e.CharacterID, e.Level) != 0) {
			return nil // READ: no answer
		}
		if err := st.SetBeginnerMark(ctx, e.CharacterID, on); err != nil {
			slog.Warn("beginner's mark: not saved", "character_id", e.CharacterID, "err", err)
			return nil
		}
		noteBeginnerMark(e.CharacterID, on)
		sendAboutOwner(equipObservers(hub, e.CharacterID), e.CharacterID, OpBeginnerMarkSet,
			encodeBeginnerMark(e.CharacterID, beginnerFlag(e.CharacterID, e.Level)))
		return nil
	}
}
