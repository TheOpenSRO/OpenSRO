package session

// A skill cast at monsters (round 785): every target the row's 'efr'
// collector names (skilltargets.go), every hit of the row's 'mc' count, each
// resolved as its own blow, and the retail action block (actionblock.go)
// that tells the clients all of it. performAttack (combat.go) is the plain
// swing's path; this is the same pipeline run per target and per hit, because
// Combat_ResolveDamage (0x58e5f0) runs its whole resolution inside `for each
// target { do { ... } while (hit < record[5]) }` (READ;
// docs/protocol/skill_attack.md has the hit's order and every term below).

import (
	"context"
	"math"
	"time"

	"github.com/TrueSRO/TrueSRO/server/internal/buff"
	"github.com/TrueSRO/TrueSRO/server/internal/charmsg"
	"github.com/TrueSRO/TrueSRO/server/internal/combat"
	"github.com/TrueSRO/TrueSRO/server/internal/gateway"
	"github.com/TrueSRO/TrueSRO/server/internal/proto"
	"github.com/TrueSRO/TrueSRO/server/internal/refdata"
	"github.com/TrueSRO/TrueSRO/server/internal/skillparam"
	"github.com/TrueSRO/TrueSRO/server/internal/world"
)

// skillBlowTerms are the cast's damage terms, resolved by the handler from
// the row exactly as before round 785.
type skillBlowTerms struct {
	opener         int
	pureDamage     int
	damageBonus    int
	damagePercent  int
	masteryPercent int
	hits           int
	attackType     combat.AttackType
}

// skillTarget is one monster a cast strikes, the share of the blow it takes
// (the collector's per-entry byte, 100 for the primary) and its role (1: an
// imbue's extra target, whose physical half is zeroed, READ).
type skillTarget struct {
	ID    int64
	Share int
	Role  int
}

// targetOutcome is what one target took.
type targetOutcome struct {
	before     combat.Monster
	imbueOnly  bool
	knock      *pendingMonsterKnock
	drainPower int
	share      int
	hasDrain   bool
	updated    combat.Monster
	died       bool
	magicHit   bool // primary magic or an imbue contributed to hit+0x24
	blocked    bool // every hit blocked: no state lands (0x5906c0)
	drained    int  // what an 'lfst' row's hits heal its caster
	total      int
	watchers   []world.Entity
	killHits   []combat.Hit
	hits       []ActionHit
	ok         bool
}

// castContext is one cast's (or one periodic pulse's) resolution state.
type castContext struct {
	ctx            context.Context
	d              combatDeps
	casterID       int64
	attacker       world.Entity
	row            *refdata.Skill
	terms          skillBlowTerms
	level, highest int
	str, int       int
	critBase       int
	drainBonus     int
	weaponHate     weaponThreat
	imbue          *imbueTerms
	kindIn         combat.KindInput
	// plain marks the weapon's own swing, the one blow that harms a
	// fortress's structure (round 1058).
	plain bool
	now   time.Time
}

const weaponRollsKey = "combat.weaponRolls"

// READ 0x58e79f, 0x58ed71 and 0x58f0b6. Without an attack
// descriptor, Life Drain and pure damage skip the weapon dice entirely.
func (c *castContext) skipsWeaponRoll() bool {
	if c.row == nil || (c.terms.pureDamage <= 0 && !isLifeDrain(c.row)) {
		return false
	}
	r := c.row.Runs()
	return !r.Has("att") && !r.Has("ck")
}

// weaponBlow shares a pair of streaks across targets of the same attack.
// Only server-resolved skill rows can add keys (zero for a rowless swing).
// Keep the tracker on the session so it dies with this login.
func (c *castContext) weaponBlow(base, percent, flat float64, crit, block, level int, mods combat.HitModifiers) combat.Blow {
	damageRollMu.Lock()
	defer damageRollMu.Unlock()
	var mem *combat.ChanceMemory
	if sess := c.attacker.Session; sess != nil {
		v, _ := sess.Get(weaponRollsKey)
		tracker, _ := v.(*combat.ChanceTracker)
		if tracker == nil {
			tracker = combat.NewChanceTracker()
			sess.Set(weaponRollsKey, tracker)
		}
		var key int64
		if c.row != nil {
			key = int64(c.row.ID) & 0xffffff
		}
		mem = &combat.ChanceMemory{Tracker: tracker, AttackerID: key, DefenderID: key}
	}
	return combat.ResolveModifiedBlow(base+float64(c.terms.opener), c.terms.damagePercent,
		percent, flat, crit, block, c.level, level, damageRollNG, mem, mods)
}

func newCastContext(ctx context.Context, d combatDeps, casterID int64, attacker world.Entity, row *refdata.Skill, terms skillBlowTerms) *castContext {
	c := &castContext{ctx: ctx, d: d, casterID: casterID, attacker: attacker, row: row, terms: terms, now: time.Now()}
	if ch, err := d.chars.GetByID(ctx, casterID); err == nil && ch != nil {
		c.highest = ch.HighestLevel()
		c.level, c.str, c.int = ch.Level, ch.TotalStr(), ch.TotalInt()
	}
	if c.terms.hits < 1 {
		c.terms.hits = 1
	}
	// Compute the attacker's critical chance once. Only a player target
	// can oppose it with p57. Pure magic never rolls a critical.
	if !isLifeDrain(row) && (c.terms.attackType.IsPhysical() || !c.terms.attackType.Known()) {
		p12 := attackerCritical(ctx, casterID, d.eq, d.items)
		cr0, cr1 := 0, 0
		if row != nil && row.HasParams() {
			r := row.Runs()
			cr0, cr1 = int(r.Value("cr", 0)), int(r.Value("cr", 1))
		}
		c.critBase = critWithSkill(p12, cr0, cr1)
	}
	if pct, ok := c.rowValue("mwhs", 0); ok && pct != 0 {
		c.drainBonus = int(weaponRecoveryBase(ctx, d, casterID) * float64(pct) / 100)
	}
	c.weaponHate = castWeaponThreat(ctx, d, casterID, row, c.str, c.int, c.level)
	c.kindIn = combat.KindInput{AttackerIsPC: true}
	if _, t4, known := equippedWeaponType(ctx, casterID, d.eq, d.items); known {
		c.kindIn.WeaponTypeID4 = t4
	}
	_, c.kindIn.AttackerTransformed = shapeOf(casterID)
	c.imbue = imbueFor(ctx, d.skills, casterID, row)
	return c
}

// rowValue is the cast row's code value[i] (0 when absent).
func (c *castContext) rowValue(code string, i int) (int, bool) {
	if c.row == nil || !c.row.HasParams() {
		return 0, false
	}
	v, ok := c.row.Runs().Values(skillparam.Code(code))
	if !ok {
		return 0, false
	}
	if i < 0 || i >= len(v) {
		return 0, true
	}
	return int(v[i]), true
}

// mayStrike is whether the cast may hurt m: a plain attack or any other.
func (c *castContext) mayStrike(m combat.Monster) bool {
	if dungeonCastBlocked(c.d.hub, c.attacker, m) {
		return false
	}
	if c.plain {
		return maySwingAt(c.casterID, m)
	}
	return mayStrikeMonster(c.casterID, m)
}

// strike resolves every hit of the cast on one target (READ, the order in
// docs/protocol/skill_attack.md "One hit"): critical, block, the damage with
// its terms, the area share, the imbue's add, the knockdown and knockback,
// the death bit; once the target fell (killed, knocked) the cast's later hits
// on it are void (kind 8, 0x5905ef).
func (c *castContext) strike(tg skillTarget) (targetOutcome, error) {
	d := c.d
	m, ok := d.monsters.Get(tg.ID)
	if !ok || m.HP <= 0 || m.Zone != c.attacker.Zone || !c.mayStrike(m) {
		return targetOutcome{}, nil
	}
	out := targetOutcome{before: m, blocked: true, ok: true, imbueOnly: tg.Role == 1, share: tg.Share}
	if m.Structure {
		return c.strikeStructure(out, m)
	}
	defender := monsterDefence(m)
	// The monster's own block and parry through its debuffs (p10, p9 on its
	// book: Water Cancel's 'terd', ...); the block with the bonus the
	// blow's type selects (round 894, monsterBlockChance).
	blockChance := monsterBlockChance(m, c.terms.attackType, playerEvadeBlock(c.ctx, c.casterID, d.eq))
	parry := defender.parry
	c.kindIn.TargetCodeName = m.CodeName
	kind := combat.SelectDamageKind(c.kindIn)
	perHitFixed, fixed := combat.FixedDamagePerHit(kind, m.CodeName)
	shaped := kind == combat.KindTransformed && !fixed
	fixed = fixed || shaped
	magical := c.terms.attackType.IsMagical() && !c.terms.attackType.IsPhysical()
	def, defPct, factor := defender.armour(magical, c.terms.attackType)
	daPct, hasDa := c.rowValue("da", 0)
	atcaMask, hasAtca := c.rowValue("atca", 0)
	atcaPct, _ := c.rowValue("atca", 1)
	flags, recoverMs := knockFlags(m)
	direct := c.skipsWeaponRoll()
	// Cache the unscaled HP drain before settlement. Reading the caster's
	// passives requires a separate lock.
	if !fixed && c.terms.pureDamage <= 0 {
		out.drainPower, out.hasDrain = c.drainPower(m.Level)
	}
	cum, fell := 0, false
	for i := 0; i < c.terms.hits; i++ {
		h := ActionHit{Kind: HitKindDamage, Flags: HitFlagNormal}
		if fell {
			h.Kind, h.Flags = HitKindAbsorbed, 0 // the void hit
			out.hits = append(out.hits, h)
			continue
		}
		if c.d.zerk != nil && c.d.zerk.Active(c.casterID) {
			h.Flags |= 4 // the attacker in HWAN (body mode 1), READ
		}
		var blow combat.Blow
		var bypass bool
		if !direct {
			base, err := c.primaryRoll(m.Level, parry)
			if err != nil {
				return targetOutcome{}, err
			}
			// Round 838: a player's p188 (a devil's spirit skill's 'msid') is
			// the chance to skip the monster's defence: Combat_ResolveDamage
			// rolls trunc(p188) for a PC hitting a non-PC (0x58eddb..0x58ee35)
			// and sets hit flag 0x20, on which Formula_Mitigate* skips d / (1 +
			// p7/100) - p5 (0x40e4f7, READ). OURS: the 0x20 is not sent (the
			// client's reading of it is INFERRED).
			hitDef, hitDefPct := def, defPct
			bypass = ignoreDefenceRoll(c.casterID)
			if bypass {
				hitDef, hitDefPct = 0, 0
			}
			mods := c.modifiers(magical, m.Rarity == combat.RarityUnique, c.terms.attackType, factor, defender.taken)
			blow = c.weaponBlow(base, hitDefPct, hitDef, c.critBase, blockChance, m.Level, mods)
		}
		dmg := 0
		switch {
		case blow.Blocked:
			// A blocked hit jumps past the damage switch (0x58f0ef ->
			// 0x58f0fe, READ): kind 2, no damage, no state.
			h.Kind = HitKindBlocked
			h.Flags &^= HitFlagNormal
		case fixed:
			out.blocked = false
			dmg = perHitFixed
			if shaped {
				dmg = shapeDamage(c.level) // rolled for each hit (READ 0x58f63b)
			}
		case direct && c.terms.pureDamage <= 0:
			out.blocked = false
			dmg = drainShare(out.drainPower, m.HP-cum, tg.Share)
			out.drained += dmg
		case c.terms.pureDamage > 0:
			out.blocked = false
			dmg = areaShare(combat.SkillLevelPenalty(c.terms.pureDamage, c.level, m.Level), tg.Share)
		default:
			out.blocked = false
			if tg.Role != 1 || magical {
				dmg = blow.Damage
			}
			if blow.Critical {
				h.Flags = h.Flags&^HitFlagNormal | HitFlagCritical
			}
			// 'da' on a knocked-down target (READ 0x58f81a..0x58f8ca).
			down := 0
			if hasDa && knockedDown(m.ID, c.now) {
				down = daPct
				dmg = dmg * daPct / 100
			}
			if magical && dmg > 0 {
				out.magicHit = true
			}
			if c.imbue != nil {
				flat, pct, factor := defender.armour(true, c.terms.attackType)
				add, err := c.imbueHit(m.Level, parry, combat.Mitigation{Flat: flat, Percent: pct}, m.Rarity == combat.RarityUnique, bypass, factor, defender.taken)
				if err != nil {
					return targetOutcome{}, err
				}
				out.magicHit = out.magicHit || add > 0
				dmg += c.scaleImbue(add, down)
			}
			// 'atca' against a matching state (READ funcs_004.c:35017).
			if hasAtca && uint32(atcaMask)&statusFX.monsterMask(m.ID) != 0 {
				dmg = int(math.Round(float64(dmg) * (1 + float64(atcaPct)/100)))
			}
			dmg = areaShare(dmg, tg.Share)
			if dmg < 1 {
				dmg = 1 // the floor of a damaging row (READ)
			}
			// 'lfst', the HP drain, replaces the whole computation
			// (Formula_SkillDamageCappedByHP 0x40f750, READ).
			if out.hasDrain {
				dmg = drainShare(out.drainPower, m.HP-cum, tg.Share)
				out.drained += dmg
			}
		}
		h.Damage = uint32(dmg)
		cum += dmg
		if h.Kind != HitKindBlocked && cum >= m.HP {
			h.Kind |= HitDied
			fell = true
		} else if h.Kind != HitKindBlocked && tg.Role == 0 {
			// Knockdown, then knockback (READ 0x58fef0..0x590350).
			out.knock = c.knock(i, m, flags, recoverMs)
			if out.knock != nil {
				fell = true
			}
		}
		out.hits = append(out.hits, h)
	}
	out.total = cum
	return out, nil
}

// A roll can still fail its ammunition gate or lose its target. Only a
// surviving hit can actually move the monster and start the hold.
type pendingMonsterKnock struct {
	hit      int
	kind     uint8
	distance float64
	state    knockState
}

// Roll knockdown before knockback and reserve the winning hit index.
func (c *castContext) knock(i int, m combat.Monster, flags, recoverMs int) *pendingMonsterKnock {
	if ko0, ok := c.rowValue("ko", 0); ok && flags&1 != 0 && !knockedDown(m.ID, c.now) {
		ko1, _ := c.rowValue("ko", 1)
		if rollKnock(knockdownChance(ko0, ko1, m.Level), c.casterID, chanceKnockdown) {
			ms := recoverMs
			if c.row != nil {
				ms += c.row.ActionDurationMs
			}
			return &pendingMonsterKnock{i, HitKindKnockdown, knockdownPush, knockState{until: c.now.Add(time.Duration(ms)*time.Millisecond + knockdownSlack), down: true}}
		}
	}
	if kb0, ok := c.rowValue("kb", 0); ok && flags&2 != 0 {
		if rollKnock(kb0, c.casterID, chanceKnockback) {
			kb1, _ := c.rowValue("kb", 1)
			return &pendingMonsterKnock{i, HitKindKnockback, float64(kb1), knockState{until: c.now.Add(knockbackHold)}}
		}
	}
	return nil
}

func (c *castContext) place(h *ActionHit, m combat.Monster, kind uint8, dist float64, k knockState) {
	dest := knockDestination(c.attacker.Pos, m, dist)
	var y *float64
	if _, dungeon := dungeonOf(m.Zone); dungeon {
		var ok bool
		dest, y, ok = dungeonKnock(c.d.hub, m, dest)
		if !ok {
			return
		}
	}
	landing, region, ix, iy, iz := truncatedLanding(m.Zone, dest)
	if placeMonster(c.d.monsters, m.ID, landing.X, landing.Z, y) {
		h.Kind = h.Kind&HitDied | kind
		h.Region, h.X, h.Y, h.Z = region, ix, iy, iz
		setKnock(m.ID, k)
	}
}

// placeMonster puts monster id at x, z (a knock) and delivers the cell
// crossing the move made, as a step's are (round 785 review: Hub.Place's
// crossing was dropped, so a watcher at the window's edge missed the
// monster entering or leaving it). It reports whether the monster was
// there to move.
func placeMonster(monsters *combat.Hub, id int64, x, z float64, y *float64) bool {
	v := aoiFor(monsters)
	if v == nil {
		_, _, _, ok := monsters.PlaceAt(id, x, z, y)
		return ok
	}
	evs, ok := v.place(id, x, z, y)
	for _, ev := range evs {
		v.deliverViewEvents(ev)
	}
	return ok
}

// settle is called with the hub lock held. Monster HP only decreases in
// a spawn's lifetime. Keep each roll through the killing hit, then void
// the remaining contacts (0x5905ef) before the hub books contribution.
func (o *targetOutcome) settle(hp int) int {
	if hp == o.before.HP {
		return o.total
	}
	o.before.HP = hp
	o.total, o.drained = 0, 0
	for i := range o.hits {
		h := &o.hits[i]
		if o.total >= hp {
			*h = ActionHit{Kind: HitKindAbsorbed}
			continue
		}
		if h.Kind == HitKindBlocked || h.Kind == HitKindAbsorbed {
			continue
		}
		if o.hasDrain {
			h.Damage = uint32(drainShare(o.drainPower, hp-o.total, o.share))
			o.drained += int(h.Damage)
		}
		o.total += int(h.Damage)
		if o.total >= hp {
			h.Kind |= HitDied
		}
	}
	return o.total
}

// applyAttack requires the selected monster to be present at impact. A
// missing primary must not leave an unreported kill on a secondary.
func (c *castContext) applyAttack(outcomes []targetOutcome, action *ActionBlock) bool {
	c.apply(outcomes[:1], action)
	if !outcomes[0].ok {
		return false
	}
	c.apply(outcomes[1:], action)
	return true
}

// apply lands each outcome's damage and states and files its target entry.
func (c *castContext) apply(outcomes []targetOutcome, action *ActionBlock) {
	d := c.d
	for i := range outcomes {
		o := &outcomes[i]
		var ok bool
		if o.before.Structure {
			c.landOnStructure(o)
			action.Targets = append(action.Targets, ActionTarget{UID: uint32(o.before.ID), Kind: ActionTargetMonster, Hits: o.hits})
			continue
		}
		o.updated, o.died, ok, o.watchers, o.killHits = damageRollWatched(d.hub, d.monsters, o.before.ID, c.casterID, o.settle)
		if !ok {
			o.ok = false
			continue
		}
		recoverLinks(c.ctx, d, c.casterID, o.total)
		if o.died {
			noteMonsterKilled(d.hub, d.parties, o.killHits, o.updated)
			guardKill(c.ctx, d, c.casterID, o.updated, o.killHits)
		} else {
			if k := o.knock; k != nil {
				c.place(&o.hits[k.hit], o.updated, k.kind, k.distance, k.state)
			}
			// The blow's record for the AI: damage and hate (round 894,
			// skillhate.go's blowRecordFor; credited on the monster's threat
			// table by the AI tick).
			noteBlow(d.monsters, o.before.ID, c.casterID, c.blowRecordFor(*o))
			statusFX.hitMonster(d, o.updated, o.magicHit)
			if !o.blocked {
				// Combat_ApplyStatusEffects writes the state bits at hit+8
				// (READ 0x58f72d). As on players, an extra target reached
				// only by the imbue receives only the imbue's states.
				var bits uint32
				if !o.imbueOnly {
					bits = statusFX.applyToMonster(d, c.casterID, c.row, o.before.ID, c.now)
				}
				if c.imbue != nil {
					bits |= statusFX.applyToMonster(d, c.casterID, c.imbue.row, o.before.ID, c.now)
				}
				for j := range o.hits {
					if k := o.hits[j].Kind & 0x7f; k != HitKindBlocked && k != HitKindAbsorbed {
						o.hits[j].Status = bits
						break
					}
				}
			}
		}
		action.Targets = append(action.Targets, ActionTarget{UID: uint32(o.before.ID), Kind: ActionTargetMonster, Hits: o.hits})
	}
}

// performSkillAttack resolves a cast of castRow at the request's monster
// and its area, answers the caster with OpAttackResult (the action block
// attached), tells the zone, and pays the kills. report, when not nil,
// learns whether the primary was struck and whether it blocked every hit.
func performSkillAttack(ctx context.Context, d combatDeps, sess *gateway.Session, characterID int64,
	castRow *refdata.Skill, req *UseSkillRequest, terms skillBlowTerms, report *blowReport) error {
	chars, eq, items, hub, monsters, zerk := d.chars, d.eq, d.items, d.hub, d.monsters, d.zerk
	primaryID := req.TargetMonsterID
	refuse := func(msg string) error {
		return refuseAttackCast(hub, sess, req, msg)
	}
	primary, ok := monsters.Get(primaryID)
	if !ok {
		return refuse("target not found")
	}
	attacker, ok := hub.EntityBySession(sess.ID())
	if !ok || attacker.Zone != primary.Zone {
		return refuse("target not found")
	}
	now := time.Now()
	playerHPNow := 0
	if ch, err := chars.GetByID(ctx, characterID); err == nil && ch != nil {
		playerHPNow = ch.HP
	}
	noteSkillDeps(d)

	action := &ActionBlock{Target: uint32(primaryID), TargetKind: ActionTargetMonster}
	// SPRINT ('tel3', round 785, skillmove.go): the caster is put beside the
	// target before the blow -- FUN_005862e0's tel3 branch builds the move in
	// the same context the blow resolves in, and EngageSkill applies it
	// (0x593540) before Skill_ApplyEffectsAndNotify.
	if limit, ok := sprintLimit(castRow); ok {
		dest := sprintDestination(attacker.Pos, sprintTarget(attacker.Pos, &primary),
			float64(combat.PlayerBCRadius+primary.BCRadius), limit)
		dest = sprintLandingOnSurface(attacker.Zone, dest)
		dest = skillMoveStop(hub, attacker, dest)
		landing, region, ix, iy, iz := truncatedLanding(attacker.Zone, dest)
		if moveBySkill(sess, hub, chars, req.SkillID, landing, now) {
			action.Flags |= ActionFlagMove
			action.MoveRegion, action.MoveX, action.MoveY, action.MoveZ = region, ix, iy, iz
			attacker.Pos = landing
			attacker.Move = nil
		}
	}
	if dungeonCastBlocked(hub, attacker, primary) {
		return refuse(monsterStrikeRefusal(characterID, primary))
	}

	cc := newCastContext(ctx, d, characterID, attacker, castRow, terms)
	action.HitCount = uint8(cc.terms.hits)
	roll, err := cc.rollArea(monsterAreaTarget(primary), false)
	if err != nil {
		return refuse("damage calculation failed")
	}
	outcomes := roll.monsters
	if len(outcomes) == 0 {
		return refuse("target not found")
	}
	// The ammunition (round 838, ammo.go): spent once a cast, after the
	// blows are resolved and before they land (Skill_BuildUseContext_A); none
	// in slot 7 now, no blow.
	if r := spendAmmo(ctx, sess, chars, eq, d.inv, items, characterID, castRow); r != "" {
		return refuse(r)
	}
	if !cc.applyAttack(outcomes, action) {
		return refuse("target not found")
	}
	playerDrain := cc.landSecondary(roll.players, action)
	queueHawk(d, attacker, primaryID, false, outcomes[0].before.ID == primaryID && outcomes[0].ok && !outcomes[0].died)
	if report != nil && outcomes[0].before.ID == primaryID {
		report.Landed, report.Blocked = true, outcomes[0].blocked
	}
	wearWeapon(ctx, eq, characterID, cc.terms.hits)
	if cc.terms.pureDamage > 0 && len(outcomes) > 0 && outcomes[0].ok {
		restoreFromDamage(ctx, d, attacker, castRow, min(outcomes[0].before.HP, outcomes[0].total))
	}
	if drained := drainedBy(outcomes) + playerDrain; drained > 0 {
		if e, ok := hub.EntityByCharacterID(characterID); ok {
			if hp := healCharacter(ctx, hub, chars, eq, items, d.skills, d.mp, e, drained, 0); hp >= 0 {
				playerHPNow = hp
			}
		}
	}

	// The caster's answer: the legacy single-target fields describe the
	// primary (the first outcome), the action block everything.
	first := outcomes[0]
	result := echoed(req, &AttackResult{MonsterID: first.before.ID, MonsterDamage: int32(first.total),
		MonsterRemainingHP: int32(first.updated.HP), MonsterDied: first.died, PlayerHP: int32(playerHPNow), Action: action})
	for _, h := range first.hits {
		if h.Flags&HitFlagCritical != 0 {
			result.PlayerCritical = true
		}
	}
	if zerk != nil {
		result.BerserkGauge = int32(zerk.Gauge(characterID))
		result.BerserkActive = zerk.Active(characterID)
	}
	levelUps, kills, err := payKills(ctx, d, characterID, outcomes, result)
	if err != nil {
		return err
	}
	// The primary's synchronous counter, as performAttack's legacy branch
	// (off under -monster-battle, where the AI tick strikes).
	var strike *MonsterAttacked
	if !first.died && first.ok && !monsterBattle.Load() && monsters.CounterattackReady(first.before.ID, time.Now()) && monsterMayAct(first.before.ID) {
		var reflected int
		out, err := monsterStrike(ctx, strikeDeps{counterReturn: &reflected, retaliation: &d, chars: chars, eq: eq, items: items, mp: d.mp, hub: hub, potions: d.potions}, first.updated, combat.MonsterSkill{}, characterID, cc.level)
		if reflected > 0 {
			defer returnToMonster(ctx, d, characterID, first.before.ID, reflected)
		}
		if err != nil {
			return err
		}
		if out.dropped {
			if hp, _, e := chars.ApplyDamage(ctx, characterID, 0); e == nil {
				result.PlayerHP = int32(hp)
			}
		} else {
			result.MonsterCritical = out.critical
			result.PlayerBlocked = out.blocked
			result.PlayerDamageTaken = int32(out.damage)
			result.PlayerDied = out.died
			result.PlayerHP = int32(out.hp)
			result.DeathExpLost = out.deathExpLost
			result.Wall = out.wall
			strike = out.message(first.before.ID, characterID)
			// The counter rolls the primary range, so it names the primary
			// attack skill, as performAttack's does (round 785 review: the
			// client had no skill id for the clip and the sounds).
			strike.SkillID = strikeSkillID(first.updated, combat.MonsterSkill{})
		}
	}
	if err := sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: result.Encode()}); err != nil {
		return err
	}
	for _, lu := range levelUps {
		announceLevelUp(d.hub, characterID, lu, d.chars)
		if err := sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: lu.Encode()}); err != nil {
			return err
		}
	}
	for _, k := range kills {
		if k.exp != nil {
			sendExpGainTo(sess, *k.exp)
		}
	}
	announceCastWith(hub, characterID, req, castRow, action)
	if err := announceOutcomes(ctx, d, sess, characterID, outcomes, kills, primaryID); err != nil {
		return err
	}
	if strike != nil {
		var others []world.Entity
		for _, e := range first.watchers {
			if e.Session != nil && e.Session.ID() != sess.ID() {
				others = append(others, e)
			}
		}
		pushMonsterStrike(sess, others, strike)
		if strike.Wall.Broke {
			endBrokenWall(hub, characterID)
		}
		if strike.TargetDied {
			returnAfterKill(ctx, chars, eq, hub, characterID)
		}
	}
	return nil
}

// killPaid is one kill's payout, kept for the messages after the result.
type killPaid struct {
	id   int64
	gold int64
	exp  *charmsg.ExpGain
}

// payKills pays every kill of the cast (grantKill, as a blow's kill pays),
// summing what the caster's result reports.
func payKills(ctx context.Context, d combatDeps, characterID int64, outcomes []targetOutcome, result *AttackResult) ([]*LevelUp, []killPaid, error) {
	var levelUps []*LevelUp
	var kills []killPaid
	for _, o := range outcomes {
		if !o.died || !o.ok {
			continue
		}
		scratch := &AttackResult{}
		lu, gold, err := grantKill(ctx, d, characterID, o.before, scratch, o.killHits)
		if err != nil {
			return nil, nil, err
		}
		if result != nil {
			result.ExpGained += scratch.ExpGained
			result.SkillExpGained += scratch.SkillExpGained
			if scratch.PlayerHP != 0 {
				result.PlayerHP = scratch.PlayerHP
			}
			if d.zerk != nil {
				result.BerserkGauge = scratch.BerserkGauge
			}
		}
		if lu != nil {
			levelUps = append(levelUps, lu)
		}
		kills = append(kills, killPaid{id: o.before.ID, gold: gold, exp: scratch.expGain})
	}
	return levelUps, kills, nil
}

// announceOutcomes tells every target's watchers its damage or its death.
// reportedPrimary is the first target of a cast that an OpAttackResult has
// told the caster, 0 when none did. Of such a cast the caster is not sent the
// first target's health, nor any death: the client plays the hit block's
// deaths as the blow lands. The other targets' health is in no result, so it
// is sent (round 1114).
// sess is the killer's (its quest credit).
func announceOutcomes(ctx context.Context, d combatDeps, sess *gateway.Session, characterID int64, outcomes []targetOutcome, kills []killPaid, reportedPrimary int64) error {
	for _, o := range outcomes {
		if !o.ok {
			continue
		}
		var others []world.Entity
		for _, e := range o.watchers {
			if e.Session == nil {
				continue
			}
			if reportedPrimary != 0 && sess != nil && e.Session.ID() == sess.ID() && (o.died || o.before.ID == reportedPrimary) {
				continue
			}
			others = append(others, e)
		}
		if o.died {
			var gold int64
			for _, k := range kills {
				if k.id == o.before.ID {
					gold = k.gold
				}
			}
			if err := announceKill(ctx, d, sess, others, characterID, o.before, gold, o.updated, o.killHits); err != nil {
				return err
			}
			continue
		}
		msg := &MonsterDamaged{MonsterID: o.before.ID, Damage: int32(o.total), RemainingHP: int32(o.updated.HP)}
		for _, e := range others {
			sendMonsterPush(e.Session, &proto.Packet{Opcode: OpMonsterDamaged, Data: msg.Encode()})
		}
	}
	return nil
}

// Snapshot both defenses and their modifiers together for all hits,
// including both damage components of a hawk strike.
type monsterDefender struct {
	base                   combat.Defenses
	bleed, decay, weakness int
	parry, taken           float64
	stats                  map[int]buff.Totals
}

func monsterDefence(m combat.Monster) monsterDefender {
	stats := monsterBooks.ParamTotals(m.ID)
	d := monsterDefender{base: m.Defenses, stats: stats,
		parry: stats[buff.ParamParry].Apply(combat.MonsterParryRate(m)), taken: 1}
	statusFX.mu.RLock()
	if h := statusFX.mobs[m.ID]; h != nil {
		d.bleed = h.DefenceCut()
		d.decay, d.weakness = h.CurseCut(false), h.CurseCut(true)
		d.parry = h.ParryRate(d.parry)
		d.taken = h.TakenFactor()
	}
	statusFX.mu.RUnlock()
	return d
}

// READ: Decay and Weakness use params 5 and 6 respectively. As for
// characters the cut is capped at 70% after bleeding. The book's
// absorption (174..177) is separate from Dissociation (180/181).
func (d monsterDefender) armour(magical bool, attack combat.AttackType) (flat, pct, factor float64) {
	p, curse := 0, d.decay
	if magical {
		p, curse = 1, d.weakness
	}
	base := d.base.For(magical)
	raw := d.stats[buff.ParamPhysDefFlat+p].Apply(base.Flat)
	flat = defenceAfterCurses(raw, d.bleed, curse)
	pct = d.stats[buff.ParamPhysDefPct+p].Apply(base.Percent)
	return flat, pct, d.stats[absorptionParam(magical, attack)].Factor()
}

func scaleMonsterHit(dmg int, factor float64) int {
	if dmg <= 0 || factor == 1 {
		return dmg
	}
	return max(1, int(float64(dmg)*factor))
}

// The targeted Warlock rows are ordinary hostile actions. Keep friendly,
// ground, passive and unrelated status-only skills on their existing paths.
func isLifeDrain(row *refdata.Skill) bool {
	return row != nil && row.ZeroDamage && !row.NoCombatParam && row.ActionKind == 0 &&
		row.TargetRequired && !row.TargetLand && !row.TargetSelf && !row.TargetAlly && !row.TargetParty &&
		row.Runs().Value("lfst", 0) > 0
}

// drainDamage is Formula_SkillDamageCappedByHP (0x40f750, READ): D =
// lfst[0] + the caster's getv BSHP variable + the 'mwhs' weapon term.
// when the target out-levels the caster D loses 2.5 % a level
// (0xb45e50), floored at trunc(D x 0.1); then trunc(share x D / 100), or
// what HP the target has left when D exceeds it. Equality still takes
// the area share (READ 0x40f80f..0x40f81f).
func (c *castContext) drainDamage(level, left, share int) (int, bool) {
	d, ok := c.drainPower(level)
	return drainShare(d, left, share), ok
}

func (c *castContext) drainPower(level int) (int, bool) {
	v, ok := c.rowValue("lfst", 0)
	if !ok {
		return 0, false
	}
	d0 := v + passiveVar(c.casterID, "BSHP") + c.drainBonus
	d := d0
	if diff := level - c.level; diff > 0 {
		d = int(float64(d) * (1 - 2.5*float64(diff)/100))
		if floor := int(float64(d0) * 0.1); d < floor {
			d = floor
		}
	}
	return d, true
}

func drainShare(d, left, share int) int {
	if d > left {
		return max(left, 0)
	}
	return d * share / 100
}

// drainedBy sums what a cast's 'lfst' hits took.
func drainedBy(outcomes []targetOutcome) int {
	n := 0
	for _, o := range outcomes {
		if o.ok {
			n += o.drained
		}
	}
	return n
}

// monsterStat returns a monster's whole-percent chance after its book entries.
func monsterStat(id int64, param int, base int) int {
	t, ok := monsterBooks.ParamTotals(id)[param]
	if !ok {
		return base
	}
	return int(t.Apply(float64(base)))
}

// READ 0x5939e5..0x593a52: dmgt[0,1] recover HP and MP from damage
// actually inflicted. Only the MP component occurs on the Bard rows.
func restoreFromDamage(ctx context.Context, d combatDeps, caster world.Entity, row *refdata.Skill, damage int) {
	if damage <= 0 || !row.HasParams() {
		return
	}
	v, ok := row.Runs().Values("dmgt")
	if !ok || len(v) < 2 {
		return
	}
	hp, mp := damage*int(v[0])/100, damage*int(v[1])/100
	if hp > 0 || mp > 0 {
		healCharacter(ctx, d.hub, d.chars, d.eq, d.items, d.skills, d.mp, caster, hp, mp)
	}
}

// Recheck the integer position carried in the hit. Truncating just inside a
// diagonal wall can put the actual landing on the other side of it.
func dungeonKnock(hub *world.Hub, m combat.Monster, dest world.Position) (world.Position, *float64, bool) {
	from := monsterOrigin(m)
	caster := world.Entity{Zone: m.Zone, Pos: from}
	dest.X, dest.Z, _ = doorStop(hub, caster, from.X, from.Z, dest.X, dest.Z)
	shut := shutIn(hub)
	r, ok := navWalkGated(shut, MoverMonster, m.Zone, from, dest.X, dest.Z)
	if !ok {
		return dest, nil, !r.Blocked
	}
	dx, dz := r.X-from.X, r.Z-from.Z
	length := math.Hypot(dx, dz)
	for back := 0.0; back <= length; back += 0.5 {
		k := 1.0
		if length > 0 {
			k -= back / length
		}
		p, _, _, _, _ := truncatedLanding(m.Zone, world.Position{X: from.X + dx*k, Z: from.Z + dz*k})
		if _, _, blocked := doorStop(hub, caster, from.X, from.Z, p.X, p.Z); blocked {
			continue
		}
		if at, ok := navWalkGated(shut, MoverMonster, m.Zone, from, p.X, p.Z); ok && !at.Blocked {
			p.Y = at.Y
			return p, &p.Y, true
		}
	}
	return from, nil, false
}

// Check before committing a player attack and again for each resolved hit.
// The original's interrupted-path refusal is 0x3010 (s:0x58e3c7).
func dungeonTargetBlocked(hub *world.Hub, id int64, m combat.Monster) bool {
	if _, dungeon := dungeonOf(m.Zone); !dungeon || hub == nil {
		return false
	}
	e, ok := hub.EntityByCharacterID(id)
	return ok && e.Zone == m.Zone && dungeonCastBlocked(hub, e, m)
}

func dungeonCastBlocked(hub *world.Hub, e world.Entity, m combat.Monster) bool {
	_, dungeon := dungeonOf(m.Zone)
	return dungeon && !dungeonLineClear(hub, m.Zone, dungeonTargetPosition(e), monsterOrigin(m))
}
