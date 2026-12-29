package settings

// Round 906: the registry's fields by name (the control API's view), the
// welcome and the one notice rule.

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Every field of Settings (the rates' each) has exactly one name, and the
// name reaches it: setting it alone changes the snapshot. A field added to
// Settings without a row fails here.
func TestFieldsCoverSettings(t *testing.T) {
	want := 0
	st := reflect.TypeOf(Settings{})
	for i := 0; i < st.NumField(); i++ {
		if f := st.Field(i); f.Type.Kind() == reflect.Struct && f.Type != reflect.TypeOf(time.Duration(0)) {
			want += f.Type.NumField()
		} else {
			want++
		}
	}
	if len(fields) != want {
		t.Fatalf("%d named fields, Settings has %d", len(fields), want)
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.name] {
			t.Fatalf("%s named twice", f.name)
		}
		seen[f.name] = true
		var raw string
		switch f.get(&Settings{}).(type) {
		case float64:
			raw = "2.5"
		case int, int64:
			raw = "7"
		case bool:
			raw = "true"
			if f.name == "weather_enabled" || f.name == "durability_enabled" {
				raw = "false"
			}
		case []Decoration:
			raw = `[{"set":"summer","mode":"on"}]`
		case map[string]int:
			raw = `{"chest":1,"letters":5,"macro":2,"quests":4,"server_menu":3}`
			if f.name == "stack_sizes" {
				raw = `{"arrows":300}`
			}
		case string:
			raw = `"banner"`
		case []string:
			raw = `["7"]` // round 913's lists (no catalog: the form only)
			if f.name == "new_character_items" {
				raw = `["7:3"]`
			}
		case []Rule:
			raw = `[{"id":"r","what":{"actions":["pk"]},"where":{}}]` // round 934's scoped rules
		default:
			t.Fatalf("%s: type %T", f.name, f.get(&Settings{}))
		}
		s := Default()
		if err := Apply(&s, map[string]json.RawMessage{f.name: json.RawMessage(raw)}); err != nil {
			t.Fatalf("%s=%s: %v", f.name, raw, err)
		}
		if s == Default() {
			t.Errorf("%s=%s changed nothing", f.name, raw)
		}
		got, _ := s.Field(f.name)
		if b, _ := json.Marshal(got); string(b) != raw {
			t.Errorf("%s reads back %s, want %s", f.name, b, raw)
		}
	}
	if got := len(Default().Fields()); got != want {
		t.Fatalf("Fields() has %d names", got)
	}
}

// Apply refuses an unknown name and a value of the wrong type, and names
// them; it leaves the range to Validate.
func TestApplyRefuses(t *testing.T) {
	s := Default()
	err := Apply(&s, map[string]json.RawMessage{
		"no_such": json.RawMessage("1"), "max_players": json.RawMessage(`"lots"`),
		"level_cap": json.RawMessage("1.5"), "inspection": json.RawMessage("null"),
		"stall_delay_seconds": json.RawMessage("999999"),
	})
	if err == nil || !errors.Is(err, ErrUnknownField) {
		t.Fatalf("err %v", err)
	}
	for _, name := range []string{"no_such", "max_players", "level_cap", "inspection", "stall_delay_seconds"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%q does not name %s", err, name)
		}
	}
	s = Default()
	if err := Apply(&s, map[string]json.RawMessage{"max_players": json.RawMessage("0")}); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "max players 0") {
		t.Fatalf("validate %v", err)
	}
	// Seconds are whole seconds of the Duration.
	s = Default()
	if err := Apply(&s, map[string]json.RawMessage{"exchange_delay_seconds": json.RawMessage("15")}); err != nil || s.ExchangeDelay != 15*time.Second {
		t.Fatalf("%v %v", s.ExchangeDelay, err)
	}
}

// The welcome: none by default, shown as a notice; a text of at most
// MaxNoticeBytes and one of the two ways.
func TestWelcomeSettings(t *testing.T) {
	d := Default()
	if d.WelcomeText != "" || d.WelcomeAs != WelcomeAsNotice || d.Validate() != nil {
		t.Fatalf("default %q %q %v", d.WelcomeText, d.WelcomeAs, d.Validate())
	}
	for _, c := range []struct {
		text, as string
		ok       bool
	}{
		{"Welcome, {name}!", WelcomeAsNotice, true},
		{"Welcome", WelcomeAsBanner, true},
		{"", WelcomeAsBanner, true},
		{"x", "popup", false},
		{"x", "", false},
		{strings.Repeat("y", MaxNoticeBytes), WelcomeAsNotice, true},
		{strings.Repeat("y", MaxNoticeBytes+1), WelcomeAsNotice, false},
		{"\xff\xfe", WelcomeAsNotice, false},
	} {
		s := Default()
		s.WelcomeText, s.WelcomeAs = c.text, c.as
		if err := s.Validate(); (err == nil) != c.ok {
			t.Errorf("%q as %q: %v", c.text, c.as, err)
		}
	}
	if err := NoticeTextOK("notice", ""); err == nil {
		t.Error("an empty notice passed")
	}
}
