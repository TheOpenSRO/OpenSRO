package session

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The quest runtime (round 785): the real catalogue (internal/quest), each
// character's log, the NPC talk pages, the kill and drop credit, the rewards
// and the marks. docs/protocol/quests.md has the messages and the flow.
//
// The flow, READ from the client (quests.md "Messages") and the server
// script (quest.Apply):
//
//	0x7046 {npc, 2}   -> 0xB046 ok, then 0x30D4 list page: the NPC's greeting
//	                     and one line per quest it offers or is part of
//	0x70D4 {5+i}      -> an offer: 0x30D4 yes/no with the quest's request text
//	0x70D4 {2}        -> accepted: 0x30D5 add, items handed over, 0x30D4 the
//	                     accept text; {3}: the deny text
//	0x70D4 {5+i}      -> a quest under way here: its delivery or dialogue is
//	                     settled, or, done, 0x3514 opens the reward window
//	0x7515 {quest}    -> paid: gold, EXP, skill EXP, SP, items; 0x30D5 drop;
//	                     0xB515 {1}
//	0x70D9 {quest}    -> given up: 0xB0D9 {1, id}, 0x30D5 remove
//
// Kills count and drop quest items in announceKill (combat.go), for the
// killer.

// QuestItems is the item table lookups the runtime needs.
type QuestItems interface {
	GetItem(ctx context.Context, id int64) (*refdata.Item, error)
	GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
}

// QuestDeps are the stores the runtime pays and reads through.
type QuestDeps struct {
	Store  quest.Store
	Chars  character.Store
	Inv    inventory.Store
	Items  QuestItems
	Skills skill.Store
	Hub    *world.Hub
	// Parties answers a party-only quest's check (DivideType 1); nil: no
	// party anywhere.
	Parties *party.Hub
	MP      *mana.Tracker
	Logger  *slog.Logger
	// Roll answers a gather mission's drop roll (rate in percent); nil uses
	// math/rand.
	Roll func(rate float64) bool
	// Monsters is the monsters' hub, for the quests that take or call one,
	// and Specs what a called one is, by its code (round 1035; nil: such an
	// item is refused).
	Monsters *combat.Hub
	Specs    func(code string) *combat.MinionSpec
	// Intn answers the engine's rand() % n; nil uses math/rand.
	Intn func(n int) int
}

type questLog struct {
	mu  sync.Mutex
	log quest.Log
	// wmu serialises the character's store writes (round 785 review): each
	// write takes it, then reads the state as it is at that moment, so a
	// slow earlier write never lands over a newer one. Lock order: wmu
	// before mu, never the other way.
	wmu sync.Mutex
}

type talkEntry struct {
	questID int64
	offer   bool
}

const (
	talkList = iota
	talkAsk
	talkDone
	talkReward
	talkRefill   // the NPC offers a rule's item again (questrules.go)
	talkPages    // a RuleTalk's conversation
	talkDrinks   // the innkeeper's game
	talkBook     // and its bargain
	talkWorld    // the line into a quest's own world (questworld.go)
	talkExchange // which price of a RuleExchange (questold.go)
	talkRelay    // a RuleRelay NPC's pages
)

type questTalk struct {
	// characterID is the character the talk was opened for: a talk is never
	// answered for another (a character switch on the session).
	characterID int64
	npc         string
	entity      uint32
	stage       int
	list        []talkEntry
	pending     int64
	// notice is the quest notice its OK sends before the talk ends: the
	// quest's BASIC_MENUSTRING_MIDDLE_ACHIEVED after its AT_ACCEPT page
	// (s:0x920110, the response branch for a quest under way at state 2).
	notice string
	// wait marks a RuleWait quest taken the waiting way.
	wait bool
	// page is a RuleTalk's page; game the innkeeper's.
	page int
	game drinksGame
}

type questRuntime struct {
	rules questRules
	cat   *quest.Catalog
	deps  QuestDeps

	mu    sync.Mutex
	logs  map[int64]*questLog
	talks map[uint64]*questTalk
	marks map[uint64]map[uint32]byte // session -> NPC uid -> mark sent
	// markLevel is the level the session's marks were last worked out for:
	// a level-up opens new quests, so a kill by a character whose level
	// moved refreshes them.
	markLevel map[uint64]int

	npcOnce  sync.Once
	npcByCod map[string][]npcspawn.Record
}

var questRT atomic.Pointer[questRuntime]

// InstallQuests installs the quest runtime with cat (nil uninstalls it).
func InstallQuests(cat *quest.Catalog, d QuestDeps) {
	if cat == nil {
		questRT.Store(nil)
		return
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	questRT.Store(&questRuntime{cat: cat, deps: d, logs: map[int64]*questLog{}, talks: map[uint64]*questTalk{},
		marks: map[uint64]map[uint32]byte{}, markLevel: map[uint64]int{}})
}

func (rt *questRuntime) roll(rate float64) bool {
	if rt.deps.Roll != nil {
		return rt.deps.Roll(rate)
	}
	return rand.Float64()*100 < rate
}

// logOf returns characterID's log, loading it from the store once.
func (rt *questRuntime) logOf(ctx context.Context, characterID int64) (*questLog, error) {
	rt.mu.Lock()
	l, ok := rt.logs[characterID]
	rt.mu.Unlock()
	if ok {
		return l, nil
	}
	states, err := rt.deps.Store.States(ctx, characterID)
	if err != nil {
		return nil, err
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	if l, ok := rt.logs[characterID]; ok {
		return l, nil
	}
	l = &questLog{log: quest.NewLog(states)}
	rt.logs[characterID] = l
	return l, nil
}

// ForgetQuestSession drops a session's talk and mark state (its disconnect).
func ForgetQuestSession(sessionID uint64) {
	rt := questRT.Load()
	if rt == nil {
		return
	}
	rt.mu.Lock()
	delete(rt.talks, sessionID)
	delete(rt.marks, sessionID)
	delete(rt.markLevel, sessionID)
	rt.mu.Unlock()
}

// forgetQuestTalk drops the session's open quest talk (round 785 review): a
// teleport, a character entering the world on the session, or the NPC
// talk's end (0x704B). keepReward keeps a talk at its reward window, which
// the client keeps open past the talk box's close (OURS; the reward is
// still measured against the NPC when it is taken).
func forgetQuestTalk(sessionID uint64, keepReward bool) {
	rt := questRT.Load()
	if rt == nil {
		return
	}
	rt.mu.Lock()
	if t := rt.talks[sessionID]; t != nil && !(keepReward && t.stage == talkReward) {
		delete(rt.talks, sessionID)
	}
	rt.mu.Unlock()
}

// forgetQuestLog drops a character's cached log once it is out of the world
// (round 785 review: rt.logs grew by one entry per character ever seen). A
// write still running holds the log's own pointer and finishes; the next
// login reads the store again.
func forgetQuestLog(characterID int64) {
	rt := questRT.Load()
	if rt == nil {
		return
	}
	rt.mu.Lock()
	ql := rt.logs[characterID]
	rt.mu.Unlock()
	if ql == nil {
		return
	}
	// The writes in flight land first, so a login that reads the store
	// next finds them.
	ql.wmu.Lock()
	rt.mu.Lock()
	if rt.logs[characterID] == ql {
		delete(rt.logs, characterID)
	}
	rt.mu.Unlock()
	ql.wmu.Unlock()
}

// npcs returns the NPC records of code (all placements' unique ids).
func (rt *questRuntime) npcs(code string) []npcspawn.Record {
	rt.npcOnce.Do(func() {
		rt.npcByCod = map[string][]npcspawn.Record{}
		w := npcWorldRuntime.Load()
		if w == nil {
			return
		}
		seen := map[uint32]bool{}
		uids := make([]uint32, 0, len(w.byUID))
		for uid := range w.byUID {
			uids = append(uids, uid)
		}
		sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
		for _, uid := range uids {
			for _, pl := range w.byUID[uid] {
				if pl.npc == nil || seen[uid] {
					continue
				}
				seen[uid] = true
				rt.npcByCod[pl.npc.Code] = append(rt.npcByCod[pl.npc.Code], pl.npc.Record)
			}
		}
	})
	return rt.npcByCod[code]
}

func (rt *questRuntime) refID(code string) uint32 {
	if recs := rt.npcs(code); len(recs) > 0 {
		return recs[0].RefID
	}
	return 0
}

func playerOf(ctx context.Context, chars character.Store, characterID int64, level int) quest.Player {
	p := quest.Player{Level: level, Job: int(jobStateNow(ctx, characterID)), Day: questDay(), PeriodTaken: questPeriodTaken,
		Grant: func(questID int64) bool { return questGrant(characterID, questID) }}
	if chars != nil {
		if c, err := chars.GetByID(ctx, characterID); err == nil && c != nil {
			p.Race = character.RaceOf(c.Gender)
			if p.Level == 0 {
				p.Level = c.Level
			}
		}
	}
	return p
}

// view builds a quest's 0x30D5 body.
func (rt *questRuntime) view(q *quest.Quest, s *quest.State) quest.View {
	v := quest.View{State: byte(q.DivideType), Status: byte(s.Status)}
	ach, lim := s.Achieved, q.AchievementLimit
	if ach > 15 {
		ach = 15
	}
	if lim > 15 {
		lim = 15
	}
	v.Counter = byte(lim<<4 | ach)
	v.Timed, v.Left = q.LimitMinutes > 0 || q.Rule != nil && q.Rule.Minutes > 0, s.Left
	npcSeen := map[string]bool{}
	addNPC := func(code string) {
		if code == "" || npcSeen[code] {
			return
		}
		npcSeen[code] = true
		if id := rt.refID(code); id != 0 {
			v.NPCs = append(v.NPCs, id)
		}
	}
	for i, m := range q.Missions {
		if m.Aux || hiddenByRule(q, s, m) {
			continue
		}
		count := 0
		if i < len(s.Counts) {
			count = s.Counts[i]
		}
		open := count < quest.Required(m)
		// The index goes as the mission's +1 (CMissionKillMonster::vslot_003,
		// s:0x91be70, READ round 819).
		v.Missions = append(v.Missions, quest.MissionView{Index: byte(m.Index + 1), Open: open && s.Status == quest.StatusAchieving,
			Text: m.Text, Values: []uint32{uint32(count)}})
		if open && s.Status == quest.StatusAchieving {
			switch m.Type {
			case quest.MissionDeliverItem:
				addNPC(m.NPC)
			case quest.MissionDialog, quest.MissionCatchMonster:
				addNPC(q.CompleteNPC())
			}
		}
	}
	if s.Status == quest.StatusAchievedButNotPaid {
		addNPC(q.CompleteNPC())
	}
	return v
}

func (rt *questRuntime) sendUpdate(sess *gateway.Session, kind byte, q *quest.Quest, s *quest.State) {
	if sess == nil {
		return
	}
	var v *quest.View
	if s != nil && (kind == quest.UpdateAdd || kind == quest.UpdateChange) {
		vv := rt.view(q, s)
		v = &vv
	}
	sess.Send(&proto.Packet{Opcode: quest.OpUpdate, Data: quest.EncodeUpdate(kind, uint32(q.ID), v)})
}

// persist writes quest id's state for the character as it is now (or its
// removal, when the log no longer holds it) and returns what it wrote.
// Writes are serialised per character under ql.wmu, and each reads the state
// at its own turn, so the store ends at the newest state whatever order the
// callers reach here in (round 785 review: snapshots taken outside the lock
// could land out of order).
func (rt *questRuntime) persist(ctx context.Context, characterID int64, ql *questLog, id int64) (quest.State, error) {
	ql.wmu.Lock()
	defer ql.wmu.Unlock()
	return rt.persistLocked(ctx, characterID, ql, id)
}

// persistLocked is persist with ql.wmu held.
func (rt *questRuntime) persistLocked(ctx context.Context, characterID int64, ql *questLog, id int64) (quest.State, error) {
	ql.mu.Lock()
	s := ql.log[id]
	st := quest.State{QuestID: id}
	present := s != nil
	if present {
		st = s.Clone()
	}
	ql.mu.Unlock()
	var err error
	if present {
		err = rt.deps.Store.Put(ctx, characterID, st)
	} else {
		err = rt.deps.Store.Delete(ctx, characterID, id)
	}
	if err != nil {
		rt.deps.Logger.Warn("quest: saving state failed", "character_id", characterID, "quest", id, "err", err)
	}
	return st, err
}

// questAfterEnter sends the arriving character its quest log and marks.
func questAfterEnter(ctx context.Context, sess *gateway.Session, owned *character.Character) {
	rt := questRT.Load()
	if rt == nil || owned == nil {
		return
	}
	ql, err := rt.logOf(ctx, owned.ID)
	if err != nil {
		rt.deps.Logger.Warn("quest: loading the log failed", "character_id", owned.ID, "err", err)
		return
	}
	ql.mu.Lock()
	var completed []uint32
	var active []quest.ActiveQuest
	ids := make([]int64, 0, len(ql.log))
	for id := range ql.log {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		s := ql.log[id]
		q := rt.cat.ByID[id]
		if q == nil {
			continue
		}
		if s.Achieved > 0 {
			completed = append(completed, uint32(id))
		}
		if ql.log.Active(id) {
			active = append(active, quest.ActiveQuest{ID: uint32(id), View: rt.view(q, s)})
		}
	}
	ql.mu.Unlock()
	bookAfterEnter(ctx, sess, owned.ID)
	sess.Send(&proto.Packet{Opcode: quest.OpLog, Data: quest.EncodeLog(completed, active)})
	rt.mu.Lock()
	delete(rt.marks, sess.ID())
	// A character entering on this session (a character switch) answers
	// no talk opened for another (round 785 review).
	delete(rt.talks, sess.ID())
	rt.mu.Unlock()
	rt.refreshMarks(ctx, sess, owned.ID, owned.Level)
}

// refreshMarks sends the marks the character's NPCs should carry now, and
// takes away the ones that no longer apply (OURS: retail's server decides
// the marks, GlobalDataManager::FUN_009c75e0 draws what it is sent; which
// rule it uses is not READ -- this one marks a quest to take, one under way
// and one to hand in).
func (rt *questRuntime) refreshMarks(ctx context.Context, sess *gateway.Session, characterID int64, level int) {
	if sess == nil {
		return
	}
	ql, err := rt.logOf(ctx, characterID)
	if err != nil {
		return
	}
	p := playerOf(ctx, rt.deps.Chars, characterID, level)
	want := map[uint32]byte{}
	recs := map[uint32]npcspawn.Record{}
	ql.mu.Lock()
	for npc := range rt.cat.ByNPC {
		mark := byte(0)
		for _, q := range rt.cat.AtNPC(ql.log, npc) {
			s := ql.log[q.ID]
			if s.Status == quest.StatusAchievedButNotPaid && q.CompleteNPC() == npc {
				mark = quest.MarkEnd
				break
			}
			if mark == 0 {
				mark = quest.MarkGoing
			}
		}
		if mark != quest.MarkEnd && len(rt.cat.Offers(p, ql.log, npc)) > 0 {
			mark = quest.MarkStart
		}
		if mark == 0 {
			continue
		}
		for _, r := range rt.npcs(npc) {
			want[r.UID] = mark
			recs[r.UID] = r
		}
	}
	ql.mu.Unlock()
	rt.mu.Lock()
	rt.markLevel[sess.ID()] = p.Level
	sent := rt.marks[sess.ID()]
	if sent == nil {
		sent = map[uint32]byte{}
		rt.marks[sess.ID()] = sent
	}
	var pkts []*proto.Packet
	for uid := range sent {
		if _, ok := want[uid]; !ok {
			pkts = append(pkts, &proto.Packet{Opcode: quest.OpUnmark, Data: npcEntityBytes(uid)})
			delete(sent, uid)
		}
	}
	uids := make([]uint32, 0, len(want))
	for uid := range want {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for _, uid := range uids {
		m := want[uid]
		if sent[uid] == m {
			continue
		}
		r := recs[uid]
		pkts = append(pkts, &proto.Packet{Opcode: quest.OpMark, Data: quest.EncodeMark(uid, m, r.Region, r.X, r.Y, r.Z)})
		sent[uid] = m
	}
	rt.mu.Unlock()
	for _, pk := range pkts {
		sess.Send(pk)
	}
}

func npcEntityBytes(uid uint32) []byte {
	return []byte{byte(uid), byte(uid >> 8), byte(uid >> 16), byte(uid >> 24)}
}

// questTalkAvailable reports whether npc has quest business with the
// character: the select's id 2 (npcspawn/questtalk.go's per-player filter,
// 0x4c9310, now with real quests).
func questTalkAvailable(ctx context.Context, characterID int64, level int, npc string) bool {
	rt := questRT.Load()
	if rt == nil || npc == "" {
		return false
	}
	ql, err := rt.logOf(ctx, characterID)
	if err != nil {
		return false
	}
	p := playerOf(ctx, rt.deps.Chars, characterID, level)
	ql.mu.Lock()
	defer ql.mu.Unlock()
	return len(rt.cat.Offers(p, ql.log, npc)) > 0 || len(rt.cat.AtNPC(ql.log, npc)) > 0
}

// questTalkOpen answers an opened talk (id 2) at npc: the list page, and
// true; false when the NPC has no quest business with the character.
func questTalkOpen(ctx context.Context, sess *gateway.Session, e world.Entity, entity uint32, npc string) bool {
	rt := questRT.Load()
	if rt == nil || npc == "" {
		return false
	}
	ql, err := rt.logOf(ctx, e.CharacterID)
	if err != nil {
		return false
	}
	p := playerOf(ctx, rt.deps.Chars, e.CharacterID, e.Level)
	ql.mu.Lock()
	var list []talkEntry
	for _, q := range rt.cat.AtNPC(ql.log, npc) {
		list = append(list, talkEntry{questID: q.ID})
	}
	for _, q := range rt.cat.Offers(p, ql.log, npc) {
		list = append(list, talkEntry{questID: q.ID, offer: true})
	}
	ql.mu.Unlock()
	if len(list) == 0 {
		return false
	}
	greeting := ""
	lines := make([]string, 0, len(list))
	for _, t := range list {
		q := rt.cat.ByID[t.questID]
		if greeting == "" {
			greeting = q.MenuText(npc, "BASIC_MENUSTRING_GREETING")
		}
		lines = append(lines, q.TextName)
	}
	if greeting == "" {
		// OURS: the scripts' greeting key is SN_<NPC>_QS (InsertQuestMenuStringList's
		// first pair at every quest NPC), used when none of the listed quests
		// names one at this NPC.
		greeting = "SN_" + npc + "_QS"
	}
	rt.mu.Lock()
	rt.talks[sess.ID()] = &questTalk{characterID: e.CharacterID, npc: npc, entity: entity, stage: talkList, list: list}
	rt.mu.Unlock()
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, greeting, lines)})
	return true
}

// QuestHandler answers the talk answer (0x70D4 / 0x30D4), the reward
// (0x7515), the give-up (0x70D9) and the window's reward button (0x70D8).
func QuestHandler() gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		rt := questRT.Load()
		if rt == nil {
			return nil
		}
		switch p.Opcode {
		case quest.OpTalkAnswer, quest.OpTalkAnswerAlt, quest.OpTakeReward, quest.OpAbandon, quest.OpClaim, quest.OpStopUse:
		default:
			return nil
		}
		e, ok := rt.deps.Hub.For(sess).EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		switch p.Opcode {
		case quest.OpTalkAnswer, quest.OpTalkAnswerAlt:
			if len(p.Data) < 1 {
				return nil
			}
			rt.answer(ctx, sess, e, int(p.Data[0]))
		case quest.OpTakeReward:
			id, chosen, err := quest.DecodeTakeReward(p.Data)
			if err != nil {
				return nil
			}
			rt.takeReward(ctx, sess, e, int64(id), chosen)
		case quest.OpAbandon:
			id, err := quest.DecodeQuestID(p.Data)
			if err != nil {
				return nil
			}
			rt.abandon(ctx, sess, e, int64(id))
		case quest.OpStopUse:
			id, err := quest.DecodeQuestID(p.Data)
			if err != nil {
				return nil
			}
			rt.stopUse(e.CharacterID, int64(id))
		case quest.OpClaim:
			id, err := quest.DecodeQuestID(p.Data)
			if err != nil {
				return nil
			}
			rt.claimFromWindow(ctx, sess, e, int64(id))
		}
		return nil
	}
}

// talkOf is the session's open talk for e's character: nil when there is
// none, when it was opened for another character, or when e no longer
// stands within the talk's reach of its NPC (round 785 review;
// questTalkInReach).
func (rt *questRuntime) talkOf(sess *gateway.Session, e world.Entity) *questTalk {
	rt.mu.Lock()
	t := rt.talks[sess.ID()]
	rt.mu.Unlock()
	if t == nil || t.characterID != e.CharacterID || !questTalkInReach(e, t) {
		return nil
	}
	return t
}

// questTalkInReach reports whether e stands within the NPC select's reach
// (npcTarget: the same zone, npcInteractRange) of t's NPC. A talk with no
// NPC entity (the quest window's own reward button, 0x70D8) has nothing to
// measure.
func questTalkInReach(e world.Entity, t *questTalk) bool {
	if t.entity == 0 {
		return true
	}
	_, code := npcTarget(e, t.entity)
	return code == 0
}

func (rt *questRuntime) answer(ctx context.Context, sess *gateway.Session, e world.Entity, resp int) {
	t := rt.talkOf(sess, e)
	if t == nil {
		return
	}
	ql, err := rt.logOf(ctx, e.CharacterID)
	if err != nil {
		return
	}
	switch t.stage {
	case talkList:
		i := resp - quest.RespListBase
		if i < 0 || i >= len(t.list) {
			return
		}
		entry := t.list[i]
		q := rt.cat.ByID[entry.questID]
		if entry.offer {
			rt.offer(ctx, sess, e, t, ql, q)
			return
		}
		rt.atNPC(ctx, sess, e, t, ql, q)
	case talkAsk:
		q := rt.cat.ByID[t.pending]
		if q == nil {
			return
		}
		switch resp {
		case quest.RespAccept + 1:
			if q.Rule == nil || q.Rule.Kind != quest.RuleWait {
				t.stage = talkDone
				okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_AT_DENY"))
				return
			}
			t.stage, t.wait = talkDone, true
			rt.accept(ctx, sess, e, t, ql, q)
		case quest.RespAccept + 2:
			t.stage = talkDone
			okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_AT_DENY"))
		case quest.RespAccept:
			t.stage = talkDone
			rt.accept(ctx, sess, e, t, ql, q)
		}
	case talkExchange, talkRelay:
		rt.answerOld(ctx, sess, e, t, ql, resp)
	case talkRefill, talkPages, talkDrinks, talkBook, talkWorld:
		rt.answerRule(ctx, sess, e, t, ql, resp)
	case talkDone:
		// Every closing page's one line, OK: TerminateMenu (s:0x920110,
		// CGObjPC vslot 0x154 -> EndInteraction 0x5107c0, which sends
		// 0xB04B {1} and the client closes the NPC window, c:0x886ac0 ->
		// 0x79e350). Round 819: the talk stayed open and the window with it.
		if resp == quest.RespListBase {
			rt.terminate(ctx, sess, e, t)
		}
	}
}

// offer is the conversation's start for a quest the character has not got
// (status NODATA; s:0x920110, READ round 819): a party-only quest out of a
// sharing party says NOT_PARTY, a repeatable one at its limit COUNT_LIMIT
// (each with OK), else the request with [Accept, Refuse] -- the
// ACCEPT_AFTER_ONE_CLEAR text for a different-string quest cleared before.
func (rt *questRuntime) offer(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest) {
	if q == nil {
		return
	}
	ql.mu.Lock()
	cleared := 0
	if st := ql.log[q.ID]; st != nil {
		cleared = st.Achieved
	}
	held := heldQuests(ql.log)
	ql.mu.Unlock()
	if !rt.divideOK(e.CharacterID, q) {
		t.pending, t.stage = q.ID, talkDone
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_NOT_PARTY"))
		return
	}
	if q.ConditionMask&quest.CondRealTime != 0 && cleared >= q.AchievementLimit {
		t.pending, t.stage = q.ID, talkDone
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_COUNT_LIMIT"))
		return
	}
	if rt.offerRule(ctx, sess, e, t, q) {
		return
	}
	key := "BASIC_MENUSTRING_REQUEST_ACCEPT_QUEST"
	if q.DifferentString && cleared != 0 {
		key = "BASIC_MENUSTRING_ACCEPT_AFTER_ONE_CLEAR"
	}
	accept := quest.LineAccept
	if held >= quest.MaxQuests {
		accept = quest.LineMaxQuest
	}
	t.pending, t.stage = q.ID, talkAsk
	if r := q.Rule; r != nil && r.Kind == quest.RuleWait {
		sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, q.MenuText(t.npc, key),
			[]string{accept, r.Text(quest.TextReceive), quest.LineDeny})})
		return
	}
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, q.MenuText(t.npc, key), []string{accept, quest.LineDeny})})
}

// heldQuests is GetRecvQuestCount (s:0x5714b0, READ): the quests with an id
// under 10001 whose status is not 4, 5 or 6.
func heldQuests(l quest.Log) int {
	n := 0
	for id, st := range l {
		if st == nil || id >= 10001 {
			continue
		}
		switch st.Status {
		case quest.StatusNoData, quest.StatusAchievedOnlyForServer, quest.StatusLockedByAbort:
			continue
		}
		n++
	}
	return n
}

// divideOK is the quest's party check (CBasicQuest slot 90, s:0x9261d0,
// READ round 819): divide type 0 or 5 always passes; 1 needs a party whose
// type byte shares both EXP and items (bits 1 and 2); any other never.
func (rt *questRuntime) divideOK(characterID int64, q *quest.Quest) bool {
	switch q.DivideType {
	case 0, 5, 4:
		// 4 counts nothing in the original (READ round 819), so the one quest
		// that has it, the key to Roc's summit, could not be finished. OURS
		// (round 1033): it counts, for the whole party (questOnKill).
		return true
	case 1:
		if rt.deps.Parties == nil {
			return false
		}
		p, in := rt.deps.Parties.Get(characterID)
		return in && p != nil && p.Flags.ExpShare() && p.Flags.ItemShare()
	}
	return false
}

// terminate is the OK of a closing page: the quest's notice, if any, then
// EndInteraction (CGObjPC vslot 0x154), and the marks again (the quest's
// slot 0x118 runs after it; what it does is not READ).
func (rt *questRuntime) terminate(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk) {
	if t.notice != "" {
		sess.Send(&proto.Packet{Opcode: quest.OpEventMessage, Data: quest.EncodeEventMessage(t.notice)})
	}
	endInteraction(sess, rt.deps.Hub)
	forgetQuestTalk(sess.ID(), false)
	rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
}

// okPage sends a closing page: the text and its one line, OK.
func okPage(sess *gateway.Session, text string) {
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, text, []string{quest.LineOK})})
}

// accept opens q for the character at t's NPC.
func (rt *questRuntime) accept(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest) {
	p := playerOf(ctx, rt.deps.Chars, e.CharacterID, e.Level)
	ql.mu.Lock()
	if r := rt.cat.CanStart(p, ql.log, q, t.npc); r != quest.OK {
		ql.mu.Unlock()
		rt.deps.Logger.Info("quest: refused", "character_id", e.CharacterID, "quest", q.Code, "why", r.String())
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_AT_DENY"))
		return
	}
	if q.Rule != nil && q.Rule.Kind == quest.RuleRelay && !rt.roomFor(ctx, e.CharacterID, 1) {
		ql.mu.Unlock()
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_INVENTORY_FULL"))
		return
	}
	s, give := quest.Start(ql.log, q)
	if t.wait {
		s.Held, s.Left = 1, 60*q.Rule.Minutes
	}
	st := s.Clone()
	ql.mu.Unlock()
	for _, it := range give {
		rt.addItem(ctx, e.CharacterID, it.Code, max(it.Count, 1))
	}
	_, _ = rt.persist(ctx, e.CharacterID, ql, q.ID)
	rt.deps.Logger.Info("quest: accepted", "character_id", e.CharacterID, "quest", q.Code, "id", q.ID, "npc", t.npc)
	rt.sendUpdate(sess, quest.UpdateAdd, q, &st)
	notePeriod(q)
	t.notice = q.MenuText(t.npc, "BASIC_MENUSTRING_MIDDLE_ACHIEVED")
	okPage(sess, ruleMenu(q, &st, t.npc, "BASIC_MENUSTRING_AT_ACCEPT"))
	rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
	rt.stepTalisman(ctx, sess, e.CharacterID, ql, q)
}

// atNPC handles an open quest picked at t's NPC: deliveries and dialogues
// settle, a finished quest opens the reward window, an unfinished one says
// so.
func (rt *questRuntime) atNPC(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest) {
	if rt.ruleAtNPC(ctx, sess, e, t, ql, q) {
		return
	}
	has := func(code string) int { return rt.countItem(ctx, e.CharacterID, code) }
	ql.mu.Lock()
	progress, take := rt.cat.OnTalk(ql.log, t.npc, has)
	s := ql.log[q.ID]
	var st quest.State
	if s != nil {
		st = s.Clone()
	}
	ql.mu.Unlock()
	for _, it := range take {
		rt.takeItem(ctx, e.CharacterID, it.Code, max(it.Count, 1))
	}
	talked := ""
	for _, pr := range progress {
		ps, _ := rt.persist(ctx, e.CharacterID, ql, pr.Quest.ID)
		rt.sendUpdate(sess, quest.UpdateChange, pr.Quest, &ps)
		if pr.Quest.ID == q.ID {
			m := q.Missions[pr.Mission]
			if len(m.Talk) > 0 {
				talked = m.Talk[0]
			}
			st = ps
		}
		rt.deps.Logger.Info("quest: talk mission", "character_id", e.CharacterID, "quest", pr.Quest.Code, "mission", pr.Mission, "finished", pr.Finished)
	}
	if s == nil {
		return
	}
	if st.Status == quest.StatusAchievedButNotPaid && (q.CompleteNPC() == t.npc) {
		if r := q.Rule; r != nil && r.Kind == quest.RuleWorld && t.page < len(r.Pages) {
			// What happened there, told first (s:0x8e4000).
			t.pending, t.stage = q.ID, talkPages
			talkPageAt(sess, q, t.page)
			return
		}
		// The reward must fit first (the quest's slot 0x108, s:0x925130):
		// else INVENTORY_FULL with OK, and the quest waits (s:0x920110).
		if !rt.roomFor(ctx, e.CharacterID, rewardSlots(q)) {
			t.pending, t.stage = q.ID, talkDone
			okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_INVENTORY_FULL"))
			return
		}
		t.pending, t.stage = q.ID, talkReward
		text := ruleMenu(q, &st, t.npc, "BASIC_MENUSTRING_ACHIEVED")
		if s := q.Rule.Text(quest.TextPaid); s != "" {
			text = s
		}
		if text == "" {
			text = talked
		}
		sess.Send(&proto.Packet{Opcode: quest.OpRewardWindow, Data: quest.EncodeRewardWindow(uint32(q.ID), text)})
		rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
		return
	}
	t.stage = talkDone
	switch {
	case talked != "":
		okPage(sess, talked)
	case st.Status == quest.StatusAchievedButNotPaid:
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_MIDDLE_ACHIEVED"))
	default:
		okPage(sess, ruleMenu(q, &st, t.npc, "BASIC_MENUSTRING_NOT_ACHIEVED"))
	}
	if len(progress) > 0 {
		rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
	}
}

func (ql *questLog) snapshot(id int64) quest.State {
	ql.mu.Lock()
	defer ql.mu.Unlock()
	if s := ql.log[id]; s != nil {
		return s.Clone()
	}
	return quest.State{QuestID: id}
}

// claimFromWindow is 0x70D8: the quest window's reward button. INFERRED: it
// opens the reward window for a quest whose missions are done; OURS: only
// when the quest names no complete NPC (otherwise the NPC pays, as the
// scripts' ACHIEVED lines say), refused {2, 1} otherwise.
func (rt *questRuntime) claimFromWindow(ctx context.Context, sess *gateway.Session, e world.Entity, id int64) {
	q := rt.cat.ByID[id]
	ql, err := rt.logOf(ctx, e.CharacterID)
	if q == nil || err != nil {
		sess.Send(&proto.Packet{Opcode: quest.OpClaimResult, Data: quest.EncodeFailWord(1)})
		return
	}
	st := ql.snapshot(id)
	if st.Status != quest.StatusAchievedButNotPaid || len(q.CompleteNPCs) > 0 {
		sess.Send(&proto.Packet{Opcode: quest.OpClaimResult, Data: quest.EncodeFailWord(1)})
		return
	}
	sess.Send(&proto.Packet{Opcode: quest.OpClaimResult, Data: quest.EncodeOKID(uint32(id))})
	rt.mu.Lock()
	rt.talks[sess.ID()] = &questTalk{characterID: e.CharacterID, stage: talkReward, pending: id}
	rt.mu.Unlock()
	sess.Send(&proto.Packet{Opcode: quest.OpRewardWindow, Data: quest.EncodeRewardWindow(uint32(id), q.TextPayCon)})
}

// takeReward is 0x7515: the reward window's take. The quest must be the one
// the window was opened for, done and unpaid.
func (rt *questRuntime) takeReward(ctx context.Context, sess *gateway.Session, e world.Entity, id int64, chosen []uint32) {
	fail := func() {
		// s:0x51b370 ends the interaction on every path, then answers.
		endInteraction(sess, rt.deps.Hub)
		forgetQuestTalk(sess.ID(), false)
		sess.Send(&proto.Packet{Opcode: quest.OpTakeRewardResult, Data: quest.EncodeFailByte(quest.RewardError)})
	}
	t := rt.talkOf(sess, e)
	q := rt.cat.ByID[id]
	if t == nil || t.stage != talkReward || t.pending != id || q == nil {
		fail()
		return
	}
	ql, err := rt.logOf(ctx, e.CharacterID)
	if err != nil {
		fail()
		return
	}
	// The items first: a full bag refuses the reward and keeps the quest
	// (the scripts' BASIC_MENUSTRING_INVENTORY_FULL line).
	items, ok := rt.rewardItems(ctx, q, chosen, rt.raceOf(ctx, e.CharacterID))
	if !ok || !rt.roomFor(ctx, e.CharacterID, len(items)) {
		fail()
		return
	}
	// The claim and its write under the character's write lock: the paid
	// state reaches the store before anything is paid (round 785 review). A
	// write that fails puts the quest back to unpaid and refuses (0xB515
	// {2, 2}); nothing is taken or paid.
	ql.wmu.Lock()
	ql.mu.Lock()
	var prev quest.State
	if s := ql.log[q.ID]; s != nil {
		prev = s.Clone()
	}
	ok, take := quest.Claim(ql.log, q, t.npc)
	ql.mu.Unlock()
	if !ok {
		ql.wmu.Unlock()
		fail()
		return
	}
	if _, err := rt.persistLocked(ctx, e.CharacterID, ql, q.ID); err != nil {
		ql.mu.Lock()
		ql.log[q.ID] = &prev
		ql.mu.Unlock()
		ql.wmu.Unlock()
		rt.deps.Logger.Warn("quest: reward refused, the paid state was not saved", "character_id", e.CharacterID, "quest", q.Code)
		fail()
		return
	}
	ql.wmu.Unlock()
	rt.mu.Lock()
	t.stage = talkDone
	rt.mu.Unlock()
	for _, it := range take {
		rt.takeItem(ctx, e.CharacterID, it.Code, -1)
	}
	rt.pay(ctx, sess, e, q, items)
	rt.sendUpdate(sess, quest.UpdateDropped, q, nil)
	// The paid conversation's TerminateMenu and its notice (s:0x920110),
	// then the take's reply (s:0x51b370 ends the interaction on every path
	// before 0xB515; READ round 819).
	endInteraction(sess, rt.deps.Hub)
	forgetQuestTalk(sess.ID(), false)
	sess.Send(&proto.Packet{Opcode: quest.OpEventMessage, Data: quest.EncodeEventMessage(quest.NoticeEnd)})
	sess.Send(&proto.Packet{Opcode: quest.OpTakeRewardResult, Data: []byte{1}})
	rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
}

// rewardItems is what the reward gives: every item, or, when the player picks
// (Reward.Pick), the chosen ones. Not ok unless exactly so many different ones
// of the list are chosen (READ s:0x51b370: another number is refused {2, 2}).
// OURS: an item of the other race is refused as well; the original's client
// does not offer it (c:0x6071d0) and whether its server looks was not read.
func (rt *questRuntime) rewardItems(ctx context.Context, q *quest.Quest, chosen []uint32, race int) ([]quest.RewardItem, bool) {
	r := &q.Reward
	if r.Pick <= 0 {
		return r.Items, true
	}
	if len(chosen) != r.Pick || rt.deps.Items == nil {
		return nil, false
	}
	want := map[int64]bool{}
	for _, c := range chosen {
		want[int64(c)] = true
	}
	var out []quest.RewardItem
	for _, it := range r.Items {
		row, err := rt.deps.Items.GetItemByCode(ctx, it.Code)
		if err != nil || row == nil || !want[row.ID] {
			continue
		}
		if r.PickRace && row.Country != race && row.Country != countryAny {
			return nil, false
		}
		delete(want, row.ID)
		out = append(out, it)
	}
	return out, len(out) == r.Pick
}

// rewardSlots is how many bag slots the reward asks for before it is offered.
func rewardSlots(q *quest.Quest) int {
	if q.Reward.Pick > 0 {
		return q.Reward.Pick
	}
	return len(q.Reward.Items)
}

// countryAny is an item either race may use (refdata.Item.Country).
const countryAny = 3

// raceOf is the character's race (0 China, 1 Europe).
func (rt *questRuntime) raceOf(ctx context.Context, characterID int64) int {
	if rt.deps.Chars == nil {
		return 0
	}
	c, err := rt.deps.Chars.GetByID(ctx, characterID)
	if err != nil {
		return 0
	}
	return character.RaceOf(c.Gender)
}

// pay grants q's reward: gold, EXP and skill EXP (with a level-up), SP and
// items, each through the paths a kill and a pick-up use.
func (rt *questRuntime) pay(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest, items []quest.RewardItem) {
	r := q.Reward
	id := e.CharacterID
	log := rt.deps.Logger
	if r.Gold > 0 && rt.deps.Chars != nil {
		if err := rt.deps.Chars.AddGold(ctx, id, r.Gold); err != nil {
			log.Warn("quest: paying gold failed", "character_id", id, "quest", q.Code, "err", err)
		} else {
			tellGold(ctx, rt.deps.Chars, rt.deps.Hub, id, true)
		}
	}
	if (r.Exp > 0 || r.SPExp > 0) && rt.deps.Chars != nil {
		rt.payExp(ctx, sess, e, r.Exp, r.SPExp)
	}
	if r.SkillPoint > 0 && rt.deps.Skills != nil {
		if _, err := rt.deps.Skills.AddSkillPoints(ctx, id, int(r.SkillPoint)); err != nil {
			log.Warn("quest: paying SP failed", "character_id", id, "quest", q.Code, "err", err)
		}
	}
	if q.HwanLevel > 0 {
		rt.payTitle(ctx, id, uint8(q.HwanLevel))
	}
	if q.TemplePoints > 0 {
		templePoints(ctx, id, q)
	}
	var given []string
	for _, it := range items {
		if rt.addItem(ctx, id, it.Code, max(it.Count, 1)) {
			given = append(given, fmt.Sprintf("%s x%d", it.Code, max(it.Count, 1)))
		}
	}
	log.Info("quest: completed and paid", "character_id", id, "quest", q.Code, "id", q.ID,
		"gold", r.Gold, "exp", r.Exp, "spexp", r.SPExp, "sp", r.SkillPoint, "items", given, "fromTable", r.FromTable)
}

// payExp applies a quest's EXP as GainExpAndLevel does for a kill
// (killshare.go payAward): skill EXP first, then the EXP with its level-up,
// and the 0x3056 notice.
func (rt *questRuntime) payExp(ctx context.Context, sess *gateway.Session, e world.Entity, exp, sp int64) {
	id := e.CharacterID
	if rt.deps.Skills != nil && sp > 0 {
		if _, _, err := rt.deps.Skills.AddSkillExp(ctx, id, sp); err != nil {
			rt.deps.Logger.Warn("quest: paying skill EXP failed", "character_id", id, "err", err)
		}
	}
	if !levelTable.Loaded() || exp <= 0 {
		sendExpGainTo(sess, charmsg.ExpGain{Exp: 0, SkillExp: sp})
		return
	}
	unlock := character.LockLeveling(id)
	char, err := rt.deps.Chars.GetByID(ctx, id)
	if err != nil {
		unlock()
		return
	}
	newLevel, newExp, gained := advanceExp(char.Level, char.Exp, exp)
	// Round 874: a level's points, Str and Int are paid above the max level
	// only (GObjPC_SetLevel s:0x4e4d90), so a level a death took pays nothing
	// when it comes back.
	paid := character.LevelsRewarded(char.Level, newLevel, char.HighestLevel())
	newStatPoints := char.StatPoints + paid*leveldata.StatPointsPerLevel
	newStr := char.Str + paid*character.StatGrowthPerLevel
	newInt := char.Int + paid*character.StatGrowthPerLevel
	if err := rt.deps.Chars.SetLeveling(ctx, id, newLevel, newExp, newStatPoints, newStr, newInt); err != nil {
		unlock()
		rt.deps.Logger.Warn("quest: paying EXP failed", "character_id", id, "err", err)
		return
	}
	var lu *LevelUp
	if gained > 0 {
		if rt.deps.Hub != nil {
			world.HubOf(rt.deps.Hub, id).SetLevel(id, newLevel)
		}
		rt.deps.Chars.ResetHP(ctx, id)
		bonus := character.BonusOf(id)
		if rt.deps.MP != nil {
			rt.deps.MP.Refill(id, character.MaxMPWith(newInt, newLevel, bonus))
		}
		lu = &LevelUp{NewLevel: int32(newLevel), StatPoints: int32(newStatPoints), From: int32(char.Level)}
	}
	unlock()
	g := charmsg.ExpGain{Exp: exp, SkillExp: sp}
	if lu != nil {
		announceLevelUp(world.HubOf(rt.deps.Hub, id), e.CharacterID, lu, rt.deps.Chars)
		sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: lu.Encode()})
		g.LevelUp = true
		g.StatPoints = uint16(lu.StatPoints)
	}
	sendExpGainTo(sess, g)
}

// abandon is 0x70D9 (s:0x571b80, READ round 819): an unknown quest gets no
// answer; one not under way (status 1, 7 or 8) {2, 2}; while an NPC talk
// is open {2, 5}; else {1, id}, the quest given up.
func (rt *questRuntime) abandon(ctx context.Context, sess *gateway.Session, e world.Entity, id int64) {
	q := rt.cat.ByID[id]
	ql, err := rt.logOf(ctx, e.CharacterID)
	if q == nil || err != nil {
		return
	}
	ql.mu.Lock()
	st := ql.log[id]
	if st == nil {
		ql.mu.Unlock()
		return
	}
	switch st.Status {
	case quest.StatusAchieving, quest.StatusAchievingKillMonster, quest.StatusAchievedKillMonster:
	default:
		ql.mu.Unlock()
		sess.Send(&proto.Packet{Opcode: quest.OpAbandonResult, Data: quest.EncodeFailByte(quest.AbandonWrongStatus)})
		return
	}
	if npcTalkOpen(sess.ID()) {
		ql.mu.Unlock()
		sess.Send(&proto.Packet{Opcode: quest.OpAbandonResult, Data: quest.EncodeFailByte(quest.AbandonGiveUp)})
		return
	}
	take := quest.Abandon(ql.log, q)
	ql.mu.Unlock()
	rt.dropRule(ctx, e.CharacterID)
	for _, it := range take {
		rt.takeItem(ctx, e.CharacterID, it.Code, -1)
	}
	_, _ = rt.persist(ctx, e.CharacterID, ql, id)
	rt.undoBack(ctx, e, ql, q)
	rt.deps.Logger.Info("quest: given up", "character_id", e.CharacterID, "quest", q.Code)
	sess.Send(&proto.Packet{Opcode: quest.OpAbandonResult, Data: quest.EncodeOKID(uint32(id))})
	rt.sendUpdate(sess, quest.UpdateRemove, q, nil)
	rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
}

// npcTalkOpen is the PC's +0x1ca0 the give-up tests: the NPC a talk (mode 5)
// holds, which EndInteraction clears (s:0x51090a).
func npcTalkOpen(sessionID uint64) bool {
	npcInteractions.mu.Lock()
	defer npcInteractions.mu.Unlock()
	st, ok := npcInteractions.m[sessionID]
	return ok && st.mode == 5
}

// questOnKill credits characterID's kill of monster: kill counts and
// gather drops (the drop goes into the bag; a full bag drops nothing and
// counts nothing -- OURS).
//
// Round 785 review: the drop is granted FIRST and its mission stepped only
// when it was given, against the log as it is then (quest.Credit re-tests
// the quest and the mission under ql.mu). A credit the log no longer takes
// -- the quest given up, paid or finished meanwhile -- takes its drop back.
// Nothing indexes a state read before the bag was touched, and every lock
// here is released by defer.
func questOnKill(ctx context.Context, sess *gateway.Session, characterID int64, monster combat.Monster) {
	rt := questRT.Load()
	if rt == nil || monster.CodeName == "" {
		return
	}
	rt.uniqueKill(ctx, sess, monster)
	questWorldKill(sess, characterID, monster)
	rt.creditKill(ctx, sess, characterID, monster, false)
	rt.exchangeKill(ctx, sess, characterID, monster)
	rt.convertKill(ctx, sess, characterID, monster)
	if rt.deps.Parties == nil || !rt.partyKill(monster.CodeName) {
		return
	}
	p, in := rt.deps.Parties.Get(characterID)
	hub := sessionHub(sess)
	if !in || p == nil || hub == nil {
		return
	}
	for _, m := range p.Members {
		if m.CharacterID == characterID {
			continue
		}
		e, ok := hub.EntityByCharacterID(m.CharacterID)
		if !ok || e.Zone != monster.Zone || e.Session == nil ||
			math.Hypot(e.Pos.X-monster.X, e.Pos.Z-monster.Z) > partyArmRange {
			continue
		}
		rt.creditKill(ctx, e.Session, m.CharacterID, monster, true)
	}
}

// partyKill reports a monster some quest counts for the whole party.
func (rt *questRuntime) partyKill(code string) bool {
	for _, q := range rt.cat.ByID {
		if q.DivideType != 4 {
			continue
		}
		for _, m := range q.Missions {
			for _, t := range m.Targets {
				if strings.EqualFold(t, code) {
					return true
				}
			}
		}
	}
	return false
}

// creditKill is questOnKill for one character; shared keeps only the quests
// that count for the whole party.
func (rt *questRuntime) creditKill(ctx context.Context, sess *gateway.Session, characterID int64, monster combat.Monster, shared bool) {
	ql, err := rt.logOf(ctx, characterID)
	if err != nil {
		return
	}
	credits := ql.killCredits(rt.cat, monster.CodeName, rt.roll)
	// A quest's kill event runs only past its party check (s:0x9210a0 calls
	// slot 0x168, s:0x9261d0, before any kill or gather mission; READ round
	// 819): a party-only quest out of a sharing party counts nothing.
	kept := credits[:0]
	for _, k := range credits {
		if rt.divideOK(characterID, k.Quest) && (!shared || k.Quest.DivideType == 4) {
			kept = append(kept, k)
		}
	}
	credits = kept
	if len(credits) == 0 {
		// A level-up by this kill opens quests: the marks follow (OURS).
		if sess != nil && rt.deps.Hub != nil {
			if e, ok := entityOf(world.HubOf(rt.deps.Hub, characterID), characterID); ok {
				rt.mu.Lock()
				lv, had := rt.markLevel[sess.ID()]
				rt.mu.Unlock()
				if had && lv != e.Level {
					rt.refreshMarks(ctx, sess, characterID, e.Level)
				}
			}
		}
		return
	}
	changed := map[int64]*quest.Quest{}
	finished := false
	for _, k := range credits {
		if m := k.Quest.Missions[k.Mission]; m.Aux {
			// What the quest's behaviour uses up: dropped while fewer than
			// the mission's count are held, and nothing the log counts
			// (round 1035).
			if k.Item != "" && rt.countItem(ctx, characterID, k.Item) < m.Count {
				rt.addItem(ctx, characterID, k.Item, 1)
			}
			continue
		}
		if k.Item != "" && !rt.addItem(ctx, characterID, k.Item, 1) {
			continue // the bag refused the drop: nothing counts
		}
		pr, ok := ql.credit(k)
		if !ok {
			if k.Item != "" {
				rt.takeItem(ctx, characterID, k.Item, 1)
			}
			continue
		}
		changed[pr.Quest.ID] = pr.Quest
		finished = finished || pr.Finished
		rt.deps.Logger.Info("quest: progress", "character_id", characterID, "quest", pr.Quest.Code, "mission", pr.Mission,
			"count", pr.Count, "of", quest.Required(pr.Quest.Missions[pr.Mission]), "monster", monster.CodeName, "item", pr.Item, "finished", pr.Finished)
	}
	ids := make([]int64, 0, len(changed))
	for id := range changed {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		st, _ := rt.persist(ctx, characterID, ql, id)
		rt.sendUpdate(sess, quest.UpdateChange, changed[id], &st)
	}
	if finished {
		level := 0
		if rt.deps.Hub != nil {
			if e, ok := entityOf(world.HubOf(rt.deps.Hub, characterID), characterID); ok {
				level = e.Level
			}
		}
		rt.refreshMarks(ctx, sess, characterID, level)
	}
}

// killCredits lists the missions a kill of code advances, without changing
// the log, under ql.mu.
func (ql *questLog) killCredits(cat *quest.Catalog, code string, roll func(float64) bool) []quest.KillCredit {
	ql.mu.Lock()
	defer ql.mu.Unlock()
	return cat.KillCredits(ql.log, code, roll)
}

// credit applies one kill credit to the log as it is now, under ql.mu.
func (ql *questLog) credit(k quest.KillCredit) (quest.Progress, bool) {
	ql.mu.Lock()
	defer ql.mu.Unlock()
	return quest.Credit(ql.log, k)
}

func (rt *questRuntime) itemID(ctx context.Context, code string) int64 {
	if rt.deps.Items == nil || code == "" {
		return 0
	}
	it, err := rt.deps.Items.GetItemByCode(ctx, code)
	if err != nil || it == nil {
		return 0
	}
	return it.ID
}

// addItem puts count of code in the bag; false when it cannot.
func (rt *questRuntime) addItem(ctx context.Context, characterID int64, code string, count int) bool {
	id := rt.itemID(ctx, code)
	if id == 0 || rt.deps.Inv == nil {
		rt.deps.Logger.Warn("quest: item not in the item table, not given", "item", code)
		return false
	}
	if err := rt.deps.Inv.AddItem(ctx, characterID, id, count); err != nil {
		rt.deps.Logger.Info("quest: item not given", "character_id", characterID, "item", code, "err", err)
		return false
	}
	return true
}

func (rt *questRuntime) countItem(ctx context.Context, characterID int64, code string) int {
	id := rt.itemID(ctx, code)
	if id == 0 || rt.deps.Inv == nil {
		return 0
	}
	slots, err := rt.deps.Inv.List(ctx, characterID)
	if err != nil {
		return 0
	}
	n := 0
	for _, s := range slots {
		if s.ItemID == id {
			n += s.Quantity
		}
	}
	return n
}

// takeItem removes count of code from the bag (-1: all of it).
func (rt *questRuntime) takeItem(ctx context.Context, characterID int64, code string, count int) {
	id := rt.itemID(ctx, code)
	if id == 0 || rt.deps.Inv == nil {
		return
	}
	slots, err := rt.deps.Inv.List(ctx, characterID)
	if err != nil {
		return
	}
	for _, s := range slots {
		if count == 0 {
			return
		}
		if s.ItemID != id {
			continue
		}
		n := s.Quantity
		if count > 0 && n > count {
			n = count
		}
		if err := rt.deps.Inv.RemoveItem(ctx, characterID, s.Index, n); err != nil {
			return
		}
		if count > 0 {
			count -= n
		}
	}
}

// roomFor reports whether the bag has n free slots.
func (rt *questRuntime) roomFor(ctx context.Context, characterID int64, n int) bool {
	if n == 0 || rt.deps.Inv == nil {
		return true
	}
	slots, err := rt.deps.Inv.List(ctx, characterID)
	if err != nil {
		return false
	}
	return rt.deps.Inv.Capacity()-len(slots) >= n
}
