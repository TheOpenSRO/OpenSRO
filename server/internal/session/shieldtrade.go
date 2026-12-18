package session

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// READ ApplySkillParamsToChar 0x5950dd..0x5951d2. Both sides of the
// Bicheon trade use the physical defence of slot 7 (item+0x198), never
// the character's total. The two percentages truncate independently.
func shieldTrade(ctx context.Context, d combatDeps, owner int64, v []int32, spec *buff.Spec) {
	if d.eq == nil || d.items == nil || len(v) < 2 {
		return
	}
	worn, err := countedWorn(ctx, d.eq, owner)
	if err != nil {
		return
	}
	for _, e := range worn {
		if e.Slot != equipment.SlotShield || durability.IsBroken(e.Durability) {
			continue
		}
		item, err := d.items.GetItem(ctx, e.ItemID)
		if err != nil || item == nil {
			return
		}
		pd := item.PhysDefenseMax
		if e.Durability != durability.Untracked {
			pd = durability.WhiteStat(item.PhysDefenseMin, item.PhysDefenseMax, e.Variance, durability.ShieldPhysDefenseGroup)
		}
		pd = float64(float32(pd + item.PlusIncPhysDef*float64(wornPlus(e))))
		if loss := int(pd * float64(v[0]) / 100); loss > 0 {
			spec.Stats = append(spec.Stats, buff.Contribution{Param: buff.ParamPhysDefFlat, Slot: skillparam.SlotBase, Value: -float64(loss)})
		}
		if gain := int(pd * float64(v[1]) / 100); gain > 0 {
			for _, p := range []int{buff.ParamPhysAtkMin, buff.ParamPhysAtkMax} {
				spec.Stats = append(spec.Stats, buff.Contribution{Param: p, Slot: skillparam.SlotBase, Value: float64(gain)})
			}
		}
		return
	}
}
