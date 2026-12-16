package control

// Round 936 (OURS): GET /v1/regions and GET /v1/regions/{id}, what the
// server knows about a region: its place in the world, its row in the town
// table (-regions-csv: the continent and area names, whether it is a town,
// whether player fights may happen there), the zone label a character
// arriving there is kept under, how many characters stand in it, and which
// scoped rules hold there now. Read-only: it changes nothing and takes no
// lock on the game loop. docs/CONTROL_API.md, "Regions".

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Regions is the regions' game side (session.ControlRegions); nil turns the
// routes off (503, capabilities false).
type Regions struct {
	// Get is one region by its 16-bit id.
	Get func(id int) Region
	// List is every region the server knows something of: each row of the
	// town table, each region a character stands in, each a rule names;
	// sorted by id.
	List func() []Region
}

// Region is one region's answer.
type Region struct {
	// ID is the 16-bit region id (a dungeon's with bit 15 set).
	ID      int  `json:"id"`
	Dungeon bool `json:"dungeon"`
	// X and Y are a field region's grid place (the id's high and low byte);
	// absent for a dungeon.
	X *int `json:"x,omitempty"`
	Y *int `json:"y,omitempty"`
	// Zone is the label a character teleported into the region is kept
	// under (GET /v1/players' "zone").
	Zone string `json:"zone"`
	// Known is whether the town table has a row for it; Continent and Area
	// are that row's names.
	Known     bool   `json:"known"`
	Continent string `json:"continent,omitempty"`
	Area      string `json:"area,omitempty"`
	// Town is whether it is a town (the row's IsBattleField 0); null
	// without a town table. A region the table lacks is not a town.
	Town *bool `json:"town"`
	// PvP says whether player fights apply there.
	PvP RegionPvP `json:"pvp"`
	// Players is how many characters stand in it now (the open world and
	// its dungeons; an instance's layers are not counted).
	Players int `json:"players"`
	// Rules are the scoped rules that hold there (see RegionRule).
	Rules []RegionRule `json:"rules"`
}

// RegionPvP is what decides player fights in a region.
type RegionPvP struct {
	// Battlefield is the row's IsBattleField: player fights of every kind
	// (a cape's, a job's, a guild war's, a murder) are refused where either
	// side's region is not one (0x3018). null without a town table.
	Battlefield *bool `json:"battlefield"`
	// PlayerKilling is the server's -player-killing: murder allowed.
	PlayerKilling bool `json:"player_killing"`
}

// RegionRule is a scoped rule that holds in the region: "where" for one
// whose where-scope holds for a character standing there, "to" for a
// teleport rule whose destination scope holds for a teleport arriving
// there. Now is whether its "when" holds at this moment; Needs lists what
// the answer cannot tell without a character ("job_mode").
type RegionRule struct {
	ID    string   `json:"id"`
	As    string   `json:"as"`
	Now   bool     `json:"now"`
	Needs []string `json:"needs,omitempty"`
}

func (s *Server) routes936(add func(string, endpoint)) {
	add("/v1/regions", endpoint{http.MethodGet: {"regions", s.regions}})
	add("/v1/regions/{id}", endpoint{http.MethodGet: {"region", s.region}})
}

// localTime is the server's clock as a rule's "when" reads it.
func (s *Server) localTime() string { return s.deps.Now().Format(time.RFC3339) }

// regionID reads a path's region id: 0..65535, or a dungeon's as a signed
// short (-32768..-1).
func regionID(v string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < -0x8000 || n > 0xFFFF {
		return 0, errBad("id: a 16-bit region id (0..65535, or a dungeon's as a signed short)")
	}
	return n & 0xFFFF, nil
}

// region is GET /v1/regions/{id}.
func (s *Server) region(c *call) error {
	if s.deps.Regions == nil || s.deps.Regions.Get == nil {
		return errUnavailable("the region reads")
	}
	if err := noParams(c); err != nil {
		return err
	}
	id, err := regionID(c.r.PathValue("id"))
	if err != nil {
		return err
	}
	r := s.deps.Regions.Get(id)
	if r.Rules == nil {
		r.Rules = []RegionRule{}
	}
	s.readAudit(c, strconv.Itoa(id))
	writeJSON(c.w, http.StatusOK, map[string]any{"region": r, "local_time": s.localTime()})
	return nil
}

// regionFilter is the list's query: q (a continent or area name holds it,
// any case), town and occupied (true or false), limit and offset.
type regionFilter struct {
	page
	town, occupied *bool
}

func regionParams(c *call) (regionFilter, error) {
	q := c.r.URL.Query()
	var f regionFilter
	for k, v := range q {
		switch k {
		case "q", "limit", "offset", "town", "occupied":
			if len(v) > 1 {
				return f, errBad("%s: give it once", k)
			}
		default:
			return f, errBad("unknown parameter %q: the list takes q, town, occupied, limit and offset", k)
		}
	}
	f.Q, f.Limit = strings.TrimSpace(q.Get("q")), DefaultReadLimit
	if len(f.Q) > MaxQueryBytes || !utf8.ValidString(f.Q) {
		return f, errBad("q: at most %d bytes of text", MaxQueryBytes)
	}
	for name, dst := range map[string]**bool{"town": &f.town, "occupied": &f.occupied} {
		if v := q.Get(name); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return f, errBad("%s: true or false", name)
			}
			*dst = &b
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxReadLimit {
			return f, errBad("limit: 1..%d", MaxReadLimit)
		}
		f.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > MaxReadOffset {
			return f, errBad("offset: 0..%d", MaxReadOffset)
		}
		f.Offset = n
	}
	return f, nil
}

func (f regionFilter) keeps(r Region) bool {
	if f.Q != "" {
		q := strings.ToLower(f.Q)
		if !strings.Contains(strings.ToLower(r.Area), q) && !strings.Contains(strings.ToLower(r.Continent), q) {
			return false
		}
	}
	if f.town != nil && (r.Town == nil || *r.Town != *f.town) {
		return false
	}
	if f.occupied != nil && (r.Players > 0) != *f.occupied {
		return false
	}
	return true
}

// regions is GET /v1/regions.
func (s *Server) regions(c *call) error {
	if s.deps.Regions == nil || s.deps.Regions.List == nil {
		return errUnavailable("the region reads")
	}
	f, err := regionParams(c)
	if err != nil {
		return err
	}
	var kept []Region
	for _, r := range s.deps.Regions.List() {
		if f.keeps(r) {
			if r.Rules == nil {
				r.Rules = []RegionRule{}
			}
			kept = append(kept, r)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].ID < kept[j].ID })
	total := len(kept)
	from := min(f.Offset, total)
	to := min(from+f.Limit, total)
	out := kept[from:to]
	if out == nil {
		out = []Region{}
	}
	s.readAudit(c, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"count": total, "limit": f.Limit, "offset": f.Offset,
		"regions": out, "local_time": s.localTime()})
	return nil
}
