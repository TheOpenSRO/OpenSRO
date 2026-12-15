// Command bridgebot is a test driver for the client's bot bridge (round 910,
// OURS; docs/protocol/bot_bridge.md). It attaches to a running client's
// bridge on the loopback port with the token file's proof, prints the
// verdict, the arrival and the frames it is handed, and asks for actions
// with the requests a client sends the server, which the bridge carries out
// through the client. It is a twin of the doc, not a bot: every layout it
// writes is spelled out here.
//
//	bridgebot -token-file <user dir>/bot_bridge.token \
//	    -do "lists;wait:2s;walk:30,0;wait:6s;attack:nearest;wait:8s;pickup:nearest;chat:hello;raw:0x7074;detach"
//
// Steps (-do, separated by ';'):
//
//	wait:<duration>          read frames for that long
//	lists                    the arrival's lists: monsters, ground items, stats, bag, worn, skills, skill state
//	walk:<dx>,<dz>           walk to the arrival's point moved by (dx, dz) world units
//	stop                     stop the walk
//	attack:nearest|<id>      a plain attack on a monster
//	skill:<skill>:<type>:<target>  a skill (type 0 self, 1 monster, 3 player)
//	pickup:nearest|<id>      pick a ground item up
//	chat:<text>              all chat; whisper:<name>:<text>; party:<text>
//	raw:<opcode>[:<hex>]     any frame, to show a refusal
//	waitground:<duration>    read frames until a ground item is known, or for that long
//	flood:<n>                n monster-list requests at once (the rate limit)
//	detach                   say DETACH and stop
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// The bridge's own messages.
const (
	opAttach   uint16 = 0x0018
	opAttached uint16 = 0x0019
	opArrival  uint16 = 0x001A
	opRefused  uint16 = 0x001B
	opDetach   uint16 = 0x001C

	proofDomain = "opensro-bot-bridge-v1:"
)

// The requests the driver sends, by the server's opcodes.
const (
	opMove        uint16 = 0x0022
	opInventory   uint16 = 0x0030
	opEquipment   uint16 = 0x0040
	opAttack      uint16 = 0x0060
	opMonsterList uint16 = 0x0065
	opGroundList  uint16 = 0x006a
	opPickUp      uint16 = 0x006f
	opSkillUse    uint16 = 0x0072
	opSkillList   uint16 = 0x0073
	opSkillState  uint16 = 0x0075
	opChatSend    uint16 = 0x00A5
	opStats       uint16 = 0x00EE
	opWalk        uint16 = 0x7021
)

var attachedVerdicts = map[byte]string{1: "attached", 2: "wrong token", 3: "the character is not in the world", 4: "the server refused the bot",
	5: "another program is attached", 6: "unreadable"}

var refusedReasons = map[byte]string{1: "no entry for this opcode", 2: "could not be read", 3: "not possible now"}

var started = time.Now()

// say prints a line with the seconds since the driver started before it.
func say(format string, args ...any) {
	fmt.Printf("[%7.2fs] "+strings.TrimSuffix(format, "\n")+"\n", append([]any{time.Since(started).Seconds()}, args...)...)
}

// proof is ATTACH's 32 bytes for a token.
func proof(token string) []byte {
	sum := sha256.Sum256([]byte(proofDomain + token))
	return sum[:]
}

// arrival is one ARRIVAL, decoded.
type arrival struct {
	Name          string
	ID            uint32
	Zone, Frame   string
	X, Y, Z, Head float32
	HP, MaxHP     int32
	ServerKnows   bool
}

func readString(b []byte) (string, []byte, error) {
	if len(b) < 2 {
		return "", nil, errors.New("truncated string")
	}
	n := int(binary.LittleEndian.Uint16(b))
	if len(b) < 2+n {
		return "", nil, errors.New("truncated string")
	}
	return string(b[2 : 2+n]), b[2+n:], nil
}

func decodeArrival(b []byte) (arrival, error) {
	var a arrival
	var err error
	if a.Name, b, err = readString(b); err != nil {
		return a, err
	}
	if len(b) < 4 {
		return a, errors.New("truncated id")
	}
	a.ID = binary.LittleEndian.Uint32(b)
	if a.Zone, b, err = readString(b[4:]); err != nil {
		return a, err
	}
	if a.Frame, b, err = readString(b); err != nil {
		return a, err
	}
	if len(b) != 25 {
		return a, fmt.Errorf("%d bytes after the frame, want 25", len(b))
	}
	f := func(at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[at:])) }
	a.X, a.Y, a.Z, a.Head = f(0), f(4), f(8), f(12)
	a.HP = int32(binary.LittleEndian.Uint32(b[16:]))
	a.MaxHP = int32(binary.LittleEndian.Uint32(b[20:]))
	a.ServerKnows = b[24] == 1
	return a, nil
}

// localOf turns a world point of frame "rx/ry" into the region and its
// local coordinates a 0x7021 carries (the doc's "Coordinates").
func localOf(frame string, x, z float64) (region uint16, lx, lz float64, err error) {
	var fx, fy int
	if _, err = fmt.Sscanf(frame, "%d/%d", &fx, &fy); err != nil {
		return 0, 0, 0, fmt.Errorf("frame %q: %w", frame, err)
	}
	ky := int(math.Floor((x + 960) / 1920))
	ry := fy + ky
	lx = x + 960 - float64(ky)*1920
	kx := int(math.Ceil((z - 960) / 1920))
	rx := fx - kx
	lz = float64(kx)*1920 + 960 - z
	return uint16(rx&0xff)<<8 | uint16(ry&0xff), lx, lz, nil
}

func named(name string, tail ...byte) []byte {
	out := []byte{byte(len(name)), byte(len(name) >> 8)}
	out = append(out, name...)
	return append(out, tail...)
}

func i64(v int64) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, uint64(v))
	return b
}

type driver struct {
	conn    net.Conn
	verbose bool
	hex     bool

	mu       sync.Mutex
	arr      arrival
	hasArr   bool
	counts   map[uint16]int
	monsters map[int64]session.MonsterSnapshot
	ground   map[int64]session.GroundItemSnapshot
	detached bool
	closed   chan struct{}
}

func (d *driver) send(op uint16, data []byte) error {
	say("-> 0x%04X %d byte(s)\n", op, len(data))
	return proto.Write(d.conn, &proto.Packet{Opcode: op, Data: data}, nil, nil)
}

// note reads what the driver acts on out of a frame and prints it.
func (d *driver) note(p *proto.Packet) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.counts[p.Opcode]++
	quiet := false
	switch p.Opcode {
	case opArrival:
		a, err := decodeArrival(p.Data)
		if err != nil {
			say("<- ARRIVAL not understood: %v\n", err)
			return
		}
		d.arr, d.hasArr = a, true
		say("<- ARRIVAL name=%q id=%d zone=%q frame=%q at=(%.2f, %.2f, %.2f) heading=%.3f hp=%d/%d server_knows=%v\n",
			a.Name, a.ID, a.Zone, a.Frame, a.X, a.Y, a.Z, a.Head, a.HP, a.MaxHP, a.ServerKnows)
		return
	case opRefused:
		if len(p.Data) < 3 {
			say("<- REFUSED not understood (% x)\n", p.Data)
			return
		}
		detail := ""
		if p.Data[2] == 3 {
			detail, _, _ = readString(p.Data[3:])
		}
		say("<- REFUSED opcode=0x%04X reason=%d (%s) %q\n", binary.LittleEndian.Uint16(p.Data), p.Data[2], refusedReasons[p.Data[2]], detail)
		return
	case opDetach:
		d.detached = true
		say("<- DETACH (the client ended the attach)")
		return
	case session.OpMonsterListResult:
		if r, err := session.DecodeMonsterListResult(p.Data); err == nil {
			for _, m := range r.Monsters {
				d.monsters[m.ID] = m
			}
			say("<- 0x%04X monster list: %d monster(s), page %d of %d (%d known)\n", p.Opcode, len(r.Monsters), r.Page, r.Pages, len(d.monsters))
			return
		}
	case session.OpMonsterSpawned:
		if m, err := session.DecodeMonsterSpawned(p.Data); err == nil {
			d.monsters[m.Monster.ID] = m.Monster
			quiet = true
		}
	case session.OpMonsterDied:
		if m, err := session.DecodeMonsterDied(p.Data); err == nil {
			delete(d.monsters, m.MonsterID)
			say("<- 0x%04X monster %d died\n", p.Opcode, m.MonsterID)
			return
		}
	case session.OpGroundItemListResult:
		if r, err := session.DecodeGroundItemListResult(p.Data); err == nil {
			for _, g := range r.Items {
				d.ground[g.ID] = g
			}
			say("<- 0x%04X ground list: %d item(s)\n", p.Opcode, len(r.Items))
			return
		}
	case session.OpGroundItemSpawned:
		if g, err := session.DecodeGroundItemSpawned(p.Data); err == nil {
			d.ground[g.ID] = *g
			say("<- 0x%04X ground item %d appeared at (%.1f, %.1f)\n", p.Opcode, g.ID, g.X, g.Z)
			return
		}
	case session.OpGroundItemRemoved:
		if g, err := session.DecodeGroundItemRemoved(p.Data); err == nil {
			delete(d.ground, g.ID)
			say("<- 0x%04X ground item %d is gone\n", p.Opcode, g.ID)
			return
		}
	case 0xB021, 0xB023:
		if len(p.Data) >= 4 && d.hasArr && binary.LittleEndian.Uint32(p.Data) == d.arr.ID {
			say("<- 0x%04X for the own character (%d bytes): the server moved it\n", p.Opcode, len(p.Data))
			return
		}
		quiet = true
	}
	if d.verbose && !quiet {
		if d.hex && len(p.Data) > 0 && len(p.Data) <= 512 {
			say("<- 0x%04X %d byte(s): %x", p.Opcode, len(p.Data), p.Data)
			return
		}
		say("<- 0x%04X %d byte(s)\n", p.Opcode, len(p.Data))
	}
}

func (d *driver) readLoop(r *bufio.Reader) {
	defer close(d.closed)
	for {
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				say("connection: %v\n", err)
			} else {
				say("connection closed by the client")
			}
			return
		}
		d.note(p)
	}
}

func (d *driver) nearestMonster() (int64, float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	best, bd := int64(0), math.MaxFloat64
	for id, m := range d.monsters {
		if m.HP <= 0 {
			continue
		}
		dist := math.Hypot(float64(m.X-d.arr.X), float64(m.Z-d.arr.Z))
		if dist < bd {
			best, bd = id, dist
		}
	}
	return best, bd
}

func (d *driver) nearestGround() (int64, float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	best, bd := int64(0), math.MaxFloat64
	for id, g := range d.ground {
		dist := math.Hypot(float64(g.X-d.arr.X), float64(g.Z-d.arr.Z))
		if dist < bd {
			best, bd = id, dist
		}
	}
	return best, bd
}

func (d *driver) step(s string) error {
	verb, arg, _ := strings.Cut(s, ":")
	d.mu.Lock()
	a := d.arr
	d.mu.Unlock()
	switch verb {
	case "wait":
		dur, err := time.ParseDuration(arg)
		if err != nil {
			return err
		}
		select {
		case <-time.After(dur):
		case <-d.closed:
		}
		return nil
	case "waitground":
		dur, err := time.ParseDuration(arg)
		if err != nil {
			return err
		}
		for end := time.Now().Add(dur); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if id, _ := d.nearestGround(); id != 0 {
				return nil
			}
		}
		say("waitground: no ground item appeared in %s", dur)
		return nil
	case "lists":
		for _, r := range []struct {
			op   uint16
			data []byte
		}{{opMonsterList, []byte{0}}, {opGroundList, nil}, {opStats, named(a.Name)}, {opInventory, named(a.Name)},
			{opEquipment, named(a.Name)}, {opSkillList, named(a.Name)}, {opSkillState, named(a.Name)}} {
			if err := d.send(r.op, r.data); err != nil {
				return err
			}
		}
		return nil
	case "walk":
		var dx, dz float64
		if _, err := fmt.Sscanf(arg, "%f,%f", &dx, &dz); err != nil {
			return err
		}
		region, lx, lz, err := localOf(a.Frame, float64(a.X)+dx, float64(a.Z)+dz)
		if err != nil {
			return err
		}
		// 0x7021, the destination form: 01, u16 region, i16 x, i16 y, i16 z.
		b := make([]byte, 9)
		b[0] = 1
		binary.LittleEndian.PutUint16(b[1:], region)
		binary.LittleEndian.PutUint16(b[3:], uint16(int16(lx)))
		binary.LittleEndian.PutUint16(b[5:], uint16(int16(a.Y)))
		binary.LittleEndian.PutUint16(b[7:], uint16(int16(lz)))
		say("walk to world (%.1f, %.1f) = region 0x%04X local (%d, %d)\n", float64(a.X)+dx, float64(a.Z)+dz, region, int16(lx), int16(lz))
		return d.send(opWalk, b)
	case "stop":
		// OpMove's stop form: three f32 and the flags byte 4.
		b := make([]byte, 13)
		binary.LittleEndian.PutUint32(b[0:], math.Float32bits(a.X))
		binary.LittleEndian.PutUint32(b[4:], math.Float32bits(a.Y))
		binary.LittleEndian.PutUint32(b[8:], math.Float32bits(a.Z))
		b[12] = 4
		return d.send(opMove, b)
	case "attack":
		id, dist := int64(0), 0.0
		if arg == "nearest" {
			if id, dist = d.nearestMonster(); id == 0 {
				return errors.New("attack: no monster known (send lists first)")
			}
			say("attack: the nearest monster is %d, %.1f from the arrival's point\n", id, dist)
		} else if v, err := strconv.ParseInt(arg, 0, 64); err == nil {
			id = v
		} else {
			return err
		}
		return d.send(opAttack, named(a.Name, i64(id)...))
	case "skill":
		parts := strings.Split(arg, ":")
		if len(parts) != 3 {
			return errors.New("skill:<skill>:<type>:<target>")
		}
		var v [3]int64
		for i, p := range parts {
			n, err := strconv.ParseInt(p, 0, 64)
			if err != nil {
				return err
			}
			v[i] = n
		}
		tail := append(i64(v[0]), i64(v[2])...)
		return d.send(opSkillUse, named(a.Name, append(tail, byte(v[1]))...))
	case "pickup":
		id, dist := int64(0), 0.0
		if arg == "nearest" {
			if id, dist = d.nearestGround(); id == 0 {
				say("pickup: no ground item is known; nothing is asked")
				return nil
			}
			say("pickup: the nearest ground item is %d, %.1f from the arrival's point\n", id, dist)
		} else if v, err := strconv.ParseInt(arg, 0, 64); err == nil {
			id = v
		} else {
			return err
		}
		return d.send(opPickUp, named(a.Name, i64(id)...))
	case "chat", "party":
		t := byte(1)
		if verb == "party" {
			t = 4
		}
		return d.send(opChatSend, (&session.ChatSendRequest{Type: t, Index: 1, Message: arg}).Encode())
	case "whisper":
		to, text, _ := strings.Cut(arg, ":")
		return d.send(opChatSend, (&session.ChatSendRequest{Type: 2, Index: 1, Target: to, Message: text}).Encode())
	case "raw":
		ops, hx, _ := strings.Cut(arg, ":")
		op, err := strconv.ParseUint(ops, 0, 16)
		if err != nil {
			return err
		}
		data, err := hex.DecodeString(hx)
		if err != nil {
			return err
		}
		return d.send(uint16(op), data)
	case "flood":
		n, err := strconv.Atoi(arg)
		if err != nil {
			return err
		}
		var buf []byte
		for i := 0; i < n; i++ {
			buf = append(buf, 1, 0, byte(opMonsterList), byte(opMonsterList>>8), 0, 0, 0)
		}
		say("-> %d x 0x%04X at once\n", n, opMonsterList)
		_, err = d.conn.Write(buf)
		return err
	case "detach":
		return d.send(opDetach, nil)
	}
	return fmt.Errorf("unknown step %q", s)
}

// attach dials the bridge, sends ATTACH and reads the verdict. The
// connection is returned open only for verdict 1.
func attach(addr, token string, wrong bool) (byte, net.Conn, *bufio.Reader, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		say("no connection: %v", err)
		return 0, nil, nil, err
	}
	r := bufio.NewReader(conn)
	// ATTACH: version 1, kind 2, the 32-byte proof.
	if err := proto.Write(conn, &proto.Packet{Opcode: opAttach, Data: append([]byte{1, 2}, proof(token)...)}, nil, nil); err != nil {
		conn.Close()
		return 0, nil, nil, err
	}
	say("-> ATTACH (version 1, kind 2, proof of the %s)", map[bool]string{false: "token file", true: "wrong token"}[wrong])
	conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	p, err := proto.Read(r, nil, nil)
	if err != nil {
		conn.Close()
		return 0, nil, nil, fmt.Errorf("no ATTACHED: %w", err)
	}
	conn.SetReadDeadline(time.Time{})
	if p.Opcode != opAttached || len(p.Data) != 3 {
		conn.Close()
		return 0, nil, nil, fmt.Errorf("got 0x%04X % x, want ATTACHED", p.Opcode, p.Data)
	}
	say("<- ATTACHED version=%d verdict=%d (%s) detail=%d", p.Data[0], p.Data[1], attachedVerdicts[p.Data[1]], p.Data[2])
	if p.Data[1] != 1 {
		if _, err := proto.Read(r, nil, nil); err != nil {
			say("the client closed the connection after the verdict")
		}
		conn.Close()
		return p.Data[1], nil, nil, nil
	}
	return 1, conn, r, nil
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:15795", "the client's bridge (loopback)")
	tokenFile := flag.String("token-file", "", "the client's bot_bridge.token (64 hex characters)")
	wrong := flag.Bool("wrong-token", false, "attach with a proof of another token, to show the refusal")
	do := flag.String("do", "lists;wait:3s;detach", "the steps, separated by ';' (see the command's doc)")
	retry := flag.Duration("retry", 0, "keep trying the attach for this long while nothing listens or the verdict is 3 (not in the world)")
	hexdump := flag.Bool("hex", false, "with -v: print the payloads of up to 512 bytes in hex")
	verbose := flag.Bool("v", false, "print every frame's opcode and size, not only the ones the driver reads")
	flag.Parse()

	token := strings.Repeat("0", 64)
	if !*wrong {
		raw, err := os.ReadFile(*tokenFile)
		if err != nil {
			return fmt.Errorf("the token file: %w", err)
		}
		token = strings.TrimSpace(string(raw))
		if len(token) != 64 {
			return fmt.Errorf("the token file holds %d characters, want 64", len(token))
		}
	}
	// The attach, tried again until -retry is over while nothing listens yet
	// or the character is not in the world (verdict 3).
	var conn net.Conn
	var r *bufio.Reader
	for end := time.Now().Add(*retry); ; time.Sleep(time.Second) {
		verdict, c, br, err := attach(*addr, token, *wrong)
		if err == nil && verdict == 1 {
			conn, r = c, br
			break
		}
		if time.Now().After(end) || (err == nil && verdict != 3) {
			return err
		}
	}
	defer conn.Close()
	d := &driver{conn: conn, verbose: *verbose, hex: *hexdump, counts: map[uint16]int{}, monsters: map[int64]session.MonsterSnapshot{},
		ground: map[int64]session.GroundItemSnapshot{}, closed: make(chan struct{})}
	go d.readLoop(r)
	// The ARRIVAL follows the verdict at once.
	for i := 0; i < 50; i++ {
		d.mu.Lock()
		ok := d.hasArr
		d.mu.Unlock()
		if ok {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, s := range strings.Split(*do, ";") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		select {
		case <-d.closed:
			return errors.New("the connection closed before step " + s)
		default:
		}
		if err := d.step(s); err != nil {
			return fmt.Errorf("step %q: %w", s, err)
		}
	}
	select {
	case <-d.closed:
	case <-time.After(2 * time.Second):
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	ops := make([]int, 0, len(d.counts))
	for op := range d.counts {
		ops = append(ops, int(op))
	}
	sort.Ints(ops)
	var line strings.Builder
	for _, op := range ops {
		fmt.Fprintf(&line, " 0x%04X x%d", op, d.counts[uint16(op)])
	}
	say("frames received by opcode (%d kinds):%s", len(ops), line.String())
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bridgebot:", err)
		os.Exit(1)
	}
}
