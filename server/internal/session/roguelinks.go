package session

import (
	"context"
	"sort"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// READ 0x593540 stores the hitm target record on the affected PC.
// 0x5299e0, 0x52b040 and 0x58cc70 compare a candidate with the
// caster UID at ctx+0x28. Monster IDs can coincide with character IDs.
func canFocus(id int64, player bool, target int64, now time.Time) bool {
	forced := buffBooks.ForcedTarget(id, now)
	return forced == 0 || player && target == forced
}

// READ 0x5830b0, 0x584a46. The caster checks linked objects by
// world and distance, including hntp even though the skill is marked
// offensive. An unresolved hitm caster also ends the target record.
// OURS: stop at concealment. A tracking link never grants visibility
// or sends an out-of-view player's location.
func checkRogueLink(hub *world.Hub, rec buff.Record) {
	h := hubOfChar(hub, rec.OwnerID)
	if h == nil {
		return
	}
	owner, ok := h.EntityByCharacterID(rec.OwnerID)
	caster, in := h.EntityByCharacterID(rec.CasterID)
	if ok && in && caster.Zone == owner.Zone &&
		dist3(caster.Pos, owner.Pos) <= float64(rec.RogueRange) &&
		buffBooks.CanSee(rec.CasterID, rec.OwnerID) &&
		(!rec.Scorn || buffBooks.CanSee(rec.OwnerID, rec.CasterID)) {
		return
	}
	l := buffLock(rec.OwnerID)
	l.Lock()
	defer l.Unlock()
	ended, sp := buffBooks.EndWhere(rec.OwnerID, func(r buff.Record) bool { return r.Token == rec.Token })
	broadcastBuffEnd(zoneOf(h, rec.OwnerID), rec.OwnerID, ended, sp)
}

// The second book's efr 1,2 collector includes hostile players around
// the primary. The link maximum gates the request once, before collection.
// Match the other area collectors' deterministic distance order. A splash
// cannot create a new murder or reveal a concealed player.
func spreadScorn(ctx context.Context, d combatDeps, id int64, primary world.Entity, row *refdata.Skill, now time.Time) {
	effect, ok := efrRun(row)
	if !ok || effect[1] != skillparam.EfrKindAreaTarget || effect[5]&efrHostile == 0 || effect[3] <= 1 {
		return
	}
	caster, ok := d.hub.EntityByCharacterID(id)
	if !ok {
		return
	}
	type nearby struct {
		e        world.Entity
		distance float64
	}
	var targets []nearby
	for _, e := range d.hub.ViewOfCharacter(id) {
		if e.CharacterID == id || e.CharacterID == primary.CharacterID || e.Life != world.LifeAlive || e.Zone != caster.Zone || !buffBooks.CanSee(id, e.CharacterID) {
			continue
		}
		dist := dist3(primary.Pos, e.Pos)
		if dist > float64(effect[2])+2*combat.PlayerBCRadius || dist3(caster.Pos, e.Pos) > efrCellRadius+combat.PlayerBCRadius {
			continue
		}
		targets = append(targets, nearby{e, dist})
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].distance == targets[j].distance {
			return targets[i].e.CharacterID < targets[j].e.CharacterID
		}
		return targets[i].distance < targets[j].distance
	})
	secondary := *row
	secondary.LnksMax = 0
	left := int(effect[3]) - 1
	for _, t := range targets {
		victim := pcTarget(t.e)
		if playerAttackCode(ctx, d, caster, victim, false) != 0 || pvpRefusal(ctx, d, caster, victim) != 0 {
			continue
		}
		l := buffLock(victim.char)
		l.Lock()
		started := startBuffOnLocked(d.hub, &secondary, id, victim.char, now)
		l.Unlock()
		if started == startDone {
			markBattle(d.hub, victim.char, now)
			left--
			if left == 0 {
				return
			}
		}
	}
}
