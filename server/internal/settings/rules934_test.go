package settings

// Round 934: the scoped rules' shape -- read from JSON, made canonical,
// checked, and refused with the reason. NEGATIVE: before round 934 the
// registry has no "rules".

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// catalog934 has one skill group (two levels), a group-less skill and one
// item, synthetic.
type catalog934 struct{}

func (catalog934) Skill(e string) (Ref, bool) {
	switch e {
	case "9341", "SKILL_TEST_BLADE_A_01":
		return Ref{ID: 9341, Code: "SKILL_TEST_BLADE_A_01", Group: 93}, true
	case "9342", "SKILL_TEST_BLADE_A_02":
		return Ref{ID: 9342, Code: "SKILL_TEST_BLADE_A_02", Group: 93}, true
	case "9349", "SKILL_TEST_MOB":
		return Ref{ID: 9349, Code: "SKILL_TEST_MOB"}, true
	}
	return Ref{}, false
}

func (catalog934) Item(e string) (Ref, bool) {
	if e == "9301" || e == "ITEM_TEST_RETURN_SCROLL" {
		return Ref{ID: 9301, Code: "ITEM_TEST_RETURN_SCROLL"}, true
	}
	return Ref{}, false
}

func withCatalog934(t *testing.T) {
	t.Helper()
	SetCatalog(catalog934{})
	t.Cleanup(func() { SetCatalog(nil); Reset() })
}

func TestRules934EmptyByDefault(t *testing.T) {
	d := Default()
	if d.Rules.Len() != 0 || d.Rules.List() != nil || d.Rules.String() != "" {
		t.Fatalf("default rules %+v", d.Rules)
	}
	if v, _ := d.Field("rules"); !reflect.DeepEqual(v, []Rule{}) {
		t.Fatalf("default field %#v", v)
	}
	if b, _ := json.Marshal(func() any { v, _ := d.Field("rules"); return v }()); string(b) != "[]" {
		t.Fatalf("default JSON %s", b)
	}
	r, err := ParseRules([]byte(" [ ] "))
	if err != nil || r != (Rules{}) {
		t.Fatalf("[] -> %+v %v", r, err)
	}
}

// The canonical form: code names in capitals, ids as decimal strings (a
// number accepted), each entry once in order, actions and zones in lower
// case, worlds in capitals, a dungeon's signed-short region as its 16-bit id.
func TestRules934Canonical(t *testing.T) {
	withCatalog934(t)
	raw := `[{"id":"no-pk-town","what":{"actions":["PK","pk","Exchange"]},"where":{"town":true}},
	 {"id":"cave","what":{"skills":["skill_test_blade_a_02",9349,"9349"],"items":[9301]},
	  "where":{"regions":[-32767,25000,25000],"zones":["Jangan"],"worlds":["ins_test_world"],"job_mode":false},
	  "message":"Not in here."}]`
	r, err := ParseRules([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	f, tr := false, true
	want := []Rule{
		{ID: "no-pk-town", What: RuleWhat{Actions: []string{"pk", "exchange"}}, Where: RuleWhere{Town: &tr}},
		{ID: "cave", What: RuleWhat{Skills: []string{"SKILL_TEST_BLADE_A_02", "9349"}, Items: []string{"9301"}},
			Where:   RuleWhere{Regions: []int{0x8001, 25000}, Zones: []string{"jangan"}, Worlds: []string{"INS_TEST_WORLD"}, JobMode: &f},
			Message: "Not in here."},
	}
	if got := r.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("canonical\n got %+v\nwant %+v", got, want)
	}
	if r.Len() != 2 {
		t.Fatalf("len %d", r.Len())
	}
	s := Default()
	if err := Apply(&s, map[string]json.RawMessage{"rules": json.RawMessage(raw)}); err != nil {
		t.Fatal(err)
	}
	if err := Set(s); err != nil {
		t.Fatal(err)
	}
	// The registry stays comparable: the same rules compare equal.
	again, _ := ParseRules([]byte(raw))
	if Get().Rules != again {
		t.Fatal("the same rules compare unequal")
	}
	v, _ := Get().Field("rules")
	b, _ := json.Marshal(v)
	const canon = `[{"id":"no-pk-town","what":{"actions":["pk","exchange"]},"where":{"town":true}},` +
		`{"id":"cave","what":{"skills":["SKILL_TEST_BLADE_A_02","9349"],"items":["9301"]},` +
		`"where":{"regions":[32769,25000],"zones":["jangan"],"worlds":["INS_TEST_WORLD"],"job_mode":false},"message":"Not in here."}]`
	if string(b) != canon {
		t.Fatalf("read back\n%s\nwant\n%s", b, canon)
	}
	// What it reads back is taken back unchanged.
	back, err := ParseRules(b)
	if err != nil || back != Get().Rules {
		t.Fatalf("round trip %v", err)
	}
}

// The shape is refused before the values: an unknown key, a scope OpenSRO
// does not have (with its reason), a wrong type, null.
func TestRules934ParseRefuses(t *testing.T) {
	for raw, want := range map[string]string{
		`{"id":"x"}`: "want an array of rules",
		`null`:       "want an array of rules",
		`[1]`:        "rule 0: want an object",
		`[{"id":"x","what":{"actions":["pk"]},"where":{"fortress_war":true}}]`: `"fortress_war": OpenSRO has no fortress war`,
		`[{"id":"x","what":{"actions":["pk"]},"where":{"arena":true}}]`:        `"arena": OpenSRO has no battle arena`,
		`[{"id":"x","what":{"actions":["pk"]},"where":{"CTF":true}}]`:          `"CTF": OpenSRO has no capture the flag`,
		`[{"id":"x","what":{"actions":["pk"]},"where":{"region":[1]}}]`:        `rule 0 where: unknown key "region"`,
		`[{"id":"x","what":{"actions":["pk"],"jobs":["thief"]}}]`:              `rule 0 what: unknown key "jobs"`,
		`[{"id":"x","how":"refuse","what":{"actions":["pk"]}}]`:                `rule 0: unknown key "how"`,
		`[{"id":"x","what":{"skills":[1.5]}}]`:                                 "rule 0 what skills: entry 0 (1.5)",
		`[{"id":"x","what":{"items":[-3]}}]`:                                   "rule 0 what items: entry 0 (-3)",
		`[{"id":"x","what":{"actions":["pk"]},"where":{"regions":[1.5]}}]`:     "rule 0:",
		`[{"id":"x","what":{"actions":["pk"]},"where":{"town":"yes"}}]`:        "rule 0:",
		`[{"id":7,"what":{"actions":["pk"]}}]`:                                 "rule 0:",
	} {
		if _, err := ParseRules([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", raw, err, want)
		}
	}
}

// Validate names every bad rule and leaves the registry as it was.
func TestRules934Validate(t *testing.T) {
	withCatalog934(t)
	long := strings.Repeat("x", MaxRuleMessageBytes+1)
	for raw, want := range map[string]string{
		`[{"id":"a","what":{"actions":["pk"]}},{"id":"a","what":{"actions":["stall"]}}]`: `rule 1 ("a"): the same id as rule 0`,
		`[{"id":"","what":{"actions":["pk"]}}]`:                                          `rule 0 (""): an id is 1-64`,
		`[{"id":"has space","what":{"actions":["pk"]}}]`:                                 `an id is`,
		`[{"id":"a","what":{}}]`:                                                         `what refuses nothing`,
		`[{"id":"a","what":{"actions":["duel","pk","warp"]}}]`:                           `unknown action "duel", "warp" (want alchemy, berserk, drop, exchange, exit, party, pk, restart, ride, stall, teleport, teleport_gate, teleport_portal, teleport_recall, teleport_scroll, teleport_walk_in, trace, trade)`,
		`[{"id":"a","what":{"skills":["SKILL_GONE",9341]}}]`:                             `skills: no such skill: "SKILL_GONE"`,
		`[{"id":"a","what":{"items":["ITEM_GONE"]}}]`:                                    `items: no such item: "ITEM_GONE"`,
		`[{"id":"a","what":{"actions":["pk"]},"where":{"regions":[70000]}}]`:             `region 70000: want a 16-bit region id`,
		`[{"id":"a","what":{"actions":["pk"]},"where":{"regions":[-40000]}}]`:            `region -40000`,
		`[{"id":"a","what":{"actions":["pk"]},"where":{"zones":["two words"]}}]`:         `zone "two words": not a zone label`,
		`[{"id":"a","what":{"actions":["pk"]},"where":{"worlds":["INS-1"]}}]`:            `world "INS-1"`,
		`[{"id":"a","what":{"actions":["pk"]},"message":"` + long + `"}]`:                `message: 257 bytes`,
	} {
		before := Get()
		s := Default()
		err := Apply(&s, map[string]json.RawMessage{"rules": json.RawMessage(raw)})
		if err == nil {
			err = Set(s)
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", raw, err, want)
		}
		if Get() != before {
			t.Fatalf("%s changed the registry", raw)
		}
	}
	var many []string
	for i := 0; i <= MaxRules; i++ {
		many = append(many, `{"id":"r-`+itoa(i)+`","what":{"actions":["pk"]}}`)
	}
	r, err := ParseRules([]byte("[" + strings.Join(many, ",") + "]"))
	if err != nil {
		t.Fatal(err)
	}
	s := Default()
	s.Rules = r
	if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "257 rules, want at most 256") {
		t.Fatalf("too many: %v", err)
	}
	// Without a catalog only the form of a skill or an item is checked.
	SetCatalog(nil)
	ok, err := ParseRules([]byte(`[{"id":"a","what":{"skills":["SKILL_ANY"],"items":[5]}}]`))
	if err != nil {
		t.Fatal(err)
	}
	s = Default()
	s.Rules = ok
	if err := s.Validate(); err != nil {
		t.Fatalf("no catalog: %v", err)
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}
