package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A pending basic attack belongs to its keep-up run. Cancelling that run
// drops the release along with its repeats. See docs/protocol/impact_timing.md.
type swingWindup struct {
	row            int64
	caster, target uint64
	next           time.Time
}

// startSwing reserves cooldown once, after approach. A wait with no
// pending swing means retry on cooldown expiry. A wait with a pending
// swing means release the already accepted attack. A zero wait hits now.
func startSwing(ctx context.Context, id int64, base *refdata.Skill, store skill.Store, caster, target uint64) (time.Duration, *swingWindup) {
	now := time.Now()
	if base == nil {
		return 0, nil
	}
	if wait := automaticWait(ctx, id, base, store, now); wait > 0 {
		return max(time.Until(now.Add(wait)), time.Nanosecond), nil
	}
	delay := time.Duration(base.PreparingTimeMs+base.CastingTimeMs) * time.Millisecond
	if delay <= 0 {
		return 0, nil
	}
	// Database time counts toward both deadlines. Keep an overdue release
	// cancellable in the same run, even if the reservation itself was slow.
	return max(time.Until(now.Add(delay)), time.Nanosecond), &swingWindup{row: base.ID, caster: caster, target: target, next: now.Add(skillReuse(base))}
}

// Reach is checked on approach. At release the same actors must still be
// present nearby and the equipped weapon must still grant this base row.
func (s *swingWindup) valid(base *refdata.Skill, attacker world.Entity, target uint64, pos world.Position) bool {
	return base != nil && s.row == base.ID && s.caster == attacker.Arrival && s.target == target &&
		cosRegionsAdjacent(attacker.Zone, attacker.Pos, attacker.Zone, pos)
}
