package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1035: the quests' own behaviours, on a made-up quest.

type ruleWorld struct {
	*reviewQuestWorld
	rt  *questRuntime
	ql  *questLog
	q   *quest.Quest
	mon *combat.Hub
	n   int // what the engine's roll answers
}

func startRuleWorld(t *testing.T, shape func(*quest.Quest)) *ruleWorld {
	t.Helper()
	w := &ruleWorld{reviewQuestWorld: startQuestWorld(t, quest.NewMemStore(), quest819Catalog(shape), nil), mon: combat.NewHub()}
	w.rt = questRT.Load()
	w.rt.deps.Monsters = w.mon
	w.rt.deps.Intn = func(int) int { return w.n }
	w.rt.deps.Items.(*refdata.MemStore).ImportItems(w.ctx, []refdata.Item{
		{ID: 7101, CodeName: "ITEM_T_USE", MaxStack: 50}, {ID: 7102, CodeName: "ITEM_T_GIVE", MaxStack: 50},
		{ID: 7103, CodeName: "ITEM_T_FROM", MaxStack: 50}, {ID: 7104, CodeName: "ITEM_T_JUNK", MaxStack: 50}})
	w.q = w.rt.cat.ByID[904]
	w.ql, _ = w.rt.logOf(w.ctx, w.id)
	return w
}

func (w *ruleWorld) me() world.Entity { e, _ := w.hub.FindByName("Aria"); return e }

func (w *ruleWorld) start() { w.ql.mu.Lock(); quest.Start(w.ql.log, w.q); w.ql.mu.Unlock() }

func (w *ruleWorld) use(t *testing.T, target int64) string {
	t.Helper()
	me := w.me()
	act, why := w.rt.planUse(w.ctx, me.Session, me, w.ql, w.q, w.ql.snapshot(w.q.ID), target)
	if act != nil {
		act()
	}
	return why
}

func (w *ruleWorld) has(code string) int { return w.rt.countItem(w.ctx, w.id, code) }

// tick runs n seconds of the clocks from at.
func (w *ruleWorld) tick(at time.Time, n int) {
	for i := 0; i < n; i++ {
		w.rt.tickRules(w.ctx, at)
	}
}

func placeQuest(q *quest.Quest) {
	q.Missions = []quest.Mission{{Type: quest.MissionChangeItem, Text: "SN_CON", Item: "ITEM_T_GIVE", Count: 2}}
	q.Rule = &quest.Rule{Kind: quest.RulePlace, Use: "ITEM_T_USE", Give: "ITEM_T_GIVE", Need: 2,
		Texts: map[string]string{quest.TextFar: "SN_FAR", quest.TextFail: "SN_FAIL", quest.TextEnough: "SN_ENOUGH", quest.TextBusy: "SN_BUSY"}}
}

func TestQuestRulePlace(t *testing.T) {
	w := startRuleWorld(t, placeQuest)
	w.start()
	region, x, z := regionLocalOf(w.me().Zone, w.me().Pos)
	w.q.Rule.Spots = []quest.Spot{{Region: region, X: x, Z: z, Radius: 20, Seconds: 10, Chance: 51}}
	w.moveTo(90, 0)
	if why := w.use(t, 0); why != "SN_FAR" {
		t.Fatalf("away from the place: %q", why)
	}
	w.moveTo(50, 0)
	now := time.Now()
	w.n = 51 // of 101, not under 51
	if why := w.use(t, 0); why != "" {
		t.Fatalf("refused: %q", why)
	}
	bar := w.cl.next(quest.OpUseBar).Data
	if len(bar) != 5 || bar[4] != 10 {
		t.Fatalf("bar % x", bar)
	}
	if why := w.use(t, 0); why != "SN_BUSY" {
		t.Errorf("a second use beside it: %q", why)
	}
	w.tick(now.Add(5*time.Second), 1)
	if w.has("ITEM_T_GIVE") != 0 {
		t.Error("made before its time")
	}
	w.tick(now.Add(11*time.Second), 1)
	if got, _ := readString(w.cl.next(quest.OpEventMessage).Data); got != "SN_FAIL" || w.has("ITEM_T_GIVE") != 0 {
		t.Errorf("failed roll: %q, %d made", got, w.has("ITEM_T_GIVE"))
	}
	w.n = 50
	for i := 0; i < 2; i++ {
		if why := w.use(t, 0); why != "" {
			t.Fatalf("refused: %q", why)
		}
		w.tick(time.Now().Add(11*time.Second), 1)
	}
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid || w.has("ITEM_T_GIVE") != 2 {
		t.Errorf("%+v with %d", st, w.has("ITEM_T_GIVE"))
	}
	if why := w.use(t, 0); why != "SN_ENOUGH" {
		t.Errorf("past the need: %q", why)
	}
}

// Round 1171: a use called off makes nothing.
func TestQuestUseStopped(t *testing.T) {
	w := startRuleWorld(t, placeQuest)
	w.start()
	region, x, z := regionLocalOf(w.me().Zone, w.me().Pos)
	w.q.Rule.Spots = []quest.Spot{{Region: region, X: x, Z: z, Radius: 20, Seconds: 10, Chance: 101}}
	if why := w.use(t, 0); why != "" {
		t.Fatalf("refused: %q", why)
	}
	w.rt.stopUse(w.id, w.q.ID+1)
	if why := w.use(t, 0); why != "SN_BUSY" {
		t.Errorf("another quest's cancel stopped it: %q", why)
	}
	w.rt.stopUse(w.id, w.q.ID)
	w.tick(time.Now().Add(11*time.Second), 1)
	if w.has("ITEM_T_GIVE") != 0 {
		t.Error("made after the cancel")
	}
	if why := w.use(t, 0); why != "" {
		t.Errorf("used again: %q", why)
	}
}

func TestQuestRuleInTurn(t *testing.T) {
	w := startRuleWorld(t, placeQuest)
	region, x, z := regionLocalOf(w.me().Zone, w.me().Pos)
	here := quest.Spot{Region: region, X: x, Z: z, Radius: 20}
	away := here
	away.X += 300
	r := &quest.Rule{InTurn: true, Spots: []quest.Spot{away, here}}
	if _, ok := spotAt(w.me(), r, 0); ok {
		t.Error("the second place served the first")
	}
	if _, ok := spotAt(w.me(), r, 1); !ok {
		t.Error("the second place refused its turn")
	}
}

func TestQuestRuleRollFrom(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		placeQuest(q)
		q.Rule.Kind, q.Rule.From, q.Rule.Junk, q.Rule.Chance = quest.RuleRoll, "ITEM_T_FROM", "ITEM_T_JUNK", 50
	})
	w.start()
	if why := w.use(t, 0); why != quest.NoticeCannotUse {
		t.Errorf("with nothing to turn over: %q", why)
	}
	w.rt.addItem(w.ctx, w.id, "ITEM_T_FROM", 2)
	w.n = 50
	w.use(t, 0)
	if w.has("ITEM_T_FROM") != 2 || w.has("ITEM_T_JUNK") != 1 || w.has("ITEM_T_GIVE") != 0 {
		t.Error("a failed roll")
	}
	w.n = 49
	w.use(t, 0)
	if w.has("ITEM_T_FROM") != 1 || w.has("ITEM_T_GIVE") != 1 {
		t.Error("a good roll")
	}
}

func trapQuest(q *quest.Quest) {
	q.Missions = []quest.Mission{{Type: quest.MissionCatchMonster, Text: "SN_CON", Count: 1}}
	q.Rule = &quest.Rule{Kind: quest.RuleTrap, Use: "ITEM_T_USE", Give: "ITEM_T_GIVE", Need: 1, Minutes: 15, Chance: 50, Radius: 300,
		Targets: []string{"MOB_T"}, Supply: 5, Daily: true, Texts: map[string]string{quest.TextFail: "SN_FAIL", quest.TextTen: "SN_TEN",
			quest.TextFive: "SN_FIVE", quest.TextOver: "SN_OVER", quest.TextDead: "SN_DEAD", quest.TextUsedUp: "SN_USEDUP",
			quest.TextReceive: "SN_RECEIVE", quest.TextGiven: "SN_GIVEN", quest.TextNoMore: "SN_NOMORE"}}
}

func (w *ruleWorld) mob(code string, level int, x float64) int64 {
	return w.mon.SpawnSpecies(w.me().Zone, combat.Species{CodeName: code, Level: level}, x, 0, 0, 100, 0, 0, 0).ID
}

func TestQuestRuleTrap(t *testing.T) {
	w := startRuleWorld(t, trapQuest)
	w.start()
	lv := w.me().Level
	if why := w.use(t, 0); why != quest.NoticeNoTarget {
		t.Errorf("no target: %q", why)
	}
	if why := w.use(t, w.mob("MOB_U", lv, 60)); why != quest.NoticeCannotUse {
		t.Errorf("another monster: %q", why)
	}
	if why := w.use(t, w.mob("MOB_T", lv, 500)); why != quest.NoticeTooFar {
		t.Errorf("far off: %q", why)
	}
	m := w.mob("MOB_T", lv+4, 60) // 50 - 3*4 = 38
	w.n = 38
	w.use(t, m)
	if _, still := w.mon.Get(m); !still || w.has("ITEM_T_GIVE") != 0 {
		t.Error("a failed throw took it")
	}
	w.n = 37
	w.use(t, m)
	if _, still := w.mon.Get(m); still || w.has("ITEM_T_GIVE") != 1 {
		t.Error("a good throw did not")
	}
	if st := w.ql.snapshot(904); st.Held != 1 || st.Left != 900 {
		t.Errorf("held %+v", st)
	}
	// Ten and five minutes left, and over.
	w.tick(time.Now(), 899)
	if st := w.ql.snapshot(904); st.Left != 1 || w.has("ITEM_T_GIVE") != 1 {
		t.Errorf("a second before: %+v", st)
	}
	w.tick(time.Now(), 1)
	var said []string
	for len(said) < 4 {
		k, _ := readString(w.cl.next(quest.OpEventMessage).Data)
		said = append(said, k)
	}
	if said[1] != "SN_TEN" || said[2] != "SN_FIVE" || said[3] != "SN_OVER" {
		t.Errorf("notices %q", said)
	}
	if st := w.ql.snapshot(904); st.Held != 0 || w.has("ITEM_T_GIVE") != 0 {
		t.Errorf("after its time: %+v with %d", st, w.has("ITEM_T_GIVE"))
	}
	// A death lets it go too.
	w.use(t, w.mob("MOB_T", lv, 60))
	w.hub.SetLifeState(w.id, world.LifeAlive, world.LifeDead, time.Now())
	w.tick(time.Now(), 1)
	if st := w.ql.snapshot(904); st.Held != 0 || w.has("ITEM_T_GIVE") != 0 {
		t.Errorf("after a death: %+v", st)
	}
}

// The trap brought in finishes the quest at its NPC; with none left the NPC
// gives more, once a day.
func TestQuestRuleTrapAtNPC(t *testing.T) {
	w := startRuleWorld(t, trapQuest)
	w.start()
	if text, lines := w.pickSolo(t); text != "SN_USEDUP" || len(lines) != 1 || lines[0] != "SN_RECEIVE" {
		t.Fatalf("%q %q", text, lines)
	}
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	if text, _ := pageOf(t, w.cl.next(quest.OpTalkPage).Data); text != "SN_GIVEN" || w.has("ITEM_T_USE") != 5 {
		t.Fatalf("%q with %d", text, w.has("ITEM_T_USE"))
	}
	w.rt.takeItem(w.ctx, w.id, "ITEM_T_USE", -1)
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	if text, _ := w.pickSolo(t); text != "SN_NOMORE" {
		t.Fatalf("a second time that day: %q", text)
	}
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	w.use(t, w.mob("MOB_T", 1, 60))
	w.openTalk(t)
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	w.cl.next(quest.OpRewardWindow)
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid || st.Left != 0 || w.has("ITEM_T_GIVE") != 0 {
		t.Errorf("%+v with %d", st, w.has("ITEM_T_GIVE"))
	}
}

func TestQuestTimeLimit(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) { q.LimitMinutes = 2 })
	w.start()
	w.tick(time.Now(), 119)
	if st := w.ql.snapshot(904); st.Left != 1 {
		t.Fatalf("%+v", st)
	}
	w.tick(time.Now(), 1)
	w.ql.mu.Lock()
	active := w.ql.log.Active(904)
	w.ql.mu.Unlock()
	if active {
		t.Error("still under way past its time")
	}
}

func TestQuestConvertKill(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions = []quest.Mission{{Type: quest.MissionChangeItem, Item: "ITEM_T_GIVE", Count: 2},
			{Type: quest.MissionKillMonster, Targets: []string{"MOB_T"}, Count: 3}}
		q.Rule = &quest.Rule{Kind: quest.RuleConvert, From: "ITEM_T_FROM", Give: "ITEM_T_GIVE", Need: 2, Texts: map[string]string{}}
	})
	w.start()
	w.rt.addItem(w.ctx, w.id, "ITEM_T_FROM", 2)
	for i := 0; i < 3; i++ {
		questOnKill(w.ctx, w.me().Session, w.id, combat.Monster{CodeName: "MOB_T", Zone: w.me().Zone})
	}
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid || w.has("ITEM_T_FROM") != 0 || w.has("ITEM_T_GIVE") != 2 {
		t.Errorf("%+v, %d and %d", st, w.has("ITEM_T_FROM"), w.has("ITEM_T_GIVE"))
	}
}

func TestQuestUniqueDeath(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions = []quest.Mission{{Type: quest.MissionGatherFromMonster, Targets: []string{"MOB_T"}, Rates: []float64{0}, Item: "ITEM_T_GIVE", Count: 1}}
		q.Rule = &quest.Rule{Kind: quest.RuleUnique, From: "ITEM_T_FROM", Give: "ITEM_T_GIVE", Targets: []string{"MOB_T"}, Need: 1, Texts: map[string]string{}}
	})
	w.start()
	kill := combat.Monster{CodeName: "MOB_T", Rarity: RarityUnique, Zone: w.me().Zone}
	questOnKill(w.ctx, w.me().Session, w.id, kill)
	if w.has("ITEM_T_GIVE") != 0 {
		t.Error("without the seal")
	}
	w.rt.addItem(w.ctx, w.id, "ITEM_T_FROM", 1)
	questOnKill(w.ctx, w.me().Session, w.id, kill)
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid || w.has("ITEM_T_FROM") != 0 {
		t.Errorf("%+v", st)
	}
}

func TestQuestPlayerKill(t *testing.T) {
	// Where startQuestWorld puts Aria. The quest is whole before the server
	// reads it.
	region, _, _ := regionLocalOf("jangan", world.Position{X: 50})
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions = []quest.Mission{{Type: quest.MissionKillPlayer, Count: 2, Kill: &quest.PlayerKill{Region: region, Level: 5, Jobs: []int{2}}}}
	})
	w.start()
	v := world.Entity{CharacterID: 99, Level: 5, Zone: w.me().Zone, Pos: w.me().Pos}
	questOnPlayerKill(w.ctx, w.me(), v, 1)
	v.Level = 4
	questOnPlayerKill(w.ctx, w.me(), v, 2)
	if st := w.ql.snapshot(904); st.Counts[0] != 0 {
		t.Errorf("another job or a low level counted: %+v", st)
	}
	v.Level = 5
	questOnPlayerKill(w.ctx, w.me(), v, 2)
	questOnPlayerKill(w.ctx, w.me(), v, 2)
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid {
		t.Errorf("%+v", st)
	}
}

// A conversation is a whole quest: refused, then to its end.
func TestQuestRuleTalk(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions, q.AchievementLimit, q.ConditionMask = nil, 1, quest.QSCLevel
		q.Reward = quest.Reward{Items: []quest.RewardItem{{Code: "ITEM_T_GIVE", Count: 1}}}
		q.Rule = &quest.Rule{Kind: quest.RuleTalk, Pages: []string{"SN_1|?", "SN_2|SN_L", "SN_3|" + quest.LineOK},
			Texts: map[string]string{quest.TextDeny: "SN_NO", quest.TextOK: "SN_DONE"}}
	})
	if text, lines := w.pickSolo(t); text != "SN_1" || len(lines) != 2 {
		t.Fatalf("%q %q", text, lines)
	}
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespDeny})
	if text, _ := pageOf(t, w.cl.next(quest.OpTalkPage).Data); text != "SN_NO" {
		t.Fatalf("refused %q", text)
	}
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	w.pickSolo(t)
	for _, want := range []string{"SN_2", "SN_3"} {
		w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
		if text, _ := pageOf(t, w.cl.next(quest.OpTalkPage).Data); text != want {
			t.Fatalf("%q, want %q", text, want)
		}
	}
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	if k, _ := readString(w.cl.next(quest.OpEventMessage).Data); k != "SN_DONE" {
		t.Errorf("notice %q", k)
	}
	if st := w.ql.snapshot(904); st.Achieved != 1 || w.has("ITEM_T_GIVE") != 1 {
		t.Errorf("%+v with %d", st, w.has("ITEM_T_GIVE"))
	}
}

func TestQuestWaitingWay(t *testing.T) {
	w := startRuleWorld(t, func(q *quest.Quest) {
		q.Missions = []quest.Mission{{Type: quest.MissionGatherFromMonster, Text: "SN_F", Item: "ITEM_T_GIVE", Count: 9}, {Index: 1, Type: quest.MissionTimeCheck, Text: "SN_W", Count: 1}}
		q.Rule = &quest.Rule{Kind: quest.RuleWait, Minutes: 1, Texts: map[string]string{quest.TextReceive: "SN_WAIT", quest.TextOver: "SN_OVER"}}
	})
	if _, lines := w.pickSolo(t); len(lines) != 3 || lines[1] != "SN_WAIT" {
		t.Fatalf("%q", lines)
	}
	w.cl.send(quest.OpTalkAnswer, []byte{quest.RespListBase + 1})
	w.cl.next(quest.OpTalkPage)
	st := w.ql.snapshot(904)
	if v := w.rt.view(w.q, &st); st.Left != 60 || len(v.Missions) != 1 || v.Missions[0].Text != "SN_W" || !v.Timed {
		t.Fatalf("%+v %+v", st, w.rt.view(w.q, &st))
	}
	w.tick(time.Now(), 60)
	if st := w.ql.snapshot(904); st.Status != quest.StatusAchievedButNotPaid {
		t.Errorf("%+v", st)
	}
}
