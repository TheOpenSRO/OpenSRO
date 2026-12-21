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
	// kept: the player asked to cancel and was refused. Its client holds a
	// walk back until the action is reported over.
	kept bool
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
		q.report()
		return nil
	}
	return q
}

// report is the 0xB074 result 2 the skill tick sends as its action leaves
// the queue (READ 0x4ad390), with what is left behind it. OURS: only for an
// action whose cancel was refused. Nobody else waits for it.
func (q *attackSequence) report() {
	if !q.kept {
		return
	}
	q.kept = false
	depth := byte(0)
	id := q.from.CharacterID
	if _, on := keepUp.Target(id); on || q.next != nil {
		depth = 1
	} else if _, on := pvpKeepUp.Target(id); on {
		depth = 1
	}
	sendActionResult(q.from.Session, ActionResultEnded, depth, 0)
}

// casting reports the part of the sequence a move cannot interrupt: the
// windup, and a chain with a link still to post. ready is set when the
// last blow is out, which leaves only that row's recovery.
func (q *attackSequence) casting() bool { return q.ready.IsZero() }

// attackHoldsMove is slot 360 of the move handlers (READ 0x4b0ea0 ->
// 0x4ef880: the casting slot, or a chain link in the front action). The
// request is dropped without a reply. A plain attack's own windup
// occupies the same casting slot.
func attackHoldsMove(sess *gateway.Session, id int64) bool {
	if q := runningAttack(sess, id); q != nil && q.casting() {
		return true
	}
	return keepUp.windingUp(id) || pvpKeepUp.windingUp(id)
}

// cancelByPlayer is 0x7074 [02] (READ 0x4acc40), the ground click's
// request to stop fighting. With a second command waiting only that one is
// dropped. A skill already executing or recovering refuses, and goes on to
// its last link and its hand-off. Everything else ends, except a plain
// shot already in the casting slot: 0x4ad320 empties the queue but not the
// slot, so that shot still lands and no other follows.
func cancelByPlayer(sess *gateway.Session, id int64) {
	if q := runningAttack(sess, id); q != nil {
		if q.next != nil {
			refuse := q.refuse
			q.next, q.refuse = nil, nil
			_ = sess.Send(refuse)
			sendActionResult(sess, ActionResultEnded, 1, 0)
			return
		}
		q.kept = true
		sendActionResult(sess, ActionResultError, 1, ActionErrRefused)
		return
	}
	last := keepUp.endAfterWindup(id)
	lastPvP := pvpKeepUp.endAfterWindup(id)
	if last || lastPvP {
		cancelChain(id)
		traces.end(id)
	} else {
		cancelActions(id)
	}
	sendActionResult(sess, ActionResultEnded, 0, 0)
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
	q.next = nil
	q.report()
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
	q.report()
	if q.next != nil {
		q.next()
	}
}
