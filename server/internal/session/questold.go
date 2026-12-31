package session

import (
	"context"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1095: the quests of quest/oldquests.go at work -- hearts and seeds
// for the potion merchants, the letter that goes from hand to hand, and what
// goes bad on the way.

// questGrant reports a running quest grant of a premium with turns left
// (IsQuestByCompositeItem s:0x4f0f30 and its count).
func questGrant(characterID, questID int64) bool {
	k := compositeKeeperNow()
	if k == nil {
		return false
	}
	x, ok := k.extra(characterID, "UQL1", questID, useItemClock())
	return ok && x.remaining > 0
}

// exchangeKill is the kill event of the RuleExchange quests (s:0x88becf,
// 0x88f5a0): Chance percent by the EXP's level window, cut to whole percents, for
// any monster, while fewer than Cap are held.
func (rt *questRuntime) exchangeKill(ctx context.Context, sess *gateway.Session, id int64, monster combat.Monster) {
	ql, err := rt.logOf(ctx, id)
	if err != nil {
		return
	}
	var due []*quest.Quest
	ql.mu.Lock()
	for qid := range ql.log {
		if q := rt.cat.ByID[qid]; q != nil && q.Rule != nil && q.Rule.Kind == quest.RuleExchange && ql.log.Achieving(qid) {
			due = append(due, q)
		}
	}
	ql.mu.Unlock()
	for _, q := range due {
		r := q.Rule
		e, in := entityOf(world.HubOf(rt.deps.Hub, id), id)
		if !in || e.Level < q.Level || r.Grant && !questGrant(id, q.ID) {
			continue
		}
		rate := float64(int(float64(r.Chance)*leveldata.ExpWindowScale(e.Level, monster.Level) + 1e-6))
		if rate < 1 || !rt.roll(rate) {
			continue
		}
		held := rt.countItem(ctx, id, r.From)
		if held >= r.Cap || !rt.addItem(ctx, id, r.From, 1) {
			continue
		}
		rt.showHeld(ctx, sess, id, ql, q, held+1)
		if held+1 == r.Cap {
			questNotice(sess, r.Text(quest.TextEnough))
		}
	}
}

// showHeld tells the client how many the player has: the objective's count
// is the bag's.
func (rt *questRuntime) showHeld(ctx context.Context, sess *gateway.Session, id int64, ql *questLog, q *quest.Quest, n int) {
	ql.mu.Lock()
	s := ql.log[q.ID]
	if s == nil || !ql.log.Achieving(q.ID) {
		ql.mu.Unlock()
		return
	}
	s.Counts = []int{n}
	ql.mu.Unlock()
	st, _ := rt.persist(ctx, id, ql, q.ID)
	rt.sendUpdate(sess, quest.UpdateChange, q, &st)
}

// oldAtNPC is the conversation of an open RuleExchange or RuleRelay quest;
// false when the usual one follows.
func (rt *questRuntime) oldAtNPC(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, q *quest.Quest, st quest.State) bool {
	r, id := q.Rule, e.CharacterID
	switch r.Kind {
	case quest.RuleExchange:
		held := rt.countItem(ctx, id, r.From)
		say := func(key string) { t.pending, t.stage = q.ID, talkDone; okPage(sess, q.MenuText(t.npc, key)) }
		if len(r.Tiers) > 0 {
			if held < r.Tiers[0].Count {
				say("BASIC_MENUSTRING_NOT_ACHIEVED")
				return true
			}
			t.pending, t.stage = q.ID, talkExchange
			sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, q.MenuText(t.npc, quest.MenuChoose), r.Pages)})
			return true
		}
		give := rt.countItem(ctx, id, r.Give)
		n := r.Exchange(held, give)
		switch {
		case give >= r.Hold:
			say(quest.MenuHoldFull)
		case n == 0:
			say("BASIC_MENUSTRING_NOT_ACHIEVED")
		case !rt.roomFor(ctx, id, 1):
			say("BASIC_MENUSTRING_INVENTORY_FULL")
		default:
			rt.exchange(ctx, sess, e, t, q, n)
		}
		return true
	case quest.RuleRelay:
		if t.npc == q.CompleteNPC() {
			return false
		}
		i := quest.Relay(q, &st)
		if i >= len(q.Missions) || q.Missions[i].NPC != t.npc {
			t.pending, t.stage = q.ID, talkDone
			okPage(sess, q.MenuText(t.npc, quest.MenuAgain))
			return true
		}
		t.pending, t.stage, t.page = q.ID, talkRelay, 0
		relayPage(sess, q, t)
		return true
	}
	return false
}

// exchange gives n potions for their hearts and ends the quest. The quest is
// ended and saved first: a save that fails trades nothing.
func (rt *questRuntime) exchange(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, q *quest.Quest, n int) {
	r, id := q.Rule, e.CharacterID
	if !rt.finishExchange(ctx, sess, e, q) {
		return
	}
	rt.takeItem(ctx, id, r.From, n*r.Need)
	if !rt.addItem(ctx, id, r.Give, n) {
		rt.addItem(ctx, id, r.From, n*r.Need)
		t.pending, t.stage = q.ID, talkDone
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_INVENTORY_FULL"))
		return
	}
	rt.deps.Logger.Info("quest: exchanged", "character_id", id, "quest", q.Code, "item", r.Give, "count", n)
	t.pending, t.stage = q.ID, talkDone
	okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_ACHIEVED"))
}

func (rt *questRuntime) finishExchange(ctx context.Context, sess *gateway.Session, e world.Entity, q *quest.Quest) bool {
	ql, err := rt.logOf(ctx, e.CharacterID)
	if err != nil {
		return false
	}
	ql.wmu.Lock()
	ql.mu.Lock()
	var prev quest.State
	if s := ql.log[q.ID]; s != nil {
		prev = s.Clone()
	}
	ok := quest.Finish(ql.log, q)
	ql.mu.Unlock()
	if ok {
		if _, err := rt.persistLocked(ctx, e.CharacterID, ql, q.ID); err != nil {
			ql.mu.Lock()
			ql.log[q.ID] = &prev
			ql.mu.Unlock()
			ok = false
		}
	}
	ql.wmu.Unlock()
	if ok {
		rt.sendUpdate(sess, quest.UpdateDropped, q, nil)
		rt.refreshMarks(ctx, sess, e.CharacterID, e.Level)
	}
	return ok
}

// answerOld is the answer to a page of oldAtNPC's.
func (rt *questRuntime) answerOld(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, resp int) {
	q := rt.cat.ByID[t.pending]
	if q == nil || q.Rule == nil || ql.snapshot(q.ID).Status != quest.StatusAchieving {
		return
	}
	id := e.CharacterID
	switch t.stage {
	case talkExchange:
		i := resp - quest.RespListBase
		if i < 0 || i >= len(q.Rule.Tiers) {
			return
		}
		tier := q.Rule.Tiers[i]
		t.stage = talkDone
		k := compositeKeeperNow()
		if rt.countItem(ctx, id, q.Rule.From) < tier.Count || k == nil || !questGrant(id, q.ID) {
			okPage(sess, q.MenuText(t.npc, quest.MenuShort))
			return
		}
		if !rt.finishExchange(ctx, sess, e, q) {
			rt.terminate(ctx, sess, e, t)
			return
		}
		k.UseQuestGrant(id, q.ID)
		rt.takeItem(ctx, id, q.Rule.From, tier.Count)
		if rt.deps.Skills != nil {
			if _, err := rt.deps.Skills.AddSkillPoints(ctx, id, tier.SP); err != nil {
				rt.deps.Logger.Warn("quest: paying SP failed", "character_id", id, "quest", q.Code, "err", err)
			}
		}
		rt.deps.Logger.Info("quest: exchanged", "character_id", id, "quest", q.Code, "count", tier.Count, "sp", tier.SP)
		okPage(sess, q.MenuText(t.npc, "BASIC_MENUSTRING_ACHIEVED"))
	case talkRelay:
		pages := q.MenuTexts(t.npc, quest.MenuPage)
		if t.page+1 < len(pages) {
			if resp == quest.RespListBase {
				t.page++
				relayPage(sess, q, t)
			}
			return
		}
		if resp != quest.RespAccept && resp != quest.RespDeny {
			return
		}
		t.stage = talkDone
		if resp == quest.RespDeny {
			okPage(sess, q.MenuText(t.npc, quest.MenuRefuse))
			return
		}
		rt.handOver(ctx, sess, e, t, ql, q)
	}
}

// handOver is a relay NPC taking what it was brought and giving the next.
func (rt *questRuntime) handOver(ctx context.Context, sess *gateway.Session, e world.Entity, t *questTalk, ql *questLog, q *quest.Quest) {
	id := e.CharacterID
	st := ql.snapshot(q.ID)
	i := quest.Relay(q, &st)
	if i+1 >= len(q.Missions) || q.Missions[i].NPC != t.npc {
		return
	}
	for _, it := range q.Missions[i].Deliver {
		if rt.countItem(ctx, id, it.Code) < it.Count {
			okPage(sess, q.MenuText(t.npc, quest.MenuRefuse))
			return
		}
	}
	// One item turns into the other (the original mutates it in its slot),
	// so no room is needed.
	var take, give []quest.ItemCount
	if !rt.change(ctx, sess, id, ql, q, func(*quest.State) { take, give, _ = quest.StepRelay(ql.log, q, i) }) || take == nil {
		return
	}
	for _, it := range take {
		rt.takeItem(ctx, id, it.Code, it.Count)
	}
	for _, it := range give {
		rt.addItem(ctx, id, it.Code, it.Count)
	}
	rt.deps.Logger.Info("quest: handed over", "character_id", id, "quest", q.Code, "mission", i)
	t.notice = q.MenuText(t.npc, quest.MenuTakeNotice)
	okPage(sess, q.MenuText(t.npc, quest.MenuTake))
	rt.refreshMarks(ctx, sess, id, e.Level)
}

func relayPage(sess *gateway.Session, q *quest.Quest, t *questTalk) {
	pages := q.MenuTexts(t.npc, quest.MenuPage)
	if t.page >= len(pages) {
		return
	}
	lines := []string{quest.LineNext}
	if t.page == len(pages)-1 {
		lines = []string{quest.LineAccept, quest.LineDeny}
	}
	sess.Send(&proto.Packet{Opcode: quest.OpTalkPage, Data: quest.EncodeTalkPage(quest.PageList, pages[t.page], lines)})
}

// spoiled ends a RuleSpoil quest whose Minutes are over (s:0x898b80, case
// 14): what was gathered is worthless and the quest can be taken again.
func (rt *questRuntime) spoiled(ctx context.Context, e world.Entity, ql *questLog, q *quest.Quest) {
	id := e.CharacterID
	ql.mu.Lock()
	take := quest.Abandon(ql.log, q)
	ql.mu.Unlock()
	if take == nil {
		return
	}
	for _, it := range take {
		rt.takeItem(ctx, id, it.Code, -1)
	}
	rt.addItem(ctx, id, q.Rule.Junk, 1)
	_, _ = rt.persist(ctx, id, ql, q.ID)
	questNotice(e.Session, q.Rule.Text(quest.TextOver))
	rt.sendUpdate(e.Session, quest.UpdateRemove, q, nil)
	rt.refreshMarks(ctx, e.Session, id, e.Level)
	rt.deps.Logger.Info("quest: spoiled", "character_id", id, "quest", q.Code)
}
