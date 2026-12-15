package events

import (
	"encoding/json"
	"strings"
	"testing"
	"unsafe"
)

// Round 921: the new kinds are in Kinds (the metrics' labels), and their
// fields leave out what does not apply. The slot size is logged for
// docs/CONTROL_API.md's "Sizing the ring".
func TestKinds921(t *testing.T) {
	have := map[string]bool{}
	for _, k := range Kinds {
		have[k] = true
	}
	for _, k := range []string{KindMessageSent, KindSilkGranted, KindItemGranted, KindUniqueSpawned, KindUniqueKilled,
		KindPvPKill, KindExchangeDone, KindStallSold, KindPlusReached, KindLevelUp} {
		if !have[k] {
			t.Errorf("%s is not in Kinds", k)
		}
	}
	b, _ := json.Marshal(Event{ID: 1, Kind: KindLevelUp, Code: "level", Character: "Aria", From: 7, To: 10})
	if s := string(b); strings.Contains(s, "party") || strings.Contains(s, "item") || !strings.Contains(s, `"from":7,"to":10`) {
		t.Fatalf("level_up %s", s)
	}
	zero := 0
	b, _ = json.Marshal(Event{Kind: KindPlusReached, Item: &Item{ID: 5, Code: "ITEM_X", Plus: 7, AdvElixir: &zero}})
	if s := string(b); !strings.Contains(s, `"item":{"id":5,"code":"ITEM_X","plus":7,"adv_elixir":0}`) {
		t.Fatalf("plus_reached %s", s)
	}
	t.Logf("one ring slot: %d bytes (the Event struct; its strings and lists are held beside it)", unsafe.Sizeof(Event{}))
}
