package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The caster contributes once per cast, independently of the target's
// recovery modifier. A chain only scales the row's flat terms.
type healBonus struct{ pct, hp, mp int }

func casterHealing(ctx context.Context, d combatDeps, id int64, row *refdata.Skill) (bonus healBonus) {
	r := row.Runs()
	if _, ok := r.GetvValue("HLRU"); ok {
		bonus.pct = passiveVar(id, "HLRU")
	}
	hp, mp := r.Value("mwhh", 0), r.Value("mwmh", 0)
	if hp != 0 || mp != 0 {
		avg := weaponRecoveryBase(ctx, d, id)
		bonus.hp = int(avg * float64(hp) / 100)
		bonus.mp = int(avg * float64(mp) / 100)
	}
	return
}

func weaponRecoveryBase(ctx context.Context, d combatDeps, id int64) (avg float64) {
	if d.eq == nil || d.items == nil || d.chars == nil {
		return 0
	}
	worn, err := countedWorn(ctx, d.eq, id)
	if err != nil {
		return
	}
	for _, e := range worn {
		if e.Slot != equipment.SlotWeapon || durability.IsBroken(e.Durability) {
			continue
		}
		item, err := d.items.GetItem(ctx, e.ItemID)
		if err != nil || item == nil {
			return
		}
		c, err := d.chars.GetByID(ctx, id)
		if err != nil || c == nil {
			return
		}
		lo, hi := combat.WeaponMagicBounds(item, weaponInstance(e))
		avg = (lo + hi) * 0.5 * combat.IntLevelDamageRatio(c.TotalInt(), c.Level)
		break
	}
	return
}

// Party cycles put a separate timed record on each recipient. Release
// the caster's buff lock before taking any other character's lock.
func spreadRecovery(hub *world.Hub, targets []charTarget, row *refdata.Skill, id int64, now time.Time) {
	for _, t := range targets {
		other := t.e.CharacterID
		if other == id {
			continue
		}
		lock := buffLock(other)
		lock.Lock()
		if e, ok := hub.EntityByCharacterID(other); ok && e.Session == t.e.Session && e.Zone == t.e.Zone {
			startBuffOnLocked(hub, row, id, other, now)
		}
		lock.Unlock()
	}
}

// A recovery aura (selector 2, eshp) chooses again at each pulse.
// Only the party, including the caster, is eligible for these rows.
func recoveryPulse(d combatDeps, id int64, row *refdata.Skill, radius float64) bool {
	caster, ok := d.hub.EntityByCharacterID(id)
	if !ok || caster.Life != world.LifeAlive {
		return false
	}
	ids := []int64{id}
	if d.parties != nil {
		if p, in := d.parties.Get(id); in {
			for _, m := range p.Members {
				if m.CharacterID != id {
					ids = append(ids, m.CharacterID)
				}
			}
		}
	}
	ctx := context.Background()
	var target world.Entity
	var got, maxHP int64 = 1, 1
	for _, member := range ids {
		e, ok := d.hub.EntityByCharacterID(member)
		if !ok || e.Life != world.LifeAlive || e.Zone != caster.Zone || dist3(e.Pos, caster.Pos) > radius {
			continue
		}
		c, err := d.chars.GetByID(ctx, member)
		if err != nil || c == nil || c.HP <= 0 {
			continue
		}
		hp, limit := int64(c.HP), int64(c.MaxHP())
		if hp*maxHP < got*limit {
			target, got, maxHP = e, hp, limit
		}
	}
	if target.CharacterID != 0 {
		hp, mp := healAmounts(ctx, d, row, charTarget{e: target}, false, casterHealing(ctx, d, id, row))
		healCharacter(ctx, d.hub, d.chars, d.eq, d.items, d.skills, d.mp, target, hp, mp)
	}
	return true
}
