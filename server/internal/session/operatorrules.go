package session

// Round 913 (OURS): the operator's blocked skills, items and job kinds, and
// the job limits (internal/settings, operator913.go). Each is read from
// settings.Get() where it is enforced, so a change made through the control
// API applies to the next request, and each refusal is answered -- the
// player is told why, and a client that keeps a queue of its requests
// (net_client.gd's _pending_learns and _attack_targets_in_flight) gets the
// one reply it waits for -- and put in the event feed as rule_refused.
//
// The answers come from the original client's own error dispatcher
// (UI_SILKMALL::FUN_007b8b40, c:0x7b8b40: a category, then the code; READ by
// walking its jump tables for each reply's category):
//
//   - a skill's use: the skill-use reply 0xB070 shows a refusal under
//     category 4 (NetProcessInNavAndSkill::FUN_008a5fd0, c:0x8a63e0
//     FUN_00778190(4, code)). That table has no "this skill cannot be used"
//     message; its one generic refusal is 0x3044 (also 0x3045, 0x3047)
//     UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06 (c:0x7b9b53), "the behaviour is
//     not allowed" (INFERRED the closest fit; the table's other words name a
//     cause -- an unknown skill, a wrong target -- that would mislead).
//   - a skill's learn: the learn reply 0xB0A1 shows a refusal under category
//     5 (NetProcessInInterface::AddLearnedSkill, FUN_00778190(5, code)), and
//     that table words three codes only: 0x3403 strength, 0x3404 intellect,
//     0x340a skill points (c:0x7b9b71). None fits, so OURS: OpenSRO's learn
//     reply carries the refusal's reason and a service line says it.
//   - an item's use: the use-item reply 0xB04C, category 1
//     (Item_OnUseItemResult, c:0x87b687 push 1), 0x183e
//     UIIT_MSG_STRGERR_CANNOT_BE_USED (c:0x7b8ef6), the very code the engine
//     answers for an item whose CanUse is clear; it raises the warning banner
//     as well (c:0x7b8f09 -> 0x7b8ccc, 0x77b580).
//   - a job's join: 0xB0E1, category 0x18 (JobGuild_OnJoinResult,
//     FUN_00778190(0x18, code)), 0x4817
//     UIIT_MSG_INTERACTION_FAIL__REQUESTED_JOB_BLOCKED_BY_QUEST (c:0x7bae79),
//     the table's one refusal that names no cause ("the request cannot be
//     carried out"), with the banner (c:0x7bae8c -> 0x7b9ddd, 0x77b580).
//   - a job suit put on: the item-move reply 0xB034, category 1
//     (NetProcessInInner::FUN_0087f370, FUN_00778190(1, code)), 0x18a3
//     UIIT_MSG_JOBITEM_WEAR_ERR_WEARLIMIT (c:0x7b9440 -> 0x7b966d, the system
//     line), "the job item cannot be worn" -- the code the engine already
//     answers for a suit above the job level (jobsuit.go).
//
// The skill and item answers are their keys on OpenSRO's wire (the reply's
// Error, which the client resolves through its own text table), with the
// code where the reply has one.
//
// Decisions (OURS):
//   - A blocked skill entry blocks its whole skill group: every level, and
//     every step of a chain, whichever level the entry names; to block a
//     skill, name any of its levels. A row with no group blocks itself.
//   - A blocked job kind refuses the join (0x70E1) and putting that kind's
//     suit on; a character already in that job keeps its record.
//   - The job limits count, among the characters in the world in this
//     process, those wearing a suit whose session comes from the same
//     address (the PROXY-v2 real one, round 901) or the same device (round
//     905). A refused suit is never counted; an unknown address or a client
//     without a device id is never limited. Joining a job puts no suit on
//     (docs/protocol/jobs.md), so the join is not limited.
//   - GM accounts are exempt from the job limits (the user's decision): a
//     GM is never refused a suit by them, and a GM's suit is not counted
//     against anyone else from the same address or device. The staff check
//     is the capacity's (the -gm-accounts list, SetStaffGate).
//   - A character that enters the world wearing a suit past a limit, or is
//     past it when the limit is lowered live, keeps its suit and is neither
//     kicked nor stripped: the limit is checked when a suit goes on, and a
//     suit taken off cannot go back on while the limit is reached.
//   - The blocked skills, items and jobs apply to GM accounts too.

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The event feed's codes for round 913's rules.
const (
	RuleCodeBlockedSkill   = "blocked_skill"    // a skill in blocked_skills (its group)
	RuleCodeBlockedItem    = "blocked_item"     // an item in blocked_items
	RuleCodeBlockedJob     = "blocked_job"      // a job kind in blocked_jobs
	RuleCodeJobLimitIP     = "job_limit_ip"     // max_jobs_per_ip reached
	RuleCodeJobLimitDevice = "job_limit_device" // max_jobs_per_device reached
)

// The event feed's actions for them.
const (
	RuleActionSkillUse   = "skill_use"
	RuleActionSkillLearn = "skill_learn"
	RuleActionItemUse    = "item_use"
	RuleActionJobJoin    = "job_join"
	RuleActionJobSuit    = "job_suit"
)

// The answers (READ above).
const (
	// BlockedSkillCode is the skill-use refusal (category 4); the reply's
	// Error is its key.
	BlockedSkillCode uint16 = 0x3044
	BlockedSkillKey         = "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_06"
	// BlockedItemCode is the use-item refusal (category 1).
	BlockedItemCode uint16 = 0x183e
	BlockedItemKey         = "UIIT_MSG_STRGERR_CANNOT_BE_USED"
	// BlockedJobKey is jobs.ErrRequestBlocked's (category 0x18).
	BlockedJobKey = "UIIT_MSG_INTERACTION_FAIL__REQUESTED_JOB_BLOCKED_BY_QUEST"
	// BlockedLearnLine is the learn's refusal (OURS: the client's learn
	// table has no fitting message): the reply's reason and a service line.
	BlockedLearnLine = "This skill cannot be learned on this server."
)

// staffGate reports a GM account (cmd/server: the -gm-accounts list).
var staffGate atomic.Pointer[func(username string) bool]

// SetStaffGate names it; nil: nobody is staff.
func SetStaffGate(allow func(username string) bool) {
	if allow == nil {
		staffGate.Store(nil)
		return
	}
	staffGate.Store(&allow)
}

// staffSession reports a GM account's session.
func staffSession(sess *gateway.Session) bool {
	g := staffGate.Load()
	if g == nil || sess == nil {
		return false
	}
	name, ok := AuthenticatedUsername(sess)
	return ok && (*g)(name)
}

// sessionOrigin is where sess comes from: its address (the login's, which is
// the PROXY-v2 real address behind a proxy) and its device id (round 905).
func sessionOrigin(sess *gateway.Session) (ip string, dev device.ID) {
	if sess == nil {
		return "", device.ID{}
	}
	if id, ok := AuthenticatedAccountID(sess); ok {
		if info, ok := loginOnline.Load().Info(id); ok {
			ip, dev = info.IP, info.Device
		}
	}
	if ip == "" && !sess.Remote() {
		ip = ipOf(sess.RemoteAddr())
	}
	if dev.IsZero() {
		if d, ok := SessionDevice(sess); ok {
			dev = d
		}
	}
	return ip, dev
}

// operatorRefusal is one refusal's event: the rule's code, the action, what
// it named, what the player was shown (a key the client words, or the line
// the server sent) and the limit met.
type operatorRefusal struct {
	code, action string
	subject      string
	subjectID    int64
	key, line    string
	limit        int
}

// publishOperatorRefusal puts r in the feed as rule_refused for the player
// on sess, at most one a character, action and code a minute (round 908's
// rate limit).
func publishOperatorRefusal(sess *gateway.Session, characterID int64, name string, r operatorRefusal) {
	e := playerEvent(events.KindRuleRefused, r.code, sess, loginOnline.Load(), name)
	e.Action, e.Subject, e.SubjectID = r.action, r.subject, r.subjectID
	e.MessageKey, e.Message, e.Limit = r.key, r.line, r.limit
	events.PublishLimited(fmt.Sprintf("rule|%d|%s|%s", characterID, r.action, r.code), e)
}

// skillBlockSet is blocked_skills resolved: the groups and the group-less
// ids it blocks, for one list and one catalog.
type skillBlockSet struct {
	list   settings.List
	epoch  uint64
	groups map[int64]bool
	ids    map[int64]bool
}

// itemBlockSet is blocked_items resolved to item ids.
type itemBlockSet struct {
	list  settings.List
	epoch uint64
	ids   map[int64]bool
}

var (
	skillBlocks atomic.Pointer[skillBlockSet]
	itemBlocks  atomic.Pointer[itemBlockSet]
)

func skillBlocksFor(l settings.List, cat settings.Catalog, epoch uint64) *skillBlockSet {
	if p := skillBlocks.Load(); p != nil && p.list == l && p.epoch == epoch {
		return p
	}
	set := &skillBlockSet{list: l, epoch: epoch, groups: map[int64]bool{}, ids: map[int64]bool{}}
	for _, e := range l.Entries() {
		ref, ok := cat.Skill(e)
		switch {
		case !ok:
		case ref.Group != 0:
			set.groups[ref.Group] = true
		default:
			set.ids[ref.ID] = true
		}
	}
	skillBlocks.Store(set)
	return set
}

func itemBlocksFor(l settings.List, cat settings.Catalog, epoch uint64) *itemBlockSet {
	if p := itemBlocks.Load(); p != nil && p.list == l && p.epoch == epoch {
		return p
	}
	set := &itemBlockSet{list: l, epoch: epoch, ids: map[int64]bool{}}
	for _, e := range l.Entries() {
		if ref, ok := cat.Item(e); ok {
			set.ids[ref.ID] = true
		}
	}
	itemBlocks.Store(set)
	return set
}

// skillBlocked reports whether blocked_skills blocks skill id (its group),
// with the skill's code name for the feed ("" when the table has no row).
// Without a catalog an entry blocks the id it spells.
func skillBlocked(id int64) (code string, blocked bool) {
	l := settings.Get().BlockedSkills
	if l.Len() == 0 {
		return "", false
	}
	key := strconv.FormatInt(id, 10)
	cat, epoch := settings.CatalogNow()
	if cat == nil {
		return "", l.Has(key)
	}
	set := skillBlocksFor(l, cat, epoch)
	ref, ok := cat.Skill(key)
	if !ok {
		return "", set.ids[id]
	}
	if ref.Group != 0 {
		return ref.Code, set.groups[ref.Group]
	}
	return ref.Code, set.ids[id]
}

// itemBlocked reports whether blocked_items blocks item id.
func itemBlocked(id int64) bool {
	l := settings.Get().BlockedItems
	if l.Len() == 0 {
		return false
	}
	cat, epoch := settings.CatalogNow()
	if cat == nil {
		return l.Has(strconv.FormatInt(id, 10))
	}
	return itemBlocksFor(l, cat, epoch).ids[id]
}

// jobKindBlocked reports whether blocked_jobs names kind.
func jobKindBlocked(kind int) bool {
	name := settings.JobName(kind)
	return name != "" && settings.Get().BlockedJobs.Has(name)
}

// refuseBlockedSkillUse answers an OpUseSkill of a blocked skill: the
// skill-use reply with BlockedSkillKey, and the event. It reports whether the
// skill is blocked (the caller has then answered).
func refuseBlockedSkillUse(sess *gateway.Session, me world.Entity, req *UseSkillRequest) (bool, error) {
	code, blocked := skillBlocked(req.SkillID)
	if !blocked {
		return false, nil
	}
	publishOperatorRefusal(sess, me.CharacterID, me.Name, operatorRefusal{code: RuleCodeBlockedSkill, action: RuleActionSkillUse,
		subject: code, subjectID: req.SkillID, key: BlockedSkillKey})
	return true, sess.Send(&proto.Packet{Opcode: OpAttackResult, Data: echoed(req, &AttackResult{Error: BlockedSkillKey}).Encode()})
}

// refuseBlockedLearn answers an OpLearnSkill of a blocked skill: the learn
// reply with BlockedLearnLine as its reason, the line, and the event.
func refuseBlockedLearn(sess *gateway.Session, characterID int64, name string, skillID int64) (bool, error) {
	code, blocked := skillBlocked(skillID)
	if !blocked {
		return false, nil
	}
	serviceLine(sess, BlockedLearnLine)
	publishOperatorRefusal(sess, characterID, name, operatorRefusal{code: RuleCodeBlockedSkill, action: RuleActionSkillLearn,
		subject: code, subjectID: skillID, line: BlockedLearnLine})
	return true, sess.Send(&proto.Packet{Opcode: OpLearnSkillResult, Data: (&LearnSkillResult{Reason: BlockedLearnLine}).Encode()})
}

// refuseBlockedItem answers an OpUseItem of a blocked item: the use-item
// reply 0x183e with its key, and the event.
func refuseBlockedItem(sess *gateway.Session, characterID int64, name string, itemID int64, itemCode string) (bool, error) {
	if !itemBlocked(itemID) {
		return false, nil
	}
	publishOperatorRefusal(sess, characterID, name, operatorRefusal{code: RuleCodeBlockedItem, action: RuleActionItemUse,
		subject: itemCode, subjectID: itemID, key: BlockedItemKey})
	return true, sess.Send(&proto.Packet{Opcode: OpUseItemResult, Data: (&UseItemResult{Error: BlockedItemKey, Code: BlockedItemCode}).Encode()})
}

// refuseBlockedJobJoin is the join's test (0x70E1): a blocked kind is
// refused jobs.ErrRequestBlocked, with the event. The caller sends the
// reply.
func refuseBlockedJobJoin(sess *gateway.Session, me world.Entity, kind jobs.Kind) bool {
	if !jobKindBlocked(int(kind)) {
		return false
	}
	publishOperatorRefusal(sess, me.CharacterID, me.Name, operatorRefusal{code: RuleCodeBlockedJob, action: RuleActionJobJoin,
		subject: settings.JobName(int(kind)), key: BlockedJobKey})
	return true
}

// jobLimitMu keeps two suits finishing at once from both passing a limit
// (finishJobChange holds it from the test to the job state).
var jobLimitMu sync.Mutex

// jobLimitReached is the job limits' test for me putting a suit on: the
// rule's code and the limit when one is reached, "" when the suit may go on.
func jobLimitReached(ctx context.Context, hub *world.Hub, sess *gateway.Session, me world.Entity) (code string, limit int) {
	s := settings.Get()
	if s.MaxJobsPerIP <= 0 && s.MaxJobsPerDevice <= 0 {
		return "", 0
	}
	// GM accounts are exempt (the user's decision).
	if staffSession(sess) {
		return "", 0
	}
	ip, dev := sessionOrigin(sess)
	if s.MaxJobsPerIP <= 0 || ip == "" {
		ip = ""
	}
	if s.MaxJobsPerDevice <= 0 || dev.IsZero() {
		dev = device.ID{}
	}
	if ip == "" && dev.IsZero() {
		return "", 0
	}
	byIP, byDev := 0, 0
	for _, o := range allEntitiesAnywhere(hub) {
		if o.CharacterID == me.CharacterID || o.Session == nil {
			continue
		}
		oip, odev := sessionOrigin(o.Session)
		sameIP := ip != "" && oip == ip
		sameDev := !dev.IsZero() && odev == dev
		if !sameIP && !sameDev {
			continue
		}
		if jobStateNow(ctx, o.CharacterID) == pcspawn.JobStateNone || staffSession(o.Session) {
			continue
		}
		if sameIP {
			byIP++
		}
		if sameDev {
			byDev++
		}
	}
	if ip != "" && byIP >= s.MaxJobsPerIP {
		return RuleCodeJobLimitIP, s.MaxJobsPerIP
	}
	if !dev.IsZero() && byDev >= s.MaxJobsPerDevice {
		return RuleCodeJobLimitDevice, s.MaxJobsPerDevice
	}
	return "", 0
}

// suitOperatorCode is the operator's tests for me putting item (a job suit)
// on, after the engine's own (suitWearCode): a blocked kind, then the job
// limits. Each refusal is 0x18a3 and an event; 0 passes.
func suitOperatorCode(ctx context.Context, hub *world.Hub, sess *gateway.Session, me world.Entity, kind int) uint16 {
	if jobKindBlocked(kind) {
		publishOperatorRefusal(sess, me.CharacterID, me.Name, operatorRefusal{code: RuleCodeBlockedJob, action: RuleActionJobSuit,
			subject: settings.JobName(kind), key: suitErrKeys[suitErrWearLimit]})
		return suitErrWearLimit
	}
	if code, limit := jobLimitReached(ctx, hub, sess, me); code != "" {
		publishOperatorRefusal(sess, me.CharacterID, me.Name, operatorRefusal{code: code, action: RuleActionJobSuit,
			subject: settings.JobName(kind), key: suitErrKeys[suitErrWearLimit], limit: limit})
		return suitErrWearLimit
	}
	return 0
}
