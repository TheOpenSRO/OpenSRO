package session

import (
	"context"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// rmut names the hidden buff, not the resurrection cast. Some skill
// tables renumbered the linked rows without changing rmut. Resolve the
// matching book and rank by code there. Never apply an unrelated skill
// that happens to occupy its old numeric ID.
func resurrectionMutation(ctx context.Context, refs SkillRefStore, cast *refdata.Skill) *refdata.Skill {
	id := int64(cast.Runs().Value("rmut", 0))
	if refs == nil || id <= 0 {
		return nil
	}
	valid := func(row *refdata.Skill) bool {
		return row != nil && row.ActionKind == 3 && row.DuraMs > 0 && row.Runs().Value("msch", 0) == 4
	}
	if i := strings.LastIndexByte(cast.BasicCode, '_'); i > 0 {
		if lookup, ok := refs.(skillByCode); ok {
			code := cast.BasicCode[:i] + "_BUFF" + cast.BasicCode[i:]
			if row, err := lookup.GetSkillByCode(ctx, code); err == nil && valid(row) && row.BasicCode == code {
				return row
			}
		}
	}
	if row, err := refs.GetSkill(ctx, id); err == nil && valid(row) {
		return row
	}
	return nil
}

// READ SkillAction_BuffEnd 0x582f97..0x583059. After the transformed
// stats come off, chcr/cmcr cap the CURRENT pools at a percentage of
// the new maxima (truncation via 0x9fbb40). Neither is a heal. The
// ordinary end packet and stat push follow with those adjusted pools.
func endResurrectionMutation(id int64, ended []buff.Record) {
	for _, rec := range ended {
		if rec.Transform != 4 {
			continue
		}
		row := rowOf(false, id, rec.SkillID)
		d, ok := skillDeps()
		if row == nil || !ok {
			continue
		}
		ctx := context.Background()
		c, err := d.chars.GetByID(ctx, id)
		if err != nil || c == nil || c.HP <= 0 {
			continue
		}
		r := row.Runs()
		if pct := int(r.Value("chcr", 0)); pct > 0 {
			limit := max(1, c.MaxHP()*pct/100)
			if c.HP > limit {
				_, _ = d.chars.Heal(ctx, id, 0, limit)
			}
		}
		if pct := int(r.Value("cmcr", 0)); pct > 0 && d.mp != nil {
			d.mp.Current(id, c.MaxMP()*pct/100)
		}
	}
}
