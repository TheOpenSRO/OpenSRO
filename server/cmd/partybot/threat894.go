package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// Round 894 (-mode threat): two players on one monster, for the threat
// table's retarget. A goes to where the species lives (/goto), spawns one
// (/spawn), and both bots stand at it, a few units either side. A lands ONE
// blow; B then lands one every -threat-every. Each bot prints every
// OpMonsterAttacked and OpMonsterMoved it is sent for that monster, so the
// log shows whom the monster swings at before and after B out-hates A; the
// server's AI trace (OPENSRO_AI_TRACE=1) shows the credits and the
// "retargets" line. Both accounts must be GM accounts (-gm-accounts) for
// /level, /goto, /spawn, /tp and /heal.

type threatRun struct {
	every  time.Duration
	blows  int
	linger time.Duration
}

var threatOpts threatRun

func init() {
	flag.DurationVar(&threatOpts.every, "threat-every", 1500*time.Millisecond, "threat (round 894): the time between B's blows (and after A's)")
	flag.IntVar(&threatOpts.blows, "threat-blows", 6, "threat: how many blows B lands")
	flag.DurationVar(&threatOpts.linger, "threat-linger", 10*time.Second, "threat: how long the bots watch after B's last blow")
}

func threatScenario(addr, prefix, species string, level int, o threatRun) error {
	a, err := connect(addr, strings.ToLower(prefix)+"a", prefix+"A", level)
	if err != nil {
		return err
	}
	b, err := connect(addr, strings.ToLower(prefix)+"b", prefix+"B", level)
	if err != nil {
		return err
	}
	var (
		mu      sync.Mutex
		monster int64
		swings  = map[string]map[int64]int{}
	)
	watch := func(bt *bot) func(*proto.Packet) {
		return func(p *proto.Packet) {
			mu.Lock()
			id := monster
			mu.Unlock()
			if id == 0 {
				return
			}
			switch p.Opcode {
			case session.OpMonsterAttacked:
				if s, err := session.DecodeMonsterAttacked(p.Data); err == nil && s.MonsterID == id {
					who := "A"
					if s.TargetCharacterID == b.id {
						who = "B"
					}
					mu.Lock()
					if swings[bt.name] == nil {
						swings[bt.name] = map[int64]int{}
					}
					swings[bt.name][s.TargetCharacterID]++
					mu.Unlock()
					fmt.Printf("%s [%s] <- OpMonsterAttacked monster %d -> target %d (%s) damage %d hp %d\n", stamp(), bt.name,
						s.MonsterID, s.TargetCharacterID, who, s.Damage, s.TargetHP)
				}
			case session.OpMonsterMoved:
				if mv, err := session.DecodeMonsterMoved(p.Data); err == nil && mv.MonsterID == id {
					fmt.Printf("%s [%s] <- OpMonsterMoved monster %d at %.1f, %.1f to %.1f, %.1f speed %.1f mode %d\n", stamp(), bt.name,
						mv.MonsterID, mv.X, mv.Z, mv.DestX, mv.DestZ, mv.Speed, mv.Mode)
				}
			}
		}
	}
	a.tap, b.tap = watch(a), watch(b)

	g, err := a.gm("/goto " + species)
	if err != nil {
		return err
	}
	if !g.HasPos {
		return fmt.Errorf("/goto %s: no position: %q", species, g.Text)
	}
	x, z := g.X, g.Z
	time.Sleep(1500 * time.Millisecond)
	if _, err := b.gm(fmt.Sprintf("/goto %s", species)); err != nil {
		return err
	}
	time.Sleep(1500 * time.Millisecond)
	r, err := a.gm("/spawn " + species + " 1")
	if err != nil {
		return err
	}
	m := spawnIDs.FindStringSubmatch(r.Text)
	if m == nil {
		return fmt.Errorf("cannot read the spawn: %q", r.Text)
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	mu.Lock()
	monster = id
	mu.Unlock()
	fmt.Printf("%s spawned %s #%d at about %.1f, %.1f: %s; A=%d B=%d\n", stamp(), species, id, x, z, r.Text, a.id, b.id)
	// A a few units east of the spawn, B a few west.
	if _, err := a.gm(fmt.Sprintf("/tp %.1f %.1f", x+4, z)); err != nil {
		return err
	}
	if _, err := b.gm(fmt.Sprintf("/tp %.1f %.1f", x-4, z)); err != nil {
		return err
	}
	time.Sleep(1200 * time.Millisecond)

	hit := func(bt *bot) (*session.AttackResult, error) {
		bt.send(session.OpAttack, (&session.AttackRequest{CharacterName: bt.name, TargetMonsterID: id}).Encode())
		p, err := bt.awaitOther(session.OpAttackResult, 5*time.Second)
		if err != nil {
			return nil, err
		}
		ar, err := session.DecodeAttackResult(p.Data)
		if err != nil {
			return nil, err
		}
		fmt.Printf("%s [%s] BLOW on %d: damage %d, monster HP %d, error %q, died %v\n", stamp(), bt.name, id, ar.MonsterDamage,
			ar.MonsterRemainingHP, ar.Error, ar.MonsterDied)
		return ar, nil
	}
	if ar, err := hit(a); err != nil || ar.Error != "" {
		return fmt.Errorf("A's blow: %+v %v", ar, err)
	}
	time.Sleep(o.every)
	for i := 0; i < o.blows; i++ {
		ar, err := hit(b)
		if err != nil {
			return err
		}
		if ar.MonsterDied {
			break
		}
		a.gm("/heal")
		b.gm("/heal")
		time.Sleep(o.every)
	}
	end := time.Now().Add(o.linger)
	for time.Now().Before(end) {
		a.gm("/heal")
		b.gm("/heal")
		time.Sleep(time.Second)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, bt := range []*bot{a, b} {
		fmt.Printf("SUMMARY [%s] swings seen: at A %d, at B %d\n", bt.name, swings[bt.name][a.id], swings[bt.name][b.id])
	}
	return nil
}
