package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Round 1293: a new character has the operator's gold and items, beside what it
// chose; without them it starts as before.
func TestLobbyCreateGivesTheOperatorsStart(t *testing.T) {
	t.Cleanup(settings.Reset)
	for _, on := range []bool{false, true} {
		h := newLobbyHarness(t, testCatalogue(), true)
		if _, err := settings.Update(func(s *settings.Settings) {
			s.NewPlayerGifts, s.NewCharacterGold, s.NewCharacterItems = on, 1_000_000_000, settings.GiftList("3655:600", "10885")
		}); err != nil {
			t.Fatal(err)
		}
		if r := h.lobby(chinaManCreate("Sword")); !r.OK {
			t.Fatalf("on %v: refused %#x", on, r.Code)
		}
		list, err := h.chars.ListByAccount(context.Background(), 1)
		if err != nil || len(list) != 1 {
			t.Fatalf("on %v: %v %v", on, list, err)
		}
		wantGold, want := int64(character.StartingGold), map[int64]int{}
		if on {
			wantGold, want = 1_000_000_000, map[int64]int{3655: 600, 10885: 1}
		}
		got := map[int64]int{}
		bag, _ := h.inv.List(context.Background(), list[0].ID)
		for _, s := range bag {
			got[s.ItemID] += s.Quantity
		}
		if list[0].Gold != wantGold || got[3655] != want[3655] || got[10885] != want[10885] {
			t.Errorf("on %v: %d gold and %v in the bag, want %d and %v", on, list[0].Gold, got, wantGold, want)
		}
		worn, _ := h.eq.Get(context.Background(), list[0].ID)
		if len(worn) != 5 {
			t.Errorf("on %v: %d pieces worn", on, len(worn))
		}
	}
}
