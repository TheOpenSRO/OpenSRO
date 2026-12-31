package customnpc

import (
	"os"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func one(t *testing.T, s string) NPC {
	t.Helper()
	l, err := Parse([]byte(`{"npcs": [` + s + `]}`))
	if err != nil || len(l) != 1 {
		t.Fatalf("Parse: %v, %d NPCs", err, len(l))
	}
	return l[0]
}

const place = `"name": "Mira", "look": "NPC_X", "at": {"region": "97/168", "x": 10, "z": 20}`

// The example in docs/CUSTOM_NPCS.md is a file the server takes.
func TestTheGuidesExample(t *testing.T) {
	b, err := os.ReadFile("../../../docs/CUSTOM_NPCS.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(b), "```json\n")
	example, _, ok := strings.Cut(rest, "```")
	if !ok {
		t.Fatal("the guide has no example")
	}
	l, err := Parse([]byte(example))
	if err != nil || len(l) == 0 {
		t.Fatalf("Parse: %v, %d NPCs", err, len(l))
	}
	for _, n := range l {
		if err := n.Check(); err != nil {
			t.Errorf("%s: %v", n.Name, err)
		}
	}
}

func TestParseAndCheckRefuse(t *testing.T) {
	for _, c := range []struct{ file, says string }{
		{"{\n\"npcs\": [\n{]}", "line 3"},
		{`{"npcs": [{"nmae": "x"}]}`, "nmae"},
		{`{"npcs": [{"at": {"region": "97-168"}}]}`, "97/168"},
		{`{"npcs": [{"store": [{"label": "a", "tabs": [{"label": "t", "goods": [{"item": "X", "prise": 1}]}]}]}]}`, "prise"},
		{`{"npcs": []} {}`, "follows"},
	} {
		if _, err := Parse([]byte(c.file)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("Parse(%q) = %v, want it to say %q", c.file, err, c.says)
		}
	}
	for _, c := range []struct{ npc, says string }{
		{`{"look": "L", "at": {"region": 25000, "x": 1, "z": 1}}`, "a name"},
		{`{"name": "a", "at": {"region": 25000, "x": 1, "z": 1}}`, "a look"},
		{`{"name": "a", "look": "L"}`, "region"},
		{`{"name": "a", "look": "L", "at": {"region": 25000, "x": 1920, "z": 1}}`, "0 to 1920"},
		{`{"name": "a", "look": "L", "at": {"region": 32769, "x": 5, "z": 1}}`, "height"},
		{`{` + place + `, "facing": 400}`, "facing"},
		{`{` + place + `, "price_percent": -1}`, "price_percent"},
		{`{` + place + `, "store": [{"label": "s", "tabs": [{"label": "t", "goods": [{"item": "A", "price": -5}]}]}]}`, "price of A"},
		{`{` + place + `, "trips": [{"label": "go", "to": {"region": "97/168", "x": 1, "z": 1}, "fee": -1}]}`, "fee"},
		{`{` + place + `, "trips": [{"label": "go", "to": {"region": "97/168", "x": 1, "z": 1}, "min_level": 30, "max_level": 20}]}`, "levels 30 to 20"},
	} {
		n := one(t, c.npc)
		if err := n.Check(); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("Check(%s) = %v, want it to say %q", c.npc, err, c.says)
		}
	}
}

func TestFacing(t *testing.T) {
	for deg, want := range map[float64]uint16{0: 16384, 90: 0, 180: 49152, 270: 32768, 360: 16384, -90: 32768, 45: 8192} {
		if got := (&NPC{Facing: deg}).Angle(); got != want {
			t.Errorf("facing %v is %d, want %d", deg, got, want)
		}
	}
}

func item(id int64, code string, price, sell int64) *refdata.Item {
	return &refdata.Item{ID: id, CodeName: code, TypeID1: 3, Price: price, SellPrice: sell}
}

func own(it *refdata.Item) int64   { return it.Price }
func sells(it *refdata.Item) int64 { return it.SellPrice }

func TestResolvePricesAndGoods(t *testing.T) {
	items := []*refdata.Item{item(1, "ITEM_A", 100, 40), item(2, "ITEM_B", 200, 80), item(3, "ITEM_B_2", 300, 120), item(4, "ITEM_C", 1, 0), item(5, "ITEM_C_COIN", 0, 0)}
	n := one(t, `{`+place+`, "price_percent": 50,
		"store": [{"label": "s", "tabs": [
			{"label": "one", "goods": [{"item": "ITEM_A", "price": 7}, "ITEM_GONE", "ITEM_B"]},
			{"label": "two", "rules": [{"prefix": "ITEM_B_"}, {"prefix": "ITEM_C"}]},
			{"label": "gone", "goods": ["ITEM_LOST"]}]}],
		"trips": [{"label": "go", "to": {"region": "97/168", "x": 1, "z": 1}}]}`)
	r, err := n.Resolve(items, own, sells)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Shop.Lines) != 1 || len(r.Shop.Lines[0].Tabs) != 2 {
		t.Fatalf("store %+v, want one line of two tabs: the third has nothing to sell", r.Shop.Lines)
	}
	if got := r.Shop.Lines[0].Tabs[0].ItemIDs; len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Errorf("the first tab sells %v, want 1 and 2 in the file's order", got)
	}
	for id, want := range map[int64]int64{1: 7, 2: 100, 3: 150, 4: 1} {
		if r.Prices[id] != want {
			t.Errorf("item %d costs %d, want %d", id, r.Prices[id], want)
		}
	}
	if price, set := r.Prices[5]; set {
		t.Errorf("a good that no gold buys costs %d gold here; it keeps its cost in coins", price)
	}
	if strings.Join(r.Missing, " ") != "ITEM_GONE ITEM_LOST" {
		t.Errorf("missing %v", r.Missing)
	}
	if strings.Join(r.Bargains, " ") != "ITEM_A" {
		t.Errorf("bargains %v, want ITEM_A: a store pays 40 for what costs 7 here", r.Bargains)
	}
	if len(r.Shop.Actions) != 1 || r.Shop.Actions[0].ID != 1 || r.Shop.Actions[0].Do != ActionTrip {
		t.Errorf("actions %+v", r.Shop.Actions)
	}

	n = one(t, `{`+place+`, "store": [{"label": "s", "tabs": [{"label": "t", "goods": ["ITEM_A"]}]}]}`)
	if r, err = n.Resolve(items, own, sells); err != nil || len(r.Prices) != 0 {
		t.Errorf("a good without a price keeps its own: %v, %v", r, err)
	}
	n = one(t, `{`+place+`, "store": [{"label": "s", "tabs": [{"label": "t", "goods": [{"item": "ITEM_A", "price": 1}, {"item": "ITEM_A", "price": 2}]}]}]}`)
	if _, err = n.Resolve(items, own, sells); err == nil {
		t.Error("an item with two prices was taken")
	}
	five := strings.TrimSuffix(strings.Repeat(`{"label": "t", "goods": ["ITEM_A"]},`, 5), ",")
	n = one(t, `{`+place+`, "store": [{"label": "s", "tabs": [`+five+`]}]}`)
	if _, err = n.Resolve(items, own, sells); err == nil {
		t.Error("five tabs were taken; the store window has four")
	}
}

// An NPC that only talks or travels has no store line, and its code name is
// none of the archive's.
func TestSpawn(t *testing.T) {
	n := one(t, `{`+place+`}`)
	s := n.Spawn(77, 5, -3, false)
	if s.Name != "Mira" || s.RefID != 77 || s.Region != 25000 || s.Y != -3 || len(s.Interact) != 0 || s.Shop {
		t.Errorf("spawn %+v", s)
	}
	if !strings.HasPrefix(s.Code, CodePrefix) || strings.HasPrefix(s.Code, "NPC_") {
		t.Errorf("code %q", s.Code)
	}
}
