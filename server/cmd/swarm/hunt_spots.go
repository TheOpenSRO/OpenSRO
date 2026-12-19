package main

// Training spots for the hunting swarm (`swarm up -hunt`), chosen from the
// server's own spawn data: the same npcpos rows, monster table and nest
// tables the server starts with (-npcpos-csv, -monsters-csv, -nest-db-dir),
// joined the way the server joins them (nest.Join). A spot is one nest: the
// point monsters of one species hatch around.
//
// What is OURS here: which nests count as a place to train (ordinary rank,
// field regions, an active nest that hatches at least one monster), the
// level band a bot is matched to a monster by, the cap of bots per spot and
// the walkable-ground test. None of it is the game's rule.

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/spawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The band of monster levels a bot of level L trains on: L-bandBelow to
// L+bandAbove (OURS). widenSteps is how far the band may grow, one level at
// each end a step, when no spot in it has room.
const (
	bandBelow  = 3
	bandAbove  = 2
	widenSteps = 12
	// fieldMonster is characterdata's TypeID4 of the field monsters (species.
	// Row.TypeID4: 2 and 3 are the job trade's thieves and hunters, 4
	// structures and quest rows).
	fieldMonster = 1
	// spotProbe is how far the walkable test walks from a spot, each of four
	// ways; a spot is kept when at least spotOpenWays of them are not walled.
	spotProbe    = 20.0
	spotOpenWays = 3
)

// trainSpot is one nest a bot can train at.
type trainSpot struct {
	Region  int     // the region id (x in the high byte, y in the low)
	X, Y, Z float64 // region-local
	Species int64
	Code    string
	Name    string
	Level   int
	// Radius is how far from the spot its monsters hatch and roam: the nest's
	// roam radius and its hatch radius, whichever is larger.
	Radius float64
	// Cap is the nest's alive cap: how many monsters it keeps.
	Cap  int
	bots int // assigned so far
}

// RegionXY is the spot's region as x, y.
func (s *trainSpot) RegionXY() (int, int) { return worldmap.RegionXY(s.Region) }

// World is the spot in the one world frame the server keeps under -full-map
// (worldmap.WorldOrigin).
func (s *trainSpot) World() (x, z float64) {
	rx, ry := s.RegionXY()
	return worldmap.ToWorld(rx, ry, s.X, s.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
}

// Minimap is the spot as the game's minimap shows it (the client's
// hud_minimap.gd: X = (ry - 135) x 192 + lx / 10, Y = (rx - 92) x 192 + lz / 10).
func (s *trainSpot) Minimap() (x, y int) {
	rx, ry := s.RegionXY()
	return (ry-135)*192 + int(math.Round(s.X/10)), (rx-92)*192 + int(math.Round(s.Z/10))
}

// serverData is what the hunting mode reads of the server's data directory.
type serverData struct {
	Spots   []*trainSpot
	Bodies  map[[2]int][]uint32 // (race, sex) -> creatable body ids
	Default map[int][]int64     // race (3: either) -> default skill ids
	// Dropped counts the nests not kept, by reason.
	Dropped map[string]int
	nav     *navmesh.World
}

// dataPaths are the files of a server's data directory, by the names
// deploy/README.md and the server's flags use.
type dataPaths struct {
	NpcPos, Monsters, NestDir, Navmesh, Chargen, DefaultSkills string
}

func pathsIn(dir string) dataPaths {
	return dataPaths{
		NpcPos:        filepath.Join(dir, "npcpos.csv"),
		Monsters:      filepath.Join(dir, "monsters.csv"),
		NestDir:       filepath.Join(dir, "nestdb"),
		Navmesh:       filepath.Join(dir, "navmesh"),
		Chargen:       filepath.Join(dir, "chargen.csv"),
		DefaultSkills: filepath.Join(dir, "chardefaults", "_RefCharDefault_Skill.csv"),
	}
}

// loadServerData reads the spawn data under dir and builds the training
// spots. The navigation mesh is used when the directory has one and useNav
// is true; without it no spot is tested for walkable ground.
func loadServerData(dir string, useNav bool) (*serverData, error) {
	p := pathsIn(dir)
	table, err := species.LoadCSV(p.Monsters)
	if err != nil {
		return nil, fmt.Errorf("the monster table: %w", err)
	}
	npcs, err := spawn.LoadCSV(p.NpcPos)
	if err != nil {
		return nil, fmt.Errorf("the spawn table: %w", err)
	}
	db, err := nest.LoadDir(p.NestDir)
	if err != nil {
		return nil, fmt.Errorf("the nest tables: %w", err)
	}
	d := &serverData{Dropped: map[string]int{}}
	if useNav {
		if _, err := os.Stat(p.Navmesh); err == nil {
			if d.nav, err = navmesh.Open(p.Navmesh); err != nil {
				return nil, fmt.Errorf("the navigation mesh: %w", err)
			}
		}
	}
	d.Spots = buildSpots(npcs, table, db, d.nav, d.Dropped)
	if d.Bodies, err = readBodies(p.Chargen); err != nil {
		return nil, err
	}
	if d.Default, err = readDefaultSkills(p.DefaultSkills); err != nil {
		return nil, err
	}
	return d, nil
}

// buildSpots joins the spawn rows to the nests as the server does and keeps
// the nests a bot can train at.
func buildSpots(npcs spawn.Table, table *species.Table, db *nest.DB, nav *navmesh.World, dropped map[string]int) []*trainSpot {
	var rows []nest.Spot
	for id, list := range npcs {
		for _, r := range list {
			rows = append(rows, nest.Spot{ObjectID: id, Region: r.RegionID, X: r.LocalX, Y: r.LocalY, Z: r.LocalZ})
		}
	}
	// The table is a map: a fixed order, so that the join and the spots are
	// the same every run.
	sort.Slice(rows, func(i, k int) bool {
		a, b := rows[i], rows[k]
		switch {
		case a.Region != b.Region:
			return a.Region < b.Region
		case a.ObjectID != b.ObjectID:
			return a.ObjectID < b.ObjectID
		case a.X != b.X:
			return a.X < b.X
		}
		return a.Z < b.Z
	})
	joined, _ := nest.Join(rows, db, func(id int64) (nest.SpeciesInfo, bool) {
		row, ok := table.ByID(id)
		if !ok {
			return nest.SpeciesInfo{}, false
		}
		return nest.SpeciesInfo{Rarity: row.Rarity, CodeName: row.CodeName}, true
	})
	var out []*trainSpot
	for _, j := range joined {
		row, ok := table.ByID(j.Spot.ObjectID)
		if !ok {
			dropped["no species row"]++
			continue
		}
		c := spotCheck{Cat: j.Cat, HasNest: j.Nest != nil, Rotation: j.Rotation, Rarity: int(row.Rarity), Type4: int(row.TypeID4),
			Region: j.Spot.Region, Level: int(row.Level)}
		if j.Nest != nil {
			c.NestType, c.MaxCount = int(j.Nest.Type), int(j.Nest.MaxCount)
		}
		if why := c.dropped(); why != "" {
			dropped[why]++
			continue
		}
		s := &trainSpot{Region: j.Spot.Region, X: j.Nest.X, Y: j.Spot.Y, Z: j.Nest.Z, Species: row.ID, Code: row.CodeName,
			Name: row.DisplayName(), Level: row.Level, Cap: j.Nest.MaxCount,
			Radius: math.Max(float64(j.Nest.Radius), float64(j.Nest.GenerateRadius))}
		if j.Nest.HasY {
			s.Y = j.Nest.Y
		}
		if nav != nil {
			y, ok := walkable(nav, s)
			if !ok {
				dropped["not on walkable ground"]++
				continue
			}
			s.Y = y
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, k int) bool {
		a, b := out[i], out[k]
		if a.Level != b.Level {
			return a.Level < b.Level
		}
		if a.Region != b.Region {
			return a.Region < b.Region
		}
		if a.X != b.X {
			return a.X < b.X
		}
		return a.Z < b.Z
	})
	return out
}

// spotCheck is what decides whether a placed monster's nest is a training
// spot.
type spotCheck struct {
	Cat      nest.Category
	HasNest  bool
	Rotation bool
	Rarity   int
	Type4    int
	Region   int
	NestType int
	MaxCount int
	Level    int
}

// dropped is why the nest is no training spot, "" when it is one: only a
// nest of the monster's own that hatches ordinary field monsters outside
// the dungeons.
func (c spotCheck) dropped() string {
	switch {
	case c.Cat != nest.Matched || !c.HasNest:
		return "no nest of its own"
	case c.Rotation || c.Rarity != 0:
		return "not an ordinary monster"
	case c.Type4 != fieldMonster:
		return "not a field monster"
	case worldmap.IsDungeonRegion(c.Region):
		return "in a dungeon"
	case c.NestType != 0 || c.MaxCount <= 0:
		return "a nest that hatches nothing"
	case c.Level <= 0:
		return "no level"
	}
	return ""
}

// walkable reports whether a spot is ground a character can stand on and
// leave: the region has a navigation graph, the point lies over one of its
// cells, and a walk of spotProbe units is not walled in at least
// spotOpenWays of the four ways. It returns the height of the surface there.
func walkable(nav *navmesh.World, s *trainSpot) (float64, bool) {
	g := nav.Graph(s.Region)
	if g == nil || g.CellIndexAt(s.X, s.Z) < 0 {
		return 0, false
	}
	y := g.SurfaceAt(s.X, s.Z, s.Y).Height
	if math.IsNaN(y) {
		return 0, false
	}
	rx, ry := s.RegionXY()
	// The region's own frame: the spot's local point as a world point.
	wx, wz := worldmap.ToWorld(rx, ry, s.X, s.Z, rx, ry)
	open := 0
	for _, d := range [][2]float64{{spotProbe, 0}, {-spotProbe, 0}, {0, spotProbe}, {0, -spotProbe}} {
		if res := nav.Walk(rx, ry, wx, y, wz, wx+d[0], wz+d[1]); !res.Blocked {
			open++
		}
	}
	return y, open >= spotOpenWays
}

// readBodies reads the creatable bodies of a server's -chargen-csv: its
// "model" rows by Country and Sex. A missing file gives an empty map (the
// caller falls back to the bodies the database's characters already wear).
func readBodies(path string) (map[[2]int][]uint32, error) {
	out := map[[2]int][]uint32{}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := readCSV(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, r := range rows {
		if r["Kind"] != "model" {
			continue
		}
		id, err1 := strconv.ParseUint(r["ID"], 10, 32)
		race, err2 := strconv.Atoi(r["Country"])
		sex, err3 := strconv.Atoi(r["Sex"])
		if err1 != nil || err2 != nil || err3 != nil || (race != character.RaceChina && race != character.RaceEurope) {
			continue
		}
		k := [2]int{race, sex}
		out[k] = append(out[k], uint32(id))
	}
	return out, nil
}

// readDefaultSkills reads _RefCharDefault_Skill (Race, SkillID): the skills a
// new character of a race is given (race 3: either). A missing file gives an
// empty map.
func readDefaultSkills(path string) (map[int][]int64, error) {
	out := map[int][]int64{}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := readCSV(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, r := range rows {
		race, err1 := strconv.Atoi(r["Race"])
		id, err2 := strconv.ParseInt(r["SkillID"], 10, 64)
		if err1 == nil && err2 == nil {
			out[race] = append(out[race], id)
		}
	}
	return out, nil
}

// readCSV reads a CSV with a header row into one map a row.
func readCSV(r io.Reader) ([]map[string]string, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	for i := range header {
		header[i] = strings.TrimSpace(strings.TrimPrefix(header[i], "\ufeff"))
	}
	var out []map[string]string
	for {
		rec, err := cr.Read()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		m := make(map[string]string, len(header))
		for i, h := range header {
			if i < len(rec) {
				m[h] = strings.TrimSpace(rec[i])
			}
		}
		out = append(out, m)
	}
}

// levelRange is the levels the spots support: from the lowest monster level
// to the highest plus bandBelow, bounded by maxLevel.
func levelRange(spots []*trainSpot, maxLevel int) (lo, hi int) {
	if len(spots) == 0 {
		return 1, 1
	}
	lo, hi = spots[0].Level, spots[0].Level
	for _, s := range spots {
		lo, hi = min(lo, s.Level), max(hi, s.Level)
	}
	return max(1, lo), min(maxLevel, hi+bandBelow)
}

// parseLevels reads "LO-HI" or one level.
func parseLevels(s string) (lo, hi int, err error) {
	a, b, two := strings.Cut(s, "-")
	if lo, err = strconv.Atoi(strings.TrimSpace(a)); err != nil {
		return 0, 0, fmt.Errorf("-levels %q: want LO-HI", s)
	}
	hi = lo
	if two {
		if hi, err = strconv.Atoi(strings.TrimSpace(b)); err != nil {
			return 0, 0, fmt.Errorf("-levels %q: want LO-HI", s)
		}
	}
	if lo < 1 || hi < lo {
		return 0, 0, fmt.Errorf("-levels %q: want 1 <= LO <= HI", s)
	}
	return lo, hi, nil
}

// spreadLevels gives n bots levels spread evenly over lo..hi, in an order
// fixed by the seed.
func spreadLevels(seed int64, n, lo, hi int) []int {
	out := make([]int, n)
	span := hi - lo + 1
	for i := range out {
		out[i] = lo + (i*span)/max(n, 1)
		if n < span {
			// Fewer bots than levels: spread them over the whole range.
			out[i] = lo + (i*span+span/2)/n
		}
		out[i] = min(out[i], hi)
	}
	r := rand.New(rand.NewSource(seed*9176 + 3))
	r.Shuffle(n, func(i, k int) { out[i], out[k] = out[k], out[i] })
	return out
}

// spotPicker hands spots out: each bot one whose monster is within the band
// of its level, no spot to more than perSpot bots while another has room.
type spotPicker struct {
	byLevel map[int][]*trainSpot
	perSpot int
	r       *rand.Rand
	// Widened and Over count the bots whose band had to grow and those put on
	// a spot already at its cap.
	Widened, Over int
}

func newSpotPicker(seed int64, spots []*trainSpot, perSpot int) *spotPicker {
	p := &spotPicker{byLevel: map[int][]*trainSpot{}, perSpot: max(perSpot, 1), r: rand.New(rand.NewSource(seed*7717 + 11))}
	for _, s := range spots {
		p.byLevel[s.Level] = append(p.byLevel[s.Level], s)
	}
	return p
}

// pick is a spot for a bot of the given level, nil when there is none at all
// within the widest band.
func (p *spotPicker) pick(level int) *trainSpot {
	var fallback []*trainSpot
	for widen := 0; widen <= widenSteps; widen++ {
		var free, any []*trainSpot
		for l := level - bandBelow - widen; l <= level+bandAbove+widen; l++ {
			for _, s := range p.byLevel[l] {
				any = append(any, s)
				if s.bots < p.perSpot {
					free = append(free, s)
				}
			}
		}
		if len(free) > 0 {
			if widen > 0 {
				p.Widened++
			}
			s := free[p.r.Intn(len(free))]
			s.bots++
			return s
		}
		if fallback == nil && len(any) > 0 {
			fallback = any
		}
	}
	if len(fallback) == 0 {
		return nil
	}
	// Every spot near the level is at its cap: the least crowded of the
	// band's own.
	best := fallback[0]
	for _, s := range fallback {
		if s.bots < best.bots {
			best = s
		}
	}
	best.bots++
	p.Over++
	return best
}

// distribution describes where the bots were put: bots per level band of
// ten and per region, for the log and the user.
func distribution(plans []*huntPlan) string {
	bands := map[int]int{}
	type area struct {
		region int
		name   string
		level  int
	}
	regions := map[area]int{}
	for _, p := range plans {
		bands[(p.Level-1)/10]++
		regions[area{p.Spot.Region, p.Spot.Name, p.Spot.Level}]++
	}
	var b strings.Builder
	b.WriteString("bots per level band:")
	var keys []int
	for k := range bands {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, " %d-%d: %d;", k*10+1, k*10+10, bands[k])
	}
	var areas []area
	for a := range regions {
		areas = append(areas, a)
	}
	sort.Slice(areas, func(i, k int) bool {
		if areas[i].level != areas[k].level {
			return areas[i].level < areas[k].level
		}
		if areas[i].region != areas[k].region {
			return areas[i].region < areas[k].region
		}
		return areas[i].name < areas[k].name
	})
	fmt.Fprintf(&b, "\nbots per region and monster (%d groups):", len(areas))
	for _, a := range areas {
		rx, ry := worldmap.RegionXY(a.region)
		fmt.Fprintf(&b, "\n  region %d/%d  %s (level %d): %d", rx, ry, a.name, a.level, regions[a])
	}
	return b.String()
}
