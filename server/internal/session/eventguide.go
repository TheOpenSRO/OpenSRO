package session

import (
	"context"
	"encoding/binary"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1157: the new player's guide. The client decides when a page is due
// (its eventguidedata table); the server only keeps which were shown.
// docs/protocol/event_guide.md.
const (
	// OpGuideSeen is client -> server {u64 bits}: pages now shown, bit n for
	// page n+1 (READ c:0x81eda0, s:0x516870). OURS: no bit asks for
	// OpGuideState.
	OpGuideSeen uint16 = 0x70EA
	// OpGuideSeenResult is server -> client {u8 1, u64 bits} with the bits
	// asked for, or {u8 2, u16 code} (READ s:0x516870, c:0x8816a0).
	OpGuideSeenResult uint16 = 0xB0EA
	// OpGuideState is server -> client {u64 bits}: every page shown so far
	// (READ s:0x4ef030). OURS: told when the client asks for it after its
	// entry, where the original has the value in the character's own record.
	// A client that does not know the guide hears nothing.
	OpGuideState uint16 = 0x30EB
	// codeGuideFailed is the refusal's code (READ s:0x51690e).
	codeGuideFailed uint16 = 0x5C01
)

// guidePages is every page the table can name: 50001 to 50030 (MEASURED).
// OURS: other bits are refused.
const guidePages = uint64(1)<<30 - 1

func guideRefused() []byte {
	return binary.LittleEndian.AppendUint16([]byte{2}, codeGuideFailed)
}

// tellGuideState tells a client which pages its character has been shown.
func tellGuideState(ctx context.Context, sess *gateway.Session, st character.GuideStore, characterID int64) {
	seen, err := st.GuideSeen(ctx, characterID)
	if err != nil {
		slog.Warn("guide: reading the pages shown failed", "character_id", characterID, "err", err)
		return // untold, the client shows no page
	}
	sendTo(sess, OpGuideState, binary.LittleEndian.AppendUint64(nil, seen))
}

// EventGuideHandler answers 0x70EA.
func EventGuideHandler(chars character.Store, hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		hub := hub.For(sess)
		if p.Opcode != OpGuideSeen || hub == nil {
			return nil
		}
		e, ok := hub.EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		st, can := chars.(character.GuideStore)
		if !can || len(p.Data) != 8 {
			sendTo(sess, OpGuideSeenResult, guideRefused())
			return nil
		}
		bits := binary.LittleEndian.Uint64(p.Data)
		if bits == 0 {
			tellGuideState(ctx, sess, st, e.CharacterID)
			return nil
		}
		if bits&^guidePages != 0 {
			sendTo(sess, OpGuideSeenResult, guideRefused())
			return nil
		}
		if err := st.MarkGuideSeen(ctx, e.CharacterID, bits); err != nil {
			slog.Warn("guide: a page shown was not saved", "character_id", e.CharacterID, "err", err)
			sendTo(sess, OpGuideSeenResult, guideRefused())
			return nil
		}
		sendTo(sess, OpGuideSeenResult, binary.LittleEndian.AppendUint64([]byte{1}, bits))
		return nil
	}
}
