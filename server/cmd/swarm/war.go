package main

// The fortress war, `swarm war`: full guilds of ordinary characters fight one
// fortress's war on a test server. Their masters sign up with the official,
// everybody enters through the gates in the field, breaks what is shut, takes
// the towers and the heart, fights whoever is not of the own guild or union,
// lies down, comes back. No GM command is sent. What the server told them is
// counted and printed at the end. `swarm down` removes the bots.
//
// OURS: all of it. The server must run with -fortress-times such that the
// sign-up is open when this starts and the war begins some minutes later.

import (
	"bufio"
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
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/spawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

type warConfig struct {
	fortress int64
	guilds   int
	union    bool // the last guild is in the first one's union
	maxTime  time.Duration
	strong   int  // the guild that gets more bots than the others, -1: none
	fullBags bool // every second bot has no room for a reward
	mesh     string
	join     string // a character of somebody's, put into the first guild
}

func (w warConfig) navDir(data string) string {
	if w.mesh != "" {
		return w.mesh
	}
	return filepath.Join(data, "navmesh")
}

type warSim struct {
	cfg      config
	db       *sql.DB
	fort     siege.Def
	nav      *warNav
	structs  map[uint32]*warStruct
	heart    *warStruct
	inner    []teleport.Point
	outer    []teleport.Point
	official struct {
		ref uint32
		at  spot
	}
	guildIDs []int64
	password string
	warOn    atomic.Bool
	over     atomic.Bool
	holder   atomic.Int64
	mu       sync.Mutex
	counts   map[string]int
	bots     []*warBot
}

func (s *warSim) count(k string) {
	s.mu.Lock()
	s.counts[k]++
	s.mu.Unlock()
}

type warFoe struct {
	at    warPoint
	guild int64
	dead  bool
}

type warBot struct {
	s      *warSim
	p      *huntPlan
	guild  int
	n      int // its number in the guild
	id     int64
	master bool
	c      *conn
	uid    uint32
	mu     sync.Mutex
	from   warPoint
	to     warPoint
	left   time.Time
	dead   time.Time
	foes   map[uint32]*warFoe
	group  []byte
	kind   []byte
	npcs   map[uint32]uint32 // ref -> uid
	reply  chan []byte
	rnd    *mrand.Rand
	ready  map[int64]time.Time
	exp    int64
	kills  uint32
	deaths uint32
	stuck  int
	enter  time.Time
	hit    time.Time
	struck uint32
}

func worldOf(region int, x, y, z float64) warPoint {
	rx, ry := worldmap.RegionXY(region)
	wx, wz := worldmap.ToWorld(rx, ry, x, z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
	return warPoint{wx, y, wz}
}

const warRun = 50.0

// here is where the bot stands by now.
func (b *warBot) here() warPoint {
	d := b.from.flat(b.to)
	if d == 0 {
		return b.to
	}
	t := math.Min(1, time.Since(b.left).Seconds()*warRun/d)
	return warPoint{b.from.X + (b.to.X-b.from.X)*t, b.from.Y + (b.to.Y-b.from.Y)*t, b.from.Z + (b.to.Z-b.from.Z)*t}
}

func (b *warBot) place(frame, zone string, x, y, z float32) {
	fx, fy, ok := parseFrame(frame)
	if !ok {
		if fx, fy, ok = worldmap.BucketFrame(zone); !ok {
			b.s.count("no frame for " + zone)
			return
		}
	}
	rx, ry, lx, lz := worldmap.FromWorld(float64(x), float64(z), fx, fy)
	p := worldOf(worldmap.RegionID(rx, ry), lx, float64(y), lz)
	b.mu.Lock()
	b.from, b.to, b.dead, b.foes, b.stuck = p, p, time.Time{}, map[uint32]*warFoe{}, 0
	b.enter = time.Now()
	b.mu.Unlock()
}

// connect logs the bot in and starts its reader; done closes with it.
func (b *warBot) connect(ctx context.Context) (done chan struct{}, err error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	nc, err := d.DialContext(ctx, "tcp", b.s.cfg.addr)
	if err != nil {
		return nil, err
	}
	b.c = &conn{c: nc, r: bufio.NewReaderSize(nc, 64<<10), st: &stats{}}
	b.npcs = map[uint32]uint32{}
	b.foes = map[uint32]*warFoe{}
	b.c.side, b.c.sideKeep = b.frame, func(op uint16) bool { return true }
	if err := login(b.c, b.p.Name, b.s.password); err != nil {
		nc.Close()
		return nil, err
	}
	er, uid, err := startWorld(b.c, b.p.Name)
	if err != nil {
		nc.Close()
		return nil, err
	}
	b.uid = uid
	b.place(er.FrameRegion, er.Zone, er.X, er.Y, er.Z)
	done = make(chan struct{})
	go func() {
		defer close(done)
		defer nc.Close()
		for {
			op, data, err := b.c.next(nil)
			if err != nil {
				if ctx.Err() == nil && !b.s.over.Load() {
					b.s.count("connection ended: " + err.Error())
				}
				return
			}
			b.frame(op, data)
		}
	}()
	return done, nil
}

func (b *warBot) saw(r pcspawn.Record) {
	f := &warFoe{at: worldOf(int(r.Region), float64(r.X), float64(r.Y), float64(r.Z)), guild: int64(r.GuildID), dead: r.Life == session.LifeValueDead}
	b.mu.Lock()
	b.foes[r.UID] = f
	b.mu.Unlock()
}

func (b *warBot) frame(op uint16, d []byte) {
	switch op {
	case npcspawn.OpSingleSpawn:
		if r, _, err := pcspawn.Decode(d, nil); err == nil {
			b.saw(r)
		}
	case npcspawn.OpGroupBegin:
		b.kind, b.group = append([]byte(nil), d...), nil
	case npcspawn.OpGroupData:
		b.group = append(b.group, d...)
	case npcspawn.OpGroupEnd:
		b.endGroup()
	case npcspawn.OpSingleDespawn:
		if len(d) >= 4 {
			b.mu.Lock()
			delete(b.foes, binary.LittleEndian.Uint32(d))
			b.mu.Unlock()
		}
	case proto.OpMovementResponse:
		e, ok := session.DecodeMoveEcho(d)
		if !ok || e.Move == nil || e.Move.Kind == proto.MovementKindHeading {
			return
		}
		to := worldOf(int(e.Move.Region), float64(e.Move.LocalX), float64(e.Move.LocalY), float64(e.Move.LocalZ))
		b.mu.Lock()
		if e.UID == b.uid {
			b.from, b.to, b.left = b.here(), to, time.Now()
		} else if f := b.foes[e.UID]; f != nil {
			f.at = to
		}
		b.mu.Unlock()
	case opMoveStop:
		if m, ok := session.DecodeMoveStop(d); ok {
			at := worldOf(int(m.Region), float64(m.X), float64(m.Y), float64(m.Z))
			b.mu.Lock()
			if m.UID == b.uid {
				b.from, b.to = at, at
			} else if f := b.foes[m.UID]; f != nil {
				f.at = at
			}
			b.mu.Unlock()
		}
	case session.OpChangeZoneResult:
		r, err := session.DecodeChangeZoneResult(d)
		if err != nil || !r.OK {
			b.s.count("zone change refused")
			return
		}
		b.place(r.FrameRegion, r.Zone, r.X, r.Y, r.Z)
		_ = b.c.send(session.OpReadyToPlay, nil)
	case session.OpTeleportResult:
		if r, err := session.DecodeTeleportResult(d); err == nil && !r.OK {
			b.s.count(fmt.Sprintf("gate refused %#x %s", r.Code, r.Reason))
		} else if err == nil {
			b.s.count("gate passed")
		}
	case session.OpReviveResult:
		if r, err := session.DecodeReviveResult(d); err == nil && r.Error != "" {
			b.s.count("revive refused: " + r.Error)
		} else {
			b.s.count("revived")
			b.mu.Lock()
			b.dead = time.Time{}
			b.mu.Unlock()
		}
	case session.OpStateChange:
		sc, ok := session.DecodeStateChange(d)
		if !ok || sc.Kind != session.StateKindLife {
			return
		}
		b.mu.Lock()
		if sc.ObjectID == b.uid {
			if b.dead = (time.Time{}); sc.Value == session.LifeValueDead {
				b.dead = time.Now()
				b.from, b.to = b.here(), b.here()
				b.s.count("deaths seen by the dead")
			}
		} else if f := b.foes[sc.ObjectID]; f != nil {
			f.dead = sc.Value == session.LifeValueDead
		}
		b.mu.Unlock()
	case session.OpAttackResult:
		if r, err := session.DecodeAttackResult(d); err == nil {
			b.attacked(r)
		}
	case charmsg.OpExpGain:
		if g, err := charmsg.DecodeExpGain(d); err == nil {
			b.exp += g.SkillExp
			b.s.count("skill experience paid")
		}
	case party.OpInvitation:
		_ = b.c.send(party.OpInvitation, party.EncodeAnswerYes())
		b.s.count("party invitations accepted")
	case siege.OpInfo:
		b.news(d)
	case siege.ResponseOpcode:
		select {
		case b.reply <- append([]byte(nil), d...):
		default:
		}
	}
}

func (b *warBot) endGroup() {
	if len(b.kind) != 3 {
		return
	}
	n, body := int(b.kind[1])|int(b.kind[2])<<8, b.group
	if b.kind[0] != npcspawn.GroupSpawn {
		b.mu.Lock()
		for i := 0; i < n && len(body) >= 4; i++ {
			delete(b.foes, binary.LittleEndian.Uint32(body))
			body = body[4:]
		}
		b.mu.Unlock()
		return
	}
	for i := 0; i < n; i++ {
		if r, rest, err := pcspawn.Decode(body, nil); err == nil {
			b.saw(r)
			body = rest
			continue
		}
		r, rest, err := npcspawn.DecodeRecord(body)
		if err != nil {
			return
		}
		b.npcs[r.RefID] = r.UID
		body = rest
	}
}

func (b *warBot) attacked(r *session.AttackResult) {
	switch {
	case r.Error == "" && b.s.structs[uint32(r.MonsterID)] != nil:
		b.mu.Lock()
		b.hit = time.Now()
		b.mu.Unlock()
		b.s.count("blows on " + b.s.structs[uint32(r.MonsterID)].Name)
		if r.MonsterDied {
			log.Printf("%s broke %s", b.p.Name, b.s.structs[uint32(r.MonsterID)].Name)
		}
	case r.Error == "":
		b.s.count("blows on players")
	default:
		on := "a player"
		if b.s.structs[uint32(r.MonsterID)] != nil {
			on = "a structure"
		}
		b.s.count("blow refused on " + on + ": " + r.Error)
	}
}

// news is the fortresses' 0x385f. The first bot's is everybody's knowledge.
func (b *warBot) news(d []byte) {
	if len(d) == 0 {
		return
	}
	switch d[0] {
	case siege.InfoRecord:
		if len(d) >= 13 {
			b.kills, b.deaths = binary.LittleEndian.Uint32(d[5:]), binary.LittleEndian.Uint32(d[9:])
		}
		return
	case siege.InfoRank:
		b.s.count("battle ranks earned")
		return
	case siege.InfoQuestLost:
		b.s.count("kill rewards lost, bag full")
		return
	case siege.InfoRewarded, siege.InfoRewardLost:
		b.s.count(fmt.Sprintf("war reward news %#x", d[0]))
		return
	}
	if b.p.I != 0 {
		return
	}
	switch d[0] {
	case siege.InfoWarStart:
		b.s.warOn.Store(true)
		log.Printf("THE WAR STARTS")
	case siege.InfoWarEnd:
		log.Printf("THE WAR ENDS")
		b.s.over.Store(true)
	case siege.InfoTaken:
		log.Printf("CAPTURE % x", d)
		b.s.count("captures")
		b.s.nav.mu.Lock()
		for _, s := range b.s.structs {
			s.Broken = false
		}
		b.s.nav.mu.Unlock()
	case siege.InfoUnsealed:
		log.Printf("the heart's seal runs out")
	case siege.InfoStruct:
		if len(d) < 15 {
			return
		}
		if s := b.s.structs[binary.LittleEndian.Uint32(d[5:])]; s != nil {
			state := binary.LittleEndian.Uint16(d[13:])
			b.s.nav.mu.Lock()
			s.Broken = state != 0
			b.s.nav.mu.Unlock()
			log.Printf("%s is in state %d", s.Name, state)
		}
	}
}

func (b *warBot) click(p warPoint) {
	rx, ry, lx, lz := worldmap.FromWorld(p.X, p.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
	_ = b.c.send(proto.OpMovementRequest, (&proto.Movement{Kind: 1, Region: uint16(worldmap.RegionID(rx, ry)),
		LocalX: int16(lx), LocalY: int16(p.Y), LocalZ: int16(lz)}).Encode())
}

func (b *warBot) strike(target uint32, kind byte) {
	if kind != 0 {
		now := time.Now()
		for _, s := range b.p.Attacks {
			if now.After(b.ready[s.ID]) && b.rnd.Intn(3) > 0 {
				b.ready[s.ID] = now.Add(time.Duration((s.Reuse + 0.5) * float64(time.Second)))
				_ = b.c.send(session.OpUseSkill, (&session.UseSkillRequest{CharacterName: b.p.Name, SkillID: s.ID, TargetMonsterID: int64(target),
					TargetType: session.TargetCharacter, HasTargetType: true}).Encode())
				b.s.count("skills cast at players")
				return
			}
		}
	}
	_ = b.c.send(session.OpAttack, (&session.AttackRequest{CharacterName: b.p.Name, TargetMonsterID: int64(target), TargetKind: kind}).Encode())
}

func (b *warBot) ranged() bool {
	return b.p.Build.Weapon == weaponBow || b.p.Build.Weapon == weaponCrossbow || b.p.Build.Weapon == weaponStaff
}

// fight is one thought of a bot in the war.
func (b *warBot) fight(tick int) {
	s := b.s
	b.mu.Lock()
	at, dead, since := b.here(), b.dead, time.Since(b.enter)
	b.mu.Unlock()
	if !dead.IsZero() {
		// A wish after a while, as a person's; some never ask.
		if wait := time.Since(dead); wait > 8*time.Second && b.p.I%5 != 0 && tick%8 == 0 {
			_ = b.c.send(session.OpRevive, []byte{1})
		}
		return
	}
	rx, ry, _, _ := worldmap.FromWorld(at.X, at.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
	if !s.nav.regions[uint16(worldmap.RegionID(rx, ry))] {
		if tick%8 == b.p.I%8 && since > 3*time.Second {
			b.goIn(at)
		}
		return
	}
	mine, holder := s.guildIDs[b.guild], s.holder.Load()
	defends := holder != 0 && s.friends(mine, holder)
	// The nearest enemy.
	reach := 25.0
	if b.ranged() {
		reach = 150
	}
	var foe uint32
	var foeAt warPoint
	near := 350.0
	b.mu.Lock()
	for uid, f := range b.foes {
		if f.dead || f.guild == 0 || s.friends(mine, f.guild) || math.Abs(f.at.Y-at.Y) > 60 {
			continue
		}
		if d := f.at.flat(at); d < near {
			foe, foeAt, near = uid, f.at, d
		}
	}
	b.mu.Unlock()
	// Two of three are there for the towers and the heart.
	if foe != 0 && (defends || near < 40 || b.p.I%3 == 0) {
		if near > reach {
			b.click(foeAt)
		}
		b.strike(foe, session.PvPTargetCharacter)
		return
	}
	goal := s.heart
	if !defends {
		best := math.MaxFloat64
		s.nav.mu.Lock()
		for _, t := range s.structs {
			if t.Kind == siege.GuardTower && !t.Broken {
				if d := t.At.flat(at) + float64(b.p.I%3)*200; d < best {
					goal, best = t, d
				}
			}
		}
		s.nav.mu.Unlock()
	} else if goal.At.flat(at) < closeBy {
		return
	}
	d := goal.At.flat(at)
	if d < closeBy && math.Abs(goal.At.Y-at.Y) < 100 {
		b.siege(goal, at, reach)
		return
	}
	to, gate, ok := s.nav.step(goal.Name, at, goal.At, defends)
	switch {
	case !ok:
		b.stuck++
		if b.stuck%40 == 1 {
			s.count(fmt.Sprintf("no way to %s", goal.Name))
		}
		b.click(warPoint{at.X + b.rnd.Float64()*80 - 40, at.Y, at.Z + b.rnd.Float64()*80 - 40})
	case gate != nil && gate.At.flat(at) < closeBy:
		b.siege(gate, at, reach)
	default:
		if to.flat(at) > 6 {
			b.click(to)
		}
	}
}

func (b *warBot) siege(t *warStruct, at warPoint, reach float64) {
	b.mu.Lock()
	idle := time.Since(b.hit) > 3*time.Second
	b.mu.Unlock()
	if idle {
		if t.At.flat(at) > reach {
			b.click(t.At)
		}
		b.strike(t.UID, 0)
	}
}

func (s *warSim) friends(a, b int64) bool {
	return a == b || s.cfg.war.union && len(s.guildIDs) > 1 && (a == s.guildIDs[0] || a == s.guildIDs[len(s.guildIDs)-1]) &&
		(b == s.guildIDs[0] || b == s.guildIDs[len(s.guildIDs)-1])
}

// goIn uses the gate in the field; back in a town, or at another entrance, the
// nearest entrance is asked and the server says no to one too far away.
func (b *warBot) goIn(at warPoint) {
	best, d := b.s.outer[0], math.MaxFloat64
	for _, o := range b.s.outer {
		if w := worldOf(int(o.Region), float64(o.X), float64(o.Y), float64(o.Z)); w.flat(at) < d {
			best, d = o, w.flat(at)
		}
	}
	in := b.s.inner[b.rnd.Intn(len(b.s.inner))]
	body := binary.LittleEndian.AppendUint16(nil, uint16(best.ID))
	_ = b.c.send(session.OpTeleportUse, binary.LittleEndian.AppendUint16(body, uint16(in.ID)))
	b.s.count("gate asked")
}

// signUp stands the master beside the official and signs the guild up.
func (b *warBot) signUp(ctx context.Context) error {
	if err := b.s.move(ctx, b.id, b.s.official.at); err != nil {
		return err
	}
	done, err := b.connect(ctx)
	if err != nil {
		return err
	}
	time.Sleep(3 * time.Second)
	uid := b.npcs[b.s.official.ref]
	if uid == 0 {
		b.c.c.Close()
		<-done
		return fmt.Errorf("%s sees no official", b.p.Name)
	}
	ask := func(cmd, last byte) []byte {
		body := append(binary.LittleEndian.AppendUint32(nil, uid), cmd)
		body = binary.LittleEndian.AppendUint32(body, uint32(b.s.fort.ID))
		_ = b.c.send(siege.OpCommand, append(body, last))
		select {
		case r := <-b.reply:
			return r
		case <-time.After(3 * time.Second):
			return nil
		}
	}
	_ = b.c.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
	_ = b.c.send(npctalk.OpOpen, npctalk.EncodeOpen(uid, siege.OfficialInteraction))
	time.Sleep(time.Second)
	log.Printf("%s: the dates % x", b.p.Name, ask(siege.CmdRequestInfo, 0))
	log.Printf("%s: signs guild %d up: % x", b.p.Name, b.s.guildIDs[b.guild], ask(siege.CmdRequest, 0))
	b.c.c.Close()
	<-done
	time.Sleep(4 * time.Second)
	return b.s.move(ctx, b.id, spotAt(b.p.Spot))
}

func spotAt(t *trainSpot) spot {
	rx, ry := t.RegionXY()
	return spot{RX: rx, RY: ry, X: t.X, Y: t.Y, Z: t.Z}
}

func (s *warSim) move(ctx context.Context, id int64, at spot) error {
	x, z := worldmap.ToWorld(at.RX, at.RY, at.X, at.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
	_, err := s.db.ExecContext(ctx, `UPDATE characters SET latest_zone = $2, latest_frame = $3, pos_x = $4, pos_y = $5, pos_z = $6 WHERE id = $1`,
		id, fmt.Sprintf("%d/%d", at.RX, at.RY), fmt.Sprintf("%d/%d", worldmap.WorldOrigin[0], worldmap.WorldOrigin[1]), x, at.Y, z)
	return err
}

func (b *warBot) play(ctx context.Context) {
	time.Sleep(time.Duration(b.p.I) * 60 * time.Millisecond)
	for ctx.Err() == nil && !b.s.over.Load() {
		done, err := b.connect(ctx)
		if err != nil {
			b.s.count("login: " + err.Error())
			time.Sleep(5 * time.Second)
			continue
		}
		b.party(done)
	loop:
		for tick := b.p.I; ; tick++ {
			select {
			case <-ctx.Done():
				b.c.c.Close()
				<-done
				return
			case <-done:
				time.Sleep(5 * time.Second)
				break loop
			case <-time.After(500*time.Millisecond + time.Duration(b.rnd.Intn(300))*time.Millisecond):
			}
			if b.s.over.Load() {
				time.Sleep(20 * time.Second) // the end's payments and the way out
				b.c.c.Close()
				<-done
				return
			}
			if b.s.warOn.Load() {
				b.fight(tick)
			}
		}
	}
}

// party has the first of every eight ask the others in.
func (b *warBot) party(done chan struct{}) {
	if b.n%8 != 0 {
		return
	}
	go func() {
		time.Sleep(time.Duration(len(b.s.bots))*60*time.Millisecond + 4*time.Second)
		first := true
		for _, o := range b.s.bots {
			if o == b || o.guild != b.guild || o.n/8 != b.n/8 {
				continue
			}
			select {
			case <-done:
				return
			case <-time.After(1200 * time.Millisecond):
			}
			if first {
				_ = b.c.send(party.OpCreate, party.EncodeCreate(o.uid, party.FlagExpShare|party.FlagItemShare))
			} else {
				_ = b.c.send(party.OpInvite, party.EncodeTarget(o.uid))
			}
			first = false
		}
	}()
}

func warUp(cfg config) error {
	w := cfg.war
	def, ok := siege.DefOf(w.fortress)
	if !ok {
		return fmt.Errorf("no fortress %d", w.fortress)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, w.maxTime)
	defer cancel()
	db, err := openDB(cfg.pg)
	if err != nil {
		return err
	}
	defer db.Close()
	s := &warSim{cfg: cfg, db: db, fort: def, structs: map[uint32]*warStruct{}, counts: map[string]int{}}
	d, err := loadServerData(cfg.hunt.data, false)
	if err != nil {
		return err
	}
	if err := s.loadFortress(d); err != nil {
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
	out := s.outer[0]
	d.Spots = []*trainSpot{{Region: int(out.Region), X: float64(out.X), Y: float64(out.Y), Z: float64(out.Z), Level: 100, Radius: 50, Cap: 1 << 20}}
	cfg.hunt.perSpot = 1 << 20
	plans, _, skipped := planHunt(cfg.seed, cfg.prefix, cfg.n, 95, 105, d, book, items, cfg.hunt)
	if len(plans) != cfg.n || w.guilds < 1 || w.strong < -1 || w.strong >= w.guilds || w.guilds > 26 || cfg.n < w.guilds*siege.MinGuildMembers {
		return fmt.Errorf("%d bots planned (%d left out) for %d guilds", len(plans), skipped, w.guilds)
	}
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	s.password = "sw-" + hex.EncodeToString(raw)
	if _, err := ensureAccounts(ctx, db, cfg.prefix, cfg.n, s.password); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM guilds WHERE name ~ $1`, "^"+cfg.prefix+"[A-Z]$"); err != nil {
		return err
	}
	members := make([]int, w.guilds)
	for _, p := range plans {
		id, err := seedHunter(ctx, db, cfg.prefix, p)
		if err != nil {
			return err
		}
		// The strong guild takes every second bot of the others.
		g := p.I % w.guilds
		if w.strong >= 0 && p.I/w.guilds%2 == 1 {
			g = w.strong
		}
		members[g]++
		s.bots = append(s.bots, &warBot{s: s, p: p, id: id, guild: g, n: members[g] - 1, master: p.I < w.guilds, reply: make(chan []byte, 4),
			rnd: mrand.New(mrand.NewSource(cfg.seed + int64(p.I))), ready: map[int64]time.Time{}})
	}
	if err := s.seedGuilds(ctx); err != nil {
		return err
	}
	if w.fullBags {
		// Potions no reward stacks onto, in every slot a bag can have.
		if _, err := db.ExecContext(ctx, `INSERT INTO inventory_slots (character_id, slot, item_id, quantity)
			SELECT c.id, n, 61, 1 FROM characters c, generate_series(0, 111) n
			WHERE c.name ~ $1 AND c.deleted_at IS NULL
			ON CONFLICT DO NOTHING`, "^"+cfg.prefix+"[0-9]{3}[02468]$"); err != nil {
			return err
		}
	}
	log.Printf("%d bots in %d guilds %v; signing up", cfg.n, w.guilds, s.guildIDs)
	for _, b := range s.bots {
		if b.master && !(w.union && b.guild == w.guilds-1) {
			if err := b.signUp(ctx); err != nil {
				return err
			}
		}
	}
	var wg sync.WaitGroup
	for _, b := range s.bots {
		wg.Add(1)
		go func() { defer wg.Done(); b.play(ctx) }()
	}
	go s.watch(ctx)
	wg.Wait()
	s.report(context.Background())
	return nil
}

func (s *warSim) seedGuilds(ctx context.Context) error {
	for g := 0; g < s.cfg.war.guilds; g++ {
		var id int64
		if err := s.db.QueryRowContext(ctx, `INSERT INTO guilds (name, leader_id, lvl) VALUES ($1, $2, 5) RETURNING id`,
			fmt.Sprintf("%s%c", s.cfg.prefix, 'A'+g), s.bots[g].id).Scan(&id); err != nil {
			return err
		}
		s.guildIDs = append(s.guildIDs, id)
	}
	for _, b := range s.bots {
		role, perm := 0, int64(0)
		if b.master {
			role, perm = 1, 0xffffffff
			if _, err := s.db.ExecContext(ctx, `UPDATE characters SET gold = 5000000 WHERE id = $1`, b.id); err != nil {
				return err
			}
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO guild_members (guild_id, character_id, character_name, role, permission) VALUES ($1, $2, $3, $4, $5)`,
			s.guildIDs[b.guild], b.id, b.p.Name, role, perm); err != nil {
			return err
		}
	}
	if s.cfg.war.join != "" {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO guild_members (guild_id, character_id, character_name, role, permission)
			SELECT $1, id, name, 0, 0 FROM characters WHERE name = $2 AND deleted_at IS NULL`, s.guildIDs[0], s.cfg.war.join); err != nil {
			return err
		}
	}
	if !s.cfg.war.union || len(s.guildIDs) < 2 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `WITH u AS (INSERT INTO guild_unions DEFAULT VALUES RETURNING id)
		INSERT INTO guild_union_members (union_id, guild_id, slot) SELECT u.id, g.id, g.slot FROM u, (VALUES ($1::bigint, 0), ($2::bigint, 1)) AS g(id, slot)`,
		s.guildIDs[0], s.guildIDs[len(s.guildIDs)-1])
	return err
}

// loadFortress reads the ground, the structures, the gates and the official.
func (s *warSim) loadFortress(d *serverData) error {
	dir := s.cfg.hunt.data
	ref, err := gameworld.LoadDir(filepath.Join(dir, "gameworld"))
	if err != nil {
		return err
	}
	world := ref.WorldByCode(s.fort.World)
	if world == nil {
		return fmt.Errorf("no world %s", s.fort.World)
	}
	zones, _ := ref.FortressZones(s.fort.World)
	var list []*warStruct
	for _, z := range zones {
		o, ok := ref.FortressObjects[z.Structure()]
		if !ok {
			continue
		}
		at := worldOf(int(z.Place.Region), z.Place.X, z.Place.Y, z.Place.Z)
		dx, dz := gateHalf*math.Cos(z.Place.Yaw), gateHalf*math.Sin(z.Place.Yaw)
		a, b := worldOf(int(z.Place.Region), z.Place.X-dx, 0, z.Place.Z-dz), worldOf(int(z.Place.Region), z.Place.X+dx, 0, z.Place.Z+dz)
		t := &warStruct{UID: 0x7d800000 + uint32(z.ID), Kind: siege.StructKind(o.Kind), Name: strings.TrimPrefix(z.Zone, "STRUCTURE_POS_"), At: at, Line: [4]float64{a.X, a.Z, b.X, b.Z}}
		s.structs[t.UID] = t
		list = append(list, t)
		if t.Kind == siege.Heart {
			s.heart = t
		}
	}
	if s.heart == nil {
		return errors.New("the fortress has no heart")
	}
	network, err := teleport.Load(filepath.Join(dir, "teleport"))
	if err != nil {
		return err
	}
	seeds := []warPoint{}
	for _, p := range network.Points {
		switch {
		case p.WorldID != int(world.ID):
		case strings.Contains(p.Code, "_FORT_GATE"):
			s.inner = append(s.inner, p)
			seeds = append(seeds, worldOf(int(p.Region), float64(p.X), float64(p.Y), float64(p.Z)))
			for _, l := range network.LinksFrom(p.ID) {
				if o, ok := network.PointByID(l.To); ok && o.WorldID != p.WorldID {
					s.outer = append(s.outer, o)
				}
			}
		case strings.Contains(p.Code, "REVIVAL"):
			seeds = append(seeds, worldOf(int(p.Region), float64(p.X), float64(p.Y), float64(p.Z)))
		}
	}
	if len(s.outer) == 0 {
		return errors.New("the fortress has no entrance in the field")
	}
	mesh, err := navmesh.Open(s.cfg.war.navDir(dir))
	if err != nil {
		return err
	}
	started := time.Now()
	s.nav = newWarNav(mesh, world.Regions, seeds, list)
	edges := 0
	for _, e := range s.nav.edges {
		edges += len(e)
	}
	log.Printf("the ground of %s: %d places, %d ways, %d structures, in %s", s.fort.Code, len(s.nav.nodes), edges, len(list), time.Since(started).Round(time.Millisecond))
	for _, t := range list {
		if t.Kind == siege.GuardTower || t.Kind == siege.Heart || t.Kind == siege.Gate {
			var ways []string
			for i, p := range seeds {
				_, g, ok := s.nav.step(t.Name, p, t.At, false)
				ways = append(ways, fmt.Sprintf("%d:%t/%v", i, ok, g != nil))
			}
			log.Printf("  %s at %.0f, %.0f, %.0f: from the points %v", t.Name, t.At.X, t.At.Y, t.At.Z, ways)
		}
	}
	return s.findOfficial(dir)
}

// officials take the sign-ups of the fortresses (siege.OfficialServes).
var officials = []string{"NPC_CH_FORTRESS_OFFICIAL", "NPC_KT_FORTRESS_OFFICIAL"}

// findOfficial is where the official of the fortress stands.
func (s *warSim) findOfficial(dir string) error {
	table, err := npcspawn.LoadCSV(filepath.Join(dir, "npcs.csv"))
	if err != nil {
		return err
	}
	npcs, err := spawn.LoadCSV(filepath.Join(dir, "npcpos.csv"))
	if err != nil {
		return err
	}
	for _, code := range officials {
		if !siege.OfficialServes(code, s.fort.ID) {
			continue
		}
		for id, r := range table {
			if r.Code != code {
				continue
			}
			for _, n := range npcs[id] {
				rx, ry := worldmap.RegionXY(n.RegionID)
				s.official.ref = uint32(id)
				s.official.at = spot{RX: rx, RY: ry, X: n.LocalX + 8, Y: n.LocalY, Z: n.LocalZ + 8}
				return nil
			}
		}
	}
	return errors.New("no official takes this fortress's sign-ups")
}

func (s *warSim) report(ctx context.Context) {
	var holder, temp int64
	_ = s.db.QueryRowContext(ctx, `SELECT guild_id, temp_guild_id FROM siege_fortress WHERE fortress_id = $1`, s.fort.ID).Scan(&holder, &temp)
	log.Printf("the fortress belongs to guild %d (guilds %v)", holder, s.guildIDs)
	var kills, deaths uint32
	var exp int64
	for _, b := range s.bots {
		kills, deaths, exp = kills+b.kills, deaths+b.deaths, exp+b.exp
	}
	log.Printf("records: %d kills, %d deaths; skill experience %d", kills, deaths, exp)
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for k := range s.counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		log.Printf("  %6d  %s", s.counts[k], k)
	}
}

// watch follows who holds the fortress, and says every half a minute how it goes.
func (s *warSim) watch(ctx context.Context) {
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		var owner, temp int64
		if s.db.QueryRowContext(ctx, `SELECT guild_id, temp_guild_id FROM siege_fortress WHERE fortress_id = $1`, s.fort.ID).Scan(&owner, &temp) == nil {
			if temp != 0 {
				owner = temp
			}
			if old := s.holder.Swap(owner); old != owner {
				log.Printf("guild %d holds the fortress now (before: %d)", owner, old)
			}
		}
		if i%30 != 29 {
			continue
		}
		on := make([]int, len(s.guildIDs))
		dead, up := 0, 0
		for _, b := range s.bots {
			b.mu.Lock()
			at, lies := b.here(), !b.dead.IsZero()
			b.mu.Unlock()
			rx, ry, _, _ := worldmap.FromWorld(at.X, at.Z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
			if s.nav.regions[uint16(worldmap.RegionID(rx, ry))] {
				on[b.guild]++
			}
			if lies {
				dead++
			}
			if b.stuck > 40 {
				up++
			}
		}
		s.mu.Lock()
		log.Printf("on the ground %v, %d lying, %d lost; blows on players %d, deaths %d, captures %d", on, dead, up, s.counts["blows on players"], s.counts["deaths seen by the dead"], s.counts["captures"])
		s.mu.Unlock()
	}
}
