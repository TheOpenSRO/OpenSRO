package settings

// Round 934 (OURS throughout): the operator's scoped rules. A rule refuses
// some skills, items or actions only where its scope says so: in named
// regions, zones or instance worlds, in a town or outside one, in a job
// suit or out of one. The original has nothing of the kind; the game server
// checks the rules where each refused thing is asked for (session
// scopedrules.go) and answers with a reply the client already words.
//
// The list is empty by default, and an empty list changes nothing: every
// check starts with Rules.Len() == 0 and returns.
//
// A rule (its JSON, which the control API's GET and PATCH /v1/settings
// carry as the field "rules"):
//
//	{"id": "no-pk-in-town",                   1-64 of A-Z a-z 0-9 . _ : -, unique
//	 "what":  {"skills": [ids or code names],  each entry its whole skill group, as blocked_skills
//	           "items":  [ids or code names],
//	           "actions": ["exchange", "stall", "party", "pk", "trade"]},
//	 "where": {"regions": [16-bit region ids],  where the character stands (dungeons with bit 15)
//	           "zones":   [zone labels],        as GET /v1/players reports "zone"
//	           "worlds":  [instance world codes],
//	           "town":    true | false,          in a town region, or outside every town
//	           "job_mode": true | false},        wearing a job suit, or not
//	 "message": "a line the player is shown"}   optional
//
// "what" needs at least one entry. Every scope given in "where" must hold;
// a list holds when any of its entries does; an empty "where" is everywhere.
// The first rule in the list that refuses a thing where the character
// stands is the one that answers (its id goes in the event).
//
// No scope exists for a fortress war, a battle arena or capture the flag:
// OpenSRO runs none of them (internal/siege and internal/arena are the
// recovered rules only; round 931). A rule that names one is refused with
// that reason.
//
// The list is kept as its canonical JSON text, so a Settings stays
// comparable and immutable, as round 913's lists are.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

// Bounds.
const (
	// MaxRules bounds the list.
	MaxRules = 256
	// MaxRuleIDBytes bounds a rule's id.
	MaxRuleIDBytes = 64
	// MaxRuleMessageBytes bounds a rule's message.
	MaxRuleMessageBytes = 256
)

// The actions a rule can refuse.
const (
	// RuleActionExchange: asking for an exchange (0x7081), by the one who
	// asks or of the one asked.
	RuleActionExchange = "exchange"
	// RuleActionStall: opening a stall (0x70B1) and entering one (0x70B3).
	RuleActionStall = "stall"
	// RuleActionParty: forming a party and inviting to one (0x7060, 0x7062,
	// either side), a party-matching entry and a request to join one
	// (0x7069, 0x706D).
	RuleActionParty = "party"
	// RuleActionPK: attacking another player or another player's COS, any
	// kind of player fight (a cape's, a job's, a guild war's, a murder),
	// by the attacker or on the one attacked.
	RuleActionPK = "pk"
	// RuleActionTrade: buying and selling a trader's specialty goods at a
	// specialty shop (0x7034 types 0x13 and 0x14).
	RuleActionTrade = "trade"
)

// Round 936 adds the teleport actions (rules936.go), round 940 seven more
// (rules940.go). Sorted.
var ruleActions = []string{RuleActionAlchemy, RuleActionBerserk, RuleActionDrop, RuleActionExchange, RuleActionExit,
	RuleActionParty, RuleActionPK, RuleActionRestart, RuleActionRide, RuleActionStall, RuleActionTeleport,
	RuleActionTeleportGate, RuleActionTeleportPortal, RuleActionTeleportRecall, RuleActionTeleportScroll,
	RuleActionTeleportWalkIn, RuleActionTrace, RuleActionTrade}

// RuleActionNames are the actions a rule can name, sorted.
func RuleActionNames() []string { return append([]string(nil), ruleActions...) }

// RuleWhatNames and RuleWhereNames are the keys a rule's "what" and "where"
// take (GET /v1/capabilities lists them).
func RuleWhatNames() []string  { return []string{"actions", "items", "skills"} }
func RuleWhereNames() []string { return []string{"job_mode", "regions", "town", "worlds", "zones"} }

// absentScopes are the scopes a tool may ask for that OpenSRO does not have,
// with the reason a rule naming one is refused.
var absentScopes = map[string]string{
	"fortress_war":     "OpenSRO has no fortress war",
	"fortress":         "OpenSRO has no fortress war",
	"arena":            "OpenSRO has no battle arena",
	"battle_arena":     "OpenSRO has no battle arena",
	"ctf":              "OpenSRO has no capture the flag",
	"capture_the_flag": "OpenSRO has no capture the flag",
}

// Rule is one scoped rule (see the file's comment).
type Rule struct {
	ID    string    `json:"id"`
	What  RuleWhat  `json:"what"`
	Where RuleWhere `json:"where"`
	// To and When are round 936's (rules936.go): a teleport rule's
	// destination, and the hours and days a rule holds.
	To      *RuleTo   `json:"to,omitempty"`
	When    *RuleWhen `json:"when,omitempty"`
	Message string    `json:"message,omitempty"`
}

// RuleWhat is what a rule refuses.
type RuleWhat struct {
	Skills  []string `json:"skills,omitempty"`
	Items   []string `json:"items,omitempty"`
	Actions []string `json:"actions,omitempty"`
}

// RuleWhere is where it refuses it: every scope given must hold.
type RuleWhere struct {
	Regions []int    `json:"regions,omitempty"`
	Zones   []string `json:"zones,omitempty"`
	Worlds  []string `json:"worlds,omitempty"`
	Town    *bool    `json:"town,omitempty"`
	JobMode *bool    `json:"job_mode,omitempty"`
}

// Rules is the canonical list. The zero Rules is empty.
type Rules struct {
	text string
}

// Len is how many rules the list has.
func (r Rules) Len() int {
	if r.text == "" {
		return 0
	}
	return len(r.List())
}

// String is the list's canonical JSON ("" when empty).
func (r Rules) String() string { return r.text }

type parsedRules struct {
	text string
	list []Rule
}

var lastParsed atomic.Pointer[parsedRules]

// List is the rules in order; nil when empty. The caller must not change
// them.
func (r Rules) List() []Rule {
	if r.text == "" {
		return nil
	}
	if p := lastParsed.Load(); p != nil && p.text == r.text {
		return p.list
	}
	var list []Rule
	if err := json.Unmarshal([]byte(r.text), &list); err != nil {
		// The text is only ever MakeRules's json.Marshal.
		return nil
	}
	lastParsed.Store(&parsedRules{text: r.text, list: list})
	return list
}

// MakeRules is the canonical list of rules: each list's entries made
// canonical and kept once, in order. It checks nothing (Validate does).
func MakeRules(rules ...Rule) Rules {
	if len(rules) == 0 {
		return Rules{}
	}
	out := make([]Rule, len(rules))
	for i, r := range rules {
		out[i] = canonRule(r)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return Rules{}
	}
	return Rules{text: string(b)}
}

func canonRule(r Rule) Rule {
	c := Rule{ID: strings.TrimSpace(r.ID), Message: r.Message}
	c.What.Skills = RefList(r.What.Skills...).Entries()
	c.What.Items = RefList(r.What.Items...).Entries()
	c.What.Actions = listOf(r.What.Actions, strings.ToLower).Entries()
	seen := map[int]bool{}
	for _, id := range r.Where.Regions {
		if id < 0 && id >= -0x8000 {
			// A dungeon's id as the tables store it, a signed short.
			id &= 0xFFFF
		}
		if !seen[id] {
			seen[id] = true
			c.Where.Regions = append(c.Where.Regions, id)
		}
	}
	c.Where.Zones = listOf(r.Where.Zones, strings.ToLower).Entries()
	c.Where.Worlds = listOf(r.Where.Worlds, strings.ToUpper).Entries()
	if r.Where.Town != nil {
		v := *r.Where.Town
		c.Where.Town = &v
	}
	if r.Where.JobMode != nil {
		v := *r.Where.JobMode
		c.Where.JobMode = &v
	}
	c.To = canonTo(r.To)
	c.When = canonWhen(r.When)
	return c
}

// ruleJSON is a rule as sent: the lists of skills and items take whole
// numbers as well as strings.
type ruleJSON struct {
	ID   string `json:"id"`
	What struct {
		Skills  []json.RawMessage `json:"skills"`
		Items   []json.RawMessage `json:"items"`
		Actions []string          `json:"actions"`
	} `json:"what"`
	Where   RuleWhere       `json:"where"`
	To      *RuleTo         `json:"to"`
	When    json.RawMessage `json:"when"`
	Message string          `json:"message"`
}

// refEntriesOf reads an array's entries: strings, or whole numbers (an id).
func refEntriesOf(items []json.RawMessage) ([]string, error) {
	out := make([]string, 0, len(items))
	for i, it := range items {
		var str string
		if err := decodeStrict(it, &str); err == nil {
			out = append(out, str)
			continue
		}
		var n int64
		if err := decodeStrict(it, &n); err != nil || n < 0 {
			return nil, fmt.Errorf("entry %d (%s): want a string or a whole number", i, bytes.TrimSpace(it))
		}
		out = append(out, strconv.FormatInt(n, 10))
	}
	return out, nil
}

// checkKeys refuses an object key outside known, naming a scope OpenSRO
// does not have by its reason.
func checkKeys(raw json.RawMessage, where string, known ...string) error {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("%s: want an object", where)
	}
	var bad []string
	for k := range m {
		ok := false
		for _, n := range known {
			if k == n {
				ok = true
				break
			}
		}
		if ok {
			continue
		}
		if why, absent := absentScopes[strings.ToLower(k)]; absent {
			return fmt.Errorf("%s: %q: %s, so no rule can name it", where, k, why)
		}
		bad = append(bad, k)
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%s: unknown key %s (want %s)", where, quoted(bad), strings.Join(known, ", "))
	}
	return nil
}

// ParseRules reads a JSON array of rules (the API's value, the -rules-file's
// content) into the canonical list. It refuses a value of the wrong shape:
// an unknown key, a wrong type, a scope OpenSRO does not have. Whether the
// skills and items exist, the ids are unique and the actions known is
// Validate's.
func ParseRules(raw []byte) (Rules, error) {
	var items []json.RawMessage
	if err := decodeStrict(raw, &items); err != nil {
		return Rules{}, fmt.Errorf("want an array of rules: %v", err)
	}
	rules := make([]Rule, 0, len(items))
	for i, it := range items {
		where := fmt.Sprintf("rule %d", i)
		var top map[string]json.RawMessage
		if err := json.Unmarshal(it, &top); err != nil || top == nil {
			return Rules{}, fmt.Errorf("%s: want an object", where)
		}
		if err := checkKeys(it, where, "id", "what", "where", "to", "when", "message"); err != nil {
			return Rules{}, err
		}
		if err := checkKeys(top["what"], where+" what", "skills", "items", "actions"); err != nil {
			return Rules{}, err
		}
		if err := checkKeys(top["where"], where+" where", RuleWhereNames()...); err != nil {
			return Rules{}, err
		}
		if err := checkKeys(top["to"], where+" to", RuleToNames()...); err != nil {
			return Rules{}, err
		}
		when, err := parseWhen(top["when"], where+" when")
		if err != nil {
			return Rules{}, err
		}
		var rj ruleJSON
		dec := json.NewDecoder(bytes.NewReader(it))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&rj); err != nil {
			return Rules{}, fmt.Errorf("%s: %v", where, err)
		}
		r := Rule{ID: rj.ID, Where: rj.Where, To: rj.To, When: when, Message: rj.Message}
		if r.What.Skills, err = refEntriesOf(rj.What.Skills); err != nil {
			return Rules{}, fmt.Errorf("%s what skills: %v", where, err)
		}
		if r.What.Items, err = refEntriesOf(rj.What.Items); err != nil {
			return Rules{}, fmt.Errorf("%s what items: %v", where, err)
		}
		r.What.Actions = rj.What.Actions
		rules = append(rules, r)
	}
	return MakeRules(rules...), nil
}

// ruleIDOK is an id's form.
func ruleIDOK(id string) bool {
	if id == "" || len(id) > MaxRuleIDBytes {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

// labelOK is a zone label's or a world code's form: printable, no spaces
// or commas.
func labelOK(s string) bool {
	if s == "" || len(s) > MaxEntryBytes {
		return false
	}
	for _, c := range s {
		if c <= ' ' || c == ',' || c > '~' {
			return false
		}
	}
	return true
}

func knownAction(a string) bool {
	for _, n := range ruleActions {
		if a == n {
			return true
		}
	}
	return false
}

// rulesOK is Validate's part for the scoped rules.
func rulesOK(rs Rules) error {
	if rs.text == "" {
		return nil
	}
	list := rs.List()
	if list == nil {
		return errors.New("rules: not a list of rules")
	}
	if len(list) > MaxRules {
		return fmt.Errorf("rules: %d rules, want at most %d", len(list), MaxRules)
	}
	var errs []error
	ids := map[string]int{}
	for i, r := range list {
		name := fmt.Sprintf("rules: rule %d (%q)", i, r.ID)
		if !ruleIDOK(r.ID) {
			errs = append(errs, fmt.Errorf("%s: an id is 1-%d of A-Z a-z 0-9 . _ : -", name, MaxRuleIDBytes))
		} else if j, dup := ids[r.ID]; dup {
			errs = append(errs, fmt.Errorf("%s: the same id as rule %d", name, j))
		} else {
			ids[r.ID] = i
		}
		w := r.What
		if len(w.Skills)+len(w.Items)+len(w.Actions) == 0 {
			errs = append(errs, fmt.Errorf("%s: what refuses nothing (give skills, items or actions)", name))
		}
		errs = append(errs,
			refListOK(name+" skills", "skill", RefList(w.Skills...), func(c Catalog, e string) bool { _, ok := c.Skill(e); return ok }),
			refListOK(name+" items", "item", RefList(w.Items...), func(c Catalog, e string) bool { _, ok := c.Item(e); return ok }))
		var badActions []string
		for _, a := range w.Actions {
			if !knownAction(a) {
				badActions = append(badActions, a)
			}
		}
		if len(badActions) > 0 {
			errs = append(errs, fmt.Errorf("%s: unknown action %s (want %s)", name, quoted(badActions), strings.Join(ruleActions, ", ")))
		}
		for _, id := range r.Where.Regions {
			if id < 0 || id > 0xFFFF {
				errs = append(errs, fmt.Errorf("%s: region %d: want a 16-bit region id (0..65535, or a dungeon's as a signed short)", name, id))
			}
		}
		for _, z := range r.Where.Zones {
			if !labelOK(z) {
				errs = append(errs, fmt.Errorf("%s: zone %q: not a zone label", name, z))
			}
		}
		for _, z := range r.Where.Worlds {
			if !refEntryOK(z) {
				errs = append(errs, fmt.Errorf("%s: world %q: not a world's code name", name, z))
			}
		}
		errs = append(errs, toWhenOK(name, r)...)
		switch m := r.Message; {
		case len(m) > MaxRuleMessageBytes:
			errs = append(errs, fmt.Errorf("%s: message: %d bytes, want at most %d", name, len(m), MaxRuleMessageBytes))
		case !utf8.ValidString(m):
			errs = append(errs, fmt.Errorf("%s: message: not UTF-8 text", name))
		}
	}
	return errors.Join(errs...)
}
