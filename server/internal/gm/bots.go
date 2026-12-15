package gm

// The bot command (round 907, OURS: the original has nothing of the kind):
// /bots lists the characters in the world whose client declared a bot. See
// docs/DEBUG_TOOLS.md and docs/protocol/bot_hello.md. It lists what clients
// declared; a bot that does not declare itself is not on it.

import (
	"fmt"
	"strings"
)

// OnlineBot is one character in the world whose session's bot state is on:
// its name and the kind's name (external, beside-client, builtin).
type OnlineBot struct {
	Name string
	Kind string
}

// BotControl is the console's view of the declared bots (the session
// layer's).
type BotControl interface {
	// OnlineBots lists the characters in the world whose bot state is on,
	// by name.
	OnlineBots() []OnlineBot
}

// maxBotsListed is how many characters /bots names.
const maxBotsListed = 40

// bots lists the online characters whose bot state is on, with the kind.
func (d *Deps) bots(args []string) Result {
	if len(args) != 0 {
		return refuse("usage: /bots")
	}
	if d.Bots == nil {
		return refuse("no bot control")
	}
	list := d.Bots.OnlineBots()
	if len(list) == 0 {
		return Result{Text: "no declared bot is in the world"}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d declared bot(s) in the world", len(list))
	if len(list) > maxBotsListed {
		fmt.Fprintf(&b, ", the first %d by name", maxBotsListed)
		list = list[:maxBotsListed]
	}
	for i, x := range list {
		sep := ", "
		if i == 0 {
			sep = ": "
		}
		fmt.Fprintf(&b, "%s%s (%s)", sep, x.Name, x.Kind)
	}
	return Result{Text: b.String()}
}
