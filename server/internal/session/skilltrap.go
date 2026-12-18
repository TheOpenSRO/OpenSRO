package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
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
		if len(v) >= 6 && v[0] == 3 && v[1] == 1 && uint32(v[5])&efrObjects != 0 {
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
		if m.HP <= 0 || !uniqueBuildAllows(origin.CharacterID, m) {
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
	primary, found := circleVictim(d, origin, radius)
	if !expired && !found {
		return true
	}
	lock := buffLock(id)
	lock.Lock()
	ended, sp := buffBooks.EndToken(id, token)
	if len(ended) > 0 {
		broadcastBuffEnd(zoneOf(d.hub, id), id, ended, sp)
	}
	lock.Unlock()
	if len(ended) > 0 && !expired && !ended[0].Expired(time.Now()) {
		periodicBlow(d, origin, row, collectSkillTargets(row, origin, primary, d.monsters, 0))
	}
	return false
}
