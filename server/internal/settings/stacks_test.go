package settings

import (
	"encoding/json"
	"testing"
)

func TestStackSettings(t *testing.T) {
	s := Default()
	put := func(raw string) error {
		return Apply(&s, map[string]json.RawMessage{"stack_sizes": json.RawMessage(raw)})
	}
	if err := put(`{"hp_potions":5000,"arrows":1,"materials":60}`); err != nil {
		t.Fatal(err)
	}
	saved := s
	for _, bad := range []string{`{"arrows":0}`, `{"arrows":32768}`, `{"arrows":1.5}`, `{"arrows":null}`, `{"unknown":10}`, `[]`} {
		if put(bad) == nil || s != saved {
			t.Fatal(bad)
		}
	}
	for _, r := range [][6]int{{3, 3, 1, 1, 50, 5000}, {3, 3, 1, 2, 42, 42}, {3, 3, 4, 1, 500, 1}, {3, 3, 4, 2, 400, 400}, {3, 3, 11, 4, 50, 60}, {3, 3, 11, 4, 1, 1}, {3, 1, 4, 1, 1, 1}} {
		if got := s.StackSizes.Limit(r[0], r[1], r[2], r[3], r[4]); got != r[5] {
			t.Fatal(r, got)
		}
	}
	if put("{}") != nil || s != Default() {
		t.Fatal("reset")
	}
}
