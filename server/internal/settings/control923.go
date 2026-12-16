package settings

// Round 923 (OURS): control_disabled_routes, the control API's optional
// route groups the operator has turned off (internal/control
// capabilities.go, docs/CONTROL_API.md "Capabilities"). An entry is a
// group's name as GET /v1/capabilities lists it ("characters.read",
// "silk"); a route of a group named here answers 403 and the capabilities
// say false. Empty, the default, turns nothing off.
//
// The group names are the control API's: it registers them (SetRouteGroups)
// when its package loads, and Validate then refuses a name it does not
// have, so a typo cannot leave a group on unnoticed. Without a registration
// (a test of this package alone) only the entries' form is checked.

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// RouteList is a route group list of entries: lower case, trimmed.
func RouteList(entries ...string) List { return listOf(entries, canonRoute) }

// ParseRouteList reads a flag's or a variable's comma-separated text.
func ParseRouteList(text string) List { return RouteList(text) }

func canonRoute(e string) string { return strings.ToLower(e) }

// routeGroups are the group names the control API offers (SetRouteGroups).
var routeGroups atomic.Pointer[map[string]bool]

// SetRouteGroups registers the control API's route group names.
func SetRouteGroups(names []string) {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	routeGroups.Store(&m)
}

// routeEntryOK is a group name's form: letters, digits, '.', '_' and '-'.
func routeEntryOK(e string) bool {
	if e == "" || len(e) > MaxEntryBytes {
		return false
	}
	for _, r := range e {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// routeListOK checks control_disabled_routes: each entry's form and, once
// the control API has registered its groups, that each names one.
func routeListOK(l List) error { return routeListOKAs("control disabled routes", l) }

// routeListOKAs is routeListOK naming the setting (round 924:
// control_enabled_routes has the same form).
func routeListOKAs(what string, l List) error {
	var bad, unknown []string
	known := routeGroups.Load()
	for _, e := range l.Entries() {
		switch {
		case !routeEntryOK(e):
			bad = append(bad, e)
		case known != nil && !(*known)[e]:
			unknown = append(unknown, e)
		}
	}
	switch {
	case len(bad) > 0:
		return fmt.Errorf("%s: not a route group name: %s", what, quoted(bad))
	case len(unknown) > 0:
		return fmt.Errorf("%s: no such route group: %s (GET /v1/capabilities lists them)", what, quoted(unknown))
	}
	return nil
}
