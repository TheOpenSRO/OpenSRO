package gm

// Round 840, lane B: the chat and trade bans in the GM console, beside
// round 788's /block (accounts.go), and the quest block's test tool.
//
// Retail sets both bans from the operator console (the SMC's punishment
// plugin: "block p2p trade" 3, "block chat" 4), never in game; the account
// side then tells the game server, which keeps them in the player's two
// restriction slots (session/restriction.go). OURS, as /block is: /chatban,
// /tradeban, /unchatban and /untradeban store and end the same punishment
// records (account.PunishChat / PunishTrade, account_punishments) and drop
// the session layer's cached slots so the next chat line or trade sees them.
// Unlike /block they are not refused for a GM's account: /block's rule
// guards against a GM locking a GM out, and neither ban locks anyone out.

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
)

// RestrictionControl is the session layer's hold on the restriction slots
// and the quest block (round 840).
type RestrictionControl interface {
	// RestrictionsChanged drops accountID's cached chat and trade bans, so
	// the next check reads the store.
	RestrictionsChanged(accountID int64)
	// QuestBlock ORs mask into (clear: releases mask from) the quest block
	// of the in-world character named name; it returns the block after, and
	// the name as the world holds it.
	QuestBlock(name string, mask uint32, clear bool) (block uint32, who string, ok bool)
}

// banKind is one of the two bans the console sets.
type banKind struct {
	typ   account.PunishmentType
	cmd   string // the set command, without the slash
	what  string // "chat-banned" / "trade-banned"
	guide string // the default reason
	// on and off are the event feed's kinds for setting and lifting it
	// (round 908).
	on, off string
}

var (
	chatBan = banKind{typ: account.PunishChat, cmd: "chatban", what: "chat-banned", guide: "Chat restricted by a game master.",
		on: events.KindMuted, off: events.KindUnmuted}
	tradeBan = banKind{typ: account.PunishTrade, cmd: "tradeban", what: "trade-banned", guide: "Trading restricted by a game master.",
		on: events.KindTradeBanned, off: events.KindTradeUnbanned}
)

// restrict puts a chat or trade ban on an account: a punishment of k's type
// from now for the duration, the reason, executor the GM's account. Refused
// for an account already under that ban (the SMC's "user already blocked").
func (d *Deps) restrict(ctx context.Context, actor Actor, line string, args []string, k banKind) Result {
	usage := fmt.Sprintf("usage: /%s <character|@account> <30m|12h|7d|forever> [reason...]", k.cmd)
	if len(args) < 2 {
		return refuse(usage)
	}
	dur, infinite, ok := parseBlockDuration(args[1])
	if !ok {
		return refuse(usage + fmt.Sprintf(" (a number of m, h or d up to %dd, or forever)", maxBlockDays))
	}
	res, _ := d.restrictAs(ctx, consoleExecutor(actor, k.cmd), args[0], lengthOf(dur, infinite), restAfter(line, 3), k)
	return res
}

// ChatBan is /chatban's rule, the console's and the control API's mute
// (round 906): a type-4 punishment on the account name names from now for l.
// Refused for an account already chat-banned.
func (d *Deps) ChatBan(ctx context.Context, ex Executor, name string, l Length, reason string) (Result, account.Punishment) {
	return d.restrictAs(ctx, ex, name, l, reason, chatBan)
}

// ChatUnban is /unchatban's rule (round 906: the control API's unmute); ex
// is who, for the event feed (round 908).
func (d *Deps) ChatUnban(ctx context.Context, ex Executor, name string) Result {
	return d.unrestrictName(ctx, ex, name, chatBan)
}

// restrictAs puts k's ban on the account name names, for ex.
func (d *Deps) restrictAs(ctx context.Context, ex Executor, name string, l Length, guide string, k banKind) (Result, account.Punishment) {
	if err := LengthOK(l); err != nil {
		return refuse(err.Error()), account.Punishment{}
	}
	t, errText := d.resolve(ctx, name)
	if errText != "" {
		return refuse(errText), account.Punishment{}
	}
	now := d.now()
	active, err := d.Punishments.ActivePunishments(ctx, t.acc.ID, now)
	if err != nil {
		return refuse("could not read the account's punishments: " + err.Error()), account.Punishment{}
	}
	for _, p := range active {
		if p.Type == k.typ {
			return refuse(fmt.Sprintf("%s is already %s %s (#%d); /un%s it first", t, k.what, untilText(p), p.Serial, k.cmd)), account.Punishment{}
		}
	}
	guide = cutGuide(strings.TrimSpace(guide))
	if guide == "" {
		guide = k.guide
	}
	p := account.Punishment{
		AccountID: t.acc.ID, Type: k.typ, Executor: ex.Name, Guide: guide,
		Description: ex.Note, BeginAt: now, EndAt: endOf(now, l),
	}
	p, err = d.Punishments.AddPunishment(ctx, p)
	if err != nil {
		return refuse("could not store the ban: " + err.Error()), account.Punishment{}
	}
	if d.Restrictions != nil {
		d.Restrictions.RestrictionsChanged(t.acc.ID)
	}
	events.Publish(punishmentEvent(k.on, t, p, ex))
	return Result{Text: fmt.Sprintf("%s %s %s (#%d): %s", k.what, t, untilText(p), p.Serial, guide)}, p
}

// unrestrict ends an account's active bans of k's type. Nothing active:
// refused (the SMC's "[[NOT Blocked Currently]]").
func (d *Deps) unrestrict(ctx context.Context, actor Actor, args []string, k banKind) Result {
	if len(args) != 1 {
		return refuse(fmt.Sprintf("usage: /un%s <character|@account>", k.cmd))
	}
	return d.unrestrictName(ctx, consoleExecutor(actor, "un"+k.cmd), args[0], k)
}

func (d *Deps) unrestrictName(ctx context.Context, ex Executor, name string, k banKind) Result {
	t, errText := d.resolve(ctx, name)
	if errText != "" {
		return refuse(errText)
	}
	n, err := d.Punishments.EndPunishments(ctx, t.acc.ID, d.now(), k.typ)
	if err != nil {
		return refuse("could not end the ban: " + err.Error())
	}
	if d.Restrictions != nil {
		d.Restrictions.RestrictionsChanged(t.acc.ID)
	}
	if n == 0 {
		return refuse(fmt.Sprintf("%s is not %s", t, k.what))
	}
	events.Publish(liftEvent(k.off, t, ex))
	return Result{Text: fmt.Sprintf("%s is no longer %s (%d ended)", t, k.what, n)}
}

// questBlock sets or clears an in-world character's quest block (OURS, a
// test tool: retail's quests set it, and none sets the stall's 0x200 --
// session/restriction.go). /questblock <character> <mask>|clear [mask].
func (d *Deps) questBlock(args []string) Result {
	const usage = "usage: /questblock <character> <mask, e.g. 0x200 (the stall)> | /questblock <character> clear [mask]"
	if d.Restrictions == nil {
		return refuse("no quest block control")
	}
	if len(args) < 2 || len(args) > 3 {
		return refuse(usage)
	}
	clear := strings.EqualFold(args[1], "clear")
	maskText := args[1]
	if clear {
		maskText = "0xffffffff"
		if len(args) == 3 {
			maskText = args[2]
		}
	} else if len(args) != 2 {
		return refuse(usage)
	}
	mask, err := strconv.ParseUint(maskText, 0, 32)
	if err != nil || mask == 0 {
		return refuse(usage)
	}
	block, who, ok := d.Restrictions.QuestBlock(args[0], uint32(mask), clear)
	if !ok {
		return refuse("no character named " + args[0] + " is in the world")
	}
	verb := "set"
	if clear {
		verb = "released"
	}
	return Result{Text: fmt.Sprintf("%s 0x%x on %s's quest block: now 0x%x", verb, mask, who, block)}
}
