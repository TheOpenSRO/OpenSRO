package main

import (
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

func TestMapSections(t *testing.T) {
	src := memory{"guide.txt": "a.txt\r\nb.txt", "a.txt": "1\tFirst\r\n", "b.txt": "1\tSecond"}
	got, err := mapSections(src, "guide", "A", "B")
	if err != nil || got != "#section\tA\r\n1\tFirst\r\n#section\tB\r\n1\tSecond\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	for _, index := range []string{"a.txt", "a.txt\na.txt", "a.txt\nc.txt"} {
		src["guide.txt"] = index
		if _, err := mapSections(src, "guide", "A", "B"); err == nil {
			t.Errorf("accepted %q", index)
		}
	}
}

func TestMapQuestFallback(t *testing.T) {
	const monster = "1\tMonster\tM_A\tfloor\tsub\t0\t0\t0\t0\t0\t0\t0\t20\t10\t1\r\n"
	const loc = "1\tQuest\tOLD\t0\tfloor\t0\t0\t0\t0\t0\t0\tM_A\r\n"
	const active = "1\tPin\tACTIVE\t1\tfield\t0\t0\t1\t1\t8\t9\tLABEL\r\n"
	guide := "#section\tMONSTER\r\n" + monster + "#section\tQUEST\r\n" + active + "0" + loc[1:]
	old := "#section\t QUEST\t0\r\n" + loc + active + strings.Replace(loc, "OLD", "ABSENT", 1)
	ms := []quest.Mission{{Type: quest.MissionGatherFromMonster, Targets: []string{"M_A", "M_A", "M_UNKNOWN"}}}
	catalog := quest.NewCatalog([]*quest.Quest{
		{ID: 1, Code: "OLD", Missions: ms}, {ID: 2, Code: "ACTIVE", Missions: ms}, {ID: 3, Code: "NEW", Missions: ms},
		{ID: 4, Code: "NO_TARGET", Missions: []quest.Mission{{Type: quest.MissionKillMonster, Targets: []string{"M_UNKNOWN"}}}},
	})
	got := missingQuestPlaces(guide, old, catalog)
	want := "#section\tQUEST\r\n" + loc + "1\tNEW\tNEW\t0\tfloor\t0\t0\t0\t0\t0\t0\tM_A\r\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if extra := missingQuestPlaces(guide+got, old, catalog); extra != "" {
		t.Fatalf("duplicated %q", extra)
	}
}

func TestDungeonMapScale(t *testing.T) {
	const row = "2001\tname\tB\t1\t2\t12\t8\t4\t256\t128\t0\t0\t0\t0\t0.0\tpath\t1"
	got, err := mapSections(memory{"map.txt": "Dungeonmap.txt", "Dungeonmap.txt": row}, "map", "Dungeonmap")
	if err != nil || got != "#section\tDungeonmap\r\n"+strings.Replace(row, "0.0", "0.125", 1)+"\r\n" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"2001\tname", strings.Replace(row, "\t128\t", "\t127\t", 1), strings.Replace(row, "\t8\t", "\t0\t", 1)} {
		if _, err := dungeonScales(bad); err == nil {
			t.Error("accepted invalid geometry")
		}
	}
}
