package control

// Round 944: PATCH /v1/characters/{name}'s new fields over httptest, the game
// hook faked (the session layer's hook is tested in internal/session
// control944_test.go): what reaches the hook for each field, the 400s naming
// the field before the hook is called, the request_id kept per whole body,
// the hook's 409s passed through with their codes and audited, and the
// answer's values carrying the round's keys.

import (
	"strings"
	"testing"
)

func TestControl944CharacterFieldsForm(t *testing.T) {
	f := newFixture924(t)
	code, m, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{
		"hwan_level": map[string]any{"set": 150},
		"pk": map[string]any{"daily": map[string]any{"set": 0}, "total": map[string]any{"add": -1}, "penalty": map[string]any{"set": 0},
			"state": "neutral"},
		"berserk":    map[string]any{"orbs": map[string]any{"set": 5}},
		"buffs":      map[string]any{"remove": []int64{3976, 7611}},
		"request_id": "r944-1"})
	if code != 200 || m["source"] != "live" {
		t.Fatalf("patch %d %v", code, m)
	}
	got := f.w.chars[len(f.w.chars)-1]
	if got.HwanLevel == nil || *got.HwanLevel.Set != 150 || got.CustomTitle != nil || got.PK == nil || !got.PK.Neutral ||
		*got.PK.Daily.Set != 0 || *got.PK.Total.Add != -1 || *got.PK.Penalty.Set != 0 || got.BerserkOrbs == nil ||
		*got.BerserkOrbs.Set != 5 || got.Buffs == nil || got.Buffs.Clear || len(got.Buffs.Remove) != 2 || got.Buffs.Remove[1] != 7611 ||
		got.Level != nil || got.Claim == "" {
		t.Fatalf("hook got %+v", got)
	}
	v := m["values"].(map[string]any)
	for _, k := range []string{"hwan_level", "custom_title", "pk", "berserk_orbs", "buffs"} {
		if _, ok := v[k]; !ok {
			t.Errorf("values lack %q: %v", k, v)
		}
	}
	// The same id with another round-944 body: refused, the hook not called.
	calls := len(f.w.chars)
	if code, m, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"berserk": map[string]any{"orbs": map[string]any{"set": 4}},
		"request_id": "r944-1"}); code != 409 || len(f.w.chars) != calls {
		t.Fatalf("reuse %d %v", code, m)
	}
	// Each field alone is a change; custom_title and clear pass through.
	if code, _, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"custom_title": "Hero One"}); code != 200 ||
		*f.w.chars[len(f.w.chars)-1].CustomTitle != "Hero One" {
		t.Fatalf("custom_title %d", code)
	}
	if code, _, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"buffs": map[string]any{"clear": true}}); code != 200 ||
		!f.w.chars[len(f.w.chars)-1].Buffs.Clear {
		t.Fatalf("clear %d", code)
	}
	if code, _, _ := f.do("PATCH", "/v1/characters/Aria", map[string]any{"pk": map[string]any{"state": "neutral"}}); code != 200 ||
		!f.w.chars[len(f.w.chars)-1].PK.Neutral || f.w.chars[len(f.w.chars)-1].PK.Penalty != nil {
		t.Fatalf("state alone %d", code)
	}

	calls = len(f.w.chars)
	many := make([]int64, MaxBuffRemove+1)
	for i := range many {
		many[i] = int64(i + 1)
	}
	for _, c := range []struct {
		body  any
		field string
	}{
		{map[string]any{"hwan_level": 5}, "hwan_level"},
		{map[string]any{"hwan_level": map[string]any{"set": -1}}, "hwan_level"},
		{map[string]any{"hwan_level": map[string]any{"set": 1, "add": 1}}, "hwan_level"},
		{map[string]any{"custom_title": "   "}, "custom_title"},
		{map[string]any{"custom_title": 7}, ""},
		{map[string]any{"pk": map[string]any{}}, "pk"},
		{map[string]any{"pk": 3}, "pk"},
		{map[string]any{"pk": map[string]any{"daily": map[string]any{"set": -2}}}, "pk.daily"},
		{map[string]any{"pk": map[string]any{"total": map[string]any{}}}, "pk.total"},
		{map[string]any{"pk": map[string]any{"penalty": map[string]any{"set": 1, "add": 1}}}, "pk.penalty"},
		{map[string]any{"pk": map[string]any{"state": "murderer"}}, "pk.state"},
		{map[string]any{"pk": map[string]any{"kills": 1}}, "pk"},
		{map[string]any{"berserk": map[string]any{}}, "berserk"},
		{map[string]any{"berserk": map[string]any{"orbs": map[string]any{"set": -1}}}, "berserk.orbs"},
		{map[string]any{"berserk": map[string]any{"active": true}}, "berserk"},
		{map[string]any{"buffs": map[string]any{}}, "buffs"},
		{map[string]any{"buffs": map[string]any{"clear": false}}, "buffs"},
		{map[string]any{"buffs": map[string]any{"remove": []int64{1}, "clear": true}}, "buffs"},
		{map[string]any{"buffs": map[string]any{"remove": []int64{0}}}, "buffs.remove"},
		{map[string]any{"buffs": map[string]any{"remove": []int64{4, 4}}}, "buffs.remove"},
		{map[string]any{"buffs": map[string]any{"remove": many}}, "buffs.remove"},
		{map[string]any{"buffs": "clear"}, "buffs"},
	} {
		code, m, _ := f.do("PATCH", "/v1/characters/Aria", c.body)
		if code != 400 || !strings.Contains(errMessage(m), c.field) {
			t.Errorf("%v: %d %v", c.body, code, m)
		}
	}
	if len(f.w.chars) != calls {
		t.Fatal("a 400 reached the hook")
	}

	// The hook's refusals pass through with their codes, audited.
	for _, code := range []string{"not_in_world", "berserk_active", "buff_not_active"} {
		f.w.err = RefusedAs(code, "refused for the test")
		st, m, _ := f.do("PATCH", "/v1/characters/Bram", map[string]any{"buffs": map[string]any{"clear": true}})
		if st != 409 || errCode(m) != code {
			t.Fatalf("%s: %d %v", code, st, m)
		}
		if !strings.Contains(f.log.String(), "result=refused") || !strings.Contains(f.log.String(), code) {
			t.Fatalf("%s not audited: %q", code, f.log.String())
		}
	}
	f.w.err = nil
	if strings.Contains(f.log.String(), secret906) {
		t.Fatal("the token is in the log")
	}
}
