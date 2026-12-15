package control

// Round 913: the operator's lists and job limits through the control API --
// read as arrays, changed live, refused with the bad entries named, kept in
// the state file and put back over the flags at the next boot.
// NEGATIVE: before round 913 none of these names exist.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// catalog913 has one skill group (two levels) and one item, synthetic.
type catalog913 struct{}

func (catalog913) Skill(e string) (settings.Ref, bool) {
	switch e {
	case "901", "SKILL_TEST_SPEAR_A_01":
		return settings.Ref{ID: 901, Code: "SKILL_TEST_SPEAR_A_01", Group: 40}, true
	case "902", "SKILL_TEST_SPEAR_A_02":
		return settings.Ref{ID: 902, Code: "SKILL_TEST_SPEAR_A_02", Group: 40}, true
	}
	return settings.Ref{}, false
}

func (catalog913) Item(e string) (settings.Ref, bool) {
	if e == "7001" || e == "ITEM_TEST_SCROLL" {
		return settings.Ref{ID: 7001, Code: "ITEM_TEST_SCROLL"}, true
	}
	return settings.Ref{}, false
}

func TestControl913Settings(t *testing.T) {
	settings.SetCatalog(catalog913{})
	t.Cleanup(func() { settings.SetCatalog(nil) })
	path := filepath.Join(t.TempDir(), "control-state.json")
	f := newFixture(t, path)

	code, m := f.do("GET", "/v1/settings", "")
	all, _ := m["settings"].(map[string]any)
	if code != 200 || !reflect.DeepEqual(all["blocked_skills"], []any{}) || !reflect.DeepEqual(all["blocked_jobs"], []any{}) ||
		all["max_jobs_per_ip"] != 0.0 || all["max_jobs_per_device"] != 0.0 {
		t.Fatalf("get %d %v", code, all)
	}
	code, m = f.do("PATCH", "/v1/settings",
		`{"blocked_skills":["skill_test_spear_a_02"],"blocked_items":[7001],"blocked_jobs":["thief"],"max_jobs_per_ip":1,"max_jobs_per_device":2}`)
	if code != 200 || m["persistent"] != true {
		t.Fatalf("patch %d %v", code, m)
	}
	g := settings.Get()
	if g.BlockedSkills.String() != "SKILL_TEST_SPEAR_A_02" || g.BlockedItems.String() != "7001" || g.BlockedJobs.String() != "thief" ||
		g.MaxJobsPerIP != 1 || g.MaxJobsPerDevice != 2 {
		t.Fatalf("after the patch %+v", g)
	}
	now, _ := m["settings"].(map[string]any)
	if !reflect.DeepEqual(now["blocked_skills"], []any{"SKILL_TEST_SPEAR_A_02"}) || !reflect.DeepEqual(now["blocked_items"], []any{"7001"}) {
		t.Fatalf("the answer's settings: %v", m)
	}
	if log := f.log.String(); !strings.Contains(log, `\"blocked_jobs\":[\"thief\"]`) {
		t.Fatalf("audit:\n%s", log)
	}
	if changed, _ := m["changed"].([]any); len(changed) != 5 {
		t.Fatalf("changed %v", m["changed"])
	}

	// Refused: unknown rows named, a bad kind, a bad type; nothing changes.
	before := settings.Get()
	for body, want := range map[string]string{
		`{"blocked_skills":["SKILL_TEST_SPEAR_A_09",902,"77"]}`: `blocked skills: no such skill: "SKILL_TEST_SPEAR_A_09", "77"`,
		`{"blocked_items":["ITEM_GONE"]}`:                       `blocked items: no such item: "ITEM_GONE"`,
		`{"blocked_jobs":["farmer"]}`:                           `blocked jobs: not a job kind: "farmer"`,
		`{"blocked_jobs":"thief"}`:                              "blocked_jobs",
		`{"max_jobs_per_ip":-1}`:                                "max jobs per ip -1",
	} {
		code, m := f.do("PATCH", "/v1/settings", body)
		if code != 400 || !strings.Contains(errMessage(m), want) {
			t.Errorf("%s: %d %v", body, code, m)
		}
		if settings.Get() != before {
			t.Fatalf("%s changed the registry", body)
		}
	}

	// The file keeps the arrays; a restart over other flags puts them back.
	b, _ := os.ReadFile(path)
	var file stateFile
	var jobsKept []string
	if err := json.Unmarshal(b, &file); err != nil || json.Unmarshal(file.Settings["blocked_jobs"], &jobsKept) != nil ||
		!reflect.DeepEqual(jobsKept, []string{"thief"}) || len(file.Settings) != 5 {
		t.Fatalf("the file: %v\n%s", err, b)
	}
	settings.Reset()
	if _, err := settings.Update(func(s *settings.Settings) { s.BlockedJobs = settings.JobList("hunter"); s.MaxJobsPerIP = 5 }); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenState(path); err != nil {
		t.Fatal(err)
	}
	if g := settings.Get(); g.BlockedJobs.String() != "thief" || g.MaxJobsPerIP != 1 || g.BlockedSkills.String() != "SKILL_TEST_SPEAR_A_02" {
		t.Fatalf("after the restart %+v", g)
	}
	// null puts a field back to its default (nothing blocked).
	if code, m := f.do("PATCH", "/v1/settings", `{"blocked_skills":null,"blocked_jobs":[]}`); code != 200 ||
		settings.Get().BlockedSkills.Len() != 0 || settings.Get().BlockedJobs.Len() != 0 {
		t.Fatalf("null %d %v", code, m)
	}
	// A file naming a row the tables no longer have stops the boot.
	if err := os.WriteFile(path, []byte(`{"version":1,"settings":{"blocked_items":["ITEM_GONE"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenState(path); err == nil || !strings.Contains(err.Error(), `no such item: "ITEM_GONE"`) {
		t.Fatalf("bad file: %v", err)
	}
}
