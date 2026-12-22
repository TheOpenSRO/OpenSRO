package session

// Round 1027: the loot every monster gives by its level (internal/leveldrop),
// on top of what is assigned to the monster itself (realDrops). It runs when
// the operator's tables are loaded (cmd/server's -drops-dir); without them a
// kill pays as it did.

import (
	"context"
	"math"
	"strings"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldrop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

var levelDrops atomic.Pointer[leveldrop.Tables]

// SetLevelDrops installs the by-level loot tables; nil turns them off.
func SetLevelDrops(t *leveldrop.Tables) { levelDrops.Store(t) }

// levelKillDrops is a whole kill under the by-level tables, in the server's
// order (CGObjMob slot 349 -> FUN_007245c0, READ): the monster's own rules or
// a unique's extras, then its assigned drops, then the rounds, which stop at
// the rarity's stack limit. The gold is in it, a pile per round that rolls
// one, so the kill's flat gold is not paid beside it (grantKill).
func levelKillDrops(ctx context.Context, t *leveldrop.Tables, src DropSource, monster combat.Monster) []LootDrop {
	if strings.EqualFold(monster.CodeName, "MOB_AUTOMOB") {
		return nil // READ: slot 349 leaves before the roll
	}
	m := leveldrop.Monster{Code: monster.CodeName, Level: int(monster.Level), Rarity: monster.Rarity,
		Party: monster.Party, Country: monster.Country}
	var out []LootDrop
	add := func(d leveldrop.Drop) {
		if d.Gold {
			out = append(out, LootDrop{Quantity: int32(d.Count), Gold: true})
			return
		}
		l := LootDrop{ItemID: d.Item.ID, Quantity: int32(d.Count)}
		if inst, ok := d.Built.(*inventory.Instance); ok {
			l.Instance = inst
		} else if d.Item.IsEquip() {
			inst := levelDropInstance(ctx, d.Item.ID, d.Plus)
			l.Instance = &inst
		}
		out = append(out, l)
	}
	for _, d := range t.Extra(m, dropRand, func(d *leveldrop.Drop) bool { return buildUniqueGear(ctx, d) }) {
		add(d)
	}
	limit, _ := leveldrop.Limits(m)
	assigned, _ := realDrops(ctx, src, monster)
	if room := max(0, limit-len(out)); len(assigned) > room {
		assigned = assigned[:room]
	}
	out = append(append(out, assigned...), fgwKillLoot(ctx, monster)...)
	r := settings.Get().Rates
	for _, d := range t.Rounds(m, len(out), r.DropItem, r.Gold, dropRand) {
		add(d)
	}
	return out
}

// levelDropInstance is a dropped piece of gear: its white stats and blue
// options as any monster's drop rolls them (freshDropInstance), and its plus.
func levelDropInstance(ctx context.Context, itemID int64, plus int) inventory.Instance {
	inst, ok := freshDropInstance(ctx, itemID)
	if !ok {
		dropOptions.RLock()
		lookup, _ := dropOptions.items.(inventory.DurabilityLookup)
		dropOptions.RUnlock()
		var err error
		if inst, err = inventory.FreshInstance(ctx, lookup, nil, itemID); err != nil {
			inst = inventory.Instance{Durability: durability.Untracked}
		}
	}
	inst.OptLevel = uint8(plus)
	return inst
}

// buildUniqueGear makes a unique's own piece (FUN_00725720 then FUN_00726020,
// READ): it is dropped only when it rolls blue options, and each named option
// goes on if the item has room for it, a not-repairable one adding its row's
// percentage to the durability. The options that did not fit are taken off
// d.Options.
func buildUniqueGear(ctx context.Context, d *leveldrop.Drop) bool {
	inst := levelDropInstance(ctx, d.Item.ID, d.Plus)
	table := magicOptions.Load()
	if len(inst.MagParams) == 0 && table != nil {
		return false
	}
	named := d.Options
	d.Options = nil
	dropOptions.RLock()
	items := dropOptions.items
	dropOptions.RUnlock()
	if items != nil && table != nil {
		if it, err := items.GetItem(ctx, d.Item.ID); err == nil && it != nil && it.Country != 2 {
			for _, name := range named {
				rows := table.Group(name)
				if len(rows) == 0 || len(inst.MagParams) >= it.MaxMagicOptions {
					continue
				}
				row := rows[0]
				inst.MagParams = append(inst.MagParams, inventory.MagParam(row.ID, row.Generate(dropRand)))
				if strings.EqualFold(name, leveldrop.NotRepairable) && inst.Durability > 0 {
					inst.Durability += int(math.Floor(float64(inst.Durability) * float64(row.Params[1]) / 100))
				}
				d.Options = append(d.Options, name)
			}
		}
	}
	d.Built = &inst
	return true
}
