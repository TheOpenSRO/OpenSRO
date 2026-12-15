package control

// Round 923 (OURS): GET /v1/capabilities, the optional route groups this
// build offers and whether each is on, and the switch that turns a group
// off (the setting control_disabled_routes, internal/settings control923.go).
// A tool reads the capabilities once and hides what is off instead of
// probing for 404s. docs/CONTROL_API.md, "Capabilities".
//
// routeGroups is the one table of optional groups: a round that adds an
// optional route adds its row here, and the route is then listed, switched
// off by the setting (403) and counted like every other, with no code of
// its own. The core routes (status, settings, players, notices, kick, mute,
// bans, events) are not optional and are not listed.

import (
	"net/http"
	"slices"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// routeGroup is one optional group: its name, the mux patterns it serves
// (exactly as registered) and, when its answers need deps, whether they are
// wired.
type routeGroup struct {
	name     string
	patterns []string
	ready    func(*Server) bool
}

var routeGroups = []routeGroup{
	// Round 921: the grants and the player message.
	// Each is ready when the game hook its handler needs is wired (without
	// it the route answers 503 unavailable).
	{name: "message", patterns: []string{"/v1/message"},
		ready: func(s *Server) bool { return s.deps.Message != nil }},
	{name: "silk", patterns: []string{"/v1/silk"},
		ready: func(s *Server) bool { return s.deps.GM != nil }},
	{name: "items", patterns: []string{"/v1/items"},
		ready: func(s *Server) bool { return s.deps.GiveItem != nil }},
	// Round 923: the reads.
	{name: "characters.read", patterns: []string{"/v1/characters", "/v1/characters/{name}"},
		ready: func(s *Server) bool { return s.reads().Characters != nil }},
	{name: "items.read", patterns: []string{"/v1/characters/{name}/items"},
		ready: func(s *Server) bool { r := s.reads(); return r.Characters != nil && r.Bag != nil }},
	{name: "storage.read", patterns: []string{"/v1/accounts/{name}/storage", "/v1/guilds/{guild}/storage"},
		ready: func(s *Server) bool { r := s.reads(); return r.Accounts != nil && r.Warehouse != nil }},
	{name: "guilds.read", patterns: []string{"/v1/guilds", "/v1/guilds/{guild}"},
		ready: func(s *Server) bool { return s.reads().Guilds != nil }},
	{name: "unions.read", patterns: []string{"/v1/unions", "/v1/unions/{id}"},
		ready: func(s *Server) bool { return s.reads().Guilds != nil }},
}

// groupByPattern is each pattern's group.
var groupByPattern = func() map[string]*routeGroup {
	m := map[string]*routeGroup{}
	for i := range routeGroups {
		for _, p := range routeGroups[i].patterns {
			m[p] = &routeGroups[i]
		}
	}
	return m
}()

func init() {
	names := make([]string, len(routeGroups))
	for i, g := range routeGroups {
		names[i] = g.name
	}
	settings.SetRouteGroups(names)
}

// groupDisabled reports a group the setting turns off.
func groupDisabled(name string) bool { return settings.Get().ControlDisabledRoutes.Has(name) }

// offered reports whether this build serves every pattern of g.
func (s *Server) offered(g *routeGroup) bool {
	for _, p := range g.patterns {
		probe := strings.NewReplacer("{name}", "x", "{guild}", "1", "{id}", "1").Replace(p)
		req, err := http.NewRequest(http.MethodGet, probe, nil)
		if err != nil {
			return false
		}
		if _, pat := s.mux.Handler(req); pat != p {
			return false
		}
	}
	return true
}

// groupOn is whether a group's routes answer: offered, not turned off, and
// its deps wired.
func (s *Server) groupOn(g *routeGroup) bool {
	return s.offered(g) && !groupDisabled(g.name) && (g.ready == nil || g.ready(s))
}

// disabledRoute is the answer for a route of a group the setting turns off.
func disabledRoute(group string) error {
	return &apiError{http.StatusForbidden, "disabled",
		"the " + group + " routes are turned off on this server (control_disabled_routes)"}
}

// capabilities is GET /v1/capabilities.
func (s *Server) capabilities(c *call) error {
	routes := make(map[string]bool, len(routeGroups))
	for i := range routeGroups {
		routes[routeGroups[i].name] = s.groupOn(&routeGroups[i])
	}
	disabled := settings.Get().ControlDisabledRoutes.Entries()
	if disabled == nil {
		disabled = []string{}
	}
	slices.Sort(disabled)
	writeJSON(c.w, http.StatusOK, map[string]any{"api": "v1", "version": s.deps.Version, "routes": routes, "disabled": disabled})
	return nil
}
