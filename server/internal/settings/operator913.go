package settings

// Round 913 (OURS throughout): the operator's lists -- the skills, the items
// and the job kinds nobody may use -- and the job limits, characters wearing
// a job suit at once from one address and from one device. The original has
// none of them; the game server enforces each at the one place the action is
// asked for (session/operatorrules.go), answering with a code from the
// original client's own tables, so the player is told why.
//
// A list is kept in its canonical form, its entries joined by commas: a
// string, so a Settings stays comparable and immutable. The entries are what
// the operator wrote, made canonical:
//
//   - a skill or an item: a decimal ref id ("3364") or a code name, upper
//     case ("SKILL_CH_SPEAR_PIERCE_A_02"). A skill entry stands for its whole
//     skill group (every level of the skill, and every step of a chain),
//     whichever level it names; a row with no group (a monster's skill) is
//     itself alone. An item entry is that one item row.
//   - a job kind: "trader", "thief" or "hunter" (docs/protocol/jobs.md's
//     three kinds); "robber" (the engine's word) and the kind numbers 1, 2,
//     3 are taken too.
//
// Whether an id or a code name exists is the Catalog's to say (cmd/server
// registers the server's item and skill tables with SetCatalog); Validate
// refuses a list naming any that does not, and names them.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
)

// MaxListEntries bounds a list; MaxEntryBytes an entry.
const (
	MaxListEntries = 4096
	MaxEntryBytes  = 128
)

// List is an operator's list, canonical (see the file's comment). The zero
// List is empty.
type List struct {
	text string
}

// Entries are the list's entries in order; nil when empty.
func (l List) Entries() []string {
	if l.text == "" {
		return nil
	}
	return strings.Split(l.text, ",")
}

// Len is how many entries the list has.
func (l List) Len() int {
	if l.text == "" {
		return 0
	}
	return strings.Count(l.text, ",") + 1
}

// String is the entries joined by commas (a flag's form).
func (l List) String() string { return l.text }

// Has reports a canonical entry.
func (l List) Has(entry string) bool {
	for _, e := range l.Entries() {
		if e == entry {
			return true
		}
	}
	return false
}

// listOf makes a List of entries, each made canonical by canon, the empty
// ones dropped and the repeats kept once, in the given order. An entry with
// commas in it (a JSON string "A,B") is read as the entries between them.
func listOf(entries []string, canon func(string) string) List {
	var out []string
	seen := map[string]bool{}
	for _, raw := range entries {
		for _, e := range strings.Split(raw, ",") {
			c := canon(strings.TrimSpace(e))
			if c == "" || seen[c] {
				continue
			}
			seen[c] = true
			out = append(out, c)
		}
	}
	return List{text: strings.Join(out, ",")}
}

// canonRef is a skill's or an item's entry: a number as plain decimal, else
// the code name in upper case.
func canonRef(e string) string {
	if e == "" {
		return ""
	}
	if n, err := strconv.ParseInt(e, 10, 64); err == nil && n >= 0 {
		return strconv.FormatInt(n, 10)
	}
	return strings.ToUpper(e)
}

// The job kinds' names (docs/protocol/jobs.md: kind 1 trader, 2 thief -- the
// engine's "robber" -- and 3 hunter).
const (
	JobTrader = "trader"
	JobThief  = "thief"
	JobHunter = "hunter"
)

// JobName is a job kind's name, "" for none (0, 4 or anything else).
func JobName(kind int) string {
	switch kind {
	case 1:
		return JobTrader
	case 2:
		return JobThief
	case 3:
		return JobHunter
	}
	return ""
}

func canonJob(e string) string {
	switch l := strings.ToLower(e); l {
	case "1", JobTrader:
		return JobTrader
	case "2", JobThief, "robber":
		return JobThief
	case "3", JobHunter:
		return JobHunter
	default:
		return l
	}
}

// RefList is a skill or item list of entries.
func RefList(entries ...string) List { return listOf(entries, canonRef) }

// JobList is a job kind list of entries.
func JobList(entries ...string) List { return listOf(entries, canonJob) }

// ParseRefList and ParseJobList read a flag's or a variable's
// comma-separated text.
func ParseRefList(text string) List { return RefList(text) }
func ParseJobList(text string) List { return JobList(text) }

// Ref is the row an entry names: its ref id, its code name and, for a
// skill, its skill group (0 for a row with none).
type Ref struct {
	ID    int64
	Code  string
	Group int64
}

// Catalog says what a skill's or an item's entry names: the server's item
// and skill tables (cmd/server, SetCatalog).
type Catalog interface {
	// Skill is the skill row an entry (a decimal id or a code name) names.
	Skill(entry string) (Ref, bool)
	// Item is the item row an entry names.
	Item(entry string) (Ref, bool)
}

type catalogSlot struct {
	c     Catalog
	epoch uint64
}

var (
	catalog      atomic.Pointer[catalogSlot]
	catalogEpoch atomic.Uint64
)

// SetCatalog registers the tables the lists are checked against and
// resolved through; nil checks only an entry's form.
func SetCatalog(c Catalog) {
	if c == nil {
		catalog.Store(nil)
		return
	}
	catalog.Store(&catalogSlot{c: c, epoch: catalogEpoch.Add(1)})
}

// CatalogNow is the registered tables, nil for none, and a number that
// changes with every SetCatalog (a cache built from the tables keys on it).
func CatalogNow() (Catalog, uint64) {
	if p := catalog.Load(); p != nil {
		return p.c, p.epoch
	}
	return nil, 0
}

// refEntryOK is an entry's form: digits, or a code name's letters, digits
// and underscores.
func refEntryOK(e string) bool {
	if e == "" || len(e) > MaxEntryBytes {
		return false
	}
	for _, r := range e {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// quoted lists entries for an error.
func quoted(es []string) string {
	q := make([]string, len(es))
	for i, e := range es {
		q[i] = strconv.Quote(e)
	}
	return strings.Join(q, ", ")
}

// refListOK checks a skill or item list: its size, each entry's form and,
// with a catalog, that each names a row of the table.
func refListOK(what, kind string, l List, exists func(Catalog, string) bool) error {
	es := l.Entries()
	if len(es) > MaxListEntries {
		return fmt.Errorf("%s: %d entries, want at most %d", what, len(es), MaxListEntries)
	}
	var bad, unknown []string
	cat, _ := CatalogNow()
	for _, e := range es {
		switch {
		case !refEntryOK(e):
			bad = append(bad, e)
		case cat != nil && !exists(cat, e):
			unknown = append(unknown, e)
		}
	}
	var errs []error
	if len(bad) > 0 {
		errs = append(errs, fmt.Errorf("%s: not an id or a code name: %s", what, quoted(bad)))
	}
	if len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("%s: no such %s: %s", what, kind, quoted(unknown)))
	}
	return errors.Join(errs...)
}

func jobListOK(l List) error {
	var bad []string
	for _, e := range l.Entries() {
		if e != JobTrader && e != JobThief && e != JobHunter {
			bad = append(bad, e)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("blocked jobs: not a job kind: %s (want %s, %s or %s)", quoted(bad), JobTrader, JobThief, JobHunter)
	}
	return nil
}

// operatorOK is Validate's part for round 913's settings.
func operatorOK(s Settings) error {
	return errors.Join(
		refListOK("blocked skills", "skill", s.BlockedSkills, func(c Catalog, e string) bool { _, ok := c.Skill(e); return ok }),
		refListOK("blocked items", "item", s.BlockedItems, func(c Catalog, e string) bool { _, ok := c.Item(e); return ok }),
		jobListOK(s.BlockedJobs),
		intOK("max jobs per ip", s.MaxJobsPerIP, 0, MaxMaxPlayers),
		intOK("max jobs per device", s.MaxJobsPerDevice, 0, MaxMaxPlayers),
	)
}
