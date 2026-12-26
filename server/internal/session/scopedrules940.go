package session

// Round 940 (OURS): the scoped rules (scopedrules.go) refuse seven more
// actions (internal/settings rules940.go), each at the request that starts
// it, after the engine's own refusals and before anything is spent or
// changes. docs/CONTROL_API.md, "More actions (round 940)".
//
// Where each is refused, and what the player sees (READ codes the client
// already words where one fits; round 934's way -- RuleErrScoped, a code no
// client table words, and a service line -- where none does):
//
//   - berserk: the activation request (combat.go handleBerserk), only when
//     the gauge would start one (five orbs, not already berserk). The reply
//     is the request's own {activated 0, gauge, active} with the orbs kept;
//     the code RuleErrScoped follows the six bytes (OURS: the message has no
//     code of its own; a client that reads only six bytes ignores it) and
//     the line is the rule's message, else ScopedBerserkLine.
//   - trace: 0x7074 kind 3 (trace.go), where the one who asks OR the one
//     traced stands (a two-sided action, as an exchange: following someone
//     into a place is going there). {3, 0x4004}, the handler's own refusal,
//     which the client shows nothing for (READ c:0x7baf0d), and the line.
//   - ride: the mount (cosride.go mountCOS: 0x70CB, and the mount a vehicle
//     scroll's summon makes) refused 12, UIIT_MSG_COSERR_CANT_RIDE "Unable
//     to ride on COS at this current status." (READ, the client's ride
//     table c:0x7bba88, category 0xe), with the rule's message as a line
//     when it has one. A summon's own mount answers nothing, as every
//     refusal of it does (s:0x4fb3cc): the transport stays out, unmounted.
//     Summoning counts for a ride only (TypeID4 1): it is summoned to be
//     ridden and is deleted when its rider gets down, so its scroll is
//     refused 0x183e "The selected item is unusable." before anything is
//     spent (round 913's item refusal). A transport's summon is not
//     refused (a trader needs it to carry goods; it follows on foot), and a
//     pet's never is.
//   - restart, exit: 0x7005 mode 2 and mode 1 (logout.go). 0xB005 {2,
//     RuleErrScoped} -- the client's logout table words only 0x0801 and
//     0x0802 -- and the line. Only the in-game countdown is refused: the
//     game window's close still quits the client (Godot's default quit,
//     which this client keeps), the connection closes and the character
//     leaves the world as on any lost connection. A refused exit can never
//     keep a player in the game. A second request while a countdown runs
//     stays unanswered, as before.
//   - drop: 0x7034 type 7 (an item) and 0x0A (gold) (grounddrop.go). 0x1838
//     UIIT_MSG_STRGERR_CANNOT_BE_DROPPED, the drop's own refusal, for both
//     (a gold pile is an item on the ground; INFERRED the closest fit),
//     nothing taken, and the rule's message as a line when it has one.
//   - alchemy: a start (action 2) of any operation (alchemy.go), before a
//     slot is read. {2, RuleErrScoped} on the operation's own reply (0xB150
//     or 0xB151's body) and the line. The client's alchemy table has no
//     place refusal (UIIT_MSG_REINFORCERR_CANNOT_USE_ALCHEMY's text is in
//     the data but no code of the client's names it). A cancel is never
//     refused.
//
// Each refusal is a rule_refused event (code scoped_rule, the action, the
// rule's id) with a subject where one helps: the COS's or the scroll's code
// name for ride, the item's code name (or "gold") for drop, the operation
// for alchemy, the other character's name for a trace refused where the
// one traced stands. Not refused, by decision: a berserk, a ride or a
// trace already running when the character walks into a scope (the rules
// refuse requests, as round 934's do); the control API's and the GM
// console's own actions.
//
// With no rule each check returns before it reads anything.

import (
	"context"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The round-940 answers (READ above) and lines (OURS).
const (
	// ScopedRideCode is the ride table's 12, UIIT_MSG_COSERR_CANT_RIDE.
	ScopedRideCode = 0x0c
	ScopedRideKey  = "UIIT_MSG_COSERR_CANT_RIDE"
	// ScopedDropCode is the drop's own refusal, 0x1838.
	ScopedDropCode = DropErrCannotDrop
	ScopedDropKey  = "UIIT_MSG_STRGERR_CANNOT_BE_DROPPED"
	// ScopedGoldSubject is a refused gold drop's subject.
	ScopedGoldSubject = "gold"

	ScopedBerserkLine = "You cannot go berserk here."
	ScopedTraceLine   = "You cannot trace here."
	ScopedExitLine    = "You cannot exit the game here."
	ScopedRestartLine = "You cannot restart here."
	ScopedAlchemyLine = "You cannot use alchemy here."
)

// refuseScopedBerserk is the berserk activation's test for characterID in
// hub (the gauge is full; the caller sends the reply).
func refuseScopedBerserk(ctx context.Context, sess *gateway.Session, hub *world.Hub, characterID int64) bool {
	if scopedRulesNow() == nil || hub == nil {
		return false
	}
	me, ok := hub.EntityByCharacterID(characterID)
	if !ok {
		return false
	}
	return refuseScopedAction(ctx, sess, settings.RuleActionBerserk, "", ScopedBerserkLine, me)
}

// refuseScopedTrace is a trace's test: me asks to trace target (a
// character id; none in the world is no second side).
func refuseScopedTrace(ctx context.Context, sess *gateway.Session, hub *world.Hub, me world.Entity, target int64) bool {
	if scopedRulesNow() == nil {
		return false
	}
	who := []world.Entity{me}
	if t, ok := hub.EntityByCharacterID(target); ok && target != 0 {
		who = append(who, t)
	}
	return refuseScopedAction(ctx, sess, settings.RuleActionTrace, "", ScopedTraceLine, who...)
}

// refuseScopedRide is a mount's test: me gets on o. The event's subject is
// the COS's row; the line only the rule's message (the client words 12).
func refuseScopedRide(ctx context.Context, sess *gateway.Session, me world.Entity, o *cosObj) bool {
	if scopedRulesNow() == nil {
		return false
	}
	m, ok := scopedAction(ctx, settings.RuleActionRide, me)
	if !ok {
		return false
	}
	var subject string
	var id int64
	if o != nil {
		subject, id = o.row.CodeName, o.row.ID
	}
	refuseScoped(sess, me, m, settings.RuleActionRide, subject, id, ScopedRideKey, "")
	return true
}

// refuseScopedRideSummon is a ride scroll's test (the scroll's row in the
// event); the caller answers the item's refusal.
func refuseScopedRideSummon(ctx context.Context, sess *gateway.Session, me world.Entity, it *refdata.Item) bool {
	if scopedRulesNow() == nil {
		return false
	}
	m, ok := scopedAction(ctx, settings.RuleActionRide, me)
	if !ok {
		return false
	}
	refuseScoped(sess, me, m, settings.RuleActionRide, it.CodeName, it.ID, BlockedItemKey, "")
	return true
}

// refuseScopedLogout is the countdown's test for mode (LogoutModeExit or
// LogoutModeRestart; any other mode is neither).
func refuseScopedLogout(ctx context.Context, sess *gateway.Session, me world.Entity, mode byte) bool {
	if scopedRulesNow() == nil {
		return false
	}
	switch mode {
	case LogoutModeExit:
		return refuseScopedAction(ctx, sess, settings.RuleActionExit, "", ScopedExitLine, me)
	case LogoutModeRestart:
		return refuseScopedAction(ctx, sess, settings.RuleActionRestart, "", ScopedRestartLine, me)
	}
	return false
}

// refuseScopedDrop is a drop's test: subject the item's code name (or
// ScopedGoldSubject) and its id.
func refuseScopedDrop(ctx context.Context, sess *gateway.Session, me world.Entity, subject string, id int64) bool {
	if scopedRulesNow() == nil {
		return false
	}
	m, ok := scopedAction(ctx, settings.RuleActionDrop, me)
	if !ok {
		return false
	}
	refuseScoped(sess, me, m, settings.RuleActionDrop, subject, id, ScopedDropKey, "")
	return true
}

// alchemyOpName is an operation's name in the event.
func alchemyOpName(op int) string {
	switch op {
	case AlchemyOpReinforce:
		return "reinforce"
	case AlchemyOpMagic:
		return "magic_stone"
	case AlchemyOpAttr:
		return "attribute_stone"
	case AlchemyOpAvatar:
		return "avatar_enchant"
	case AlchemyOpUpper:
		return "advanced_elixir"
	case AlchemyOpSplit:
		return "split_material"
	case AlchemyOpMakeStone:
		return "make_stone"
	case AlchemyOpBreak:
		return "break_equipment"
	}
	return fmt.Sprintf("op_%d", op)
}

// socketOpName is alchemyOpName for the socket pane's channel, where 8 is
// not the advanced elixir (round 1036).
func socketOpName(op int) string {
	switch op {
	case AlchemyOpSocketMake:
		return "socket_make"
	case AlchemyOpSocketInsert:
		return "socket_stone"
	case AlchemyOpSocketRemove:
		return "socket_remove"
	}
	return alchemyOpName(op)
}

// refuseScopedAlchemy is an alchemy start's test.
func refuseScopedAlchemy(ctx context.Context, sess *gateway.Session, me world.Entity, op string) bool {
	if scopedRulesNow() == nil {
		return false
	}
	m, ok := scopedAction(ctx, settings.RuleActionAlchemy, me)
	if !ok {
		return false
	}
	refuseScoped(sess, me, m, settings.RuleActionAlchemy, op, 0, "", ScopedAlchemyLine)
	return true
}
