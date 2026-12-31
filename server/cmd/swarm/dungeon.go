package main

// A party's way through an instance, `swarm dungeon`: ordinary characters form
// a party in front of a shared field's gate, walk to the instance's gate, and
// go from room to room as the instance's own triggers let them -- they talk to
// the NPCs a trigger waits for, kill what stands in their way, walk through
// the doors that open and use the portals that appear. No GM command is sent.
// What opened, what died and what was never reached is printed at the end.
//
// OURS: all of it. The map is the server's own navigation mesh (war_nav.go).

import (
	"bufio"
	"container/heap"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math"
	mrand "math/rand"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trigger"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

type dungeonConfig struct {
	world string // the instance's code
	line  int    // its line in the temple gate's list
	plus  int    // the bots' gear
	// resume leaves the characters where their last run left them and starts
	// at the last hall, for an instance that is still open.
	resume bool
	god    string // temple: whose reputation the quests win
	hold   string // the party that hands nothing in
	opened string // the party whose room is open already
}

// The way to the instance: the gate in the open world, the field it leads to
// and the field's gate with the list of instances.
const (
	fieldGate  = "GATE_EU_TO_JUPITER_FIELD"
	fieldWorld = "INS_JUPITER_FIELD"
	templeGate = "GATE_JUPITER_FIELD_TO_JUPITER"
)

const (
	nearSite  = 130.0 // so near a nest the party has seen its place
	siteQuiet = 4 * time.Second
	seeing    = 420.0
)

// raidSpace is one ground: a world's regions, or a dungeon.
type raidSpace struct {
	rid   int // the dungeon, 0 for open ground
	nav   *warNav
	doors []*warStruct
}

type raidMob struct {
	code   string
	space  *raidSpace
	at     warPoint
	hp     int32
	rarity int32
	seen   time.Time
}

type raidSite struct {
	code       string // temple: what it hatches
	hive, nest int64
	space      *raidSpace
	at         warPoint
	since      time.Time // somebody stands there and nothing lives near
	done       bool
}

type raidPortal struct {
	uid   uint32
	space *raidSpace
	at    warPoint
	to    *raidSpace // known once somebody went through
	out   bool       // the instance's own gate, which leads out
}

type raidNPC struct {
	code  string
	uid   uint32
	space *raidSpace
	at    warPoint
	asked bool
}

// raidCall is an NPC who comes when a door opens: the bots are told of it by a
// message, as a player is, and have to go and look.
type raidCall struct {
	code  string
	door  string
	space *raidSpace
	at    warPoint
	since time.Time // when the first stood at the place and saw nobody
	done  bool
}

type raid struct {
	cfg      config
	job      *jobSide // a side of the Job Temple, nil in an instance
	ref      *gameworld.Ref
	world    *gameworld.WorldRef
	field    *raidSpace
	open     *raidSpace // the instance's own ground
	halls    map[int]*raidSpace
	refs     map[uint32]string // the codes of the NPCs a trigger waits for
	password string
	bots     []*raidBot
	start    time.Time
	entered  time.Time

	mu      sync.Mutex
	inside  bool
	mobs    map[int64]*raidMob
	died    map[int64]bool
	sites   []*raidSite
	portals map[uint32]*raidPortal
	npcs    map[uint32]*raidNPC // by their object: two can have one name
	calls   []*raidCall
	doors   map[uint32]*warStruct
	kills   map[string]int
	counts  map[string]int
	notices map[string]bool
	goal    string
	hive    int64
	looks   int
	wakes   map[string]bool // the doors whose next hall fills when somebody comes in
	pass    *warStruct      // one of them, just opened
	past    warPoint        // the place behind it
	passBy  time.Time       // when to give it up
	idle    time.Time
	over    bool
}

type raidBot struct {
	jobErrand
	s     *raid
	p     *huntPlan
	id    int64
	c     *conn
	uid   uint32
	rnd   *mrand.Rand
	ready map[int64]time.Time

	mu      sync.Mutex
	space   *raidSpace
	fx, fy  int
	from    warPoint
	to      warPoint
	left    time.Time
	hp, max int32
	dead    time.Time
	drank   time.Time
	scroll  int // resurrection scrolls read
	turned  int // times the temple's gate did not let it in
	mana    time.Time
	buffed  time.Time
	enter   time.Time
	joined  bool
	last    uint32 // the portal it used last
	act     string // what it is at, for the half minute's line
	dry     bool   // a skill was refused for want of mana
	short   bool   // the last blow was refused: too far
	foe     int64
	met     map[int64]time.Time // since when it fights each foe
	foeHP   int32
	since   time.Time           // the foe has lost nothing since
	leave   map[int64]time.Time // foes left alone until then
	kind    []byte
	group   []byte
	gateAt  time.Time // when it came to the temple's gate
}

func (s *raid) count(k string) {
	s.mu.Lock()
	s.counts[k]++
	s.mu.Unlock()
}

func (s *raid) say(f string, a ...any) {
	who := ""
	if s.job != nil {
		who = s.job.name + ": "
	}
	log.Printf("%6s  "+who+f, append([]any{time.Since(s.start).Round(time.Second)}, a...)...)
}

// pointIn is a region's place in its space's coordinates.
func (s *raid) pointIn(inside bool, region int, x, y, z float64) (*raidSpace, warPoint) {
	if worldmap.IsDungeonRegion(region) {
		return s.halls[worldmap.DungeonRID(region)], warPoint{x, y, z}
	}
	if inside {
		return s.open, worldOf(region, x, y, z)
	}
	return s.field, worldOf(region, x, y, z)
}

func newRaidNav(mesh *navmesh.World, rid int, regions []uint16, seeds []warPoint, doors []*warStruct) *raidSpace {
	sp := &raidSpace{rid: rid, doors: doors}
	var d *navmesh.DungeonGraph
	if rid != 0 {
		if d = mesh.Dungeon(rid); d == nil {
			return sp
		}
	}
	// Corridors lie wall to wall, near is not there; and a door's own point can
	// be high over its threshold.
	sp.nav = newNavIn(mesh, d, regions, seeds, doors, 2*warStep, 150)
	return sp
}

// away is how far every node is from p by the open ways.
func (n *warNav) away(p warPoint) []float32 {
	type item = struct {
		id   int32
		cost float32
	}
	dist := make([]float32, len(n.nodes))
	for i := range dist {
		dist[i] = math.MaxFloat32
	}
	q := &warQueue{}
	for _, id := range n.around(p, 2) {
		dist[id] = float32(n.nodes[id].flat(p))
		heap.Push(q, item{id, dist[id]})
	}
	for q.Len() > 0 {
		it := heap.Pop(q).(item)
		if it.cost > dist[it.id] {
			continue
		}
		for _, e := range n.edges[it.id] {
			if e.gate >= 0 && !n.gates[e.gate].Broken {
				continue
			}
			if c := it.cost + e.cost; c < dist[e.to] {
				dist[e.to] = c
				heap.Push(q, item{e.to, c})
			}
		}
	}
	return dist
}

// around is the nodes within r cells of p and on its floor.
func (n *warNav) around(p warPoint, r int) (out []int32) {
	c := cellOf(p)
	for dx := -r; dx <= r; dx++ {
		for dz := -r; dz <= r; dz++ {
			for _, id := range n.cells[[2]int{c[0] + dx, c[1] + dz}] {
				if math.Abs(n.nodes[id].Y-p.Y) < 90 {
					out = append(out, id)
				}
			}
		}
	}
	return out
}

// farTo is the way's length to at in an away table.
func (n *warNav) farTo(dist []float32, at warPoint) float64 {
	best := math.MaxFloat64
	for _, id := range n.around(at, 2) {
		if dist[id] < math.MaxFloat32 {
			best = math.Min(best, float64(dist[id])+n.nodes[id].flat(at))
		}
	}
	return best
}

func (b *raidBot) here() warPoint {
	d := b.from.flat(b.to)
	if d == 0 {
		return b.to
	}
	t := math.Min(1, time.Since(b.left).Seconds()*warRun/d)
	return warPoint{b.from.X + (b.to.X-b.from.X)*t, b.from.Y + (b.to.Y-b.from.Y)*t, b.from.Z + (b.to.Z-b.from.Z)*t}
}

// framed is a point of the bot's zone frame, as the monsters' messages give it.
func (b *raidBot) framed(x, y, z float64) warPoint {
	if b.space != nil && b.space.rid != 0 {
		x, y, z = worldmap.WorldToDungeon(x, y, z)
		return warPoint{x, y, z}
	}
	rx, ry, lx, lz := worldmap.FromWorld(x, z, b.fx, b.fy)
	return worldOf(worldmap.RegionID(rx, ry), lx, y, lz)
}

func (b *raidBot) place(frame, zone string, x, y, z float32) {
	s := b.s
	rid, dungeon := worldmap.ParseDungeonZone(zone)
	fx, fy, ok := parseFrame(frame)
	if !ok && !dungeon {
		if fx, fy, ok = worldmap.BucketFrame(zone); !ok {
			s.count("no frame for " + zone)
			return
		}
	}
	b.mu.Lock()
	was := b.space
	b.fx, b.fy = fx, fy
	switch {
	case dungeon:
		b.space = s.halls[rid]
	case b.joined:
		b.space = s.open
	default:
		b.space = s.field
	}
	p := b.framed(float64(x), float64(y), float64(z))
	b.from, b.to, b.dead, b.enter = p, p, time.Time{}, time.Now()
	last, now := b.last, b.space
	b.last = 0
	b.mu.Unlock()
	s.mu.Lock()
	if g := s.portals[last]; g != nil && g.to == nil && now != nil {
		g.to = now
	}
	s.mu.Unlock()
	if was != now && now != nil {
		s.say("%s is in %s at %.0f, %.0f, %.0f", b.p.Name, now.name(), p.X, p.Y, p.Z)
	}
	_ = b.c.send(session.OpMonsterList, []byte{session.MonsterListFlagPaged})
}

func (sp *raidSpace) name() string {
	if sp == nil {
		return "nowhere"
	}
	if sp.rid != 0 {
		return fmt.Sprintf("dungeon %#x", sp.rid)
	}
	return "open ground"
}

func (b *raidBot) connect(ctx context.Context) (done chan struct{}, err error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	nc, err := d.DialContext(ctx, "tcp", b.s.cfg.addr)
	if err != nil {
		return nil, err
	}
	b.c = &conn{c: nc, r: bufio.NewReaderSize(nc, 64<<10), st: &stats{}}
	b.c.side, b.c.sideKeep = b.frame, func(uint16) bool { return true }
	if err := login(b.c, b.p.Name, b.s.password); err != nil {
		nc.Close()
		return nil, err
	}
	er, uid, err := startWorld(b.c, b.p.Name)
	if err != nil {
		nc.Close()
		return nil, err
	}
	b.uid, b.hp, b.max = uid, er.HP, er.MaxHP
	b.place(er.FrameRegion, er.Zone, er.X, er.Y, er.Z)
	done = make(chan struct{})
	go func() {
		defer close(done)
		defer nc.Close()
		for {
			op, data, err := b.c.next(nil)
			if err != nil {
				if ctx.Err() == nil {
					b.s.count("connection ended: " + err.Error())
				}
				return
			}
			b.frame(op, data)
		}
	}()
	return done, nil
}

// structure reads a gate's or a door's spawn record (gameworld.StructureRecord).
func (b *raidBot) structure(d []byte) bool {
	if len(d) != 37 && len(d) != 42 {
		return false
	}
	f := func(i int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(d[i:]))) }
	uid, region := binary.LittleEndian.Uint32(d[4:]), int(binary.LittleEndian.Uint16(d[8:]))
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(d) == 42 {
		key := int(binary.LittleEndian.Uint32(d[36:]))
		for name, z := range s.ref.EventZones {
			if z.ID == key {
				for _, sp := range s.halls {
					s.bindDoor(uid, name, sp, d[25] == 1)
				}
				s.bindDoor(uid, name, s.open, d[25] == 1)
			}
		}
		return true
	}
	if s.portals[uid] == nil {
		sp, at := s.pointIn(s.inside && b.joined, region, f(10), f(14), f(18))
		g := &raidPortal{uid: uid, space: sp, at: at}
		if s.inside && b.joined {
			for _, fg := range s.ref.FixedGates {
				if fg.World == s.world.ID {
					if fsp, fat := s.pointIn(true, int(fg.At.Region), fg.At.X, fg.At.Y, fg.At.Z); fsp == sp && fat.flat(at) < 30 {
						g.out = true
					}
				}
			}
			if !g.out {
				s.say("a portal stands in %s at %.0f, %.0f, %.0f", sp.name(), at.X, at.Y, at.Z)
			}
		}
		s.portals[uid] = g
		s.idle = time.Now()
	}
	return true
}

func (s *raid) bindDoor(uid uint32, name string, sp *raidSpace, open bool) {
	if sp == nil {
		return
	}
	for _, d := range sp.doors {
		if d.Name == name {
			s.doors[uid] = d
			if d.Broken != open || d.UID == 0 {
				s.say("the door %s is seen %s", name, map[bool]string{true: "open", false: "shut"}[open])
				if open && s.wakes[name] {
					s.pass, s.past, s.passBy = d, warPoint{}, time.Now().Add(3*time.Minute)
				}
			}
			sp.nav.mu.Lock()
			d.UID, d.Broken = uid, open
			sp.nav.mu.Unlock()
		}
	}
}

func (b *raidBot) sawMob(m *session.MonsterSnapshot) {
	b.mu.Lock()
	at, sp := b.framed(float64(m.X), float64(m.Y), float64(m.Z)), b.space
	b.mu.Unlock()
	b.s.mu.Lock()
	if !b.s.died[m.ID] {
		b.s.mobs[m.ID] = &raidMob{code: m.CodeName, space: sp, at: at, hp: m.HP, rarity: m.Rarity, seen: time.Now()}
	}
	b.s.mu.Unlock()
}

func (b *raidBot) sawNPC(r npcspawn.Decoded) {
	s := b.s
	s.mu.Lock()
	defer s.mu.Unlock()
	code := s.refs[r.RefID]
	if code == "" || !b.joined && s.job == nil || s.npcs[r.UID] != nil {
		return
	}
	sp, at := s.pointIn(true, int(r.Region), float64(r.X), float64(r.Y), float64(r.Z))
	s.npcs[r.UID] = &raidNPC{code: code, uid: r.UID, space: sp, at: at}
	s.idle = time.Now()
	s.say("%s stands in %s at %.0f, %.0f, %.0f", code, sp.name(), at.X, at.Y, at.Z)
}

func (b *raidBot) frame(op uint16, d []byte) {
	s := b.s
	if s.job != nil && b.jobFrame(op, d) {
		return
	}
	switch op {
	case npcspawn.OpSingleSpawn:
		if b.structure(d) {
			return
		}
		if len(d) > 1 {
			if r, _, err := npcspawn.DecodeRecord(d); err == nil {
				b.sawNPC(r)
			}
		}
	case npcspawn.OpGroupBegin:
		b.kind, b.group = append([]byte(nil), d...), nil
	case npcspawn.OpGroupData:
		b.group = append(b.group, d...)
	case npcspawn.OpGroupEnd:
		if len(b.kind) != 3 || b.kind[0] != npcspawn.GroupSpawn {
			return
		}
		body := b.group
		for i := 0; i < int(b.kind[1])|int(b.kind[2])<<8; i++ {
			if _, rest, err := pcspawn.Decode(body, nil); err == nil {
				body = rest
				continue
			}
			r, rest, err := npcspawn.DecodeRecord(body)
			if err != nil {
				return
			}
			b.sawNPC(r)
			body = rest
		}
	case proto.OpMovementResponse:
		e, ok := session.DecodeMoveEcho(d)
		if !ok || e.UID != b.uid || e.Move == nil || e.Move.Kind == proto.MovementKindHeading {
			return
		}
		to := warPoint{float64(e.Move.X), float64(e.Move.Y), float64(e.Move.Z)}
		if e.Move.Region&proto.MovementRegionWorldBit == 0 {
			to = worldOf(int(e.Move.Region), float64(e.Move.LocalX), float64(e.Move.LocalY), float64(e.Move.LocalZ))
		}
		b.mu.Lock()
		b.from, b.to, b.left = b.here(), to, time.Now()
		b.mu.Unlock()
	case opMoveStop:
		if m, ok := session.DecodeMoveStop(d); ok && m.UID == b.uid {
			at := warPoint{float64(m.X), float64(m.Y), float64(m.Z)}
			if !worldmap.IsDungeonRegion(int(m.Region)) {
				at = worldOf(int(m.Region), at.X, at.Y, at.Z)
			}
			b.mu.Lock()
			b.from, b.to = at, at
			b.mu.Unlock()
		}
	case session.OpChangeZoneResult:
		r, err := session.DecodeChangeZoneResult(d)
		if err != nil || !r.OK {
			s.count("zone change refused")
			return
		}
		b.place(r.FrameRegion, r.Zone, r.X, r.Y, r.Z)
		_ = b.c.send(session.OpReadyToPlay, nil)
	case proto.OpTeleportUseAck:
		if len(d) >= 3 && d[0] == 2 && binary.LittleEndian.Uint16(d[1:]) != 1 {
			s.count(fmt.Sprintf("portal refused %#x", binary.LittleEndian.Uint16(d[1:])))
			b.mu.Lock()
			b.last = 0
			b.mu.Unlock()
		}
	case session.OpMonsterListResult:
		if r, err := session.DecodeMonsterListResult(d); err == nil {
			for i := range r.Monsters {
				b.sawMob(&r.Monsters[i])
			}
		}
	case session.OpMonsterSpawned:
		if r, err := session.DecodeMonsterSpawned(d); err == nil {
			b.sawMob(&r.Monster)
		}
	case session.OpMonsterMoved:
		if r, err := session.DecodeMonsterMoved(d); err == nil {
			b.mu.Lock()
			at, sp := b.framed(float64(r.DestX), 0, float64(r.DestZ)), b.space
			b.mu.Unlock()
			s.mu.Lock()
			if m := s.mobs[r.MonsterID]; m != nil && m.space == sp {
				at.Y = m.at.Y
				m.at, m.seen = at, time.Now()
			}
			s.mu.Unlock()
		}
	case session.OpMonsterDamaged:
		if r, err := session.DecodeMonsterDamaged(d); err == nil {
			s.mu.Lock()
			if m := s.mobs[r.MonsterID]; m != nil {
				m.hp, m.seen = r.RemainingHP, time.Now()
			}
			s.mu.Unlock()
		}
	case session.OpMonsterDied:
		if r, err := session.DecodeMonsterDied(d); err == nil {
			s.mu.Lock()
			if m := s.mobs[r.MonsterID]; m != nil && !s.died[r.MonsterID] {
				s.died[r.MonsterID] = true
				s.kills[m.code]++
				s.idle = time.Now()
				if m.rarity == 3 || m.rarity == 8 {
					s.say("%s is dead", m.code)
				}
			}
			delete(s.mobs, r.MonsterID)
			s.mu.Unlock()
		}
	case session.OpMonsterAttacked:
		if r, err := session.DecodeMonsterAttacked(d); err == nil && r.TargetCharacterID == b.id {
			b.mu.Lock()
			b.hp = r.TargetHP
			b.mu.Unlock()
		}
	case session.OpUseItemResult:
		if r, err := session.DecodeUseItemResult(d); err == nil && r.Error == "" {
			b.mu.Lock()
			if r.MaxHP > 0 {
				b.hp, b.max = r.HP, r.MaxHP
			}
			b.mu.Unlock()
		} else if err == nil {
			s.count("item refused: " + r.Error)
		}
	case session.OpStateChange:
		sc, ok := session.DecodeStateChange(d)
		if !ok || sc.Kind != session.StateKindLife || sc.ObjectID != b.uid {
			return
		}
		b.mu.Lock()
		if b.dead = (time.Time{}); sc.Value == session.LifeValueDead {
			b.dead = time.Now()
			b.from, b.to = b.here(), b.here()
		} else {
			b.hp = b.max
		}
		b.mu.Unlock()
		if sc.Value == session.LifeValueDead {
			s.count("deaths") // the raid's lock comes before a bot's, never inside it
		}
	case session.OpAttackResult:
		if r, err := session.DecodeAttackResult(d); err == nil && r.Error != "" {
			s.count("blow refused: " + r.Error)
			b.mu.Lock()
			b.dry = b.dry || strings.Contains(r.Error, "mana")
			b.short = b.short || strings.Contains(r.Error, "too far")
			b.mu.Unlock()
			if strings.Contains(r.Error, "no such monster") || r.Error == "target not found" { // it died out of sight
				s.mu.Lock()
				delete(s.mobs, r.MonsterID)
				s.mu.Unlock()
			}
		} else if err == nil {
			s.count("blows")
		}
	case proto.OpEventZoneState:
		if len(d) == 6 {
			s.mu.Lock()
			if g := s.doors[binary.LittleEndian.Uint32(d)]; g != nil && g.Broken != (d[5] == 1) {
				for _, sp := range append([]*raidSpace{s.open}, s.hallList()...) {
					for _, x := range sp.doors {
						if x == g {
							sp.nav.mu.Lock()
							g.Broken = d[5] == 1
							sp.nav.mu.Unlock()
							s.say("the door %s is %s", g.Name, map[bool]string{true: "open", false: "shut"}[g.Broken])
							s.idle = time.Now()
							if g.Broken {
								s.lookAgain()
								if s.wakes[g.Name] {
									s.pass, s.past, s.passBy = g, warPoint{}, time.Now().Add(3*time.Minute)
								}
							}
						}
					}
				}
			}
			s.mu.Unlock()
		}
	case session.OpUniqueNotice:
		if len(d) >= 5 && binary.LittleEndian.Uint16(d) == proto.NoticeWordTriggerMessage && len(d) >= 5+int(binary.LittleEndian.Uint16(d[3:])) {
			key := string(d[5 : 5+int(binary.LittleEndian.Uint16(d[3:]))])
			s.mu.Lock()
			if !s.notices[key] {
				s.notices[key] = true
				s.say("message %s", key)
			}
			s.mu.Unlock()
		}
	case party.OpInvitation:
		_ = b.c.send(party.OpInvitation, party.EncodeAnswerYes())
		s.count("party invitations accepted")
	}
}

func (s *raid) hallList() (out []*raidSpace) {
	for _, sp := range s.halls {
		if sp.nav != nil {
			out = append(out, sp)
		}
	}
	return out
}

func (b *raidBot) click(p warPoint) {
	m := &proto.Movement{Kind: 1}
	if b.space.rid != 0 {
		m.Region, m.X, m.Y, m.Z = uint16(b.space.rid), int32(math.Round(p.X)), int32(math.Round(p.Y)), int32(math.Round(p.Z))
	} else {
		rx, ry, lx, lz := worldmap.FromWorld(p.X, p.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
		m.Region, m.LocalX, m.LocalY, m.LocalZ = uint16(worldmap.RegionID(rx, ry)), int16(lx), int16(p.Y), int16(lz)
	}
	_ = b.c.send(proto.OpMovementRequest, m.Encode())
}

func (b *raidBot) doing(what string) {
	b.mu.Lock()
	b.act = what
	b.mu.Unlock()
}

// walkTo takes the bot toward at; false when no way is open.
func (b *raidBot) walkTo(at, p warPoint) bool {
	n := b.space.nav
	if p.flat(at) < closeBy {
		if _, open := n.walk(p, at); open && n.gateOn(p, at) < 0 {
			b.click(at)
			return true
		}
	}
	c := cellOf(at)
	to, gate, ok := n.step(fmt.Sprintf("%d,%d,%.0f", c[0], c[1], at.Y/warLevel), p, at, true)
	b.doing(fmt.Sprintf("to %.0f,%.0f by %.0f,%.0f,%.0f %v gate %v", at.X, at.Z, to.X, to.Y, to.Z, ok, gate != nil))
	if ok && to.flat(p) > 6 {
		b.click(to)
	}
	return ok
}

func (b *raidBot) use(slot int, it *huntItem) bool {
	if it == nil || slot < 0 {
		return false
	}
	_ = b.c.send(session.OpUseItem, (&session.UseItemRequest{CharacterName: b.p.Name, InventorySlot: int32(slot)}).Encode())
	return true
}

// nextScroll goes round the piles of resurrection scrolls: one that is used up
// holds nobody back for long.
func (b *raidBot) nextScroll() int {
	var at []int
	for _, r := range b.p.Bag {
		if b.p.Resurrect != nil && r.Item != nil && r.Item.ID == b.p.Resurrect.ID {
			at = append(at, r.Slot)
		}
	}
	if len(at) == 0 {
		return b.slotOf(b.p.Resurrect)
	}
	b.scroll++
	return at[b.scroll%len(at)]
}

func (b *raidBot) slotOf(it *huntItem) int {
	for _, r := range b.p.Bag {
		if it != nil && r.Item != nil && r.Item.ID == it.ID {
			return r.Slot
		}
	}
	return -1
}

func (b *raidBot) ranged() bool {
	return b.p.Build.Weapon == weaponBow || b.p.Build.Weapon == weaponCrossbow || b.p.Build.Weapon == weaponStaff
}

// live reports whether the bot can act, and does what keeps it alive.
func (b *raidBot) live() bool {
	now := time.Now()
	b.mu.Lock()
	dead, hp, most, since, dry := b.dead, b.hp, b.max, now.Sub(b.enter), b.dry
	b.mu.Unlock()
	if !dead.IsZero() {
		if now.Sub(dead) > 4*time.Second && now.Sub(b.drank) > 3*time.Second {
			b.drank = now
			b.use(b.nextScroll(), b.p.Resurrect)
			b.s.count("resurrection scrolls read")
		}
		return false
	}
	if since < 3*time.Second {
		return false
	}
	if hp < most*70/100 && now.Sub(b.drank) > 1600*time.Millisecond {
		b.drank = now
		b.use(b.slotOf(b.p.Health), b.p.Health)
	}
	if every := 5 * time.Second; now.Sub(b.mana) > every || dry && now.Sub(b.mana) > 1600*time.Millisecond {
		b.mana = now
		b.use(b.slotOf(b.p.Mana), b.p.Mana)
		b.mu.Lock()
		b.dry = false
		b.mu.Unlock()
	}
	if now.Sub(b.buffed) > 100*time.Second && len(b.p.Buffs) > 0 {
		b.buffed = now
		go func() {
			for _, k := range b.p.Buffs {
				_ = b.c.send(session.OpUseSkill, (&session.UseSkillRequest{CharacterName: b.p.Name, SkillID: k.ID}).Encode())
				time.Sleep(1500 * time.Millisecond)
			}
		}()
	}
	return true
}

// fight attacks the nearest monster a way leads to; false with none near.
func (b *raidBot) fight(at warPoint, reach float64, near float64) bool {
	type foe struct {
		id int64
		m  raidMob
		d  float64
	}
	var foes []foe
	now := time.Now()
	b.mu.Lock()
	short := b.short
	b.short = false
	b.mu.Unlock()
	b.s.mu.Lock()
	// One that loses nothing for a while cannot be got at from here.
	if m := b.s.mobs[b.foe]; m != nil && m.hp == b.foeHP && now.Sub(b.since) > 7*time.Second && now.Sub(b.since) < 20*time.Second {
		b.leave[b.foe] = now.Add(25 * time.Second)
		b.s.counts["foes left alone, out of reach"]++
	}
	// On the road nobody waits for one that heals as fast as it is hurt.
	if at0, ok := b.met[b.foe]; ok && !b.joined && b.s.job == nil && now.Sub(at0) > 30*time.Second {
		b.leave[b.foe] = now.Add(5 * time.Minute)
		b.s.counts["foes left behind on the road"]++
		delete(b.met, b.foe)
	}
	for id, m := range b.s.mobs {
		if m.space != b.space || math.Abs(m.at.Y-at.Y) > 90 || now.Before(b.leave[id]) {
			continue
		}
		if d := m.at.flat(at); d < near {
			if b.want != nil && !b.want[m.code] {
				continue
			}
			// Eight on one: whom others have hurt goes first.
			if m.rarity != 3 && m.rarity != 8 && m.hp > 0 {
				d += float64(m.hp) / 1000
			}
			foes = append(foes, foe{id, *m, d})
		}
	}
	b.s.mu.Unlock()
	sort.Slice(foes, func(i, k int) bool { return foes[i].d < foes[k].d })
	for i, f := range foes {
		if i > 5 {
			break
		}
		if d := f.m.at.flat(at); d > reach || !b.sees(at, f.m.at) {
			if !b.walkTo(f.m.at, at) {
				continue
			}
			if d > reach+60 {
				return true
			}
		}
		if short {
			b.click(f.m.at)
		}
		b.s.mu.Lock()
		if f.id != b.foe || f.m.hp != b.foeHP || now.Sub(b.since) > 20*time.Second {
			b.foe, b.foeHP, b.since = f.id, f.m.hp, now
		}
		if _, ok := b.met[f.id]; !ok {
			b.met[f.id] = now
		}
		b.s.mu.Unlock()
		b.strike(f.id)
		return true
	}
	return false
}

func (b *raidBot) sees(p, q warPoint) bool {
	_, open := b.space.nav.walk(p, q)
	return open && b.space.nav.gateOn(p, q) < 0
}

func (b *raidBot) strike(target int64) {
	now := time.Now()
	b.s.mu.Lock()
	if m := b.s.mobs[target]; m != nil {
		b.doing(fmt.Sprintf("strikes %s at %.0f,%.0f,%.0f", m.code, m.at.X, m.at.Y, m.at.Z))
	}
	b.s.mu.Unlock()
	b.mu.Lock()
	dry := b.dry
	b.mu.Unlock()
	for _, k := range b.p.Attacks {
		if !dry && now.After(b.ready[k.ID]) {
			b.ready[k.ID] = now.Add(time.Duration((k.Reuse + 0.5) * float64(time.Second)))
			_ = b.c.send(session.OpUseSkill, (&session.UseSkillRequest{CharacterName: b.p.Name, SkillID: k.ID, TargetMonsterID: target}).Encode())
			b.s.count("skills cast")
			return
		}
	}
	_ = b.c.send(session.OpAttack, (&session.AttackRequest{CharacterName: b.p.Name, TargetMonsterID: target}).Encode())
}

func (b *raidBot) portal(uid uint32, line byte) {
	b.mu.Lock()
	b.last = uid
	b.mu.Unlock()
	_ = b.c.send(proto.OpTeleportUse, append(binary.LittleEndian.AppendUint32(nil, uid), 3, line))
	b.s.count("portals used")
}

// near is the portal within reach of at, not the instance's way out.
func (s *raid) near(sp *raidSpace, at warPoint) uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	for uid, g := range s.portals {
		if g.space == sp && g.at.flat(at) < 200 {
			return uid
		}
	}
	return 0
}

// think is one thought of a bot.
func (b *raidBot) think(tick int) {
	s := b.s
	if !b.live() {
		return
	}
	b.mu.Lock()
	at, sp := b.here(), b.space
	b.mu.Unlock()
	if s.job != nil && sp == s.field {
		b.outside(tick)
		return
	}
	if sp == nil || sp.nav == nil {
		s.count("a place without ground")
		return
	}
	reach := 18.0
	if b.ranged() {
		reach = 110
	}
	if s.job != nil {
		b.templar(tick, at, reach)
		return
	}
	if sp == s.field && !b.joined {
		b.toTemple(tick, at, reach)
		return
	}
	if b.fight(at, reach, seeing) {
		return
	}
	if lead := s.first(); b != lead {
		b.follow(tick, lead, at)
		return
	}
	b.explore(tick, at)
}

// first is who leads: the first of the party who stands.
func (s *raid) first() *raidBot {
	for _, o := range s.bots {
		o.mu.Lock()
		up := o.dead.IsZero()
		o.mu.Unlock()
		if up {
			return o
		}
	}
	return s.bots[0]
}

// follow keeps a bot by the first, through the portal it took.
func (b *raidBot) follow(tick int, lead *raidBot, at warPoint) {
	s, sp := b.s, b.space
	lead.mu.Lock()
	lat, lsp := lead.here(), lead.space
	lead.mu.Unlock()
	if lsp == sp {
		if lat.flat(at) > 60+float64(b.p.I)*8 && !b.walkTo(lat, at) && tick%20 == 0 {
			s.count("no way to the first of the party")
		}
		return
	}
	s.mu.Lock()
	var way *raidPortal
	for _, g := range s.portals {
		if g.space == sp && g.to == lsp && !g.out {
			way = g
		}
	}
	s.mu.Unlock()
	if way != nil {
		b.through(tick, way, at)
	}
}

func (b *raidBot) through(tick int, g *raidPortal, at warPoint) {
	if g.at.flat(at) < 80 {
		if tick%4 == 0 {
			b.portal(g.uid, 0)
		}
		return
	}
	b.walkTo(g.at, at)
}

// toTemple is the way from the open world to the instance's gate and in.
func (b *raidBot) toTemple(tick int, at warPoint, reach float64) {
	s := b.s
	in, temple := s.ref.FixedGateByCode(fieldGate), s.ref.FixedGateByCode(templeGate)
	start := worldOf(int(in.At.Region), in.At.X, in.At.Y, in.At.Z)
	goal := worldOf(int(temple.At.Region), temple.At.X, temple.At.Y, temple.At.Z)
	if at.flat(start) < 3000 {
		if uid := s.near(s.field, start); uid != 0 && tick%6 == 0 {
			if at.flat(start) < 100 {
				b.portal(uid, 0)
			} else {
				b.click(start)
			}
		}
		return
	}
	if b.fight(at, reach, 90) {
		return
	}
	if at.flat(goal) > 110 {
		if !b.walkTo(goal, at) && tick%20 == 0 {
			s.count("no way to the temple's gate")
			b.click(warPoint{at.X + b.rnd.Float64()*200 - 100, at.Y, at.Z + b.rnd.Float64()*200 - 100})
		}
		return
	}
	// The first goes in when all stand there or a minute has passed, the
	// others after it. An instance still open closes soon: no waiting for it.
	if b.gateAt.IsZero() {
		b.gateAt = time.Now()
	}
	if b.p.I == 0 && !s.cfg.dungeon.resume && time.Since(b.gateAt) < time.Minute {
		for _, o := range s.bots {
			o.mu.Lock()
			far := o.here().flat(goal) > 300
			o.mu.Unlock()
			if far {
				return
			}
		}
	} else if b.p.I != 0 {
		s.mu.Lock()
		inside := s.inside
		s.mu.Unlock()
		if !inside {
			return
		}
	}
	if uid := s.near(s.field, goal); uid != 0 && tick%8 == 0 {
		b.mu.Lock()
		b.joined = true // the next place is the instance's
		b.mu.Unlock()
		b.portal(uid, byte(s.cfg.dungeon.line))
		time.Sleep(3 * time.Second)
		b.mu.Lock()
		stayed := time.Since(b.enter) > 4*time.Second
		if stayed {
			b.joined = false
			b.turned++
		}
		turned := b.turned
		b.mu.Unlock()
		if turned == 5 {
			s.say("%s is turned away at the gate: the day's entries may be used up", b.p.Name)
		}
		if !stayed && b.p.I == 0 {
			s.mu.Lock()
			s.inside, s.entered, s.idle = true, time.Now(), time.Now()
			s.mu.Unlock()
			s.say("the party's first is in %s", s.world.Code)
		}
	}
}

// explore is the first's choice of where to go: an NPC a trigger waits for,
// else the nearest place not seen yet, else a portal nobody used.
func (b *raidBot) explore(tick int, at warPoint) {
	s, sp := b.s, b.space
	if tick%2 != 0 {
		return
	}
	// The others first: a leader who runs ahead dies alone.
	for _, o := range s.bots {
		o.mu.Lock()
		behind := o.joined && (o.space != sp || o.here().flat(at) > 350)
		o.mu.Unlock()
		s.mu.Lock()
		waited := time.Since(s.idle) > 90*time.Second
		s.mu.Unlock()
		if behind && !waited {
			return
		}
	}
	dist := sp.nav.away(at)
	s.mu.Lock()
	what, best := "", math.MaxFloat64
	var goal warPoint
	var hive int64
	var npc *raidNPC
	var gate *raidPortal
	if s.pass != nil {
		if s.past == (warPoint{}) {
			// Square to the door's line, on the side away from here.
			g := s.pass
			dx, dz := g.Line[3]-g.Line[1], g.Line[0]-g.Line[2]
			k := 130 / math.Hypot(dx, dz)
			if (at.X-g.At.X)*dx+(at.Z-g.At.Z)*dz > 0 {
				k = -k
			}
			s.past = warPoint{g.At.X + dx*k, at.Y, g.At.Z + dz*k}
			s.say("through the door %s to %.0f, %.0f", g.Name, s.past.X, s.past.Z)
		}
		if s.past.flat(at) < 60 || time.Now().After(s.passBy) {
			s.say("the door %s is behind the first: %v", s.pass.Name, s.past.flat(at) < 60)
			s.pass = nil
		} else {
			// By the door itself: another way round wakes nobody.
			mid, to := warPoint{s.pass.At.X, at.Y, s.pass.At.Z}, s.past
			if d := mid.flat(at); d > 45 && to.flat(at) > 125 {
				to = mid
			}
			s.goal = "the door"
			s.mu.Unlock()
			b.walkTo(to, at)
			return
		}
	}
	for _, n := range s.npcs {
		if n.space == sp && !n.asked {
			if d := sp.nav.farTo(dist, n.at); d < best {
				what, best, goal, npc = n.code, d, n.at, n
			}
		}
	}
	if npc == nil {
		for _, c := range s.calls {
			if c.done || c.space != sp || !sp.opened(c.door) {
				continue
			}
			if c.at.flat(at) < 40 {
				if c.since.IsZero() {
					c.since = time.Now()
				}
				if time.Since(c.since) > siteQuiet {
					s.say("%s is not at its place", c.code)
					c.done = true
				}
				continue
			}
			if d := sp.nav.farTo(dist, c.at); d < best {
				what, best, goal = c.code+"'s place", d, c.at
			}
		}
	}
	if npc == nil && what == "" {
		for _, x := range s.sites {
			if x.space != sp || x.done {
				continue
			}
			if x.at.flat(at) < nearSite && math.Abs(x.at.Y-at.Y) < 90 {
				if x.since.IsZero() {
					x.since = time.Now()
				}
				if time.Since(x.since) > siteQuiet {
					x.done = true
				}
				continue
			}
			// Hives go by their numbers, as the doors do: a hall can fill again
			// with a later one's.
			if d := sp.nav.farTo(dist, x.at); d < math.MaxFloat64 && (hive == 0 || x.hive < hive || x.hive == hive && d < best) {
				what, best, goal, hive = fmt.Sprintf("hive %d", x.hive), d, x.at, x.hive
			}
		}
		if what == "" {
			for _, g := range s.portals {
				if g.space == sp && !g.out && g.to == nil && sp.nav.farTo(dist, g.at) < math.MaxFloat64 {
					what, goal, gate = "the portal", g.at, g
				}
			}
		}
		if what == "" {
			// Back where something is left to see.
			for _, g := range s.portals {
				if g.space == sp && !g.out && g.to != nil && s.left(g.to) > 0 {
					what, goal, gate = "the portal back", g.at, g
				}
			}
		}
	}
	if hive != 0 {
		s.hive = hive
	}
	if what != s.goal {
		s.goal = what
		if what != "" {
			s.say("to %s at %.0f, %.0f, %.0f", what, goal.X, goal.Y, goal.Z)
		}
	}
	s.mu.Unlock()
	switch {
	case what == "":
		if s.quiet() > 60*time.Second {
			s.mu.Lock()
			if s.looks++; s.looks < 4 { // somebody wandered off
				s.say("nothing left to see: once more")
				s.idle = time.Now()
				s.lookAgain()
				s.mu.Unlock()
				return
			}
			s.over = true
			s.mu.Unlock()
		}
	case npc != nil && npc.at.flat(at) < 40:
		_ = b.c.send(npctalk.OpSelect, npctalk.EncodeEntity(npc.uid))
		s.mu.Lock()
		npc.asked = true
		for _, c := range s.calls {
			c.done = c.done || c.code == npc.code
		}
		s.mu.Unlock()
		s.say("%s is spoken to", npc.code)
	case gate != nil:
		b.through(tick, gate, at)
	default:
		b.walkTo(goal, at)
	}
}

// opened says whether the space's door of that name stands open.
func (sp *raidSpace) opened(name string) bool {
	for _, d := range sp.doors {
		if d.Name == name {
			return d.Broken
		}
	}
	return false
}

// lookAgain, with s.mu held, makes the places of the hives after the one in
// hand worth a visit again.
func (s *raid) lookAgain() {
	for _, x := range s.sites {
		x.done = x.hive < s.hive
		x.since = time.Time{}
	}
}

func (s *raid) left(sp *raidSpace) (n int) {
	for _, x := range s.sites {
		if x.space == sp && !x.done {
			n++
		}
	}
	return n
}

func (s *raid) quiet() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.idle)
}

func (b *raidBot) play(ctx context.Context) {
	time.Sleep(time.Duration(b.p.I) * 300 * time.Millisecond)
	done, err := b.connect(ctx)
	if err != nil {
		b.s.count("login: " + err.Error())
		return
	}
	defer func() { b.c.c.Close(); <-done }()
	time.Sleep(4 * time.Second)
	if b.p.I == 0 {
		for i, o := range b.s.bots[1:] {
			if i == 0 {
				_ = b.c.send(party.OpCreate, party.EncodeCreate(o.uid, party.FlagExpShare|party.FlagItemShare))
			} else {
				_ = b.c.send(party.OpInvite, party.EncodeTarget(o.uid))
			}
			time.Sleep(1200 * time.Millisecond)
		}
	} else {
		time.Sleep(time.Duration(len(b.s.bots)) * 1200 * time.Millisecond)
	}
	for tick := b.p.I; ; tick++ {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-time.After(350*time.Millisecond + time.Duration(b.rnd.Intn(150))*time.Millisecond):
		}
		b.s.mu.Lock()
		over := b.s.over
		b.s.mu.Unlock()
		if over {
			return
		}
		b.think(tick)
	}
}

func dungeonUp(cfg config) error {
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
	s := newRaid(cfg)
	if s.ref, err = gameworld.LoadDir(filepath.Join(dir, "gameworld")); err != nil {
		return err
	}
	if err := s.ground(dir); err != nil {
		return err
	}
	in := s.ref.FixedGateByCode(fieldGate).Arrival
	if err := s.recruit(ctx, db, trainSpot{Region: int(in.Region), X: in.X, Y: in.Y, Z: in.Z}, nil); err != nil {
		return err
	}
	s.run(ctx)
	return nil
}

func newRaid(cfg config) *raid {
	return &raid{cfg: cfg, halls: map[int]*raidSpace{}, refs: map[uint32]string{}, mobs: map[int64]*raidMob{}, died: map[int64]bool{},
		portals: map[uint32]*raidPortal{}, npcs: map[uint32]*raidNPC{}, doors: map[uint32]*warStruct{}, kills: map[string]int{},
		counts: map[string]int{}, notices: map[string]bool{}, wakes: map[string]bool{}, start: time.Now()}
}

// recruit makes the party's accounts and characters, standing at spot; dress
// may change a plan before it is written and add rows after.
func (s *raid) recruit(ctx context.Context, db *sql.DB, spot trainSpot, dress func(p *huntPlan, id int64) error) error {
	cfg := s.cfg
	d, err := loadServerData(cfg.hunt.data, false)
	if err != nil {
		return err
	}
	book, err := loadSkillBook(ctx, db)
	if err != nil {
		return err
	}
	items, err := loadHuntItems(ctx, db)
	if err != nil {
		return err
	}
	spot.Level, spot.Radius, spot.Cap = cfg.hunt.maxLevel, 50, 1<<20
	d.Spots = []*trainSpot{&spot}
	cfg.hunt.perSpot = 1 << 20
	plans, _, skipped := planHunt(cfg.seed, cfg.prefix, cfg.n, cfg.hunt.maxLevel, cfg.hunt.maxLevel, d, book, items, cfg.hunt)
	if len(plans) != cfg.n || cfg.n < 2 || cfg.n > 8 {
		return fmt.Errorf("%d bots planned (%d left out); a party is 2 to 8", len(plans), skipped)
	}
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	s.password = "sw-" + hex.EncodeToString(raw)
	if _, err := ensureAccounts(ctx, db, cfg.prefix, cfg.n, s.password); err != nil {
		return err
	}
	for _, p := range plans {
		for i := range p.Worn {
			p.Worn[i].Opt = max(p.Worn[i].Opt, cfg.dungeon.plus)
		}
		var zone, frame string
		var x, y, z float64
		was := db.QueryRowContext(ctx, `SELECT latest_zone, latest_frame, pos_x, pos_y, pos_z FROM characters WHERE name = $1 AND purged_at IS NULL`, p.Name).Scan(&zone, &frame, &x, &y, &z)
		id, err := seedHunter(ctx, db, cfg.prefix, p)
		if err != nil {
			return err
		}
		if cfg.dungeon.resume && was == nil && zone != "" {
			if _, err := db.ExecContext(ctx, `UPDATE characters SET latest_zone = $2, latest_frame = $3, pos_x = $4, pos_y = $5, pos_z = $6 WHERE id = $1`, id, zone, frame, x, y, z); err != nil {
				return err
			}
		}
		if dress != nil {
			if err := dress(p, id); err != nil {
				return err
			}
		}
		s.bots = append(s.bots, &raidBot{s: s, p: p, id: id, max: int32(character.MaxHPFor(p.Str, p.Level)), rnd: mrand.New(mrand.NewSource(cfg.seed + int64(p.I))), ready: map[int64]time.Time{}, leave: map[int64]time.Time{}, met: map[int64]time.Time{}})
		s.say("%s: level %d, weapon %d, %d attacks, %d buffs", p.Name, p.Level, p.Build.Weapon, len(p.Attacks), len(p.Buffs))
	}
	return nil
}

// run plays the party until it is over.
func (s *raid) run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, b := range s.bots {
		wg.Add(1)
		go func() { defer wg.Done(); b.play(ctx) }()
	}
	watch, end := context.WithCancel(ctx)
	go s.watch(watch)
	wg.Wait()
	end()
	s.report()
}

// ground builds the maps, the doors, the places to see and the NPCs to ask.
func (s *raid) ground(dir string) error {
	s.world = s.ref.WorldByCode(s.cfg.dungeon.world)
	field := s.ref.WorldByCode(fieldWorld)
	if s.world == nil || field == nil || s.ref.FixedGateByCode(fieldGate) == nil || s.ref.FixedGateByCode(templeGate) == nil {
		return errors.New("the data has no such instance, field or gates")
	}
	mesh, err := navmesh.Open(s.cfg.war.navDir(dir))
	if err != nil {
		return err
	}
	seeds := map[int][]warPoint{}
	add := func(p gameworld.StartPos) {
		if worldmap.IsDungeonRegion(int(p.Region)) {
			rid := worldmap.DungeonRID(int(p.Region))
			seeds[rid] = append(seeds[rid], warPoint{p.X, p.Y, p.Z})
		} else {
			seeds[0] = append(seeds[0], worldOf(int(p.Region), p.X, p.Y, p.Z))
		}
	}
	for _, p := range s.world.Starts {
		add(p)
	}
	doors := map[int][]*warStruct{}
	npcs := map[string]bool{}
	for _, t := range s.ref.Triggers.ForWorld(int(s.world.ID)) {
		for _, a := range t.Actions {
			if a.Kind == trigger.ActCreateTeleport {
				add(gameworld.StartPos{Region: uint16(a.Params.Int("NUM_INPUT_2")), X: a.Params.Float("FLOAT_INPUT_4"), Y: a.Params.Float("FLOAT_INPUT_5"), Z: a.Params.Float("FLOAT_INPUT_6")})
			}
			if a.Kind != trigger.ActSwitchEventZone {
				continue
			}
			name := a.Params.Get("EVENT_ZONE_SELECT")
			at, ok := s.ref.ZonePlaces[name]
			if !ok {
				s.say("the door %s has no place", name)
				continue
			}
			rid, p, yaw := 0, worldOf(int(at.Region), at.X, at.Y, at.Z), -at.Yaw // the world's z runs the other way
			if worldmap.IsDungeonRegion(int(at.Region)) {
				rid, p, yaw = worldmap.DungeonRID(int(at.Region)), warPoint{at.X, at.Y, at.Z}, at.Yaw+math.Pi/2
			}
			known := false
			for _, d := range doors[rid] {
				known = known || d.Name == name
			}
			if !known {
				dx, dz := 2*gateHalf*math.Cos(yaw), 2*gateHalf*math.Sin(yaw)
				doors[rid] = append(doors[rid], &warStruct{Kind: siege.Gate, Name: name, At: p, Line: [4]float64{p.X - dx, p.Z - dz, p.X + dx, p.Z + dz}})
			}
		}
		for _, c := range t.Conditions {
			if c.Kind == trigger.CondZoneIn {
				s.wakes[c.Params.Get("EVENT_ZONE_SELECT")] = true
			}
			if c.Kind == trigger.CondNPCCode {
				npcs[c.Params.Get("NPC_SELECT")] = true
				npcs[c.Params.Get("NPC_CODENAME")] = true
			}
		}
	}
	type load struct {
		code, door string
		region     int
		x, y, z    float64
	}
	var loads []load
	for _, t := range s.ref.Triggers.ForWorld(int(s.world.ID)) {
		door := ""
		for _, a := range t.Actions {
			if a.Kind == trigger.ActSwitchEventZone {
				door = a.Params.Get("EVENT_ZONE_SELECT")
			}
		}
		for _, a := range t.Actions {
			if code := a.Params.Get("NPC_SELECT"); a.Kind == trigger.ActNPCLoad && door != "" && npcs[code] {
				loads = append(loads, load{code, door, int(a.Params.Int("NUM_INPUT")), a.Params.Float("FLOAT_INPUT_1"), a.Params.Float("FLOAT_INPUT_2"), a.Params.Float("FLOAT_INPUT_3")})
			}
		}
	}
	table, err := npcspawn.LoadCSV(filepath.Join(dir, "npcs.csv"))
	if err != nil {
		return err
	}
	for id, r := range table {
		if npcs[r.Code] {
			s.refs[uint32(id)] = r.Code
		}
	}
	started := time.Now()
	s.open = &raidSpace{}
	if len(seeds[0]) > 0 {
		s.open = newRaidNav(mesh, 0, s.world.Regions, seeds[0], doors[0])
	}
	for _, r := range s.world.Regions {
		if worldmap.IsDungeonRegion(int(r)) {
			rid := worldmap.DungeonRID(int(r))
			s.halls[rid] = newRaidNav(mesh, rid, nil, seeds[rid], doors[rid])
		}
	}
	out := s.ref.FixedGateByCode("GATE_JUPITER_FIELD_TO_EU")
	fs := []warPoint{worldOf(int(field.Starts[0].Region), field.Starts[0].X, field.Starts[0].Y, field.Starts[0].Z)}
	if out != nil {
		fs = append(fs, worldOf(int(out.Arrival.Region), out.Arrival.X, out.Arrival.Y, out.Arrival.Z))
	}
	s.field = newRaidNav(mesh, 0, field.Regions, fs, nil)
	db, err := nest.LoadDir(filepath.Join(dir, "nestdb"))
	if err != nil {
		return err
	}
	for _, l := range loads {
		if sp, at := s.pointIn(true, l.region, l.x, l.y, l.z); sp != nil && sp.nav != nil {
			if len(sp.nav.around(at, 1)) == 0 { // a row's height can lie under the stairs
				best := math.MaxFloat64
				for _, p := range sp.nav.nodes {
					if d := p.flat(warPoint{X: at.X, Z: at.Z}); d < best && d < 200 {
						best, at.Y = d, p.Y
					}
				}
			}
			s.calls = append(s.calls, &raidCall{code: l.code, door: l.door, space: sp, at: at})
			s.say("%s comes to %.0f, %.0f, %.0f with the door %s", l.code, at.X, at.Y, at.Z, l.door)
		}
	}
	lost := 0
	for _, n := range db.Nests {
		h := db.Hives[n.HiveID]
		if h == nil || h.WorldID != int(s.world.ID) || h.HatchKind == 2 { // 2: an NPC
			continue
		}
		sp, at := s.pointIn(true, n.Region, n.X, n.Y, n.Z)
		if sp == nil || sp.nav == nil || len(sp.nav.around(at, 2)) == 0 {
			lost++
			continue
		}
		s.sites = append(s.sites, &raidSite{hive: n.HiveID, nest: n.ID, space: sp, at: at})
	}
	for _, sp := range append([]*raidSpace{s.open, s.field}, s.hallList()...) {
		if sp.nav != nil {
			s.say("%s: %d places, %d doors, %d nests", sp.name(), len(sp.nav.nodes), len(sp.doors), s.left(sp))
		}
	}
	if s.cfg.dungeon.resume { // the halls before the last are behind the party
		for _, x := range s.sites {
			if x.space == s.open {
				s.hive = max(s.hive, x.hive)
			}
		}
		s.lookAgain()
		for _, x := range s.sites {
			x.done = x.done && x.space == s.open
		}
		for _, d := range s.open.doors {
			d.Broken = true // till one is seen shut
		}
	}
	s.say("%s: %d NPCs to speak to, %d nests off the ground; read in %s", s.world.Code, len(s.refs), lost, time.Since(started).Round(time.Millisecond))
	return nil
}

// watch says every half a minute how it goes.
func (s *raid) watch(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		var where []string
		for _, b := range s.bots {
			b.mu.Lock()
			p := b.here()
			w := fmt.Sprintf("%.0f,%.0f,%.0f", p.X, p.Y, p.Z)
			if !b.dead.IsZero() {
				w = "dead"
			}
			w += fmt.Sprintf(" %d/%d %s", b.hp, b.max, b.act)
			b.act = ""
			b.mu.Unlock()
			where = append(where, w)
		}
		s.mu.Lock()
		kills, left := 0, 0
		for _, n := range s.kills {
			kills += n
		}
		for _, x := range s.sites {
			if !x.done {
				left++
			}
		}
		var boss string
		for _, m := range s.mobs {
			if m.rarity == 3 || m.rarity == 8 {
				boss += fmt.Sprintf(" %s %d", m.code, m.hp)
			}
		}
		s.say("%d killed, %d deaths, %d known alive, %d nests to see, goal %q%s%s", kills, s.counts["deaths"], len(s.mobs), left, s.goal, boss, "\n      "+strings.Join(where, "\n      "))
		s.mu.Unlock()
	}
}

func (s *raid) report() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inside {
		log.Printf("== %s, %s after the party went in", s.world.Code, time.Since(s.entered).Round(time.Second))
	} else {
		log.Printf("== %s was not reached", s.world.Code)
	}
	for _, sp := range append([]*raidSpace{s.open}, s.hallList()...) {
		for _, d := range sp.doors {
			log.Printf("door %-40s %s", d.Name, map[bool]string{true: "opened", false: "SHUT"}[d.Broken])
		}
	}
	hives := map[int64][2]int{}
	for _, x := range s.sites {
		h := hives[x.hive]
		h[1]++
		if x.done {
			h[0]++
		}
		hives[x.hive] = h
	}
	list := func(m map[string]int) {
		var keys []string
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			log.Printf("  %6d  %s", m[k], k)
		}
	}
	for h, n := range hives {
		if n[0] < n[1] {
			log.Printf("hive %d: %d of %d nests seen", h, n[0], n[1])
		}
	}
	log.Printf("killed:")
	list(s.kills)
	log.Printf("counted:")
	list(s.counts)
	alive := map[string]int{}
	for _, m := range s.mobs {
		alive[m.code]++
	}
	log.Printf("known alive at the end:")
	list(alive)
}
