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
	// OpBeginnerMark is client -> server {u8 flags}: bit 1 the beginner's
	// mark, bit 2 the helper mark.
	OpBeginnerMark uint16 = 0x7402
	// OpBeginnerMarkSet is server -> client {u32 uid, u8 flags}, to everyone
	// who sees the character and itself.
	OpBeginnerMarkSet uint16 = 0xB402
	beginnerMarkBit   byte   = 1
	helperMarkBit     byte   = 2
	// beginnerMaxLevel: from here on the mark cannot be put on (`< 0x14`).
	beginnerMaxLevel = 20
)

// beginnerMarks and helperMarks hold the characters in the world whose marks
// are on. Both are bits of _CHAR.AutoInvestExp (READ s:0x518b80, s:0x518b87).
var (
	beginnerMarks sync.Map
	helperMarks   sync.Map
)

// markFlags is the spawn record's byte. READ: the beginner's mark goes with
// the level that could not put it on (s:0x518b87 tests bit 1 alone); the
// helper mark has no level limit.
func markFlags(characterID int64, level int) byte {
	var f byte
	if _, on := beginnerMarks.Load(characterID); on && level < beginnerMaxLevel {
		f |= beginnerMarkBit
	}
	if _, on := helperMarks.Load(characterID); on {
		f |= helperMarkBit
	}
	return f
}

func beginnerFlag(characterID int64, level int) byte {
	return markFlags(characterID, level) & beginnerMarkBit
}

func noteBeginnerMark(characterID int64, on bool) {
	if on {
		beginnerMarks.Store(characterID, true)
	} else {
		beginnerMarks.Delete(characterID)
	}
}

func noteHelperMark(characterID int64, on bool) {
	if on {
		helperMarks.Store(characterID, true)
	} else {
		helperMarks.Delete(characterID)
	}
}

// beginnerLevelUp clears bit 1 when the character reaches level 20 and tells
// the view, as s:0x4e4f0f..0x4e4f26 does through the same mark setter. The
// helper bit stays.
func beginnerLevelUp(hub *world.Hub, characterID int64, level int, stores ...character.BeginnerStore) {
	if level < beginnerMaxLevel {
		return
	}
	if _, on := beginnerMarks.Load(characterID); !on {
		return
	}
	noteBeginnerMark(characterID, false)
	if len(stores) > 0 && stores[0] != nil {
		if err := stores[0].SetBeginnerMark(context.Background(), characterID, false); err != nil {
			slog.Warn("beginner's mark: not cleared at level 20", "character_id", characterID, "err", err)
		}
	}
	if hub != nil {
		sendAboutOwner(equipObservers(hub, characterID), characterID, OpBeginnerMarkSet,
			encodeBeginnerMark(characterID, markFlags(characterID, level)))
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
	} else {
		noteBeginnerMark(characterID, on)
	}
	helper, err := st.HelperMark(ctx, characterID)
	if err != nil {
		slog.Warn("helper mark: reading at entry failed", "character_id", characterID, "err", err)
		return
	}
	noteHelperMark(characterID, helper)
}

// beginnerAfterEnter tells the arrival that its own mark is on.
func beginnerAfterEnter(sess *gateway.Session, characterID int64, level int) {
	if f := markFlags(characterID, level); f != 0 {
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
		requested := p.Data[0] & (beginnerMarkBit | helperMarkBit)
		if requested&beginnerMarkBit != 0 && e.Level >= beginnerMaxLevel {
			return nil // READ: no change and no answer (s:0x518b80)
		}
		desired := requested
		current := markFlags(e.CharacterID, e.Level)
		if desired == current {
			return nil // READ: no answer
		}
		beginnerOn := desired&beginnerMarkBit != 0
		if beginnerOn != (current&beginnerMarkBit != 0) {
			if err := st.SetBeginnerMark(ctx, e.CharacterID, beginnerOn); err != nil {
				slog.Warn("beginner's mark: not saved", "character_id", e.CharacterID, "err", err)
				return nil
			}
			noteBeginnerMark(e.CharacterID, beginnerOn)
		}
		helperOn := desired&helperMarkBit != 0
		if helperOn != (current&helperMarkBit != 0) {
			if err := st.SetHelperMark(ctx, e.CharacterID, helperOn); err != nil {
				slog.Warn("helper mark: not saved", "character_id", e.CharacterID, "err", err)
				return nil
			}
			noteHelperMark(e.CharacterID, helperOn)
		}
		sendAboutOwner(equipObservers(hub, e.CharacterID), e.CharacterID, OpBeginnerMarkSet,
			encodeBeginnerMark(e.CharacterID, markFlags(e.CharacterID, e.Level)))
		return nil
	}
}
