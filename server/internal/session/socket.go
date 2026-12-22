package session

// Item sockets (round 1036): the alchemy window's second pane makes a hole in
// a weapon or a chest piece, puts a stone in it and takes one out. The rules
// are internal/alchemy/sockets.go's; the exchange is READ from
// GObjPC_HandleSocketMsg (s:0x506fa0) and the client's senders (c:0x822db0,
// 0x822ec0, 0x822fd0, 0x8230f0) and reader (c:0x872fa0):
//
//	request  u8 action, u8 op, then
//	         2/9  insert: u8 item slot, u8 stone slot, u8 hole
//	         3/8  make:   u8 item slot, u8 hole
//	         4/10 remove: u8 item slot, u8 hole
//	         1/9  cancel an insert that has not run
//	reply    u8 1, u8 action, u8 item slot, the item record
//	         u8 1, u8 1, u8 9             cancelled
//	         u8 2, u8 op, u16 code        refused (0x6cxx)
//
// Slots are wire slots, the bag index + 13. Making and removing run at once
// and spend one tool from anywhere in the bag (3/3/11/10 and 3/3/11/9, the
// first found; s:0x5048e0, 0x504c00). An insert waits on the same one-second
// job as every alchemy operation (AlchemyDelay) and its checks are made when
// it runs. A removed stone is gone: the eraser only clears the hole.
//
// OURS: the two opcodes. A stone's levels are the skills named
// SKILL_<stone>_01 onwards (MEASURED: for every stone the item table has, the
// option group lists exactly those, in order). A stone whose skill id does
// not fit the record's u16 option is refused as no socket stone.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

const (
	OpSocket       uint16 = 0x0146 // client -> server: 0x716A's body
	OpSocketResult uint16 = 0x0147 // server -> client: 0xB16A's body
)

// The request's action and op bytes, which always go together (READ).
const (
	SocketActionCancel = 1
	SocketActionInsert = 2
	SocketActionMake   = 3
	SocketActionRemove = 4

	AlchemyOpSocketMake   = 8
	AlchemyOpSocketInsert = 9
	AlchemyOpSocketRemove = 10
)

// SkillCodeLookup finds a skill by its code name.
type SkillCodeLookup interface {
	GetSkillByCode(ctx context.Context, code string) (*refdata.Skill, error)
}

// SocketRequest is OpSocket's payload.
type SocketRequest struct {
	Action, Op        int
	Slot, Stone, Hole int
}

// DecodeSocketRequest reads the body the action byte says.
func DecodeSocketRequest(b []byte) (*SocketRequest, error) {
	bad := fmt.Errorf("session: decoding SocketRequest: % x", b)
	if len(b) < 2 {
		return nil, bad
	}
	r := &SocketRequest{Action: int(b[0]), Op: int(b[1])}
	rest := b[2:]
	switch {
	case r.Action == SocketActionCancel && r.Op == AlchemyOpSocketInsert && len(rest) == 0:
	case r.Action == SocketActionInsert && r.Op == AlchemyOpSocketInsert && len(rest) == 3:
		r.Slot, r.Stone, r.Hole = int(rest[0]), int(rest[1]), int(rest[2])
	case (r.Action == SocketActionMake && r.Op == AlchemyOpSocketMake ||
		r.Action == SocketActionRemove && r.Op == AlchemyOpSocketRemove) && len(rest) == 2:
		r.Slot, r.Hole = int(rest[0]), int(rest[1])
	default:
		return nil, bad
	}
	return r, nil
}

func sendSocket(sess *gateway.Session, data []byte) error {
	return sess.Send(&proto.Packet{Opcode: OpSocketResult, Data: data})
}

func socketRefused[C int | uint16](op int, code C) []byte {
	return []byte{alchemyRefused, byte(op), byte(code), byte(uint16(code) >> 8)}
}

var socketCancelled = []byte{alchemyOK, SocketActionCancel, AlchemyOpSocketInsert}

func (a *alchemist) handleSocket(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
	req, err := DecodeSocketRequest(p.Data)
	if err != nil {
		a.debug("socket: malformed request", "err", err)
		return nil
	}
	if a.Hub == nil || a.Inv == nil || a.Items == nil {
		return nil
	}
	ent, ok := a.Hub.EntityBySession(sess.ID())
	if !ok {
		return nil
	}
	charID := ent.CharacterID
	a.mu.Lock()
	pending := a.jobs[charID]
	if req.Action == SocketActionCancel && pending != nil && pending.op == AlchemyOpSocketInsert {
		delete(a.jobs, charID)
	}
	a.mu.Unlock()
	if req.Action == SocketActionCancel {
		if pending == nil || pending.op != AlchemyOpSocketInsert {
			return nil
		}
		return sendSocket(sess, socketCancelled)
	}
	if pending != nil {
		// OURS, as the alchemy start: the client never sends a second one.
		a.debug("socket: an operation is pending", "character_id", charID)
		return nil
	}
	if refuseScopedAlchemy(ctx, sess, ent, socketOpName(req.Op)) {
		return sendSocket(sess, socketRefused(req.Op, RuleErrScoped))
	}
	if req.Action != SocketActionInsert {
		a.runSocket(ctx, sess, charID, req, nil)
		return nil
	}
	// The start wants both slots in the bag and filled.
	job := &alchemyJob{op: AlchemyOpSocketInsert}
	for i, wire := range []int{req.Slot, req.Stone} {
		l, code := a.socketLoad(ctx, charID, wire)
		if code != alchemy.Success {
			return sendSocket(sess, socketRefused(req.Op, code))
		}
		job.slots[i] = l
	}
	a.mu.Lock()
	a.jobs[charID] = job
	a.mu.Unlock()
	alchemyAfter(AlchemyDelay, func() {
		a.mu.Lock()
		mine := a.jobs[charID] == job
		if mine {
			delete(a.jobs, charID)
		}
		a.mu.Unlock()
		if !mine {
			return
		}
		// As the alchemy run: nothing is spent for a character who left.
		if now, ok := a.Hub.EntityBySession(sess.ID()); !ok || now.CharacterID != charID {
			return
		}
		a.runSocket(context.Background(), sess, charID, req, job)
	})
	return nil
}

// socketLoad reads one wire slot of the bag.
func (a *alchemist) socketLoad(ctx context.Context, charID int64, wire int) (*alchemyLoaded, int) {
	if wire < AlchemyFirstBagSlot || wire > AlchemyLastBagSlot {
		return nil, alchemy.ErrSocketInvalidSlot
	}
	bag, err := a.Inv.List(ctx, charID)
	if err != nil {
		return nil, AlchemyErrEmptySlot
	}
	for _, s := range bag {
		if s.Index == wire-AlchemyFirstBagSlot {
			it, err := a.Items.GetItem(ctx, s.ItemID)
			if err != nil {
				return nil, alchemy.ErrSocketNotStuff
			}
			return &alchemyLoaded{bag: s.Index, item: it, slot: s}, alchemy.Success
		}
	}
	return nil, AlchemyErrEmptySlot
}

// errSocketRefused carries a refusal's code out of the transaction.
type errSocketRefused int

func (e errSocketRefused) Error() string { return fmt.Sprintf("socket refused: %#x", int(e)) }

// runSocket checks and commits one operation in one transaction and answers
// it. job is an insert's loaded slots, which must not have changed.
func (a *alchemist) runSocket(ctx context.Context, sess *gateway.Session, charID int64, req *SocketRequest, job *alchemyJob) {
	var target *alchemyLoaded
	var inst inventory.Instance
	err := txn.For(a.Inv).Run(ctx, func(ctx context.Context) error {
		bag, err := a.Inv.List(ctx, charID)
		if err != nil {
			return err
		}
		if job != nil && !alchemyUnchanged(bag, job) {
			return errAlchemyMoved
		}
		var code int
		if target, code = a.socketLoad(ctx, charID, req.Slot); code != alchemy.Success {
			return errSocketRefused(code)
		}
		if !isEquipment(target.item) {
			return errSocketRefused(alchemy.ErrSocketNotThisItem)
		}
		inst = target.slot.Instance()
		spend := -1
		switch req.Action {
		case SocketActionMake:
			if spend = a.socketTool(ctx, bag, 10); spend < 0 {
				return errSocketRefused(alchemy.ErrSocketNoMaterial)
			}
			if code := alchemy.CanMakeHole(inst.Sockets, target.item.MaxSockets, req.Hole); code != alchemy.Success {
				return errSocketRefused(code)
			}
			inst.Sockets[req.Hole] = inventory.Socket{Made: true}
		case SocketActionRemove:
			if spend = a.socketTool(ctx, bag, 9); spend < 0 {
				return errSocketRefused(alchemy.ErrSocketNoMaterial)
			}
			if code := alchemy.CanRemoveStone(inst.Sockets, req.Hole); code != alchemy.Success {
				return errSocketRefused(code)
			}
			inst.Sockets[req.Hole] = inventory.Socket{Made: true}
		case SocketActionInsert:
			stone := job.slots[1]
			if !itemKind(stone.item, 3, 3, 11, 8) {
				return errSocketRefused(alchemy.ErrSocketNotStuff)
			}
			ref := uint32(stone.slot.ItemID)
			suits := alchemy.SocketStoneSuits(int(stone.item.RestoreHPPct), target.item.TypeID3, target.item.TypeID4)
			if code := alchemy.CanInsertStone(inst.Sockets, req.Hole, ref, socketDegree(target.item), stone.item.ItemClass, suits); code != alchemy.Success {
				return errSocketRefused(code)
			}
			options := a.socketOptions(ctx, stone.item)
			if len(options) == 0 {
				return errSocketRefused(alchemy.ErrSocketNotStuff)
			}
			at := alchemy.RollSocketLevel(len(options), alchemyRand)
			inst.Sockets[req.Hole] = inventory.Socket{Made: true, Level: uint8(at + 1), Option: options[at], Stone: ref}
			spend = stone.bag
		}
		if err := a.Inv.SetInstance(ctx, charID, target.bag, inst); err != nil {
			return err
		}
		return a.Inv.RemoveItem(ctx, charID, spend, 1)
	})
	var refused errSocketRefused
	switch {
	case errors.As(err, &refused):
		a.debug("socket refused", "character_id", charID, "op", req.Op, "code", int(refused))
		_ = sendSocket(sess, socketRefused(req.Op, int(refused)))
		return
	case err != nil:
		a.debug("socket interrupted", "character_id", charID, "op", req.Op, "err", err)
		_ = sendSocket(sess, socketCancelled)
		return
	}
	info, ok := itemInfoFor(ctx, a.Items, target.bag, target.slot.ItemID, inst)
	if !ok {
		return
	}
	a.debug("socket done", "character_id", charID, "op", req.Op, "hole", req.Hole, "option", inst.Sockets[req.Hole].Option)
	_ = sendSocket(sess, AppendItemRecord([]byte{alchemyOK, byte(req.Action), byte(req.Slot)}, info))
}

// socketTool is the bag index of the first tool of kind 3/3/11/t4, or -1.
func (a *alchemist) socketTool(ctx context.Context, bag []inventory.Slot, t4 int) int {
	at := -1
	for _, s := range bag {
		if at >= 0 && s.Index > at {
			continue
		}
		if it, err := a.Items.GetItem(ctx, s.ItemID); err == nil && itemKind(it, 3, 3, 11, t4) {
			at = s.Index
		}
	}
	return at
}

// socketDegree is FUN_004775a0 on an equipment item: its class's degree.
func socketDegree(it *refdata.Item) int {
	if it.ItemClass <= 0 {
		return 0
	}
	return (it.ItemClass-1)/3 + 1
}

// maxSocketLevels bounds the search for a stone's levels (MEASURED: 5).
const maxSocketLevels = 9

// socketOptions are the skills a stone can give, by level.
func (a *alchemist) socketOptions(ctx context.Context, stone *refdata.Item) []uint32 {
	if a.Skills == nil {
		return nil
	}
	var out []uint32
	for n := 1; n <= maxSocketLevels; n++ {
		sk, err := a.Skills.GetSkillByCode(ctx, fmt.Sprintf("SKILL_%s_%02d", stone.CodeName, n))
		if err != nil || sk == nil || sk.ID <= 0 || sk.ID > 0xffff {
			break
		}
		out = append(out, uint32(sk.ID))
	}
	return out
}

// socketSkills are the skills of the stones in what characterID wears. An
// item that counts for nothing (broken, or its requirement not met) gives
// none, as with its options.
func socketSkills(ctx context.Context, characterID int64) []int64 {
	eq, _ := gearStores()
	if eq == nil {
		return nil
	}
	worn, err := countedWorn(ctx, eq, characterID)
	if err != nil {
		return nil
	}
	var out []int64
	for _, e := range worn {
		if durability.IsBroken(e.Durability) {
			continue
		}
		for _, h := range e.Sockets {
			if h.Filled() {
				out = append(out, int64(h.Option))
			}
		}
	}
	return out
}

// socketSkillGranted reports whether a worn stone puts skillID in
// characterID's book: wearing the item adds each filled hole's skill, taking
// it off removes it (READ, CSocketOptionOP::PutonTheBindingItem 0x66e200 and
// 0x66e2a0).
func socketSkillGranted(ctx context.Context, characterID, skillID int64) bool {
	return slices.Contains(socketSkills(ctx, characterID), skillID)
}
