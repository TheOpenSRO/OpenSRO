package session

// The skill withdrawal (round 895): lowering or forgetting a learned skill
// and lowering a mastery, paid for with one potion a level. Retail's own
// wire and rules, READ out of SR_GameServer.exe (s:) and sro_client.exe (c:);
// docs/protocol/skill_withdraw.md has the whole reading.
//
//	C->S 0x7202 {u32 potion item id, u32 skill id, u8 target level}   lower / forget a skill
//	C->S 0x7203 {u32 potion item id, u32 mastery id, u8 target level} lower a mastery
//	S->C 0xB202 {u8 1, u32 skill id} | {u8 2, u16 code}
//	S->C 0xB203 {u8 1, u32 mastery id, u8 level} | {u8 2, u16 code}
//	S->C 0x3204 {}                                                     open the withdrawal window (herbalist)
//
// READ: the senders c:0x820e30 / c:0x820f10 write 4, 4 and 1 bytes; the
// handlers s:0x5169d0 (GObjPC_HandleSkillMsg_202) and s:0x516bb0 (_203) read
// u32, u32, u8, resolve the item and compare its code name with the three
// potions (CompareStringA, case-insensitive): ITEM_QSP_ALL_POTION_1_01 sets
// flags 3 (gold charged, potions used, 80 % of the SP back) and
// ITEM_MALL_SKILL_RESTORATION_POTION / ITEM_QNO_RM_OLDWOMAN_2_02 flags 6
// (potions used, the whole SP back, no gold). Any other item, or one that
// does not resolve, gets no answer at all (s:0x516a68, s:0x516b12). Neither
// handler tests the NPC, the distance or the character's level: the level-20
// gate is the herbalist's talk line alone (npcspawn.WithdrawSkill).
//
// The validators (s:0x59f410 skill, s:0x59f610 mastery) and the executors
// (s:0x59f8b0, s:0x59fd60) are withdrawBook.skill and .mastery below, step by
// step in their order. A refusal answers {2, code} at once (s:0x516b54,
// s:0x516d4b); a success answers {1, ...} after the executor's database job
// (AQ_SkillManager_SendQueryReply s:0x59edc0 cases 2 and 3) and the character
// stat block follows (vslot 0x538, 0x303D; OpenSRO's OpCharacterStatsResult,
// pushOwnerStats).
//
// What the executor sends on the way, in its order, each as OpenSRO already
// tells its client the same change:
//   - the potions (DelItem_EXT, reason 3, one a level, from the first bag slot
//     on, s:0x59f7b0): the bag list (OpInventoryListResult), as the ammunition
//     reload does -- the packet DelItem_EXT emits is not read (OPEN);
//   - the gold (OffsetGold(-cost, 9, 1, 0), flags & 1 only): 0x304E kind 1,
//     unshown (charmsg.EncodeGold);
//   - the SP (OffsetSkillPoint(+sp, 1), then FUN_004e3fb0(2, 1)): 0x304E kind 2
//     (charmsg.EncodeSkillPoints);
//   - a skill's running buffs (0xB072 {1, token} per record whose
//     SkillActionHandler(6) answers 3, s:0x59faaf..0x59faed): OpenSRO's
//     OpBuffEnd, which is how its client hears any buff end. Its passive is
//     dropped and the remaining level's re-applied (s:0x59fc38..0x59fc69):
//     invalidatePassives recomputes them from what is known.
//
// OURS: the five stores are written in one transaction (txn.Runner), where
// the engine writes its memory first and its database job after; a store
// failure answers 0x7803 (the executor's own answer to a failed submit,
// FUN_004e7350).

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The withdrawal's opcodes (READ, see the file comment).
const (
	OpSkillWithdraw         uint16 = 0x7202
	OpMasteryWithdraw       uint16 = 0x7203
	OpSkillWithdrawResult   uint16 = 0xB202
	OpMasteryWithdrawResult uint16 = 0xB203
	// OpSkillWithdrawWindow opens the withdrawal window with the herbalist's
	// potion (CQSP_ALL_POTION_1 s:0x88b8a5..0x88b8dd sends it empty; the
	// client's c:0x87fe00 opens window type 2).
	OpSkillWithdrawWindow uint16 = 0x3204
)

// The three potions the handlers take (READ, s:0x516a5f..0x516b12).
const (
	PotionHerbalist   = "ITEM_QSP_ALL_POTION_1_01"
	PotionRestoration = "ITEM_MALL_SKILL_RESTORATION_POTION"
	PotionOldWoman    = "ITEM_QNO_RM_OLDWOMAN_2_02"
)

// The flags a potion sets (READ): bit 0 charges gold, bit 1 uses the
// potions, bit 2 gives the whole SP back.
const (
	withdrawCharged  = 1
	withdrawConsumes = 2
	withdrawFullSP   = 4
)

// withdrawResultOK and withdrawResultFail are the replies' first byte.
const (
	withdrawResultOK   byte = 1
	withdrawResultFail byte = 2
)

// WithdrawFlags is the flags the potion code name sets, and false for any
// other item (no answer at all).
func WithdrawFlags(codeName string) (int, bool) {
	switch {
	case strings.EqualFold(codeName, PotionHerbalist):
		return withdrawCharged | withdrawConsumes, true
	case strings.EqualFold(codeName, PotionRestoration), strings.EqualFold(codeName, PotionOldWoman):
		return withdrawConsumes | withdrawFullSP, true
	}
	return 0, false
}

// WithdrawRequest is 0x7202's and 0x7203's body: the potion's item id, the
// skill's id (the level now learned) or the mastery's, and the level to end
// at -- 0 forgets the skill or takes the mastery to 0.
type WithdrawRequest struct {
	PotionID uint32
	ID       uint32
	Target   uint8
}

// Encode writes the request as the client's senders do.
func (r WithdrawRequest) Encode() []byte {
	out := binary.LittleEndian.AppendUint32(nil, r.PotionID)
	out = binary.LittleEndian.AppendUint32(out, r.ID)
	return append(out, r.Target)
}

// DecodeWithdrawRequest reads the request; false when it is short.
func DecodeWithdrawRequest(b []byte) (WithdrawRequest, bool) {
	if len(b) < 9 {
		return WithdrawRequest{}, false
	}
	return WithdrawRequest{PotionID: binary.LittleEndian.Uint32(b), ID: binary.LittleEndian.Uint32(b[4:]), Target: b[8]}, true
}

// EncodeWithdrawFail is either reply's refusal: {2, u16 code}.
func EncodeWithdrawFail(code uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{withdrawResultFail}, code)
}

// EncodeSkillWithdrawOK is 0xB202's success: {1, u32 id} -- the level left's
// skill id, or the removed skill's when it was forgotten (case 2 of
// s:0x59edc0: `new != 0 ? new : old`).
func EncodeSkillWithdrawOK(id uint32) []byte {
	return binary.LittleEndian.AppendUint32([]byte{withdrawResultOK}, id)
}

// EncodeMasteryWithdrawOK is 0xB203's success: {1, u32 mastery, u8 level}.
func EncodeMasteryWithdrawOK(mastery uint32, level uint8) []byte {
	return append(binary.LittleEndian.AppendUint32([]byte{withdrawResultOK}, mastery), level)
}

// withdrawBook is what the validators read: the character's learned skills,
// masteries, gold and potions, and the two tables the prices come from.
type withdrawBook struct {
	// known is every learned skill row. OpenSRO keeps one row per learned
	// level (the learn path adds level N beside N-1); the engine keeps one
	// learned entry per group, the top level, which tops gives.
	known     []*refdata.Skill
	masteries map[int64]int
	country   int
	gold      int64
	potions   int
	// goldMin is LevelGold_GetMin at the character's MaxLevel (vslot 0x128,
	// s:0x410c80): leveldata.Table.GoldMin.
	goldMin int64
	// upCost is a mastery's raise cost from level L (masteryUpCost: what the
	// raise charged, leveldata column 2).
	upCost func(level int) int
}

// skillPlan is what a passed skill withdrawal does.
type skillPlan struct {
	ref     *refdata.Skill
	removed []int64 // every learned level above the target
	newID   int64   // the target level's row; 0 when forgotten
	cost    int64
	sp      int
	n       int
}

// masteryPlan is what a passed mastery withdrawal does.
type masteryPlan struct {
	cur, target int
	cost        int64
	sp          int
	n           int
}

// tops is the learned entry per group: the highest learned level's row.
// A row with no group stands for itself.
func (b *withdrawBook) tops() map[int64]*refdata.Skill {
	out := map[int64]*refdata.Skill{}
	for _, s := range b.known {
		key := s.GroupID
		if key == 0 {
			key = -s.ID
		}
		if cur, ok := out[key]; !ok || s.BasicLevel > cur.BasicLevel {
			out[key] = s
		}
	}
	return out
}

// withdrawMasteryLevel is the link's m in the gold cost: the level byte of
// the first mastery slot with a non-zero id (s:0x410c80; +0xa0/+0xa4 ids,
// +0xa8/+0xa9 levels). OURS for a row with neither slot: 0 (the engine keeps
// whatever its register held; every player skill has Mastery1).
func withdrawMasteryLevel(s *refdata.Skill) int {
	switch {
	case s.Mastery1 != 0:
		return s.MasteryLevel1
	case s.Mastery2 != 0:
		return s.MasteryLevel2
	}
	return 0
}

// skill is SkillWithdraw_Validate (s:0x59f410) and the executor's own checks
// (s:0x59f8b0 steps 3-6), in their order; skill.WithdrawOK and the plan, or
// the refusal.
func (b *withdrawBook) skill(skillID int64, target, flags int) (uint16, skillPlan) {
	tops := b.tops()
	// 1. SkillBook::ResolveUsableSkillRef: the learned entry. A lower level
	// of a learned group is not one (the engine keeps only the top).
	var ref *refdata.Skill
	for _, s := range tops {
		if s.ID == skillID {
			ref = s
		}
	}
	if ref == nil {
		return skill.WithdrawFailNotLearn, skillPlan{}
	}
	// 2. A target at or above the level.
	if target != 0 && ref.BasicLevel <= target {
		return skill.WithdrawFailInvalidLevel, skillPlan{}
	}
	// The chain below the learned level, top first: the levels removed
	// (above the target) and the one kept (at it).
	plan := skillPlan{ref: ref}
	var levels []int
	for _, s := range b.known {
		if s.GroupID == 0 || s.GroupID != ref.GroupID {
			if s.ID == ref.ID {
				plan.removed = append(plan.removed, s.ID)
				levels = append(levels, withdrawMasteryLevel(s))
				plan.sp += s.ReqLearnSP
			}
			continue
		}
		switch {
		case s.BasicLevel > target && s.BasicLevel <= ref.BasicLevel:
			plan.removed = append(plan.removed, s.ID)
			levels = append(levels, withdrawMasteryLevel(s))
			plan.sp += s.ReqLearnSP
		case target > 0 && s.BasicLevel == target:
			plan.newID = s.ID
		}
	}
	sort.Slice(plan.removed, func(i, j int) bool { return plan.removed[i] < plan.removed[j] })
	// 3. The gold, when the potion charges it (Formula_SkillWithdrawGoldCost
	// s:0x410c80: per removed link).
	if flags&withdrawCharged != 0 {
		plan.cost = skill.WithdrawCostForLevels(b.goldMin, levels)
		if plan.cost == 0 {
			return skill.WithdrawFailUnknown, skillPlan{}
		}
		if b.gold < plan.cost {
			return skill.WithdrawFailNotEnoughGold, skillPlan{}
		}
	}
	// 4. The levels removed.
	plan.n = ref.BasicLevel - target
	if plan.n < 1 {
		return skill.WithdrawFailUnknown, skillPlan{}
	}
	// 5. One potion a level (CheckPotions in its check mode).
	if b.potions < plan.n {
		return skill.WithdrawFailNotEnoughItem, skillPlan{}
	}
	// 6. Another learned skill that needs this group: at all (forget), or
	// above the target.
	for _, s := range tops {
		if s.ID == ref.ID {
			continue
		}
		for _, req := range [][2]int64{{s.ReqLearnSkill1, s.ReqLearnSkillLevel1},
			{s.ReqLearnSkill2, s.ReqLearnSkillLevel2}, {s.ReqLearnSkill3, s.ReqLearnSkillLevel3}} {
			if req[0] == 0 || req[0] != ref.GroupID {
				continue
			}
			if target == 0 || int64(target) < req[1] {
				return skill.WithdrawFailDependency, skillPlan{}
			}
		}
	}
	// The executor's own (s:0x59f8b0): the SP (FUN_00410ea0), 0 refused;
	// then the target level's link, none refused.
	plan.sp = skill.WithdrawRefund(plan.sp, flags&withdrawFullSP != 0)
	if plan.sp == 0 {
		return skill.WithdrawFailUnknown, skillPlan{}
	}
	if target > 0 && plan.newID == 0 {
		return skill.WithdrawFailUnknown, skillPlan{}
	}
	return skill.WithdrawOK, plan
}

// mastery is the mastery validator (s:0x59f610) and the executor's checks
// (s:0x59fd60 steps 2-4), in their order.
func (b *withdrawBook) mastery(masteryID int64, target, flags int) (uint16, masteryPlan) {
	// 1. FUN_0059d6f0: the learned mastery. A character holds its race's
	// masteries, a level-0 one included (_AddNewChar seeds them).
	if !skill.HoldsMastery(b.country, masteryID) {
		return skill.WithdrawFailNotLearn, masteryPlan{}
	}
	plan := masteryPlan{cur: b.masteries[masteryID], target: target}
	// 2. A target at or above the level (0 allowed).
	if target != 0 && plan.cur <= target {
		return skill.WithdrawFailInvalidLevel, masteryPlan{}
	}
	// 3. The gold (s:0x410df0): Σ over L = target .. cur-1 of the per-link
	// term with L as its m.
	if flags&withdrawCharged != 0 {
		var levels []int
		for l := target; l < plan.cur; l++ {
			levels = append(levels, l)
		}
		plan.cost = skill.WithdrawCostForLevels(b.goldMin, levels)
		if plan.cost == 0 {
			return skill.WithdrawFailUnknown, masteryPlan{}
		}
		if b.gold < plan.cost {
			return skill.WithdrawFailNotEnoughGold, masteryPlan{}
		}
	}
	// 4. The levels and the potions, when the potion is used.
	plan.n = plan.cur - target
	if flags&withdrawConsumes != 0 {
		if plan.n < 1 {
			return skill.WithdrawFailUnknown, masteryPlan{}
		}
		if b.potions < plan.n {
			return skill.WithdrawFailNotEnoughItem, masteryPlan{}
		}
	}
	// 5. A learned skill that needs the mastery above the target.
	for _, s := range b.tops() {
		if (s.Mastery1 == masteryID && target < s.MasteryLevel1) || (s.Mastery2 == masteryID && target < s.MasteryLevel2) {
			return skill.WithdrawFailDependency, masteryPlan{}
		}
	}
	// The executor's SP (SumMasteryUpCost s:0x410f10): what each raise from
	// L = max(target, 1) .. cur-1 cost; 0 refused except 1 -> 0.
	sp := 0
	if b.upCost != nil {
		for l := plan.cur - 1; l >= max(target, 1); l-- {
			sp += b.upCost(l)
		}
	}
	plan.sp = skill.WithdrawRefund(sp, flags&withdrawFullSP != 0)
	if plan.sp == 0 && !(plan.cur == 1 && target == 0) {
		return skill.WithdrawFailUnknown, masteryPlan{}
	}
	return skill.WithdrawOK, plan
}

// SkillWithdrawDeps is what the withdrawal reads and writes.
type SkillWithdrawDeps struct {
	Chars  character.Store
	Inv    inventory.Store
	Items  ItemLookup
	Refs   SkillRefStore
	Skills skill.Store
	Hub    *world.Hub
	Logger *slog.Logger
}

var withdrawRT atomic.Pointer[SkillWithdrawDeps]

func (d *SkillWithdrawDeps) logger() *slog.Logger {
	if d.Logger != nil {
		return d.Logger
	}
	return slog.Default()
}

// SkillWithdrawHandler answers 0x7202 and 0x7203 and makes d the one the
// herbalist's talk line asks about the potion (withdrawWindowFor).
func SkillWithdrawHandler(d SkillWithdrawDeps) gateway.Handler {
	dd := d
	withdrawRT.Store(&dd)
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpSkillWithdraw && p.Opcode != OpMasteryWithdraw {
			return nil
		}
		d := d
		d.Hub = d.Hub.For(sess)
		d.handle(ctx, sess, p)
		return nil
	}
}

// potionStacks is the bag's stacks of itemID, in slot order, and their sum.
func potionStacks(ctx context.Context, inv inventory.Store, characterID, itemID int64) ([]inventory.Slot, int) {
	slots, err := inv.List(ctx, characterID)
	if err != nil {
		return nil, 0
	}
	var out []inventory.Slot
	n := 0
	for _, s := range slots {
		if s.ItemID == itemID && s.Quantity > 0 {
			out = append(out, s)
			n += s.Quantity
		}
	}
	return out, n
}

// book reads characterID's withdrawBook; nil when a store cannot be read.
func (d *SkillWithdrawDeps) book(ctx context.Context, characterID, potionID int64) *withdrawBook {
	c, err := d.Chars.GetByID(ctx, characterID)
	if err != nil || c == nil {
		return nil
	}
	ids, err := d.Skills.KnownSkills(ctx, characterID)
	if err != nil {
		return nil
	}
	levels, err := d.Skills.MasteryLevels(ctx, characterID)
	if err != nil {
		return nil
	}
	b := &withdrawBook{masteries: levels, country: characterCountry(c), gold: c.Gold, upCost: masteryUpCost}
	for _, id := range ids {
		if r, err := d.Refs.GetSkill(ctx, id); err == nil && r != nil {
			b.known = append(b.known, r)
		}
	}
	_, b.potions = potionStacks(ctx, d.Inv, characterID, potionID)
	if levelTable != nil {
		b.goldMin = levelTable.GoldMin(c.HighestLevel())
	}
	return b
}

func (d *SkillWithdrawDeps) handle(ctx context.Context, sess *gateway.Session, p *proto.Packet) {
	reply := OpSkillWithdrawResult
	if p.Opcode == OpMasteryWithdraw {
		reply = OpMasteryWithdrawResult
	}
	e, ok := d.Hub.EntityBySession(sess.ID())
	if !ok || d.Chars == nil || d.Inv == nil || d.Items == nil || d.Refs == nil || d.Skills == nil {
		return
	}
	req, ok := DecodeWithdrawRequest(p.Data)
	if !ok {
		return
	}
	// The potion: unresolved, or not one of the three, gets no answer.
	it, err := d.Items.GetItem(ctx, int64(req.PotionID))
	if err != nil || it == nil {
		return
	}
	flags, ok := WithdrawFlags(it.CodeName)
	if !ok {
		return
	}
	cid := e.CharacterID
	fail := func(code uint16) {
		_ = sess.Send(&proto.Packet{Opcode: reply, Data: EncodeWithdrawFail(code)})
	}
	b := d.book(ctx, cid, it.ID)
	if b == nil {
		fail(skill.WithdrawFailUnknown)
		return
	}
	target := int(req.Target)
	var (
		code    uint16
		sp, n   int
		cost    int64
		sk      skillPlan
		mp      masteryPlan
		lowerer skill.MasterySetter
	)
	if p.Opcode == OpSkillWithdraw {
		code, sk = b.skill(int64(req.ID), target, flags)
		sp, n, cost = sk.sp, sk.n, sk.cost
		if code == skill.WithdrawOK {
			if _, can := d.Skills.(skill.Forgetter); !can {
				code = skill.WithdrawFailUnknown
			}
		}
	} else {
		code, mp = b.mastery(int64(req.ID), target, flags)
		sp, n, cost = mp.sp, mp.n, mp.cost
		if code == skill.WithdrawOK {
			var can bool
			if lowerer, can = d.Skills.(skill.MasterySetter); !can {
				code = skill.WithdrawFailUnknown
			}
		}
	}
	if code != skill.WithdrawOK {
		d.logger().Debug("skill withdrawal refused", "character_id", cid, "op", p.Opcode, "id", req.ID,
			"target", target, "potion", it.CodeName, "code", code)
		fail(code)
		return
	}
	err = txn.For(d.Inv, d.Chars, d.Skills).Run(ctx, func(ctx context.Context) error {
		// The potions, one a level, stack by stack from the first slot.
		if flags&withdrawConsumes != 0 {
			stacks, held := potionStacks(ctx, d.Inv, cid, it.ID)
			if held < n {
				return errWithdrawRefused(skill.WithdrawFailNotEnoughItem)
			}
			left := n
			for _, s := range stacks {
				k := min(left, s.Quantity)
				if err := d.Inv.RemoveItem(ctx, cid, s.Index, k); err != nil {
					return err
				}
				if left -= k; left == 0 {
					break
				}
			}
		}
		if flags&withdrawCharged != 0 {
			if err := d.Chars.DeductGold(ctx, cid, cost); err != nil {
				if errors.Is(err, character.ErrInsufficientGold) {
					return errWithdrawRefused(skill.WithdrawFailNotEnoughGold)
				}
				return err
			}
		}
		if p.Opcode == OpSkillWithdraw {
			f := d.Skills.(skill.Forgetter)
			for _, id := range sk.removed {
				if err := f.Forget(ctx, cid, id); err != nil {
					return err
				}
			}
		} else if err := lowerer.SetMasteryLevel(ctx, cid, int64(req.ID), target); err != nil {
			return err
		}
		_, err := d.Skills.AddSkillPoints(ctx, cid, sp)
		return err
	})
	var refused errWithdrawRefused
	switch {
	case errors.As(err, &refused):
		fail(uint16(refused))
		return
	case err != nil:
		d.logger().Warn("skill withdrawal failed", "character_id", cid, "err", err)
		fail(skill.WithdrawFailUnknown)
		return
	}
	d.logger().Info("skill withdrawn", "character_id", cid, "op", p.Opcode, "id", req.ID, "target", target,
		"potion", it.CodeName, "potions", n, "gold", cost, "sp", sp)
	d.afterWithdrawal(ctx, sess, cid, flags, sk, p.Opcode == OpSkillWithdraw)
	if p.Opcode == OpSkillWithdraw {
		id := sk.newID
		if id == 0 {
			id = sk.ref.ID
		}
		_ = sess.Send(&proto.Packet{Opcode: reply, Data: EncodeSkillWithdrawOK(uint32(id))})
	} else {
		_ = sess.Send(&proto.Packet{Opcode: reply, Data: EncodeMasteryWithdrawOK(req.ID, uint8(target))})
	}
	pushOwnerStats(cid)
}

// errWithdrawRefused is a refusal found inside the transaction (a store
// changed between the check and the write).
type errWithdrawRefused uint16

func (e errWithdrawRefused) Error() string { return "skill withdrawal refused" }

// afterWithdrawal tells the client what the executor changed, in its order:
// the bag, the gold, the SP, the withdrawn skill's buffs; then the passives
// and the stats are recomputed.
func (d *SkillWithdrawDeps) afterWithdrawal(ctx context.Context, sess *gateway.Session, cid int64, flags int, sk skillPlan, isSkill bool) {
	if flags&withdrawConsumes != 0 {
		if slots, err := d.Inv.List(ctx, cid); err == nil {
			_ = sess.Send(&proto.Packet{Opcode: OpInventoryListResult, Data: bagListResult(ctx, d.Inv, cid, slots, d.Items).Encode()})
		}
	}
	if flags&withdrawCharged != 0 {
		if c, err := d.Chars.GetByID(ctx, cid); err == nil && c != nil {
			_ = sess.Send(&proto.Packet{Opcode: charmsg.OpCharInfo, Data: charmsg.EncodeGold(c.Gold, false)})
		}
	}
	if total, err := d.Skills.SkillPoints(ctx, cid); err == nil {
		_ = sess.Send(&proto.Packet{Opcode: charmsg.OpCharInfo, Data: charmsg.EncodeSkillPoints(uint32(total), true)})
	}
	if isSkill {
		endWithdrawnBuffs(d.Hub, cid, sk.removed)
	}
	invalidatePassives(cid)
	character.InvalidateBonus(cid)
}

// endWithdrawnBuffs ends the running buffs of the withdrawn levels and tells
// the zone (s:0x59fa7c..0x59fb4e: every active record of the skill).
func endWithdrawnBuffs(hub *world.Hub, cid int64, removed []int64) {
	ids := map[int64]bool{}
	for _, id := range removed {
		ids[id] = true
	}
	l := buffLock(cid)
	l.Lock()
	defer l.Unlock()
	ended, sp := buffBooks.EndWhere(cid, func(r buff.Record) bool { return ids[r.SkillID] })
	if len(ended) > 0 && hub != nil {
		broadcastBuffEnd(zoneOf(hub, cid), cid, ended, sp)
	}
}

// withdrawWindowFor is the herbalist's "Withdrawing Skill" (talk id 10) for
// characterID: true when the window opens -- the character holds at least one
// ITEM_QSP_ALL_POTION_1_01 (CQSP_ALL_POTION_1's choice 6,
// InquireSameItem(.., "ITEM_QSP_ALL_POTION_1_01", ..) > 0, s:0x88b8a5).
func withdrawWindowFor(ctx context.Context, characterID int64) bool {
	d := withdrawRT.Load()
	if d == nil || d.Inv == nil || d.Items == nil {
		return false
	}
	slots, err := d.Inv.List(ctx, characterID)
	if err != nil {
		return false
	}
	for _, s := range slots {
		if s.Quantity <= 0 {
			continue
		}
		if it, err := d.Items.GetItem(ctx, s.ItemID); err == nil && it != nil && strings.EqualFold(it.CodeName, PotionHerbalist) {
			return true
		}
	}
	return false
}
