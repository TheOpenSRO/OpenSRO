package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"math/rand"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A player puts an item or gold down on the ground (round 893). Retail's own
// wire: 0x7034 type 7 {u8 bag slot + 13} drops the whole stack of one bag
// slot, type 0x0A {u64 amount} drops gold, and 0xB034 answers {01, 07, slot}
// / {01, 0A, u64 amount} or {02, u16 code}. MEASURED: an item drop is
// 0x7034 `07 18` and its answer `01 07 18`; a gold drop of 1 is
// `0a 01 00 00 00 00 00 00 00` and its answer `01 0a` with the same eight
// bytes. The dropped stack spawns for the region, is released to everyone
// 6 ms later (the owner-released message), and anyone, the dropper included,
// may pick it at once. Neither drop prints a line of its own.
//
// READ, SR_GameServer.exe (docs/protocol/ground_items.md, "A player's drop"):
//   - the op handler s:0x5264e0 for type 7: 2 when CGObjPC::FUN_004f0a00(1)
//     answers 1 (a timed lock that also sends 0x3405, not modelled); 0x185f
//     when the quest block (vslot 0x244 with 2) is set (not modelled); 2 at
//     an interaction mode other than 0 (`[pc+0x30]+6`); 0x186d
//     UIIT_MSG_STRGERR_CANT_DROP_EQUIPED_ITEM_DIRECTLY for a slot below 13 (a
//     worn item); then CGStorage::DropItem;
//   - CGStorage::DropItem s:0x4b2ab0: 0x1806 past the bag, 0x1809 on an
//     empty slot, 0x1838 UIIT_MSG_STRGERR_CANNOT_BE_DROPPED when CanDrop
//     (vslot 0xd0) answers 0; the WHOLE stack leaves the slot (PopItem) and
//     enters the world on the ring FUN_0048fdf0 draws, 8 to 20 units from
//     the dropper (grounditem.Scatter), owned by -1 until the database job
//     answers; the job (s:0x4e985c..0x4e98bc) then releases it to 0
//     (GObjPC::FUN_004901c0, the owner-released message) when CanTrade
//     holds. No exported item is droppable and not tradeable (round 893,
//     15,338 rows: 6,934 droppable, 0 of them with CanTrade 0), so every
//     player drop is released at once; OpenSRO drops it owned by nobody;
//   - the gold op s:0x526b00: 0x1834 at an interaction mode other than 0;
//     0x1829 for an amount of 0 or less; 2 for more than 100,000,000
//     (0x5f5e100, s:0x526b5a); 0x180f for more than the purse holds; the
//     pile is ITEM_ETC_GOLD_03 from 10,000, _02 from 1,000, else _01
//     (s:0x526bc8..0x526bec), placed as an item drop is and never owned;
//     the purse loses the amount (vslot 0x16c with -amount, reason 0x26).
//
// Before the op handler, StorageOperation's own framing answers 2 for a
// dead character (READ, avatar.go) and 0x1834 during an exchange (handled
// by handleItemMove's exchange gate).
const (
	ItemMoveDropItem byte = 7
	ItemMoveDropGold byte = 0x0A

	DropErrRefused     uint16 = 2      // the generic refusal (dead; the gold cap)
	DropErrBadSlot     uint16 = 0x1806 // past the bag
	DropErrEquipped    uint16 = 0x186d // UIIT_MSG_STRGERR_CANT_DROP_EQUIPED_ITEM_DIRECTLY
	DropErrCannotDrop  uint16 = 0x1838 // UIIT_MSG_STRGERR_CANNOT_BE_DROPPED
	DropErrInteracting uint16 = 0x1834

	// DropGoldMax is the most gold one drop may put down (s:0x526b5a).
	DropGoldMax int64 = 100_000_000
)

// GoldPileItem is the gold item a drop of amount spawns: ITEM_ETC_GOLD_03
// (id 3) from 10,000, ITEM_ETC_GOLD_02 (2) from 1,000, ITEM_ETC_GOLD_01 (1)
// below (READ s:0x526bc8..0x526bec; the ids are the three rows' own).
func GoldPileItem(amount int64) int64 {
	switch {
	case amount >= 10000:
		return 3
	case amount >= 1000:
		return 2
	default:
		return 1
	}
}

// DecodeDropItem reads 0x7034 type 7's body after the type byte: the wire
// slot (bag index + 13). ok is false when it is short.
func DecodeDropItem(b []byte) (wireSlot int, ok bool) {
	if len(b) < 1 {
		return 0, false
	}
	return int(b[0]), true
}

// DecodeDropGold reads 0x7034 type 0x0A's body after the type byte: the
// signed 64-bit amount.
func DecodeDropGold(b []byte) (amount int64, ok bool) {
	if len(b) < 8 {
		return 0, false
	}
	return int64(binary.LittleEndian.Uint64(b)), true
}

// EncodeDropItemResult is 0xB034 type 7's success: {01, 07, wire slot}.
func EncodeDropItemResult(wireSlot int) []byte {
	return []byte{itemOpOK, ItemMoveDropItem, byte(wireSlot)}
}

// EncodeDropGoldResult is 0xB034 type 0x0A's success: {01, 0A, u64 amount}.
func EncodeDropGoldResult(amount int64) []byte {
	return binary.LittleEndian.AppendUint64([]byte{itemOpOK, ItemMoveDropGold}, uint64(amount))
}

// dropPlace is where a stack a character at e drops lies: the ring point
// grounditem.Scatter draws round the character, reached by the walk from the
// character's point, or the character's own point when a wall is in between
// (FUN_0048fdf0's second EnterWorld, READ round 879; HatchFooting).
func dropPlace(e world.Entity) (x, y, z float64) {
	x, z = grounditem.Scatter(e.Pos.X, e.Pos.Z, grounditem.ScatterDraw(rand.Intn), grounditem.ScatterDraw(rand.Intn))
	fy, blocked := HatchFooting(e.Zone, e.Pos.X, e.Pos.Y, e.Pos.Z, x, z)
	if blocked {
		return e.Pos.X, e.Pos.Y, e.Pos.Z
	}
	return x, fy, z
}

// spawnForZone tells everyone in the item's zone it is there.
func spawnForZone(hub *world.Hub, it grounditem.Item) {
	if hub == nil {
		return
	}
	snap := snapshotOf(it, time.Now())
	pkt := &proto.Packet{Opcode: OpGroundItemSpawned, Data: snap.EncodeSpawned()}
	for _, e := range hub.EntitiesInZone(it.Zone) {
		e.Session.Send(pkt)
	}
}

// dropEntity is the dropping character's world entity, or a refusal code.
func dropEntity(sess *gateway.Session, d ItemOpDeps) (world.Entity, uint16) {
	if d.Hub == nil {
		return world.Entity{}, ItemErrDB
	}
	e, ok := d.Hub.EntityBySession(sess.ID())
	if !ok {
		return world.Entity{}, ItemErrDB
	}
	if e.Life == world.LifeDead {
		return world.Entity{}, DropErrRefused
	}
	return e, 0
}

// dropItem is 0x7034 type 7: the whole stack of one bag slot onto the ground.
func dropItem(ctx context.Context, sess *gateway.Session, data []byte, d ItemOpDeps, fail func(uint16) error) error {
	wire, ok := DecodeDropItem(data)
	if !ok {
		return fail(ItemErrDB)
	}
	e, code := dropEntity(sess, d)
	if code != 0 {
		return fail(code)
	}
	cid := e.CharacterID
	ground := groundFor(sess, d.Ground)
	if ground == nil || d.Inv == nil {
		return fail(ItemErrDB)
	}
	if wire < ItemWireBagOffset {
		return fail(DropErrEquipped)
	}
	slot := wire - ItemWireBagOffset
	if slot >= inventory.CapacityOf(ctx, d.Inv, cid) {
		return fail(DropErrBadSlot)
	}
	slots, err := d.Inv.List(ctx, cid)
	if err != nil {
		return fail(ItemErrDB)
	}
	var held inventory.Slot
	for _, s := range slots {
		if s.Index == slot {
			held = s
			break
		}
	}
	if held.Quantity <= 0 || held.ItemID == 0 {
		return fail(ItemErrEmptySource)
	}
	var itemCode string
	if d.Items != nil {
		ref, err := d.Items.GetItem(ctx, held.ItemID)
		if err != nil || ref == nil {
			return fail(ItemErrDB)
		}
		if !ref.CanDrop {
			return fail(DropErrCannotDrop)
		}
		itemCode = ref.CodeName
	}
	// OURS: the item of a pet that is out stays in the bag (the sale's and
	// the warehouse's rule, cositem.go); the engine's own test for it in
	// DropItem was not read. Its code is the drop's own refusal.
	if cosItemOut(ctx, cid, slot) {
		return fail(DropErrCannotDrop)
	}
	// Round 940: a scoped rule refuses the drop (scopedrules940.go): the
	// drop's own refusal, nothing taken.
	if refuseScopedDrop(ctx, sess, e, itemCode, held.ItemID) {
		return fail(ScopedDropCode)
	}
	inst, err := inventory.Take(ctx, d.Inv, cid, slot, held.Quantity, held.ItemID, held.Instance())
	switch {
	case err == nil:
	case errors.Is(err, inventory.ErrSlotEmpty), errors.Is(err, inventory.ErrItemChanged):
		return fail(ItemErrEmptySource)
	default:
		return fail(ItemErrDB)
	}
	x, y, z := dropPlace(e)
	it := ground.DropInstance(e.Zone, held.ItemID, int32(held.Quantity), float32(x), float32(y), float32(z), 0, inst)
	slog.Info("item dropped", "character_id", cid, "slot", slot, "item", held.ItemID, "quantity", held.Quantity,
		"ground_item", it.ID, "x", it.X, "z", it.Z, "from_player", math.Hypot(x-e.Pos.X, z-e.Pos.Z))
	spawnForZone(d.Hub, it)
	return sess.Send(&proto.Packet{Opcode: OpItemMoveResult, Data: EncodeDropItemResult(wire)})
}

// dropGold is 0x7034 type 0x0A: amount gold onto the ground.
func dropGold(ctx context.Context, sess *gateway.Session, data []byte, d ItemOpDeps, fail func(uint16) error) error {
	amount, ok := DecodeDropGold(data)
	if !ok {
		return fail(ItemErrDB)
	}
	e, code := dropEntity(sess, d)
	if code != 0 {
		return fail(code)
	}
	cid := e.CharacterID
	ground := groundFor(sess, d.Ground)
	if ground == nil || d.Chars == nil {
		return fail(ItemErrDB)
	}
	switch {
	case amount <= 0:
		return fail(ItemErrCountBelowOne)
	case amount > DropGoldMax:
		return fail(DropErrRefused)
	}
	// Round 940: a scoped rule refuses the drop, the purse untouched.
	if refuseScopedDrop(ctx, sess, e, ScopedGoldSubject, 0) {
		return fail(ScopedDropCode)
	}
	if err := d.Chars.DeductGold(ctx, cid, amount); err != nil {
		if errors.Is(err, character.ErrInsufficientGold) {
			return fail(ItemErrNotEnoughGold)
		}
		return fail(ItemErrDB)
	}
	x, y, z := dropPlace(e)
	it := ground.Drop(e.Zone, GoldPileItem(amount), int32(amount), true, float32(x), float32(y), float32(z), 0)
	slog.Info("gold dropped", "character_id", cid, "amount", amount, "ground_item", it.ID,
		"x", it.X, "z", it.Z, "from_player", math.Hypot(x-e.Pos.X, z-e.Pos.Z))
	spawnForZone(d.Hub, it)
	// The purse's new total (0x304E kind 1, unshown: no line, MEASURED), then
	// the answer, as the original orders them.
	tellGold(ctx, d.Chars, d.Hub, cid, false)
	return sess.Send(&proto.Packet{Opcode: OpItemMoveResult, Data: EncodeDropGoldResult(amount)})
}
