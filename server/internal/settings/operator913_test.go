package settings

// Round 913: the operator's lists and the job limits in the registry -- the
// lists' canonical form, the checks (an entry's form, the tables' rows, the
// job kinds, the limits' range) and the JSON a control API field reads and
// writes. NEGATIVE: before round 913 none of these names exist.

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// catalog913 is a table of a few synthetic rows: a skill of three levels in
// group 40, one with no group, and two items.
type catalog913 struct{}

var skills913 = []Ref{
	{ID: 901, Code: "SKILL_TEST_SPEAR_A_01", Group: 40},
	{ID: 902, Code: "SKILL_TEST_SPEAR_A_02", Group: 40},
	{ID: 903, Code: "SKILL_TEST_SPEAR_A_03", Group: 40},
	{ID: 950, Code: "SKILL_TEST_MOB_01"},
}

var items913 = []Ref{{ID: 7001, Code: "ITEM_TEST_SCROLL"}, {ID: 7002, Code: "ITEM_TEST_PILL"}}

func find913(rows []Ref, e string) (Ref, bool) {
	for _, r := range rows {
		if e == r.Code || e == strconv.FormatInt(r.ID, 10) {
			return r, true
		}
	}
	return Ref{}, false
}

func (catalog913) Skill(e string) (Ref, bool) { return find913(skills913, e) }
func (catalog913) Item(e string) (Ref, bool)  { return find913(items913, e) }

func withCatalog913(t *testing.T) {
	t.Helper()
	SetCatalog(catalog913{})
	t.Cleanup(func() { SetCatalog(nil) })
}

func TestOperator913ListsCanonical(t *testing.T) {
	if got := ParseRefList(" 0901, skill_test_spear_a_02 ,901,, ITEM_x ").String(); got != "901,SKILL_TEST_SPEAR_A_02,ITEM_X" {
		t.Fatalf("ref list %q", got)
	}
	if got := ParseJobList("Robber, 1 ,HUNTER,thief").String(); got != "thief,trader,hunter" {
		t.Fatalf("job list %q", got)
	}
	if l := ParseRefList(" , ,"); l.Len() != 0 || l.Entries() != nil || l != (List{}) {
		t.Fatalf("an empty text is the empty list: %+v", l)
	}
	l := RefList("a", "b,c")
	if l.Len() != 3 || !l.Has("C") || l.Has("c") {
		t.Fatalf("entries %v", l.Entries())
	}
	if JobName(2) != JobThief || JobName(4) != "" {
		t.Fatal("JobName")
	}
	// The registry stays comparable (a List is a string inside).
	a, b := Default(), Default()
	a.BlockedSkills, b.BlockedSkills = RefList("1", "2"), RefList("1", "2")
	if a != b {
		t.Fatal("two equal lists compare unequal")
	}
}

func TestOperator913Validate(t *testing.T) {
	ok := func(fn func(*Settings)) error {
		s := Default()
		fn(&s)
		return s.Validate()
	}
	// Without the tables only the form is checked.
	if err := ok(func(s *Settings) { s.BlockedSkills = RefList("12345", "ANY_CODE") }); err != nil {
		t.Fatalf("no catalog: %v", err)
	}
	if err := ok(func(s *Settings) { s.BlockedItems = RefList("ITEM-X", "A B") }); err == nil ||
		!strings.Contains(err.Error(), `blocked items: not an id or a code name: "ITEM-X", "A B"`) {
		t.Fatalf("a bad form: %v", err)
	}
	withCatalog913(t)
	if err := ok(func(s *Settings) {
		s.BlockedSkills = RefList("SKILL_TEST_SPEAR_A_02", "950")
		s.BlockedItems = RefList("7001", "ITEM_TEST_PILL")
		s.BlockedJobs = JobList("trader", "robber")
		s.MaxJobsPerIP, s.MaxJobsPerDevice = 2, 1
	}); err != nil {
		t.Fatalf("known entries: %v", err)
	}
	err := ok(func(s *Settings) {
		s.BlockedSkills = RefList("SKILL_TEST_SPEAR_A_09", "901", "77")
		s.BlockedItems = RefList("ITEM_NOPE")
	})
	if err == nil || !strings.Contains(err.Error(), `blocked skills: no such skill: "SKILL_TEST_SPEAR_A_09", "77"`) ||
		!strings.Contains(err.Error(), `blocked items: no such item: "ITEM_NOPE"`) {
		t.Fatalf("unknown entries: %v", err)
	}
	if err := ok(func(s *Settings) { s.BlockedJobs = JobList("trader", "farmer") }); err == nil ||
		!strings.Contains(err.Error(), `blocked jobs: not a job kind: "farmer"`) {
		t.Fatalf("a bad kind: %v", err)
	}
	for _, n := range []int{-1, MaxMaxPlayers + 1} {
		if err := ok(func(s *Settings) { s.MaxJobsPerIP = n }); err == nil || !strings.Contains(err.Error(), "max jobs per ip") {
			t.Fatalf("max jobs per ip %d: %v", n, err)
		}
		if err := ok(func(s *Settings) { s.MaxJobsPerDevice = n }); err == nil || !strings.Contains(err.Error(), "max jobs per device") {
			t.Fatalf("max jobs per device %d: %v", n, err)
		}
	}
	big := make([]string, MaxListEntries+1)
	for i := range big {
		big[i] = strconv.Itoa(i)
	}
	SetCatalog(nil)
	if err := ok(func(s *Settings) { s.BlockedItems = RefList(big...) }); err == nil || !strings.Contains(err.Error(), "entries, want at most") {
		t.Fatalf("too many: %v", err)
	}
}

// The control API's view: an array of strings and whole numbers in, the
// canonical entries out; anything else refused, the registry unchanged.
func TestOperator913Fields(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	withCatalog913(t)
	s := Get()
	for _, name := range []string{"blocked_skills", "blocked_items", "blocked_jobs"} {
		v, ok := s.Field(name)
		if !ok || !reflect.DeepEqual(v, []string{}) {
			t.Fatalf("%s empty: %#v", name, v)
		}
	}
	err := Apply(&s, map[string]json.RawMessage{
		"blocked_skills":      json.RawMessage(`["skill_test_spear_a_01", 950]`),
		"blocked_items":       json.RawMessage(`[7002]`),
		"blocked_jobs":        json.RawMessage(`["Hunter"]`),
		"max_jobs_per_ip":     json.RawMessage(`1`),
		"max_jobs_per_device": json.RawMessage(`2`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Field("blocked_skills"); !reflect.DeepEqual(v, []string{"SKILL_TEST_SPEAR_A_01", "950"}) {
		t.Fatalf("read back %#v", v)
	}
	if s.BlockedJobs.String() != "hunter" || s.MaxJobsPerIP != 1 || s.MaxJobsPerDevice != 2 {
		t.Fatalf("%+v", s)
	}
	for raw, want := range map[string]string{
		`"901"`:     "want an array",
		`null`:      "want an array",
		`[true]`:    "entry 0 (true)",
		`[1.5]`:     "entry 0 (1.5)",
		`[-3]`:      "entry 0 (-3)",
		`["a",{}]`:  "entry 1 ({})",
		`["a"] [1]`: "more than one value",
	} {
		s2 := Get()
		if err := Apply(&s2, map[string]json.RawMessage{"blocked_items": json.RawMessage(raw)}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", raw, err)
		}
	}
	// Unknown rows are Validate's, with their names.
	s3 := Get()
	if err := Apply(&s3, map[string]json.RawMessage{"blocked_items": json.RawMessage(`["ITEM_TEST_SCROLL","ITEM_GONE",8]`)}); err != nil {
		t.Fatal(err)
	}
	if err := s3.Validate(); err == nil || !strings.Contains(err.Error(), `no such item: "ITEM_GONE", "8"`) {
		t.Fatalf("validate: %v", err)
	}
}
