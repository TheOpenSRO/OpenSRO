package session

// Monsters give and receive status effects (round 659).
//
// internal/statuseffect holds the rules, each READ out of SR_GameServer.exe
// and cited there: how a skill's status run lands (statuseffect.Resolve), one
// record per slot (Holder.Put), the pass that expires and ticks them
// (Holder.Step), and what a state stops (CanMove, CanAct, SpeedPercent). This
// file wires them to OpenSRO's objects:
//
//   - a player's skill that lands on a monster applies its runs to it
//     (applyToMonster: skill.go, after the blow, and for a zero-damage cast);
//   - a monster's attack skill applies its runs to the character it lands on
//     (applyToCharacter: monsterStrike), never to one who is dead;
//   - RunStatusEffects steps every holder: a state's damage tick is dealt, a
//     killing tick on a monster pays its source exactly as a killing blow does
//     (grantKill + announceKill, combat.go), and a killing tick on a character
//     is the death a blow would be (finishKill, monsterstrike.go);
//   - a stunned, frozen or sleeping monster neither moves nor strikes, a
//     rooted one does not move, and frostbite and slow slow its next leg
//     (monsterai.go's two calls, heldByStatus and statusSpeed);
//   - every change of an object's mask goes to its zone as OpObjectStatus.
//
// Labels as everywhere: READ, MEASURED, INFERRED, OURS, OPEN.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ai"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// OpObjectStatus is an object's abnormal-state mask, server -> every session
// in the object's zone. The number is retail's 0x3057, and the payload is
// that message's flag-4 block (sro_client.exe's handler 0x8a9e30:
// `if (flags & 4) { Read(mask, 4); 0x9cd5e0(mask); 0x9d2220(mask, stream) }`,
// the second reading one level byte for each set bit in
// statuseffect.LevelBits, low bit first). READ, the block. OURS, the head:
// OpenSRO names an object by (owner kind, int64 id) where retail sends a u32
// unique id, and sends only flag 4 -- retail's flag 1 (HP) and 2 (MP) are not
// used, since OpMonsterDamaged and OpCharacterStatsResult already carry them.
//
//	u8  owner kind (OwnerCharacter 0, OwnerMonster 1, as OpBuffStart's)
//	i64 id
//	u16 cause  (retail's second field; 0)
//	u8  flags  (4)
//	u32 mask   (flags & 4)
//	u8  level  x one per set bit of mask & 0x17fefc0, low to high
const OpObjectStatus uint16 = 0x3057

// ObjectStatusFlagMask is 0x3057's abnormal-state flag. READ.
const ObjectStatusFlagMask = 0x4

// ObjectStatus is OpObjectStatus's payload.
type ObjectStatus struct {
	OwnerKind     uint8
	OwnerID       int64
	Mask          uint32
	Levels        []byte
	MyopiaPercent uint8 // OpenSRO: optional after the levels for afflicted players
}

func characterStatus(id int64, h *statuseffect.Holder) *ObjectStatus {
	return &ObjectStatus{OwnerKind: OwnerCharacter, OwnerID: id, Mask: h.Mask(), Levels: h.Levels(), MyopiaPercent: myopiaPercent(h)}
}

func (m *ObjectStatus) hasMyopia() bool {
	return m.OwnerKind == OwnerCharacter && m.Mask&statuseffect.MaskForSlot(statuseffect.SlotMyopia) != 0
}

// Encode writes the payload (little-endian, as every OpenSRO message).
func (m *ObjectStatus) Encode() []byte {
	out := []byte{m.OwnerKind}
	out = binary.LittleEndian.AppendUint64(out, uint64(m.OwnerID))
	out = binary.LittleEndian.AppendUint16(out, 0)
	out = append(out, ObjectStatusFlagMask)
	out = binary.LittleEndian.AppendUint32(out, m.Mask)
	out = append(out, m.Levels...)
	if m.hasMyopia() {
		out = append(out, m.MyopiaPercent)
	}
	return out
}

// DecodeObjectStatus reads a payload, taking one level byte per set bit the
// client reads one for.
func DecodeObjectStatus(data []byte) (*ObjectStatus, error) {
	if len(data) < 12 {
		return nil, errors.New("object status: short")
	}
	m := &ObjectStatus{OwnerKind: data[0], OwnerID: int64(binary.LittleEndian.Uint64(data[1:9]))}
	flags := data[11]
	rest := data[12:]
	if flags&ObjectStatusFlagMask == 0 {
		return m, nil
	}
	if len(rest) < 4 {
		return nil, errors.New("object status: short mask")
	}
	m.Mask = binary.LittleEndian.Uint32(rest)
	rest = rest[4:]
	for bit := 0; bit < 32; bit++ {
		b := uint32(1) << uint(bit)
		if m.Mask&b == 0 || statuseffect.LevelBits&b == 0 {
			continue
		}
		if len(rest) == 0 {
			return nil, errors.New("object status: short levels")
		}
		m.Levels = append(m.Levels, rest[0])
		rest = rest[1:]
	}
	if m.hasMyopia() && len(rest) > 0 {
		m.MyopiaPercent = min(100, rest[0])
	}
	return m, nil
}

// StatusTick is how often RunStatusEffects steps the holders. OURS: the
// engine's pass rate (AbnormalState_UpdateOwnerClear's caller) is not read;
// every state keeps its own millisecond clock, so this only bounds how late a
// tick or an expiry lands.
const StatusTick = 100 * time.Millisecond

// statusRuntime is every object's states.
type statusRuntime struct {
	mu   sync.RWMutex // what only reads takes it shared (round 1262)
	mobs map[int64]*statuseffect.Holder
	pcs  map[int64]*statuseffect.Holder
	// A monster's death clears chanceMemory under its numeric ID. Keep
	// recovery independent so it cannot reset the streak of a player
	// with that ID. Within this tracker, monsters use monsterKey.
	recovery *combat.ChanceTracker
	// cdeps are what a kill by a tick pays through (grantKill, announceKill),
	// rebound by every player cast that lands a state; sdeps what a
	// character's death by a tick goes through (finishKill), rebound by every
	// monster blow that does. Each call passes the process's one set of
	// stores, so the latest is the same as the first. mons is the monster
	// hub a tick's caster is looked up in (RunStatusEffects, or the latest
	// cast's).
	cdeps combatDeps
	sdeps strikeDeps
	mons  *combat.Hub
	// mobDeps are the deps of the monsters of an instance (round 869,
	// gameworlds.go): an instance's monster is looked up, damaged and told
	// about through its own world's hubs, and a cast there never rebinds
	// cdeps / mons, which stay the open world's.
	mobDeps map[int64]combatDeps
	// legPct is the speed percent each monster's current leg was started at
	// (statusSpeed), for the republish when its states change (heldByStatus).
	legPct map[int64]int
	// stats are the stores the stats push reads (RunStatusEffects' deps,
	// regen.go's shape), so a bar a tick moved keeps its SP and MP lines.
	stats  RegenDeps
	epoch  time.Time
	logger *slog.Logger
}

func newStatusRuntime() *statusRuntime {
	return &statusRuntime{recovery: combat.NewChanceTracker(), mobs: map[int64]*statuseffect.Holder{}, pcs: map[int64]*statuseffect.Holder{}, legPct: map[int64]int{}, mobDeps: map[int64]combatDeps{}, epoch: time.Now()}
}

// statusFX is the process's runtime, package-level like buffBooks and
// chanceMemory: the states belong to the objects, not to one request.
var statusFX = newStatusRuntime()

// ms is t on the runtime's millisecond clock (GetTickCount's shape: a uint32
// that the engine's comparisons subtract, so a wrap is harmless).
func (s *statusRuntime) ms(t time.Time) uint32 {
	return uint32(t.Sub(s.epoch) / time.Millisecond)
}

// statusRoller is the chance-memory dice for one CASTER: the same
// accumulators and generator as a blow's critical and block, under a kind of
// their own per state (combat.ChanceStatus). READ (round 659's review): in
// Combat_ApplyStatusEffects the map is `[esi+0xa30]` with ESI the SOURCE --
// `[esi+8]` is what the block writes to record+0x4c, the id the appliers
// resolve as the caster, and the caller sets ESI from `[esp+0x124]` at
// 0x58f412, the object whose +0xa30 the critical roll uses at 0x58ed76 --
// and the key is `kind << 24` with no id bits. So a caster keeps one streak
// per state across all its targets.
func statusRoller(casterID int64) statuseffect.Roller {
	return statusDice(chanceMemory, casterID)
}

func statusDice(memory *combat.ChanceTracker, ownerID int64) statuseffect.Roller {
	return func(chance, kind int) bool {
		damageRollMu.Lock()
		defer damageRollMu.Unlock()
		// Round 881: the chance may be negative after the target's resist,
		// and the dice clamp and still roll it (combat.RollChanceClamped).
		return combat.RollChanceClamped(chance, damageRollNG, memory, ownerID, combat.ChanceStatus(kind))
	}
}

// An offensive action gets one recovery check per target, even when it
// deals no damage (READ 0x593ac9..0x593c8f). Do this before adding any
// new states. Ordinary status ticks and starting a buff are not attacks.
func (s *statusRuntime) hitCharacter(hub *world.Hub, id int64, magic bool) {
	s.mu.RLock()
	h := s.pcs[id]
	none := !h.Breakable()
	s.mu.RUnlock()
	if none {
		return // nothing a hit could break: nearly every blow (round 1265)
	}
	s.mu.Lock()
	h = s.pcs[id]
	if !h.BreakOnHit(magic, statusDice(s.recovery, id)) {
		s.mu.Unlock()
		return
	}
	msg := characterStatus(id, h)
	s.mu.Unlock()
	if e, ok := entityOf(hub, id); ok {
		broadcastStatus(hub, e.Zone, msg)
	}
}

func (s *statusRuntime) hitMonster(d combatDeps, m combat.Monster, magic bool) {
	s.mu.RLock()
	h := s.mobs[m.ID]
	none := !h.Breakable()
	s.mu.RUnlock()
	if none {
		return // nothing a hit could break: nearly every blow (round 1265)
	}
	s.mu.Lock()
	h = s.mobs[m.ID]
	if !h.BreakOnHit(magic, statusDice(s.recovery, monsterKey(m.ID))) {
		s.mu.Unlock()
		return
	}
	msg := &ObjectStatus{OwnerKind: OwnerMonster, OwnerID: m.ID, Mask: h.Mask(), Levels: h.Levels()}
	s.mu.Unlock()
	pushMonsterStatus(d.hub, d.monsters, m, msg)
}

// applyToMonster lands castRow's status runs on monsterID, cast by
// characterID, and tells the zone when the mask changed. It returns the bits
// of the states that landed (round 785: the hit record's statusBits,
// Combat_ApplyStatusEffects' return OR'd into hit+8, READ 0x58f72d).
func (s *statusRuntime) applyToMonster(d combatDeps, characterID int64, castRow *refdata.Skill, monsterID int64, now time.Time) uint32 {
	if castRow == nil || castRow.StatusParams == "" || d.monsters == nil {
		return 0
	}
	runs := statuseffect.ParseRuns(castRow.StatusParams)
	if len(runs) == 0 {
		return 0
	}
	m, ok := d.monsters.Get(monsterID)
	if !ok || m.HP <= 0 || !mayStrikeMonster(characterID, m) {
		return 0
	}
	target := statuseffect.Target{Level: m.Level}
	// Only in the caster's own zone (round 659's review, H2): the cast paths
	// test reach and zone before here; this is the last guard.
	if d.hub != nil {
		e, in := d.hub.EntityByCharacterID(characterID)
		if !in || e.Zone != m.Zone {
			return 0
		}
		target.CasterLevel = e.Level
	}
	// A monster starts with zero innate resistance. ApplySkillParamsToChar
	// (0x594ac0) can still grant resistance through its active records.
	buffResists(&target, monsterBooks.b, monsterKey(monsterID), nil)
	clampResists(&target)
	// READ 0x5906e6: param 169 belongs to the target. A monster with
	// disease has the same bonus to subsequent status rolls as a player.
	s.mu.RLock()
	if h := s.mobs[monsterID]; h != nil {
		target.Disease = h.Disease()
	}
	s.mu.RUnlock()
	applyStatusPassives(characterID, castRow, runs, &target)
	recs := statuseffect.ResolveAll(runs, target, s.ms(now), statusRoller(characterID))
	if len(recs) == 0 {
		return 0
	}
	s.mu.Lock()
	if instanceOf(d.hub) != nil {
		if s.mobDeps == nil {
			s.mobDeps = map[int64]combatDeps{}
		}
		s.mobDeps[monsterID] = d
	} else {
		s.cdeps, s.mons = d, d.monsters
	}
	h := s.mobs[monsterID]
	if h == nil {
		h = &statuseffect.Holder{}
		s.mobs[monsterID] = h
	}
	before := h.Mask()
	var applied uint32
	for _, r := range recs {
		r.SourceID = characterID
		h.Put(r)
		applied |= statuseffect.MaskForSlot(r.Slot)
	}
	msg := &ObjectStatus{OwnerKind: OwnerMonster, OwnerID: monsterID, Mask: h.Mask(), Levels: h.Levels()}
	stops := !h.CanMove() || !h.CanAct()
	s.mu.Unlock()
	s.tracef("status: monster %d took %v from character %d (mask %#x -> %#x)", monsterID, codesOf(recs), characterID, before, msg.Mask)
	// The applier stops the move at once (vslot 0x570, READ). The stop is the
	// AI tick's (heldByStatus): it ends the leg AND puts the stop on the wire.
	// Ending it here instead (round 659, before its review) left the next
	// tick to find the monster already standing, so no stop was ever sent
	// and the clients kept drawing the leg (review H1). With no AI runtime
	// (-monster-ai off) there is no tick to do it, and no push to send: the
	// hub's leg is ended here (the re-review's L3).
	if stops && aiOf(d.monsters) == nil {
		d.monsters.StopMotion(monsterID)
	}
	pushMonsterStatus(d.hub, d.monsters, m, msg)
	return applied
}

// An effect-only attack reaches the same recovery pass as a weapon hit.
// A link starts a buff instead. Its later attack pulses resolve normally.
func hostileEffect(row *refdata.Skill) bool {
	return row != nil && row.ActionKind == 0 && row.Offensive && !row.NoCombatParam
}

func effectOnPlayer(ctx context.Context, d combatDeps, caster int64, target pvpTarget, row *refdata.Skill) {
	if target.cos == nil && hostileEffect(row) {
		standOnHit(d.hub, target.char, 0)
		statusFX.hitCharacter(d.hub, target.char, false)
	}
	playerStates(ctx, d, caster, target, row)
}

func effectOnMonster(d combatDeps, caster int64, row *refdata.Skill, id int64, now time.Time) {
	m, ok := d.monsters.Get(id)
	if !ok || m.HP <= 0 {
		return
	}
	if hostileEffect(row) {
		statusFX.hitMonster(d, m, false)
	}
	statusFX.applyToMonster(d, caster, row, id, now)
}

// statusCastAtMonster reports whether a cast lands states on a monster
// target: a row carrying status runs that is no buff, ground cast, self cast
// or friendly cast.
func statusCastAtMonster(castRow *refdata.Skill, isBuff, isGround, selfTarget, friendly bool) bool {
	return castRow != nil && castRow.StatusParams != "" && !isBuff && !isGround && !selfTarget && !friendly
}

// statusCastRefusal is the target test for a cast that resolves no blow but
// lands states on a monster (round 659's review, H2): the monster must be
// alive in the caster's own zone ("target not found", performAttack's words
// for either) and within the skill's reach (skillInReach, the damaging
// cast's own test; "too far away").
func statusCastRefusal(ctx context.Context, sess *gateway.Session, eq equipment.Store, items combat.ItemLookup, hub *world.Hub, monsters *combat.Hub, characterID, target int64, skillRange int) string {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	monsters = monstersFor(sess, monsters)
	if hub == nil || monsters == nil {
		return ""
	}
	m, ok := monsters.Get(target)
	caster, in := hub.EntityBySession(sess.ID())
	if !ok || m.HP <= 0 || !in || caster.Zone != m.Zone {
		return "target not found"
	}
	if !skillInReach(ctx, sess, eq, items, hub, monsters, characterID, target, skillRange) {
		return "too far away"
	}
	return ""
}

// pushMonsterStatus sends a monster's mask to the players whose window holds
// it (monsterWatchers, round 656's area of interest), each under its monster
// wire lock (sendMonsterPush) -- a monster's state goes where its damage
// goes, not to the whole zone.
func pushMonsterStatus(hub *world.Hub, monsters *combat.Hub, m combat.Monster, msg *ObjectStatus) {
	p := &proto.Packet{Opcode: OpObjectStatus, Data: msg.Encode()}
	for _, e := range monsterWatchers(hub, monsters, m) {
		if e.Session != nil {
			sendMonsterPush(e.Session, p)
		}
	}
}

// applyToCharacter lands a monster skill's status runs on characterID. Never
// on a dead character -- OURS: what the prologue of Combat_ApplyStatusEffects
// tests first is not read to be the life state (0x5906c0 `cmp [edi+5],2` is
// the HIT RECORD's blocked flag -- `[ebp+5] = 2` after the block roll at
// 0x58f0ef -- so a blocked blow applies nothing, which monsterStrike keeps).
func (s *statusRuntime) applyToCharacter(ctx context.Context, d strikeDeps, monster combat.Monster, skill combat.MonsterSkill, characterID int64) {
	s.applyStateToPlayer(ctx, d, monster.ID, monster.Level, true, skill.ID, skill.Status, characterID, nil)
}

// Player spells use the same resist and replacement rules as monster
// blows. A pet does not share its owner's abnormal states.
func playerStates(ctx context.Context, d combatDeps, id int64, t pvpTarget, row *refdata.Skill) {
	if row == nil || row.StatusParams == "" || t.char == id {
		return
	}
	caster, in := d.hub.EntityByCharacterID(id)
	if !in || caster.Life != world.LifeAlive || caster.Zone != t.owner.Zone {
		return
	}
	if t.cos != nil {
		stunPet(id, caster.Level, t.cos, row, time.Now())
		return
	}
	sd := strikeDeps{chars: d.chars, eq: d.eq, items: d.items, mp: d.mp, hub: d.hub, potions: d.potions}
	statusFX.applyStateToPlayer(ctx, sd, id, caster.Level, false, row.ID, row.StatusParams, t.char, row)
}

func (s *statusRuntime) applyStateToPlayer(ctx context.Context, d strikeDeps, source int64, sourceLevel int, fromMonster bool, skillID int64, status string, characterID int64, row *refdata.Skill) {
	if status == "" || d.chars == nil {
		return
	}
	runs := statuseffect.ParseRuns(status)
	if len(runs) == 0 || deadCharacter(d.hub, characterID) {
		return
	}
	c, err := d.chars.GetByID(ctx, characterID)
	if err != nil || c == nil || c.HP <= 0 {
		return
	}
	// Round 881: the character's own resists -- its buffs', its passives'
	// and its worn items' (resist.go).
	now := time.Now()
	target := statusTargetOf(ctx, characterID, c.Level, d.eq, d.items)
	target.CasterLevel = sourceLevel
	if row != nil {
		applyStatusPassives(source, row, runs, &target)
	}
	recs := statuseffect.ResolveAll(runs, target, s.ms(now), statusRoller(source))
	if statusResistTrace {
		slog.Info("status: roll", "character_id", characterID, "source", source, "skill", skillID, "runs", status,
			"landed", codesOf(recs), "resist", target.Resist, "percent", target.ResistPercent, "flat", target.ResistFlat, "disease", target.Disease)
	}
	if len(recs) == 0 {
		return
	}
	s.mu.Lock()
	s.sdeps = d
	h := s.pcs[characterID]
	if h == nil {
		h = &statuseffect.Holder{}
		s.pcs[characterID] = h
	}
	before := h.Mask()
	statsChanged := false
	var drains []int
	for _, r := range recs {
		r.SourceID, r.SourceIsMonster = source, fromMonster
		h.Put(r)
		switch r.Slot {
		case statuseffect.SlotPanic, statuseffect.SlotCombustion:
			drains = append(drains, r.Slot)
		}
		statsChanged = statsChanged || statuseffect.MaskForSlot(r.Slot)&statMovingStates != 0
	}
	msg := characterStatus(characterID, h)
	stopped := !h.CanMove()
	s.mu.Unlock()
	// Round 881: a panic's or a combustion's drain is worked from the max as
	// the state has just cut it (effects.go), and the stats go out again
	// (the appliers' vslot 0x538, s:0x4a5483 / s:0x4a5603 / s:0x4a4ea5).
	for _, slot := range drains {
		s.fileDrain(c, slot)
	}
	if statsChanged {
		if slices.Contains(drains, statuseffect.SlotPanic) {
			clampHP(ctx, d.chars, characterID) // OURS: whether the engine lowers a pool above the new max is not read
		}
		pushStats(ctx, d, s.statsDeps(), characterID)
	}
	// Round 832: freezing, sleep and stun (the appliers AbnormalState_Apply00,
	// _Apply06 and _Apply14, 0x4a4570 / 0x4a49f0 / 0x4a4ec0, READ) call slot
	// 348 (0x4aa340), which for a PC also empties the action queue
	// (0x4ad320(1)): a running trace ends with 0xB074 {2, 0}.
	if (msg.Mask&^before)&queueClearingStates != 0 {
		cancelActions(characterID)
	}
	s.tracef("status: character %d took %v from %d (mask %#x)", characterID, codesOf(recs), source, msg.Mask)
	if e, ok := entityOf(d.hub, characterID); ok {
		broadcastStatus(d.hub, e.Zone, msg)
	}
	// A state that stops a move ends the leg where the server has it (round
	// 749's review, F4; READ vslot 0x570 -> the slot-300 stop's 0xB023).
	if stopped && d.hub != nil {
		haltForState(d.hub, characterID)
	}
	s.syncPlayerSpeed(d.hub, characterID)
}

// syncPlayerSpeed folds characterID's abnormal-state speed into its run
// speed (frostbite 50 %, slow 75 %; statuseffect.Holder.SpeedPercent) and
// tells its zone when the speed moved. A player moves its own character, so
// the new speed reaches the client the way a buff's or /speed's does: an
// OpBuffEnd with no tokens, which the client applies to its own owner. The
// server's own leg and claim bound read mutable buffBooks.RunSpeed, so both
// ends agree.
func (s *statusRuntime) syncPlayerSpeed(hub *world.Hub, characterID int64) {
	// A lock of its own, not buffLock: an 'efr' cure can run inside a cast
	// that already holds the target's buffLock (skill.go), so taking it here
	// would deadlock that cast. The percent is read under this lock too, so
	// two concurrent syncs cannot finish in the other's order.
	sl := statusSpeedLock(characterID)
	sl.Lock()
	defer sl.Unlock()
	s.mu.Lock()
	pct := 100
	if h := s.pcs[characterID]; h != nil {
		pct = h.SpeedPercent()
	}
	s.mu.Unlock()
	sp := buffBooks.SetStatusSpeed(characterID, pct)
	if sp.Changed && hub != nil {
		sendSpeed(zoneOf(hubOfChar(hub, characterID), characterID), characterID, sp.RunSpeed)
	}
}

// statusSpeedLocks serialize syncPlayerSpeed per owner (apart from buffLock
// so a cure inside a cast cannot deadlock).
var statusSpeedLocks sync.Map // int64 -> *sync.Mutex

func statusSpeedLock(ownerID int64) *sync.Mutex {
	l, _ := statusSpeedLocks.LoadOrStore(ownerID, &sync.Mutex{})
	return l.(*sync.Mutex)
}

// characterCanMove reports whether characterID's states let it walk (round
// 749's review, F4: Holder.CanMove, the 0x7021 handler's 0xc1 | 0x4000 gate).
func (s *statusRuntime) characterCanMove(characterID int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := s.pcs[characterID]
	return h == nil || h.CanMove()
}

// monsterMayAct reports whether monsterID's states let it strike (the
// synchronous counter in performAttack).
func monsterMayAct(id int64) bool {
	_, act, _ := statusFX.monsterState(id)
	return act
}

// monsterState reports what monsterID's states allow: moving, acting, and the
// speed percent of its next leg.
func (s *statusRuntime) monsterState(id int64) (move, act bool, speed int) {
	// Round 785 (skillknock.go): a knocked-down or knocked-back monster is
	// held for the motion state's time.
	if _, knocked := knockOf(id, time.Now()); knocked {
		return false, false, 100
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	h := s.mobs[id]
	if h == nil {
		return true, true, 100
	}
	return h.CanMove(), h.CanActAt(s.ms(time.Now())), h.SpeedPercent()
}

// READ 0x5919c0: Myopia copies value[3] to record+0x3c. The
// applier at 0x4a4c60 publishes this as param 183. Tick_Attack and
// Tick_UseSkill scale the range before ApproachBand adds the radii.
// Two books share levels but have different range penalties.
func myopiaPercent(h *statuseffect.Holder) uint8 {
	if h != nil {
		if r, ok := h.Get(statuseffect.SlotMyopia); ok {
			return uint8(min(100, max(0, r.Value3)))
		}
	}
	return 0
}

func (s *statusRuntime) playerRange(id int64, reach float64) float64 {
	if reach == 0 {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return reach * float64(100-myopiaPercent(s.pcs[id])) / 100
}

func (s *statusRuntime) monsterRange(id int64, reach float64) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return reach * float64(100-myopiaPercent(s.mobs[id])) / 100
}

// monsterMask is monsterID's abnormal-state mask (round 785: 'atca' tests
// it, target+0xd34, READ).
func (s *statusRuntime) monsterMask(id int64) uint32 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if h := s.mobs[id]; h != nil {
		return h.Mask()
	}
	return 0
}

// addHeld adds to insistent every monster with a brain whose states stop it
// from moving or acting: under -monster-sleep (round 656) such a monster is
// kept awake, as one in BATTLE or HOMING is, so its stop and its release are
// the tick's and not frozen part-way. hasBrain answers for a brain awake or
// filed asleep (round 666: a sleeping monster's brain is dropped and its
// memory filed, and a hold still wakes it). The monster AI calls it under its
// lock.
func (s *statusRuntime) addHeld(insistent map[int64]struct{}, hasBrain func(id int64) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	nowMs := s.ms(time.Now())
	for id, h := range s.mobs {
		if hasBrain(id) && (!h.CanMove() || !h.CanActAt(nowMs)) {
			insistent[id] = struct{}{}
		}
	}
	knocks.Lock()
	for id := range knocks.m {
		if hasBrain(id) {
			insistent[id] = struct{}{}
		}
	}
	knocks.Unlock()
}

// cursedDefenceExact is a character's flat defence after the states on it (round
// 875): bleeding's flat cut (Holder.DefenceCut, both defences), then a decay
// (physical) or a weakness (magical) takes its value[3] off -- but never more
// than 70 % of the defence there is (round 880, statuseffect.CurseCutOf).
// The curse's size is worked from the truncated defence, as
// the applier's is (s:0x4a51ce, statuseffect.CurseCutOf), and comes off the
// float.
//
// OURS: the cut is worked at each blow from the defence there is then; the
// engine works it once, when the state lands, and keeps it until the state
// ends. The two agree unless the defence changes while the state runs.
func (s *statusRuntime) cursedDefenceExact(characterID int64, def float64, magical bool) float64 {
	s.mu.RLock()
	h := s.pcs[characterID]
	bleed, curse := 0, 0
	if h != nil {
		bleed, curse = h.DefenceCut(), h.CurseCut(magical)
	}
	s.mu.RUnlock()
	return defenceAfterCurses(def, bleed, curse)
}

func defenceAfterCurses(def float64, bleed, curse int) float64 {
	def = max(0, def-float64(bleed))
	return max(0, def-float64(statuseffect.CurseCutOf(curse, int(def))))
}

// statMovingStates is a client mask. Electric shock has wire bit 2
// but server slot 3. Refresh the panel on application, expiry and cure.
var statMovingStates = statuseffect.MaskForSlot(statuseffect.SlotElectricShock) |
	statuseffect.MaskForSlot(statuseffect.SlotBleeding) |
	statuseffect.MaskForSlot(statuseffect.SlotDecay) |
	statuseffect.MaskForSlot(statuseffect.SlotWeakness) |
	statuseffect.MaskForSlot(statuseffect.SlotDark) |
	statuseffect.MaskForSlot(statuseffect.SlotPanic) |
	statuseffect.MaskForSlot(statuseffect.SlotCombustion)

// statusResistTrace (OPENSRO_STATUS_RESIST_TRACE, QA only) logs every state
// roll on a character with the resists it was rolled against.
var statusResistTrace = os.Getenv("OPENSRO_STATUS_RESIST_TRACE") != ""

// statsDeps is the stores a stats push reads.
func (s *statusRuntime) statsDeps() RegenDeps {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stats
}

// fileDrain works a just-landed panic's or combustion's amount a tick from
// c's max HP / MP with the state's cut in it, and files it on the record.
func (s *statusRuntime) fileDrain(c *character.Character, slot int) {
	if c == nil {
		return
	}
	max := c.MaxMP()
	if slot == statuseffect.SlotPanic {
		max = c.MaxHP()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.pcs[c.ID]
	if h == nil {
		return
	}
	if v5, on := h.DrainSpec(slot); on {
		h.SetDrain(slot, statuseffect.DrainOf(max, v5))
	}
}

// holderRead runs f on characterID's holder under the lock, when it has one.
func (s *statusRuntime) holderRead(characterID int64, f func(h *statuseffect.Holder)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if h := s.pcs[characterID]; h != nil {
		f(h)
	}
}

// diseaseOf is characterID's param 169 (a disease's value[3]; round 881).
func (s *statusRuntime) diseaseOf(characterID int64) int {
	v := 0
	s.holderRead(characterID, func(h *statuseffect.Holder) { v = h.Disease() })
	return v
}

// hitRatePercent is the percent entry a darkness adds to characterID's
// attack rate (param 11): -value[3].
func (s *statusRuntime) hitRatePercent(characterID int64) int {
	v := 0
	s.holderRead(characterID, func(h *statuseffect.Holder) { v = h.HitRatePercent() })
	return v
}

// monsterHitRatePercent is hitRatePercent for monster id (round 894,
// monsterAttackRate): its darkness's -value[3] on its attack rate.
func (s *statusRuntime) monsterHitRatePercent(id int64) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if h := s.mobs[id]; h != nil {
		return h.HitRatePercent()
	}
	return 0
}

// dealtFactor multiplies characterID's blows (params 178 / 179, powerless).
func (s *statusRuntime) dealtFactor(characterID int64) float64 {
	v := 1.0
	s.holderRead(characterID, func(h *statuseffect.Holder) { v = h.DealtFactor() })
	return v
}

// takenFactor multiplies the blows characterID takes (params 180 / 181,
// dissociation).
func (s *statusRuntime) takenFactor(characterID int64) float64 {
	v := 1.0
	s.holderRead(characterID, func(h *statuseffect.Holder) { v = h.TakenFactor() })
	return v
}

// maxScales is the percent a panic leaves of characterID's max HP and a
// combustion of its max MP (100: none).
func (s *statusRuntime) maxScales(characterID int64) (hp, mp int) {
	hp, mp = 100, 100
	s.holderRead(characterID, func(h *statuseffect.Holder) { hp, mp = h.MaxHPScale(), h.MaxMPScale() })
	return hp, mp
}

// recovered is an amount of HP (or, with mp, MP) characterID recovers after
// a panic's / a combustion's recover cut (params 143 / 144; ApplyHPMPDelta
// s:0x4a86a0).
func (s *statusRuntime) recovered(characterID int64, amount int, mp bool) int {
	cut := 0
	s.holderRead(characterID, func(h *statuseffect.Holder) { cut = h.RecoverCut(mp) })
	return statuseffect.Recovered(amount, cut)
}

// zombie reports whether characterID holds the zombie state: its HP potions
// hurt instead of healing (0x49b912).
func (s *statusRuntime) zombie(characterID int64) bool {
	holds := false
	s.holderRead(characterID, func(h *statuseffect.Holder) { holds = h.Holds(statuseffect.SlotZombie) })
	return holds
}

// parryAfterShock scales the complete param 9, including the innate
// character rate and equipment (READ 0x4a4850, abnormal scale slot).
func (s *statusRuntime) parryAfterShock(id int64, rate float64) float64 {
	s.holderRead(id, func(h *statuseffect.Holder) { rate = h.ParryRate(rate) })
	return rate
}

// monsterDealtFactor is the physical and magical multiplier of the
// attacking monster, including Powerless (params 178/179).
func (s *statusRuntime) monsterDealtFactor(id int64) float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// Round 1033: the damage percent on its own book (Roc's frenzy writes the
	// four damage params alike, so one stands for them).
	f := 1 + monsterBooks.ParamTotals(id)[buff.ParamDamagePhysA].Flat/100
	if h := s.mobs[id]; h != nil {
		f *= h.DealtFactor()
	}
	return f
}

// Skip a tracker sweep for defenders that never rolled recovery.
func (s *statusRuntime) forgetRecovery(key int64) {
	if _, ok := s.recovery.Accumulated(key, combat.ChanceStatus(16)); ok {
		s.recovery.Forget(key)
	}
}

// forgetMonster ends a monster's states: its death ends them (the object is
// gone; a respawn is a new monster with a new id -- cmd/server
// maintainMonster), so nothing is sent.
func (s *statusRuntime) forgetMonster(id int64) {
	s.mu.RLock()
	_, held := s.mobs[id]
	_, leg := s.legPct[id]
	_, deps := s.mobDeps[id]
	s.mu.RUnlock()
	if held || leg || deps { // most die without one (round 1265)
		s.mu.Lock()
		delete(s.mobs, id)
		delete(s.legPct, id)
		delete(s.mobDeps, id)
		s.mu.Unlock()
	}
	s.forgetRecovery(monsterKey(id)) // the tracker has locks of its own
	// Round 785: its knock, its debuffs and their rows go with it.
	forgetKnock(id)
	forgetMonsterBuffs(id)
}

// monsterTick is one damage tick on a monster, computed under the runtime's
// lock and dealt after it.
type monsterTick struct {
	zone string
	id   int64
	tick statuseffect.Tick
	// deps is the monster's world's (round 869), nil for the open world's.
	deps *combatDeps
}

// characterTick is one damage tick on a character.
type characterTick struct {
	id   int64
	tick statuseffect.Tick
}

// statusPush is a mask to announce.
type statusPush struct {
	monster bool
	zone    string
	msg     *ObjectStatus
	// hub / mons are the world's the push goes to (round 869), nil for the
	// pass's own.
	hub  *world.Hub
	mons *combat.Hub
}

// casterLookup answers the damage appliers' question about a record's caster
// (statuseffect.SourceRule): a character in the world is alive unless her
// life state is DEAD; a monster is alive while the hub holds it -- OpenSRO
// removes a monster at its death, where the engine keeps the object a while
// in state 2, so a dead monster reads as gone (INFERRED equivalent: either
// way a poison it left names nobody).
func casterLookup(hub *world.Hub, mons *combat.Hub) statuseffect.CasterLookup {
	return func(id int64, isMonster bool) statuseffect.CasterState {
		if isMonster {
			if _, ok := monsterOf(mons, id); ok {
				return statuseffect.CasterAlive
			}
			return statuseffect.CasterGone
		}
		e, ok := entityOf(hub, id)
		switch {
		case !ok:
			return statuseffect.CasterGone
		case e.Life == world.LifeDead:
			return statuseffect.CasterDead
		}
		return statuseffect.CasterAlive
	}
}

// pcNow is what the pass needs of an afflicted character, read from the
// stores BEFORE the runtime's lock is taken (round 659's review, L2: a slow
// store read under it stalled every cast and the AI tick).
type pcNow struct {
	e     world.Entity
	in    bool
	alive bool
	hp    int
}

// refresh makes a push of step's what holds now: a blow may have woken
// somebody since, and its message must not be followed by an older state.
func (s *statusRuntime) refresh(p statusPush) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	in := s.pcs
	if p.monster {
		in = s.mobs
	}
	now := &ObjectStatus{OwnerKind: p.msg.OwnerKind, OwnerID: p.msg.OwnerID} // no holder: no state
	if h := in[p.msg.OwnerID]; h != nil {
		now.Mask, now.Levels = h.Mask(), h.Levels()
		if !p.monster {
			now = characterStatus(p.msg.OwnerID, h)
		}
	}
	*p.msg = *now
}

// statusStride is how many holders step looks at before it lets others at the
// lock (round 1265, OURS). Each holder's step is its own.
const statusStride = 64

// step is one pass over every holder at now. Under the runtime's lock it only
// expires and ticks the records (Holder.Step) and notes what to deal and what
// to announce; the store reads come before it and the damage, the kills and
// the sends after it, outside the lock -- the monster AI's tick reads the
// runtime under its own lock (heldByStatus), so this pass never holds ours
// while it takes another's or waits on a store.
func (s *statusRuntime) step(ctx context.Context, now time.Time) {
	nowMs := s.ms(now)
	var pushes []statusPush
	var mticks []monsterTick
	var cticks []characterTick
	// statIDs are the characters a state that moves a stat has just left
	// (round 881): their stats go out again.
	var statIDs []int64
	// speedIDs are the characters whose states changed or ended: their run
	// speed follows frostbite and slow (syncPlayerSpeed).
	var speedIDs []int64

	s.mu.Lock()
	cd, sd, st, mons := s.cdeps, s.sdeps, s.stats, s.mons
	ids := make([]int64, 0, len(s.pcs))
	for id := range s.pcs {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	if mons == nil {
		mons = cd.monsters
	}
	hub := cd.hub
	if hub == nil {
		hub = sd.hub
	}
	pcs := make(map[int64]pcNow, len(ids))
	for _, id := range ids {
		var p pcNow
		// Round 869: a character's states run wherever it is.
		p.e, p.in = entityOf(hubOfChar(sd.hub, id), id)
		if sd.chars != nil && p.in && p.e.Life != world.LifeDead {
			if c, err := sd.chars.GetByID(ctx, id); err == nil && c != nil && c.HP > 0 {
				p.hp, p.alive = c.HP, true
			}
		}
		pcs[id] = p
	}
	caster := casterLookup(hub, mons)

	s.mu.Lock()
	// Each monster in its own world's hub (round 869): mobDeps names an
	// instance's monsters, the rest are the open world's.
	monsOf := func(id int64) (*combat.Hub, *combatDeps) {
		if md, ok := s.mobDeps[id]; ok {
			md := md
			return md.monsters, &md
		}
		return mons, nil
	}
	for id := range s.legPct {
		mm, _ := monsOf(id)
		if _, ok := monsterOf(mm, id); !ok {
			delete(s.legPct, id)
		}
	}
	mobs := make([]int64, 0, len(s.mobs))
	for id := range s.mobs {
		mobs = append(mobs, id)
	}
	for i, id := range mobs {
		if i%statusStride == statusStride-1 {
			s.mu.Unlock() // the blows that wait get their turn
			s.mu.Lock()
		}
		h := s.mobs[id]
		if h == nil {
			continue // gone meanwhile
		}
		mm, md := monsOf(id)
		m, ok := monsterOf(mm, id)
		if !ok || m.HP <= 0 {
			delete(s.mobs, id)
			delete(s.mobDeps, id)
			s.forgetRecovery(monsterKey(id))
			continue
		}
		stepCaster := caster
		if md != nil {
			stepCaster = casterLookup(md.hub, md.monsters)
		}
		ticks, changed := h.StepWithRoll(nowMs, m.HP, stepCaster, statusDice(s.recovery, monsterKey(id)))
		for _, t := range ticks {
			mticks = append(mticks, monsterTick{zone: m.Zone, id: id, tick: t, deps: md})
		}
		if changed {
			sp := statusPush{monster: true, zone: m.Zone, msg: &ObjectStatus{OwnerKind: OwnerMonster, OwnerID: id, Mask: h.Mask(), Levels: h.Levels()}}
			if md != nil {
				sp.hub, sp.mons = md.hub, md.monsters
			}
			pushes = append(pushes, sp)
		}
		if h.Idle(nowMs) {
			delete(s.mobs, id)
			delete(s.mobDeps, id)
		}
	}
	for i, id := range ids { // one afflicted after the reads: the next pass
		if i%statusStride == statusStride-1 {
			s.mu.Unlock()
			s.mu.Lock()
		}
		h, p := s.pcs[id], pcs[id]
		if h == nil {
			continue
		}
		if !p.alive {
			// Dead, or gone from the world: the states end (OURS for the
			// logout; a death clears them as a monster's does).
			if h.EndAll() && p.in {
				pushes = append(pushes, statusPush{zone: p.e.Zone, msg: &ObjectStatus{OwnerKind: OwnerCharacter, OwnerID: id}})
			}
			delete(s.pcs, id)
			s.forgetRecovery(id)
			speedIDs = append(speedIDs, id)
			continue
		}
		before := h.Mask()
		ticks, changed := h.StepWithRoll(nowMs, p.hp, caster, statusDice(s.recovery, id))
		for _, t := range ticks {
			cticks = append(cticks, characterTick{id: id, tick: t})
		}
		if (before&^h.Mask())&statMovingStates != 0 {
			statIDs = append(statIDs, id)
		}
		if changed {
			pushes = append(pushes, statusPush{zone: p.e.Zone, msg: characterStatus(id, h)})
			speedIDs = append(speedIDs, id)
		}
		if h.Idle(nowMs) {
			delete(s.pcs, id)
		}
	}
	s.mu.Unlock()

	for _, p := range pushes {
		s.refresh(p)
		if p.monster {
			ph, pm := hub, mons
			if p.mons != nil {
				ph, pm = p.hub, p.mons
			}
			if m, ok := monsterOf(pm, p.msg.OwnerID); ok {
				pushMonsterStatus(ph, pm, m, p.msg)
			}
			continue
		}
		broadcastStatus(hubOfChar(hub, p.msg.OwnerID), p.zone, p.msg)
	}
	for _, id := range statIDs {
		pushStats(ctx, sd, st, id)
	}
	for _, id := range speedIDs {
		s.syncPlayerSpeed(hub, id)
	}
	dead := map[int64]bool{}
	for _, mt := range mticks {
		if dead[mt.id] {
			continue
		}
		td, tm := cd, mons
		if mt.deps != nil {
			td, tm = *mt.deps, mt.deps.monsters
		}
		if err := s.dealMonsterTick(ctx, td, mt); err != nil {
			if s.logger != nil {
				s.logger.Warn("status: a monster's damage tick", "monster", mt.id, "err", err)
			}
		}
		if _, alive := monsterOf(tm, mt.id); !alive {
			dead[mt.id] = true
		}
	}
	gone := map[int64]bool{}
	for _, ct := range cticks {
		if gone[ct.id] {
			continue
		}
		// Round 869: in the character's own world.
		csd := sd
		csd.hub = hubOfChar(sd.hub, ct.id)
		if died := s.dealCharacterTick(ctx, csd, st, ct); died {
			gone[ct.id] = true
		}
	}
}

// dealMonsterTick deals one tick through damageMonsterWatched -- the area of
// interest's damage path (round 656), which tells the players whose window
// held the monster before the tick and after it -- and settles a kill.
//
// Whom the applier names is READ (statuseffect.SourceRule): a living caster
// on every tick, poison's included; a dead caster only on a fatal burn or
// bleeding tick. What the engine does with that name is INFERRED: the
// appliers hand the damage to vslot 0x4fc, CGObjChar::Char_ForwardToAttached
// Object (0x4a7500), which forwards it to an object that is not read -- so
// that a named tick is booked on the monster's damage list (round 657; a
// DoT's damage then counts toward the unique notice's killer) and is the
// monster's struck event, as a blow is (a DoT-only debuff draws the monster
// onto its caster), are OpenSRO's reading of it, not the engine's text. Whether
// the tick is fatal is decided against the HP the monster has NOW (review L1),
// and a kill is credited from the damage call's own died result.
func (s *statusRuntime) dealMonsterTick(ctx context.Context, d combatDeps, mt monsterTick) error {
	m, ok := monsterOf(d.monsters, mt.id)
	if !ok || (!mt.tick.SourceIsMonster && !mayStrikeMonster(mt.tick.SourceID, m)) {
		return nil
	}
	dmg := mt.tick.Damage
	if mt.tick.NeverKills {
		if dmg = min(dmg, m.HP-1); dmg <= 0 {
			return nil
		}
	}
	var attacker int64
	if !mt.tick.SourceIsMonster && mt.tick.Credited(dmg >= m.HP) {
		attacker = mt.tick.SourceID
	}
	updated, died, ok, watchers, hits := damageMonsterWatched(d.hub, d.monsters, mt.id, attacker, dmg)
	if !ok {
		return nil
	}
	s.tracef("status: monster %d %s tick %d (HP %d, booked to %d)", mt.id, mt.tick.Code, dmg, updated.HP, attacker)
	if !died {
		if attacker != 0 {
			// Round 894: READ, a DoT tick posts NO record to the AI (the
			// only command-2 posts are the blow's s:0x593800, the buff's
			// s:0x5830b0, the link-skill share s:0x5a03a0 and the
			// incubation's s:0x59b300), so in retail a tick neither engages
			// nor credits. OURS, kept (round 659's reading above, and its
			// test): a tick still draws an idle monster onto its caster, its
			// damage the engaging hate; a monster already in BATTLE ignores
			// it (dotTick) -- no credit, no retarget.
			noteBlow(d.monsters, mt.id, attacker, blowRecord{attacker: attacker, damage: dmg, hate: dmg, dotTick: true})
		}
		msg := &MonsterDamaged{MonsterID: mt.id, Damage: int32(dmg), RemainingHP: int32(updated.HP)}
		for _, e := range watchers {
			sendMonsterPush(e.Session, &proto.Packet{Opcode: OpMonsterDamaged, Data: msg.Encode()})
		}
		return nil
	}
	var killer int64
	if !mt.tick.SourceIsMonster && mt.tick.Credited(true) {
		killer = mt.tick.SourceID
	}
	// The kill's word to the nests (round 660, nestkill.go), as a killing
	// blow's (performAttack): the killer's party near the monster may arm its
	// nest for a party monster. The killer is the applier the tick is booked
	// to (statuseffect.SourceRule, READ), 0 when it names nobody -- which
	// counts no party. Round 666: until then a DoT kill never armed a nest.
	noteMonsterKilled(d.hub, d.parties, hits, updated)
	guardKill(ctx, d, killer, updated, hits)
	s.forgetMonster(mt.id)
	return s.settleKill(ctx, d, statusKill{monster: m, killer: killer, damage: dmg, updated: updated, hits: hits}, watchers)
}

// dealCharacterTick deals one tick to a character and, when it leaves her at
// 0, completes the death as a monster's blow would: finishKill (the lock, the
// penalty, the dead state or the respawn), then the same OpMonsterAttacked a
// killing blow sends, to her and her zone, flagged StrikeStatusTick so no
// client draws a swing (round 659's review, H3: before it she was told only
// her new HP, and never entered the dead state). It reports whether she died.
func (s *statusRuntime) dealCharacterTick(ctx context.Context, d strikeDeps, st RegenDeps, ct characterTick) bool {
	if d.chars == nil || deadCharacter(d.hub, ct.id) {
		return true
	}
	if d.hub != nil {
		if _, in := entityOf(d.hub, ct.id); !in {
			return true // left since the pass looked: nobody to hurt
		}
	}
	// Preserve the source on delayed PvP damage. Recheck the relationship
	// before charging damage, without sending a fresh refusal on every tick.
	var cd combatDeps
	var source, victim world.Entity
	player := ct.tick.SourceID != 0 && !ct.tick.SourceIsMonster
	if player {
		var ok bool
		cd, ok = skillDeps()
		if !ok || d.hub == nil {
			return false
		}
		cd.hub = hubOfChar(d.hub, ct.id)
		source, victim, ok = delayedOpponents(ctx, cd, ct.tick.SourceID, ct.id)
		if !ok {
			return false
		}
	}
	// Round 881: a panic's or a combustion's tick takes MP, never HP
	// (ConsumeHpMp(0, amount, 2), statuseffect's effects.go).
	if ct.tick.DrainMP > 0 {
		if d.mp != nil {
			if c, err := d.chars.GetByID(ctx, ct.id); err == nil && c != nil {
				maxMP := c.MaxMP()
				d.mp.Set(ct.id, max(d.mp.Current(ct.id, maxMP)-ct.tick.DrainMP, 0))
				s.tracef("status: character %d %s tick drained %d MP", ct.id, ct.tick.Code, ct.tick.DrainMP)
				pushStats(ctx, d, st, ct.id)
			}
		}
		return false
	}
	dmg := ct.tick.Damage
	// Round 881: a burn's tick is divided by 1 + param 8 / 100, the owner's
	// magical absorption (AbnormalState_Apply02 s:0x4a4720..0x4a4756, READ;
	// the accessories' for a character).
	if ct.tick.BurnTable > 0 {
		if p8 := playerMitigationPercent(ctx, ct.id, d.eq, d.items, true); p8 > 0 {
			dmg = int(float64(ct.tick.BurnTable) / (1 + p8/100))
			if dmg <= 0 {
				return false
			}
		}
	}
	if ct.tick.NeverKills {
		c, err := d.chars.GetByID(ctx, ct.id)
		if err != nil || c == nil {
			return false
		}
		if dmg = min(dmg, c.HP-1); dmg <= 0 {
			return false
		}
	}
	if player {
		out := settlePvP(ctx, cd, source, uint32(source.CharacterID), pcTarget(victim), []pvpHit{{damage: dmg, independent: true}})
		return out.died
	}
	out, err := landMonsterBlow(ctx, d, combat.Monster{}, ct.id, monsterStrikeOutcome{damage: dmg})
	if err == nil && !out.dropped && !out.died {
		s.tracef("status: character %d %s tick %d (HP %d)", ct.id, ct.tick.Code, dmg, out.hp)
		pushStats(ctx, d, st, ct.id)
		return false
	}
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("status: a character's death by a tick", "character_id", ct.id, "err", err)
		}
		return true
	}
	s.tracef("status: character %d died of a %s tick (dropped %v, exp lost %d)", ct.id, ct.tick.Code, out.dropped, out.deathExpLost)
	if out.dropped {
		return true // another kill got there first and reported itself
	}
	var monsterID int64
	if ct.tick.SourceIsMonster {
		monsterID = ct.tick.SourceID
	}
	// Every monster fighting her lets go, as the strike worker's kill makes
	// its killer let go (a.kills, battleTick): without -player-dead-state she
	// is back on her feet at once, and a monster in BATTLE on her would
	// otherwise never release (the re-review's MEDIUM).
	releaseTargetsOf(ct.id)
	msg := out.message(monsterID, ct.id)
	msg.StatusTick = true
	p := &proto.Packet{Opcode: OpMonsterAttacked, Data: msg.Encode()}
	if e, ok := entityOf(d.hub, ct.id); ok {
		for _, o := range d.hub.ViewOfCharacter(e.CharacterID) {
			if o.Session != nil && buffBooks.CanSee(o.CharacterID, ct.id) {
				sendMonsterPush(o.Session, p)
			}
		}
	}
	// Flag off, the tick's kill respawned her: to the return point, after
	// the push (round 665, returnAfterKill).
	returnAfterKill(ctx, d.chars, d.eq, d.hub, ct.id)
	return true
}

// releaseTargetsOf marks, for every monster in BATTLE on characterID, the
// kill battleTick releases a monster on (a.kills) -- what runStrike records
// for the monster whose blow killed her. A no-op with the AI off.
func releaseTargetsOf(characterID int64) {
	// Round 869: the AI of the world the character is in.
	a := monsterAIRuntime.Load()
	if h, ok := world.Locate(characterID); ok {
		if w := instanceOf(h); w != nil {
			a = nil
			if rt := runtimeOfWorld(w); rt != nil {
				a = rt.ai
			}
		}
	}
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, b := range a.brains {
		if b.target == characterID && b.machine.State() == ai.StateBattle {
			a.kills[id] = struct{}{}
		}
	}
}

// endCharacter ends a character's states at her death (finishKill) and tells
// her zone the mask is empty.
func (s *statusRuntime) endCharacter(hub *world.Hub, characterID int64) {
	s.mu.Lock()
	h := s.pcs[characterID]
	delete(s.pcs, characterID)
	s.forgetRecovery(characterID)
	s.mu.Unlock()
	if h == nil || h.Empty() {
		s.syncPlayerSpeed(hub, characterID)
		return
	}
	if e, ok := entityOf(hub, characterID); ok {
		broadcastStatus(hub, e.Zone, &ObjectStatus{OwnerKind: OwnerCharacter, OwnerID: characterID})
	}
	s.syncPlayerSpeed(hub, characterID)
}

// statusKill is a monster killed by a state's tick.
type statusKill struct {
	monster combat.Monster
	killer  int64 // 0: nobody is credited
	damage  int
	// updated and hits are damageMonsterWatched's for the killing tick: the
	// unique kill notice reads them (AnnounceUniqueKill).
	updated combat.Monster
	hits    []combat.Hit
}

// settleKill pays a monster's death by a tick: grantKill, exactly as a killing
// blow (round 659's refactor of performAttack's kill branch), then
// announceKill to the WHOLE zone -- there is no OpAttackResult to tell the
// killer, so the killer is sent OpMonsterDied too -- and OpLevelUp to the
// killer when the kill crossed a level. watchers are damageMonsterWatched's:
// the players whose window held the monster before or after the tick. A
// killer who has left the world is paid nothing and the death is still
// announced (OURS).
func (s *statusRuntime) settleKill(ctx context.Context, d combatDeps, k statusKill, watchers []world.Entity) error {
	chanceMemory.Forget(k.monster.ID)
	zone := watchers
	var sess *gateway.Session
	if e, ok := entityOf(d.hub, k.killer); ok && k.killer != 0 {
		sess = e.Session
	}
	if sess == nil {
		msg := &MonsterDied{MonsterID: k.monster.ID}
		for _, e := range zone {
			sendMonsterPush(e.Session, &proto.Packet{Opcode: OpMonsterDied, Data: msg.Encode()})
		}
		AnnounceUniqueKill(d.hub, d.parties, k.updated, k.hits)
		// The death still pays everyone else its damage list earns a share
		// (round 712): the distributor does not depend on who dealt the last
		// tick, and the absent killer drops out with presentHits.
		if levelTable.Loaded() {
			if _, err := distributeKill(ctx, d, 0, k.monster, k.hits); err != nil {
				return err
			}
		}
		return nil
	}
	result := &AttackResult{MonsterID: k.monster.ID, MonsterDamage: int32(k.damage), MonsterDied: true}
	levelUp, gold, err := grantKill(ctx, d, k.killer, k.monster, result, k.hits)
	if err != nil {
		return err
	}
	s.tracef("status: monster %d killed by a tick, credited to character %d (exp %d, gold %d)", k.monster.ID, k.killer, result.ExpGained, gold)
	if levelUp != nil {
		announceLevelUp(d.hub, k.killer, levelUp, d.chars)
		sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: levelUp.Encode()})
	}
	if result.expGain != nil {
		sendExpGainTo(sess, *result.expGain) // round 716: last, as in combat.go
	}
	return announceKill(ctx, d, sess, zone, k.killer, k.monster, gold, k.updated, k.hits)
}

// pushStats sends a character the stats reply the HUD paints its bar from
// (regen.go's push), after a tick moved her HP.
func pushStats(ctx context.Context, d strikeDeps, st RegenDeps, characterID int64) {
	e, ok := entityOf(d.hub, characterID)
	if !ok || e.Session == nil || d.chars == nil {
		return
	}
	c, err := d.chars.GetByID(ctx, characterID)
	if err != nil || c == nil {
		return
	}
	eq, items, mp := st.Equipment, st.Items, st.Mana
	if eq == nil {
		eq, items, mp = d.eq, d.items, d.mp
	}
	res, err := buildCharacterStats(ctx, c, characterID, eq, items, st.Skills, mp)
	if err != nil {
		return
	}
	e.Session.Send(&proto.Packet{Opcode: OpCharacterStatsResult, Data: res.Encode()})
}

// broadcastStatus sends msg to every session in zone -- for a character's,
// since round 737, to the players in view that hold its body and to itself
// (sendAboutOwner); one arriving later is sent it with the spawn
// (characterStatusFrame).
func broadcastStatus(hub *world.Hub, zone string, msg *ObjectStatus) {
	if hub == nil || msg == nil {
		return
	}
	// Round 847: when a character's mask went out (the lingering-state QA
	// lines it up against the clients' receipt).
	statusFX.mu.RLock()
	l := statusFX.logger
	statusFX.mu.RUnlock()
	if l != nil && msg.OwnerKind == OwnerCharacter {
		l.Debug("status sent", "character_id", msg.OwnerID, "mask", fmt.Sprintf("%#x", msg.Mask))
	}
	if msg.OwnerKind == OwnerCharacter {
		sendAboutOwner(zoneOf(hub, msg.OwnerID), msg.OwnerID, OpObjectStatus, msg.Encode())
		return
	}
	p := &proto.Packet{Opcode: OpObjectStatus, Data: msg.Encode()}
	for _, e := range hub.EntitiesInZone(zone) {
		if e.Session != nil {
			e.Session.Send(p)
		}
	}
}

// characterStatusFrame is a character's abnormal states as the OpObjectStatus
// a client that spawns it is sent after the spawn (round 737's review, F7),
// or nil when it has none.
func characterStatusFrame(id int64) *gateway.Frame {
	statusFX.mu.RLock()
	var msg *ObjectStatus
	if h := statusFX.pcs[id]; h != nil && !h.Empty() {
		msg = characterStatus(id, h)
	}
	statusFX.mu.RUnlock()
	if msg == nil {
		return nil
	}
	return gateway.MustFrame(&proto.Packet{Opcode: OpObjectStatus, Data: msg.Encode()})
}

// monsterStatusPacket is a monster's mask as an OpObjectStatus, or nil when
// it has none. The area of interest's enter (sendMonsterEnter) and the
// monster list (handleMonsterList) put it in their own batch, under the
// session's monster wire lock, so a monster that comes into view already
// stunned is drawn stunned, and nothing comes between its enter, its status
// and its leg (round 662's review: a builder, not a Send, so the caller
// queues the sequence as one SendBatch).
func monsterStatusPacket(id int64) *proto.Packet {
	statusFX.mu.RLock()
	var msg *ObjectStatus
	if h := statusFX.mobs[id]; h != nil && !h.Empty() {
		msg = &ObjectStatus{OwnerKind: OwnerMonster, OwnerID: id, Mask: h.Mask(), Levels: h.Levels()}
	}
	statusFX.mu.RUnlock()
	if msg == nil {
		return nil
	}
	return &proto.Packet{Opcode: OpObjectStatus, Data: msg.Encode()}
}

// statusPacketsOfList is what follows a monster list: the masks of the
// monsters it named and of every character in the zone (characters are
// zone-wide in OpenSRO's view; OURS). handleMonsterList appends them to the
// list's own batch, under the session's monster wire lock.
func statusPacketsOfList(hub *world.Hub, listed []combat.Monster, zone string) []*proto.Packet {
	var out []*proto.Packet
	for _, m := range listed {
		if p := monsterStatusPacket(m.ID); p != nil {
			out = append(out, p)
		}
		if p := monsterShapePacket(m); p != nil {
			out = append(out, p)
		}
	}
	if hub == nil {
		return out
	}
	statusFX.mu.RLock()
	ids := make([]int64, 0, len(statusFX.pcs))
	msgs := make(map[int64]*ObjectStatus, len(statusFX.pcs))
	for id, h := range statusFX.pcs {
		if !h.Empty() {
			ids = append(ids, id)
			msgs[id] = characterStatus(id, h)
		}
	}
	statusFX.mu.RUnlock()
	for _, id := range ids {
		if e, ok := hub.EntityByCharacterID(id); ok && e.Zone == zone {
			out = append(out, &proto.Packet{Opcode: OpObjectStatus, Data: msgs[id].Encode()})
		}
	}
	return out
}

// RunStatusEffects steps every object's states every StatusTick until ctx
// ends. cmd/server starts it once; deps are what the stats push after a
// damage tick reads, as RunRegen's.
func RunStatusEffects(ctx context.Context, logger *slog.Logger, deps RegenDeps, monsters *combat.Hub) {
	statusFX.mu.Lock()
	statusFX.logger, statusFX.stats = logger, deps
	if monsters != nil {
		statusFX.mons = monsters
	}
	statusFX.mu.Unlock()
	t := time.NewTicker(StatusTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			start := time.Now()
			statusFX.step(ctx, now)
			loopStatus.Tick(start)
		}
	}
}

// heldByStatus is the monster AI's gate (monsterai.go update): a monster its
// states stop from acting does nothing this tick, and one they stop from
// moving has its leg ended where it stands. READ/INFERRED as Holder.CanMove
// and Holder.CanAct say.
//
// Its speed changes at once, too (round 659's review, L3): frostbite's and
// slow's appliers republish the speed on apply and on removal (vslots
// 0x4e8/0x4ec after the params, READ), so a monster on a leg whose speed no
// longer matches its states has the leg restarted from where it stands at
// the right speed, which puts a new OpMonsterMoved on the wire.
func (a *monsterAI) heldByStatus(b *brain) bool {
	if !a.isMarked(b.id) {
		return false
	}
	move, act, pct := statusFX.monsterState(b.id)
	if a.monsters.Still(b.id, a.now) { // a script holds it (combat/still.go)
		move, act = false, false
	}
	if !move && b.m.Moving {
		if m, ok := a.monsters.StopMotion(b.id); ok {
			b.m = m
			a.queueStop(m)
		}
	}
	if move && b.m.Moving && statusFX.legPercent(b.id) != pct {
		a.startLeg(b, b.m.DestX, b.m.DestZ, b.m.MoveMode, "status speed")
	}
	return !act
}

// legPercent is the speed percent monster id's current leg was started at
// (statusSpeed), 100 when no state touched it.
func (s *statusRuntime) legPercent(id int64) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if p, ok := s.legPct[id]; ok {
		return p
	}
	return 100
}

// statusSpeed scales a leg's speed by the monster's states (monsterai.go
// startLeg), and says whether it may start one at all.
func statusSpeed(id int64, speed float64) (float64, bool) {
	move, _, pct := statusFX.monsterState(id)
	// Nearly every leg is at full speed with nothing noted: no lock then.
	if pct != statusFX.legPercent(id) {
		statusFX.mu.Lock()
		if pct == 100 {
			delete(statusFX.legPct, id)
		} else {
			statusFX.legPct[id] = pct
		}
		statusFX.mu.Unlock()
	}
	return speed * float64(pct) / 100, move
}

func (s *statusRuntime) tracef(format string, args ...any) {
	if s.logger != nil {
		s.logger.Debug("status", "line", fmt.Sprintf(format, args...))
	}
}

func codesOf(recs []statuseffect.Record) []string {
	out := make([]string, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.Code)
	}
	return out
}

func monsterOf(h *combat.Hub, id int64) (combat.Monster, bool) {
	if h == nil {
		return combat.Monster{}, false
	}
	return h.Get(id)
}

func entityOf(hub *world.Hub, characterID int64) (world.Entity, bool) {
	if hub == nil {
		return world.Entity{}, false
	}
	return hub.EntityByCharacterID(characterID)
}

// READ: RPTU extends the effective poison strength after resistance,
// RPDU adds to its tick. runs is private to this application.
func applyStatusPassives(casterID int64, row *refdata.Skill, runs []statuseffect.Run, target *statuseffect.Target) {
	for _, r := range runs {
		if r.Code == "tb" && len(r.Values) >= 4 && row.HasParams() {
			r.Values[3] += skillVar(casterID, row.Runs(), "TRAA")
		}
		if r.Code == "ps" && len(r.Values) >= 3 && row.HasParams() {
			p := row.Runs()
			target.PoisonStrength = skillVar(casterID, p, "RPTU")
			r.Values[2] += skillVar(casterID, p, "RPDU")
		}
	}
}

// Delayed player hits must still be legal at tick time. Do not disclose
// the position of a hidden target by initiating a new attack or pursuit.
func delayedOpponents(ctx context.Context, d combatDeps, attacker, target int64) (world.Entity, world.Entity, bool) {
	a, ok := d.hub.EntityByCharacterID(attacker)
	v, in := d.hub.EntityByCharacterID(target)
	if !ok || !in || a.Life != world.LifeAlive || v.Life != world.LifeAlive || v.Zone != a.Zone || attackerUntouchable(d.hub, target) {
		return a, v, false
	}
	_, blocked := scopedAction(ctx, settings.RuleActionPK, a, v)
	return a, v, !blocked && playerAttackCode(ctx, d, a, pcTarget(v), false) == 0
}
