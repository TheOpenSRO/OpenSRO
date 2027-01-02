package session

import (
	"context"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TrueSRO/TrueSRO/server/internal/berserk"
	"github.com/TrueSRO/TrueSRO/server/internal/buff"
	"github.com/TrueSRO/TrueSRO/server/internal/character"
	"github.com/TrueSRO/TrueSRO/server/internal/combat"
	"github.com/TrueSRO/TrueSRO/server/internal/durability"
	"github.com/TrueSRO/TrueSRO/server/internal/equipment"
	"github.com/TrueSRO/TrueSRO/server/internal/gateway"
	"github.com/TrueSRO/TrueSRO/server/internal/grounditem"
	"github.com/TrueSRO/TrueSRO/server/internal/inventory"
	"github.com/TrueSRO/TrueSRO/server/internal/jobs"
	"github.com/TrueSRO/TrueSRO/server/internal/mana"
	"github.com/TrueSRO/TrueSRO/server/internal/party"
	"github.com/TrueSRO/TrueSRO/server/internal/proto"
	"github.com/TrueSRO/TrueSRO/server/internal/quest"
	"github.com/TrueSRO/TrueSRO/server/internal/refdata"
	"github.com/TrueSRO/TrueSRO/server/internal/siege"
	"github.com/TrueSRO/TrueSRO/server/internal/skill"
	"github.com/TrueSRO/TrueSRO/server/internal/world"
)

// The keep-up. In the original ONE click starts a plain attack and the
// SERVER repeats it: the per-character action queue is a
// `CGCharAutoCommandActor` (the binary's own class name, vtable 0xaecd0c),
// ticked from CGObjChar::Update at most every 30 ms, whose attack tick
// (0x4ad8e0) runs an action through four phases -- 0 measure reach, 1
// approach, 2 execute, 3 `[HANDLE_ATTACK-KeepUp]` -- and phase 3 loops the
// action back to phase 1 for as long as
//
//   - the context's skill still resolves (the base attack of the weapon in
//     hand, re-read each pass from SkillGlobal's default-attack table);
//   - the base attack's cooldown has lapsed (Skill_CheckUseConditions with
//     mask 1: the ReuseDelay gate alone, so the cadence IS ReuseDelay);
//   - no other action has been queued behind it (queue depth 2 ends it: the
//     next action takes over);
//   - the target still exists and is alive (IGObj slot 6).
//
// The skill tick (0x4ae590) joins the same loop from the other side: when a
// skill's PreparingTime + CastingTime + ActionDuration has played and its row
// has AutoAttackType == 1 (skilldata col 19), phase 3 pushes a NEW kind-1
// attack action carrying the same target, and the plain swings continue from
// there. The staff, wand and harp base attacks carry 0 and never hand off. Read
// 2026-09-19, round 256; the whole machine is in docs/protocol/auto_command.md.
// Round 256 built the hand-off, but the exporter wrote a literal 0 into
// AutoAttackType until round 502, so on a real export it never fired.
//
// Movement differences:
//
//   - The engine WALKS the attacker back into reach (phase 1's
//     MoveTowardObject). TrueSRO's server does not move players, so a
//     repeat that finds its target out of reach ENDS the run instead. The
//     reach test itself is the engine's (combat.InReach on the round-247
//     band).
//   - The retail client cancels a running action when the player clicks to
//     move (0x7074 with the cancel byte), and holds the walk until its own
//     swing has played. TrueSRO's client does the same since round 1020
//     (cancelByPlayer). An accepted move still ends the run by itself, for
//     older clients and because the server cannot walk the player back
//     into reach. That mapping is this project's, not read.
type autoAttack struct {
	mu   sync.Mutex
	runs map[int64]*autoRun
	seq  uint64
}

type autoRun struct {
	seq    uint64
	target int64
	stop   chan struct{}
	cast   *swingCast
	// after, when set, is the action queued behind the attack: it runs once
	// the attack ends by itself. afterSess is the client to tell {2, 0} when
	// an outside cancel empties the queue.
	after     func()
	afterSess *gateway.Session
	// winding: a timed swing has started and its blow is still to come.
	// last: the player cancelled during that windup, so it is the final one.
	// The loop's goroutine reads and writes both beside the handlers.
	winding atomic.Bool
	last    atomic.Bool
}

// keepUp is the process-wide tracker: one run per character at most, the
// way the engine's actor holds one front action.
var keepUp = newAutoAttack()

func newAutoAttack() *autoAttack { return &autoAttack{runs: map[int64]*autoRun{}} }

// Arm replaces whatever run the character has with a new one against
// target. swing fires after `first`, then again after whatever delay it
// returns, until it returns false or the run is cancelled or replaced.
func (a *autoAttack) Arm(characterID, target int64, first time.Duration, swing func() (time.Duration, bool)) {
	a.armRun(characterID, target, first, nil, func(_ *autoRun) (time.Duration, bool) { return swing() })
}

// A replacement can arrive while a timer callback is querying equipment
// or resolving damage. Recheck this run before committing the blow.
func (r *autoRun) stopped() bool {
	if r == nil {
		return false
	} // synchronous click
	select {
	case <-r.stop:
		return true
	default:
		return false
	}
}

func (a *autoAttack) armRun(characterID, target int64, first time.Duration, cast *swingCast, swing func(*autoRun) (time.Duration, bool)) {
	a.mu.Lock()
	if old, ok := a.runs[characterID]; ok {
		close(old.stop)
	}
	a.seq++
	run := &autoRun{seq: a.seq, target: target, stop: make(chan struct{}), cast: cast}
	run.winding.Store(cast != nil)
	a.runs[characterID] = run
	a.mu.Unlock()
	go a.loop(characterID, run, first, func() (time.Duration, bool) { return swing(run) })
}

// Cancel ends the character's run, if any. A queued action it drops is told
// the queue was emptied ({2, 0}).
func (a *autoAttack) Cancel(characterID int64) {
	a.mu.Lock()
	run, ok := a.runs[characterID]
	if ok {
		close(run.stop)
		delete(a.runs, characterID)
	}
	a.mu.Unlock()
	if ok && run.after != nil && run.afterSess != nil {
		sendActionResult(run.afterSess, ActionResultEnded, 0, 0)
	}
}

// windingUp reports a plain attack in the casting slot (attackHoldsMove).
func (a *autoAttack) windingUp(characterID int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	return ok && run.winding.Load()
}

// endAfterWindup lets a shot already winding up land and stops the repeats
// behind it. False when nothing is winding up: the caller cancels as usual.
func (a *autoAttack) endAfterWindup(characterID int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	if !ok || !run.winding.Load() {
		return false
	}
	run.last.Store(true)
	run.after = nil
	return true
}

// keepOn answers a click on the target already under attack: the run goes
// on as it was, and one the player had just cancelled repeats again.
func (a *autoAttack) keepOn(characterID, target int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	if !ok || run.target != target {
		return false
	}
	run.last.Store(false)
	run.after = nil
	run.afterSess = nil
	return true
}

// afterRun queues fn behind the character's running auto-attack. It reports
// whether one was running.
func (a *autoAttack) afterRun(characterID int64, sess *gateway.Session, fn func()) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	if !ok {
		return false
	}
	run.after = fn
	run.afterSess = sess
	return true
}

// clearAfter drops a queued action without starting it or telling the
// client (Push's silent replacement).
func (a *autoAttack) clearAfter(characterID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if run, ok := a.runs[characterID]; ok {
		run.after = nil
		run.afterSess = nil
	}
}

// queued reports whether the running attack has an action waiting behind it
// (Push's queue depth 2): the keep-up ends at the next repeat.
func (a *autoAttack) queued(characterID int64, seq uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	return ok && run.seq == seq && run.after != nil
}

// Target reports what the character is auto-attacking, if anything.
func (a *autoAttack) Target(characterID int64) (int64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	if !ok {
		return 0, false
	}
	return run.target, true
}

func (a *autoAttack) current(characterID int64, seq uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	run, ok := a.runs[characterID]
	return ok && run.seq == seq
}

func (a *autoAttack) finish(characterID int64, seq uint64) func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if run, ok := a.runs[characterID]; ok && run.seq == seq {
		delete(a.runs, characterID)
		return run.after
	}
	return nil
}

func (a *autoAttack) loop(characterID int64, run *autoRun, first time.Duration, swing func() (time.Duration, bool)) {
	defer run.cancelSwing()
	timer := time.NewTimer(clampDelay(first))
	defer timer.Stop()
	for {
		select {
		case <-run.stop:
			return
		case <-timer.C:
		}
		if !a.current(characterID, run.seq) {
			return
		}
		if run.cast == nil && a.queued(characterID, run.seq) {
			if after := a.finish(characterID, run.seq); after != nil {
				after()
			}
			return
		}
		next, again := swing()
		run.winding.Store(again && run.cast != nil)
		if !again || (run.last.Load() && run.cast == nil) {
			if after := a.finish(characterID, run.seq); after != nil {
				after()
			}
			return
		}
		timer.Reset(clampDelay(next))
	}
}

// clampDelay keeps a repeat from spinning: the engine's actor itself ticks
// no faster than every 30 ms.
func clampDelay(d time.Duration) time.Duration {
	if d < 30*time.Millisecond {
		return 30 * time.Millisecond
	}
	return d
}

const refusedBrokenWeapon = "UIIT_SKILL_USE_FAIL_BROKEN_WEAPON"

// A broken weapon is still in slot 6. Refuse before range and ammunition
// checks, including on repeats and when a timed attack is about to land.
func basicWeapon(ctx context.Context, characterID int64, eq equipment.Store) (int64, string) {
	if eq == nil {
		return 0, ""
	}
	worn, err := eq.Get(ctx, characterID)
	if err != nil {
		return 0, "equipment lookup failed"
	}
	for _, e := range worn {
		if e.Slot == equipment.SlotWeapon {
			if durability.IsBroken(e.Durability) {
				return 0, refusedBrokenWeapon
			}
			return e.ItemID, ""
		}
	}
	return 0, ""
}

// A nil row without a refusal permits the legacy untimed attack.
func baseAttackOf(ctx context.Context, characterID int64, eq equipment.Store, items combat.ItemLookup) (*refdata.Skill, string) {
	weapon, refusal := basicWeapon(ctx, characterID, eq)
	skillRef, ok := items.(SkillRefStore)
	if refusal != "" || !ok {
		return nil, refusal
	}
	// A character in a monster's shape swings the monster's attack (round
	// 1152, READ s:0x59e650).
	if row := shapeAttackRow(ctx, characterID, skillRef); row != nil {
		return row, ""
	}
	typeID4 := combat.BareHandTypeID4
	if weapon != 0 {
		if item, err := items.GetItem(ctx, weapon); err == nil && item != nil && item.TypeID4 > 0 {
			if item.TypeID3 == 6 && item.TypeID4 == combat.FortressWeaponTypeID4 && !mayWieldFortressWeapon(ctx, characterID, item) {
				return nil, siege.TextNotAllowed // the position went after it was put on (READ s:0x4f1130, 0x3047)
			}
			typeID4 = combat.BaseAttackType(item.TypeID4, item.TypeID4 == combat.FortressWeaponTypeID4 && fortressEuropean(ctx, characterID))
		}
	}
	row, _ := resolveBaseAttack(ctx, skillRef, typeID4)
	return row, ""
}

func resolveBaseAttack(ctx context.Context, store SkillRefStore, typeID4 int) (*refdata.Skill, bool) {
	code := combat.BaseAttackCode(typeID4)
	if code == "" {
		return nil, false
	}
	if lookup, ok := store.(skillByCode); ok {
		if row, err := lookup.GetSkillByCode(ctx, code); err == nil && row != nil && row.BasicCode == code {
			return row, true
		}
	}
	row, err := store.GetSkill(ctx, combat.BaseAttackSkillFor(typeID4))
	if err != nil || row == nil || (row.BasicCode != "" && row.BasicCode != code) {
		return nil, false
	}
	return row, true
}

// plainSwing is what one plain attack hands performAttack: the flat and
// percentage halves of its damage, how many times it strikes, and which half
// of the blow (physical or magical) it deals.
type plainSwing struct {
	flat, percent, hits int
	atk                 combat.AttackType
}

// PrepareAction (0x4ad030) resolves the weapon's base skill on every swing.
// Its getv MAAT scales the weapon roll before mitigation (0x59e770).
// Older exports without parameters cannot distinguish these rows from
// other attacks with a mastery slot, so preserve their unscaled swings.
func plainSwingTerms(ctx context.Context, skills skill.Store, id int64, row *refdata.Skill) skillBlowTerms {
	sw := plainSwingFor(row)
	terms := skillBlowTerms{damageBonus: sw.flat, damagePercent: sw.percent, hits: sw.hits, attackType: sw.atk}
	if row.HasParams() {
		terms.masteryPercent = skillMasteryPercent(ctx, skills, id, row)
	}
	return terms
}

// plainSwingFor is the plain attack's damage terms, read off the weapon-in-hand's
// base attack skill (baseAttackOf): the very row whose timing and ammunition
// just passed validation.
//
// A PLAIN SWING IS THAT SKILL, not a skill-less blow. GObjPC::PrepareAction
// (0x4ad030) case 1 writes `*(ctx+8) = SkillBook::DefaultAttackSkillID()` on
// every pass of the attack tick, and the 0x7070 command's serializer
// (GObjPC::FUN_005aa630) appends ctx+8 first -- so the blow is resolved like
// any cast of that row. Its `att` descriptor (CRefSkill+0x230) gates the blow
// (docs/protocol/damage_pipeline.md stage 0) and scales it by descriptor[+4]
// / 100 after mitigation (stage 6). Its `mc` is the hit count, and `att`
// value[0] the damage-type mask.
//
// Measured on the retail skilldata rows: SKILL_CH_SWORD_BASE_01 is att
// 5/60/0/0 with mc 2 (two hits of 60%), SKILL_PUNCH_01 is 5/150/0/0 with one
// hit, and SKILL_EU_STAFF_BASE_01 is 10/180/0/0 with one hit (magical). See
// docs/protocol/auto_command.md, "The damage of a plain swing".
//
// The percentage follows the cast path's rules (skillDamageBonus), with one
// guard: skillDamageBonus returns the DISCLOSED per-level bonus for a row with
// no `att`, and a plain swing must not pick that up. A base row that carries
// no percentage (an export predating the damage columns, or a test row) adds
// nothing, which is exactly the swing TrueSRO dealt before.
//
// With no base row -- a store that cannot look skills up, or a weapon type the
// default-attack table has no entry for -- the swing is {0, 0, 1, physical},
// the plain blow TrueSRO dealt before round 505. A row whose mask names no
// damage half (an export predating the AttackType column) stays physical for
// the same reason; see combat.AttackType.IsPhysical.
//
// A BLOCKED HIT deals nothing. Round 507 recorded a latent departure here --
// performAttack passed a blocked hit's 0 through combat.ApplySkillPercent,
// whose floor made it 1 -- and it is closed: the swing's hits run through
// castContext.strike (performAttack, round 785's review), whose blocked hit
// is kind 2 with no damage and no state, as Combat_ResolveDamage's is (state
// 2, 0x58f0ef, jumping to the next hit at 0x58f0fe past the damage switch
// and its floor of 1; the jump is taken when the defender's +0xd2c is 0, a
// field not read -- OPEN). Monsters block from round 894 (cmd/server's
// combatSpeciesOf hands col 76 to combat).
func plainSwingFor(ref *refdata.Skill) plainSwing {
	sw := plainSwing{hits: 1, atk: combat.AttackPhysical}
	if ref == nil {
		return sw
	}
	sw.hits = ref.HitsFor()
	if t := combat.AttackType(ref.AttackType); t.Known() {
		sw.atk = t
	}
	switch {
	case ref.FloorBlow:
		// A computed blow that is identically zero, floored at 1 by the
		// engine. On the real tables the only base rows like this are the
		// two fortress-weapon rows (att 5/0/0/0, round 1065): against
		// anything but a structure combat.FixedDamagePerHit sets 1 a hit,
		// and strikeStructure rolls the weapon alone.
		sw.percent = combat.SkillPercentZero
	case ref.AttackPercent > 0 && !ref.NoCombatParam && !ref.ZeroDamage:
		sw.flat, sw.percent = skillDamageBonus(ref)
	}
	return sw
}

// equippedWeaponRange is the Range column (itemdata 94, param 33) of the
// weapon in hand. A broken weapon publishes 0 (read, round 247). A bare hand
// has no weapon record to publish from, so the param is left at its zero
// default here -- no bare-hand writer of param 33 was found, which is not
// the same as one being proven absent.
func equippedWeaponRange(ctx context.Context, characterID int64, eq equipment.Store, items combat.ItemLookup) int {
	// In a monster's shape the reach is its attack's (round 1152).
	if skills, ok := items.(SkillRefStore); ok {
		if row := shapeAttackRow(ctx, characterID, skills); row != nil && row.Range > 0 {
			return row.Range
		}
	}
	equipped, err := countedWorn(ctx, eq, characterID) // round 877: a held weapon publishes no range
	if err != nil {
		return 0
	}
	for _, e := range equipped {
		if e.Slot != equipment.SlotWeapon || durability.IsBroken(e.Durability) {
			continue
		}
		if item, err := items.GetItem(ctx, e.ItemID); err == nil && item != nil {
			// Round 785: the buffs' param-33 entries ('ru').
			return buffStatInt(characterID, buff.ParamRange, item.Range)
		}
	}
	return 0
}

// keepUpInReach is phase 1's Action_IsTargetWithinReach for a plain swing:
// the separation of the two bodies against casterBC + targetBC + the
// weapon's Range, with the +2 slack. The separation is taken in the ground
// plane; the engine's is the same region-aware distance every other test
// uses, and both stand on the ground.
func keepUpInReach(attacker world.Position, m combat.Monster, weaponRange float64, weapon func() int) bool {
	if m.Footprint != nil {
		_, reach := combat.StructureBand(weapon(), weaponRange)
		return combat.InReach(m.Footprint.Distance(attacker.X, attacker.Z), reach)
	}
	dist := math.Hypot(attacker.X-m.X, attacker.Z-m.Z)
	_, reach := combat.ApproachBand(combat.PlayerBCRadius, m.BCRadius, weaponRange)
	return combat.InReach(dist, reach)
}

// weaponInHand gives the class of a character's weapon, 0 for none.
func weaponInHand(ctx context.Context, characterID int64, eq equipment.Store, items combat.ItemLookup) func() int {
	return func() int {
		equipped, err := countedWorn(ctx, eq, characterID)
		if err != nil {
			return 0
		}
		for _, e := range equipped {
			if e.Slot != equipment.SlotWeapon {
				continue
			}
			if item, err := items.GetItem(ctx, e.ItemID); err == nil && item != nil {
				return item.TypeID4
			}
		}
		return 0
	}
}

// refusedTooFar is the reach refusal's text (the client's
// CombatNet.REFUSED_TOO_FAR).
const refusedTooFar = "too far away"

// Send the current leg before refusing a monster attack. Include the
// action block even for a basic swing so its explicit zero skill ID
// distinguishes it from a newer skill requested against the same target.
func refuseMonsterRange(sess *gateway.Session, monsters *combat.Hub, target, skill int64) error {
	resyncMonster(sess, monsters, target)
	res := &AttackResult{Error: refusedTooFar, MonsterID: target, SkillID: skill, Action: &ActionBlock{}}
	return sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: res.Encode()})
}

// resyncMonster sends sess monster id's leg as the server has it now -- an
// OpMonsterMoved from its current position to its destination, or a stop
// where it stands (speed 0 for a monster that never walked: the client
// places it at once) -- ahead of a reach refusal (round 785, OURS). The
// refusal means the client measured a distance the server did not; the
// client walks again toward the position this gives it, rather than toward
// the one it drew. Read and written under the session's motion-wire lock, so
// it cannot overtake a newer leg the AI tick is writing (monsterWireLock).
func resyncMonster(sess *gateway.Session, monsters *combat.Hub, id int64) {
	// Round 869: the session's own world (gameworlds.go).
	monsters = monstersFor(sess, monsters)
	if sess == nil || monsters == nil || id == 0 {
		return
	}
	l := monsterWireLock(sess)
	l.Lock()
	defer l.Unlock()
	m, ok := monsters.Get(id)
	if !ok || m.HP <= 0 || m.Structure { // round 1069: a structure stands where it was built
		return
	}
	msg := &MonsterMoved{MonsterID: m.ID, X: float32(m.X), Z: float32(m.Z),
		DestX: float32(m.X), DestZ: float32(m.Z), Speed: float32(m.MoveSpeed), Mode: m.MoveMode}
	if m.Moving {
		msg.DestX, msg.DestZ = float32(m.DestX), float32(m.DestZ)
	}
	_ = sess.Send(&proto.Packet{Opcode: OpMonsterMoved, Data: msg.Encode()})
}

// combatDeps is everything a swing needs, bundled so a repeat can fire from
// outside a packet handler.
type combatDeps struct {
	chars    character.Store
	eq       equipment.Store
	items    combat.ItemLookup
	hub      *world.Hub
	monsters *combat.Hub
	quests   quest.Store
	inv      inventory.Store
	skills   skill.Store
	zerk     *berserk.Tracker
	mp       *mana.Tracker
	parties  *party.Hub
	ground   *grounditem.Hub
	// dropSrc is the real drop tables; nil falls back to combat.LootTables.
	dropSrc DropSource
	// potions is the potion queue a death empties under -player-dead-state
	// (round 549); nil leaves nothing to empty.
	potions *PotionQueue
}

// armKeepUp starts (or restarts) the character's keep-up against target,
// first swinging after `first` (one ReuseDelay when zero: the click was the
// first swing). It needs the base attack's row for the cadence -- with no
// row the engine's own phase 3 ends the loop ("the context's skill no longer
// resolves"), and so does this.
func armKeepUp(
	sess *gateway.Session,
	deps combatDeps,
	characterID, target int64,
	first time.Duration,
) {
	ctx := context.Background()
	base, _ := baseAttackOf(ctx, characterID, deps.eq, deps.items)
	if base == nil || base.ReuseDelayMs <= 0 {
		return
	}
	if first <= 0 {
		first = skillReuse(base)
	}
	armMonsterSwing(sess, deps, characterID, target, first, nil)
}

func armMonsterSwing(sess *gateway.Session, deps combatDeps, characterID, target int64, first time.Duration, pending *swingReservation) {
	ctx := context.Background()
	first, cast := beginSwingCast(sess, deps, characterID, target, first, pending)
	keepUp.armRun(characterID, target, first, cast, func(run *autoRun) (time.Duration, bool) {
		m, ok := deps.monsters.Get(target)
		if !ok || m.HP <= 0 || !maySwingAt(characterID, m) || !canFocus(characterID, false, target, time.Now()) {
			return 0, false
		}
		// A dead attacker's keep-up is over (round 549): markDead cancels it
		// at the kill, and this closes the window of a repeat already due.
		attacker, ok := deps.hub.EntityBySession(sess.ID())
		if !ok || attacker.CharacterID != characterID || attacker.Zone != m.Zone || attacker.Life == world.LifeDead || scrollHolds(sess) || attackerUntouchable(deps.hub, characterID) {
			return 0, false
		}
		if dungeonCastBlocked(deps.hub, attacker, m) {
			return 0, false
		}
		// Check before reach. A weapon breaking also removes its range,
		// and a "too far" reply would send the player walking into melee.
		base, refusal := baseAttackOf(ctx, characterID, deps.eq, deps.items)
		if run.stopped() {
			return 0, false
		}
		if refusal != "" {
			_ = sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: refusal, MonsterID: target}).Encode()})
			return 0, false
		}
		if pending == nil && !keepUpInReach(attacker.Pos, m, statusFX.playerRange(characterID, float64(equippedWeaponRange(ctx, characterID, deps.eq, deps.items))), weaponInHand(ctx, characterID, deps.eq, deps.items)) {
			// The engine would walk here. See the package comment. The
			// monster AI's trace names the end (round 537): with the AI on,
			// a keep-up that ends this way releases the monster it held.
			if rt := aiOf(deps.monsters); rt != nil {
				rt.tracef("ai: keep-up of %d on monster %d ended out of reach", characterID, target)
			}
			// Round 785: the client is told, so it walks back into reach
			// and swings again -- the walk the engine's phase 1 makes
			// (MoveTowardObject), done where TrueSRO walks the player. The
			// run used to end in silence and the player stood idle beside
			// a monster still fighting it. The refusal names the monster,
			// and the monster's own position goes first (resyncMonster).
			_ = refuseMonsterRange(sess, deps.monsters, target, 0)
			return 0, false
		}
		// A weapon swap changes the timer and ammunition as well as the damage.
		if run.stopped() || base == nil || (pending == nil && base.ReuseDelayMs <= 0) || !statusFX.characterCanAct(characterID) || playerKnockedDown(characterID, time.Now()) {
			return 0, false
		}
		if pending != nil && (!pending.valid(base, attacker, 0, world.Position{X: m.X, Y: m.Y, Z: m.Z}) || jobs.MonsterAttackCode(jobStateNow(ctx, characterID), jobMobKind(m.CodeName)) != 0) {
			return 0, false
		}
		// The ammunition (round 838, ammo.go): Tick_Attack's phase 1 tests
		// it on every swing (mask 0x24), and a refusal ends the attack.
		if refusal := ammoRefusal(ctx, deps.chars, deps.eq, deps.items, characterID, base); refusal != "" {
			_ = sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: refusal, MonsterID: target}).Encode()})
			return 0, false
		}
		if pending == nil {
			var wait time.Duration
			wait, pending = startSwing(ctx, characterID, base, deps.skills, attacker.Arrival, 0)
			if run.stopped() {
				return 0, false
			}
			if wait > 0 {
				wait, run.cast = beginSwingCast(sess, deps, characterID, target, wait, pending)
				return wait, true
			}
		}
		// The swing's damage terms are re-read on EVERY repeat, as
		// PrepareAction (0x4ad030) re-resolves the context's skill on every
		// pass: a weapon swapped between swings deals its own base skill's
		// share on the next one. The same run carries the hand-off from an
		// AutoAttackType-1 cast, so those swings are the base skill's too.
		if err := performAttack(ctx, sess, deps.chars, deps.eq, deps.items, deps.hub, deps.monsters, deps.quests, deps.inv, deps.skills, deps.zerk, deps.mp, deps.parties, deps.ground, deps.dropSrc, deps.potions, characterID, target, base, run); err != nil {
			return 0, false
		}
		run.cancelSwing() // performAttack can send a refusal and return nil
		if m, ok := deps.monsters.Get(target); !ok || m.HP <= 0 {
			return 0, false
		}
		next := time.Until(pending.next)
		pending = nil
		return next, base.ReuseDelayMs > 0
	})
}

// handOffDelay is how long the skill tick waits before pushing the plain
// attack, measured from the cast: Tick_UseSkill (0x4ae590) phase 3 waits
// `+0x78 + +0x74` (ActionDuration + CastingTime), and the engine's CastingTime
// is not the raw column -- SkillGlobal::PostLoadSkillTable (0x5893e0) does
// `+0x74 += +0x70` (CastingTime += PreparingTime) once at load. refdata keeps
// both columns raw (skilldata cols 11 and 12), so the sum is taken here.
//
// The phase also adds `+0x2c` when `+0x90` is non-zero and this is the only
// queued action. That term is a chain carry. The action's release
// (FUN_004ac920, and sAutoCommand::ReleaseAndClear 0x4ac980) seeds
// `+0x28 = 500` and zeroes `+0x2c`, and phase 0 zeroes `+0x2c` again. Only
// phase 2's chain bookkeeping touches either field: it shortens each chain
// link's wait by what is left of `+0x28`, and on the link where `+0x28` runs
// out it adds the remainder to `+0x2c`. So a chain's final link waits up to
// 500 ms longer. A standalone row (`+0x68` == 0) never reaches that
// bookkeeping. chainTiming handles the carry for a chain. Re-read in round
// 507 against the review's reading: both release paths write `+0x28 = 500`
// and `+0x2c = 0`, phase 0 writes `+0x2c = 0` before its gate, and phase 2
// adds to `+0x2c` only on the link that exhausts `+0x28` -- the budget that
// links consume whole is not carried.
func handOffDelay(ref *refdata.Skill) time.Duration {
	if ref == nil {
		return 0
	}
	return time.Duration(ref.PreparingTimeMs+ref.CastingTimeMs+ref.ActionDurationMs) * time.Millisecond
}

// skillHandsOff is the skill tick's phase-3 test: `*(char*)(ref+0x90) == 1`
// (AutoAttackType, skilldata col 19) on the row that was cast. Exactly 1: the
// 322 real rows carrying 2 do not hand off, as the engine's `== '\x01'` says.
//
// A chain head or intermediate row must wait for its final link.
func skillHandsOff(ref *refdata.Skill) bool {
	return ref != nil && ref.AutoAttackType == 1 && ref.BasicChainCode == 0
}

// Tick_UseSkill phase 3 runs from the post, including time spent
// settling instant hits. A queued action takes priority over a plain
// swing. Recheck the generation in case resolution was interrupted.
func handOffAttack(sess *gateway.Session, d combatDeps, id, target int64, row *refdata.Skill, pvp *pvpTarget, gen uint64, posted time.Time) {
	if !skillHandsOff(row) || !chainCurrent(id, gen) {
		return
	}
	if q := attackSequenceFor(sess, gen); q != nil && q.next != nil {
		return
	}
	// Zero tells the repeat loops to wait a full weapon interval.
	wait := clampDelay(time.Until(posted.Add(handOffDelay(row))))
	if pvp != nil {
		pvpKeepUp.arm(sess, d, id, pvp.kind, int64(pvp.uid), wait)
	} else if d.monsters != nil {
		if m, ok := d.monsters.Get(target); ok && m.HP > 0 {
			armKeepUp(sess, d, id, target, wait)
		}
	}
}

// firstSwingInReach is the reach gate on a manual OpAttack click.
//
// It is the same test the repeats use, applied one step earlier: without it
// the first click of a fight hit from any distance, because only the keep-up
// checked (playtest 2026-09-20, item 2). A monster or attacker that cannot be
// resolved, or a zone mismatch, is not in reach.
//
// A missing world hub means this server is not tracking positions at all, in
// which case there is nothing to measure and the swing is allowed: refusing
// would break a deployment that has no position source rather than fix one.
func firstSwingInReach(
	ctx context.Context,
	sess *gateway.Session,
	eq equipment.Store,
	items combat.ItemLookup,
	hub *world.Hub,
	monsters *combat.Hub,
	characterID, target int64,
) bool {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	monsters = monstersFor(sess, monsters)
	if hub == nil || monsters == nil {
		return true
	}
	m, ok := monsters.Get(target)
	if !ok || m.HP <= 0 {
		return true // performAttack reports the real reason
	}
	attacker, ok := hub.EntityBySession(sess.ID())
	if !ok {
		return true
	}
	if attacker.Zone != m.Zone {
		// Not a reach question: performAttack reports "target not found",
		// which is what a cross-zone click has always meant and is a better
		// answer than "too far away".
		return true
	}
	weaponRange := statusFX.playerRange(characterID, float64(equippedWeaponRange(ctx, characterID, eq, items)))
	if keepUpInReach(attacker.Pos, m, weaponRange, weaponInHand(ctx, characterID, eq, items)) {
		return true
	}
	// Round 785: the AI trace names both ends of a refused reach, so a log
	// can tell a monster the client drew elsewhere from a player the server
	// holds elsewhere.
	if rt := monsterAIRuntime.Load(); rt != nil {
		_, reach := combat.ApproachBand(combat.PlayerBCRadius, m.BCRadius, weaponRange)
		rt.tracef("reach: %d refused on monster %d: attacker (%.1f,%.1f) monster (%.1f,%.1f)%s dist %.1f reach %d+%d",
			characterID, target, attacker.Pos.X, attacker.Pos.Z, m.X, m.Z,
			map[bool]string{true: " walking", false: ""}[m.Moving],
			math.Hypot(attacker.Pos.X-m.X, attacker.Pos.Z-m.Z), int(reach), combat.ReachSlack)
	}
	return false
}

// skillInReach is firstSwingInReach for a cast: the same recovered test with
// the SKILL's range instead of the weapon's.
//
// combat.EffectiveRange takes a skill range as its first argument and falls
// back to the weapon's when the skill declares none, so a melee skill with
// Action_Range 0 reaches exactly as far as the weapon in hand and a bow skill
// reaches its own distance. Nothing here is new arithmetic -- the cast path
// simply never called it, and resolved a skill at any distance at all
// (playtest 2026-09-20).
func skillInReach(
	ctx context.Context,
	sess *gateway.Session,
	eq equipment.Store,
	items combat.ItemLookup,
	hub *world.Hub,
	monsters *combat.Hub,
	characterID, target int64,
	skillRange int,
) bool {
	return castInReach(ctx, sess, eq, items, hub, monsters, characterID, target, skillRange, false)
}

func castInReach(
	ctx context.Context,
	sess *gateway.Session,
	eq equipment.Store,
	items combat.ItemLookup,
	hub *world.Hub,
	monsters *combat.Hub,
	characterID, target int64,
	skillRange int, downOnly bool,
) bool {
	// Round 869: the session's own world (gameworlds.go).
	hub = hub.For(sess)
	monsters = monstersFor(sess, monsters)
	if hub == nil || monsters == nil {
		return true
	}
	m, ok := monsters.Get(target)
	if !ok || m.HP <= 0 {
		return true // performAttack reports the real reason
	}
	attacker, ok := hub.EntityBySession(sess.ID())
	if !ok {
		return true
	}
	if attacker.Zone != m.Zone {
		// Not a reach question, exactly as for a plain swing.
		return true
	}
	if downOnly {
		return downAttackInReach(attacker.Pos, m.X, m.Z, m.BCRadius)
	}
	return keepUpInReach(attacker.Pos, m,
		statusFX.playerRange(characterID, combat.EffectiveRange(skillRange, equippedWeaponRange(ctx, characterID, eq, items))),
		weaponInHand(ctx, characterID, eq, items))
}
