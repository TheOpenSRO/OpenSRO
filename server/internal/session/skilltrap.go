package session

import (
	"context"
	"sort"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The first circle tests for a victim. The separate selector-1 circle
// controls damage, its cap and falloff. Keep both centred on the placement.
func trapRadius(row *refdata.Skill) float64 {
	if row == nil || !row.Trap || !row.HasParams() {
		return 0
	}
	r := row.Runs()
	if !r.Has("att") {
		return 0
	}
	for _, v := range r.All("efr") {
		if len(v) >= 6 && v[0] == 3 && v[1] == 1 && uint32(v[5])&(efrObjects|efrHostile) != 0 {
			return float64(v[2])
		}
	}
	return 0
}

func circleVictim(d combatDeps, origin world.Entity, radius float64) (combat.Monster, bool) {
	centre := combat.CellOf(origin.Zone, origin.Pos.X, origin.Pos.Z)
	var closest combat.Monster
	var best float64
	for _, m := range d.monsters.InWindow(nil, centre, combat.CellsWithin(efrCellRadius)) {
		if m.HP <= 0 || !mayStrikeMonster(origin.CharacterID, m) {
			continue
		}
		dist := dist3(origin.Pos, world.Position{X: m.X, Y: m.Y, Z: m.Z})
		if dist > radius+float64(combat.PlayerBCRadius+m.BCRadius) || closest.ID != 0 && (dist > best || dist == best && m.ID >= closest.ID) {
			continue
		}
		if kind := jobMobKind(m.CodeName); kind != 0 && jobs.MonsterAttackCode(jobStateNow(context.Background(), origin.CharacterID), kind) != 0 {
			continue
		}
		closest, best = m, dist
	}
	return closest, closest.ID != 0
}

func armTrap(d combatDeps, id int64, row *refdata.Skill, now time.Time) {
	radius := trapRadius(row)
	if radius <= 0 {
		return
	}
	origin, in := d.hub.EntityByCharacterID(id)
	if !in {
		return
	}
	for _, rec := range buffBooks.Active(id) {
		if rec.SkillID == row.ID && rec.Start.Equal(now) && rec.Timed() {
			token := rec.Token
			runPeriodic(d, false, id, token, int(buffPoll/time.Millisecond), func(d combatDeps) bool {
				return checkTrap(d, origin, row, token, radius)
			})
			return
		}
	}
}

func checkTrap(d combatDeps, origin world.Entity, row *refdata.Skill, token uint32, radius float64) bool {
	id := origin.CharacterID
	caster, ok := d.hub.EntityByCharacterID(id)
	if !ok || caster.Arrival != origin.Arrival || caster.Zone != origin.Zone || caster.Life != world.LifeAlive {
		return false
	}
	limit := float64(row.Runs().Value("lnks", 1))
	expired := limit > 0 && dist3(origin.Pos, caster.Pos) > limit
	var victims []trapTarget
	if !expired {
		victims = trapTargets(d, origin, caster, row, radius)
		if len(victims) == 0 {
			return true
		}
	}
	lock := buffLock(id)
	lock.Lock()
	ended, sp := buffBooks.EndToken(id, token)
	if len(ended) > 0 {
		broadcastBuffEnd(zoneOf(d.hub, id), id, ended, sp)
	}
	lock.Unlock()
	if len(ended) > 0 && !expired && !ended[0].Expired(time.Now()) {
		detonate(d, origin, row, victims)
	}
	return false
}

// Both circles use the placement, even if the owner is moving. Players
// and monsters share a single target cap and falloff sequence.
type trapTarget struct {
	skillTarget
	player   bool
	dist     float64
	triggers bool
}

// An unattended area must never initiate a murder. The area flag admits
// opposing capes, jobs and guild wars, with the normal party and town rules.
// A scoped refusal on a poll must not send a refusal packet every tick.
func trapEnemy(ctx context.Context, d combatDeps, origin, caster, v world.Entity) bool {
	if v.CharacterID == caster.CharacterID || v.Zone != origin.Zone || v.Life != world.LifeAlive || v.Held ||
		!buffBooks.CanSee(caster.CharacterID, v.CharacterID) || attackerUntouchable(d.hub, v.CharacterID) ||
		playerKnockedDown(v.CharacterID, time.Now()) {
		return false
	}
	if safeRegions.Load() != nil && inTownAt(origin) {
		return false
	}
	if _, blocked := scopedAction(ctx, settings.RuleActionPK, origin, caster, v); blocked {
		return false
	}
	if code, in := eventAttack(caster.CharacterID, v.CharacterID); in {
		return code == 0 // round 1043: in a match the teams and the doors decide
	}
	a, t := pvpFighter(ctx, d, caster), pvpFighter(ctx, d, v)
	return jobs.AttackCode(a, t, false, true, guildsHostile(ctx, caster.CharacterID, v.CharacterID)) == 0
}

func trapTargets(d combatDeps, origin, caster world.Entity, row *refdata.Skill, radius float64) []trapTarget {
	v, ok := efrRun(row)
	if !ok || v[1] != 1 {
		return nil
	}
	var flags int32
	for _, r := range row.Runs().All("efr") {
		if len(r) >= 6 && r[0] == 3 && r[1] == 1 {
			flags = r[5]
			break
		}
	}
	return hostileCircle(d, origin, caster, v, radius, flags)
}

// A pulse uses the same centre, eligibility and single ordered cap as
// a trap, with the same radius for selection and damage.
func hostileCircle(d combatDeps, origin, caster world.Entity, v []int32, radius float64, flags int32) []trapTarget {
	ctx := context.Background()
	var candidates []trapTarget
	if v[5]&efrObjects != 0 && d.monsters != nil {
		for _, m := range d.monsters.InWindow(nil, world.CellOf(origin.Zone, origin.Pos), combat.CellsWithin(efrCellRadius)) {
			if m.HP <= 0 {
				continue
			}
			dist := dist3(origin.Pos, world.Position{X: m.X, Y: m.Y, Z: m.Z})
			bc := float64(combat.PlayerBCRadius + m.BCRadius)
			if dist > float64(v[2])+bc || !mayStrikeMonster(caster.CharacterID, m) {
				continue
			}
			if kind := jobMobKind(m.CodeName); kind != 0 && jobs.MonsterAttackCode(jobStateNow(ctx, caster.CharacterID), kind) != 0 {
				continue
			}
			candidates = append(candidates, trapTarget{skillTarget: skillTarget{ID: m.ID}, dist: dist, triggers: flags&efrObjects != 0 && dist <= radius+bc})
		}
	}
	if v[5]&efrHostile != 0 {
		for _, e := range d.hub.ViewAt(origin.Zone, origin.Pos) {
			dist := dist3(origin.Pos, e.Pos)
			bc := float64(2 * combat.PlayerBCRadius)
			if dist > float64(v[2])+bc || !trapEnemy(ctx, d, origin, caster, e) {
				continue
			}
			candidates = append(candidates, trapTarget{skillTarget: skillTarget{ID: e.CharacterID}, player: true, dist: dist, triggers: flags&efrHostile != 0 && dist <= radius+bc})
		}
	}
	// As with other area attacks, use nearest first with a stable tie-break.
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.triggers != b.triggers {
			return a.triggers
		}
		if a.dist != b.dist {
			return a.dist < b.dist
		}
		if a.player != b.player {
			return !a.player
		}
		return a.ID < b.ID
	})
	if len(candidates) == 0 || !candidates[0].triggers {
		return nil
	}
	if n := int(v[3]); n > 0 && len(candidates) > n {
		candidates = candidates[:n]
	}
	candidates[0].Share = 100
	shares := newEfrShares(int(v[4]))
	for i := 1; i < len(candidates); i++ {
		candidates[i].Share = shares.take()
	}
	return candidates
}

// A caster-centred frost, poison or fear has no weapon blow to roll.
func statusOnlyArea(row *refdata.Skill) bool {
	return row.StatusParams != "" && !row.Runs().Has("att") && (hostileEffect(row) || row.Runs().Has("ps"))
}

func detonate(d combatDeps, origin world.Entity, row *refdata.Skill, victims []trapTarget) {
	ctx := context.Background()
	var monsters []skillTarget
	for _, v := range victims {
		if !v.player {
			monsters = append(monsters, v.skillTarget)
			continue
		}
		caster, ok := d.hub.EntityByCharacterID(origin.CharacterID)
		if !ok || caster.Arrival != origin.Arrival || caster.Life != world.LifeAlive || caster.Zone != origin.Zone {
			return
		}
		t, ok := resolvePvPTarget(d.hub, caster, PvPTargetCharacter, v.ID)
		if !ok || !trapEnemy(ctx, d, origin, caster, t.owner) {
			continue
		}
		if statusOnlyArea(row) {
			effectOnPlayer(ctx, d, caster.CharacterID, t, row)
			continue
		}
		hits, err := pvpStrike(ctx, d, origin, row, periodicTerms(ctx, d, origin.CharacterID, row), t)
		if err != nil {
			continue
		}
		for i := range hits {
			hits[i].independent = true
			hits[i].damage = areaShare(hits[i].damage, v.Share)
		}
		out := pvpApply(ctx, d, caster, t, hits)
		if !out.dropped && !out.died && !out.blocked {
			playerStates(ctx, d, caster.CharacterID, t, row)
		}
	}
	if len(monsters) > 0 {
		if statusOnlyArea(row) {
			now := time.Now()
			for _, m := range monsters {
				effectOnMonster(d, origin.CharacterID, row, m.ID, now)
			}
			return
		}
		periodicBlow(d, origin, row, monsters)
	}
}
