package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The battle arena (round 1040, -mode arena GOAL NAME...): every NAME signs up
// for the random arena with the manager at Jangan's gate and plays the match:
// the monsters of a score match with real blows, or the flags of a flag match
// from the middle poles to the own ones. GOAL is 1 (score) or 2 (flag).

// The arena's NPCs, by reference id.
const (
	refArenaManager = 26790
	refPoleBlue     = 26783
	refPoleRed      = 26785
	refPoleWhite    = 26787
)

type arenaPole struct {
	uid, ref uint32
	region   uint16
	x, y, z  float64
}

type arenaBot struct {
	*jupRun
	pmu      sync.Mutex
	poles    map[uint32]arenaPole
	playing  bool
	over     bool
	carrying bool
	quiet    bool
	group    []npcspawn.GroupFrame
}

func (a *arenaBot) say(f string, v ...any) {
	fmt.Printf("%s [%s] %s\n", time.Now().Format("15:04:05"), a.b.name, fmt.Sprintf(f, v...))
}

func (a *arenaBot) pole(r npcspawn.Decoded) {
	if (r.RefID < refPoleBlue || r.RefID > 26789) && (r.RefID < refKey || r.RefID > refFlag) {
		return
	}
	a.poles[r.UID] = arenaPole{r.UID, r.RefID, r.Region, float64(r.X), float64(r.Y), float64(r.Z)}
}

func (a *arenaBot) tap(p *proto.Packet) {
	a.jupRun.tap(p)
	a.pmu.Lock()
	defer a.pmu.Unlock()
	switch p.Opcode {
	case npcspawn.OpSingleSpawn:
		if r, _, err := npcspawn.DecodeRecord(p.Data); err == nil {
			a.pole(r)
		}
	case npcspawn.OpGroupBegin, npcspawn.OpGroupData, npcspawn.OpGroupEnd:
		if p.Opcode == npcspawn.OpGroupBegin {
			a.group = nil
		}
		a.group = append(a.group, npcspawn.GroupFrame{Opcode: p.Opcode, Data: append([]byte(nil), p.Data...)})
		if p.Opcode == npcspawn.OpGroupEnd {
			if _, records, gone, err := npcspawn.DecodeGroup(a.group); err == nil {
				for _, r := range records {
					a.pole(r)
				}
				for _, uid := range gone {
					delete(a.poles, uid)
				}
			}
		}
	case npcspawn.OpSingleDespawn:
		if len(p.Data) >= 4 {
			delete(a.poles, binary.LittleEndian.Uint32(p.Data))
		}
	case arena.OpNews:
		d := p.Data
		if len(d) == 0 {
			return
		}
		if !a.quiet || d[0] == 9 {
			a.say("news %x", d)
		}
		switch {
		case d[0] == 8:
			a.playing = true
		case d[0] == 5 || d[0] == 9:
			a.over = true
		case len(d) > 1 && d[0] == 0xff && d[1] == 0x80:
			a.carrying = string(d[4:]) == a.b.name || a.carrying
		case len(d) > 1 && d[0] == 0xff && (d[1] == 0x83 || d[1] == 0x84):
			a.carrying = false
		}
	}
}

func (a *arenaBot) state() (playing, over, carrying bool) {
	a.pmu.Lock()
	defer a.pmu.Unlock()
	return a.playing, a.over, a.carrying
}

// spot is a region-local point in the character's frame.
func (a *arenaBot) spot(region uint16, x, y, z float64) (float32, float32, float32, bool) {
	if worldmap.IsDungeonRegion(int(region)) {
		wx, wy, wz := worldmap.DungeonToWorld(x, y, z)
		return float32(wx), float32(wy), float32(wz), true
	}
	rx, ry := worldmap.RegionXY(int(region))
	// The arena spreads over its neighbour regions, all in the frame of the
	// region a match arrives in.
	if ox, oy, ok := worldmap.FrameFor(a.b.zone); ok {
		wx, wz := worldmap.ToWorld(rx, ry, x, z, ox, oy)
		return float32(wx), float32(y), float32(wz), true
	}
	wx, wz, ok := zoneWorld(a.b.zone, rx, ry, x, z)
	return float32(wx), float32(y), float32(wz), ok
}

func (a *arenaBot) signUp(goal byte) error {
	mx, my := worldmap.RegionXY(25000)
	x, z, ok := zoneWorld(worldmap.WorldBucket, mx, my, 861, 850)
	if !ok {
		return fmt.Errorf("no place for the manager")
	}
	a.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
	time.Sleep(3 * time.Second)
	a.b.mu.Lock()
	uid := a.b.uidByRef[refArenaManager]
	a.b.mu.Unlock()
	if uid == 0 {
		return fmt.Errorf("%s: no manager in sight", a.b.name)
	}
	for range 60 {
		for len(a.sel) > 0 {
			<-a.sel
		}
		a.b.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
		select {
		case d := <-a.sel:
			if len(d) >= 2 && binary.LittleEndian.Uint16(d[len(d)-2:])&0xf == 0 && d[len(d)-2]&0x60 != 0 {
				a.say("the manager offers %x", d)
				a.b.send(arena.OpRequest, arena.EncodeRequest(arena.Request{Action: arena.ActionJoin, Goal: arena.Goal(goal)}))
				time.Sleep(time.Second)
				a.b.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
				a.b.gm(fmt.Sprintf("/tp %.1f %.1f", x+60, z+rand.Float64()*30))
				return nil
			}
			a.b.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
		case <-time.After(3 * time.Second):
			a.say("no window from the manager")
		}
		time.Sleep(5 * time.Second)
	}
	return fmt.Errorf("%s: the arena did not open", a.b.name)
}

// toPole walks to the nearest pole want accepts and touches it.
func (a *arenaBot) toPole(want func(arenaPole) bool) bool {
	a.pmu.Lock()
	var best arenaPole
	d := math.Inf(1)
	for _, p := range a.poles {
		x, _, z, ok := a.spot(p.region, p.x, p.y, p.z)
		if e := math.Hypot(float64(x-a.b.x), float64(z-a.b.z)); ok && want(p) && e < d {
			best, d = p, e
		}
	}
	a.pmu.Unlock()
	if math.IsInf(d, 1) {
		// None in sight: walk to where the small flag arena has them.
		for ref, at := range map[uint32][2]float32{refPoleWhite + 1: {113, -968}, refPoleBlue: {-158, -522}, refPoleRed: {392, -521}} {
			if want(arenaPole{ref: ref}) && math.Hypot(float64(at[0]-a.b.x), float64(at[1]-a.b.z)) > 7 {
				a.b.moveTo(at[0], a.b.y, at[1]-6)
				a.b.x, a.b.z = at[0], at[1]-6
			}
		}
		return false
	}
	x, y, z, _ := a.spot(best.region, best.x, best.y, best.z)
	a.b.moveTo(x, y, z-6)
	a.b.x, a.b.y, a.b.z = x, y, z-6
	time.Sleep(700 * time.Millisecond)
	a.b.send(npctalk.OpSelect, npctalk.EncodeEntity(best.uid))
	a.say("touches pole %d (%#x)", best.ref, best.uid)
	time.Sleep(6 * time.Second)
	return true
}

func (a *arenaBot) play(goal byte) {
	met := map[string]int{}
	killed := 0
	for end := time.Now().Add(40 * time.Minute); time.Now().Before(end); {
		playing, over, carrying := a.state()
		switch {
		case over:
			a.say("done: %d killed %v", killed, met)
			return
		case !playing:
			time.Sleep(time.Second)
		case goal == 1:
			killed += a.sweep(met)
			time.Sleep(time.Second)
		case !carrying:
			// A white pole's flag, or else one that stands on a team's pole;
			// the own team's refuses in silence.
			full := []uint32{refPoleWhite + 1, refPoleWhite + 1, refPoleBlue + 1, refPoleRed + 1}[rand.Intn(4)]
			if !a.toPole(func(p arenaPole) bool { return p.ref == full }) {
				time.Sleep(time.Second)
			}
		default:
			// The own poles are the ones the server takes the flag at; the
			// other side's refuse in silence.
			ref := []uint32{refPoleBlue, refPoleRed}[rand.Intn(2)]
			if !a.toPole(func(p arenaPole) bool { return p.ref == ref }) {
				time.Sleep(time.Second)
			}
		}
	}
}

func arenaScenario(addr string, level int, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: -mode arena GOAL NAME...")
	}
	goal := args[0][0] - '0'
	var wg sync.WaitGroup
	for i, n := range args[1:] {
		b, err := connectAs(addr, strings.ToLower(n), n, level, chinaKit)
		if err != nil {
			return err
		}
		a := &arenaBot{poles: map[uint32]arenaPole{}, quiet: i > 1, jupRun: &jupRun{b: b, gates: map[uint32]jupGate{},
			lists: make(chan *session.MonsterListResult, 1), sel: make(chan []byte, 4), acks: make(chan []byte, 8), said: map[string]int{}, unhit: map[int64]int{}}}
		b.tap = a.tap
		b.sink()
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.signUp(goal); err != nil {
				a.say("%v", err)
				return
			}
			a.play(goal)
			time.Sleep(25 * time.Second)
			a.say("in %s at %.0f, %.0f", a.b.zone, a.b.x, a.b.z)
		}()
	}
	wg.Wait()
	return nil
}
