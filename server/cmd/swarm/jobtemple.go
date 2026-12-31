package main

// `swarm temple` (OURS, a test tool): two parties of bots in job suits, hunters
// and thieves, play the Job Temple as players do. Each goes in by its side's
// desert gate, takes a quest that wins reputation at the guild's agent, kills
// what it asks for and hands it in, over and over. When the server opens rooms
// both parties go to the gate: the winning side fights its way through the
// room, the other is turned away and goes on. Nothing here is a GM's shortcut;
// only the bots' gear, suit and job are written before they log in.

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/temple"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// jobSide is one party's side of the temple.
type jobSide struct {
	name       string
	job        uint8
	suit       string // the word in its suits' codes
	gate, hall uint16 // its teleport rows: the desert's gate, the hall's end

	gateAt  warPoint
	space   *raidSpace // the hall
	agent   warPoint
	agentID uint32
	want    map[string]bool // the monsters of its quest
	quest   *quest.Quest
	rooms   []*jobRoom

	// Under the raid's mu.
	call  *jobRoom // where the party goes now
	back  bool     // half of it goes to hand its quests in
	paid  int
	board [4]uint32
	site  *raidSite
}

// jobRoom is one of the temple's rooms and its gate in the hall.
type jobRoom struct {
	code   string
	notice uint8
	space  *raidSpace
	gate   warPoint
	turned int // how often the gate refused
	in     bool
}

// jobErrand is what a bot has to do with the agent.
type jobErrand struct {
	taken, full bool
	want        map[string]bool // the monsters it goes for, nil for any
	asks        map[string]bool // those its quest still asks for
	talked      time.Time
	asked       time.Time
}

var jobRooms = []struct {
	code   string
	notice uint8
}{{gameworld.TempleAnubis, 0}, {gameworld.TempleIsis, 0}, {gameworld.TempleHaroeris, 1}, {gameworld.TempleSelkis, 2}, {gameworld.TempleNeith, 2}, {gameworld.TempleSeth, 255}}

func templeUp(cfg config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, cfg.war.maxTime)
	defer cancel()
	db, err := openDB(cfg.pg)
	if err != nil {
		return err
	}
	defer db.Close()
	dir := cfg.hunt.data
	ref, err := gameworld.LoadDir(filepath.Join(dir, "gameworld"))
	if err != nil {
		return err
	}
	cat, err := quest.LoadDir(filepath.Join(dir, "quests"))
	if err != nil {
		return err
	}
	mesh, err := navmesh.Open(cfg.war.navDir(dir))
	if err != nil {
		return err
	}
	var sides []*raid
	for _, j := range []*jobSide{
		{name: "hunters", job: gameworld.JobHunter, suit: "HUNTER", gate: 171, hall: 173},
		{name: "thieves", job: gameworld.JobThief, suit: "THIEF", gate: 172, hall: 174},
	} {
		c := cfg
		c.prefix += j.name[:1]
		c.seed += int64(j.job)
		if err := checkPrefix(c.prefix); err != nil {
			return err
		}
		s := newRaid(c)
		s.job, s.ref, s.open = j, ref, &raidSpace{}
		if len(sides) > 0 { // one temple, one map
			s.halls = sides[0].halls
		}
		if err := s.templeGround(dir, mesh, cat); err != nil {
			return err
		}
		if cfg.dungeon.opened == j.name {
			if i := slices.IndexFunc(j.rooms, s.ofGod); i >= 0 {
				j.call = j.rooms[i]
			}
		}
		region, x, y, z, err := teleportRow(dir, j.gate)
		if err != nil {
			return err
		}
		kept := map[string]string{}
		err = s.recruit(ctx, db, trainSpot{Region: region, X: x, Y: y, Z: z}, func(p *huntPlan, id int64) error {
			race := "CH"
			if p.Build.Race == 1 {
				race = "EU"
			}
			sex := "M"
			if p.Gender() == "female" {
				sex = "W"
				if race == "EU" {
					sex = "F"
				}
			}
			var suit int64
			like := "ITEM_" + race + "_" + sex + "_TRADE_" + j.suit + "\\_0_"
			if err := db.QueryRowContext(ctx, `SELECT id FROM items WHERE code_name LIKE $1 ORDER BY code_name LIMIT 1`, like).Scan(&suit); err != nil {
				return fmt.Errorf("a suit like %s: %w", like, err)
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO equipment_slots (character_id, slot, item_id, variance, durability, opt_level, mag_params, adv_elixir, quantity)
				VALUES ($1, $2, $3, 0, -1, 0, ''::bytea, 0, 1)`, id, int(equipment.SlotJobSuit), suit); err != nil {
				return err
			}
			if _, err := db.ExecContext(ctx, `DELETE FROM char_trijob WHERE char_id = $1`, id); err != nil {
				return err
			}
			if cfg.dungeon.resume {
				var counts string
				err := db.QueryRowContext(ctx, `SELECT counts FROM character_quest_state WHERE character_id = $1 AND quest_id = $2 AND status <> $3`,
					id, j.quest.ID, int(quest.StatusAchieved)).Scan(&counts)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				if err == nil {
					kept[p.Name] = counts
				}
			} else if _, err := db.ExecContext(ctx, `DELETE FROM character_quest_state WHERE character_id = $1`, id); err != nil {
				return err
			}
			_, err := db.ExecContext(ctx, `INSERT INTO char_trijob (char_id, job_type, lvl, alias) VALUES ($1, $2, 1, $3)`, id, j.job, p.Name)
			return err
		})
		if err != nil {
			return err
		}
		for _, b := range s.bots {
			if counts, ok := kept[b.p.Name]; ok {
				b.keep(j.quest, counts)
			}
		}
		sides = append(sides, s)
	}
	var wg sync.WaitGroup
	for _, s := range sides {
		wg.Add(1)
		go func() { defer wg.Done(); s.run(ctx) }()
	}
	wg.Wait()
	return nil
}

// teleportRow is a gate's place, from the server's teleportdata.csv.
func teleportRow(dir string, id uint16) (region int, x, y, z float64, err error) {
	f, err := os.Open(filepath.Join(dir, "teleport", "teleportdata.csv"))
	if err != nil {
		return
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return
	}
	for _, row := range rows {
		if len(row) > 7 && row[0] == strconv.Itoa(int(id)) {
			n, _ := strconv.Atoi(row[4])
			x, _ = strconv.ParseFloat(row[5], 64)
			y, _ = strconv.ParseFloat(row[6], 64)
			z, _ = strconv.ParseFloat(row[7], 64)
			return int(uint16(n)), x, y, z, nil
		}
	}
	return 0, 0, 0, 0, fmt.Errorf("teleportdata.csv has no gate %d", id)
}

// templeGround builds the maps of the gate's surroundings, the hall and the
// rooms, and finds the agent, the quest, its monsters and the rooms' gates.
func (s *raid) templeGround(dir string, mesh *navmesh.World, cat *quest.Catalog) error {
	j := s.job
	s.world = s.ref.WorldByCode(gameworld.TempleHall)
	if s.world == nil {
		return errors.New("the data has no Job Temple")
	}
	region, x, y, z, err := teleportRow(dir, j.gate)
	if err != nil {
		return err
	}
	j.gateAt = worldOf(region, x, y, z)
	s.field = &raidSpace{}
	in, hx, hy, hz, err := teleportRow(dir, j.hall)
	if err != nil {
		return err
	}
	rid := worldmap.DungeonRID(in)
	if s.halls[rid] == nil {
		s.halls[rid] = newRaidNav(mesh, rid, nil, []warPoint{{hx, hy, hz}}, nil)
	}
	j.space = s.halls[rid]
	db, err := nest.LoadDir(filepath.Join(dir, "nestdb"))
	if err != nil {
		return err
	}
	table, err := species.LoadCSV(filepath.Join(dir, "monsters.csv"))
	if err != nil {
		return err
	}
	// The first quest whose monsters all live in the hall.
	lives := map[string]bool{}
	for _, n := range db.Nests {
		if h, t := db.Hives[n.HiveID], db.Tactics[n.TacticsID]; h != nil && t != nil && h.HatchKind != 2 && h.WorldID == int(s.world.ID) {
			if m, ok := table.ByID(t.ObjID); ok {
				lives[m.CodeName] = true
			}
		}
	}
	for _, q := range cat.ByID {
		if q.Temple != "TEMPLE_"+strings.ToUpper(s.cfg.dungeon.god) || q.JobType != int(j.job) || j.quest != nil && q.Code > j.quest.Code {
			continue
		}
		want := map[string]bool{}
		for _, m := range q.Missions {
			if len(m.Targets) != 1 || !lives[m.Targets[0]] {
				want = nil
				break
			}
			want[m.Targets[0]] = true
		}
		if len(want) > 0 {
			j.quest, j.want = q, want
		}
	}
	if j.quest == nil || len(j.quest.StartNPCs) == 0 {
		return fmt.Errorf("no quest wins the %s reputation: are the quests from before the reputation?", j.name)
	}
	spaces := map[int]*raidSpace{int(s.world.ID): j.space}
	for _, r := range jobRooms {
		w := s.ref.WorldByCode(r.code)
		if w == nil {
			continue
		}
		g, ok := gameworld.GatesOf(w.Config.Raw)
		if !ok || !worldmap.IsDungeonRegion(int(g.EnterTo.Region)) {
			continue
		}
		rid := worldmap.DungeonRID(int(g.EnterTo.Region))
		if s.halls[rid] == nil {
			s.halls[rid] = newRaidNav(mesh, rid, nil, []warPoint{{g.EnterTo.X, g.EnterTo.Y, g.EnterTo.Z}}, nil)
		}
		spaces[int(w.ID)] = s.halls[rid]
		j.rooms = append(j.rooms, &jobRoom{code: r.code, notice: r.notice, space: s.halls[rid], gate: warPoint{g.EnterAt.X, g.EnterAt.Y, g.EnterAt.Z}})
	}
	for _, n := range db.Nests {
		h, t := db.Hives[n.HiveID], db.Tactics[n.TacticsID]
		if h == nil || t == nil || h.HatchKind == 2 {
			continue
		}
		sp := spaces[h.WorldID]
		if sp == nil || sp.nav == nil {
			continue
		}
		m, ok := table.ByID(t.ObjID)
		if sp == j.space && (!ok || !j.want[m.CodeName]) {
			continue
		}
		at := warPoint{n.X, n.Y, n.Z}
		if len(sp.nav.around(at, 2)) > 0 {
			s.sites = append(s.sites, &raidSite{hive: n.HiveID, nest: n.ID, code: m.CodeName, space: sp, at: at})
		}
	}
	if err := j.findAgent(dir); err != nil {
		return err
	}
	s.refs[j.agentID] = j.quest.StartNPCs[0]
	s.say("the hall: %d places, %d nests of the quest's monsters; the agent %s at %.0f, %.0f, %.0f; %s wins %d points",
		len(j.space.nav.nodes), s.left(j.space), j.quest.StartNPCs[0], j.agent.X, j.agent.Y, j.agent.Z, j.quest.Code, j.quest.TemplePoints)
	for _, m := range j.quest.Missions {
		s.say("%s asks for %d %s", j.quest.Code, m.Count, m.Targets[0])
	}
	for _, r := range j.rooms {
		s.say("%s: %d places, %d nests, its gate at %.0f, %.0f, %.0f", r.code, len(r.space.nav.nodes), s.left(r.space), r.gate.X, r.gate.Y, r.gate.Z)
	}
	return nil
}

// findAgent finds the quest's agent in the hall.
func (j *jobSide) findAgent(dir string) error {
	read := func(name string) ([][]string, error) {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		return r.ReadAll()
	}
	names, err := read("npcs.csv")
	if err != nil {
		return err
	}
	for _, r := range names {
		if len(r) > 1 && r[1] == j.quest.StartNPCs[0] {
			id, _ := strconv.ParseUint(r[0], 10, 32)
			j.agentID = uint32(id)
		}
	}
	rows, err := read("npcpos.csv")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if len(r) < 5 || r[0] != strconv.FormatUint(uint64(j.agentID), 10) {
			continue
		}
		region, _ := strconv.Atoi(r[1])
		if region = int(uint16(region)); !worldmap.IsDungeonRegion(region) || worldmap.DungeonRID(region) != j.space.rid {
			continue
		}
		j.agent.X, _ = strconv.ParseFloat(r[2], 64)
		j.agent.Y, _ = strconv.ParseFloat(r[3], 64)
		j.agent.Z, _ = strconv.ParseFloat(r[4], 64)
		return nil
	}
	return fmt.Errorf("%s does not stand in the hall", j.quest.StartNPCs[0])
}

// jobFrame reads what only the temple's bots need; true when it was that.
func (b *raidBot) jobFrame(op uint16, d []byte) bool {
	s, j := b.s, b.s.job
	switch op {
	case session.OpTeleportResult:
		if r, err := session.DecodeTeleportResult(d); err == nil && !r.OK {
			s.count(fmt.Sprintf("desert gate refused %#x %s", r.Code, r.Reason))
		}
	case npctalk.OpSelectResult, npctalk.OpOpenResult:
		if len(d) > 0 && d[0] != 1 {
			s.count(fmt.Sprintf("the agent's answer %#x: % x", op, d))
		}
	case quest.OpTalkPage:
		s.count("talk pages")
		if resp := j.answer(d); resp != 0 {
			_ = b.c.send(quest.OpTalkAnswer, []byte{resp})
		} else {
			s.count("a page without the quest")
			s.mu.Lock()
			for _, n := range s.npcs {
				_ = b.c.send(npctalk.OpEnd, npctalk.EncodeEntity(n.uid))
			}
			s.mu.Unlock()
		}
	case quest.OpRewardWindow:
		if len(d) >= 4 {
			_ = b.c.send(quest.OpTakeReward, append(append([]byte(nil), d[:4]...), 0))
		}
	case quest.OpTakeRewardResult:
		if len(d) == 0 || d[0] != 1 {
			s.count(fmt.Sprintf("reward refused % x", d))
			return true
		}
		b.mu.Lock()
		b.taken, b.full = false, false
		b.mu.Unlock()
		s.mu.Lock()
		j.paid++
		s.say("%s hands %s in, the party's number %d", b.p.Name, j.quest.Code, j.paid)
		s.mu.Unlock()
	case quest.OpUpdate:
		if len(d) < 5 || int64(binary.LittleEndian.Uint32(d[1:])) != j.quest.ID {
			return true
		}
		switch d[0] {
		case quest.UpdateAdd, quest.UpdateChange:
			left, ok := missionsLeft(d[5:])
			ready := ok && len(left) == 0
			want := map[string]bool{}
			for _, m := range j.quest.Missions {
				if slices.Contains(left, m.Index) {
					want[m.Targets[0]] = true
				}
			}
			b.mu.Lock()
			b.asks = want
			fresh, done := !b.taken, ready && !b.full
			b.taken, b.full = true, ready
			b.mu.Unlock()
			if fresh {
				s.say("%s has %s", b.p.Name, j.quest.Code)
			}
			if done {
				s.say("%s has all it was asked for", b.p.Name)
			}
		}
	case temple.OpPointsAck:
		if len(d) < 16 {
			return true
		}
		var now [4]uint32
		for i := range now {
			now[i] = binary.LittleEndian.Uint32(d[4*i:])
		}
		s.mu.Lock()
		if now != j.board {
			j.board = now
			s.say("the reputation: Anubis %d to %d, Haroeris %d to %d (merchants and hunters to thieves)", now[0], now[1], now[2], now[3])
		}
		s.mu.Unlock()
	case session.OpUniqueNotice:
		if len(d) < 4 {
			return false
		}
		switch binary.LittleEndian.Uint16(d) {
		case gameworld.NoticeTempleSoon, gameworld.NoticeTempleOpen:
			s.mu.Lock()
			defer s.mu.Unlock()
			key := fmt.Sprintf("% x", d)
			if s.notices[key] {
				return true
			}
			s.notices[key] = true
			s.say("notice %s", key)
			if binary.LittleEndian.Uint16(d) == gameworld.NoticeTempleOpen {
				for _, r := range j.rooms {
					if r.notice == d[2] && d[3] != 0 && s.ofGod(r) {
						r.turned, j.call = 0, r
						s.say("to the gate of %s, open to side %d", r.code, d[3])
						break
					}
				}
			}
			return true
		}
		return false
	default:
		return false
	}
	return true
}

// ofGod says whether a room is the one the run is about.
func (s *raid) ofGod(r *jobRoom) bool {
	return strings.HasPrefix(r.code, "INS_TEMPLE_"+strings.ToUpper(s.cfg.dungeon.god)[:4])
}

// answer is the line to choose on a talk page: the quest's in a list, else
// the first (accept, or OK); 0 for a list without the quest.
func (j *jobSide) answer(d []byte) byte {
	if len(d) == 0 || d[0] != quest.PageList {
		return quest.RespConfirm
	}
	kind := d[0]
	str := func() (string, bool) {
		if len(d) < 2 {
			return "", false
		}
		n := int(binary.LittleEndian.Uint16(d))
		if len(d) < 2+n {
			return "", false
		}
		v := string(d[2 : 2+n])
		d = d[2+n:]
		return v, true
	}
	d = d[1:]
	if _, ok := str(); !ok || len(d) == 0 || kind != quest.PageList {
		return 0
	}
	n := int(d[0])
	d = d[1:]
	first := ""
	for i := 0; i < n; i++ {
		l, ok := str()
		if !ok {
			return 0
		}
		if i == 0 {
			first = l
		}
		if l == j.quest.TextName {
			return byte(quest.RespListBase + i)
		}
	}
	switch first {
	case quest.LineAccept, quest.LineOK, quest.LineNext:
		return quest.RespListBase
	}
	return 0
}

// keep gives the bot back the quest it had in its last run, with the kills
// counted for each mission ("100,34").
func (b *raidBot) keep(q *quest.Quest, counts string) {
	b.taken, b.full, b.asks = true, true, map[string]bool{}
	had := strings.Split(counts, ",")
	for i, m := range q.Missions {
		n := 0
		if i < len(had) {
			n, _ = strconv.Atoi(had[i])
		}
		if n < m.Count {
			b.full = false
			b.asks[m.Targets[0]] = true
		}
	}
}

// missionsLeft reads a quest update's body (quest.View): the missions still
// open, counted from 0 as in the catalog.
func missionsLeft(b []byte) (left []int, ok bool) {
	if len(b) < 4 {
		return nil, false
	}
	flags := b[2]
	b = b[3:]
	if flags&4 != 0 {
		if len(b) < 4 {
			return nil, false
		}
		b = b[4:]
	}
	if len(b) < 2 {
		return nil, false
	}
	n := int(b[1])
	b = b[2:]
	for ; n > 0; n-- {
		if len(b) < 4 {
			return nil, false
		}
		if b[1] != 0 {
			left = append(left, int(b[0])-1) // counted from 1 there
		}
		text := int(binary.LittleEndian.Uint16(b[2:]))
		if len(b) < 5+text {
			return nil, false
		}
		values := int(b[4+text])
		if len(b) < 5+text+4*values {
			return nil, false
		}
		b = b[5+text+4*values:]
	}
	return left, true
}

// templar is one thought of a bot of the temple.
func (b *raidBot) templar(tick int, at warPoint, reach float64) {
	s, j := b.s, b.s.job
	b.mu.Lock()
	sp := b.space
	b.joined = sp != j.space
	b.mu.Unlock()
	if sp == nil {
		return
	}
	if sp != j.space { // a room
		s.mu.Lock()
		for _, r := range j.rooms {
			if r.space == sp && !r.in {
				r.in = true
				s.inside, s.entered, s.idle = true, time.Now(), time.Now()
				s.say("the party's first is in %s", r.code)
			}
		}
		s.mu.Unlock()
		b.want = nil
		// Seth's gate before anything else: the guards of the room come back
		// faster than a party empties it.
		for _, r := range j.rooms {
			if r.code != "INS_TEMPLE_SETH" || r.space == sp {
				continue
			}
			if uid := s.near(sp, r.gate); uid != 0 {
				if r.gate.flat(at) > 80 {
					b.walkTo(r.gate, at)
				} else if tick%4 == 0 {
					b.portal(uid, 0)
				}
				return
			}
		}
		if b.fight(at, reach, seeing) {
			return
		}
		if lead := s.first(); b != lead {
			b.follow(tick, lead, at)
		} else {
			b.explore(tick, at)
		}
		return
	}
	if tick%80 == 0 && b.p.I == 0 {
		_ = b.c.send(temple.OpPoints, nil)
	}
	s.mu.Lock()
	call := j.call
	s.mu.Unlock()
	if call != nil {
		b.toRoom(tick, call, at)
		return
	}
	// A side held back keeps its finished quests: a draw opens no room.
	held := s.cfg.dungeon.hold == j.name
	errand, full := false, 0
	for _, o := range s.bots {
		o.mu.Lock()
		if o.space == sp && o.full && !held {
			full++
		}
		errand = errand || o.dead.IsZero() && o.space == sp && !o.taken
		o.mu.Unlock()
	}
	// Half the party done: back to the agent; on the errand till all are served.
	s.mu.Lock()
	j.back = full*2 >= len(s.bots) || j.back && full > 0
	errand = errand || j.back
	s.mu.Unlock()
	b.mu.Lock()
	mine := !b.taken || b.full && !held
	b.mu.Unlock()
	if errand {
		if j.agent.flat(at) > 60 {
			if !b.walkTo(j.agent, at) && tick%20 == 0 {
				s.count("no way to the agent")
			}
			return
		}
		if mine && tick%4 == 0 {
			b.talk(at)
		}
		return
	}
	// Past everything else to the nests of what the quest wants: the hall fills
	// faster than a party empties it.
	b.mu.Lock()
	b.want = b.asks
	b.mu.Unlock()
	if b.fight(at, reach, seeing) {
		return
	}
	if lead := s.first(); b != lead {
		b.follow(tick, lead, at)
		return
	}
	// Round the nests of what the quest wants, the nearest not seen lately
	// first; a hall that was seen whole fills again.
	dist := j.space.nav.away(at)
	asked, need := map[string]int{}, "" // what most of the party still needs
	for _, o := range s.bots {
		o.mu.Lock()
		for c := range o.asks {
			asked[c]++
		}
		o.mu.Unlock()
	}
	for c, n := range asked {
		if need == "" || n > asked[need] || n == asked[need] && c < need {
			need = c
		}
	}
	s.mu.Lock()
	var goal *raidSite
	best := math.MaxFloat64
	for _, x := range s.sites {
		if x.space != sp || x.code != need || time.Since(x.since) < 90*time.Second {
			continue
		}
		if x.at.flat(at) < nearSite && math.Abs(x.at.Y-at.Y) < 90 {
			x.since = time.Now()
			continue
		}
		if d := j.space.nav.farTo(dist, x.at); d < best {
			best, goal = d, x
		}
	}
	if goal != nil && goal != j.site {
		j.site, s.goal = goal, fmt.Sprintf("nest %d", goal.nest)
	}
	s.mu.Unlock()
	if goal != nil {
		b.walkTo(goal.at, at)
	}
}

// outside is a bot at its side's gate in the desert.
func (b *raidBot) outside(tick int) {
	if tick%10 == 0 {
		_ = b.c.send(session.OpTeleportUse, binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(nil, b.s.job.gate), b.s.job.hall))
		b.s.count("desert gate used")
	}
}

// talk opens the agent's quests.
func (b *raidBot) talk(at warPoint) {
	s := b.s
	if time.Since(b.talked) < 6*time.Second {
		return
	}
	s.mu.Lock()
	var uid uint32
	for _, n := range s.npcs {
		if n.space == s.job.space && n.at.flat(at) < 90 {
			uid = n.uid
		}
	}
	s.mu.Unlock()
	if uid == 0 {
		s.count("the agent is not to be seen")
		return
	}
	b.talked = time.Now()
	_ = b.c.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
	time.Sleep(300 * time.Millisecond)
	_ = b.c.send(npctalk.OpOpen, npctalk.EncodeOpen(uid, npctalk.IDTalk))
	s.count("the agent asked")
}

// toRoom takes a bot to a room's gate and in; a party that is turned away
// goes back to its quests.
func (b *raidBot) toRoom(tick int, r *jobRoom, at warPoint) {
	s := b.s
	if r.gate.flat(at) > 90 {
		if !b.walkTo(r.gate, at) && tick%20 == 0 {
			s.count("no way to the gate of " + r.code)
		}
		return
	}
	if time.Since(b.asked) < 5*time.Second {
		return
	}
	uid := s.near(b.space, r.gate)
	if uid == 0 {
		s.count("no gate stands at " + r.code)
		return
	}
	b.asked = time.Now()
	b.portal(uid, 0)
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.turned++; r.turned > 24 && !r.in {
		s.say("turned away from %s", r.code)
		s.job.call = nil
	}
}
