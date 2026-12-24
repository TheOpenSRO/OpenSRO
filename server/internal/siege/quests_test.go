package siege

import "testing"

func TestQuests1076(t *testing.T) {
	var q Quests
	q.Blow(-1, 7, 5)
	if who, _ := q.Kill(-1, QuestGate); who != 0 {
		t.Error("counted without any quest")
	}
	q.SetRewards([]QuestReward{
		{Kind: QuestGate, Target: 1, Type: QuestPaysSkillExp, Value: 15},
		{Kind: QuestPlayer, Target: 2, GoesOn: true, Type: QuestPaysItem, Item: 50, Value: 1},
		{Kind: QuestPlayer, Target: 2, GoesOn: true, Type: QuestPaysSkillExp, Value: 10},
	})
	// Who did the most has the kill, the first of two equals.
	q.Blow(-1, 7, 5)
	q.Blow(-1, 8, 5)
	if who, pays := q.Kill(-1, QuestGate); who != 7 || len(pays) != 1 || pays[0].Value != 15 {
		t.Errorf("the gate: %d %v", who, pays)
	}
	// Its wounds are forgotten and the count begins again.
	q.Blow(-1, 8, 1)
	if who, pays := q.Kill(-1, QuestGate); who != 8 || len(pays) != 1 {
		t.Errorf("the gate again: %d %v", who, pays)
	}
	kill := func() int {
		q.Blow(3, 7, 1)
		_, pays := q.Kill(3, QuestPlayer)
		return len(pays)
	}
	for i, want := range []int{0, 2, 0, 0} { // the second pays, and once
		if got := kill(); got != want {
			t.Errorf("kill %d pays %d, want %d", i+1, got, want)
		}
	}
	q.Clear()
	if kill() != 0 || kill() != 2 {
		t.Error("the counts do not begin again")
	}
	if who, _ := q.Kill(99, QuestPlayer); who != 0 {
		t.Error("a death without a blow counts")
	}
}
