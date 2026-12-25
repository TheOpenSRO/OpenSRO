package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// Round 1095: the older quests' behaviours, on made-up quests.

func (w *ruleWorld) kill(n, level int) {
	for i := 0; i < n; i++ {
		questOnKill(w.ctx, w.me().Session, w.id, combat.Monster{CodeName: "MOB_ANY", Level: level, Zone: w.me().Zone})
	}
}

// luck makes the kill rolls answer by w.n as well.
func (w *ruleWorld) luck() { w.rt.deps.Roll = func(rate float64) bool { return float64(w.n) < rate } }

// shut answers a closing page's OK.
func (w *ruleWorld) shut() { w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase}) }

func (w *ruleWorld) say(t *testing.T, resp int) (string, []string) {
	t.Helper()
	w.cl.send(quest.OpTalkAnswer, []byte{byte(resp)})
	return pageOf(t, w.cl.next(quest.OpTalkPage).Data)
}

func exchangeQuest(q *quest.Quest) {
	q.AchievementLimit, q.ConditionMask = 0, quest.QSCLevel
	q.Missions = []quest.Mission{{Type: quest.MissionGatherFromMonster, Text: "SN_CON", Item: "ITEM_T_FROM", Count: 40, MonsterClass: -1}}
	q.Menus["NPC_T_GIVER"] = append(q.Menus["NPC_T_GIVER"], quest.MenuText{Key: "BASIC_MENUSTRING_NOT_ACHIEVED", Text: "SN_FEW"},
		quest.MenuText{Key: "BASIC_MENUSTRING_ACHIEVED", Text: "SN_THANKS"}, quest.MenuText{Key: quest.MenuHoldFull, Text: "SN_HELD"},
		quest.MenuText{Key: "BASIC_MENUSTRING_AT_ACCEPT", Text: "SN_YES"})
	q.Rule = &quest.Rule{Kind: quest.RuleExchange, From: "ITEM_T_FROM", Give: "ITEM_T_GIVE", Need: 10, Chance: 5, Cap: 25, Hold: 3, Texts: map[string]string{}}
}

func TestQuestExchange(t *testing.T) {
	w := startRuleWorld(t, exchangeQuest)
	w.luck()
	w.pickSolo(t)
	w.say(t, quest.RespAccept)
	w.shut()
	level := w.me().Level
	w.n = 99
	w.kill(3, level)
	if w.has("ITEM_T_FROM") != 0 {
		t.Fatal("a failed roll dropped one")
	}
	w.n = 0
	w.kill(9, level)
	if text, _ := w.pickSolo(t); text != "SN_FEW" || w.has("ITEM_T_FROM") != 9 {
		t.Fatalf("%q with %d", text, w.has("ITEM_T_FROM"))
	}
	w.shut()
	w.kill(30, level)
	if st := w.ql.snapshot(904); w.has("ITEM_T_FROM") != 25 || st.Status != quest.StatusAchieving || st.Counts[0] != 25 {
		t.Fatalf("%d held at a cap of 25, %+v", w.has("ITEM_T_FROM"), st)
	}
	if text, _ := w.pickSolo(t); text != "SN_THANKS" {
		t.Fatalf("handed in: %q", text)
	}
	if w.has("ITEM_T_FROM") != 5 || w.has("ITEM_T_GIVE") != 2 {
		t.Errorf("%d and %d after the trade", w.has("ITEM_T_FROM"), w.has("ITEM_T_GIVE"))
	}
	w.shut()
	// It is offered again, and stops at the most that may be held.
	if text, _ := w.pickSolo(t); text != "SN_TALK_QT_SOLO_01" {
		t.Fatalf("not offered again: %q", text)
	}
	w.say(t, quest.RespAccept)
	w.shut()
	w.rt.addItem(w.ctx, w.id, "ITEM_T_GIVE", 1)
	if text, _ := w.pickSolo(t); text != "SN_HELD" {
		t.Errorf("with three held: %q", text)
	}
}

func TestQuestExchangeByLevel(t *testing.T) {
	w := startRuleWorld(t, exchangeQuest)
	w.luck()
	w.start()
	w.n = 3
	w.kill(1, w.me().Level+60) // the window's floor, a tenth: under one percent
	if n := w.has("ITEM_T_FROM"); n != 0 {
		t.Errorf("%d from far above", n)
	}
	w.kill(1, w.me().Level+15) // 0.9 of 5 is 4.5, cut to 4
	if n := w.has("ITEM_T_FROM"); n != 1 {
		t.Errorf("%d from a little above", n)
	}
	w.n = 4
	w.kill(1, w.me().Level+15)
	if n := w.has("ITEM_T_FROM"); n != 1 {
		t.Error("the half percent counted")
	}
}

func TestQuestRelay(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.QuestNPCs = []string{"NPC_T_GIVER", "NPC_T_SECOND"}
		q.CompleteNPCs = []string{"NPC_T_LAST"}
		menu := func(k, v string) {
			q.Menus["NPC_T_GIVER"] = append(q.Menus["NPC_T_GIVER"], quest.MenuText{Key: k, Text: v})
		}
		menu(quest.MenuPage, "SN_P1")
		menu(quest.MenuPage, "SN_P2")
		menu(quest.MenuTake, "SN_TAKEN")
		menu(quest.MenuRefuse, "SN_NO")
		menu(quest.MenuAgain, "SN_AGAIN")
		q.Missions = []quest.Mission{
			{Index: 0, Type: quest.MissionDeliverItem, Text: "SN_1", NPC: "NPC_T_GIVER", Count: 1, Deliver: []quest.ItemCount{{Code: "ITEM_T_FROM", Count: 1}}},
			{Index: 1, Type: quest.MissionDeliverItem, Text: "SN_2", NPC: "NPC_T_LAST", Count: 1, Deliver: []quest.ItemCount{{Code: "ITEM_T_GIVE", Count: 1}}}}
		q.Rule = &quest.Rule{Kind: quest.RuleRelay, Texts: map[string]string{}}
	})
	w.start()
	w.rt.addItem(w.ctx, w.id, "ITEM_T_FROM", 1)
	st := w.ql.snapshot(904)
	if v := w.rt.view(w.q, &st); len(v.Missions) != 1 || v.Missions[0].Text != "SN_1" {
		t.Fatalf("shown %+v", v.Missions)
	}
	if text, lines := w.pickSolo(t); text != "SN_P1" || len(lines) != 1 {
		t.Fatalf("%q %q", text, lines)
	}
	if text, lines := w.say(t, quest.RespListBase); text != "SN_P2" || len(lines) != 2 {
		t.Fatalf("%q %q", text, lines)
	}
	if text, _ := w.say(t, quest.RespDeny); text != "SN_NO" || w.has("ITEM_T_FROM") != 1 {
		t.Fatalf("%q", text)
	}
	w.shut()
	w.pickSolo(t)
	w.say(t, quest.RespListBase)
	if text, _ := w.say(t, quest.RespAccept); text != "SN_TAKEN" || w.has("ITEM_T_FROM") != 0 || w.has("ITEM_T_GIVE") != 1 {
		t.Fatalf("%q, %d and %d", text, w.has("ITEM_T_FROM"), w.has("ITEM_T_GIVE"))
	}
	w.shut()
	st = w.ql.snapshot(904)
	if v := w.rt.view(w.q, &st); len(v.Missions) != 1 || v.Missions[0].Text != "SN_2" {
		t.Errorf("then shown %+v", v.Missions)
	}
	if text, _ := w.pickSolo(t); text != "SN_AGAIN" || w.has("ITEM_T_GIVE") != 1 {
		t.Errorf("a second visit: %q", text)
	}
}

func TestQuestSpoil(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions = []quest.Mission{{Type: quest.MissionGatherFromMonster, Text: "SN_CON", Targets: []string{"MOB_T"}, Rates: []float64{20}, Item: "ITEM_T_GIVE", Count: 1, MonsterClass: -1}}
		q.Rule = &quest.Rule{Kind: quest.RuleSpoil, Minutes: 15, Junk: "ITEM_T_JUNK", Texts: map[string]string{quest.TextOver: "SN_BAD"}}
	})
	w.luck()
	w.start()
	if st := w.ql.snapshot(904); st.Left != 0 {
		t.Fatalf("the clock runs before there is anything: %+v", st)
	}
	questOnKill(w.ctx, w.me().Session, w.id, combat.Monster{CodeName: "MOB_T", Zone: w.me().Zone})
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid || st.Left != 900 || w.has("ITEM_T_GIVE") != 1 {
		t.Fatalf("%+v with %d", st, w.has("ITEM_T_GIVE"))
	}
	w.tick(time.Now(), 899)
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid {
		t.Fatalf("over too soon: %+v", st)
	}
	w.tick(time.Now(), 1)
	if w.has("ITEM_T_GIVE") != 0 || w.has("ITEM_T_JUNK") != 1 {
		t.Errorf("%d good, %d bad", w.has("ITEM_T_GIVE"), w.has("ITEM_T_JUNK"))
	}
	w.ql.mu.Lock()
	defer w.ql.mu.Unlock()
	if w.ql.log.Active(904) {
		t.Error("still under way")
	}
}
