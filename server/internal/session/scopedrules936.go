package session

// Round 936 (OURS): the scoped rules (scopedrules.go) refuse teleports, by
// where the character stands ("where"), where the teleport arrives ("to")
// and the hour ("when", which every rule takes). internal/settings
// rules936.go has the rule's shape; docs/CONTROL_API.md, "Scoped rules".
//
// What each teleport action is, and where it is refused (the request's own
// handler, before anything is spent or moves):
//
//   - teleport_gate: OpTeleportUse at a Dimensional Gate or a teleport NPC
//     (teleport.go), after the link's own restrictions and before the fee;
//   - teleport_walk_in: walking into a dungeon's or cave's teleport zone
//     (walkin.go), after the link's restrictions;
//   - teleport_scroll: the return scroll, the reverse return scroll (every
//     option) and the thief den scroll (scroll.go's begin), before the scroll
//     is spent;
//   - teleport_portal: 0x705A kind 3, a portal into an instance world
//     (gameworlds_run.go's portalEntry), before the world's own entry test;
//   - teleport_recall: a yes to a summon -- a guild master's recall scroll
//     (guildrecall.go) or a party master's recall into an instance world
//     (fgw_recall.go) -- before the move is queued.
//
// "teleport" stands for all five. A destination ("to") is the arrival's
// region (its 16-bit id), the zone label the character is kept under there
// (GET /v1/players' "zone"), whether that region is a town, and for a portal
// or a party recall the instance world's code. A return scroll's
// destination is the character's return point, read when the scroll is
// used. Every check is made when the player asks: a scroll whose cast began
// before a rule's hour arrives when its cast ends.
//
// Not refused, by decision (OURS): the GM console's moves (/tp, /goto,
// /recall and the rest) and the control API's position write -- operator
// tools, not a player's teleport; and the moves a player cannot refuse
// without being stranded -- the return to the return point after death, an
// instance's exit NPC and its expiry, the server's own safety warps. GM
// accounts using a gate, a scroll or a portal are refused as everyone is
// (round 913's and 934's rule).
//
// The answers, each the client's own for the request (READ codes the
// server already sends there):
//
//   - a gate or a walk-in: OpTeleportResult (OpenSRO's own reply, round 576)
//     refused with RuleErrScoped, a code no client table words, and the
//     reason the client shows for a code it does not word (error_text.gd's
//     teleport_line) -- the rule's message, else ScopedTeleportLine;
//   - a scroll: 0x18f5 UIIT_MSG_ITEM_USE_REVERSE_PORTAL_RETRUN_TO_INS
//     "Unable to use that item at this area." (ScrollErrArea, the scroll's
//     own world refusal; category 1), nothing spent, and the rule's message
//     as a service line when it has one;
//   - a portal: 0xB05A {2, RuleErrScoped} and a service line (category 0xd
//     words no such code);
//   - a guild recall: 0xB031 {2, 0x18c1}, the answer's own refusal
//     (UIIT_MSG_GUILD_RECALL_ERROR), and a service line; a party recall:
//     0xB51C {2, RuleErrScoped} and a service line.
//
// With no rule every check returns before it resolves anything: no
// destination is computed, no store read.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// scopedClock is the clock a rule's "when" is read on: the server's local
// time (a test seam).
var scopedClock = time.Now

// The teleport refusals' words (OURS) and keys.
const (
	// ScopedTeleportLine is the line a refused teleport shows when its rule
	// has no message.
	ScopedTeleportLine = "That teleport is not allowed."
	// ScopedScrollKey is ScrollErrArea's (0x18f5) text key.
	ScopedScrollKey = "UIIT_MSG_ITEM_USE_REVERSE_PORTAL_RETRUN_TO_INS"
	// ScopedGuildRecallKey is recallErrInstance's (0x18c1) text key.
	ScopedGuildRecallKey = "UIIT_MSG_GUILD_RECALL_ERROR"
	// The subjects of a recall's event.
	ScopedGuildRecallSubject = "guild_recall"
	ScopedPartyRecallSubject = "party_recall"
)

// compile936 fills a compiled rule's round-936 parts: its window and its
// destination sets.
func (c *compiledRule) compile936() {
	r := c.rule
	c.hasWhen = r.When != nil
	c.when = settings.CompileWhen(r.When)
	if r.To == nil {
		return
	}
	c.to = r.To
	c.toRegions, c.toZones, c.toWorlds = map[int]bool{}, map[string]bool{}, map[string]bool{}
	for _, id := range r.To.Regions {
		c.toRegions[id] = true
	}
	for _, z := range r.To.Zones {
		c.toZones[z] = true
	}
	for _, w := range r.To.Worlds {
		c.toWorlds[w] = true
	}
}

// whenAt reports whether the rule's "when" holds at t (always without one).
func (c *compiledRule) whenAt(t time.Time) bool {
	return !c.hasWhen || c.when.Holds(t)
}

// ruleDest is a teleport's destination as a rule's "to" reads it.
type ruleDest struct {
	// zone is the label the character is kept under on arrival (the hub
	// bucket); region the 16-bit region id (hasRegion false when none);
	// local the region-local point; world the instance world's code ("" in
	// the open world).
	zone      string
	region    int
	hasRegion bool
	local     *worldmap.Local
	world     string
}

// destAt is the destination of a warp to pos in hub bucket `bucket`, named
// in frame (warpVia's arguments).
func destAt(bucket, frame string, pos world.Position) ruleDest {
	d := ruleDest{zone: bucket}
	if l, ok := worldmap.LocalOf(bucket, frame, pos.X, pos.Y, pos.Z); ok {
		d.region, d.hasRegion, d.local = l.Region&0xFFFF, true, &l
	}
	return d
}

// destInWorld is an instance world's entry, by the world's code.
func destInWorld(code string) ruleDest {
	return ruleDest{world: strings.ToUpper(strings.TrimSpace(code))}
}

// event is the destination as the event's "destination".
func (d ruleDest) event() *events.Destination {
	out := &events.Destination{Zone: d.zone, World: d.world, Local: d.local}
	if d.hasRegion {
		out.Region = d.region
	}
	return out
}

// townRegion reports whether 16-bit region id is a town by the town table,
// and whether there is a table at all.
func townRegion(id int) (in, known bool) {
	t := safeRegions.Load()
	if t == nil {
		return false, false
	}
	if id >= worldmap.DungeonFlag {
		id -= 0x10000 // the table keeps a dungeon's id as a signed short
	}
	_, in = t.SafeAt(id)
	return in, true
}

// toHolds reports whether every destination scope of the rule holds for d
// (true for a rule without one).
func (c *compiledRule) toHolds(d ruleDest) bool {
	t := c.to
	if t == nil {
		return true
	}
	if len(c.toRegions) > 0 && (!d.hasRegion || !c.toRegions[d.region]) {
		return false
	}
	if len(c.toZones) > 0 && (d.zone == "" || !c.toZones[strings.ToLower(d.zone)]) {
		return false
	}
	if len(c.toWorlds) > 0 && (d.world == "" || !c.toWorlds[d.world]) {
		return false
	}
	if t.Town != nil {
		if !d.hasRegion {
			return false
		}
		in, known := townRegion(d.region)
		if !known || in != *t.Town {
			return false
		}
	}
	return true
}

// refusesTeleport reports whether the rule names teleport kind (or every
// teleport).
func (c *compiledRule) refusesTeleport(kind string) bool {
	return c.actions[settings.RuleActionTeleport] || c.actions[kind]
}

// scopedTeleport is the first rule refusing a teleport of kind by me to d:
// it names the kind, its "to" holds for d, and its "where" and "when" hold
// for me now.
func scopedTeleport(ctx context.Context, kind string, me world.Entity, d ruleDest) (scopedMatch, bool) {
	rules := scopedRulesNow()
	for _, r := range rules {
		if !r.refusesTeleport(kind) || !r.toHolds(d) {
			continue
		}
		if r.holds(ctx, me) {
			return scopedMatch{rule: r, at: me}, true
		}
	}
	return scopedMatch{}, false
}

// scopedTeleportRefusal checks a teleport of kind by me to the destination
// dest() resolves; dest runs only when a rule exists, so a server without
// rules computes none. On a refusal it publishes the rule_refused event
// (action kind, the subject, the client's key, the destination), sends the
// line as a service line when tell is set, and returns the line. The line
// is the rule's message; without one it is ScopedTeleportLine when key is ""
// (a reply the client shows no words of its own for), else none (the
// client words key itself).
func scopedTeleportRefusal(ctx context.Context, sess *gateway.Session, me world.Entity, kind, subject string, subjectID int64,
	dest func() (ruleDest, bool), key string, tell bool) (string, bool) {
	if scopedRulesNow() == nil {
		return "", false
	}
	d, ok := dest()
	if !ok {
		return "", false
	}
	m, ok := scopedTeleport(ctx, kind, me, d)
	if !ok {
		return "", false
	}
	line := m.rule.rule.Message
	if line == "" && key == "" {
		line = ScopedTeleportLine
	}
	if tell && line != "" && sess != nil {
		serviceLine(sess, line)
	}
	publishScoped(sess, me, m, kind, subject, subjectID, key, line, d.event())
	return line, true
}

// publishScoped puts a scoped rule's rule_refused event in the feed (see
// refuseScoped), with a teleport's destination when it has one.
func publishScoped(sess *gateway.Session, me world.Entity, m scopedMatch, action, subject string, subjectID int64,
	key, line string, dest *events.Destination) {
	e := playerEvent(events.KindRuleRefused, RuleCodeScoped, sess, loginOnline.Load(), me.Name)
	e.Rule, e.Action, e.MessageKey, e.Message = m.rule.rule.ID, action, key, line
	e.Subject, e.SubjectID = subject, subjectID
	if m.other && subject == "" {
		e.Subject = m.at.Name
	}
	pos := rulePos(m.at)
	e.SetPos(m.at.Zone, regionIDAt(m.at.Zone, pos.X, pos.Z), pos.X, pos.Z)
	e.Local = eventLocal(entityHub(m.at), m.at.Zone, pos.X, pos.Y, pos.Z, true)
	e.Destination = dest
	events.PublishLimited(fmt.Sprintf("rule|%d|%s|%s|%s", me.CharacterID, action, RuleCodeScoped, m.rule.rule.ID), e)
}
