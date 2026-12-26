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

// The quick slots, kept with the character (round 1151; READ:
// character.QuickSlot). A change is the original's 0x7158 type 1, stored and
// not answered. The character data is not the original's here, so the client
// asks for its bar once it is in the world, as for the auto potion settings.
const (
	// OpQuickSlotsLoad is OURS (client -> server, empty): asks for the bar.
	OpQuickSlotsLoad uint16 = 0x0148
	// OpQuickSlots is OURS (server -> client), the answer: {u8 count, count x
	// {u8 slot, u8 kind, u32 data}}, the emptied slots included. A count of 0
	// is a bar that was never saved.
	OpQuickSlots uint16 = 0x0149

	// clientConfigQuickSlot is 0x7158's type byte for one slot
	// (s:0x518c20's `local_1 == '\x01'`).
	clientConfigQuickSlot = 1

	quickSlotSize = 6
	// quickSlotMax is the last slot taken: 0..50 are the original's, up to
	// 250 the client's additional bars' (OURS).
	quickSlotMax = 250
)

// QuickSlotHandler stores 0x7158 type 1 for the session's character in store
// (nil: dropped) and answers OpQuickSlotsLoad. With no store, or when the bar
// cannot be read, nothing is answered and the client keeps its own copy.
func QuickSlotHandler(store character.QuickSlotStore, hub *world.Hub, logger *slog.Logger) gateway.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		save := p.Opcode == OpAutoPotionSave && len(p.Data) >= 1+quickSlotSize && p.Data[0] == clientConfigQuickSlot
		if store == nil || hub == nil || (!save && p.Opcode != OpQuickSlotsLoad) {
			return nil
		}
		e, ok := hub.For(sess).EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		if save {
			q := character.QuickSlot{Slot: p.Data[1], Kind: p.Data[2], Data: binary.LittleEndian.Uint32(p.Data[3:])}
			if q.Slot > quickSlotMax {
				return nil
			}
			if err := store.SetQuickSlot(ctx, e.CharacterID, q); err != nil {
				logger.Warn("quick slots: saving one failed", "character_id", e.CharacterID, "slot", q.Slot, "err", err)
			}
			return nil
		}
		bar, err := store.QuickSlots(ctx, e.CharacterID)
		if err != nil {
			logger.Warn("quick slots: reading the bar failed", "character_id", e.CharacterID, "err", err)
			return nil
		}
		return sess.Send(&proto.Packet{Opcode: OpQuickSlots, Data: encodeQuickSlots(bar)})
	}
}

func encodeQuickSlots(bar []character.QuickSlot) []byte {
	b := []byte{byte(len(bar))}
	for _, q := range bar {
		b = binary.LittleEndian.AppendUint32(append(b, q.Slot, q.Kind), q.Data)
	}
	return b
}
