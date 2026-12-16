package uihook

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// every is a window with each block kind, tabs holding some.
const every = `{"title":"Every kind","blocks":[
 {"kind":"text","text":"Line one\nLine two"},
 {"kind":"tabs","tabs":[
  {"label":"First","blocks":[
   {"kind":"table","columns":["Rank","Name","Points"],"rows":[["1","Aria","900"],["2","Bram","850"]]},
   {"kind":"list","id":"pick","items":["One","Two"]}]},
  {"label":"Second","blocks":[
   {"kind":"input","id":"name","label":"Name","value":"x","max":12},
   {"kind":"table","id":"row","columns":["A"],"rows":[["a"],["b"]],"pick":true}]}]},
 {"kind":"buttons","buttons":[{"id":"ok","label":"OK"},{"id":"cancel","label":"Cancel"}]}]}`

func TestParseEvery(t *testing.T) {
	d, wire, err := ParseDocument([]byte(every))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Every kind" || len(d.Blocks) != 3 || len(d.Blocks[1].Tabs) != 2 {
		t.Fatalf("%+v", d)
	}
	// The canonical form reads back the same.
	d2, wire2, err := ParseDocument(wire)
	if err != nil || !reflect.DeepEqual(d, d2) || string(wire) != string(wire2) {
		t.Fatalf("canonical round trip: %v\n%s\n%s", err, wire, wire2)
	}
	f := d.Form()
	if !f.Buttons["ok"] || !f.Buttons["cancel"] || f.Inputs["name"] != 12 || f.Picks["pick"] != 2 || f.Picks["row"] != 2 || len(f.Picks) != 2 {
		t.Fatalf("form %+v", f)
	}
	// An input with no max takes the limit.
	d, _, _ = ParseDocument([]byte(`{"title":"t","blocks":[{"kind":"input","id":"a"}]}`))
	if d.Blocks[0].Max != MaxInputChars {
		t.Fatalf("max %d", d.Blocks[0].Max)
	}
}

func doc(blocks string) []byte { return []byte(`{"title":"t","blocks":[` + blocks + `]}`) }

func rep(s string, n int, sep string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = s
	}
	return strings.Join(parts, sep)
}

func TestRefusals(t *testing.T) {
	rows := func(n int) string { return rep(`["x"]`, n, ",") }
	items := func(n int) string { return rep(`"x"`, n, ",") }
	btns := func(n int) string {
		var b []string
		for i := 0; i < n; i++ {
			b = append(b, fmt.Sprintf(`{"id":"b%d","label":"B"}`, i))
		}
		return strings.Join(b, ",")
	}
	tabs := func(n int) string { return rep(`{"label":"T","blocks":[{"kind":"text","text":"x"}]}`, n, ",") }
	cols := func(n int) string { return rep(`"c"`, n, ",") }
	cases := []struct {
		name  string
		raw   []byte
		limit string // "" for a plain refusal
		has   string
	}{
		{"bytes", []byte(`{"title":"t","blocks":[{"kind":"text","text":"` + strings.Repeat("a", MaxDocumentBytes) + `"}]}`), "document_bytes", ""},
		{"title", []byte(`{"title":"` + strings.Repeat("t", 49) + `","blocks":[{"kind":"text","text":"x"}]}`), "title_chars", ""},
		{"no title", []byte(`{"blocks":[{"kind":"text","text":"x"}]}`), "", "title"},
		{"no blocks", []byte(`{"title":"t","blocks":[]}`), "", "blocks"},
		{"unknown field", []byte(`{"title":"t","html":"<b>","blocks":[{"kind":"text","text":"x"}]}`), "", "unknown field"},
		{"unknown block field", doc(`{"kind":"text","text":"x","colour":"red"}`), "", "unknown field"},
		{"two objects", []byte(`{"title":"t","blocks":[{"kind":"text","text":"x"}]} {}`), "", "one JSON object"},
		{"text", doc(`{"kind":"text","text":"` + strings.Repeat("é", 2001) + `"}`), "text_chars", ""},
		{"text control", doc(`{"kind":"text","text":"a\u0007b"}`), "", "plain text"},
		{"text bidi", doc(`{"kind":"text","text":"a\u202eb"}`), "", "plain text"},
		{"title newline", []byte(`{"title":"a\nb","blocks":[{"kind":"text","text":"x"}]}`), "", "plain text"},
		{"wrong field", doc(`{"kind":"text","text":"x","items":["a"]}`), "", `"items" is not a text block's field`},
		{"kind", doc(`{"kind":"image","text":"x"}`), "", "unknown kind"},
		{"no kind", doc(`{"text":"x"}`), "", "kind is required"},
		{"rows", doc(`{"kind":"table","columns":["a"],"rows":[` + rows(201) + `]}`), "table_rows", ""},
		{"cols", doc(`{"kind":"table","columns":[` + cols(9) + `],"rows":[]}`), "table_columns", ""},
		{"wide row", doc(`{"kind":"table","columns":["a"],"rows":[["a","b"]]}`), "table_columns", ""},
		{"cell", doc(`{"kind":"table","columns":["a"],"rows":[["` + strings.Repeat("c", 65) + `"]]}`), "cell_chars", ""},
		{"pick no id", doc(`{"kind":"table","columns":["a"],"rows":[],"pick":true}`), "", "id"},
		{"id no pick", doc(`{"kind":"table","id":"t","columns":["a"],"rows":[]}`), "", "pick"},
		{"items", doc(`{"kind":"list","id":"l","items":[` + items(201) + `]}`), "list_items", ""},
		{"list no id", doc(`{"kind":"list","items":["a"]}`), "", "id"},
		{"buttons", doc(`{"kind":"buttons","buttons":[` + btns(9) + `]}`), "buttons_per_row", ""},
		{"no buttons", doc(`{"kind":"buttons","buttons":[]}`), "", "at least one button"},
		{"label", doc(`{"kind":"buttons","buttons":[{"id":"a","label":"` + strings.Repeat("l", 33) + `"}]}`), "label_chars", ""},
		{"input max", doc(`{"kind":"input","id":"a","max":65}`), "input_chars", ""},
		{"input value", doc(`{"kind":"input","id":"a","max":2,"value":"abc"}`), "input_chars", ""},
		{"tabs", doc(`{"kind":"tabs","tabs":[` + tabs(7) + `]}`), "tabs", ""},
		{"nested tabs", doc(`{"kind":"tabs","tabs":[{"label":"T","blocks":[{"kind":"tabs","tabs":[` + tabs(1) + `]}]}]}`), "", "cannot hold tabs"},
		{"two tabs", doc(`{"kind":"tabs","tabs":[` + tabs(1) + `]},{"kind":"tabs","tabs":[` + tabs(1) + `]}`), "", "at most one tabs"},
		{"parts", doc(rep(`{"kind":"text","text":"x"}`, 33, ",")), "document_parts", ""},
		{"dup id", doc(`{"kind":"input","id":"a"},{"kind":"buttons","buttons":[{"id":"a","label":"A"}]}`), "", "already"},
		{"bad id", doc(`{"kind":"input","id":"a b"}`), "", "letters, digits"},
		{"long id", doc(`{"kind":"input","id":"` + strings.Repeat("i", 33) + `"}`), "id_chars", ""},
	}
	for _, c := range cases {
		_, _, err := ParseDocument(c.raw)
		if err == nil {
			t.Errorf("%s: taken", c.name)
			continue
		}
		var le *LimitError
		isLimit := errors.As(err, &le)
		if c.limit != "" && (!isLimit || le.Limit != c.limit || !strings.HasPrefix(err.Error(), "limit "+c.limit+": ")) {
			t.Errorf("%s: %v, want limit %s", c.name, err, c.limit)
		}
		if c.limit == "" && (isLimit || !strings.Contains(err.Error(), c.has)) {
			t.Errorf("%s: %v, want a refusal with %q", c.name, err, c.has)
		}
	}
	// At the limits exactly: taken.
	for name, raw := range map[string][]byte{
		"rows":    doc(`{"kind":"table","columns":[` + cols(8) + `],"rows":[` + rows(200) + `]}`),
		"items":   doc(`{"kind":"list","id":"l","items":[` + items(200) + `]}`),
		"buttons": doc(`{"kind":"buttons","buttons":[` + btns(8) + `]}`),
		"tabs":    doc(`{"kind":"tabs","tabs":[` + tabs(6) + `]}`),
		"text":    doc(`{"kind":"text","text":"` + strings.Repeat("é", 2000) + `"}`),
	} {
		if _, _, err := ParseDocument(raw); err != nil {
			t.Errorf("%s at the limit: %v", name, err)
		}
	}
}

// The biggest document the limits allow fits one frame.
func TestBiggestFitsTheWire(t *testing.T) {
	row := `["` + strings.Repeat("c", 9) + `","` + strings.Repeat("c", 9) + `","` + strings.Repeat("c", 9) + `"]`
	raw := doc(`{"kind":"table","columns":["a","b","c"],"rows":[` + rep(row, 200, ",") + `]}`)
	_, wire, err := ParseDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	// Characters the canonical form escapes would grow it: it never escapes
	// HTML's, so < > & stay one byte.
	_, wire2, err := ParseDocument(doc(`{"kind":"text","text":"` + strings.Repeat("<&>", 600) + `"}`))
	if err != nil || !strings.Contains(string(wire2), strings.Repeat("<&>", 600)) {
		t.Fatalf("%v %s", err, wire2[:40])
	}
	if len(EncodeWindow("w", wire)) > MaxWireDocument+40 {
		t.Fatalf("%d bytes", len(wire))
	}
}

func TestMenu(t *testing.T) {
	ok := []Entry{{ID: "events", Label: "Events"}, {ID: "rank", Label: "Rankings"}}
	if err := CheckMenu(ok); err != nil {
		t.Fatal(err)
	}
	if err := CheckMenu(nil); err != nil {
		t.Fatal(err)
	}
	many := make([]Entry, 17)
	for i := range many {
		many[i] = Entry{ID: fmt.Sprintf("e%d", i), Label: "E"}
	}
	var le *LimitError
	if err := CheckMenu(many); !errors.As(err, &le) || le.Limit != "menu_entries" {
		t.Fatal(err)
	}
	if err := CheckMenu(many[:16]); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]Entry{{{ID: "a", Label: ""}}, {{ID: "", Label: "A"}}, {{ID: "a", Label: "A"}, {ID: "a", Label: "B"}},
		{{ID: "a", Label: strings.Repeat("x", 33)}}, {{ID: "a", Label: "a\tb"}}} {
		if CheckMenu(bad) == nil {
			t.Errorf("%+v taken", bad)
		}
	}
	got := EncodeMenu(ok)
	want := []byte{2, 6, 0, 'e', 'v', 'e', 'n', 't', 's', 6, 0, 'E', 'v', 'e', 'n', 't', 's', 4, 0, 'r', 'a', 'n', 'k', 8, 0, 'R', 'a', 'n', 'k', 'i', 'n', 'g', 's'}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("% x", got)
	}
}

func TestHud(t *testing.T) {
	now := time.Unix(1_900_000_000, 0)
	until := now.Unix() + 65
	l := HudLine{Text: "Ends in {time}", Until: &until}
	if err := CheckHud(l, now); err != nil {
		t.Fatal(err)
	}
	if l.Remaining(now) != 65000 {
		t.Fatal(l.Remaining(now))
	}
	past := now.Unix() - 5
	if (HudLine{Text: "x", Until: &past}).Remaining(now) != 0 {
		t.Fatal("past")
	}
	far := now.Unix() + 31*24*3600
	var le *LimitError
	if err := CheckHud(HudLine{Text: "x", Until: &far}, now); !errors.As(err, &le) || le.Limit != "hud_until_days" {
		t.Fatal(err)
	}
	if err := CheckHud(HudLine{Text: strings.Repeat("h", 81)}, now); !errors.As(err, &le) || le.Limit != "hud_chars" {
		t.Fatal(err)
	}
	if CheckHud(HudLine{Text: ""}, now) == nil || CheckHud(HudLine{Text: "a\nb"}, now) == nil {
		t.Fatal("an empty or two-line HUD line taken")
	}
	b := EncodeHud("ev", &l, now)
	want := []byte{1, 2, 0, 'e', 'v', 14, 0}
	want = append(want, "Ends in {time}"...)
	want = append(want, 1, 0xe8, 0xfd, 0, 0)
	if !reflect.DeepEqual(b, want) {
		t.Fatalf("% x", b)
	}
	if got := EncodeHud("ev", nil, now); !reflect.DeepEqual(got, []byte{0, 2, 0, 'e', 'v', 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("% x", got)
	}
}

func TestReports(t *testing.T) {
	for _, r := range []Report{
		{Kind: ReportMenu, Entry: "events"},
		{Kind: ReportClosed, Window: "w"},
		{Kind: ReportAction, Window: "w", Button: "ok", Inputs: map[string]string{"a": "x", "b": ""}, Picks: map[string]int{"p": 3}},
		{Kind: ReportAction, Window: "w", Button: "ok", Inputs: map[string]string{}, Picks: map[string]int{}},
	} {
		got, err := DecodeReport(EncodeReport(r))
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Errorf("%+v -> %+v %v", r, got, err)
		}
	}
	long := strings.Repeat("v", 4*MaxInputChars+1)
	for name, b := range map[string][]byte{
		"empty":    nil,
		"kind":     {9},
		"short":    {1, 5, 0, 'a'},
		"trailing": append(EncodeReport(Report{Kind: ReportMenu, Entry: "a"}), 0),
		"value":    EncodeReport(Report{Kind: ReportAction, Window: "w", Button: "b", Inputs: map[string]string{"a": long}}),
		"pairs":    {2, 1, 0, 'w', 1, 0, 'b', 200},
	} {
		if _, err := DecodeReport(b); err == nil {
			t.Errorf("%s taken", name)
		}
	}
	f := Form{Buttons: map[string]bool{"ok": true}, Inputs: map[string]int{"name": 4}, Picks: map[string]int{"row": 2}}
	in, picks, ok := f.Accept(Report{Button: "ok", Inputs: map[string]string{"name": "ab\u202ecdefg", "x": "y"}, Picks: map[string]int{"row": 2, "y": 0}})
	if !ok || !reflect.DeepEqual(in, map[string]string{"name": "abcd"}) || len(picks) != 0 {
		t.Fatalf("%v %v %v", in, picks, ok)
	}
	if _, _, ok := f.Accept(Report{Button: "no"}); ok {
		t.Fatal("an unknown button accepted")
	}
	if v, err := DecodeHello(EncodeHello(1)); v != 1 || err != nil {
		t.Fatal(v, err)
	}
	if _, err := DecodeHello([]byte{0}); err == nil {
		t.Fatal("version 0 taken")
	}
}

func TestLimitsNamed(t *testing.T) {
	l := Limits()
	if len(l) != 19 || l["table_rows"] != 200 || l["reports_per_second"] != 5 || l["document_bytes"] != 16384 {
		t.Fatalf("%v", l)
	}
	for k := range l {
		if strings.Contains(strings.ToLower(k), "lock") {
			t.Errorf("%s", k)
		}
	}
}
