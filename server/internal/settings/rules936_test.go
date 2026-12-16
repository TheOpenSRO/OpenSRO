package settings

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Round 936: "to", "when", the teleport actions and server_name.

func parse936(t *testing.T, raw string) Rules {
	t.Helper()
	r, err := ParseRules([]byte(raw))
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	s := Default()
	s.Rules = r
	if err := s.Validate(); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return r
}

// The canonical form: hours as "HH:MM" (whole numbers taken), days by their
// three letters, zones lower case, worlds upper case, a dungeon's region as
// 16 bits, duplicates dropped, an empty "to"/"when" gone.
func TestRules936Canonical(t *testing.T) {
	r := parse936(t, `[{"id":"a","what":{"actions":["teleport_gate","teleport"]},`+
		`"to":{"regions":[26265,-32000,26265],"zones":["DonWhang"],"worlds":["ins_test_01"],"town":false},`+
		`"when":{"hours":[[22,"6:00"],["22:00","06:00"],["9:30",24]],"days":["Saturday","sun","SAT"]}},`+
		`{"id":"b","what":{"actions":["stall"]},"to":{},"when":{}}]`)
	got := string(r.String())
	want := `[{"id":"a","what":{"actions":["teleport_gate","teleport"]},"where":{},` +
		`"to":{"regions":[26265,33536],"zones":["donwhang"],"worlds":["INS_TEST_01"],"town":false},` +
		`"when":{"hours":[["22:00","06:00"],["09:30","24:00"]],"days":["sat","sun"]}},` +
		`{"id":"b","what":{"actions":["stall"]},"where":{}}]`
	if got != want {
		t.Fatalf("canonical\n got %s\nwant %s", got, want)
	}
	// The canonical text parses to itself.
	if again := string(parse936(t, got).String()); again != got {
		t.Fatalf("not a fixed point: %s", again)
	}
}

func TestRules936Refusals(t *testing.T) {
	for raw, want := range map[string]string{
		`[{"id":"a","what":{"actions":["stall"]},"to":{"zones":["jangan"]}}]`:               `only a teleport rule has a destination (its what names "stall")`,
		`[{"id":"a","what":{"skills":["SKILL_X"]},"to":{"zones":["jangan"]}}]`:              `only a teleport rule has a destination`,
		`[{"id":"a","what":{"actions":["teleport"]},"to":{"regions":[70000]}}]`:             `to: region 70000`,
		`[{"id":"a","what":{"actions":["teleport"]},"to":{"zones":["two words"]}}]`:         `to: zone "two words"`,
		`[{"id":"a","what":{"actions":["teleport"]},"to":{"worlds":["INS-1"]}}]`:            `to: world "INS-1"`,
		`[{"id":"a","what":{"actions":["teleport"]},"to":{"planet":["x"]}}]`:                `planet`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[[25,3]]}}]`:            `window 0`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[[1.5,3]]}}]`:           `window 0`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[["10:00","10:00"]]}}]`: `starts where it ends`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[["24:00","02:00"]]}}]`: `starts at 24:00`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[["10:60","11:00"]]}}]`: `window 0`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[["10:00"]]}}]`:         `want [start, end]`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[[true,1]]}}]`:          `want a whole hour`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"days":["someday"]}}]`:          `unknown day "someday"`,
		`[{"id":"a","what":{"actions":["teleport"]},"when":{"months":["jan"]}}]`:            `months`,
		`[{"id":"a","what":{"actions":["warp"]}}]`:                                          `unknown action "warp"`,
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
	var hours []string
	for i := 0; i <= MaxRuleWindows; i++ {
		hours = append(hours, `[0,1]`)
	}
	raw := `[{"id":"a","what":{"actions":["teleport"]},"when":{"hours":[` + strings.Join(hours, ",") + `]}}]`
	r, err := ParseRules([]byte(raw))
	if err == nil {
		s := Default()
		s.Rules = r
		err = s.Validate()
	}
	// Duplicates collapse, so 25 equal windows are one: allowed.
	if err != nil {
		t.Fatalf("25 equal windows: %v", err)
	}
}

func TestRules936Window(t *testing.T) {
	day := func(d, hh, mm int) time.Time { return time.Date(2026, 12, d, hh, mm, 0, 0, time.Local) } // the 16th is a Wednesday
	for _, c := range []struct {
		when string
		at   time.Time
		want bool
	}{
		{`{"hours":[["10:00","11:00"]]}`, day(16, 10, 0), true},
		{`{"hours":[["10:00","11:00"]]}`, day(16, 10, 59), true},
		{`{"hours":[["10:00","11:00"]]}`, day(16, 11, 0), false},
		{`{"hours":[["10:00","11:00"]]}`, day(16, 9, 59), false},
		{`{"hours":[["22:00","06:00"]]}`, day(16, 23, 0), true},
		{`{"hours":[["22:00","06:00"]]}`, day(16, 5, 59), true},
		{`{"hours":[["22:00","06:00"]]}`, day(16, 6, 0), false},
		{`{"hours":[["22:00","06:00"]]}`, day(16, 21, 59), false},
		{`{"hours":[["00:00","24:00"]]}`, day(16, 23, 59), true},
		{`{"hours":[[8,9],[20,21]]}`, day(16, 20, 30), true},
		{`{"hours":[[8,9],[20,21]]}`, day(16, 12, 0), false},
		{`{"days":["wed"]}`, day(16, 0, 0), true},
		{`{"days":["wed"]}`, day(17, 0, 0), false},
		// A Wednesday-night window holds into Thursday's early hours, and a
		// Tuesday-night one does not reach Wednesday evening.
		{`{"hours":[["22:00","06:00"]],"days":["wed"]}`, day(17, 3, 0), true},
		{`{"hours":[["22:00","06:00"]],"days":["wed"]}`, day(16, 3, 0), false},
		{`{"hours":[["22:00","06:00"]],"days":["wed"]}`, day(16, 22, 0), true},
		{`{"hours":[["22:00","06:00"]],"days":["tue"]}`, day(16, 3, 0), true},
		{`{"hours":[["22:00","06:00"]],"days":["tue"]}`, day(16, 22, 0), false},
	} {
		r := parse936(t, `[{"id":"a","what":{"actions":["stall"]},"when":`+c.when+`}]`)
		if got := CompileWhen(r.List()[0].When).Holds(c.at); got != c.want {
			t.Errorf("%s at %s: %v, want %v", c.when, c.at.Format("Mon 15:04"), got, c.want)
		}
	}
	if !CompileWhen(nil).Holds(time.Now()) {
		t.Fatal("no when must always hold")
	}
}

// A rule with neither is round 934's: its JSON has no "to" or "when".
func TestRules936Unchanged934(t *testing.T) {
	raw := `[{"id":"a","what":{"actions":["pk"]},"where":{"town":true}}]`
	r := parse936(t, raw)
	if got := string(r.String()); got != raw {
		t.Fatalf("%s", got)
	}
	if l := r.List(); l[0].To != nil || l[0].When != nil {
		t.Fatalf("%+v", l[0])
	}
}

func TestServerName936(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	if Get().ServerName != DefaultServerName || DefaultServerName != "OpenSRO" {
		t.Fatalf("default %q", Get().ServerName)
	}
	s := Default()
	if err := Apply(&s, map[string]json.RawMessage{"server_name": json.RawMessage(`"Test Shard"`)}); err != nil {
		t.Fatal(err)
	}
	if err := Set(s); err != nil || Get().ServerName != "Test Shard" {
		t.Fatalf("%v %q", err, Get().ServerName)
	}
	for _, bad := range []string{`""`, `" lead"`, `"trail "`, `"tab\there"`, `"` + strings.Repeat("x", MaxServerNameBytes+1) + `"`, `5`} {
		s := Default()
		err := Apply(&s, map[string]json.RawMessage{"server_name": json.RawMessage(bad)})
		if err == nil {
			err = s.Validate()
		}
		if err == nil {
			t.Errorf("server_name %s accepted", bad)
		}
	}
}
