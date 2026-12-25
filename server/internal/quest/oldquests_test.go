package quest

import (
	"reflect"
	"testing"
)

// Round 1095: the four quests stated in oldquests.go.

func oldQuest(t *testing.T, code string) *Quest {
	t.Helper()
	for _, sp := range oldQuests() {
		if sp.quest == code {
			r := sp.rule
			q := &Quest{ID: 5, Code: code, Rule: &r, Race: -1, Source: SourceCompiled}
			if code == "QSP_ALL_POTION_3" {
				q.Reward.Items = []RewardItem{{Code: "S", Count: 1200, Need: 100}, {Code: "S", Count: 2800, Need: 200}}
			}
			sp.fix(q)
			for i := range q.Missions {
				q.Missions[i].Index = i
			}
			return q
		}
	}
	t.Fatalf("no %s", code)
	return nil
}

func TestOldQuestRulesRoundTrip(t *testing.T) {
	for _, code := range []string{"QSP_ALL_POTION_1", "QSP_ALL_POTION_3", "QNO_WC_SOLDIER_SO_1", "QNO_WC_PRIEST3_1"} {
		q := oldQuest(t, code)
		got, err := decodeRule(q.Rule.Kind, q.Rule.encode())
		if err != nil || !reflect.DeepEqual(got, q.Rule) {
			t.Errorf("%s: %+v, want %+v (%v)", code, got, q.Rule, err)
		}
		for _, npc := range q.StartNPCs {
			if q.MenuText(npc, "BASIC_MENUSTRING_REQUEST_ACCEPT_QUEST") == "" || q.MenuText(npc, "BASIC_MENUSTRING_ACHIEVED") == "" {
				t.Errorf("%s has nothing to say at %s", code, npc)
			}
		}
	}
}

func TestRelayInTurn(t *testing.T) {
	q := oldQuest(t, "QNO_WC_SOLDIER_SO_1")
	l := Log{}
	s, give := Start(l, q)
	if len(give) != 1 || give[0].Code != "ITEM_QNO_WC_SOLDIER_SO_1_01" {
		t.Fatalf("given %+v at the start", give)
	}
	if _, _, ok := StepRelay(l, q, 1); ok {
		t.Error("the second hand took it before the first")
	}
	for i := 0; i < 2; i++ {
		take, next, ok := StepRelay(l, q, i)
		if !ok || take[0].Code != q.Missions[i].Deliver[0].Code || next[0].Code != q.Missions[i+1].Deliver[0].Code {
			t.Fatalf("step %d: %+v for %+v, %v", i, next, take, ok)
		}
	}
	if _, _, ok := StepRelay(l, q, 2); ok || Relay(q, s) != 2 || s.Status != StatusAchieving {
		t.Errorf("the last delivery is the giver's own: %+v", s)
	}
}

func TestExchangeCount(t *testing.T) {
	r := oldQuest(t, "QSP_ALL_POTION_1").Rule
	for _, c := range [][3]int{{9, 0, 0}, {10, 0, 1}, {300, 0, 30}, {300, 28, 2}, {50, 30, 0}, {25, 0, 2}} {
		if got := r.Exchange(c[0], c[1]); got != c[2] {
			t.Errorf("%d hearts with %d potions: %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

func TestSeedQuestNeedsItsGrant(t *testing.T) {
	q := oldQuest(t, "QSP_ALL_POTION_3")
	c := NewCatalog([]*Quest{q})
	p := Player{Level: 50}
	if got := c.CanStart(p, Log{}, q, "NPC_CH_POTION"); got == OK {
		t.Error("offered without the premium's grant")
	}
	p.Grant = func(int64) bool { return true }
	if got := c.CanStart(p, Log{}, q, "NPC_CH_POTION"); got != OK {
		t.Errorf("refused with it: %v", got)
	}
	if !reflect.DeepEqual(q.Rule.Tiers, []Tier{{100, 1200}, {200, 2800}}) || len(q.Reward.Items) != 0 {
		t.Errorf("tiers %+v, items %+v", q.Rule.Tiers, q.Reward.Items)
	}
}
