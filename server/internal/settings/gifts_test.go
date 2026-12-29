package settings

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

type giftCatalog struct{}

func (giftCatalog) Skill(string) (Ref, bool) { return Ref{}, false }
func (giftCatalog) Item(e string) (Ref, bool) {
	return Ref{ID: 7, Code: "ITEM_A"}, e == "ITEM_A" || e == "7"
}

func TestGifts(t *testing.T) {
	SetCatalog(giftCatalog{})
	t.Cleanup(func() { SetCatalog(nil) })
	s := Default()
	if silk, gold, items := s.Gifts(); silk != 0 || gold != 0 || items != nil || s.NewPlayerGifts {
		t.Fatalf("by default: %d %d %v", silk, gold, items)
	}
	set := func(name, raw string) error {
		next := s
		if err := Apply(&next, map[string]json.RawMessage{name: json.RawMessage(raw)}); err != nil {
			return err
		}
		if err := next.Validate(); err != nil {
			return err
		}
		s = next
		return nil
	}
	for name, raw := range map[string]string{"new_account_silk": "100", "new_character_gold": "5000000000", "new_character_items": `["item_a : 250", 7, "ITEM_A"]`} {
		if err := set(name, raw); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if silk, gold, items := s.Gifts(); silk != 0 || gold != 0 || items != nil {
		t.Errorf("amounts without the switch give %d %d %v", silk, gold, items)
	}
	if err := set("new_player_gifts", "true"); err != nil {
		t.Fatal(err)
	}
	want := []Gift{{"ITEM_A", 250}, {"7", 1}, {"ITEM_A", 1}}
	if silk, gold, items := s.Gifts(); silk != 100 || gold != 5_000_000_000 || !reflect.DeepEqual(items, want) {
		t.Errorf("on: %d %d %v", silk, gold, items)
	}
	for _, bad := range [][2]string{{"new_character_items", `["ITEM_B:2"]`}, {"new_character_items", `["ITEM_A:0"]`}, {"new_character_items", `["ITEM_A:x"]`},
		{"new_character_items", `["ITEM_A:"]`}, {"new_character_items", `["ITEM_A:100001"]`}, {"new_character_items", `["Boots of Speed:5"]`},
		{"new_account_silk", "-1"}, {"new_account_silk", "1000000001"}, {"new_character_gold", "-1"}, {"new_player_gifts", "1"}} {
		if err := set(bad[0], bad[1]); err == nil {
			t.Errorf("%s=%s taken", bad[0], bad[1])
		}
	}
	good, err := UsableGifts(GiftList("ITEM_A:3,ITEM_B:2,ITEM_A:none"))
	if good.String() != "ITEM_A:3" || err == nil || !strings.Contains(err.Error(), "ITEM_B:2") || !strings.Contains(err.Error(), "ITEM_A:none") {
		t.Errorf("the usable ones: %q, %v", good, err)
	}
}
