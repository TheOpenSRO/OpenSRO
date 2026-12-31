package main

// The hunting swarm, `swarm up -hunt`: bots that train. Each bot is given a
// level, a training spot whose monsters fit it (hunt_spots.go), a build with
// its stat points, masteries and skills (hunt_build.go), the gear and the
// bag for it (hunt_gear.go), and is saved standing at its spot. Everything
// is written straight into Postgres the way the server stores a character
// that earned it: no GM command is sent and no server setting is changed.
//
// The bots are then played by oBot, clientless: the tool writes one profile
// a bot and starts `obot fleet` over them (-fleet-procs processes), follows
// the fleet's statistics, and stops it at SIGINT / SIGTERM. `swarm down`
// stops a running one, deletes every bot row and removes the profiles.
//
// OURS: all of it. The character is created by a direct insert and not
// through the lobby, because a hunting bot is not a new character; what is
// inserted is what the lobby's insert and the level-up, mastery and learn
// handlers would have left (character.SQLStore.CreateCharacter,
// session/skill.go).

import (
	"bufio"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	mrand "math/rand"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// huntConfig is the hunting mode's flags.
type huntConfig struct {
	on         bool
	data       string // the server's data directory
	levels     string // LO-HI, "" for every level the spots support
	perSpot    int
	potions    int
	scrolls    int // resurrection scrolls a bot
	profiles   string
	obot       string
	fleetProcs int
	noFleet    bool
	noNav      bool
	loot       string // gold, all or none
	maxLevel   int
	stepMs     int
}

// huntPlan is everything one bot is given.
type huntPlan struct {
	I          int
	Name       string
	Level      int
	Sex        int
	Body       uint32
	Build      build
	Str, Int   int
	Masteries  map[int64]int
	Skills     []int64 // every row learnt, the race's defaults included
	Attacks    []usedSkill
	Buffs      []usedSkill
	Spot       *trainSpot
	Worn       []wornRow
	Bag        []bagRow
	Health     *huntItem
	Mana       *huntItem
	Resurrect  *huntItem
	SkillSpent int
}

// Gender is the characters.gender value.
func (p *huntPlan) Gender() string { return character.GenderFor(p.Build.Race, p.Sex) }

// huntScale is the height and volume byte every hunting bot has: the
// table's default (characters.scale).
const huntScale = 34

// huntGold is what a bot carries (OURS).
const huntGold = 100000

// resurrectCode is the resurrection scroll a bot is given, when the items
// table has it.
const resurrectCode = "ITEM_MALL_RESURRECTION_100P_SCROLL"

// planHunt makes n bots' plans. It is deterministic in the seed and the
// tables. Bots whose race has no creatable body in data are given the
// other race's builds; a bot with no spot near its level is left out and
// counted in skipped.
func planHunt(seed int64, prefix string, n, lo, hi int, d *serverData, book *skillBook, items *huntItems, hc huntConfig) (plans []*huntPlan, picker *spotPicker, skipped int) {
	picker = newSpotPicker(seed, d.Spots, hc.perSpot)
	levels := spreadLevels(seed, n, lo, hi)
	r := mrand.New(mrand.NewSource(seed*31337 + 17))
	var races []int
	for _, race := range []int{character.RaceChina, character.RaceEurope} {
		if len(d.Bodies[[2]int{race, character.SexMan}])+len(d.Bodies[[2]int{race, character.SexWoman}]) > 0 {
			races = append(races, race)
		}
	}
	for i := 0; i < n; i++ {
		// Every draw is made for every bot, so that one bot left out does not
		// change the others.
		raceDraw, buildDraw, sexDraw, bodyDraw := r.Intn(1<<16), r.Intn(1<<16), r.Intn(1<<16), r.Intn(1<<16)
		if len(races) == 0 {
			skipped++
			continue
		}
		race := races[raceDraw%len(races)]
		choices := buildsOf(race)
		b := choices[buildDraw%len(choices)]
		sex := sexDraw % 2
		bodies := d.Bodies[[2]int{race, sex}]
		if len(bodies) == 0 {
			sex = 1 - sex
			bodies = d.Bodies[[2]int{race, sex}]
		}
		level := levels[i]
		spot := picker.pick(level)
		if spot == nil {
			skipped++
			continue
		}
		p := &huntPlan{I: i, Name: botName(prefix, i), Level: level, Sex: sex, Body: bodies[bodyDraw%len(bodies)], Build: b, Spot: spot}
		p.Str, p.Int = b.stats(level)
		p.Masteries = b.masteryLevels(level)
		learnt, top := book.learnt(b, level)
		p.SkillSpent = book.spent(learnt)
		p.Attacks, p.Buffs = attackSkills(b, top), buffSkills(b, top)
		seen := map[int64]bool{}
		for _, id := range append(append(append([]int64(nil), d.Default[3]...), d.Default[race]...), learnt...) {
			if !seen[id] {
				seen[id] = true
				p.Skills = append(p.Skills, id)
			}
		}
		p.Worn, p.Bag = items.kit(seed, i, b, sex, level, hc.potions)
		grade := potionGrade(level)
		p.Health, p.Mana = items.potions[kindHealth][grade], items.potions[kindMana][grade]
		if items.resurrect != nil && hc.scrolls > 0 {
			p.Resurrect = items.resurrect
			for left, pile := hc.scrolls, max(items.resurrect.MaxStack, 1); left > 0; left -= pile {
				p.Bag = append(p.Bag, bagRow{Slot: len(p.Bag), Item: items.resurrect, Quantity: min(left, pile)})
			}
		}
		plans = append(plans, p)
	}
	return plans, picker, skipped
}

// autoPotion is the characters.auto_potion value: the client's auto-potion
// setting as the server stores it (seven bytes: three little-endian words
// for health, mana and bad status -- bit 15 on, bits 8..14 the percentage,
// bits 4..7 the belt row + 1, bits 0..3 the key + 1 -- and a delay byte,
// bit 7 on and the low bits the delay in tenths of a second). The server
// only keeps it for the client; a bot drinks by its own profile.
func autoPotion(healthPct, manaPct int) []byte {
	word := func(pct, key int) (byte, byte) {
		v := 0x8000 | (pct&0x7f)<<8 | 1<<4 | (key + 1)
		return byte(v), byte(v >> 8)
	}
	h0, h1 := word(healthPct, 0)
	m0, m1 := word(manaPct, 1)
	return []byte{h0, h1, m0, m1, 0, 0, 0x80 | 10}
}

// drinkAt is the share of its health and of its mana, percent, under which
// the bot drinks (OURS). A European waits fifteen seconds between two
// potions where a Chinese waits one (the server's potion reuse by race), so
// it drinks earlier.
func (p *huntPlan) drinkAt() (health, mana int) {
	if p.Build.Race == character.RaceEurope {
		return 75, 40
	}
	return 60, 40
}

// seedHunter writes one bot's character and everything it owns, replacing
// what a previous run left. It touches only a character on an account named
// by the prefix's pattern.
func seedHunter(ctx context.Context, db *sql.DB, prefix string, p *huntPlan) (charID int64, err error) {
	pattern, err := botPattern(prefix)
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var accountID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE username = $1 AND username ~ $2`, p.Name, pattern).Scan(&accountID); err != nil {
		return 0, fmt.Errorf("account %s: %w", p.Name, err)
	}
	rx, ry := p.Spot.RegionXY()
	x, z := p.Spot.World()
	zone := fmt.Sprintf("%d/%d", rx, ry)
	frame := fmt.Sprintf("%d/%d", worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
	hp := character.MaxHPFor(p.Str, p.Level)
	auto := autoPotion(p.drinkAt())
	err = tx.QueryRowContext(ctx, `SELECT id FROM characters WHERE account_id = $1 AND name = $2 AND purged_at IS NULL`, accountID, p.Name).Scan(&charID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = tx.QueryRowContext(ctx, `INSERT INTO characters (account_id, name, gold, hp, gender, level, max_level, str, intel, ref_obj_id, scale,
				latest_zone, latest_frame, pos_x, pos_y, pos_z, auto_potion)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) RETURNING id`,
			accountID, p.Name, huntGold, hp, p.Gender(), p.Level, p.Str, p.Int, int64(p.Body), huntScale,
			zone, frame, x, p.Spot.Y, z, auto).Scan(&charID)
		if err != nil {
			return 0, fmt.Errorf("creating %s: %w", p.Name, err)
		}
	case err != nil:
		return 0, err
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE characters SET gold = $2, hp = $3, gender = $4, level = $5, max_level = $5, exp = 0, stat_points = 0,
				str = $6, intel = $7, ref_obj_id = $8, scale = $9, latest_zone = $10, latest_frame = $11, pos_x = $12, pos_y = $13, pos_z = $14,
				auto_potion = $15, deleted_at = NULL, start_zone = '', start_x = 0, start_y = 0, start_z = 0
			WHERE id = $1`, charID, huntGold, hp, p.Gender(), p.Level, p.Str, p.Int, int64(p.Body), huntScale,
			zone, frame, x, p.Spot.Y, z, auto); err != nil {
			return 0, fmt.Errorf("resetting %s: %w", p.Name, err)
		}
		for _, t := range huntTables {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+quoteIdent(t)+` WHERE character_id = $1`, charID); err != nil {
				return 0, fmt.Errorf("clearing %s of %s: %w", t, p.Name, err)
			}
		}
	}
	// The race's masteries, each at the build's level or 0 (the server seeds
	// the whole list at 0 the first time it reads it; here it is whole from
	// the start).
	for _, m := range skill.DefaultMasteries(p.Build.Race) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO character_mastery_levels (character_id, mastery_id, level) VALUES ($1, $2, $3)`,
			charID, m, p.Masteries[m]); err != nil {
			return 0, fmt.Errorf("mastery %d of %s: %w", m, p.Name, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO character_skills (character_id, skill_id) SELECT $1, unnest($2::bigint[])`,
		charID, int64Array(p.Skills)); err != nil {
		return 0, fmt.Errorf("skills of %s: %w", p.Name, err)
	}
	// No spare skill points: what the build cost is spent, nothing is left.
	if _, err := tx.ExecContext(ctx, `INSERT INTO character_skill_points (character_id, points) VALUES ($1, 0)`, charID); err != nil {
		return 0, fmt.Errorf("skill points of %s: %w", p.Name, err)
	}
	for _, w := range p.Worn {
		if _, err := tx.ExecContext(ctx, `INSERT INTO equipment_slots (character_id, slot, item_id, variance, durability, opt_level, mag_params, adv_elixir, quantity)
			VALUES ($1, $2, $3, 0, -1, $4, ''::bytea, 0, $5)`, charID, int(w.Slot), w.Item.ID, w.Opt, max(w.Quantity, 1)); err != nil {
			return 0, fmt.Errorf("wearing %d on %s: %w", w.Item.ID, p.Name, err)
		}
	}
	for _, b := range p.Bag {
		if _, err := tx.ExecContext(ctx, `INSERT INTO `+quoteIdent(inventory.DefaultTable)+` (character_id, slot, item_id, quantity, variance, durability, opt_level, mag_params, adv_elixir, creator, model_item_id)
			VALUES ($1, $2, $3, $4, 0, -1, 0, ''::bytea, 0, '', 0)`, charID, b.Slot, b.Item.ID, b.Quantity); err != nil {
			return 0, fmt.Errorf("bag slot %d of %s: %w", b.Slot, p.Name, err)
		}
	}
	return charID, tx.Commit()
}

// huntTables are the tables seedHunter writes rows keyed by character_id
// into, beside characters itself. Every one is in cleanupRefs (the test
// holds it to that), so `swarm down` removes all of it.
var huntTables = []string{"character_mastery_levels", "character_skills", "character_skill_points", "equipment_slots", inventory.DefaultTable}

// int64Array writes ids as a Postgres array literal.
func int64Array(ids []int64) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%d", id)
	}
	b.WriteByte('}')
	return b.String()
}

// profile is the bot's oBot profile (oBot's docs/PROFILE.md). It names no
// game files: skills, potions and scrolls are given by id. It holds no
// password.
func (p *huntPlan) profile(addr, loot string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: level %d %s, at %s\n", p.Name, p.Level, p.Build.Name, p.where())
	fmt.Fprintf(&b, "[server]\naddr = %q\nuser = %q\ncharacter = %q\n\n", addr, p.Name, p.Name)
	mx, my := p.Spot.Minimap()
	fmt.Fprintf(&b, "[hunt]\nmonsters = \"any\"\narea = { x = %d.0, y = %d.0, radius = %.1f }\n", mx, my, p.huntRadius())
	if len(p.Attacks) > 0 {
		b.WriteString("skills = [")
		for i, s := range p.Attacks {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "{ id = %d, reuse_seconds = %.1f }", s.ID, s.Reuse)
		}
		b.WriteString("]\n")
	}
	if len(p.Buffs) > 0 {
		b.WriteString("\n[buffs]\nskills = [")
		for i, s := range p.Buffs {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "%d", s.ID)
		}
		b.WriteString("]\n")
	}
	switch loot {
	case "gold":
		b.WriteString("\n[loot]\ngold_only = true\n")
	case "all":
		b.WriteString("\n[loot]\n")
	}
	if p.Health != nil || p.Mana != nil {
		health, mana := p.drinkAt()
		fmt.Fprintf(&b, "\n[potions]\nhealth_below = %d\nmana_below = %d\n", health, mana)
		if p.Health != nil {
			fmt.Fprintf(&b, "health_items = [%d]\n", p.Health.ID)
		}
		if p.Mana != nil {
			fmt.Fprintf(&b, "mana_items = [%d]\n", p.Mana.ID)
		}
	}
	// The server lets a character revive where it lies only up to level 10
	// (session's revive rules); above it the bot reads a resurrection scroll
	// when it has one, else it is revived at its return point.
	fmt.Fprintf(&b, "\n[revive]\nat_present_point = %t\n", p.Level <= 10)
	if p.Resurrect != nil {
		fmt.Fprintf(&b, "scroll = true\nscroll_items = [%d]\n", p.Resurrect.ID)
	}
	return b.String()
}

// huntRadius is the hunting circle's radius in the minimap's units: the
// nest's reach and some more, at least 30.
func (p *huntPlan) huntRadius() float64 {
	return math.Max(30, p.Spot.Radius/10+15)
}

// where describes the bot's spot for a person: the region, the monster and
// the minimap's X and Y.
func (p *huntPlan) where() string {
	rx, ry := p.Spot.RegionXY()
	mx, my := p.Spot.Minimap()
	return fmt.Sprintf("region %d/%d, %s (level %d), minimap X %d Y %d", rx, ry, p.Spot.Name, p.Spot.Level, mx, my)
}

// Files of the profiles directory.
const (
	whereFile  = "WHERE.txt"
	markerFile = ".opensro-swarm-hunt"
)

// writeProfiles writes the bots' profiles under dir, split over procs
// subdirectories (one a fleet process), and the list of where each bot is.
// It returns the subdirectories.
func writeProfiles(dir, prefix, addr, loot string, plans []*huntPlan, procs int) ([]string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, markerFile), []byte(prefix+"\n"), 0o600); err != nil {
		return nil, err
	}
	procs = max(1, min(procs, len(plans)))
	var dirs []string
	for k := 0; k < procs; k++ {
		sub := filepath.Join(dir, fmt.Sprintf("fleet%02d", k))
		if err := os.MkdirAll(sub, 0o700); err != nil {
			return nil, err
		}
		dirs = append(dirs, sub)
	}
	var where strings.Builder
	for n, p := range plans {
		path := filepath.Join(dirs[n%procs], p.Name+".toml")
		if err := os.WriteFile(path, []byte(p.profile(addr, loot)), 0o600); err != nil {
			return nil, err
		}
		fmt.Fprintf(&where, "%s  level %3d  %-20s %s\n", p.Name, p.Level, p.Build.Name, p.where())
	}
	return dirs, os.WriteFile(filepath.Join(dir, whereFile), []byte(where.String()), 0o600)
}

// removeProfiles removes what writeProfiles wrote under dir, and dir when
// that empties it. A directory without the tool's marker for this prefix is
// left alone.
func removeProfiles(dir, prefix string) error {
	mark, err := os.ReadFile(filepath.Join(dir, markerFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(mark)) != prefix {
		return fmt.Errorf("%s holds another prefix's profiles: left alone", dir)
	}
	re, err := botMatcher(prefix)
	if err != nil {
		return err
	}
	subs, _ := filepath.Glob(filepath.Join(dir, "fleet[0-9][0-9]"))
	for _, sub := range subs {
		entries, _ := os.ReadDir(sub)
		for _, e := range entries {
			name := e.Name()
			if re.MatchString(strings.TrimSuffix(name, ".toml")) || name == statsFile || name == fleetLog || name == stopFile {
				_ = os.Remove(filepath.Join(sub, name))
			}
		}
		_ = os.Remove(sub)
	}
	_ = os.Remove(filepath.Join(dir, whereFile))
	_ = os.Remove(filepath.Join(dir, markerFile))
	_ = os.Remove(dir)
	return nil
}

// Files a fleet process writes in its directory.
const (
	statsFile = "fleet-stats.jsonl"
	fleetLog  = "fleet.log"
	// stopFile is what the swarm writes to end a fleet (obot fleet
	// --stop-file).
	stopFile = "fleet.stop"
)

// fleetStats is one line of a fleet's statistics file (oBot's
// docs/FLEET.md): counters since the fleet started, and the state now.
type fleetStats struct {
	Time          float64        `json:"t"`
	Bots          int            `json:"bots"`
	InWorld       int            `json:"in_world"`
	Connecting    int            `json:"connecting"`
	Dead          int            `json:"dead"`
	Kills         int64          `json:"kills"`
	Deaths        int64          `json:"deaths"`
	Potions       int64          `json:"potions"`
	Actions       int64          `json:"actions"`
	FramesIn      int64          `json:"frames_in"`
	FramesOut     int64          `json:"frames_out"`
	BytesIn       int64          `json:"bytes_in"`
	BytesOut      int64          `json:"bytes_out"`
	Logins        int64          `json:"logins"`
	LoginFailures int64          `json:"login_failures"`
	Drops         int64          `json:"drops"`
	Reconnects    int64          `json:"reconnects"`
	LoginMsP50    float64        `json:"login_ms_p50"`
	LoginMsMax    float64        `json:"login_ms_max"`
	StepUsAvg     float64        `json:"step_us_avg"`
	StepUsMax     float64        `json:"step_us_max"`
	LateSteps     int64          `json:"late_steps"`
	Errors        map[string]int `json:"errors,omitempty"`
}

// add sums another fleet's line into f (the worst of the timings).
func (f *fleetStats) add(o fleetStats) {
	f.Time = math.Max(f.Time, o.Time)
	f.Bots += o.Bots
	f.InWorld += o.InWorld
	f.Connecting += o.Connecting
	f.Dead += o.Dead
	f.Kills += o.Kills
	f.Deaths += o.Deaths
	f.Potions += o.Potions
	f.Actions += o.Actions
	f.FramesIn += o.FramesIn
	f.FramesOut += o.FramesOut
	f.BytesIn += o.BytesIn
	f.BytesOut += o.BytesOut
	f.Logins += o.Logins
	f.LoginFailures += o.LoginFailures
	f.Drops += o.Drops
	f.Reconnects += o.Reconnects
	f.LoginMsP50 = math.Max(f.LoginMsP50, o.LoginMsP50)
	f.LoginMsMax = math.Max(f.LoginMsMax, o.LoginMsMax)
	f.StepUsAvg = math.Max(f.StepUsAvg, o.StepUsAvg)
	f.StepUsMax = math.Max(f.StepUsMax, o.StepUsMax)
	f.LateSteps += o.LateSteps
	for k, v := range o.Errors {
		if f.Errors == nil {
			f.Errors = map[string]int{}
		}
		f.Errors[k] += v
	}
}

// lastStats reads the last whole line of a fleet's statistics file.
func lastStats(path string) (fleetStats, bool) {
	var s fleetStats
	f, err := os.Open(path)
	if err != nil {
		return s, false
	}
	defer f.Close()
	// The tail: a line is a few hundred bytes.
	const tail = 64 << 10
	if st, err := f.Stat(); err == nil && st.Size() > tail {
		_, _ = f.Seek(-tail, 2)
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, tail), tail)
	ok := false
	for sc.Scan() {
		var line fleetStats
		if json.Unmarshal(sc.Bytes(), &line) == nil && line.Time > 0 {
			s, ok = line, true
		}
	}
	return s, ok
}

// fleetTotal sums the fleets' last lines.
func fleetTotal(dirs []string) fleetStats {
	var total fleetStats
	for _, d := range dirs {
		if s, ok := lastStats(filepath.Join(d, statsFile)); ok {
			total.add(s)
		}
	}
	return total
}

// fleetAlive reports whether pid is a running `obot fleet` (its command
// line read from /proc), so a pid the system gave to another process is
// never signalled.
func fleetAlive(pid int) bool {
	if pid <= 0 || probe(pid) != nil {
		return false
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return true
	}
	args := strings.Split(string(b), "\x00")
	return len(args) > 1 && strings.Contains(filepath.Base(args[0]), "obot") && args[1] == "fleet"
}

// stopFleets asks the fleet processes to stop and waits for them.
// A fleet ends by itself when its stop file appears (dirs); one that does
// not within a few seconds is signalled.
func stopFleets(pids []int, dirs []string, wait time.Duration) {
	running := func() int {
		left := 0
		for _, pid := range pids {
			if fleetAlive(pid) {
				left++
			}
		}
		return left
	}
	until := func(d time.Duration) bool {
		deadline := time.Now().Add(d)
		for time.Now().Before(deadline) {
			if running() == 0 {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return running() == 0
	}
	for _, dir := range dirs {
		_ = os.WriteFile(filepath.Join(dir, stopFile), nil, 0o600)
	}
	if len(dirs) > 0 && until(5*time.Second) {
		return
	}
	for _, pid := range pids {
		if fleetAlive(pid) {
			_ = terminate(pid)
		}
	}
	if until(wait) {
		return
	}
	for _, pid := range pids {
		if fleetAlive(pid) {
			log.Printf("fleet process %d did not stop within %s: killing it", pid, wait)
			_ = kill(pid)
		}
	}
}

// huntState is the hunting mode's part of the state file.
type huntState struct {
	Profiles  string     `json:"profiles"`
	FleetPIDs []int      `json:"fleet_pids,omitempty"`
	Dirs      []string   `json:"fleet_dirs,omitempty"`
	Skipped   int        `json:"skipped,omitempty"`
	Fleet     fleetStats `json:"fleet"`
}

// defaultProfiles is where a prefix's profiles go.
func defaultProfiles(prefix string) string {
	return filepath.Join(os.TempDir(), "opensro-swarm-"+prefix+"-hunt")
}

// huntUp is `swarm up -hunt`.
func huntUp(cfg config) error {
	hc := cfg.hunt
	if hc.data == "" {
		return errors.New("-hunt needs -data, the server's data directory (npcpos.csv, monsters.csv, nestdb, chargen.csv)")
	}
	if files := raiseFiles(); files > 0 && files < uint64(cfg.n/max(hc.fleetProcs, 1)+64) {
		return fmt.Errorf("this shell allows %d open files, and a fleet of %d bots needs a socket each: raise it (ulimit -n) or use more -fleet-procs", files, cfg.n/max(hc.fleetProcs, 1))
	}
	switch hc.loot {
	case "gold", "all", "none":
	default:
		return fmt.Errorf("-loot %q: want gold, all or none", hc.loot)
	}
	if st, err := readState(cfg.state); err == nil && !st.Stopped && alive(st.PID) && st.PID != os.Getpid() {
		return fmt.Errorf("a swarm for prefix %q is already running (pid %d, %s)", cfg.prefix, st.PID, cfg.state)
	}
	if status, err := queryStatus(cfg.addr); err != nil {
		log.Printf("server status: %v (continuing)", err)
	} else {
		log.Printf("server status before the swarm: %d in the world, max %d", status.Current, status.Max)
		room := status.Max - status.Current - cfg.headroom
		if room < 1 {
			return fmt.Errorf("no room: %d of %d in the world (-headroom %d); raise the server's -max-players / OPENSRO_MAX_PLAYERS", status.Current, status.Max, cfg.headroom)
		}
		if room < cfg.n {
			log.Printf("WARNING: the server takes %d players (%d in the world now, -headroom %d): running %d bots, not %d", status.Max, status.Current, cfg.headroom, room, cfg.n)
			cfg.n = room
		}
	}
	db, err := openDB(cfg.pg)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	d, err := loadServerData(hc.data, !hc.noNav)
	if err != nil {
		return err
	}
	log.Printf("training spots: %d nests kept (walkable test %t); left out: %v", len(d.Spots), d.nav != nil, d.Dropped)
	if len(d.Spots) == 0 {
		return errors.New("no training spot in the data")
	}
	book, err := loadSkillBook(ctx, db)
	if err != nil {
		return err
	}
	items, err := loadHuntItems(ctx, db)
	if err != nil {
		return err
	}
	log.Printf("items: %s", items.summary())
	lo, hi := levelRange(d.Spots, hc.maxLevel)
	if hc.levels != "" {
		if lo, hi, err = parseLevels(hc.levels); err != nil {
			return err
		}
		hi = min(hi, hc.maxLevel)
	}
	plans, picker, skipped := planHunt(cfg.seed, cfg.prefix, cfg.n, lo, hi, d, book, items, hc)
	if len(plans) == 0 {
		return fmt.Errorf("no bot could be placed (levels %d-%d)", lo, hi)
	}
	log.Printf("%d bots of levels %d-%d (%d left out: no spot near their level); %d on a spot past -per-spot %d, %d on a wider level band\n%s",
		len(plans), lo, hi, skipped, picker.Over, hc.perSpot, picker.Widened, distribution(plans))

	pw := make([]byte, 12)
	if _, err := rand.Read(pw); err != nil {
		return err
	}
	password := "sw-" + hex.EncodeToString(pw)
	// Accounts for every index a plan uses.
	top := 0
	for _, p := range plans {
		top = max(top, p.I+1)
	}
	created, err := ensureAccounts(ctx, db, cfg.prefix, top, password)
	if err != nil {
		return err
	}
	started := time.Now()
	for _, p := range plans {
		if _, err := seedHunter(ctx, db, cfg.prefix, p); err != nil {
			return err
		}
	}
	log.Printf("%d bot accounts (%d new) and %d characters written in %s", top, created, len(plans), time.Since(started).Round(time.Millisecond))
	if hc.profiles == "" {
		hc.profiles = defaultProfiles(cfg.prefix)
	}
	if err := removeProfiles(hc.profiles, cfg.prefix); err != nil {
		return err
	}
	dirs, err := writeProfiles(hc.profiles, cfg.prefix, cfg.addr, hc.loot, plans, hc.fleetProcs)
	if err != nil {
		return err
	}
	log.Printf("profiles in %s (%d fleet directories); where each bot is: %s", hc.profiles, len(dirs), filepath.Join(hc.profiles, whereFile))
	hs := huntState{Profiles: hc.profiles, Dirs: dirs, Skipped: skipped}
	snapshot := func(stopped bool) stateFile {
		hs.Fleet = fleetTotal(dirs)
		s := stateFile{PID: os.Getpid(), Prefix: cfg.prefix, Addr: cfg.addr, Started: started, Updated: time.Now(), Stopped: stopped,
			Bots: len(plans), InWorld: hs.Fleet.InWorld, Connected: hs.Fleet.InWorld + hs.Fleet.Connecting,
			Entries: hs.Fleet.Logins, Drops: hs.Fleet.Drops, Reconnects: hs.Fleet.Reconnects, Seeded: int64(len(plans)),
			PacketsIn: hs.Fleet.FramesIn, MBIn: float64(hs.Fleet.BytesIn) / (1 << 20), Hunt: &hs}
		s.CPUSeconds, s.RSSMB, s.Goroutines = selfUsage()
		return s
	}
	if hc.noFleet {
		log.Printf("-no-fleet: the bots are seeded and not played. Play them with: OBOT_PASSWORD=... obot fleet --dir DIR (the password is not kept; a new `swarm up` sets a new one)")
		return writeState(cfg.state, snapshot(true))
	}
	if hc.obot == "" {
		return errors.New("-hunt needs -obot, the obot program (or -no-fleet to seed only)")
	}
	var cmds []*exec.Cmd
	for _, dir := range dirs {
		logf, err := os.OpenFile(filepath.Join(dir, fleetLog), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		_ = os.Remove(filepath.Join(dir, statsFile))
		_ = os.Remove(filepath.Join(dir, stopFile))
		cmd := exec.Command(hc.obot, "fleet", "--dir", dir, "--rate", fmt.Sprintf("%.2f", cfg.rate/float64(len(dirs))),
			"--stats", filepath.Join(dir, statsFile), "--step-ms", fmt.Sprint(hc.stepMs), "--stop-file", filepath.Join(dir, stopFile))
		cmd.Env = append(os.Environ(), "OBOT_PASSWORD="+password)
		cmd.Stdout, cmd.Stderr = logf, logf
		// Its own process group: a Ctrl-C at the terminal reaches the swarm,
		// which stops the fleets in order.
		ownGroup(cmd)
		if err := cmd.Start(); err != nil {
			logf.Close()
			stopFleets(hs.FleetPIDs, dirs, 10*time.Second)
			return fmt.Errorf("starting %s: %w", hc.obot, err)
		}
		logf.Close()
		cmds = append(cmds, cmd)
		hs.FleetPIDs = append(hs.FleetPIDs, cmd.Process.Pid)
	}
	exited := make(chan int, len(cmds))
	for _, cmd := range cmds {
		go func() { _ = cmd.Wait(); exited <- cmd.Process.Pid }()
	}
	log.Printf("%d fleet processes started (pids %v), logging in at %.0f a second; logs in each fleet directory (%s)", len(cmds), hs.FleetPIDs, cfg.rate, fleetLog)
	_ = writeState(cfg.state, snapshot(false))
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	summary := time.NewTicker(cfg.summaryEvery)
	defer summary.Stop()
	var prev fleetStats
	running := len(cmds)
	for {
		select {
		case <-ctx.Done():
			log.Printf("stopping: %d fleet processes", running)
			stopFleets(hs.FleetPIDs, dirs, 30*time.Second)
			logFleet(cfg.prefix, fleetTotal(dirs), &prev)
			return writeState(cfg.state, snapshot(true))
		case pid := <-exited:
			running--
			log.Printf("fleet process %d ended by itself (see %s in its directory); %d still run", pid, fleetLog, running)
			if running == 0 {
				_ = writeState(cfg.state, snapshot(true))
				return errors.New("every fleet process ended")
			}
		case <-tick.C:
			if err := writeState(cfg.state, snapshot(false)); err != nil {
				log.Printf("state file: %v", err)
			}
		case <-summary.C:
			logFleet(cfg.prefix, fleetTotal(dirs), &prev)
		}
	}
}

// logFleet logs the fleets' totals and the rates since the last line.
func logFleet(prefix string, s fleetStats, prev *fleetStats) {
	dt := s.Time - prev.Time
	rate := func(now, before int64) float64 {
		if dt <= 0 || prev.Time == 0 {
			return 0
		}
		return float64(now-before) / dt
	}
	log.Printf("swarm %s hunting: %d/%d in world (%d connecting, %d dead); kills %d (%.1f/s), deaths %d, potions %d; actions %.0f/s; frames in %.0f/s out %.0f/s, %.2f MB/s in; logins %d (failed %d, p50 %.0f ms, max %.0f ms), drops %d, reconnects %d; fleet step avg %.0f us max %.0f us, late %d",
		prefix, s.InWorld, s.Bots, s.Connecting, s.Dead, s.Kills, rate(s.Kills, prev.Kills), s.Deaths, s.Potions, rate(s.Actions, prev.Actions),
		rate(s.FramesIn, prev.FramesIn), rate(s.FramesOut, prev.FramesOut), rate(s.BytesIn, prev.BytesIn)/(1<<20),
		s.Logins, s.LoginFailures, s.LoginMsP50, s.LoginMsMax, s.Drops, s.Reconnects, s.StepUsAvg, s.StepUsMax, s.LateSteps)
	if len(s.Errors) > 0 {
		var keys []string
		for k := range s.Errors {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&b, " [%d x %s]", s.Errors[k], k)
		}
		log.Printf("swarm %s hunting: errors so far:%s", prefix, b.String())
	}
	*prev = s
}

// huntStatus prints the hunting part of `swarm status`.
func huntStatus(st stateFile) {
	h := st.Hunt
	f := h.Fleet
	alive := 0
	for _, pid := range h.FleetPIDs {
		if fleetAlive(pid) {
			alive++
		}
	}
	fmt.Printf("  hunting: %d of %d fleet processes running; %d/%d bots in the world, %d connecting, %d dead\n", alive, len(h.FleetPIDs), f.InWorld, f.Bots, f.Connecting, f.Dead)
	fmt.Printf("  kills %d, deaths %d, potions %d, actions %d; logins %d (failed %d), drops %d, reconnects %d\n", f.Kills, f.Deaths, f.Potions, f.Actions, f.Logins, f.LoginFailures, f.Drops, f.Reconnects)
	fmt.Printf("  frames in %d out %d, %.1f MB in, %.1f MB out; fleet step avg %.0f us, max %.0f us\n", f.FramesIn, f.FramesOut, float64(f.BytesIn)/(1<<20), float64(f.BytesOut)/(1<<20), f.StepUsAvg, f.StepUsMax)
	fmt.Printf("  where each bot is: %s\n", filepath.Join(h.Profiles, whereFile))
}

// huntDown is the hunting part of `swarm down`: the fleets the state names
// are stopped (they should be already: the swarm stops them) and the
// profiles removed.
func huntDown(st stateFile, prefix string) {
	if st.Hunt == nil {
		return
	}
	stopFleets(st.Hunt.FleetPIDs, st.Hunt.Dirs, 30*time.Second)
	if err := removeProfiles(st.Hunt.Profiles, prefix); err != nil {
		log.Printf("profiles: %v", err)
	} else {
		log.Printf("removed the profiles in %s", st.Hunt.Profiles)
	}
}
