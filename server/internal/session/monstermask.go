package session

import (
	"context"
	"encoding/binary"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The Rogue's Mask of the Monster (round 1152), two steps:
//
//   - The skill ('mcap' {level, item}) puts a dead monster into a mask item.
//     READ: the gate takes a dead general monster no higher than the level, not an
//     NPC thief, NPC hunter or quest monster (TypeID4 2, 3, 4: s:0x4893d0,
//     s:0x489390, s:0x561020); the effect adds one item holding the monster's
//     RefObjID (s:0x593f50).
//   - The item (TypeID 3/2/2, CGItemMonsterCapsule) casts the skill its
//     Desc128_1 names with that id (s:0x493c30), 'msch' 1: for its time the
//     character has the monster's body and speeds (s:0x4f00f0), swings its
//     first skill (s:0x59e650), and each hit deals a roll from the
//     character's level alone (s:0x40f890).

// MaskSpecies is what a mask needs of a monster's row.
type MaskSpecies struct {
	RefObjID int64
	CodeName string
	Level    int
	TypeID4  int
	// Skill is the row's first skill, the shape's plain attack.
	Skill               int64
	WalkSpeed, RunSpeed float64
}

var maskSpeciesOf atomic.Pointer[func(int64) (MaskSpecies, bool)]

// SetMaskSpecies sets the monster rows' lookup by RefObjID (cmd/server).
// Without one a mask catches nothing.
func SetMaskSpecies(f func(refObjID int64) (MaskSpecies, bool)) { maskSpeciesOf.Store(&f) }

func maskSpecies(ref int64) (MaskSpecies, bool) {
	f := maskSpeciesOf.Load()
	if f == nil || *f == nil || ref <= 0 {
		return MaskSpecies{}, false
	}
	return (*f)(ref)
}

// monsterCorpseTime is how long a dead monster can be caught. OURS: the
// original's is the row's DecayTime, which the server's table does not carry;
// 5 s is the ordinary rows'.
const monsterCorpseTime = 5 * time.Second

type monsterCorpse struct {
	monster combat.Monster
	until   time.Time
}

// monsterCorpses are the monsters that died within monsterCorpseTime: the hub
// drops a monster at its death.
var monsterCorpses = struct {
	sync.Mutex
	byID map[int64]*monsterCorpse
}{byID: map[int64]*monsterCorpse{}}

// noteMonsterCorpse keeps m, dead at now, for a mask.
func noteMonsterCorpse(m combat.Monster, now time.Time) {
	if m.RefObjID <= 0 || m.Structure {
		return
	}
	c := &monsterCorpses
	c.Lock()
	defer c.Unlock()
	c.byID[m.ID] = &monsterCorpse{monster: m, until: now.Add(monsterCorpseTime)}
	for id, k := range c.byID {
		if !now.Before(k.until) {
			delete(c.byID, id)
		}
	}
}

func corpseOf(id int64, now time.Time) (combat.Monster, bool) {
	c := &monsterCorpses
	c.Lock()
	defer c.Unlock()
	k := c.byID[id]
	if k == nil {
		return combat.Monster{}, false
	}
	return k.monster, now.Before(k.until)
}

// takeCorpse is corpseOf, the corpse gone with it (OURS: one mask a corpse).
func takeCorpse(id int64, now time.Time) (combat.Monster, bool) {
	m, ok := corpseOf(id, now)
	if ok {
		monsterCorpses.Lock()
		delete(monsterCorpses.byID, id)
		monsterCorpses.Unlock()
	}
	return m, ok
}

// maskReach is how far from the corpse the skill works (OURS: its row's range
// is 0).
const maskReach = 100.0

// Refusals of a capture: 0x3033 and 0x3035's texts; the bag's is OURS.
const (
	maskClassRefusal = "UIIT_STT_SKILL_USE_FAIL_MONSTER_CLASS"
	maskLevelRefusal = "UIIT_STT_SKILL_USE_FAIL_TARGET_LV"
	maskBagRefusal   = "inventory full"
)

// captureRefusal is the gate a capture of monster id meets, "" when it may.
func captureRefusal(ctx context.Context, d combatDeps, sess *gateway.Session, characterID, id int64, row *refdata.Skill, now time.Time) string {
	m, ok := corpseOf(id, now)
	caster, in := sessionEntity(d.hub, sess)
	if !ok || !in || m.Zone != caster.Zone {
		return invalidTargetRefusal
	}
	sp, ok := maskSpecies(m.RefObjID)
	if !ok || sp.TypeID4 == jobs.MobNPCThief || sp.TypeID4 == jobs.MobNPCHunter || sp.TypeID4 == mobQuest {
		return invalidTargetRefusal
	}
	// READ s:0x58cc70: GetMonsterClass (s:0x4c1c60, the party's bit left out)
	// must be 0, a general monster.
	if m.Rarity != 0 {
		return maskClassRefusal
	}
	if m.Level > int(row.Runs().Value("mcap", 0)) {
		return maskLevelRefusal
	}
	if math.Hypot(m.X-caster.Pos.X, m.Z-caster.Pos.Z) > maskReach {
		return "too far away"
	}
	if maskItem(ctx, d.items) == nil {
		return invalidTargetRefusal
	}
	if slots, err := d.inv.List(ctx, characterID); err != nil || len(slots) >= inventory.PlacementCapacityOf(ctx, d.inv, characterID) {
		return maskBagRefusal
	}
	return ""
}

// mobQuest is a quest monster's TypeID4 (0x561020's 0x2000).
const mobQuest = 4

// maskItemCode is the mask's item. By name: 'mcap' value[1] is its id in the
// client's own table, and a server's item ids may differ from it.
const maskItemCode = "ITEM_ETC_TRANS_MONSTER"

func maskItem(ctx context.Context, items combat.ItemLookup) *refdata.Item {
	byCode, ok := items.(itemByCode)
	if !ok {
		return nil
	}
	it, err := byCode.GetItemByCode(ctx, maskItemCode)
	if err != nil || it == nil || !isMonsterMask(it) {
		return nil
	}
	return it
}

// isMonsterMask is CGItemMonsterCapsule's TypeID, 3/2/2.
func isMonsterMask(it *refdata.Item) bool {
	return it.TypeID1 == equipment.TypeItem && it.TypeID2 == 2 && it.TypeID3 == 2
}

// maskItemTail is a mask's record after its RefItemID: the monster's u32
// RefObjID, 0 for none (READ c:0x8bea9c), which its tooltip names.
func maskItemTail(inst inventory.Instance) []byte {
	return binary.LittleEndian.AppendUint32(nil, uint32(inst.Variance))
}

// captureMonster gives characterID the mask of m. The instance's
// Variance holds the monster's RefObjID, as the original's item its own word:
// it goes wherever the item goes.
func captureMonster(ctx context.Context, d combatDeps, sess *gateway.Session, characterID int64, m combat.Monster) {
	it := maskItem(ctx, d.items)
	if it == nil {
		return
	}
	if err := d.inv.AddItemInstance(ctx, characterID, it.ID, 1, inventory.Instance{Variance: uint64(m.RefObjID), Durability: -1}); err != nil {
		slog.Warn("monster mask: not given", "character_id", characterID, "monster", m.CodeName, "err", err)
		return
	}
	slog.Info("monster mask: caught", "character_id", characterID, "monster", m.CodeName, "ref", m.RefObjID)
	if slots, err := d.inv.List(ctx, characterID); err == nil {
		_ = sess.Send(bagListPacket(ctx, d.inv, characterID, slots, d.items))
	}
}

// monsterShape is the disguise of a character in sp's shape: a snapshot with
// the monster's RefObjID for its model and its code name where a character's
// has the gender, so the client finds the row by name.
func monsterShape(sp MaskSpecies) string {
	return string((&EntitySnapshot{HasModel: true, RefObjID: uint32(sp.RefObjID), Gender: sp.CodeName}).EncodeEntered())
}

// shapeOf is the monster whose shape characterID has.
func shapeOf(characterID int64) (MaskSpecies, bool) {
	for _, r := range buffBooks.Active(characterID) {
		if r.Transform == 1 {
			return shapeIn(r.Disguise)
		}
	}
	return MaskSpecies{}, false
}

// shapeIn is the monster of a monsterShape disguise.
func shapeIn(disguise string) (MaskSpecies, bool) {
	if disguise == "" {
		return MaskSpecies{}, false
	}
	s, err := DecodeEntityEntered([]byte(disguise))
	if err != nil {
		return MaskSpecies{}, false
	}
	return maskSpecies(int64(s.RefObjID))
}

// shapeAttackRow is the plain attack of a character in a monster's shape.
func shapeAttackRow(ctx context.Context, characterID int64, skills SkillRefStore) *refdata.Skill {
	sp, ok := shapeOf(characterID)
	if !ok || sp.Skill <= 0 {
		return nil
	}
	row, err := skills.GetSkill(ctx, sp.Skill)
	if err != nil {
		return nil
	}
	return row
}

// shapeDamage is Formula_RollLevelDamage (s:0x40f890) of the attacker's level:
// 5 x level up to 10 x level - 1.
func shapeDamage(level int) int {
	return max(level, 1)*5 + rand.IntN(max(level, 1)*5)
}

// Refusals of a mask's use, the original's codes (s:0x58de4d..).
const (
	shapeLevelRefusal = "your level is too low for that monster"
	shapeStateRefusal = "that cannot be used now"
)

// useMonsterMask is CGItemMonsterCapsule's use (s:0x493c30): the bound skill
// cast on the user with the caught monster; the mask is spent.
func useMonsterMask(ctx context.Context, sess *gateway.Session, fail func(string) error, inv inventory.Store,
	items combat.ItemLookup, hub *world.Hub, characterID int64, it *refdata.Item, held inventory.Slot, have int) error {
	hub = hub.For(sess)
	sp, ok := maskSpecies(int64(held.Variance))
	bySkill, can := items.(skillByCode)
	if !ok || !can {
		return fail("that cannot be used")
	}
	row, err := bySkill.GetSkillByCode(ctx, boundSkillCode(it))
	if err != nil || row == nil || row.Runs().Value("msch", 0) != 1 {
		return fail("that cannot be used")
	}
	e, in := hub.EntityBySession(sess.ID())
	if !in || e.Life != world.LifeAlive {
		return fail(shapeStateRefusal)
	}
	// READ, the gate's order: Berserk 0x3031, the level 0x3008, then a job,
	// a mount or sitting 0x3009.
	if berserkActive(characterID) {
		return fail("Cannot transform during Berserk.")
	}
	if e.Level < sp.Level {
		return fail(shapeLevelRefusal)
	}
	if inJobMode(ctx, characterID) || riderMount(characterID) != nil || motions.state(characterID, time.Now()) == MotionSit {
		return fail(shapeStateRefusal)
	}
	l := buffLock(characterID)
	l.Lock()
	spec := buffSpec(row, characterID)
	if r := buffBooks.CheckOverlap(characterID, spec); r != buff.NotRefused || transformActive(characterID) {
		l.Unlock()
		return fail(overlapRefusal)
	}
	if err := inv.RemoveItem(ctx, characterID, held.Index, 1); err != nil {
		l.Unlock()
		return fail("using failed")
	}
	started := startBuffWithLook(zoneOf(hub, characterID), row, characterID, characterID, useItemClock(), monsterShape(sp))
	l.Unlock()
	if started != startDone {
		if backErr := inv.AddItemInstance(ctx, characterID, held.ItemID, 1, held.Instance()); backErr != nil {
			slog.Warn("monster mask: the mask could not be returned", "character_id", characterID, "err", backErr)
		}
		slog.Warn("monster mask: shape not taken", "character_id", characterID, "monster", sp.CodeName)
		return sendUseResult(sess, &UseItemResult{Error: "that cannot be used", Code: 5, Remaining: int32(have)})
	}
	// The hide buff ends after the capsule's skill starts (s:0x493d52).
	breakHide(hub, characterID, 0xFF)
	slog.Info("monster mask: shape taken", "character_id", characterID, "monster", sp.CodeName)
	return sess.Send(&proto.Packet{Opcode: OpUseItemResult, Data: (&UseItemResult{Remaining: int32(have - 1)}).Encode()})
}

// endMonsterShape ends characterID's shape (READ s:0x4ec640: mounting does).
func endMonsterShape(hub *world.Hub, characterID int64) {
	if _, ok := shapeOf(characterID); !ok {
		return
	}
	l := buffLock(characterID)
	l.Lock()
	defer l.Unlock()
	ended, sp := buffBooks.EndWhere(characterID, func(r buff.Record) bool { return r.Transform == 1 })
	broadcastBuffEnd(zoneOf(hub, characterID), characterID, ended, sp)
}
