package session

// The 'efr' target collectors (round 785). Skill_CollectTargetsByEffect
// (0x58cb70) fills a cast's target vector from the row's 'efr' run;
// docs/protocol/skill_targets.md has the READ spec this follows, collector by
// collector.

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The efr flag bits (value[5], READ 0x58a020 and siblings).
const (
	efrSelf    = 0x01 // the caster itself
	efrOthers  = 0x02 // players outside the caster's party
	efrParty   = 0x04 // the caster's party
	efrHostile = 0x08 // hostile players (offensive rows)
	efrObjects = 0x10 // the object list: monsters
)

// efrCellRadius is the radius of the cells kinds 1-4 search around the caster
// (.rdata 0xb45c40 = 300.0, READ).
const efrCellRadius = 300.0

// efrChainCap bounds kind 6's search radius (0xb46140 / 0xb4613c = 450, READ).
const efrChainCap = 450.0

// efrRun is a row's collector run: the 'efr' whose value[0] is 1 (the only
// one the builders hand the collector, field +0x28c, READ 0x585a3e). The
// field keeps the LAST such run.
func efrRun(ref *refdata.Skill) ([]int32, bool) {
	if ref == nil || !ref.HasParams() {
		return nil, false
	}
	return ref.Runs().TargetEffect()
}

// efrShares returns the falloff sequence after the primary: b starts at
// 100 - falloff and each add stores b, then b = trunc((100-falloff) * b / 100)
// (0x58a0c7, 0x58a487..0x58a4af; the fldcw |0xc00 truncates, READ).
type efrShares struct{ next, keep int }

func newEfrShares(falloff int) *efrShares {
	return &efrShares{next: 100 - falloff, keep: 100 - falloff}
}

func (s *efrShares) take() int {
	b := s.next
	s.next = s.keep * s.next / 100
	return b
}

// A character and monster may have the same numeric ID. Keep the object
// type through selection, deduplication, hit resolution and replication.
type areaKey struct {
	id   int64
	kind byte // 0 monster, PvPTargetCharacter or PvPTargetCOS
}
type areaTarget struct {
	skillTarget
	pos      world.Position
	bc       float64
	opponent *pvpTarget
}

func (t areaTarget) key() areaKey {
	if t.opponent != nil {
		return areaKey{t.ID, t.opponent.kind}
	}
	return areaKey{id: t.ID}
}
func monsterAreaTarget(m combat.Monster) areaTarget {
	return areaTarget{skillTarget: skillTarget{ID: m.ID, Share: 100}, pos: world.Position{X: m.X, Y: m.Y, Z: m.Z}, bc: float64(m.BCRadius)}
}
func playerAreaTarget(t pvpTarget, now time.Time) areaTarget {
	return areaTarget{skillTarget: skillTarget{ID: int64(t.uid), Share: 100}, pos: pvpTargetPos(t, now), bc: float64(combat.PlayerBCRadius), opponent: &t}
}

// The monster-only callers (threat, monster debuffs) share the geometry
// with direct attacks. Only a cast with a world hub can add players.
func collectSkillTargets(row *refdata.Skill, caster world.Entity, primary combat.Monster, monsters *combat.Hub, weaponRange int) []skillTarget {
	cc := castContext{ctx: context.Background(), casterID: caster.CharacterID, attacker: caster, d: combatDeps{monsters: monsters}, now: time.Now()}
	targets := cc.collectArea(row, monsterAreaTarget(primary), weaponRange)
	out := make([]skillTarget, len(targets))
	for i, t := range targets {
		out[i] = t.skillTarget
	}
	return out
}

// Test hostility as an area, even when the clicked opponent was an
// intentional murder target. A bystander must never start a new PK.
func (c *castContext) areaEnemy(t pvpTarget) bool {
	e := t.owner
	if e.CharacterID == c.casterID || e.Held || e.Zone != c.attacker.Zone || e.Life != world.LifeAlive ||
		!buffBooks.CanSee(c.casterID, e.CharacterID) || attackerUntouchable(c.d.hub, e.CharacterID) ||
		t.downRefuses(c.row) || (c.row != nil && requiresKnockdown(c.row) && (t.cos != nil || !playerKnockedDown(t.char, c.now))) {
		return false
	}
	if _, blocked := scopedAction(c.ctx, settings.RuleActionPK, c.attacker, e); blocked {
		return false
	}
	if code, in := groundAttack(c.ctx, c.d, c.attacker, e); in {
		return code == 0 // round 1043: in a match the teams and the doors decide
	}
	a, b := pvpFighter(c.ctx, c.d, c.attacker), pvpFighter(c.ctx, c.d, e)
	war := guildsHostile(c.ctx, c.casterID, e.CharacterID)
	code := jobs.AttackCode(a, b, false, true, war)
	if code != jobs.SilentRefusal {
		return code == 0
	}
	// 0x5293a0: an existing hostile relation can continue, but a
	// neutral area caster cannot accidentally join an assault.
	if !playerKilling.Load() || !pkHolds(c.casterID, e.CharacterID) ||
		(pkStateOf(c.casterID) == pvp.StateNeutral && pkStateOf(e.CharacterID) == pvp.StateAssaulter) {
		return false
	}
	return jobs.AttackCodeWith(a, b, false, false, war, jobs.Murder{On: true, Holds: true}) == 0
}

// READ 0x58cb70. All eligible kinds use one target budget and one falloff
// series. OURS: nearest first with deterministic ties, as for traps.
func (c *castContext) collectArea(row *refdata.Skill, first areaTarget, weaponRange int) []areaTarget {
	out := []areaTarget{first}
	// Scorn's permitted primary is already in the list.
	if c.d.hub != nil && buffBooks.ForcedTarget(c.casterID, c.now) != 0 {
		return out
	}
	v, ok := efrRun(row)
	if !ok || len(v) < 6 {
		return out
	}
	kind, radius, limit, flags := int(v[1]), float64(v[2]), int(v[3]), uint32(v[5])
	if limit == 1 || limit < 0 || radius < 0 || flags&(efrObjects|efrHostile) == 0 {
		return out
	}
	home, centre := c.attacker.Pos, c.attacker.Pos
	var ax, ay, az float64
	switch kind {
	case skillparam.EfrKindAreaCaster:
	case skillparam.EfrKindAreaTarget:
		centre = first.pos
	case skillparam.EfrKindLineCaster, skillparam.EfrKindLineTarget:
		reach := passiveRange(c.casterID, row, func() int { return weaponRange })
		ax, ay, az = lineAim(kind, home, first.pos, reach, weaponRange)
	case skillparam.EfrKindChain:
		if limit == 0 {
			return out
		}
		centre = first.pos
	default:
		return out
	}
	const bc = float64(combat.PlayerBCRadius)
	poolRadius := math.Min(radius*float64(limit+1), efrChainCap)
	type candidate struct {
		target   areaTarget
		distance float64
	}
	var candidates []candidate
	consider := func(t areaTarget) {
		if t.key() == first.key() {
			return
		}
		dist := dist3(t.pos, centre)
		from := dist3(t.pos, home)
		if kind == skillparam.EfrKindChain {
			if from > poolRadius || dist > radius {
				return
			}
		} else {
			if from > efrCellRadius+t.bc {
				return
			}
			if kind == skillparam.EfrKindLineCaster || kind == skillparam.EfrKindLineTarget {
				if !withinLine(home, ax, ay, az, t.pos, bc, t.bc, radius) {
					return
				}
			} else if dist > bc+radius+t.bc {
				return
			}
		}
		candidates = append(candidates, candidate{t, dist})
	}
	if flags&efrObjects != 0 && c.d.monsters != nil {
		cell := world.CellOf(c.attacker.Zone, home)
		for _, m := range c.d.monsters.InWindow(nil, cell, combat.CellsWithin(efrChainCap)) {
			if m.HP <= 0 || m.CodeName == "MOB_AUTOMOB" || !mayStrikeMonster(c.casterID, m) {
				continue
			}
			if k := jobMobKind(m.CodeName); k != 0 && jobs.MonsterAttackCode(jobStateNow(c.ctx, c.casterID), k) != 0 {
				continue
			}
			consider(monsterAreaTarget(m))
		}
	}
	if flags&(efrHostile|efrObjects) != 0 && c.d.hub != nil {
		for _, e := range c.d.hub.ViewAt(c.attacker.Zone, home) {
			if e.CharacterID == c.casterID || e.Life != world.LifeAlive || e.Held {
				continue
			}
			// 0x5a1b51 skips a mounted character. Its vehicle is
			// eligible in the object list, unlike an ability pet.
			if flags&efrHostile != 0 && riderMount(e.CharacterID) == nil {
				consider(playerAreaTarget(pvpTarget{kind: PvPTargetCharacter, uid: uint32(e.CharacterID), char: e.CharacterID, owner: e}, c.now))
			}
			if flags&efrObjects != 0 {
				for _, o := range cosWorld.owned(e.CharacterID) {
					cosWorld.mu.Lock()
					live := !o.dead && o.kind != cos.KindAbility && o.zone == e.Zone && o.rec.HP > 0
					uid, bc := o.uid, o.row.BCRadius
					cosWorld.mu.Unlock()
					if live {
						pet := playerAreaTarget(pvpTarget{kind: PvPTargetCOS, uid: uid, cos: o, owner: e}, c.now)
						pet.bc = float64(bc)
						consider(pet)
					}
				}
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.distance != b.distance {
			return a.distance < b.distance
		}
		if a.target.key().kind != b.target.key().kind {
			return a.target.key().kind < b.target.key().kind
		}
		return a.target.ID < b.target.ID
	})
	shares := newEfrShares(int(v[4]))
	for _, cand := range candidates {
		if len(out) >= 255 || limit > 0 && len(out) >= limit {
			break
		}
		t := cand.target
		if t.opponent != nil && !c.areaEnemy(*t.opponent) {
			continue
		}
		t.Share = shares.take()
		out = append(out, t)
	}
	return out
}

// The imbue runs a second collector (0x586b33). Overlaps receive the
// main skill and its imbue once. The other targets receive just the imbue.
func (c *castContext) attackArea(first areaTarget, basic bool) []areaTarget {
	targets := []areaTarget{first}
	if !basic {
		if _, ok := efrRun(c.row); ok {
			targets = c.collectArea(c.row, first, equippedWeaponRange(c.ctx, c.casterID, c.d.eq, c.d.items))
		}
	}
	if c.imbue == nil {
		return targets
	}
	// READ 0x58c225: the lightning chain only starts with a single
	// target in the existing vector. Its cap includes that first target.
	if v, ok := efrRun(c.imbue.row); ok && len(v) > 1 && v[1] == skillparam.EfrKindChain && len(targets) > 1 {
		return targets
	}
	seen := make(map[areaKey]bool, len(targets))
	for _, t := range targets {
		seen[t.key()] = true
	}
	for _, t := range c.collectArea(c.imbue.row, first, 0)[1:] {
		if len(targets) >= 255 {
			break
		}
		if !seen[t.key()] {
			t.Role = 1
			targets = append(targets, t)
		}
	}
	return targets
}

// lineAim is shared by player and monster casts. Kind 3 uses a horizontal
// ray of the skill's range, kind 4 the full vector to the primary.
func lineAim(kind int, cpos, ppos world.Position, actionRange, weaponRange int) (float64, float64, float64) {
	ax, ay, az := ppos.X-cpos.X, ppos.Y-cpos.Y, ppos.Z-cpos.Z
	if kind == skillparam.EfrKindLineCaster {
		ay = 0
		l := math.Hypot(ax, az)
		length := float64(actionRange)
		if length == 0 {
			length = float64(weaponRange)
		}
		if l > 0 {
			ax, az = ax/l*length, az/l*length
		}
	}
	return ax, ay, az
}

// withinLine is Skill_WithinLine (0x58af60, READ): d is the horizontal
// offset from the caster to the candidate; it passes when |d| <= |aim| (3-D)
// + casterBC + tBC and sin(theta) |d| < tBC + halfWidth, theta the angle
// between aim and d. There is no cos >= 0 test: a point straight behind the
// caster passes (retail's quirk, kept).
func withinLine(from world.Position, ax, ay, az float64, t world.Position, casterBC, tBC, halfWidth float64) bool {
	dx, dz := t.X-from.X, t.Z-from.Z
	dl := math.Hypot(dx, dz)
	al := math.Sqrt(ax*ax + ay*ay + az*az)
	if dl > al+casterBC+tBC {
		return false
	}
	if dl == 0 || al == 0 {
		return true
	}
	c := (ax*dx + az*dz) / (al * dl)
	c = math.Max(-1, math.Min(1, c))
	return math.Sin(math.Acos(c))*dl < tBC+halfWidth
}

// areaShare scales a hit by the target's share (Combat_ResolveDamage
// 0x58f590..0x58f5d2, READ): trunc(share x total / 100), then the floor of
// 1 for a hit that dealt anything.
func areaShare(dmg, share int) int {
	if dmg <= 0 || share >= 100 {
		return dmg
	}
	if share < 0 {
		share = 0
	}
	out := dmg * share / 100
	if out < 1 {
		out = 1
	}
	return out
}
