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
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// routeGroup is one optional group: its name, the mux patterns it serves
// (exactly as registered) and, when its answers need deps, whether they are
// wired. Round 924: a pattern may name its method ("PATCH /v1/guilds/{guild}"):
// a path one group reads and another writes is the writing group's for that
// method alone. offByDefault is a group that is off until the operator names
// it in control_enabled_routes (the destructive writes).
type routeGroup struct {
	name         string
	patterns     []string
	ready        func(*Server) bool
	offByDefault bool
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
	// Round 924: the writes (writes924.go). On by default: the changes that
	// give or set. Off by default (control_enabled_routes turns them on):
	// the destructive ones -- taking items and gold, kicking a member,
	// changing a master, disbanding a guild, and the union's.
	{name: "characters.write", patterns: []string{"PATCH /v1/characters/{name}"},
		ready: func(s *Server) bool { return s.writes().Character != nil && s.reads().Characters != nil }},
	{name: "storage.write", patterns: []string{"POST /v1/accounts/{name}/storage/items", "POST /v1/guilds/{guild}/storage/items"},
		ready: func(s *Server) bool { return s.writes().StorageGive != nil }},
	{name: "guilds.write", patterns: []string{"PATCH /v1/guilds/{guild}"},
		ready: func(s *Server) bool { return s.writes().Guild != nil && s.reads().Guilds != nil }},
	{name: "items.take", offByDefault: true, patterns: []string{"DELETE /v1/characters/{name}/items/{bag}/{slot}",
		"DELETE /v1/accounts/{name}/storage/items/{slot}", "DELETE /v1/guilds/{guild}/storage/items/{slot}"},
		ready: func(s *Server) bool { return s.writes().TakeItem != nil && s.reads().Characters != nil }},
	{name: "guilds.manage", offByDefault: true, patterns: []string{"DELETE /v1/guilds/{guild}/members/{character}",
		"POST /v1/guilds/{guild}/master", "DELETE /v1/guilds/{guild}"},
		ready: func(s *Server) bool { return s.writes().GuildManage != nil && s.reads().Guilds != nil }},
	{name: "unions.manage", offByDefault: true, patterns: []string{"DELETE /v1/unions/{id}/guilds/{guild}",
		"POST /v1/unions/{id}/leader", "DELETE /v1/unions/{id}"},
		ready: func(s *Server) bool { return s.writes().UnionManage != nil && s.reads().Guilds != nil }},
	// Round 936: the region reads (regions936.go).
	{name: "regions.read", patterns: []string{"/v1/regions", "/v1/regions/{id}"},
		ready: func(s *Server) bool { return s.deps.Regions != nil }},
	// Round 949: the UI hook (ui949.go). Both on by default: with no tool
	// writing, nothing is shown.
	{name: "ui.read", patterns: []string{"GET /v1/ui/menu", "GET /v1/players/{character}/ui"},
		ready: func(s *Server) bool { return s.deps.UI != nil && s.deps.UI.Menu != nil }},
	{name: "ui.write", patterns: []string{"PUT /v1/ui/menu", "PUT /v1/players/{character}/ui/windows/{id}",
		"DELETE /v1/players/{character}/ui/windows/{id}", "PUT /v1/players/{character}/ui/hud/{id}",
		"DELETE /v1/players/{character}/ui/hud/{id}"},
		ready: func(s *Server) bool { return s.deps.UI != nil && s.deps.UI.Menu != nil }},
	// Round 1181: auto-equip (autoequip1181.go). On by default: it gives
	// gear that sells for 1 gold, and takes nothing.
	{name: "characters.dress", patterns: []string{"POST /v1/characters/{name}/autoequip"},
		ready: func(s *Server) bool { return s.writes().AutoEquip != nil }},
}

// groupByPattern is each pattern's group: "METHOD /path" for a pattern that
// names its method, else the path alone (every method).
var groupByPattern = func() map[string]*routeGroup {
	m := map[string]*routeGroup{}
	for i := range routeGroups {
		for _, p := range routeGroups[i].patterns {
			m[p] = &routeGroups[i]
		}
	}
	return m
}()

// groupFor is the group of a request on mux pattern: its method's when one
// names it, else the path's.
func groupFor(method, pattern string) *routeGroup {
	if g := groupByPattern[method+" "+pattern]; g != nil {
		return g
	}
	return groupByPattern[pattern]
}

// groupNamed is the group called name, nil when there is none.
func groupNamed(name string) *routeGroup {
	for i := range routeGroups {
		if routeGroups[i].name == name {
			return &routeGroups[i]
		}
	}
	return nil
}

// splitPattern is a group pattern's method (GET when it names none) and
// path.
func splitPattern(p string) (method, path string) {
	if m, rest, ok := strings.Cut(p, " "); ok {
		return m, rest
	}
	return http.MethodGet, p
}

func init() {
	names := make([]string, len(routeGroups))
	for i, g := range routeGroups {
		names[i] = g.name
	}
	settings.SetRouteGroups(names)
}

// groupDisabled reports a group that is off by the settings: named in
// control_disabled_routes, or off by default (round 924) and not named in
// control_enabled_routes. control_disabled_routes wins over
// control_enabled_routes.
func groupDisabled(name string) bool {
	set := settings.Get()
	if set.ControlDisabledRoutes.Has(name) {
		return true
	}
	if g := groupNamed(name); g != nil && g.offByDefault {
		return !set.ControlEnabledRoutes.Has(name)
	}
	return false
}

// offered reports whether this build serves every pattern of g.
func (s *Server) offered(g *routeGroup) bool {
	for _, p := range g.patterns {
		method, path := splitPattern(p)
		probe := strings.NewReplacer("{name}", "x", "{guild}", "1", "{id}", "1", "{bag}", "inventory", "{slot}", "1",
			"{character}", "x").Replace(path)
		req, err := http.NewRequest(method, probe, nil)
		if err != nil {
			return false
		}
		if _, pat := s.mux.Handler(req); pat != path {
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

// groupState is a group's state as the capabilities name it: "on", "disabled"
// (control_disabled_routes), "off_by_default" (not in control_enabled_routes),
// or "unavailable" (this server has not wired what it needs).
func (s *Server) groupState(g *routeGroup) string {
	set := settings.Get()
	switch {
	case set.ControlDisabledRoutes.Has(g.name):
		return "disabled"
	case g.offByDefault && !set.ControlEnabledRoutes.Has(g.name):
		return "off_by_default"
	case !s.offered(g) || (g.ready != nil && !g.ready(s)):
		return "unavailable"
	}
	return "on"
}

// disabledRoute is the answer for a route of a group the settings turn off.
func disabledRoute(group string) error {
	if g := groupNamed(group); g != nil && g.offByDefault && !settings.Get().ControlDisabledRoutes.Has(group) {
		return &apiError{http.StatusForbidden, "disabled",
			"the " + group + " routes are off by default; an operator turns them on with control_enabled_routes"}
	}
	return &apiError{http.StatusForbidden, "disabled",
		"the " + group + " routes are turned off on this server (control_disabled_routes)"}
}

// GroupJSON is one group in GET /v1/capabilities' "groups" (round 924).
type GroupJSON struct {
	On bool `json:"on"`
	// Default is "on" or "off": whether the group answers on a server whose
	// operator named it nowhere.
	Default string `json:"default"`
	// State is on, disabled, off_by_default or unavailable (groupState).
	State string `json:"state"`
}

// capabilities is GET /v1/capabilities.
func (s *Server) capabilities(c *call) error {
	routes := make(map[string]bool, len(routeGroups))
	groups := make(map[string]GroupJSON, len(routeGroups))
	for i := range routeGroups {
		g := &routeGroups[i]
		routes[g.name] = s.groupOn(g)
		def := "on"
		if g.offByDefault {
			def = "off"
		}
		groups[g.name] = GroupJSON{On: routes[g.name], Default: def, State: s.groupState(g)}
	}
	set := settings.Get()
	disabled := set.ControlDisabledRoutes.Entries()
	if disabled == nil {
		disabled = []string{}
	}
	slices.Sort(disabled)
	enabled := set.ControlEnabledRoutes.Entries()
	if enabled == nil {
		enabled = []string{}
	}
	slices.Sort(enabled)
	writeJSON(c.w, http.StatusOK, map[string]any{"api": "v1", "version": s.deps.Version, "routes": routes, "groups": groups,
		"disabled": disabled, "enabled": enabled, "rules": rulesCapability(set, s.deps.Now()),
		"login": LoginCapability{ServerName: set.ServerName, Captcha: false}, "ui": s.uiCapability()})
	return nil
}

// RulesCapability is GET /v1/capabilities' "rules" (round 934): what a
// scoped rule (the setting "rules") can name on this build, and how many
// are set.
//
// Round 936 adds "to" and "when" (the keys a teleport rule's destination and
// every rule's time scope take), "days" (the day names) and "server_time":
// the server's local time and its zone, the clock "when" is read on.
type RulesCapability struct {
	Count   int        `json:"count"`
	Max     int        `json:"max"`
	What    []string   `json:"what"`
	Actions []string   `json:"actions"`
	Where   []string   `json:"where"`
	To      []string   `json:"to"`
	When    []string   `json:"when"`
	Days    []string   `json:"days"`
	Time    RulesClock `json:"server_time"`
}

// RulesClock is the server's local clock (round 936).
type RulesClock struct {
	Now  string `json:"now"`
	Zone string `json:"zone"`
	// UTCOffsetMinutes is the zone's offset now.
	UTCOffsetMinutes int `json:"utc_offset_minutes"`
}

func rulesCapability(set settings.Settings, now time.Time) RulesCapability {
	zone, off := now.Zone()
	return RulesCapability{Count: set.Rules.Len(), Max: settings.MaxRules, What: settings.RuleWhatNames(),
		Actions: settings.RuleActionNames(), Where: settings.RuleWhereNames(), To: settings.RuleToNames(),
		When: settings.RuleWhenNames(), Days: settings.RuleDayNames(),
		Time: RulesClock{Now: now.Format(time.RFC3339), Zone: zone, UTCOffsetMinutes: off / 60}}
}

// LoginCapability is GET /v1/capabilities' "login" (round 936): the live
// server name (the setting server_name), and whether the login asks an
// image code (captcha). OpenSRO has none: the retail gateway skips the
// image step (docs/protocol/opcodes/gateway.md, "IBUV skipped") and
// OpenSRO's own login has no such step, so there is no setting for one.
type LoginCapability struct {
	ServerName string `json:"server_name"`
	Captcha    bool   `json:"captcha"`
}

// serverName is the whisper's default sender: the deps' hook, else the
// live setting server_name.
func (s *Server) serverName() string {
	if s.deps.ServerName != nil {
		return s.deps.ServerName()
	}
	return settings.Get().ServerName
}
