package session

// Chain skills, link by link (round 785). READ (the server's own
// CGCharAutoCommandActor skill tick, 0x4ae590; docs/protocol/skill_attack.md
// "Chains"): the client sends only the head; the server walks
// Basic_ChainCode itself and posts every link as its own action, which runs
// its own gate (mask 0x91: its cooldown, its costs), its own context builder
// -- its own 'att', 'mc', 'efr' and states -- and its own 0xB070 with a new
// cast id. The timing: a 500 ms budget B starts with the action; a link
// that is not the last waits its ActionDuration less what B still holds (B
// is spent first, what it absorbed is carried), and the next link is posted
// after max(CastingTime, that wait); the last link waits CastingTime +
// ActionDuration, plus the carry when it hands off, and its AutoAttackType
// alone decides the hand-off.
//
// The wire (OURS, the main agent's decision of round 785): every link after
// the head reaches the caster and its watchers as an OpSkillCast, the start
// and then the act, casterId the caster and skillId the link's, the act
// carrying the action block (actionblock.go). A client draws an OpSkillCast
// naming itself only when the skill is not the one it sent.

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// chainBudgetMs is the action's starting budget (0x4ac920 seeds +0x28 =
// 500, READ).
const chainBudgetMs = 500

// chainMaxLinks bounds a walk (OURS: no retail chain is longer than a few).
const chainMaxLinks = 16

// chainLinks is head's links in order (its ChainCode, theirs, ...), resolved
// through the skill store; a link the table does not hold ends the walk.
func chainLinks(ctx context.Context, head *refdata.Skill, ref SkillRefStore) []*refdata.Skill {
	if head == nil || ref == nil || head.BasicChainCode == 0 {
		return nil
	}
	var out []*refdata.Skill
	seen := map[int64]bool{head.ID: true}
	for code := head.BasicChainCode; code != 0 && len(out) < chainMaxLinks; {
		if seen[code] {
			break
		}
		seen[code] = true
		row, err := ref.GetSkill(ctx, code)
		if err != nil || row == nil || row.ID != code {
			break
		}
		out = append(out, row)
		code = row.BasicChainCode
	}
	return out
}

// chainTiming is when each link posts, in ms after the head's post, and when
// the last link's hand-off fires (READ, 0x4aec2d..0x4aed02).
func chainTiming(rows []*refdata.Skill) (posts []int, handOff int) {
	budget, carry, t := chainBudgetMs, 0, 0
	for i, row := range rows {
		cast := row.PreparingTimeMs + row.CastingTimeMs
		if i == len(rows)-1 {
			return posts, t + cast + row.ActionDurationMs + carry
		}
		wait := row.ActionDurationMs
		switch {
		case budget > 0 && wait > budget:
			wait -= budget
			carry += budget
			budget = 0
		case budget > 0:
			budget -= wait
			wait = 0
		}
		if cast > wait {
			wait = cast
		}
		t += wait
		posts = append(posts, t)
	}
	return posts, t
}

// chainGen is each caster's action generation. An interruption invalidates
// both the active chain and the follow-up waiting behind it (castqueue.go).
// Generations come from one process-wide sequence, so a caster's entry can
// be deleted (cancelChain) without a later chain reusing an old number.
var chainGen = struct {
	sync.Mutex
	seq uint64
	m   map[int64]uint64
}{m: map[int64]uint64{}}

func nextChain(casterID int64) uint64 {
	chainGen.Lock()
	defer chainGen.Unlock()
	chainGen.seq++
	chainGen.m[casterID] = chainGen.seq
	return chainGen.seq
}

// cancelChain ends the caster's chain, if one plays, and frees its entry.
func cancelChain(casterID int64) {
	chainGen.Lock()
	delete(chainGen.m, casterID)
	chainGen.Unlock()
}

func chainCurrent(casterID int64, gen uint64) bool {
	chainGen.Lock()
	defer chainGen.Unlock()
	g, ok := chainGen.m[casterID]
	return ok && g == gen
}

// forgetCharacterSkillState frees what the skill and quest runtimes keep per
// character once it has left the world (round 785 review: these maps only
// grew): its chain entry, its record rows, its passive set, a resurrection
// offer still waiting, and its cached quest log.
func forgetCharacterSkillState(characterID int64) {
	cancelChain(characterID)
	forgetRows(false, characterID)
	invalidatePassives(characterID)
	dropResurrectOffer(characterID)
	forgetQuestLog(characterID)
}

// cancelActions ends everything the server plays for the character on its
// own: the keep-up and a chain still posting links (round 785 review: the
// chain was cancelled only by a new cast). Every place the player's own
// action ends the keep-up -- a move, a sit, a new attack, death, a zone
// change, the logout -- calls this.
//
// Round 832: and the trace, with 0xB074 {2, 0} when one was running, as
// 0x4ad320 empties the whole action queue (trace.go). A move ends the rest
// only (moveCancelsActions).
func cancelActions(characterID int64) {
	moveCancelsActions(characterID)
	traces.end(characterID)
}

// moveCancelsActions is cancelActions without the trace: what a move ends
// (destmove.go, the older position stream). The trace's own walk is the
// client's moves (trace.go), and the player's click walk ends the trace with
// its own cancel first, as retail's client sends 0x7074 [02] (0x78f8d0).
func moveCancelsActions(characterID int64) {
	keepUp.Cancel(characterID)
	// Round 802: the swing repeated at a player or a COS (jobpvp.go) ends
	// with the monster's.
	pvpKeepUp.cancel(characterID)
	cancelChain(characterID)
}

type linkResult uint8

const (
	linkStopped linkResult = iota
	linkPosted
	linkTargetLost
)

// scheduleChain uses the same clock for monsters, characters and their
// pets. The head's preparation and casting time are already in posts.
// Absolute deadlines keep a slow lookup from shifting all following hits.
func scheduleChain(sess *gateway.Session, casterID int64, gen uint64, posted time.Time, head *refdata.Skill, links []*refdata.Skill,
	play func(*refdata.Skill) linkResult, finish func(time.Duration)) {
	if head == nil || len(links) == 0 {
		return
	}
	rows := append([]*refdata.Skill{head}, links...)
	posts, handOff := chainTiming(rows)
	q := attackSequenceFor(sess, gen)
	if q != nil {
		q.chain = true
	}
	var schedule func(int)
	schedule = func(i int) {
		delay := time.Until(posted.Add(time.Duration(posts[i]) * time.Millisecond))
		sess.AfterDispatch(delay, func() {
			result := linkStopped
			if chainCurrent(casterID, gen) {
				result = play(links[i])
			}
			if result == linkTargetLost && q != nil {
				q.finish() // also checks whether the caster was interrupted
				return
			}
			if result != linkPosted || !chainCurrent(casterID, gen) {
				if q != nil {
					q.discard()
				}
				return
			}
			if i+1 < len(links) {
				schedule(i + 1)
				return
			}
			if q != nil {
				// The carry belongs only to an automatic hand-off. A queued
				// command can start after the final link's own recovery.
				q.finishAt(posted.Add(time.Duration(posts[i])*time.Millisecond + handOffDelay(links[i])))
				if q.next != nil {
					return
				}
			}
			if skillHandsOff(links[i]) {
				// Zero means a full swing to the repeat loops. When a deadline
				// has passed let their ordinary minimum tick apply instead.
				finish(clampDelay(time.Until(posted.Add(time.Duration(handOff) * time.Millisecond))))
			}
		})
	}
	schedule(0)
}

func playChain(sess *gateway.Session, d combatDeps, casterID, target int64, head *refdata.Skill, links []*refdata.Skill, gen uint64, posted time.Time) {
	started, ok := d.hub.EntityByCharacterID(casterID)
	if !ok {
		return
	}
	scheduleChain(sess, casterID, gen, posted, head, links, func(link *refdata.Skill) linkResult {
		return playLink(sess, d, casterID, target, link, started)
	}, func(wait time.Duration) {
		if m, ok := d.monsters.Get(target); ok && m.HP > 0 {
			armKeepUp(sess, d, casterID, target, wait)
		}
	})
}

func chainCaster(d combatDeps, started world.Entity) (world.Entity, bool) {
	caster, ok := d.hub.EntityByCharacterID(started.CharacterID)
	return caster, ok && caster.Session == started.Session && caster.Life == world.LifeAlive && caster.Zone == started.Zone && caster.Arrival == started.Arrival && statusFX.characterCanAct(caster.CharacterID) && !playerKnockedDown(caster.CharacterID, time.Now())
}

// chainLinkInReach is the reach test a link runs before its blow:
// skillInReach's approach band (combat.ApproachBand on the link's Range, or
// the weapon's) from where the caster stands now to where the monster is.
func chainLinkInReach(ctx context.Context, d combatDeps, casterID int64, caster world.Entity, m combat.Monster, link *refdata.Skill) bool {
	if requiresKnockdown(link) {
		return knockedDown(m.ID, time.Now()) && downAttackInReach(caster.Pos, m.X, m.Z, m.BCRadius)
	}
	dist := math.Hypot(caster.Pos.X-m.X, caster.Pos.Z-m.Z)
	weapon := equippedWeaponRange(ctx, casterID, d.eq, d.items)
	_, reach := combat.ApproachBand(combat.PlayerBCRadius, m.BCRadius,
		statusFX.playerRange(casterID, combat.EffectiveRange(passiveRange(casterID, link, func() int { return weapon }), weapon)))
	return combat.InReach(dist, reach)
}

// playLink resolves one link (its gate, its blow, its messages); losing the
// target ends only this combo at the scheduled link boundary.
func playLink(sess *gateway.Session, d combatDeps, casterID, target int64, link *refdata.Skill, started world.Entity) linkResult {
	ctx := context.Background()
	caster, ok := chainCaster(d, started)
	if !ok {
		return linkStopped
	}
	m, ok := d.monsters.Get(target)
	if !ok || m.HP <= 0 {
		return linkTargetLost
	}
	if m.Zone != caster.Zone || !uniqueBuildAllows(casterID, m) || !canFocus(casterID, false, target, time.Now()) {
		return linkStopped
	}
	// The link's reach (round 785 review): measured as the head's was
	// (skillInReach's band on the link's own range, the weapon's without
	// one). Losing reach ends this combo before costs. A waiting attack
	// checks its own target and range when it starts.
	if !chainLinkInReach(ctx, d, casterID, caster, m, link) {
		return linkTargetLost
	}
	if !payChainLink(ctx, d, casterID, link) {
		return linkStopped
	}
	terms := chainTerms(ctx, d, casterID, link)
	cc := newCastContext(ctx, d, casterID, caster, link, terms)
	action := &ActionBlock{Target: uint32(m.ID), TargetKind: ActionTargetMonster, HitCount: uint8(cc.terms.hits)}
	roll, err := cc.rollArea(monsterAreaTarget(m), false)
	if err != nil {
		return linkStopped
	}
	outcomes := roll.monsters
	if len(outcomes) == 0 {
		return linkStopped
	}
	// A link carrying `cnsm` spends its own ammunition (round 838,
	// ammo.go); it has no gate before (Tick_UseSkill's masks 0x17 / 0x91
	// skip row 0x20), so an empty slot 7 ends the chain here, with no blow.
	if r := spendAmmo(ctx, sess, d.chars, d.eq, d.inv, d.items, casterID, link); r != "" {
		_ = sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: (&AttackResult{Error: r, MonsterID: m.ID}).Encode()})
		return linkStopped
	}
	if !cc.applyAttack(outcomes, action) {
		return linkStopped
	}
	cc.landSecondary(roll.players, action)
	wearWeapon(ctx, d.eq, casterID, cc.terms.hits)
	levelUps, kills, err := payKills(ctx, d, casterID, outcomes, nil)
	if err != nil {
		return linkStopped
	}
	// The link's cast to the caster and its watchers: the start, then the
	// act with the block (OURS wire, the decision above).
	msg := SkillCast{CasterID: casterID, CasterKind: OwnerCharacter, SkillID: link.ID, CastID: nextCastID(),
		Phase: CastPhaseStart, TargetType: TargetEntity, TargetID: m.ID}
	view := zoneOf(d.hub, casterID)
	sendCast(view, msg)
	msg.Phase, msg.Action = CastPhaseAct, action
	sendCast(view, msg)
	if sess != nil {
		for _, lu := range levelUps {
			announceLevelUp(d.hub, casterID, lu)
			_ = sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: lu.Encode()})
		}
		for _, k := range kills {
			if k.exp != nil {
				sendExpGainTo(sess, *k.exp)
			}
		}
	}
	// The damage and the deaths to every watcher, the caster included: no
	// OpAttackResult answers a link.
	_ = announceOutcomes(ctx, d, sess, casterID, outcomes, kills, false)
	// Even a killing hit was posted. Respect its recovery before the
	// next command. A later link checks the victim before paying costs.
	return linkPosted
}

// Gate 0x91 applies to the link itself. The current links cost neither HP
// nor MP, but some have their own reuse timers, even without a learned row.
func payChainLink(ctx context.Context, d combatDeps, casterID int64, link *refdata.Skill) bool {
	mpCost := passiveSkillCost(casterID, link)
	if skillCostRefusal(ctx, d.chars, d.mp, casterID, link.ConsumeHP, mpCost) != "" ||
		automaticWait(ctx, casterID, link, d.skills, time.Now()) > 0 {
		return false
	}
	mpCost = manaSaved(casterID, mpCost)
	if mpCost > 0 && d.mp != nil {
		c, err := d.chars.GetByID(ctx, casterID)
		if err != nil || c == nil {
			return false
		}
		if _, ok := d.mp.Spend(casterID, c.MaxMP(), mpCost); !ok {
			return false
		}
	}
	if link.ConsumeHP > 0 {
		if _, _, err := d.chars.ApplyDamage(ctx, casterID, link.ConsumeHP); err != nil {
			refundSkillCosts(ctx, d.chars, d.mp, casterID, 0, mpCost)
			return false
		}
	}
	return true
}

func chainTerms(ctx context.Context, d combatDeps, casterID int64, link *refdata.Skill) skillBlowTerms {
	flat, pct := skillDamageBonus(link)
	terms := skillBlowTerms{damageBonus: flat, damagePercent: pct, hits: link.HitsFor(),
		attackType: combat.AttackType(link.AttackType), masteryPercent: skillMasteryPercent(ctx, d.skills, casterID, link)}
	if link.HasParams() {
		terms.pureDamage = int(link.Runs().Value("pdmg", 0))
	}
	return terms
}
