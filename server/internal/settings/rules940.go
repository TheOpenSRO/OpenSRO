package settings

// Round 940 (OURS throughout): more actions for the scoped rules
// (rules934.go), the ones a filter still had to do itself. Each is refused
// at the request that starts it, where the rule's scope holds for the
// character who asks; the session's scopedrules940.go says which request
// each is and what the player sees. An empty list changes nothing.
//
//	{"id": "quiet-town", "what": {"actions": ["drop", "berserk", "alchemy"]}, "where": {"town": true}}

// The round-940 actions.
const (
	// RuleActionBerserk: going berserk (the activation request with a full
	// gauge). A berserk already running is not ended.
	RuleActionBerserk = "berserk"
	// RuleActionTrace: starting to trace (follow) another player (0x7074
	// kind 3), where the one who asks or the one traced stands. A trace
	// already running is not ended.
	RuleActionTrace = "trace"
	// RuleActionRide: mounting a ride or a transport (0x70CB, and the mount
	// a vehicle scroll's summon makes), and summoning a ride (a ride is only
	// ever ridden). Summoning a transport is not refused: it comes unmounted.
	// A pet's summon is never refused by it. A rider already mounted is not
	// put down.
	RuleActionRide = "ride"
	// RuleActionRestart: the System menu's Restart (0x7005 mode 2), the
	// countdown back to the login screen.
	RuleActionRestart = "restart"
	// RuleActionExit: the System menu's Exit (0x7005 mode 1). Only the
	// in-game countdown is refused; closing the game's window still leaves.
	RuleActionExit = "exit"
	// RuleActionDrop: putting an item or gold down on the ground (0x7034
	// types 7 and 0x0A).
	RuleActionDrop = "drop"
	// RuleActionAlchemy: starting an alchemy operation -- an elixir
	// reinforce, a magic stone, an attribute stone, the avatar enchant.
	RuleActionAlchemy = "alchemy"
)
