package session

import (
	"io"
	"log/slog"
	"sort"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1103: the event NPCs come with their season and go with it
// (eventnpcs.go). Synthetic ids and places.
func TestEventNPCsComeAndGoWithTheirSeason(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	soOk := func(uid uint32, region uint16) npcspawn.NPC {
		return npcspawn.NPC{Record: npcspawn.Record{RefID: 11, UID: npcspawn.UIDBase + uid, Region: region, X: 500, Z: 500, Angle: 16383}, Code: ctfManager}
	}
	smith := npcspawn.NPC{Record: npcspawn.Record{RefID: 12, UID: npcspawn.UIDBase + 1, Region: 25000, X: 700, Z: 700}, Code: "NPC_CH_SMITH", Shop: true}
	npcs := []npcspawn.NPC{soOk(0, 25000), smith, soOk(2, 23088)} // Jangan, and a town in the west
	SetSingleFrame(true)
	InstallNPCs(npcs, quiet)
	t.Cleanup(func() {
		SetSingleFrame(false)
		InstallNPCs(nil, nil)
		InstallEventNPCs(nil, func(string) (int64, bool) { return 0, false }, quiet)
	})
	refs := map[string]int64{"NPC_CH_EVENT_SANTA_KISAENG1": 21, "NPC_CH_EVENT_CLOWN": 22, "NPC_EU_EVENT_CARNIVAL": 23,
		"NPC_CH_EVENT_GRANDFATHER": 24, "NPC_CH_EVENT_GRANDMOTHER": 25, "NPC_CH_EVENT_CHILD": 26} // no yutnori in this table
	n := InstallEventNPCs(npcs, func(c string) (int64, bool) { id, ok := refs[c]; return id, ok }, quiet)
	if n != 7 { // 2 santas, 1 + 1 carnival, 3 of the new year
		t.Fatalf("%d event NPCs, want 7", n)
	}
	standing := func() (ids []int) {
		w := npcWorldRuntime.Load()
		seen := map[uint32]bool{}
		for uid, pls := range w.byUID {
			if len(pls) == 0 || seen[uid] {
				continue
			}
			seen[uid] = true
			ids = append(ids, int(pls[0].npc.RefID))
			inCell := false
			for _, list := range w.byCell {
				for _, c := range list {
					inCell = inCell || c.UID == uid
				}
			}
			if !inCell {
				t.Fatalf("NPC %d is in no cell", pls[0].npc.RefID)
			}
		}
		sort.Ints(ids)
		return ids
	}
	none := func() []world.Entity { return nil }
	for _, c := range []struct {
		what string
		sets []string
		want []int
	}{
		{"nothing on", nil, []int{11, 11, 12}},
		{"christmas", []string{"christmas"}, []int{12, 21, 21}},
		{"christmas and the new year", []string{"christmas", "newyear"}, []int{12, 21, 21, 24, 25, 26}},
		{"the new year", []string{"newyear"}, []int{11, 11, 12, 24, 25, 26}},
		{"summer", []string{"summer"}, []int{11, 11, 12, 22, 23}},
		{"off again", nil, []int{11, 11, 12}},
	} {
		var s settings.Seasons
		for i, set := range c.sets {
			s[i] = settings.Decoration{Set: set, Mode: "on"}
		}
		syncEventNPCs(s.Mask(time.Now()), none)
		got := standing()
		if len(got) != len(c.want) {
			t.Fatalf("%s: %v stand, want %v", c.what, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%s: %v stand, want %v", c.what, got, c.want)
			}
		}
		// Whoever stands in So-Ok's place answers as her.
		for _, pls := range npcWorldRuntime.Load().byUID {
			if n := pls[0].npc; n.RefID == 21 && (n.Code != ctfManager || n.X != 500 || n.Z != 500 || n.Angle != 16383) {
				t.Fatalf("%s: Santa So-Ok is %+v", c.what, n)
			}
			if n := pls[0].npc; n.RefID == 24 && (n.Name != "Grandfather" || n.Flags&npcspawn.FlagName == 0) {
				t.Fatalf("the grandfather's name: %+v", n)
			}
		}
	}
}
