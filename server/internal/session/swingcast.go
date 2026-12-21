package session

import (
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The timer goroutine owns this state. Cancel and replacement only close
// its stop channel. Never send a cast while holding the keep-up lock.
type swingCast struct {
	hub     *world.Hub
	msg     SkillCast
	started map[uint64]uint64 // session ID -> world arrival at START
}

func (s *swingCast) frame(phase byte) *gateway.Frame {
	msg := s.msg
	msg.Phase = phase
	if phase == CastPhaseCancel {
		// The target may already have despawned. The cast ID ends the hold.
		msg.TargetType, msg.TargetID = TargetNone, 0
	}
	return gateway.MustFrame(&proto.Packet{Opcode: OpSkillCast, Data: msg.Encode()})
}

// READ 0x586d61: a timed attack starts before its damage. OURS uses
// the existing cast phases for presentation. Reserve no new cooldown,
// and count fan-out time toward the release deadline.
func beginSwingCast(sess *gateway.Session, d combatDeps, owner, target int64, wait time.Duration, pending *swingReservation) (time.Duration, *swingCast) {
	if pending == nil || pending.row <= 0 { // cooldown only or no base row
		return wait, nil
	}
	due := time.Now().Add(wait)
	m, ok := d.monsters.Get(target)
	a, inWorld := d.hub.EntityBySession(sess.ID())
	if !ok || m.HP <= 0 || !inWorld || a.Arrival != pending.caster || a.Zone != m.Zone {
		return wait, nil
	}
	s := &swingCast{
		hub: d.hub,
		msg: SkillCast{CasterID: owner, CasterKind: OwnerCharacter, SkillID: pending.row,
			CastID: nextCastID(), TargetType: TargetEntity, TargetID: target},
		started: make(map[uint64]uint64),
	}
	start := s.frame(CastPhaseStart)
	if opted, _ := sess.Get(monsterSwingKey); opted == true {
		if sess.SendFrames(start) == nil {
			s.started[sess.ID()] = a.Arrival
		}
	}
	bumpPlayerState(owner)
	for _, e := range monsterWatchers(d.hub, d.monsters, m) {
		if e.CharacterID != owner && sendIfKnown(e.Session, e.CharacterID, owner, start) {
			s.started[e.Session.ID()] = e.Arrival
		}
	}
	return time.Until(due), s
}

// The actor releases from AttackResult. A new observer needs a START
// immediately before ACT to create the animation. Neither phase carries
// a hit block: monster HP and death still travel exactly once.
func (run *autoRun) releaseSwing(sess *gateway.Session, owner, skill, target int64, others []world.Entity) {
	if run == nil || run.cast == nil {
		if len(others) > 0 {
			msg := SkillCast{CasterID: owner, CasterKind: OwnerCharacter, SkillID: skill,
				CastID: nextCastID(), Phase: CastPhaseStart, TargetType: TargetEntity, TargetID: target}
			sendCast(others, msg)
			msg.Phase = CastPhaseAct
			sendCast(others, msg)
		}
		return
	}
	s := run.cast
	delete(s.started, sess.ID())
	if len(others) > 0 {
		bumpPlayerState(owner)
		act := s.frame(CastPhaseAct)
		var start *gateway.Frame
		for _, e := range others {
			if e.Session == nil {
				continue
			}
			id := e.Session.ID()
			if at, ok := s.started[id]; ok && at == e.Arrival {
				sendIfKnown(e.Session, e.CharacterID, owner, act)
				delete(s.started, id)
			} else {
				if start == nil {
					start = s.frame(CastPhaseStart)
				}
				sendIfKnown(e.Session, e.CharacterID, owner, start, act)
			}
		}
	}
	// A viewer can still hold the caster after the target left its window.
	run.cancelSwing()
}

func (run *autoRun) cancelSwing() {
	s := run.cast
	run.cast = nil
	if s == nil || len(s.started) == 0 {
		return
	}
	cancel := s.frame(CastPhaseCancel)
	bumpPlayerState(s.msg.CasterID)
	for id, at := range s.started {
		if e, ok := s.hub.EntityBySession(id); ok && e.Arrival == at {
			if e.CharacterID == s.msg.CasterID {
				_ = e.Session.SendFrames(cancel)
			} else {
				sendIfKnown(e.Session, e.CharacterID, s.msg.CasterID, cancel)
			}
		}
	}
}

// A nil audience means an instant swing. Its START travels in the
// same batch as the release, so there is no hold to cancel.
func newPvPSwing(hub *world.Hub, owner, target, row int64) *swingCast {
	return &swingCast{hub: hub, msg: SkillCast{
		CasterID: owner, CasterKind: OwnerCharacter, SkillID: row,
		CastID: nextCastID(), TargetType: TargetCharacter, TargetID: target,
	}}
}

func wantsPvPSwing(sess *gateway.Session) bool {
	opted, _ := sess.Get(pvpSwingKey)
	return opted == true
}

// beginPvPSwing announces only an accepted windup against another player.
// Pet targets have their own summary-only protocol. Do not spend the
// cooldown waiting for a second timer after broadcasting START.
func beginPvPSwing(d combatDeps, actor world.Entity, t pvpTarget, wait time.Duration, pending *swingReservation) (time.Duration, *swingCast) {
	if pending == nil || pending.row <= 0 || t.cos != nil || actor.Arrival != pending.caster || t.owner.Arrival != pending.target {
		return wait, nil
	}
	due := time.Now().Add(wait)
	s := newPvPSwing(d.hub, actor.CharacterID, t.char, pending.row)
	s.started = make(map[uint64]uint64)
	start := s.frame(CastPhaseStart)
	bumpPlayerState(actor.CharacterID)
	for _, e := range zoneOf(d.hub, actor.CharacterID) {
		if e.Session == nil || !buffBooks.CanSee(e.CharacterID, t.char) {
			continue
		}
		if !wantsPvPSwing(e.Session) {
			continue
		}
		if e.CharacterID == actor.CharacterID {
			if e.Session == actor.Session && e.Session.SendFrames(start) == nil {
				s.started[e.Session.ID()] = e.Arrival
			}
		} else if sendIfKnown(e.Session, e.CharacterID, actor.CharacterID, start) {
			s.started[e.Session.ID()] = e.Arrival
		}
	}
	return time.Until(due), s
}

// All observers share the encoded action and ordinary summary. Only
// the victim's summary has the extra experience-loss suffix.
type pvpRelease struct {
	cast                        *swingCast
	start, act, summary, victim *gateway.Frame
}

func (r *pvpRelease) send(e world.Entity) bool {
	s := r.cast
	if s == nil || e.CharacterID == s.msg.CasterID {
		return false
	}
	summary := r.summary
	if e.CharacterID == s.msg.TargetID {
		summary = r.victim
	}
	if r.start != nil {
		return wantsPvPSwing(e.Session) && sendIfKnown(e.Session, e.CharacterID, s.msg.CasterID, r.start, summary, r.act)
	}
	// A late viewer must not wait for an animation it never started.
	at, ok := s.started[e.Session.ID()]
	if !ok || at != e.Arrival || !sendIfKnown(e.Session, e.CharacterID, s.msg.CasterID, summary, r.act) {
		return false
	}
	delete(s.started, e.Session.ID())
	return true
}
