package settings

// Round 936 (OURS throughout): the scoped rules (rules934.go) learn three
// things a filter asked for, as generic parts of the same rule:
//
//   - teleport actions: "teleport" refuses every kind of teleport a player
//     asks for, and "teleport_gate", "teleport_walk_in", "teleport_scroll",
//     "teleport_portal" and "teleport_recall" one kind each (the session's
//     scopedrules936.go says which request each is);
//   - "to", a destination scope for a teleport rule: the regions, zones,
//     instance worlds or town the teleport arrives in. "where" stays where
//     the character stands, so a rule refuses teleports from a place
//     (where), to a place (to), or from one to another (both);
//   - "when", a time scope for every rule: hour windows on the server's
//     local clock, and optionally days of the week.
//
//	{"id": "no-gates-at-night",
//	 "what":  {"actions": ["teleport_gate"]},
//	 "to":    {"regions": [26265]},
//	 "when":  {"hours": [["22:00", "06:00"]], "days": ["sat", "sun"]}}
//
// A window is [start, end): from its start minute up to, not including, its
// end; an end before its start runs past midnight, and the hours after
// midnight belong to the day the window started on (a Saturday 22:00-06:00
// window holds until Sunday 05:59). "24:00" is the end of the day. An hour
// may be given as a whole number (20 is "20:00"); the canonical form is
// "HH:MM". "days" alone holds the whole of each day named; "hours" alone
// every day. A "when" with neither is no scope (always).
//
// Both are empty by default, and a rule without them is what it was in
// round 934.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The teleport actions (round 936).
const (
	// RuleActionTeleport refuses every kind below.
	RuleActionTeleport = "teleport"
	// RuleActionTeleportGate: a Dimensional Gate's or a teleport NPC's move
	// (a ferry, a tunnel, a guide).
	RuleActionTeleportGate = "teleport_gate"
	// RuleActionTeleportWalkIn: walking into a dungeon's or a cave's
	// teleport zone.
	RuleActionTeleportWalkIn = "teleport_walk_in"
	// RuleActionTeleportScroll: a return scroll, a reverse return scroll
	// (every option) and a thief den scroll.
	RuleActionTeleportScroll = "teleport_scroll"
	// RuleActionTeleportPortal: a portal into an instance world (the
	// Forgotten World's Dimension Hole).
	RuleActionTeleportPortal = "teleport_portal"
	// RuleActionTeleportRecall: answering yes to a summon -- a guild master's
	// recall scroll, or a party master's recall into an instance world.
	RuleActionTeleportRecall = "teleport_recall"
)

// teleportActions are the actions a rule with a "to" scope may name.
var teleportActions = []string{RuleActionTeleport, RuleActionTeleportGate, RuleActionTeleportPortal,
	RuleActionTeleportRecall, RuleActionTeleportScroll, RuleActionTeleportWalkIn}

// IsTeleportAction reports one of the teleport actions.
func IsTeleportAction(a string) bool {
	for _, n := range teleportActions {
		if a == n {
			return true
		}
	}
	return false
}

// Bounds of a "when" (OURS).
const (
	// MaxRuleWindows bounds "hours".
	MaxRuleWindows = 24
)

// RuleTo is where a teleport rule's teleport arrives: every scope given
// must hold for the destination, any entry of a list will do.
type RuleTo struct {
	Regions []int    `json:"regions,omitempty"`
	Zones   []string `json:"zones,omitempty"`
	Worlds  []string `json:"worlds,omitempty"`
	Town    *bool    `json:"town,omitempty"`
}

func (t *RuleTo) empty() bool {
	return t == nil || len(t.Regions)+len(t.Zones)+len(t.Worlds) == 0 && t.Town == nil
}

// RuleWhen is when a rule holds: any of its hour windows (every hour when
// none) on any of its days (every day when none).
type RuleWhen struct {
	Hours [][2]string `json:"hours,omitempty"`
	Days  []string    `json:"days,omitempty"`
}

func (w *RuleWhen) empty() bool { return w == nil || len(w.Hours)+len(w.Days) == 0 }

// RuleToNames and RuleWhenNames are the keys "to" and "when" take (GET
// /v1/capabilities lists them).
func RuleToNames() []string   { return []string{"regions", "town", "worlds", "zones"} }
func RuleWhenNames() []string { return []string{"days", "hours"} }

// dayNames are the days by time.Weekday.
var dayNames = [7]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// RuleDayNames are the day names "days" takes, Monday first.
func RuleDayNames() []string {
	return []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
}

// canonDay is a day's canonical name: its first three letters in lower case
// when it names a day ("Saturday", "SAT"), else the entry lower-cased (the
// check refuses it).
func canonDay(s string) string {
	l := strings.ToLower(strings.TrimSpace(s))
	full := map[string]string{"sunday": "sun", "monday": "mon", "tuesday": "tue", "wednesday": "wed",
		"thursday": "thu", "friday": "fri", "saturday": "sat"}
	if d, ok := full[l]; ok {
		return d
	}
	return l
}

func dayIndex(d string) (time.Weekday, bool) {
	for i, n := range dayNames {
		if d == n {
			return time.Weekday(i), true
		}
	}
	return 0, false
}

// clockMinute reads "H:MM" or "HH:MM", 00:00 to 24:00, as the minute of the
// day.
func clockMinute(s string) (int, bool) {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) < 1 || len(h) > 2 || len(m) != 2 {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || mm < 0 || mm > 59 || hh > 24 || hh == 24 && mm != 0 {
		return 0, false
	}
	return hh*60 + mm, true
}

// canonClock is a time's canonical "HH:MM", or s as it is when it is not
// one (the check refuses it).
func canonClock(s string) string {
	if m, ok := clockMinute(strings.TrimSpace(s)); ok {
		return fmt.Sprintf("%02d:%02d", m/60, m%60)
	}
	return s
}

func canonTo(t *RuleTo) *RuleTo {
	if t.empty() {
		return nil
	}
	c := &RuleTo{}
	seen := map[int]bool{}
	for _, id := range t.Regions {
		if id < 0 && id >= -0x8000 {
			id &= 0xFFFF
		}
		if !seen[id] {
			seen[id] = true
			c.Regions = append(c.Regions, id)
		}
	}
	c.Zones = listOf(t.Zones, strings.ToLower).Entries()
	c.Worlds = listOf(t.Worlds, strings.ToUpper).Entries()
	if t.Town != nil {
		v := *t.Town
		c.Town = &v
	}
	return c
}

func canonWhen(w *RuleWhen) *RuleWhen {
	if w.empty() {
		return nil
	}
	c := &RuleWhen{}
	seenW := map[[2]string]bool{}
	for _, win := range w.Hours {
		k := [2]string{canonClock(win[0]), canonClock(win[1])}
		if !seenW[k] {
			seenW[k] = true
			c.Hours = append(c.Hours, k)
		}
	}
	seenD := map[string]bool{}
	for _, d := range w.Days {
		d = canonDay(d)
		if !seenD[d] {
			seenD[d] = true
			c.Days = append(c.Days, d)
		}
	}
	return c
}

// whenJSON is a "when" as sent: an hour is a whole number or a "HH:MM".
type whenJSON struct {
	Hours []json.RawMessage `json:"hours"`
	Days  []string          `json:"days"`
}

// parseWhen reads a rule's "when".
func parseWhen(raw json.RawMessage, where string) (*RuleWhen, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	if err := checkKeys(raw, where, RuleWhenNames()...); err != nil {
		return nil, err
	}
	var wj whenJSON
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wj); err != nil {
		return nil, fmt.Errorf("%s: %v", where, err)
	}
	w := &RuleWhen{Days: wj.Days}
	for i, win := range wj.Hours {
		var pair []json.RawMessage
		if err := decodeStrict(win, &pair); err != nil || len(pair) != 2 {
			return nil, fmt.Errorf("%s hours: window %d (%s): want [start, end]", where, i, bytes.TrimSpace(win))
		}
		var ends [2]string
		for j, v := range pair {
			var s string
			if err := decodeStrict(v, &s); err == nil {
				ends[j] = s
				continue
			}
			var n float64
			if err := decodeStrict(v, &n); err != nil {
				return nil, fmt.Errorf("%s hours: window %d: %s: want a whole hour or \"HH:MM\"", where, i, bytes.TrimSpace(v))
			}
			if n == float64(int(n)) && n >= 0 && n <= 24 {
				ends[j] = fmt.Sprintf("%02d:00", int(n))
			} else {
				ends[j] = strconv.FormatFloat(n, 'f', -1, 64)
			}
		}
		w.Hours = append(w.Hours, ends)
	}
	return w, nil
}

// toWhenOK is Validate's part for a rule's "to" and "when".
func toWhenOK(name string, r Rule) []error {
	var errs []error
	if t := r.To; t != nil {
		if len(r.What.Skills)+len(r.What.Items) > 0 {
			errs = append(errs, fmt.Errorf("%s: to: only a teleport rule has a destination (its what names skills or items)", name))
		}
		var other []string
		for _, a := range r.What.Actions {
			if !IsTeleportAction(a) {
				other = append(other, a)
			}
		}
		if len(other) > 0 {
			errs = append(errs, fmt.Errorf("%s: to: only a teleport rule has a destination (its what names %s)", name, quoted(other)))
		}
		for _, id := range t.Regions {
			if id < 0 || id > 0xFFFF {
				errs = append(errs, fmt.Errorf("%s: to: region %d: want a 16-bit region id (0..65535, or a dungeon's as a signed short)", name, id))
			}
		}
		for _, z := range t.Zones {
			if !labelOK(z) {
				errs = append(errs, fmt.Errorf("%s: to: zone %q: not a zone label", name, z))
			}
		}
		for _, z := range t.Worlds {
			if !refEntryOK(z) {
				errs = append(errs, fmt.Errorf("%s: to: world %q: not a world's code name", name, z))
			}
		}
	}
	if w := r.When; w != nil {
		if len(w.Hours) > MaxRuleWindows {
			errs = append(errs, fmt.Errorf("%s: when: %d hour windows, want at most %d", name, len(w.Hours), MaxRuleWindows))
		}
		for i, win := range w.Hours {
			a, okA := clockMinute(win[0])
			b, okB := clockMinute(win[1])
			switch {
			case !okA || !okB:
				errs = append(errs, fmt.Errorf("%s: when: window %d [%q, %q]: want whole hours 0-24 or \"HH:MM\" from 00:00 to 24:00", name, i, win[0], win[1]))
			case a == b:
				errs = append(errs, fmt.Errorf("%s: when: window %d [%q, %q]: starts where it ends (use [\"00:00\", \"24:00\"] for the whole day)", name, i, win[0], win[1]))
			case a == 24*60:
				errs = append(errs, fmt.Errorf("%s: when: window %d: starts at 24:00 (use 00:00)", name, i))
			}
		}
		var bad []string
		for _, d := range w.Days {
			if _, ok := dayIndex(d); !ok {
				bad = append(bad, d)
			}
		}
		if len(bad) > 0 {
			errs = append(errs, fmt.Errorf("%s: when: unknown day %s (want %s)", name, quoted(bad), strings.Join(RuleDayNames(), ", ")))
		}
	}
	return errs
}

// Window is a compiled "when" (CompileWhen): its windows in minutes of the
// day and its days.
type Window struct {
	spans [][2]int
	days  [7]bool
	any   bool // no days named: every day
}

// CompileWhen compiles a valid "when"; nil (no scope) compiles to a window
// that always holds.
func CompileWhen(w *RuleWhen) Window {
	c := Window{any: w == nil || len(w.Days) == 0}
	if w == nil {
		return c
	}
	for _, d := range w.Days {
		if i, ok := dayIndex(d); ok {
			c.days[i] = true
		}
	}
	for _, win := range w.Hours {
		a, okA := clockMinute(win[0])
		b, okB := clockMinute(win[1])
		if okA && okB && a != b {
			c.spans = append(c.spans, [2]int{a, b})
		}
	}
	return c
}

func (c Window) day(d time.Weekday) bool { return c.any || c.days[d] }

// Holds reports whether the window holds at t, on t's own clock (the
// server's local time: time.Now()).
func (c Window) Holds(t time.Time) bool {
	if len(c.spans) == 0 {
		return c.day(t.Weekday())
	}
	minute := t.Hour()*60 + t.Minute()
	today := t.Weekday()
	yesterday := (today + 6) % 7
	for _, s := range c.spans {
		if s[0] < s[1] {
			if minute >= s[0] && minute < s[1] && c.day(today) {
				return true
			}
			continue
		}
		// Past midnight: the evening is the start day's, the early hours
		// the day before's.
		if minute >= s[0] && c.day(today) || minute < s[1] && c.day(yesterday) {
			return true
		}
	}
	return false
}
