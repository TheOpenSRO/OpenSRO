package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A basic attack's reuse starts at reservation, including instant hits.
// Only a timed attack carries the reservation through a windup.
type swingReservation struct {
	row            int64
	caster, target uint64
	next           time.Time
}

// startSwing reserves cooldown once, after approach. Zero wait hits now.
// With a wait, retry if nothing was reserved, otherwise release the
// accepted swing. Always schedule repeats from the reservation's deadline.
func startSwing(ctx context.Context, id int64, base *refdata.Skill, store skill.Store, caster, target uint64) (time.Duration, *swingReservation) {
	now := time.Now()
	if base == nil {
		return 0, nil
	}
	if wait := automaticWait(ctx, id, base, store, now); wait > 0 {
		return max(time.Until(now.Add(wait)), time.Nanosecond), nil
	}
	delay := time.Duration(base.PreparingTimeMs+base.CastingTimeMs) * time.Millisecond
	reserved := &swingReservation{row: base.ID, caster: caster, target: target, next: now.Add(skillReuse(base))}
	if delay <= 0 {
		if base.ReuseDelayMs <= 0 {
			return 0, nil // untimed fallback
		}
		return 0, reserved
	}
	// Database time counts toward both deadlines. Keep an overdue release
	// cancellable in the same run, even if the reservation itself was slow.
	return max(time.Until(now.Add(delay)), time.Nanosecond), reserved
}

// Reach is checked on approach. At release the same actors must still be
// present nearby and the equipped weapon must still grant this base row.
func (s *swingReservation) valid(base *refdata.Skill, attacker world.Entity, target uint64, pos world.Position) bool {
	return base != nil && s.row == base.ID && s.caster == attacker.Arrival && s.target == target &&
		cosRegionsAdjacent(attacker.Zone, attacker.Pos, attacker.Zone, pos)
}
