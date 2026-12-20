package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// A target can vanish between the last windup check and settlement.
// End a started cast on either refusal path. The cast ID identifies it
// even when the target is no longer visible or a pet has despawned.
func refuseAttackCast(hub *world.Hub, sess *gateway.Session, req *UseSkillRequest, reason string) error {
	if req.started != nil {
		stop := *req.started
		stop.Phase, stop.TargetType, stop.TargetID = CastPhaseCancel, TargetNone, 0
		sendCast(zoneOf(hub, stop.CasterID), stop)
	}
	result := echoed(req, &AttackResult{MonsterID: req.TargetMonsterID, Error: reason})
	return sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: result.Encode()})
}

// READ 0x586afd and 0x585a34. The effective cast time includes preparation.
// The client gets the windup immediately. Its AttackResult supplies the shot,
// while spectators get the corresponding act. Projectile flight is visual.
func beginAttackCast(d combatDeps, from world.Entity, req *UseSkillRequest, row *refdata.Skill, terms skillBlowTerms, target *pvpTarget, gen uint64, refs SkillRefStore, posted time.Time, hp, mp int) {
	id := from.CharacterID
	msg := SkillCast{CasterID: id, CasterKind: OwnerCharacter, SkillID: row.ID, CastID: nextCastID(), Phase: CastPhaseStart, TargetType: req.Target(), TargetID: req.TargetMonsterID}

	req.started = &msg
	sendCast(zoneOf(d.hub, id), msg)
	// Preserve a deliberate initial PK attack, but never let a cape being removed
	// during the windup turn a lawful strike into an assault.
	direct := target != nil && playerAttackCode(context.Background(), d, from, *target, false) != 0
	end := posted.Add(castActDelay(row))
	var check func()
	check = func() {
		ctx := context.Background()
		caster, alive := chainCaster(d, from)
		if caster.Session != from.Session || caster.Arrival != from.Arrival || caster.Zone != from.Zone {
			if q := attackSequenceFor(from.Session, gen); q != nil {
				q.discard()
			}
			return
		}
		abort := func(reason string) {
			if q := attackSequenceFor(from.Session, gen); q != nil {
				defer q.discard()
			}
			_ = refuseAttackCast(d.hub, from.Session, req, reason)
		}
		if !alive || scrollHolds(from.Session) || !chainCurrent(id, gen) || attackerUntouchable(d.hub, id) || !canFocus(id, req.Target() == TargetCharacter, req.TargetMonsterID, time.Now()) {
			abort(silentRefusal)
			return
		}
		if refusal := castEquipmentRefusal(ctx, id, d.eq, d.items, row); refusal != "" {
			abort(refusal)
			return
		}
		if refusal := ammoRefusal(ctx, d.chars, d.eq, d.items, id, row); refusal != "" {
			abort(refusal)
			return
		}
		if refusal := skillCostRefusal(ctx, d.chars, d.mp, id, hp, mp); refusal != "" {
			abort(refusal)
			return
		}
		var fresh *pvpTarget
		if target != nil {
			t, ok := resolvePvPTarget(d.hub, caster, target.kind, req.TargetMonsterID)
			if !ok || !target.sameObject(t) || !cosRegionsAdjacent(caster.Zone, caster.Pos, caster.Zone, pvpTargetPos(t, time.Now())) ||
				t.downRefuses(row) || (requiresKnockdown(row) && (t.cos != nil || !playerKnockedDown(t.char, time.Now()))) ||
				!buffBooks.CanSee(id, t.owner.CharacterID) || pvpRefusal(ctx, d, caster, t) != 0 || (!direct && playerAttackCode(ctx, d, caster, t, false) != 0) {
				abort(invalidTargetRefusal)
				return
			}
			fresh = &t
		} else {
			m, ok := d.monsters.Get(req.TargetMonsterID)
			if !ok || m.HP <= 0 || !cosRegionsAdjacent(caster.Zone, caster.Pos, m.Zone, world.Position{X: m.X, Z: m.Z}) || !uniqueBuildAllows(id, m) ||
				(requiresKnockdown(row) && !knockedDown(m.ID, time.Now())) ||
				jobs.MonsterAttackCode(jobStateNow(ctx, id), jobMobKind(m.CodeName)) != 0 {
				abort(invalidTargetRefusal)
				return
			}
		}
		if left := time.Until(end); left > 0 {
			from.Session.AfterDispatch(min(left, 100*time.Millisecond), check)
			return
		}
		if !chainCurrent(id, gen) {
			abort(silentRefusal)
			return
		}
		if refusal := payCastCosts(ctx, d.chars, d.mp, id, hp, mp); refusal != "" {
			abort(refusal)
			return
		}
		_ = releaseAttackCast(ctx, d, from.Session, id, req, row, terms, fresh, gen, refs, posted)
	}
	from.Session.AfterDispatch(min(time.Until(end), 100*time.Millisecond), check)
}

// An accepted windup has already elapsed by the time its result is sent.
func handOffReleased(sess *gateway.Session, d combatDeps, id int64, req *UseSkillRequest, row *refdata.Skill, t *pvpTarget, gen uint64, posted time.Time) {
	if q := attackSequenceFor(sess, gen); q != nil && q.next != nil {
		return
	}
	if req.started == nil {
		handOffAttack(sess, d, id, req.TargetMonsterID, row, t, gen)
		return
	}
	if !skillHandsOff(row) || !chainCurrent(id, gen) {
		return
	}
	wait := max(time.Until(posted.Add(handOffDelay(row))), time.Millisecond)
	if t != nil {
		pvpKeepUp.arm(sess, d, id, t.kind, int64(t.uid), wait)
	} else if m, ok := d.monsters.Get(req.TargetMonsterID); ok && m.HP > 0 {
		armKeepUp(sess, d, id, m.ID, wait)
	}
}
