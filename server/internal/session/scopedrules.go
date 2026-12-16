package session

// Round 934 (OURS): the operator's scoped rules (internal/settings
// rules934.go, docs/CONTROL_API.md "Scoped rules"). A rule refuses skills,
// items or actions only where its scope holds for the character: its region,
// its zone, the instance world it is in, a town or not, a job suit or not.
// Each check reads settings.Get() where the refused thing is asked for, so a
// change made through the control API applies to the next request; with no
// rule (the default) every check returns at once and nothing changes.
//
// The answers are the ones the client already words (READ, the client's
// error dispatcher c:0x7b8b40, a category and then the code):
//
//   - a skill: round 913's skill-use refusal, 0x3044
//     UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06 "The behavior is not allowed."
//     (category 4, c:0x7b9b53; the fit INFERRED, operatorrules.go);
//   - an item: round 913's 0x183e UIIT_MSG_STRGERR_CANNOT_BE_USED (category
//     1, c:0x7b8ef6, a banner and a line);
//   - an exchange (0xB081) and a trade at a specialty shop (the item move's
//     0xB034): 0x181f UIIT_MSG_STRGERR_CANNOT_DEAL_NORMALCY "The trade cannot
//     be made normally." Both replies are shown under category 1 (the
//     exchange: docs/protocol/exchange.md, the category-1 entry c:0x7b8c82;
//     the item move: NetProcessInInner FUN_0087f370 -> FUN_00778190(1, code),
//     round 913). The fit INFERRED: the table's one refusal of a trade that
//     names no cause;
//   - a party (0xB060, 0xB062, 0xB069, 0xB06D, the party category 2, table
//     c:0x7bb7dc for 0x2c07..0x2c29): 0x2c0c UIIT_MSG_PARTYERR_CREATE_PARTY_
//     REFUSED "The request for the party denied." (INFERRED the closest: the
//     table's other words name a cause -- a level, a full party);
//   - a player fight: 0x3025 UIIT_MSG_SKILL_USE_FAIL_PK_PROHIBITED_IN_THIS_
//     SERVER "PK is disallowed on the current server." (category 4, table
//     c:0x7bb868; the engine's own answer when murder is off, jobs.AttackCode);
//   - a stall (0xB0B1, 0xB0B3, category 10): no code of that table fits (each
//     names a cause: riding, a murderer, a closed shop), so round 904's way,
//     OURS: the reply carries RuleErrScoped, which no client table words, and
//     a service line says why.
//
// A rule's message, when it has one, is also sent as a service line (OURS),
// and replaces the stall's default line.
//
// Decisions (OURS):
//   - GM accounts are not exempt, as round 913's blocked lists are not.
//   - A skill entry stands for its whole skill group, as in blocked_skills.
//     Scoped rules refuse a skill's use only; learning is blocked_skills'.
//   - Two-sided actions (an exchange, a party's formation and invitation, a
//     fight) are refused when the scope holds for either side: the one who
//     asks is answered, and the event names the place that matched (and the
//     other character as its subject when it was the other's).
//   - "town" needs the town table (-regions-csv); without it a rule with a
//     town scope never holds.
//   - Where a character stands is its position now (the mover's point while
//     it walks).

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// RuleCodeScoped is the feed's code for a scoped rule's refusal; the event's
// rule is the rule's id.
const RuleCodeScoped = "scoped_rule"

// The answers (READ above).
const (
	// RuleErrScoped is the OURS code of a refusal no client table words (a
	// stall's): the reply shows nothing, the service line says why.
	RuleErrScoped uint16 = 0xf934

	ScopedExchangeCode = ExchangeErrState // 0x181f
	ScopedExchangeKey  = "UIIT_MSG_STRGERR_CANNOT_DEAL_NORMALCY"
	ScopedTradeCode    = ExchangeErrState
	ScopedTradeKey     = ScopedExchangeKey
	ScopedPartyCode    = party.CodeCreateRefused // 0x2c0c
	ScopedPartyKey     = "UIIT_MSG_PARTYERR_CREATE_PARTY_REFUSED"
	ScopedPKKey        = "UIIT_MSG_SKILL_USE_FAIL_PK_PROHIBITED_IN_THIS_SERVER"

	// The stall's lines (OURS) when the rule has no message.
	ScopedStallOpenLine  = "You cannot open a stall here."
	ScopedStallEnterLine = "You cannot visit a stall here."
)

// compiledRule is one rule with its entries resolved: the skill groups and
// group-less skill ids, the item ids, and its scopes as sets.
type compiledRule struct {
	rule        settings.Rule
	skillGroups map[int64]bool
	skillIDs    map[int64]bool
	items       map[int64]bool
	actions     map[string]bool
	regions     map[int]bool
	zones       map[string]bool
	worlds      map[string]bool
}

type compiledRules struct {
	text  string
	epoch uint64
	list  []*compiledRule
}

var scopedCache atomic.Pointer[compiledRules]

// scopedRulesNow is the live rules, resolved against the catalog; nil when
// there are none. Without a catalog a skill or item entry stands for the id
// it spells.
func scopedRulesNow() []*compiledRule {
	rs := settings.Get().Rules
	if rs.Len() == 0 {
		return nil
	}
	cat, epoch := settings.CatalogNow()
	if p := scopedCache.Load(); p != nil && p.text == rs.String() && p.epoch == epoch {
		return p.list
	}
	c := &compiledRules{text: rs.String(), epoch: epoch}
	for _, r := range rs.List() {
		cr := &compiledRule{rule: r, skillGroups: map[int64]bool{}, skillIDs: map[int64]bool{}, items: map[int64]bool{},
			actions: map[string]bool{}, regions: map[int]bool{}, zones: map[string]bool{}, worlds: map[string]bool{}}
		for _, e := range r.What.Skills {
			if cat == nil {
				if id, err := strconv.ParseInt(e, 10, 64); err == nil {
					cr.skillIDs[id] = true
				}
				continue
			}
			ref, ok := cat.Skill(e)
			switch {
			case !ok:
			case ref.Group != 0:
				cr.skillGroups[ref.Group] = true
			default:
				cr.skillIDs[ref.ID] = true
			}
		}
		for _, e := range r.What.Items {
			if cat == nil {
				if id, err := strconv.ParseInt(e, 10, 64); err == nil {
					cr.items[id] = true
				}
				continue
			}
			if ref, ok := cat.Item(e); ok {
				cr.items[ref.ID] = true
			}
		}
		for _, a := range r.What.Actions {
			cr.actions[a] = true
		}
		for _, id := range r.Where.Regions {
			cr.regions[id] = true
		}
		for _, z := range r.Where.Zones {
			cr.zones[z] = true
		}
		for _, w := range r.Where.Worlds {
			cr.worlds[w] = true
		}
		c.list = append(c.list, cr)
	}
	scopedCache.Store(c)
	return c.list
}

// refusesSkill reports whether the rule names skill id (of group, 0 for a
// row with none).
func (c *compiledRule) refusesSkill(id, group int64) bool {
	if group != 0 {
		return c.skillGroups[group]
	}
	return c.skillIDs[id]
}

// rulePos is where e stands now: its mover's point while it walks.
func rulePos(e world.Entity) world.Position {
	if e.Move != nil {
		if p, _ := e.Move.At(time.Now()); p != (world.Position{}) {
			return p
		}
	}
	return e.Pos
}

// entityHub is the hub e's session is in, nil for none.
func entityHub(e world.Entity) *world.Hub {
	if e.Session == nil {
		return nil
	}
	return sessionHub(e.Session)
}

// holds reports whether every scope of the rule holds for e where it stands.
func (c *compiledRule) holds(ctx context.Context, e world.Entity) bool {
	w := c.rule.Where
	pos := rulePos(e)
	if len(c.regions) > 0 {
		l, ok := worldmap.LocalOf(e.Zone, "", pos.X, pos.Y, pos.Z)
		if !ok || !c.regions[l.Region&0xFFFF] {
			return false
		}
	}
	if len(c.zones) > 0 && !c.zones[strings.ToLower(e.Zone)] {
		return false
	}
	if len(c.worlds) > 0 {
		inst := instanceOf(entityHub(e))
		if inst == nil || inst.Ref == nil || !c.worlds[strings.ToUpper(inst.Ref.Code)] {
			return false
		}
	}
	if w.Town != nil {
		if safeRegions.Load() == nil {
			return false
		}
		_, in := safeRegionAt(e.Zone, pos.X, pos.Z)
		if in != *w.Town {
			return false
		}
	}
	if w.JobMode != nil && inJobMode(ctx, e.CharacterID) != *w.JobMode {
		return false
	}
	return true
}

// scopedMatch is the rule that refuses and the character whose place made
// its scope hold (other: not the one who asked).
type scopedMatch struct {
	rule  *compiledRule
	at    world.Entity
	other bool
}

// firstScopedRule is the first rule that refuses (refuses) and whose scope
// holds for one of who, the asker first.
func firstScopedRule(ctx context.Context, refuses func(*compiledRule) bool, who ...world.Entity) (scopedMatch, bool) {
	rules := scopedRulesNow()
	if rules == nil {
		return scopedMatch{}, false
	}
	for _, r := range rules {
		if !refuses(r) {
			continue
		}
		for i, e := range who {
			if r.holds(ctx, e) {
				return scopedMatch{rule: r, at: e, other: i > 0}, true
			}
		}
	}
	return scopedMatch{}, false
}

// scopedAction is the rule refusing action (settings.RuleAction*) where any
// of who stands, the asker first.
func scopedAction(ctx context.Context, action string, who ...world.Entity) (scopedMatch, bool) {
	return firstScopedRule(ctx, func(r *compiledRule) bool { return r.actions[action] }, who...)
}

// refuseScoped tells the player on sess why (the rule's message, else line;
// none when both are "") and puts a rule_refused event in the feed: the
// rule's id, the action, the subject, the client's key shown and the place
// that matched. At most one a character, action and rule a minute (round
// 908's rate limit). The caller sends its own reply.
func refuseScoped(sess *gateway.Session, me world.Entity, m scopedMatch, action, subject string, subjectID int64, key, line string) {
	if msg := m.rule.rule.Message; msg != "" {
		line = msg
	}
	if line != "" && sess != nil {
		serviceLine(sess, line)
	}
	e := playerEvent(events.KindRuleRefused, RuleCodeScoped, sess, loginOnline.Load(), me.Name)
	e.Rule, e.Action, e.MessageKey, e.Message = m.rule.rule.ID, action, key, line
	e.Subject, e.SubjectID = subject, subjectID
	if m.other && subject == "" {
		e.Subject = m.at.Name
	}
	pos := rulePos(m.at)
	e.SetPos(m.at.Zone, regionIDAt(m.at.Zone, pos.X, pos.Z), pos.X, pos.Z)
	e.Local = eventLocal(entityHub(m.at), m.at.Zone, pos.X, pos.Y, pos.Z, true)
	events.PublishLimited(fmt.Sprintf("rule|%d|%s|%s|%s", me.CharacterID, action, RuleCodeScoped, m.rule.rule.ID), e)
}

// skillRefOf is skill id's code name and group from the catalog ("" and 0
// without one).
func skillRefOf(id int64) (code string, group int64) {
	cat, _ := settings.CatalogNow()
	if cat == nil {
		return "", 0
	}
	if ref, ok := cat.Skill(strconv.FormatInt(id, 10)); ok {
		return ref.Code, ref.Group
	}
	return "", 0
}

// refuseScopedSkillUse answers an OpUseSkill of a skill a rule refuses where
// me stands: round 913's skill-use refusal, and the event. It reports
// whether it refused (the caller has then answered).
func refuseScopedSkillUse(ctx context.Context, sess *gateway.Session, me world.Entity, req *UseSkillRequest) (bool, error) {
	if scopedRulesNow() == nil {
		return false, nil
	}
	code, group := skillRefOf(req.SkillID)
	m, ok := firstScopedRule(ctx, func(r *compiledRule) bool { return r.refusesSkill(req.SkillID, group) }, me)
	if !ok {
		return false, nil
	}
	refuseScoped(sess, me, m, RuleActionSkillUse, code, req.SkillID, BlockedSkillKey, "")
	return true, sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: echoed(req, &AttackResult{Error: BlockedSkillKey}).Encode()})
}

// refuseScopedItem answers an OpUseItem of an item a rule refuses where me
// stands: 0x183e with its key, and the event.
func refuseScopedItem(ctx context.Context, sess *gateway.Session, me world.Entity, itemID int64, itemCode string) (bool, error) {
	m, ok := firstScopedRule(ctx, func(r *compiledRule) bool { return r.items[itemID] }, me)
	if !ok {
		return false, nil
	}
	refuseScoped(sess, me, m, RuleActionItemUse, itemCode, itemID, BlockedItemKey, "")
	return true, sess.Send(&proto.Packet{Opcode: OpUseItemResult, Data: (&UseItemResult{Error: BlockedItemKey, Code: BlockedItemCode}).Encode()})
}

// refuseScopedAction is the test of a plain action: the rule refusing it
// where any of who stands (the asker first), the player told and the event
// published. It reports whether it refused; the caller sends its reply.
func refuseScopedAction(ctx context.Context, sess *gateway.Session, action, key, line string, who ...world.Entity) bool {
	if len(who) == 0 {
		return false
	}
	m, ok := scopedAction(ctx, action, who...)
	if !ok {
		return false
	}
	refuseScoped(sess, who[0], m, action, "", 0, key, line)
	return true
}
