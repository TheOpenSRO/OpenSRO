package quest

import "testing"

// Round 1156: the reward table's pick columns, through the exporter's build
// and the catalogue's files.
func TestRewardPickIsKept(t *testing.T) {
	quests, _, err := Build(Inputs{
		QuestData: [][]string{{"1", "10", "QT_A", "1", "k", "SN_A", "xxx", "xxx", "xxx", "xxx", "xxx"}},
		Rewards:   [][]string{{"10", "QT_A", "1", "0", "1", "1", "1", "1", "0", "0", "0", "0", "0"}},
		RewardItems: [][]string{{"10", "QT_A", "0", "ITEM_X", "xxx", "xxx", "0", "1", "0"},
			{"10", "QT_A", "0", "ITEM_Y", "xxx", "xxx", "0", "1", "0"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := WriteDir(dir, quests); err != nil {
		t.Fatal(err)
	}
	cat, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := cat.ByID[10].Reward
	if r.Pick != 1 || !r.PickRace || len(r.Items) != 2 || !r.Items[1].Choice {
		t.Fatalf("reward %+v", r)
	}
}
