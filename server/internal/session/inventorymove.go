package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Rearranging the bag: what dragging a stack from one slot onto another
// does. Our own protocol, like the rest of the inventory ops; requires a
// prior OpLogin. The outcome (move, merge or swap) is inventory.Store's
// MoveItem rule -- the server decides, the client only asks.
const (
	OpInventoryMove       uint16 = 0x0032 // client -> server
	OpInventoryMoveResult uint16 = 0x0033 // server -> client
)

// InventoryMoveRequest asks to move whatever is in bag slot From onto To.
type InventoryMoveRequest struct {
	CharacterName string
	From          int32
	To            int32
}

func (r *InventoryMoveRequest) Encode() []byte {
	out := append(encodeStrings(r.CharacterName), encodeInt64(int64(r.From))...)
	return append(out, encodeInt64(int64(r.To))...)
}

func DecodeInventoryMoveRequest(data []byte) (*InventoryMoveRequest, error) {
	fields, rest, err := decodeStringsPrefix(data, 1)
	if err != nil {
		return nil, fmt.Errorf("session: decoding InventoryMoveRequest: %w", err)
	}
	from, rest, err := decodeInt64(rest)
	if err != nil {
		return nil, fmt.Errorf("session: decoding InventoryMoveRequest: from: %w", err)
	}
	to, _, err := decodeInt64(rest)
	if err != nil {
		return nil, fmt.Errorf("session: decoding InventoryMoveRequest: to: %w", err)
	}
	return &InventoryMoveRequest{CharacterName: fields[0], From: int32(from), To: int32(to)}, nil
}

// InventoryMoveHandler returns a gateway.Handler implementing OpInventoryMove.
//
// The reply is an InventoryListResult on OpInventoryMoveResult: the error, or
// the whole bag as it stands after the move with the bag's size after it
// (bagListResult) -- so the client redraws from the server's own answer
// instead of assuming the move happened and asking again. A slot at or past
// the character's size is refused as "invalid slot" (the store's capacity,
// inventory.BagCapacity): the client locks it (0x6b6620), and the server
// holds the same line.
func InventoryMoveHandler(chars character.Store, inv inventory.Store, items ItemLookup, hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpInventoryMove {
			return nil
		}
		// CGObjPC::StorageOperation's opening StopMove (s:0x50f620); this is
		// the retail 0x7034 bag-move type on OpenSRO's own message.
		haltForStorageOperation(hub, sess)
		fail := func(reason string) error {
			return sess.Send(&proto.Packet{Opcode: OpInventoryMoveResult, Data: (&InventoryListResult{Error: reason}).Encode()})
		}
		// CGObjPC::StorageOperation refuses a dead character's move with 2.
		if deadBySession(hub, sess) {
			return fail(deadRefusal)
		}
		req, err := DecodeInventoryMoveRequest(p.Data)
		if err != nil {
			return fail("malformed request")
		}
		characterID, errStr := resolveCharacterID(ctx, sess, chars, req.CharacterName)
		if errStr != "" {
			return fail(errStr)
		}
		if _, _, stalled := stallOf(characterID); stalled {
			return fail(stallBusyReason)
		}
		if inv == nil {
			return fail("no inventory")
		}
		// Round 834: no bag move during an accepted exchange -- retail's
		// StorageOperation refuses op 0 at INTERACTMODE 2 with 0x1834
		// (s:0x50f7cd); the offered items name their bag slots. This
		// result carries a text, so the wording is OpenSRO's own.
		if exchangeEstablished(characterID) {
			return fail("you cannot move items during an exchange")
		}

		if err := inv.MoveItem(ctx, characterID, int(req.From), int(req.To)); err != nil {
			switch {
			case errors.Is(err, inventory.ErrInvalidSlot):
				return fail("invalid slot")
			case errors.Is(err, inventory.ErrSlotEmpty):
				return fail("slot is empty")
			default:
				return fail("move failed")
			}
		}

		slots, err := inv.List(ctx, characterID)
		if err != nil {
			return fail("list failed")
		}
		return sess.Send(&proto.Packet{Opcode: OpInventoryMoveResult, Data: bagListResult(ctx, inv, characterID, slots, items).Encode()})
	}
}
