package session

import (
	"context"
	"encoding/binary"
	"math"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Job PvP (round 802; docs/protocol/jobs.md "Job PvP"). A player in a job
// suit attacks an opposed player -- a trader or hunter a thief, a thief a
// trader or hunter -- or that player's COS (the transport): the plain attack
// and offensive skills. READ in SR_GameServer.exe for the
// rules (CGObjPC::vslot_394, the caravan rule, the death cause, the job
// death and the kill credit; jobs/pvp.go has each); the blow is the cast's
// own pipeline with the defender's side a player's (its armour, parry, block
// and evasions) or a COS's (its row's defence), as the engine's
// Combat_ResolveDamage takes any object.
//
// The target kinds on OpenSRO's attack and skill requests (OURS wire):
//
//	OpAttack     {..., i64 target, [u8 kind]}  kind 3 a character, 4 a COS uid
//	OpUseSkill   targetType 3 names a character for a hostile row; a COS
//	             uid (>= 0x7e000000) under targetType 1 names a COS
//	OpPlayerStruck 0x0118 (the zone, the attacker too: his target
//	             window's HP; OURS): u32 attacker, u8 kind (0 character,
//	             2 COS), u32 target, i32 damage, u8 flags (1 crit, 2 blocked,
//	             4 died, 8 knock, 16 independent hit, 32 hawk), i32 hp, i32 max hp; the struck character's own
//	             copy adds i64 the character exp its death cost. With bit 8
//              both copies end in PlayerKnock and u32 hold in ms.
//
// Area casts share the collector in skilltargets.go. A COS cannot be knocked. The swing repeats on the
// base attack's re-use delay while the target is alive and in reach (the
// engine's keep-up, as for a monster). Round 897: two cape enemies fight
// (freepvp.go), and with -player-killing on any other pair may be a murder
// attack (pk.go, jobs.AttackCodeWith); off, such a pair is refused 0x3025.

// OpPlayerStruck is the zone's news of a blow on a player or a COS.
const OpPlayerStruck uint16 = 0x0118

// The request's target kinds.
const (
	PvPTargetCharacter byte = 3
	PvPTargetCOS       byte = 4
)

// pvpTarget is a resolved player-side target: a character, or a COS with
// its owner.
type pvpTarget struct {
	kind  byte
	uid   uint32
	char  int64        // the character struck (0 for a COS)
	owner world.Entity // the character, or the COS's owner
	cos   *cosObj
}

func (t pvpTarget) hawkTarget() int64 {
	if t.cos != nil {
		return int64(t.uid)
	}
	return t.char
}

// A reused character ID or a new arrival in the same zone does not
// continue the action. COS UIDs are transient, so check the object too.
func (t pvpTarget) sameObject(other pvpTarget) bool {
	return t.kind == other.kind && t.uid == other.uid && t.cos == other.cos &&
		t.owner.CharacterID == other.owner.CharacterID && t.owner.Session == other.owner.Session &&
		t.owner.Arrival == other.owner.Arrival
}

// resolvePvPTarget finds the target of kind and id in the attacker's zone.
func resolvePvPTarget(hub *world.Hub, attacker world.Entity, kind byte, id int64) (pvpTarget, bool) {
	switch kind {
	case PvPTargetCharacter:
		e, ok := hub.EntityByCharacterID(id)
		if !ok || e.Zone != attacker.Zone || !buffBooks.CanSee(attacker.CharacterID, id) {
			return pvpTarget{}, false
		}
		return pvpTarget{kind: kind, uid: uint32(id), char: id, owner: e}, true
	case PvPTargetCOS:
		o := cosWorld.get(uint32(id))
		if o == nil {
			return pvpTarget{}, false
		}
		cosWorld.mu.Lock()
		owner, zone, dead := o.owner, o.zone, o.dead
		cosWorld.mu.Unlock()
		if dead || zone != attacker.Zone || !buffBooks.CanSee(attacker.CharacterID, owner) {
			return pvpTarget{}, false
		}
		e, ok := hub.EntityByCharacterID(owner)
		if !ok {
			return pvpTarget{}, false
		}
		return pvpTarget{kind: kind, uid: uint32(id), owner: e, cos: o}, true
	}
	return pvpTarget{}, false
}

// isCOSUID reports an id in the COS uid range (cosUIDBase).
func isCOSUID(id int64) bool { return id >= int64(cosUIDBase) && id < npcUIDFloor }

// npcUIDFloor is where the NPCs' uids begin (npcspawn.UIDBase).
const npcUIDFloor = 0x7f000000

// pvpFighter is the job rules' view of a character.
func pvpFighter(ctx context.Context, d combatDeps, e world.Entity) jobs.Fighter {
	f := jobs.Fighter{Job: jobStateNow(ctx, e.CharacterID), Level: e.Level}
	f.InTown = safeRegions.Load() != nil && inTownAt(e)
	if d.parties != nil {
		if p, ok := d.parties.Get(e.CharacterID); ok && p != nil {
			f.PartyID = int64(p.ID)
		}
	}
	if f.Job == jobs.StateTrader {
		f.TradeGoods = haveTradeItem(ctx, e.CharacterID)
		f.TradeScale = lastTradeScale(e.CharacterID)
		f.SafeTrade = jobRecord(ctx, e.CharacterID).Safe.Status
	}
	// Round 897: the cape and the murder limits' counters.
	f.Cape = capeOf(e.CharacterID)
	c := pkCountersOf(e.CharacterID)
	f.Penalty, f.DailyPK = c.Penalty, c.Daily
	return f
}

// pvpRefusal is vslot_394 for attacker against t: 0 to strike.
func pvpRefusal(ctx context.Context, d combatDeps, attacker world.Entity, t pvpTarget) uint16 {
	if t.owner.Life == world.LifeDead && t.cos == nil {
		return jobs.ErrWrongTarget
	}
	if attackerUntouchable(d.hub, t.owner.CharacterID) {
		return untouchableCode
	}
	own := t.owner.CharacterID == attacker.CharacterID
	// Round 934 (scopedrules.go, OURS): a scoped rule refusing player fights
	// where the attacker or the one attacked stands: 0x3025, the engine's
	// answer when murder is off.
	if !own && refuseScopedAction(ctx, attacker.Session, settings.RuleActionPK, ScopedPKKey, "", attacker, t.owner) {
		return jobs.ErrPKProhibited
	}
	return playerAttackCode(ctx, d, attacker, t, true)
}

func playerAttackCode(ctx context.Context, d combatDeps, attacker world.Entity, t pvpTarget, direct bool) uint16 {
	own := t.owner.CharacterID == attacker.CharacterID
	// Round 1040: in the battle arena the teams alone decide; round 1041: and
	// in Capture the Flag.
	if !own {
		if code, in := groundAttack(ctx, d, attacker, t.owner); in { // round 1058: and at a fortress's war the guilds
			return code
		}
	}
	// Round 844 (lane V): two guilds at war fight (guildwar.go). Round 897:
	// the cape and the murder half (pk.go).
	// A delayed hit may continue a murder already recorded for this pair.
	// Dropping a cape cannot turn a pending pulse or a summon into a new PK.
	holds := pkHolds(attacker.CharacterID, t.owner.CharacterID)
	m := jobs.Murder{On: playerKilling.Load() && (direct || holds), Holds: holds}
	return jobs.AttackCodeWith(pvpFighter(ctx, d, attacker), pvpFighter(ctx, d, t.owner), own, false,
		!own && guildsHostile(ctx, attacker.CharacterID, t.owner.CharacterID), m)
}

// untouchableCode is 0x3020 (s:0x5291d0's body-mode test).
const untouchableCode uint16 = 0x3020

// pvpRefusalText is the code's client key: the client resolves a result's
// "UIIT_" error through its text table (OURS: OpAttackResult has no code
// field). READ: the category-4 switch c:0x7b8b40 (table c:0x7bb868).
func pvpRefusalText(code uint16) string {
	switch code {
	case jobs.ErrWrongTarget:
		return "UIIT_SKILL_USE_FAIL_WRONGTARGET"
	case jobs.ErrNoBattleField:
		return "UIIT_MSG_SKILL_USE_FAIL_ITS_NOT_A_BATTLE_FIELD"
	case jobs.ErrPartyMember:
		return "UIIT_MSG_SKILL_USE_FAIL_CANT_ATTACK_PARTY_MEMBER"
	case jobs.ErrCaravanLevel1:
		return "UIIT_MSG_SKILL_USE_FAIL_CANT_ATTACK_CARAVAN_LEVEL1"
	case jobs.ErrPKProhibited:
		return "UIIT_MSG_SKILL_USE_FAIL_PK_PROHIBITED_IN_THIS_SERVER"
	case jobs.ErrYourLevelLow:
		return "UIIT_MSG_SKILL_USE_FAIL_YOUR_LEVEL_TOO_LOW_TO_PK"
	case jobs.ErrTargetLevelLow:
		return "UIIT_MSG_SKILL_USE_FAIL_TARGET_LEVEL_TOO_LOW_TO_PK"
	case jobs.ErrDailyPKLimit:
		return "UIIT_MSG_SKILL_USE_FAIL_DAILY_PKLIMIT_EXCEEDED"
	case jobs.ErrTotalPKLimit:
		return "UIIT_MSG_SKILL_USE_FAIL_TOTAL_PKLIMIT_EXCEEDED"
	case jobs.ErrPathBlocked:
		return "UIIT_SKILL_USE_FAIL_PATH_INTERRUPTED"
	case untouchableCode:
		return untouchableRefusal
	case siege.ErrCannotAttackAlly:
		return "UIIT_MSG_FORT_BATTLE_ERR_CANT_ATTACK_ALLYGUILD"
	case jobs.SilentRefusal:
		return ""
	}
	return invalidTargetRefusal
}

// pvpTargetPos is where t stands now.
func pvpTargetPos(t pvpTarget, now time.Time) world.Position {
	if t.cos != nil {
		cosWorld.mu.Lock()
		defer cosWorld.mu.Unlock()
		return t.cos.at(now)
	}
	pos := t.owner.Pos
	if t.owner.Move != nil {
		if p, _ := t.owner.Move.At(now); p != (world.Position{}) {
			pos = p
		}
	}
	return pos
}

// pvpInReach is characterInReach against the target's spot (a COS's own
// body radius, col 50).
func pvpInReach(ctx context.Context, d combatDeps, attacker world.Entity, t pvpTarget, skillRange int) bool {
	tp := pvpTargetPos(t, time.Now())
	dist := math.Hypot(attacker.Pos.X-tp.X, attacker.Pos.Z-tp.Z)
	tbc := combat.PlayerBCRadius
	if t.cos != nil {
		cosWorld.mu.Lock()
		tbc = t.cos.row.BCRadius
		cosWorld.mu.Unlock()
	}
	_, reach := combat.ApproachBand(combat.PlayerBCRadius, tbc,
		statusFX.playerRange(attacker.CharacterID, combat.EffectiveRange(skillRange, equippedWeaponRange(ctx, attacker.CharacterID, d.eq, d.items))))
	return combat.InReach(dist, reach)
}

// READ FUN_0058d7a0: a skill with no 'da' is refused on a downed
// character before the cast pays its costs. A COS is a separate target.
func (t pvpTarget) downRefuses(row *refdata.Skill) bool {
	return t.cos == nil && playerKnockedDown(t.char, time.Now()) && species.KnockOf(row).Da == 0
}

// pvpHit is one hit of a blow on a player-side target.
type pvpHit struct {
	magical bool
	imbued  bool // magic supplied by an imbue on a physical hit
	damage  int
	// READ 0x58fae1..0x58fb36. Guard and reflection use the raw components,
	// before imbue scaling, status bonus and area share change the total.
	componentsKnown         bool
	physicalPart, magicPart int
	critical                bool
	blocked                 bool
	swing                   *swingCast // first hit of a player basic attack
	skillContact            bool       // character attack followed by an action block
	independent             bool       // no owner swing or matching AttackResult
	hawk                    bool       // display the number at the summon animation event
	// Roll per hit. Only move the victim once payment and damage succeed.
	kind uint8
	dist float64
	hold time.Duration
}

// pvpStrike resolves every hit of a cast (or a swing: row the base attack)
// on t, the defender's side a player's or a COS's. READ: the order of
// castContext.strike (critical, block, the damage with its terms, the
// share); the rest is OURS (the package comment).
func pvpStrike(ctx context.Context, d combatDeps, attacker world.Entity, row *refdata.Skill, terms skillBlowTerms, t pvpTarget) ([]pvpHit, error) {
	c := newCastContext(ctx, d, attacker.CharacterID, attacker, row, terms)
	return c.strikePlayer(t, skillTarget{ID: int64(t.uid), Share: 100})
}

func (c *castContext) strikePlayer(t pvpTarget, tg skillTarget) ([]pvpHit, error) {
	ctx, d, attacker, row, terms := c.ctx, c.d, c.attacker, c.row, c.terms
	magical := terms.attackType.IsMagical() && !terms.attackType.IsPhysical()
	targetHP := 0
	defLevel, def, block, parry := 0, 0.0, 0, 0.0
	var imbueArmor combat.Mitigation
	defPct := 0.0
	critEvade := 0.0
	if t.cos != nil {
		cosWorld.mu.Lock()
		r := t.cos.combatStatsLocked()
		targetHP = t.cos.rec.HP
		cosWorld.mu.Unlock()
		armor := r.defenses.For(magical)
		imbueArmor = r.defenses.Magical
		defLevel, def, defPct, block = r.level, armor.Flat, armor.Percent, r.block
		parry = r.parry // round 894: its col 75, not MonsterRate
		critEvade = monsterEvasion
	} else {
		defLevel = t.owner.Level
		var err error
		// Round 875: the wearer's Str / Int scale the armour's PDStr / MDInt.
		str, intel := 0, 0
		if c, cerr := d.chars.GetByID(ctx, t.char); cerr == nil && c != nil {
			str, intel = c.TotalStr(), c.TotalInt()
			targetHP = c.HP
		}
		if magical {
			def, err = defenderMagicArmorExact(ctx, t.char, intel, d.eq, d.items)
		} else {
			def, err = defenderArmorExact(ctx, t.char, str, d.eq, d.items)
		}
		if err != nil {
			return nil, err
		}
		defPct = playerMitigationPercent(ctx, t.char, d.eq, d.items, magical)
		if c.imbue != nil {
			if magical {
				imbueArmor = combat.Mitigation{Flat: def, Percent: defPct}
			} else {
				imbueArmor.Flat, err = defenderMagicArmorExact(ctx, t.char, intel, d.eq, d.items)
				if err != nil {
					return nil, err
				}
				imbueArmor.Percent = playerMitigationPercent(ctx, t.char, d.eq, d.items, true)
			}
		}
		block = defenderBlock(ctx, t.char, d.eq, d.items, terms.attackType)
		// Round 894: the defender's whole parry rate, 10 + level + armour
		// (playerEra); the armour term alone was taken as the rate.
		parry = playerEra(ctx, t.char, defLevel, d.eq, d.items)
		critEvade = playerEvadeCrit(ctx, t.char, d.eq)
	}
	critChance := combat.EvadedChance(c.critBase, critEvade)
	blockChance := combat.EvadedChance(block, playerEvadeBlock(ctx, attacker.CharacterID, d.eq))
	k := species.KnockOf(row)
	downAttack := t.cos == nil && k.Da != 0 && playerKnockedDown(t.char, c.now)
	canKnock := tg.Role == 0 && t.cos == nil && k.Knocks() && playerKnockable(t.char, c.now)
	atcaPct := 0
	if mask, ok := c.rowValue("atca", 0); ok && t.cos == nil && statusFX.characterMask(t.char)&uint32(mask) != 0 {
		atcaPct, _ = c.rowValue("atca", 1)
	}
	absorb, imbueAbsorb, taken := 1.0, 1.0, 1.0
	if t.cos == nil {
		absorb = playerAbsorption(t.char, magical, terms.attackType)
		if c.imbue != nil {
			imbueAbsorb = playerAbsorption(t.char, true, terms.attackType)
		}
		taken = statusFX.takenFactor(t.char)
	}
	var out []pvpHit
	knownHP := targetHP > 0
	drain := isLifeDrain(row)
	direct := c.skipsWeaponRoll()
	for i := 0; i < c.terms.hits; i++ {
		var blow combat.Blow
		if !direct {
			base, err := c.primaryRoll(defLevel, parry)
			if err != nil {
				return nil, err
			}
			mods := c.modifiers(magical, false, terms.attackType, absorb, taken)
			mods.KeepBlocked = t.cos == nil && keepsBlocked(t.char)
			blow = c.weaponBlow(base, defPct, def, critChance, blockChance, defLevel, mods)
		}
		h := pvpHit{magical: magical, componentsKnown: true, critical: blow.Critical, blocked: blow.Blocked}
		if blow.Held > 0 && !drain && terms.pureDamage == 0 {
			// A blocked hit's parts, for the shield's return alone.
			if magical {
				h.magicPart = blow.Held
			} else {
				h.physicalPart = blow.Held
			}
		}
		if !blow.Blocked {
			dmg := blow.Damage
			if tg.Role == 1 && !magical {
				dmg = 0
				h.critical = false
			}
			down := 0
			if downAttack {
				down = k.Da
				dmg = dmg * down / 100
			}
			if !drain && terms.pureDamage == 0 {
				if magical {
					h.magicPart = dmg
				} else {
					h.physicalPart = dmg
				}
			}
			if c.imbue != nil && !drain && terms.pureDamage == 0 {
				add, err := c.imbueHit(defLevel, parry, imbueArmor, false, false, imbueAbsorb, taken)
				if err != nil {
					return nil, err
				}
				if down != 0 {
					add = add * down / 100
				}
				h.magicPart += add
				h.imbued = add > 0
				dmg += c.scaleImbue(add, 0)
			}
			if atcaPct != 0 {
				dmg = int(math.Round(float64(dmg) * (1 + float64(atcaPct)/100)))
			}
			if dmg < 1 {
				dmg = 1
			}
			if terms.pureDamage > 0 {
				dmg = combat.SkillLevelPenalty(terms.pureDamage, c.level, defLevel)
				h.critical = false
			}
			if drain {
				dmg, _ = c.drainDamage(defLevel, targetHP, tg.Share)
				h.critical = false
			} else {
				dmg = areaShare(dmg, tg.Share)
			}
			h.damage = dmg
			targetHP -= dmg
			if canKnock && targetHP > 0 {
				h.kind, h.dist, h.hold = rollKnockOnPlayer(k, defLevel, chanceKnockdown, chanceKnockback, func(chance int, kind combat.ChanceKind) bool {
					if qaKnockPercent >= 0 {
						chance = qaKnockPercent
					}
					return rollKnock(chance, attacker.CharacterID, kind)
				})
			}
		}
		out = append(out, h)
		if h.kind != 0 || (knownHP && targetHP <= 0) {
			break // later hits are void, as in castContext.strike
		}
	}
	return out, nil
}

// pvpOutcome is what a blow did.
type pvpOutcome struct {
	dropped  bool // superseded or rejected damage must not produce a hit
	total    int
	hp       int
	maxHP    int
	died     bool
	critical bool
	blocked  bool
	knock    PlayerKnock
	hold     time.Duration
	expLost  int64 // a character victim's death penalty
}

// pvpApply lands hits on t, tells the zone and settles a death.
func pvpApply(ctx context.Context, d combatDeps, attacker world.Entity, t pvpTarget, hits []pvpHit) pvpOutcome {
	return pvpApplyBy(ctx, d, attacker, uint32(attacker.CharacterID), t, hits)
}

// pvpApplyBy is pvpApply with the striker named in OpPlayerStruck: the
// attacker's own uid, or (round 899, cospvp.go) the uid of its COS whose blow
// it is -- the battle, the PK books and the death count against the owner,
// as s:0x4e6590 takes a COS killer's owner.
func pvpApplyBy(ctx context.Context, d combatDeps, attacker world.Entity, striker uint32, t pvpTarget, hits []pvpHit) pvpOutcome {
	// Round 897 (pk.go): the relation maps and the assaulter state; a COS's
	// blow counts against its owner.
	// Round 1040: an arena blow is no murder.
	if eventMatchOf(t.owner.CharacterID) == nil && !fortressDeath(d.hub, t.owner.CharacterID) {
		pkBlow(ctx, d.hub, attacker, t.owner)
	}
	drained := t.cos == nil && len(hits) > 0 && defendPlayer(ctx, d, attacker, striker, t, hits)
	out := settlePvP(ctx, d, attacker, striker, t, hits)
	if out.dropped {
		return out
	}
	if t.cos == nil && out.hp > 0 && len(hits) > 0 {
		magic := false
		for _, h := range hits {
			// Use the component before guard redirection. A nominally
			// magical pure-damage skill has no magical component.
			if !h.blocked && (h.magicPart > 0 || (!h.componentsKnown && (h.magical || h.imbued))) {
				magic = true
				break
			}
		}
		statusFX.hitCharacter(d.hub, t.char, magic)
	}
	if drained && !out.died {
		pushStats(ctx, strikeDeps{hub: d.hub, chars: d.chars, mp: d.mp, eq: d.eq, items: d.items}, RegenDeps{Skills: d.skills}, t.char)
	}
	if striker == uint32(attacker.CharacterID) {
		recoverLinks(ctx, d, attacker.CharacterID, out.total)
	}
	return out
}

// Secondary damage goes directly to settlement. It cannot recursively
// reflect, split, or trigger another defender's status response.
func settlePvP(ctx context.Context, d combatDeps, attacker world.Entity, striker uint32, t pvpTarget, hits []pvpHit) pvpOutcome {
	var out pvpOutcome
	out.blocked = true
	for _, h := range hits {
		out.total += h.damage
		out.critical = out.critical || h.critical
		out.blocked = out.blocked && h.blocked
	}
	now := time.Now()
	// Both sides enter the battle state (round 800, jobsuit.go).
	markBattle(d.hub, attacker.CharacterID, now)
	markBattle(d.hub, t.owner.CharacterID, now)
	if t.cos != nil {
		var ok bool
		out.hp, out.maxHP, out.died, ok = cosTakeDamageBy(t.cos, out.total, attacker.CharacterID)
		if !ok {
			return pvpOutcome{dropped: true}
		}
		if out.died {
			// A transport killed by an opposed player is a job kill of its
			// owner for the job exp (INFERRED: the kill credit's victim is
			// the COS's owner, s:0x4e1f60; the character bonus needs a PC
			// victim).
			jobKillCredit(ctx, d, attacker, t.owner, false)
			// Round 844 (lane V): a hostile member's COS is a war kill at
			// its own level (s:0x5c721x; "or [%s]'s belonging").
			if guildsHostile(ctx, attacker.CharacterID, t.owner.CharacterID) {
				cosWorld.mu.Lock()
				lvl := t.cos.rec.Level
				if lvl <= 0 {
					lvl = t.cos.row.Level
				}
				cosWorld.mu.Unlock()
				guildWarKill(ctx, attacker, t.owner, lvl, true)
			}
		}
	} else {
		var cape, job, war, pk, flagged bool
		match := eventMatchOf(t.char)
		// Round 1058: a death in a fortress's war is that before all else.
		fort := match == nil && fortressDeath(d.hub, t.char)
		hp, dropped, err := applyBlow(ctx, d.chars, d.hub, t.char, out.total, func(c *character.Character) error {
			sd := strikeDeps{chars: d.chars, eq: d.eq, items: d.items, mp: d.mp, hub: d.hub, potions: d.potions}
			// ResolveDeathCause's order (s:0x4e6590): cape enemies (2,
			// s:0x4eb320(1), no party test; round 897), a job death (1), a
			// war death (5, round 844), else a PK death (3).
			// Round 1040: a death in the arena costs nothing, as a cape's.
			cape = match != nil || !fort && pvp.CapeEnemies(capeOf(attacker.CharacterID), capeOf(t.char))
			killerSuit := jobStateNow(ctx, attacker.CharacterID) != jobs.StateNone
			job = !cape && !fort && jobs.JobDeathByPlayer(killerSuit, jobStateNow(ctx, attacker.CharacterID), jobStateNow(ctx, t.char))
			war = !cape && !job && !fort && guildsHostile(ctx, attacker.CharacterID, t.char)
			pk = !cape && !job && !war && !fort
			// A murderer victim (OnDeath's flag, read before the death's
			// tail lowers the penalty).
			flagged = pk && pkCountersOf(t.char).Penalty >= 1
			cause := deathCause{job: job, killerLevel: attacker.Level, byPlayer: true, war: war, cape: cape, fortress: fort}
			standOnHit(d.hub, t.char, out.total)
			res, err := finishKill(ctx, sd, c, cause, monsterStrikeOutcome{damage: out.total})
			out.died, out.hp, out.expLost = res.died, res.hp, res.deathExpLost
			return err
		})
		if err != nil || dropped {
			return pvpOutcome{dropped: true}
		}
		if out.total > 0 {
			metrics.Damage("player", "pvp", out.total)
		}
		if c, err := d.chars.GetByID(ctx, t.char); err == nil && c != nil {
			out.maxHP = c.MaxHP()
		}
		if hp > 0 && len(hits) != 0 {
			h := hits[len(hits)-1]
			if h.kind != 0 && !h.blocked && playerKnockable(t.char, time.Now()) {
				if e, ok := d.hub.EntityByCharacterID(t.char); ok && e.Session != nil && e.Zone == attacker.Zone && e.Life != world.LifeDead {
					out.knock, _ = landPlayerKnock(d.hub, e, attacker.Pos, h.kind, h.dist, h.hold, time.Now())
					out.hold = h.hold
				}
			}
		}
		// A pet's blow is not its owner's here (READ s:0x52d460).
		own := striker == uint32(attacker.CharacterID) && attacker.CharacterID != t.char
		if own {
			questBlow(t.char, attacker.CharacterID, out.total)
		}
		if out.died && own {
			questKill(ctx, d, attacker.CharacterID, t.char, siege.QuestPlayer)
		}
		if !out.died {
			out.hp = hp
			standOnHit(d.hub, t.char, out.total)
		} else {
			if job {
				jobKillCredit(ctx, d, attacker, t.owner, true)
				questOnPlayerKill(ctx, attacker, t.owner, jobStateNow(ctx, t.char))
			}
			if war {
				guildWarKill(ctx, attacker, t.owner, t.owner.Level, false)
			}
			if fort {
				fortressKill(ctx, d, attacker, t.owner)
			}
			if pk {
				pkKillCredit(ctx, d, attacker, t.owner, flagged)
			}
			// Round 921: the kill in the event feed, by the cause
			// settled above (events921.go).
			kind := PvPKillMurder
			switch {
			case cape:
				kind = PvPKillFreePvP
			case job:
				kind = PvPKillJob
			case war, fort:
				kind = PvPKillWar
			}
			victim := t.owner
			if v, ok := entityOf(d.hub, t.char); ok {
				victim = v
			}
			if match != nil {
				match.playerDied(t.char, attacker.CharacterID)
			} else {
				publishPvPKill(attacker, victim, kind, flagged)
			}

		}
	}
	var flags byte
	if len(hits) > 0 && hits[0].skillContact {
		// The following skill action carries each individual hit. Keep
		// this packet's total for older clients and the authoritative HP.
		flags |= 64
	}
	if len(hits) > 0 && hits[0].independent {
		flags |= 16
		if hits[0].hawk {
			flags |= 32
		}
	}
	if out.knock.Kind != 0 {
		flags |= 8
	}
	if out.critical {
		flags |= 1
	}
	if out.blocked {
		flags |= 2
	}
	if out.died {
		flags |= 4
	}
	kind := byte(0)
	if t.cos != nil {
		kind = 2
	}
	msg := binary.LittleEndian.AppendUint32(nil, striker)
	msg = append(msg, kind)
	msg = binary.LittleEndian.AppendUint32(msg, t.uid)
	msg = binary.LittleEndian.AppendUint32(msg, uint32(int32(out.total)))
	msg = append(msg, flags)
	msg = binary.LittleEndian.AppendUint32(msg, uint32(int32(out.hp)))
	msg = binary.LittleEndian.AppendUint32(msg, uint32(int32(out.maxHP)))
	// OURS: PvP damage is delivered immediately. Include the server hold
	// (action duration plus the recovery) so all viewers get up together.
	withKnock := func(data []byte) []byte {
		if out.knock.Kind == 0 {
			return data
		}
		return binary.LittleEndian.AppendUint32(out.knock.appendTo(data), uint32(out.hold.Milliseconds()))
	}
	pkt := &proto.Packet{Opcode: OpPlayerStruck, Data: withKnock(msg)}
	var release pvpRelease
	if len(hits) > 0 && hits[0].swing != nil {
		release.cast = hits[0].swing
		if release.cast.started == nil {
			release.start = release.cast.frame(CastPhaseStart)
		}
		act := release.cast.msg
		act.Phase = CastPhaseAct
		act.Action = pvpResult(t, out, 0, hits).Action
		release.act = gateway.MustFrame(&proto.Packet{Opcode: OpSkillCast, Data: act.Encode()})
		paired := append([]byte(nil), msg...)
		paired[13] |= 64
		release.summary = gateway.MustFrame(&proto.Packet{Opcode: OpPlayerStruck, Data: withKnock(paired)})
		own := binary.LittleEndian.AppendUint64(paired, uint64(out.expLost))
		release.victim = gateway.MustFrame(&proto.Packet{Opcode: OpPlayerStruck, Data: withKnock(own)})
	}
	for _, e := range d.hub.EntitiesInZone(attacker.Zone) {
		if e.Session == nil || !buffBooks.CanSee(e.CharacterID, t.owner.CharacterID) {
			continue
		}
		// A hit can outlive the attacker's visibility. Only the victim
		// still needs that result, with the source removed.
		visible := buffBooks.CanSee(e.CharacterID, attacker.CharacterID)
		if !visible && e.CharacterID != t.owner.CharacterID {
			continue
		}
		if visible && release.send(e) {
			continue
		}
		if t.cos == nil && e.CharacterID == t.char {
			own := binary.LittleEndian.AppendUint64(append([]byte(nil), msg...), uint64(out.expLost))
			if !visible {
				clear(own[:4])
				own[13] &^= 64
			}
			e.Session.Send(&proto.Packet{Opcode: OpPlayerStruck, Data: withKnock(own)})
			continue
		}
		if !visible {
			own := append([]byte(nil), pkt.Data...)
			clear(own[:4])
			own[13] &^= 64
			e.Session.Send(&proto.Packet{Opcode: OpPlayerStruck, Data: own})
			continue
		}
		e.Session.Send(pkt)
	}
	// Flag off, a kill respawned the victim: to the return point, after the
	// push (returnAfterKill, as a monster's kill does).
	if out.died && t.cos == nil {
		returnAfterKill(ctx, d.chars, d.eq, d.hub, t.char)
	}
	return out
}

// pvpResult is the attacker's OpAttackResult for a blow on t.
func pvpResult(t pvpTarget, o pvpOutcome, playerHP int, hits []pvpHit) *AttackResult {
	kind := ActionTargetCharacter
	ttype := TargetCharacter
	if t.cos != nil {
		ttype = PvPTargetCOS
	}
	action := &ActionBlock{Target: t.uid, TargetKind: kind, HitCount: uint8(len(hits))}
	appendPlayerHits(action, t, o, hits)
	return &AttackResult{MonsterID: int64(t.uid), MonsterDamage: int32(o.total), MonsterRemainingHP: int32(o.hp),
		MonsterDied: o.died, PlayerCritical: o.critical, PlayerHP: int32(playerHP), Action: action,
		TargetType: ttype, HasTargetType: true}
}

func appendPlayerHits(action *ActionBlock, t pvpTarget, o pvpOutcome, hits []pvpHit) {
	kind := ActionTargetCharacter
	// A knock or lethal hit may have stopped the roll before the row's
	// advertised hit count. The final hit owns the death transition.
	if t.cos == nil && len(hits) != 0 {
		target := ActionTarget{UID: t.uid, Kind: kind}
		for i, h := range hits {
			one := ActionHit{Kind: HitKindDamage, Flags: HitFlagNormal, Damage: uint32(h.damage)}
			if h.blocked {
				one.Kind = HitKindBlocked
			} else if h.critical {
				one.Flags = HitFlagCritical
			}
			if i == len(hits)-1 && o.died {
				one.Kind |= HitDied
			}
			target.Hits = append(target.Hits, one)
		}
		action.Targets = append(action.Targets, target)
		action.HitCount = max(action.HitCount, uint8(len(hits)))
	}
}

// handlePvPAttack is OpAttack at a character or a COS.
func handlePvPAttack(ctx context.Context, sess *gateway.Session, d combatDeps, characterID int64, kind byte, id int64) error {
	refuse := func(text string) error {
		return sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: text, MonsterID: id,
			TargetType: kind, HasTargetType: true}).Encode()})
	}
	attacker, ok := d.hub.EntityBySession(sess.ID())
	if !ok {
		return refuse(notInWorldRefusal)
	}
	t, ok := resolvePvPTarget(d.hub, attacker, kind, id)
	if !ok {
		return refuse("target not found")
	}
	if t.downRefuses(nil) {
		pvpKeepUp.cancel(characterID)
		return refuse(invalidTargetRefusal)
	}
	if code := pvpRefusal(ctx, d, attacker, t); code != 0 {
		pvpKeepUp.cancel(characterID)
		return refuse(pvpRefusalText(code))
	}
	// The ammunition (round 838, ammo.go): Tick_Attack's phase 0 gate.
	base, refusal := baseAttackOf(ctx, characterID, d.eq, d.items)
	if refusal != "" {
		pvpKeepUp.cancel(characterID)
		return refuse(refusal)
	}
	if base != nil {
		if r := ammoRefusal(ctx, d.chars, d.eq, d.items, characterID, base); r != "" {
			pvpKeepUp.cancel(characterID)
			return refuse(r)
		}
	}
	if !pvpInReach(ctx, d, attacker, t, 0) {
		return refuse(refusedTooFar)
	}
	if pvpKeepUp.keepOn(characterID, id) {
		return nil
	}
	wait, reserved := startSwing(ctx, characterID, base, d.skills, attacker.Arrival, t.owner.Arrival)
	if wait > 0 {
		pvpKeepUp.armSwing(sess, d, characterID, kind, id, wait, reserved)
		return nil
	}
	pvpKeepUp.cancel(characterID)
	again, err := pvpSwing(ctx, sess, d, characterID, attacker, t, base, nil)
	if again {
		pvpKeepUp.armSwing(sess, d, characterID, kind, id, reserved.pvpRepeatDelay(), nil)
	}
	return err
}

// pvpSwing is one plain swing at t, returning whether to continue.
func pvpSwing(ctx context.Context, sess *gateway.Session, d combatDeps, characterID int64, attacker world.Entity, t pvpTarget, row *refdata.Skill, run *autoRun) (bool, error) {
	cc := newCastContext(ctx, d, characterID, attacker, row, plainSwingTerms(ctx, d.skills, characterID, row))
	roll, err := cc.rollArea(playerAreaTarget(t, cc.now), true)
	if err != nil {
		return false, sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: "damage calculation failed"}).Encode()})
	}
	// The ammunition (round 838, ammo.go): spent before the blow lands; none
	// left, no blow and the repeats end.
	if run.stopped() {
		return false, nil
	}
	if r := spendAmmo(ctx, sess, d.chars, d.eq, d.inv, d.items, characterID, row); r != "" {
		return false, sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: r, MonsterID: int64(t.uid),
			TargetType: t.kind, HasTargetType: true}).Encode()})
	}
	breakHideOnAttack(d.hub, characterID)
	var instant *swingCast
	if t.cos == nil && row != nil && row.ID > 0 && len(roll.players[0].hits) > 0 {
		if run != nil && run.cast != nil {
			roll.players[0].hits[0].swing = run.cast
		} else if row.PreparingTimeMs+row.CastingTimeMs == 0 {
			instant = newPvPSwing(d.hub, characterID, t.char, row.ID)
			roll.players[0].hits[0].swing = instant
		}
	}
	o := cc.landOpponent(roll.players[0], false, false)
	if o.dropped {
		return false, sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: invalidTargetRefusal, MonsterID: int64(t.uid), TargetType: t.kind, HasTargetType: true}).Encode()})
	}
	queueHawk(d, attacker, t.hawkTarget(), true, !o.died)
	wearWeapon(ctx, d.eq, characterID, cc.terms.hits)
	hp := 0
	if c, err := d.chars.GetByID(ctx, characterID); err == nil && c != nil {
		hp = c.HP
	}
	res := pvpResult(t, o, hp, roll.players[0].hits)
	updates, err := cc.finishPlayerArea(sess, roll, res, true)
	if err != nil {
		return false, err
	}
	reply := &proto.Packet{Opcode: OpAttackResult, Data: res.Encode()}
	if instant != nil && wantsPvPSwing(sess) {
		err = sess.SendFrames(instant.frame(CastPhaseStart), gateway.MustFrame(reply))
	} else {
		err = sess.Send(reply)
	}
	if err != nil {
		return false, err
	}
	if run != nil && run.cast != nil {
		// The actor releases from AttackResult. End any observer holds
		// that did not receive the strike (e.g. the target went hidden).
		delete(run.cast.started, sess.ID())
		run.cancelSwing()
	}
	return !o.died, updates.send()
}

// Use the same generation-checked loop as monster attacks. A finishing
// callback cannot restart a cancelled run or cancel its replacement.
var pvpKeepUp = &pvpKeep{newAutoAttack()}

type pvpKeep struct{ *autoAttack }

func (k *pvpKeep) cancel(characterID int64) { k.Cancel(characterID) }

func (k *pvpKeep) arm(sess *gateway.Session, d combatDeps, characterID int64, kind byte, id int64, wait time.Duration) {
	if wait <= 0 {
		wait = swingDelay(context.Background(), characterID, d)
	}
	k.armSwing(sess, d, characterID, kind, id, wait, nil)
}

func (k *pvpKeep) armSwing(sess *gateway.Session, d combatDeps, characterID int64, kind byte, id int64, wait time.Duration, pending *swingReservation) {
	started, ok := d.hub.EntityBySession(sess.ID())
	if !ok || started.CharacterID != characterID {
		return
	}
	original, ok := resolvePvPTarget(d.hub, started, kind, id)
	if !ok {
		return
	}
	// Only the initial manual swing can start a deliberate murder.
	direct := pending != nil && playerAttackCode(context.Background(), d, started, original, false) != 0
	wait, cast := beginPvPSwing(d, started, original, wait, pending)
	k.armRun(characterID, id, wait, cast, func(run *autoRun) (time.Duration, bool) {
		ctx := context.Background()
		attacker, ok := chainCaster(d, started)
		if !ok || scrollHolds(sess) || attackerUntouchable(d.hub, characterID) {
			return 0, false
		}
		t, ok := resolvePvPTarget(d.hub, attacker, kind, id)
		if !ok || !original.sameObject(t) || !canFocus(characterID, t.cos == nil, t.char, time.Now()) || t.downRefuses(nil) {
			return 0, false
		}
		if pvpRefusal(ctx, d, attacker, t) != 0 || (!direct && playerAttackCode(ctx, d, attacker, t, false) != 0) {
			return 0, false
		}
		base, refusal := baseAttackOf(ctx, characterID, d.eq, d.items)
		if run.stopped() {
			return 0, false
		}
		if refusal != "" {
			_ = sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: refusal, MonsterID: id, TargetType: kind, HasTargetType: true}).Encode()})
			return 0, false
		}
		if (pending == nil && !pvpInReach(ctx, d, attacker, t, 0)) || (pending != nil && !pending.valid(base, attacker, t.owner.Arrival, pvpTargetPos(t, time.Now()))) {
			return 0, false
		}
		if base != nil {
			if r := ammoRefusal(ctx, d.chars, d.eq, d.items, characterID, base); r != "" {
				_ = sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: r, MonsterID: id, TargetType: kind, HasTargetType: true}).Encode()})
				return 0, false
			}
		}
		if pending == nil {
			var wait time.Duration
			wait, pending = startSwing(ctx, characterID, base, d.skills, attacker.Arrival, t.owner.Arrival)
			if wait > 0 {
				wait, run.cast = beginPvPSwing(d, attacker, t, wait, pending)
				return wait, true
			}
		}
		direct = false
		again, _ := pvpSwing(ctx, sess, d, characterID, attacker, t, base, run)
		next := pending.pvpRepeatDelay()
		again = again && (pending == nil || base.ReuseDelayMs > 0)
		pending = nil
		return next, again
	})
}

// Preserve the one-second fallback for an untimed PvP attack. A real
// deadline can already have passed. The run's minimum tick handles that.
func (s *swingReservation) pvpRepeatDelay() time.Duration {
	if s == nil {
		return time.Second
	}
	return time.Until(s.next)
}

// swingDelay is the base attack's re-use delay (1 s without a row).
func swingDelay(ctx context.Context, characterID int64, d combatDeps) time.Duration {
	if ref, _ := baseAttackOf(ctx, characterID, d.eq, d.items); ref != nil && ref.ReuseDelayMs > 0 {
		return skillReuse(ref)
	}
	return time.Second
}

// --- Deaths and kills ----------------------------------------------------------

// deathCause is what finishKill applies to a victim (ResolveDeathCause
// s:0x4e6590): a job death (cause 1) costs the job's own penalty and never
// the normal one.
type deathCause struct {
	job         bool
	killerLevel int
	byPlayer    bool
	// thief is a thief NPC's kill outside a job (round 874): the monster
	// branch's product is halved (leveldata.DeathPenaltyThiefFactor).
	thief bool
	// war is cause 5 (round 844, lane V; s:0x4e6590): killed by a member of
	// a guild at war with the victim's.
	war bool
	// cape is cause 2 (round 897): killed by a cape enemy, which costs
	// nothing (the dispatcher s:0x4e6ec0 runs no penalty for it).
	cape bool
	// fortress is cause 6 (round 1058, s:0x4e6d60): a death on a fortress's
	// ground during its war.
	fortress bool
}

// jobDeathPenalty is the cause-1 handler (s:0x4e6820): the job exp falls by
// 3 x Unit(victim level) (0x30E6), the character exp by 6 x the exp unit at
// min(victim, killer) level -- through GainExpAndLevel (slot 0x170) with the
// negative amount, so since round 874 it can take a level away as the
// ordinary penalty does (loseExp; until then OURS: never below the level's
// 0) -- and the normal death penalty is not taken. It returns the character
// exp lost. The caller holds the leveling lock.
func jobDeathPenalty(ctx context.Context, chars character.Store, hub *world.Hub, mp *mana.Tracker, victim *character.Character, killerLevel int) int64 {
	if levelTable == nil {
		return 0
	}
	gainJobExp(ctx, victim.ID, -jobs.DeathLoss(levelTable.GoldMin(victim.Level)))
	lvl := victim.Level
	if killerLevel > 0 && killerLevel < lvl {
		lvl = killerLevel
	}
	unit, ok := levelTable.ExpUnit(lvl)
	if !ok {
		return 0
	}
	loss := jobs.JobDeathExpLoss(unit, 0)
	if loss <= 0 {
		return 0
	}
	if _, err := loseExp(ctx, chars, hub, mp, victim, loss); err != nil {
		return 0
	}
	return loss
}

// jobKillCredit is the kill credit's cause-1 branch (s:0x4e1f60): the killer
// (or its party, s:0x5bd7f0) gains KillExp, and a player victim also pays
// the killer 3 x the exp unit at min(killer, victim) level.
func jobKillCredit(ctx context.Context, d combatDeps, killer, victim world.Entity, pcVictim bool) {
	if levelTable == nil {
		return
	}
	awardJobKillExp(ctx, d, killer, victim.Level, victim.Pos, victim.Zone)
	if pcVictim {
		lvl := victim.Level
		if killer.Level < lvl {
			lvl = killer.Level
		}
		if unit, ok := levelTable.ExpUnit(lvl); ok {
			giveCharacterExp(ctx, d, killer, jobs.JobKillCharExp(unit))
		}
	}
}

// awardJobKillExp pays a job kill's exp: solo, KillExp to the killer; in a
// party, each eligible member (alive, in the victim's zone, within 1000.0 of
// it; a hunter killer's members hunters only) its share (s:0x5bd7f0).
func awardJobKillExp(ctx context.Context, d combatDeps, killer world.Entity, victimLevel int, at world.Position, zone string) {
	vGold := levelTable.GoldMin(victimLevel)
	one := func(e world.Entity) int64 {
		return jobs.KillExp(vGold, levelTable.GoldMin(e.Level), jobStateNow(ctx, e.CharacterID) == jobs.StateTrader)
	}
	var members []world.Entity
	if d.parties != nil {
		if p, ok := d.parties.Get(killer.CharacterID); ok && p != nil {
			hunter := jobStateNow(ctx, killer.CharacterID) == jobs.StateHunter
			for _, m := range p.Members {
				e, ok := d.hub.EntityByCharacterID(m.CharacterID)
				if !ok || e.Life == world.LifeDead || e.Zone != zone || dist2(e.Pos, at) > 1000 {
					continue
				}
				if hunter && jobStateNow(ctx, e.CharacterID) != jobs.StateHunter {
					continue
				}
				members = append(members, e)
			}
		}
	}
	if len(members) <= 1 {
		gainJobExp(ctx, killer.CharacterID, one(killer))
		return
	}
	sum := 0
	for _, m := range members {
		sum += m.Level
	}
	for _, m := range members {
		if share := jobs.PartyJobShare(one(m), m.Level, sum, len(members)); share > 0 {
			gainJobExp(ctx, m.CharacterID, share)
		}
	}
}

// giveCharacterExp pays exp to e with its level-ups (the quest payout's
// path, quest.go payExp).
func giveCharacterExp(ctx context.Context, d combatDeps, e world.Entity, exp int64) {
	if exp <= 0 || !levelTable.Loaded() {
		return
	}
	unlock := character.LockLeveling(e.CharacterID)
	char, err := d.chars.GetByID(ctx, e.CharacterID)
	if err != nil || char == nil {
		unlock()
		return
	}
	newLevel, newExp, gained := advanceExp(char.Level, char.Exp, exp)
	// Round 874: a level's points, Str and Int are paid above the max level
	// only (GObjPC_SetLevel s:0x4e4d90), so a level a death took pays nothing
	// when it comes back.
	paid := character.LevelsRewarded(char.Level, newLevel, char.HighestLevel())
	newStatPoints := char.StatPoints + paid*leveldata.StatPointsPerLevel
	newStr := char.Str + paid*character.StatGrowthPerLevel
	newInt := char.Int + paid*character.StatGrowthPerLevel
	if err := d.chars.SetLeveling(ctx, e.CharacterID, newLevel, newExp, newStatPoints, newStr, newInt); err != nil {
		unlock()
		return
	}
	var lu *LevelUp
	if gained > 0 {
		d.hub.SetLevel(e.CharacterID, newLevel)
		_ = d.chars.ResetHP(ctx, e.CharacterID)
		bonus := character.BonusOf(e.CharacterID)
		if d.mp != nil {
			d.mp.Refill(e.CharacterID, character.MaxMPWith(newInt, newLevel, bonus))
		}
		lu = &LevelUp{NewLevel: int32(newLevel), StatPoints: int32(newStatPoints), From: int32(char.Level)}
	}
	unlock()
	if e.Session == nil {
		return
	}
	g := charmsg.ExpGain{Exp: exp}
	if lu != nil {
		announceLevelUp(d.hub, e.CharacterID, lu, d.chars)
		e.Session.Send(&proto.Packet{Opcode: OpLevelUp, Data: lu.Encode()})
		g.LevelUp = true
		g.StatPoints = uint16(lu.StatPoints)
	}
	sendExpGainTo(e.Session, g)
}

// jobMobKind is a monster's job kind by its code name (MEASURED: the 1,400
// TypeID 1/2/1/2 rows are MOB_THIEF_NPC_* and MOB_EU_THIEF_NPC_*, the 1/2/1/3
// rows MOB_HUNTER_NPC_* and MOB_EU_HUNTER_NPC_*); 0 for any other.
func jobMobKind(code string) int {
	switch {
	case strings.HasPrefix(code, "MOB_THIEF_NPC"), strings.HasPrefix(code, "MOB_EU_THIEF_NPC"):
		return jobs.MobNPCThief
	case strings.HasPrefix(code, "MOB_HUNTER_NPC"), strings.HasPrefix(code, "MOB_EU_HUNTER_NPC"):
		return jobs.MobNPCHunter
	}
	return 0
}

// jobMobKillCredit is the kill credit's job-mob branch (s:0x4e1f60): an NPC
// thief killed by a trader or hunter, an NPC hunter killed by a thief, pays
// job exp (solo or the party's split).
func jobMobKillCredit(ctx context.Context, d combatDeps, killerID int64, m combat.Monster) {
	kind := jobMobKind(m.CodeName)
	if kind == 0 || levelTable == nil {
		return
	}
	killer, ok := d.hub.EntityByCharacterID(killerID)
	if !ok {
		return
	}
	job := jobStateNow(ctx, killerID)
	if (kind == jobs.MobNPCThief && (job == jobs.StateTrader || job == jobs.StateHunter)) ||
		(kind == jobs.MobNPCHunter && job == jobs.StateThief) {
		awardJobKillExp(ctx, d, killer, m.Level, world.Position{X: m.X, Y: m.Y, Z: m.Z}, m.Zone)
	}
}

// performSkillAttackPvP is a damaging cast's blow on a player or a COS: the
// caster answered with the action block, the zone told (OpSkillCast and
// OpPlayerStruck), a death settled.
func performSkillAttackPvP(ctx context.Context, d combatDeps, sess *gateway.Session, characterID int64, row *refdata.Skill,
	req *UseSkillRequest, terms skillBlowTerms, t pvpTarget, gen uint64, skillRef SkillRefStore, posted time.Time) error {
	attacker, ok := d.hub.EntityBySession(sess.ID())
	if !ok {
		return refuseAttackCast(d.hub, sess, req, notInWorldRefusal)
	}
	res, updates, refusal := pvpSkillBlow(ctx, d, sess, attacker, t, row, terms, false)
	if refusal != "" {
		return refuseAttackCast(d.hub, sess, req, refusal)
	}
	if err := sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: echoed(req, res).Encode()}); err != nil {
		return err
	}
	announceCastWith(d.hub, characterID, req, row, res.Action)
	if err := updates.send(); err != nil {
		return err
	}
	if !res.MonsterDied {
		if links := chainLinks(ctx, row, skillRef); len(links) > 0 {
			playPvPChain(sess, d, attacker, t, row, links, gen, posted)
		} else {
			handOffAttack(sess, d, characterID, req.TargetMonsterID, row, &t, gen, posted)
		}
	}
	return nil
}

// Use the head's full damage and settlement path for each follow-up.
// Only the head answers a request. The link's PlayerStruck is independent
// so the caster displays it without waiting for a second AttackResult.
func pvpSkillBlow(ctx context.Context, d combatDeps, sess *gateway.Session, attacker world.Entity, t pvpTarget, row *refdata.Skill, terms skillBlowTerms, link bool) (*AttackResult, areaUpdates, string) {
	characterID := attacker.CharacterID
	cc := newCastContext(ctx, d, characterID, attacker, row, terms)
	roll, err := cc.rollArea(playerAreaTarget(t, cc.now), false)
	if err != nil {
		return nil, nil, "damage calculation failed"
	}
	if r := spendAmmo(ctx, sess, d.chars, d.eq, d.inv, d.items, characterID, row); r != "" {
		return nil, nil, r
	}
	hits := roll.players[0].hits
	o := cc.landOpponent(roll.players[0], link, true)
	if o.dropped {
		return nil, nil, invalidTargetRefusal
	}
	queueHawk(d, attacker, t.hawkTarget(), true, !o.died)
	wearWeapon(ctx, d.eq, characterID, len(hits))
	if terms.pureDamage > 0 {
		restoreFromDamage(ctx, d, attacker, row, o.total)
	}
	hp := 0
	if !link {
		if c, err := d.chars.GetByID(ctx, characterID); err == nil && c != nil {
			hp = c.HP
		}
	}
	res := pvpResult(t, o, hp, hits)
	updates, err := cc.finishPlayerArea(sess, roll, res, false)
	if err != nil {
		return nil, nil, "settling area attack failed"
	}
	return res, updates, ""
}

// Player and pet chains stay on the original target. Re-resolve both
// characters for each post. A removed cape cannot authorize a new murder,
// nor may a teleport or a re-login turn a pending hit into a new attack.
func playPvPChain(sess *gateway.Session, d combatDeps, started world.Entity, target pvpTarget, head *refdata.Skill, links []*refdata.Skill, gen uint64, posted time.Time) {
	id := started.CharacterID
	scheduleChain(sess, id, gen, posted, head, links, func(link *refdata.Skill) linkResult {
		ctx := context.Background()
		caster, ok := chainCaster(d, started)
		if !ok {
			return linkStopped
		}
		t, ok := pvpLinkTarget(ctx, d, caster, target, link)
		if !ok || !chainCurrent(id, gen) || !payChainLink(ctx, d, id, link) {
			return linkStopped
		}
		terms := chainTerms(ctx, d, id, link)
		if !chainCurrent(id, gen) {
			return linkStopped
		}
		res, updates, refusal := pvpSkillBlow(ctx, d, sess, caster, t, link, terms, true)
		if refusal != "" {
			return linkStopped
		}
		msg := SkillCast{CasterID: id, CasterKind: OwnerCharacter, SkillID: link.ID, CastID: nextCastID(), Phase: CastPhaseStart, TargetType: TargetCharacter, TargetID: int64(t.uid)}
		view := zoneOf(d.hub, id)
		if t.cos != nil {
			// SkillCast uses entity for a pet. Filter by its owner even
			// if the blow has already removed the pet from the registry.
			msg.TargetType = TargetEntity
			visible := make([]world.Entity, 0, len(view))
			for _, v := range view {
				if buffBooks.CanSee(v.CharacterID, t.owner.CharacterID) {
					visible = append(visible, v)
				}
			}
			view = visible
		}
		sendCast(view, msg)
		msg.Phase, msg.Action = CastPhaseAct, res.Action
		sendCast(view, msg)
		if updates.send() != nil || res.MonsterDied {
			return linkStopped
		}
		return linkPosted
	}, func(wait time.Duration) {
		pvpKeepUp.arm(sess, d, id, target.kind, int64(target.uid), wait)
	})
}

func pvpLinkTarget(ctx context.Context, d combatDeps, caster world.Entity, original pvpTarget, link *refdata.Skill) (pvpTarget, bool) {
	if link == nil || d.hub == nil {
		return pvpTarget{}, false
	}
	t, ok := resolvePvPTarget(d.hub, caster, original.kind, int64(original.uid))
	if !ok || !original.sameObject(t) || t.downRefuses(link) || !canFocus(caster.CharacterID, t.cos == nil, t.char, time.Now()) {
		return pvpTarget{}, false
	}
	if _, _, allowed := delayedOpponents(ctx, d, caster.CharacterID, t.owner.CharacterID); !allowed {
		return pvpTarget{}, false
	}
	if requiresKnockdown(link) {
		now := time.Now()
		pos := pvpTargetPos(t, now)
		return t, t.cos == nil && playerKnockedDown(t.char, now) && downAttackInReach(caster.Pos, pos.X, pos.Z, combat.PlayerBCRadius)
	}
	reach := passiveRange(caster.CharacterID, link, func() int { return equippedWeaponRange(ctx, caster.CharacterID, d.eq, d.items) })
	return t, pvpInReach(ctx, d, caster, t, reach)
}

// jobMobMayTarget is jobs.MobMayTarget for a monster's code name and a
// character's job state now (true for any monster that is not a job's).
func jobMobMayTarget(code string, characterID int64) bool {
	kind := jobMobKind(code)
	if kind == 0 {
		return true
	}
	// A COS is judged by its owner (s:0x4d2880 / 0x4d28b0; round 804).
	if isCOSUID(characterID) {
		o := cosWorld.get(uint32(characterID))
		if o == nil {
			return false
		}
		cosWorld.mu.Lock()
		characterID = o.owner
		cosWorld.mu.Unlock()
	}
	return jobs.MobMayTarget(kind, jobStateNow(context.Background(), characterID))
}
