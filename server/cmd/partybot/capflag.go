package main

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Capture the Flag (round 1041, -mode capflag NAME...): every NAME signs up
// with Event So-Ok in Jangan and plays: monsters with real blows, the key, the
// door, the flag from the white pole to the own one. Before the names, for a
// player at a real client to have a part in it: wait=S keeps the bots off the
// keys and the flag for S seconds of play, hunt=NAME has NAME's enemies kill
// that player from then on, quit=S has them leave after S seconds.

const (
	refSoOk    = 3861
	refKey     = 24135
	refCtfPole = 24136 // blue, red, white; each with the flag one above
	refFlag    = 24142
)

type capBot struct {
	*arenaBot
	team  uint8
	doors [2]bool
	wait  time.Duration
	quit  time.Duration
	hunt  string
	began time.Time
}

func (c *capBot) tap(p *proto.Packet) {
	c.arenaBot.tap(p)
	if p.Opcode != ctf.OpNews || len(p.Data) == 0 {
		return
	}
	d := p.Data
	c.pmu.Lock()
	defer c.pmu.Unlock()
	if !c.quiet && !(len(d) > 1 && d[0] == 0xff && (d[1] == 0x0e || d[1] == 0xf0)) {
		c.say("news %x", d)
	}
	switch {
	case d[0] == 0x08:
		c.playing, c.began = true, time.Now()
	case d[0] == 0x09:
		c.over = true
	case len(d) > 2 && d[0] == 0xff && d[1] == 0xf0:
		c.team = d[2]
	case len(d) > 6 && d[0] == 0xff && d[1] == 0x0b:
		c.doors[d[6]&1] = true
	case len(d) > 4 && d[0] == 0xff && d[1] == 0x09:
		c.carrying = string(d[4:]) == c.b.name
	case len(d) > 1 && d[0] == 0xff && (d[1] == 0x0f || d[1] == 0x10):
		c.carrying = false
	}
}

func (c *capBot) signUp() error {
	rx, ry := worldmap.RegionXY(25000)
	x, z, ok := zoneWorld(worldmap.WorldBucket, rx, ry, 1096, 850)
	if !ok {
		return fmt.Errorf("no place for So-Ok")
	}
	c.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
	time.Sleep(3 * time.Second)
	c.b.mu.Lock()
	uid := c.b.uidByRef[refSoOk]
	c.b.mu.Unlock()
	if uid == 0 {
		return fmt.Errorf("%s: no So-Ok in sight", c.b.name)
	}
	for range 100 {
		for len(c.sel) > 0 {
			<-c.sel
		}
		c.b.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
		select {
		case d := <-c.sel:
			// The NPC's byte is the last one: So-Ok has no arena word.
			if d[len(d)-1] == ctf.MenuJoin {
				c.b.send(ctf.OpRequest, nil)
				time.Sleep(time.Second)
				c.b.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
				return nil
			}
			c.b.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
		case <-time.After(3 * time.Second):
			c.say("no window from So-Ok")
		}
		time.Sleep(3 * time.Second)
	}
	return fmt.Errorf("%s: the sign-up did not open", c.b.name)
}

// walk goes to a place of the dungeon.
func (c *capBot) walk(x, z float64) {
	wx, _, wz := worldmap.DungeonToWorld(x, 0, z)
	c.b.moveTo(float32(wx), c.b.y, float32(wz))
	d := math.Hypot(float64(c.b.x)-wx, float64(c.b.z)-wz)
	time.Sleep(time.Duration(d/100*float64(time.Second)) + 300*time.Millisecond)
	c.b.x, c.b.z = float32(wx), float32(wz)
}

// object is an object of this reference in sight.
func (c *capBot) object(ref uint32) (arenaPole, bool) {
	c.pmu.Lock()
	defer c.pmu.Unlock()
	for _, p := range c.poles {
		if p.ref == ref {
			return p, true
		}
	}
	return arenaPole{}, false
}

func (c *capBot) touch(ref uint32) bool {
	p, ok := c.object(ref)
	if !ok {
		return false
	}
	c.walk(p.x+3, p.z)
	c.b.send(npctalk.OpSelect, npctalk.EncodeEntity(p.uid))
	c.say("touches %d (%#x)", ref, p.uid)
	time.Sleep(time.Second)
	return true
}

func (c *capBot) play() {
	met := map[string]int{}
	killed := 0
	for end := time.Now().Add(40 * time.Minute); time.Now().Before(end); {
		playing, over, _ := c.state()
		c.pmu.Lock()
		team := c.team & 1
		open, played := c.doors[team], time.Since(c.began)
		c.pmu.Unlock()
		own := refCtfPole + 2*uint32(1-team)
		_, planted := c.object(own + 1)
		switch {
		case over:
			c.say("done: %d killed %v", killed, met)
			return
		case !playing:
			time.Sleep(500 * time.Millisecond)
		case c.quit > 0 && played > c.quit && c.enemyOf(c.hunt):
			c.say("leaves")
			c.b.conn.Close()
			return
		case c.hunt != "" && played > c.wait:
			c.strike(c.hunt)
		case !open:
			if played > c.wait && c.touch(refKey) {
				continue
			}
			lair := [2][2]float64{{1314, 255}, {607, 200}}[team]
			c.walk(lair[0]+rand.Float64()*80-40, lair[1]+rand.Float64()*80-40)
			killed += c.sweep(met)
			time.Sleep(time.Second)
		case planted || c.quiet || played < c.wait:
			time.Sleep(3 * time.Second)
		default:
			// Out through the own door to the white pole and back.
			door := [2]float64{1300, 620}[team]
			c.walk(door, 0)
			c.walk(door, -200)
			c.walk(992, -320)
			if c.touch(refCtfPole+5) || c.touch(refFlag) {
				time.Sleep(5 * time.Second)
			}
			if _, _, carrying := c.state(); carrying {
				c.say("carries the flag home")
				c.walk(door, -200)
				c.walk(door, 0)
				c.walk([2]float64{1578, 339}[team], [2]float64{195, 190}[team])
				time.Sleep(time.Second)
				c.touch(own)
				time.Sleep(6 * time.Second)
			} else {
				time.Sleep(5 * time.Second)
			}
		}
	}
}

// enemyOf is whether a player, seen by now, is of the other team.
func (c *capBot) enemyOf(name string) bool {
	c.b.mu.Lock()
	defer c.b.mu.Unlock()
	t, ok := c.b.teams[name]
	return ok && t != ctf.TeamNone && t != c.team
}

// strike hits a player where it was last seen; a team mate only waits.
func (c *capBot) strike(name string) {
	id, ok := c.b.idOf(name)
	if !ok || !c.enemyOf(name) {
		time.Sleep(time.Second)
		return
	}
	c.walk(992, -322)
	for range 20 {
		c.b.send(session.OpAttack, (&session.AttackRequest{CharacterName: c.b.name, TargetMonsterID: id, TargetKind: session.PvPTargetCharacter}).Encode())
		time.Sleep(700 * time.Millisecond)
	}
}

func capflagScenario(addr string, level int, args []string) error {
	var wait, quit time.Duration
	var hunt string
	var names []string
	for _, a := range args {
		k, v, option := strings.Cut(a, "=")
		sec, _ := strconv.Atoi(v)
		switch {
		case !option:
			names = append(names, a)
		case k == "wait":
			wait = time.Duration(sec) * time.Second
		case k == "quit":
			quit = time.Duration(sec) * time.Second
		case k == "hunt":
			hunt = v
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("usage: -mode capflag NAME...")
	}
	var wg sync.WaitGroup
	for i, n := range names {
		b, err := connectAs(addr, strings.ToLower(n), n, level, chinaKit)
		if err != nil {
			return err
		}
		c := &capBot{team: ctf.TeamNone, wait: wait, quit: quit, hunt: hunt, arenaBot: &arenaBot{poles: map[uint32]arenaPole{}, quiet: i > 2, jupRun: &jupRun{b: b, gates: map[uint32]jupGate{},
			lists: make(chan *session.MonsterListResult, 1), sel: make(chan []byte, 4), acks: make(chan []byte, 8), said: map[string]int{}, unhit: map[int64]int{}}}}
		b.tap = c.tap
		b.sink()
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := c.signUp(); err != nil {
				c.say("%v", err)
				return
			}
			c.play()
			time.Sleep(75 * time.Second)
			c.say("in %s at %.0f, %.0f", c.b.zone, c.b.x, c.b.z)
		}()
	}
	wg.Wait()
	return nil
}
