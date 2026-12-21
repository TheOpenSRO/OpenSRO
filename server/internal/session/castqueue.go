package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// READ 0x4ad630, 0x4ae590: a skill in execution or recovery keeps
// running and one more command can wait behind it. Replay the request
// through its ordinary handler so all gates, including range, equipment,
// costs and cooldown, apply again. No command has paid anything to wait.
// Only session dispatch and its serialized continuations access this slot.
const attackQueueKey = "attack-sequence"

type attackSequence struct {
	from   world.Entity
	hub    *world.Hub
	gen    uint64
	skill  int64
	chain  bool
	ready  time.Time
	next   func()
	refuse *proto.Packet
}

func attackSequenceFor(sess *gateway.Session, gen uint64) *attackSequence {
	v, _ := sess.Get(attackQueueKey)
	q, _ := v.(*attackSequence)
	if q == nil || q.gen != gen {
		return nil
	}
	return q
}

func runningAttack(sess *gateway.Session, id int64) *attackSequence {
	v, _ := sess.Get(attackQueueKey)
	q, _ := v.(*attackSequence)
	if q == nil || q.from.CharacterID != id || !chainCurrent(id, q.gen) {
		return nil
	}
	// A timer may still be waiting for this same dispatch lock. An
	// otherwise ready repeat must not lose to an overdue cleanup.
	if q.next == nil && !q.ready.IsZero() && !time.Now().Before(q.ready) {
		sess.Set(attackQueueKey, nil)
		return nil
	}
	return q
}

func (q *attackSequence) enqueue(handle gateway.Handler, p *proto.Packet, monsters *combat.Hub, refused *AttackResult) error {
	reply := &proto.Packet{Opcode: OpAttackResult, Data: refused.Encode()}
	// 0x4acc40: a duplicate of the running skill is refused 0x4004.
	if refused.SkillID == q.skill {
		return q.from.Session.Send(reply)
	}
	// A missing monster normally fails at resolution, after costs. Check
	// before replacing a valid choice and again after the preceding hit.
	targetGone := func() bool {
		target := refused.MonsterID
		if monsters == nil || target <= 0 || refused.EchoedTargetType() != TargetEntity || isCOSUID(target) {
			return false
		}
		m, ok := monsters.Get(target)
		return !ok || m.HP <= 0 || m.Zone != q.from.Zone
	}
	if targetGone() {
		return q.from.Session.Send(reply)
	}
	if q.next != nil {
		// READ 0x4ad630: at depth two, remove the tail (0x4af560)
		// before appending. OURS: settle the displaced request once.
		if err := q.from.Session.Send(q.refuse); err != nil {
			return err
		}
	} else {
		// The shot may already have armed a plain swing.
		keepUp.Cancel(q.from.CharacterID)
		pvpKeepUp.cancel(q.from.CharacterID)
	}
	packet := &proto.Packet{Opcode: p.Opcode, Data: append([]byte(nil), p.Data...)}
	q.refuse = reply
	q.next = func() {
		if targetGone() {
			_ = q.from.Session.Send(reply)
			return
		}
		if err := handle(context.Background(), q.from.Session, packet); err != nil {
			_ = q.from.Session.Close()
		}
	}
	return nil
}

func (q *attackSequence) discard() {
	sess := q.from.Session
	if attackSequenceFor(sess, q.gen) == q {
		sess.Set(attackQueueKey, nil)
	}
	if q.refuse != nil {
		if e, ok := q.hub.EntityBySession(sess.ID()); ok && e.CharacterID == q.from.CharacterID && e.Arrival == q.from.Arrival {
			_ = sess.Send(q.refuse)
		}
	}
}

func (q *attackSequence) finishAt(end time.Time) {
	q.ready = end
	q.from.Session.AfterDispatch(time.Until(end), q.finish)
}

// Finish only the front action (0x4ad7a0 -> 0x4ad390). A missing target
// ends that action. Interrupting the caster invalidates the whole queue.
// Called under the session dispatch lock, just like the request handlers.
func (q *attackSequence) finish() {
	sess := q.from.Session
	e, ok := q.hub.EntityBySession(sess.ID())
	if !ok || e.Arrival != q.from.Arrival || e.Zone != q.from.Zone || e.Life != world.LifeAlive || runningAttack(sess, e.CharacterID) != q {
		q.discard()
		return
	}
	sess.Set(attackQueueKey, nil)
	if q.next != nil {
		q.next()
	}
}
