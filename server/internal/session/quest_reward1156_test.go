package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// Round 1156: a reward the player picks from gives exactly the picked item,
// one of the list and of the character's race; another number is refused.
func TestQuestRewardIsPicked(t *testing.T) {
	ctx := context.Background()
	ref := refdata.NewMemStore()
	if err := ref.ImportItems(ctx, []refdata.Item{{ID: 1, CodeName: "CH_A", Country: 0}, {ID: 2, CodeName: "CH_B", Country: 0},
		{ID: 3, CodeName: "EU_A", Country: 1}, {ID: 4, CodeName: "ANY", Country: 3}, {ID: 5, CodeName: "OTHER"}}); err != nil {
		t.Fatal(err)
	}
	rt := &questRuntime{deps: QuestDeps{Items: ref}}
	q := &quest.Quest{Reward: quest.Reward{Pick: 1, PickRace: true,
		Items: []quest.RewardItem{{Code: "CH_A", Count: 1}, {Code: "CH_B", Count: 1}, {Code: "EU_A", Count: 1}, {Code: "ANY", Count: 1}}}}
	for _, c := range []struct {
		name   string
		race   int
		chosen []uint32
		want   string
	}{
		{"one of its own race", 0, []uint32{2}, "CH_B"},
		{"one for either race", 1, []uint32{4}, "ANY"},
		{"none", 0, nil, ""},
		{"two", 0, []uint32{1, 2}, ""},
		{"the other race's", 0, []uint32{3}, ""},
		{"not of the list", 0, []uint32{5}, ""},
	} {
		got, ok := rt.rewardItems(ctx, q, c.chosen, c.race)
		if ok != (c.want != "") || (ok && (len(got) != 1 || got[0].Code != c.want)) {
			t.Errorf("%s: %v %v", c.name, got, ok)
		}
	}
	if rewardSlots(q) != 1 {
		t.Errorf("room for %d", rewardSlots(q))
	}
	q.Reward.Pick = 2
	if _, ok := rt.rewardItems(ctx, q, []uint32{1, 1}, 0); ok {
		t.Error("the same item twice was taken as two")
	}
	q.Reward.Pick = 0
	if got, ok := rt.rewardItems(ctx, q, nil, 0); !ok || len(got) != 4 || rewardSlots(q) != 4 {
		t.Errorf("a reward of everything gave %v", got)
	}
}
