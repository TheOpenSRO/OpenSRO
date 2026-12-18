package session

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The Free PvP cape (round 897; docs/protocol/pvp.md 1.1, path A, the Free
// PvP Status window). READ, SR_GameServer.exe:
//
//   - 0x7516 {u8 cape} is GObjPC_HandleSiegeMsg_516 (s:0x51b7b0). A cape above
//     5 is refused. With no change pending (chardata+0x13 == 0): the cape
//     already worn, not alive, a job item in slot 8 (0x8007), the battle
//     state, INTERACTMODE 4/2/7, a fortress at war, an event world, riding
//     (pc+0x1d18) or a summoned transport (s:0x4fd7f0 on pc+0x1ce8) refuse;
//     otherwise s:0x4e0d50(cape) starts the 10-second AJStateChanger job 0xe
//     (chardata+0x13 = 2) and 0x3041 {u32 uid, 2, 1, 10} goes to the player
//     and the players in view. With a change pending, 0 cancels it and
//     anything else is refused.
//   - A refusal is 0xB516 {2, u16 code} to the player alone, its code chosen by
//     s:0x51ba30 from the cape worn and the one asked for (pvp.CapeRefusal).
//   - The end (s:0x4f0c90 -> s:0x4f0e90) writes pc+0x21ec and tells 0xB516
//     {1, u32 uid, cape} to the player and the view.
//   - chardata+0x13 is one byte for the job suit's change and the cape's, and
//     s:0x4e0c60(PC, 0) cancels either: a movement request, a storage
//     operation, a blow taken (markBattle), and a 0 request. A cancelled cape
//     change tells 0x3042 {uid, 2} to the player and the view.
//   - The cape is never saved (pc+0x21ec is 0 at the object's init,
//     s:0x4debe7); MEASURED, a teleport leaves it 0.
//   - Round 899, which COS refuses: s:0x4fd7f0 returns the first entry of
//     the COS manager's map at +0x4c (head +0x50, count +0x54), and its only
//     writer, s:0x4fa7f0 (from the spawn s:0x4fb2c0), puts a COS there only
//     when its vslot 12 (s:0x4827f0 IsCart, TypeID mask 0xf800 == 0x1000:
//     TypeID4 2) is true. Every other COS (a horse 1, an attack pet 3, a
//     pickup pet 4, a mercenary 5) goes into the map at +0x58. So only
//     riding (pc+0x1d18, the manager's +0x30) or a summoned transport
//     refuses; a pet out does not (round 897 read it as any COS).
//   - Round 899, OURS: every refusal is logged at INFO with its reason.
//
// OURS, disclosed: vslot 0x5a0 / 0x4c0's locked states, the siege fortress
// and the event worlds are not modelled; a death cancels a pending change
// (INFERRED) and keeps the cape (INFERRED); the 10 seconds are a wall-clock
// timer where the engine ticks at 1 Hz.

const (
	OpFreePvP       uint16 = 0x7516
	OpFreePvPResult uint16 = 0xB516
	// 0x3041's sub-kind and 0x3042's kind for the cape (the job suit's are
	// stripSubJob 2 and 0).
	stripSubCape   byte = 1
	stripKindCape  byte = 2
	capeResultSet  byte = 1
	capeResultFail byte = 2
	// The murder side's messages (pk.go): 0x30BF kinds 7 (the PvP state)
	// and 8 (the battle state), and the three counters to their owner.
	StateKindPvP    byte   = 7
	StateKindBattle byte   = 8
	OpPKPenalty     uint16 = 0x30CD // i32 PKPenaltyPoint
	OpPKDaily       uint16 = 0x30CE // u8 DailyPK
	OpPKTotal       uint16 = 0x30D3 // i16 TotalPK
)

type capeChange struct {
	cape  byte
	timer *time.Timer
}

// capes is pc+0x21ec per character, and the pending changes.
var capes = struct {
	mu      sync.Mutex
	worn    map[int64]byte
	pending map[int64]*capeChange
}{worn: map[int64]byte{}, pending: map[int64]*capeChange{}}

// capeOf is characterID's cape (0 none).
func capeOf(characterID int64) byte {
	capes.mu.Lock()
	defer capes.mu.Unlock()
	return capes.worn[characterID]
}

func capeChangePending(characterID int64) bool {
	capes.mu.Lock()
	defer capes.mu.Unlock()
	return capes.pending[characterID] != nil
}

// EncodeCapeSet is 0xB516 {1, u32 uid, u8 cape}.
func EncodeCapeSet(uid uint32, cape byte) []byte {
	return append(binary.LittleEndian.AppendUint32([]byte{capeResultSet}, uid), cape)
}

// EncodeCapeRefusal is 0xB516 {2, u16 code}.
func EncodeCapeRefusal(code uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{capeResultFail}, code)
}

// capeStripStart is 0x3041 {u32 uid, 2, 1, 10}.
func capeStripStart(characterID int64) []byte {
	out := binary.LittleEndian.AppendUint32(nil, uint32(characterID))
	return append(out, stripKindJob, stripSubCape, pvp.CapeChangeSeconds)
}

// capeChangeWait is the change's 10 seconds (a test shortens it).
var capeChangeWait = pvp.CapeChangeSeconds * time.Second

// capeRefusalCode runs s:0x51b7b0's tests in their order for a request of
// req by e, with no change pending. 0 passes; the reason names the test.
func capeRefusalCode(ctx context.Context, e world.Entity, req byte, now time.Time) (uint16, string) {
	cur := capeOf(e.CharacterID)
	refuse := pvp.CapeRefusal(cur, req)
	switch {
	case req == cur:
		return refuse, "the cape already worn"
	case e.Life != world.LifeAlive:
		return refuse, "not alive"
	case inJobMode(ctx, e.CharacterID):
		return pvp.ErrCapeJob, "a job suit worn"
	case inBattle(e.CharacterID, now):
		return refuse, "in battle"
	case capeInteracting(e.CharacterID):
		return refuse, "a stall or an exchange"
	case riderMount(e.CharacterID) != nil:
		return refuse, "riding"
	case ownsTransportCOS(e.CharacterID):
		return refuse, "a transport summoned"
	}
	return 0, ""
}

// ownsTransportCOS is s:0x4fd7f0 on pc+0x1ce8 non-null: a TypeID4 2 COS
// (a cart: a job or trade transport) summoned. Pets and horses are kept in
// the manager's other map and do not count.
func ownsTransportCOS(characterID int64) bool {
	for _, o := range cosWorld.owned(characterID) {
		if o.kind == cos.KindTransport {
			return true
		}
	}
	return false
}

// logCapeRefusal is OURS: every refusal at INFO, with its reason.
func logCapeRefusal(characterID int64, cur, req byte, code uint16, reason string) {
	slog.Info("free pvp: cape refused", "character_id", characterID, "cape", cur, "asked", req,
		"code", fmt.Sprintf("0x%x", code), "reason", reason)
}

// capeInteracting is INTERACTMODE 4, 2 or 7 in OpenSRO's states: a stall
// (owned or visited), an established exchange. Mode 7 has no OpenSRO state.
func capeInteracting(characterID int64) bool {
	if exchangeEstablished(characterID) {
		return true
	}
	if d := stallRT.Load(); d != nil && d.Stalls != nil && d.Stalls.StallOf(characterID) != 0 {
		return true
	}
	return false
}

// FreePvPHandler answers 0x7516.
func FreePvPHandler(hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpFreePvP {
			return nil
		}
		// Round 869: the session's own world (gameworlds.go).
		hub := hub.For(sess)
		if hub == nil || len(p.Data) < 1 {
			return nil
		}
		e, ok := hub.EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		req := p.Data[0]
		cur := capeOf(e.CharacterID)
		refuse := func(code uint16, reason string) error {
			logCapeRefusal(e.CharacterID, cur, req, code, reason)
			return sess.Send(&proto.Packet{Opcode: OpFreePvPResult, Data: EncodeCapeRefusal(code)})
		}
		if req > pvp.CapeMax {
			return refuse(pvp.CapeRefusal(cur, req), "no such team")
		}
		if jobChangePending(e.CharacterID) {
			if req == pvp.CapeNone {
				cancelJobChange(hub, e.CharacterID)
				return nil
			}
			return refuse(pvp.CapeRefusal(cur, req), "a change pending")
		}
		if code, reason := capeRefusalCode(ctx, e, req, time.Now()); code != 0 {
			return refuse(code, reason)
		}
		beginCapeChange(hub, e.CharacterID, req)
		return nil
	}
}

// beginCapeChange is s:0x4e0d50 and the 0x3041 broadcast.
func beginCapeChange(hub *world.Hub, characterID int64, cape byte) {
	ch := &capeChange{cape: cape}
	capes.mu.Lock()
	// Publish the timer and the change together. A hit can cancel it immediately.
	ch.timer = time.AfterFunc(capeChangeWait, func() { finishCapeChange(hub, characterID, ch) })
	capes.pending[characterID] = ch
	capes.mu.Unlock()
	sendAboutPlayerPacket(hub, characterID, true, OpStripStart, capeStripStart(characterID))
}

// finishCapeChange is the job's end (s:0x4f0e90): the cape is worn and told.
func finishCapeChange(hub *world.Hub, characterID int64, ch *capeChange) {
	capes.mu.Lock()
	if capes.pending[characterID] != ch {
		capes.mu.Unlock()
		return
	}
	delete(capes.pending, characterID)
	if ch.cape == pvp.CapeNone {
		delete(capes.worn, characterID)
	} else {
		capes.worn[characterID] = ch.cape
	}
	capes.mu.Unlock()
	bumpPlayerState(characterID)
	sendAboutPlayerPacket(hub, characterID, true, OpFreePvPResult, EncodeCapeSet(uint32(characterID), ch.cape))
}

// cancelCapeChange is s:0x4e0c60(PC, 0) on a cape change: dropped, and the
// player and the view told 0x3042 {uid, 2}. The cape stays as it was.
func cancelCapeChange(hub *world.Hub, characterID int64) {
	capes.mu.Lock()
	ch := capes.pending[characterID]
	delete(capes.pending, characterID)
	capes.mu.Unlock()
	if ch == nil {
		return
	}
	if ch.timer != nil {
		ch.timer.Stop()
	}
	if hub == nil {
		return
	}
	out := binary.LittleEndian.AppendUint32(nil, uint32(characterID))
	sendAboutPlayerPacket(hub, characterID, true, OpStripCancel, append(out, stripKindCape))
}

// dropCape is a new world object's cape (a warp, a leave): none, and no
// change pending. Nothing is told: the client starts over with the warp, and
// the view spawns the character again.
func dropCape(characterID int64) {
	capes.mu.Lock()
	ch := capes.pending[characterID]
	delete(capes.pending, characterID)
	_, had := capes.worn[characterID]
	delete(capes.worn, characterID)
	capes.mu.Unlock()
	if ch != nil && ch.timer != nil {
		ch.timer.Stop()
	}
	if had {
		bumpPlayerState(characterID)
	}
}
