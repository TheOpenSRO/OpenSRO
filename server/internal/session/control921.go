package session

// Round 921 (OURS): the session layer's half of the control API's grants
// (internal/control/grants921.go, docs/CONTROL_API.md): one line to one
// player on the client's own packets, the silk balances told to an account
// in the world, and an item put in a character's bag.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// controlFind is a character in this process's worlds by its name, exact
// first, then without case (as the API's kick finds one).
func controlFind(hub *world.Hub, name string) (world.Entity, bool) {
	if e, ok := findByNameAnywhere(hub, name); ok && e.Session != nil {
		return e, true
	}
	for _, e := range allEntitiesAnywhere(hub) {
		if e.Session != nil && strings.EqualFold(e.Name, name) {
			return e, true
		}
	}
	return world.Entity{}, false
}

// controlTarget is the character in the world a message names: by its name
// or by its account's user name (exact, as the store holds it), in this
// process's worlds.
func controlTarget(hub *world.Hub, characterName, accountName string) (world.Entity, bool) {
	if characterName != "" {
		return controlFind(hub, characterName)
	}
	for _, e := range allEntitiesAnywhere(hub) {
		if e.Session == nil {
			continue
		}
		if u, ok := AuthenticatedUsername(e.Session); ok && u == accountName {
			return e, true
		}
	}
	return world.Entity{}, false
}

// ControlMessage is POST /v1/message: one line to one character in the
// world, on the client's own packets:
//
//   - system: chat type 7 to that character alone -- the "(Notice):" line
//     and the GDR_NOTICE banner the client raises for it (READ c:0x876810's
//     type-7 branch and 0x777bf0; docs/protocol/chat.md "Notices"), the GM
//     notice's look, as the welcome's "notice" (loginnotice.go);
//   - whisper: chat type 2 from the sender's name, "name(FROM):text" (READ
//     c:0x876810), as a player's whisper reaches its target -- dropped, and
//     refused, when the target blocks whispers from that name (letter.go);
//   - banner: the big notice 0x00D8 (OURS, round 837; the welcome's
//     "banner").
//
// The original's blue warning banner (GDR_WARNING_WND, 0x300C {0x0C1C, 1,
// key}) takes a text KEY, not text: READ c:0x8c9b20 answers the empty
// string at 0xec3b70 (zeros in .data) for a key the text table lacks, and
// c:0x77b580 shows nothing for an empty string -- so free text cannot ride
// it, and "banner" is OpenSRO's own.
func ControlMessage(hub *world.Hub) func(ctx context.Context, m control.MessageRequest) (control.MessageResult, error) {
	return func(ctx context.Context, m control.MessageRequest) (control.MessageResult, error) {
		e, ok := controlTarget(hub, m.Character, m.Account)
		if !ok {
			if m.Character != "" {
				return control.MessageResult{}, control.NotFound("no character named " + m.Character + " is in the world")
			}
			return control.MessageResult{}, control.NotFound("account " + m.Account + " has no character in the world")
		}
		res := control.MessageResult{Character: e.Name}
		res.Account, _ = AuthenticatedUsername(e.Session)
		switch m.As {
		case control.AsWhisper:
			if whisperBlocked(ctx, e.CharacterID, m.From) {
				return res, control.Refused(e.Name + " blocks whispers from " + m.From)
			}
			sendToPeer(e.Session, &proto.Packet{Opcode: OpChatUpdate, Data: (&ChatUpdate{Type: ChatWhisper, Sender: m.From, Message: m.Text}).Encode()})
		case control.AsBanner:
			sendToPeer(e.Session, &proto.Packet{Opcode: OpBigNotice, Data: EncodeBigNotice(m.Text)})
		default:
			sendToPeer(e.Session, &proto.Packet{Opcode: OpChatUpdate, Data: (&ChatUpdate{Type: ChatNotice, Message: m.Text}).Encode()})
		}
		return res, nil
	}
}

// ControlSilkChanged tells the account's character in the world its silk
// changed, as the GM's /silk does (0x3154, then 0x3153; mall.go
// SilkChanged), and reports whether one was there. An account at the
// character select is not told: the balances go out at its world entry.
func ControlSilkChanged(hub *world.Hub, online *OnlineAccounts) func(accountID int64, ch gm.SilkChange) bool {
	return func(accountID int64, ch gm.SilkChange) bool {
		sess, ok := online.Session(accountID)
		if !ok || hub == nil {
			return false
		}
		if _, in := hub.For(sess).EntityBySession(sess.ID()); !in {
			return false
		}
		SilkChanged(sess, ch.Reason, ch.CashType, ch.Offset, ch.After)
		return true
	}
}

// controlItemRef is the item a grant names: the table's id, or its code name
// (case-insensitive: code names are capitals).
func controlItemRef(ctx context.Context, items ItemLookup, want string) (*refdata.Item, error) {
	if id, err := strconv.ParseInt(want, 10, 64); err == nil {
		it, err := items.GetItem(ctx, id)
		if err != nil || it == nil {
			return nil, control.BadRequest(fmt.Sprintf("item: no item %d in the item table", id))
		}
		return it, nil
	}
	it, err := gachaItemByCode(ctx, items, strings.ToUpper(want))
	if err != nil || it == nil {
		return nil, control.BadRequest(fmt.Sprintf("item: no item %q in the item table", want))
	}
	return it, nil
}

// ControlGiveItem is POST /v1/items: count of an item into the bag of a
// character in the world, as the GM's /give does (one transaction with the
// plus, round 743), the client then sent its bag (OpInventoryListResult, as
// the stall network's event item is, stallnet.go). A bag without room
// refuses it whole: nothing is given and nothing is dropped. The item must
// be in the table, the count within its stack size, and a plus only on
// equipment and no higher than the server's max_plus.
func ControlGiveItem(hub *world.Hub, inv inventory.Store, items ItemLookup) func(ctx context.Context, r control.ItemRequest) (control.ItemResult, error) {
	return func(ctx context.Context, r control.ItemRequest) (control.ItemResult, error) {
		var out control.ItemResult
		if inv == nil || items == nil {
			return out, control.Unavailable("the item grant (no inventory store or item table)")
		}
		it, err := controlItemRef(ctx, items, r.Item)
		if err != nil {
			return out, err
		}
		stack := it.MaxStack
		if stack < 1 {
			stack = 1
		}
		if r.Count > stack {
			return out, control.BadRequest(fmt.Sprintf("count %d: %s stacks to %d", r.Count, it.CodeName, stack))
		}
		if r.Plus > 0 {
			if it.TypeID1 != 3 || it.TypeID2 != 1 {
				return out, control.BadRequest(fmt.Sprintf("plus %d: %s is not equipment and takes no plus", r.Plus, it.CodeName))
			}
			if mp := settings.Get().MaxPlus; r.Plus > mp {
				return out, control.BadRequest(fmt.Sprintf("plus %d: this server's highest plus is %d (max_plus)", r.Plus, mp))
			}
		}
		e, ok := controlFind(hub, r.Character)
		if !ok {
			return out, control.NotFound("no character named " + r.Character + " is in the world (an offline character cannot be given an item yet)")
		}
		out = control.ItemResult{Character: e.Name, ItemID: it.ID, Code: it.CodeName, Count: r.Count, Plus: r.Plus}
		out.Account, _ = AuthenticatedUsername(e.Session)
		cid := e.CharacterID
		err = txn.For(inv).Run(ctx, func(ctx context.Context) error {
			out.Slots = nil
			if r.Claim != "" {
				if err := txn.Claim(ctx, r.Claim); err != nil {
					return err
				}
			}
			before, err := inv.List(ctx, cid)
			if err != nil {
				return err
			}
			held := make(map[int]inventory.Slot, len(before))
			for _, sl := range before {
				held[sl.Index] = sl
			}
			if err := inv.AddItem(ctx, cid, it.ID, r.Count); err != nil {
				return err
			}
			after, err := inv.List(ctx, cid)
			if err != nil {
				return err
			}
			for _, sl := range after {
				old, was := held[sl.Index]
				if sl.ItemID != it.ID || (was && old.ItemID == sl.ItemID && old.Quantity == sl.Quantity) {
					continue
				}
				out.Slots = append(out.Slots, sl.Index)
				if r.Plus > 0 && !was {
					inst := sl.Instance()
					inst.OptLevel = uint8(r.Plus)
					if err := inv.SetInstance(ctx, cid, sl.Index, inst); err != nil {
						return err
					}
				}
			}
			sort.Ints(out.Slots)
			return nil
		})
		if err != nil && r.Claim != "" && !errors.Is(err, txn.ErrAlreadyApplied) {
			// An error after the commit (its acknowledgement lost): the
			// ledger says whether the item was given.
			if ok, aerr := txn.For(inv).Applied(ctx, r.Claim); aerr == nil && ok {
				err = nil
			}
		}
		switch {
		case errors.Is(err, txn.ErrAlreadyApplied):
			out.Slots, out.Duplicate = nil, true
			return out, nil
		case errors.Is(err, inventory.ErrNoRoom):
			return out, control.Refused("no room in " + e.Name + "'s bag for " + strconv.Itoa(r.Count) + " x " + it.CodeName + ": nothing was given")
		case err != nil:
			return out, err
		}
		if slots, err := inv.List(ctx, cid); err == nil {
			sendToPeer(e.Session, &proto.Packet{Opcode: OpInventoryListResult, Data: bagListResult(ctx, inv, cid, slots, items).Encode()})
		}
		return out, nil
	}
}
