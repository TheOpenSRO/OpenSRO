package session

import (
	"context"
	"math"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

// READ ApplySkillParamsToChar 0x594f69..0x5950d7, 0x59520c..0x59532e.
// Apply the caster's passive additions first. Cap the resulting grant once
// against the recipient's current stats, then store that amount for the
// record's lifetime. Zero in the percentage field bypasses the cap.
func limitBuffStats(owner int64, ref *refdata.Skill, spec *buff.Spec) bool {
	if len(spec.Stats) == 0 {
		return true
	}
	r := ref.Runs()
	defPct, strPct, intPct := r.Value("defp", 2), r.Value("stri", 1), r.Value("inti", 1)
	if defPct == 0 && strPct == 0 && intPct == 0 {
		return true
	}
	d, ok := skillDeps()
	if !ok {
		return false
	}
	ctx := context.Background()
	c, err := d.chars.GetByID(ctx, owner)
	if err != nil || c == nil {
		return false
	}

	prior := buffBooks.StatsBeforeStart(owner, *spec)
	t := mergeTotals(mergeTotals(prior, passiveOf(owner).totals), avatarTotals(owner))
	gear := character.GearBonusOf(owner)
	str := c.Str + gear.Str + int(t[buff.ParamStr].Flat)
	intel := c.Int + gear.Int + int(t[buff.ParamInt].Flat)
	for i := range spec.Stats {
		v := &spec.Stats[i]
		if v.Slot != skillparam.SlotBase || v.Value <= 0 {
			continue
		}
		// STR and INT first truncate the current param (0x9fbb40),
		// then keep the percentage as a single-precision contribution.
		switch v.Param {
		case buff.ParamStr:
			if strPct != 0 {
				v.Value = min(v.Value, float64(float32(float64(str)*float64(strPct)/100)))
			}
		case buff.ParamInt:
			if intPct != 0 {
				v.Value = min(v.Value, float64(float32(float64(intel)*float64(intPct)/100)))
			}
		case buff.ParamPhysDefFlat, buff.ParamMagDefFlat:
			if defPct == 0 {
				continue
			}
			if d.eq == nil || d.items == nil {
				return false
			}
			magic := v.Param == buff.ParamMagDefFlat
			var base float64
			if magic {
				base, err = defenderMagicArmorBase(ctx, owner, intel, d.eq, d.items)
			} else {
				base, err = defenderArmorBase(ctx, owner, str, d.eq, d.items)
			}
			if err != nil {
				return false
			}
			// Defence reverses that order. Evaluate p5 or p6 unrounded,
			// then truncate the percentage product (x87 CHOP).
			def := statusFX.cursedDefenceExact(owner, t[v.Param].Apply(base), magic)
			v.Value = min(v.Value, math.Trunc(def*float64(defPct)/100))
		}
	}
	return true
}
