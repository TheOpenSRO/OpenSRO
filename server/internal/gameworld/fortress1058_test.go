package gameworld

import (
	"os"
	"slices"
	"testing"
)

func TestFortressZones1058(t *testing.T) {
	zone := func(id int, code, world string) *EventZone {
		return &EventZone{ID: id, Str: [5]string{code, world}}
	}
	r := &Ref{EventZones: map[string]*EventZone{"GATE": zone(9, "BIG_GATE", "FORT_A"), "STONE": zone(4, "STONE_A", "FORT_A"),
		"NOWHERE": zone(5, "TOWER", "FORT_A"), "OTHER": zone(6, "STONE_B", "FORT_B"), "DOOR": zone(7, "DOOR", "xxx")},
		ZonePlaces: map[string]ZonePlace{"GATE": {X: 1}, "STONE": {X: 2}, "OTHER": {X: 3}, "DOOR": {X: 4}}}
	got, lost := r.FortressZones("FORT_A")
	if len(got) != 2 || got[0].ID != 4 || got[0].Structure() != "STONE_A" || got[0].Place.X != 2 || got[1].ID != 9 || !slices.Equal(lost, []string{"NOWHERE"}) {
		t.Errorf("%+v, without a place %v", got, lost)
	}
	if got, lost := r.FortressZones(""); got != nil || lost != nil {
		t.Error("no world has structures")
	}
}

// With the game's data (OPENSRO_GAMEWORLDS_DIR) it lists what a fortress has.
func TestFortressZonesOfTheData1058(t *testing.T) {
	dir := os.Getenv("OPENSRO_GAMEWORLDS_DIR")
	if dir == "" {
		t.Skip("OPENSRO_GAMEWORLDS_DIR is not set")
	}
	r, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"INS_FORT_JA", "INS_FORT_HT", "INS_FORT_BJ"} {
		got, lost := r.FortressZones(w)
		n := map[string]int{}
		for _, z := range got {
			n[z.Event]++
		}
		t.Logf("%s: %d placed %v, without a place %v", w, len(got), n, lost)
		if len(got) == 0 {
			t.Errorf("%s has no structures", w)
		}
	}
}
