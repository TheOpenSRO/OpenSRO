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
	ctx := context.Background()
	target := lowestPartyHP(ctx, d, caster, radius, true)
	if target.CharacterID != 0 {
		hp, mp := healAmounts(ctx, d, row, charTarget{e: target}, false, casterHealing(ctx, d, id, row))
		healCharacter(ctx, d.hub, d.chars, d.eq, d.items, d.skills, d.mp, target, hp, mp)
	}
	return true
}

// SkillTargets_Chain (0x58c170) orders the party by current HP / max HP
// (0x58c0e0) and takes the first member in the caster's 3-D radius.
// A party contains at most eight players. Never read the whole zone's HP.
func lowestPartyHP(ctx context.Context, d combatDeps, caster world.Entity, radius float64, self bool) world.Entity {
	var best world.Entity
	var hp, limit int64
	consider := func(e world.Entity) {
		if e.Life != world.LifeAlive || e.Zone != caster.Zone || dist3(e.Pos, caster.Pos) > radius {
			return
		}
		c, err := d.chars.GetByID(ctx, e.CharacterID)
		if err != nil || c == nil || c.HP <= 0 {
			return
		}
		cur, cap := int64(c.HP), int64(c.MaxHP())
		if cap > 0 && (best.CharacterID == 0 || cur*limit < hp*cap) {
			best, hp, limit = e, cur, cap
		}
	}
	if self {
		consider(caster)
	}
	if d.parties != nil {
		if party, ok := d.parties.Get(caster.CharacterID); ok {
			for _, member := range party.Members {
				if member.CharacterID != caster.CharacterID {
					if e, present := d.hub.EntityByCharacterID(member.CharacterID); present {
						consider(e)
					}
				}
			}
		}
	}
	return best
}
