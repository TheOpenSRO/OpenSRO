package settings

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSeasonWindows(t *testing.T) {
	s := Default()
	if !s.WeatherEnabled || s.MinimapButtons != (Buttons{1, 2, 3, 4, 5}) || s.SeasonalDecorations.Mask(time.Now()) != 0 {
		t.Fatal("world defaults")
	}
	apply := func(name, value string) error {
		return Apply(&s, map[string]json.RawMessage{name: json.RawMessage(value)})
	}
	if err := apply("seasonal_decorations", `[{"set":"obt","mode":"on"},{"set":"christmas","mode":"scheduled","start":"2028-01-01T01:00:00+01:00","end":"2028-01-01T00:00:10.000Z"},{"set":"summer","mode":"off"}]`); err != nil {
		t.Fatal(err)
	}
	for sec, want := range map[int]byte{-1: 8, 0: 9, 9: 9, 10: 8} {
		if got := s.SeasonalDecorations.Mask(time.Date(2028, 1, 1, 0, 0, sec, 0, time.UTC)); got != want {
			t.Errorf("%ds got %d want %d", sec, got, want)
		}
	}
	if err := apply("seasonal_decorations", `[{"set":"newyear","mode":"scheduled","start":"2028-01-01T00:00:00Z","end":"2028-01-01T00:00:10Z"},{"set":"christmas","mode":"on"},{"set":"summer","mode":"on"},{"set":"halloween","mode":"on"},{"set":"obt","mode":"on"}]`); err != nil {
		t.Fatal(err)
	}
	for sec, want := range map[int]byte{-1: 15, 0: 31, 9: 31, 10: 15} {
		if got := s.SeasonalDecorations.Mask(time.Date(2028, 1, 1, 0, 0, sec, 0, time.UTC)); got != want {
			t.Errorf("newyear %ds got %d want %d", sec, got, want)
		}
	}
	before := s
	for _, bad := range []string{`[null]`, `[{}]`, `[{"set":"autumn","mode":"off"}]`, `[{"set":"obt","mode":"auto"}]`, `[{"set":"obt","mode":"on"},{"set":"obt","mode":"off"}]`, `[{"set":"christmas","mode":"scheduled"}]`, `[{"set":"summer","mode":"on","unknown":true}]`, `[{"set":"halloween","mode":"scheduled","start":"2028-01-01T01:00:00Z","end":"2028-01-01T00:00:00Z"}]`} {
		if apply("seasonal_decorations", bad) == nil || s != before {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, bad := range []string{`{}`, `{"chest":1,"letters":2,"macro":1,"quests":4,"server_menu":3}`, `{"chest":1,"letters":2,"macro":13,"quests":4,"server_menu":3}`} {
		if apply("minimap_buttons", bad) == nil || s != before {
			t.Errorf("accepted %s", bad)
		}
	}
}
