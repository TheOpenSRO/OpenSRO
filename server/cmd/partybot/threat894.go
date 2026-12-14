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
// table's retarget. Both bots go out to a placed species' spot
// (-threat-goto) and A spawns one -monster beside them (/spawn). A tags it
// once and stops swinging; B follows the monster and keeps
// swinging, a click every -threat-every. Each bot prints every
// OpMonsterAttacked and OpMonsterMoved it is sent for that monster, so the
// log shows whom the monster swings at before and after B out-hates A; the
// server's AI trace (OPENSRO_AI_TRACE=1) shows the credits and the
// "retargets" line. Both accounts must be GM accounts (-gm-accounts) for
// /level, /spawn and /heal.

type threatRun struct {
	every  time.Duration
	blows  int
	linger time.Duration
	place  string
}

var threatOpts threatRun

func init() {
	flag.DurationVar(&threatOpts.every, "threat-every", 1500*time.Millisecond, "threat (round 894): the time between B's blows (and after A's)")
	flag.IntVar(&threatOpts.blows, "threat-blows", 10, "threat: how many times B clicks the monster")
	flag.StringVar(&threatOpts.place, "threat-goto", "mangyang", "threat: a placed species whose spot (/goto) the fight is moved to")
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
		mx, mz  float32 // where the monster is going (its last leg's end)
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
					mu.Lock()
					mx, mz = mv.DestX, mv.DestZ
					mu.Unlock()
					fmt.Printf("%s [%s] <- OpMonsterMoved monster %d at %.1f, %.1f to %.1f, %.1f speed %.1f mode %d\n", stamp(), bt.name,
						mv.MonsterID, mv.X, mv.Z, mv.DestX, mv.DestZ, mv.Speed, mv.Mode)
				}
			}
		}
	}
	a.tap, b.tap = watch(a), watch(b)

	// Out of town: where the roster keeps -threat-goto's species (/goto
	// answers its spot), both bots a GM /tp there, 2 units apart, then the step that
	// relocates them, and the arrival protection (6 s) runs out before the
	// first blow. /spawn puts the monster 6 units east of A.
	// The answer names the spot ("going to <name> at x, z in <zone>"); a
	// zone change travels first and so carries no position.
	var gx, gz float32
	for _, bt := range []*bot{a, b} {
		r, err := bt.gm("/goto " + o.place)
		if err != nil {
			return err
		}
		if _, err := fmt.Sscanf(r.Text[strings.LastIndex(r.Text, " at ")+4:], "%f, %f", &gx, &gz); err != nil {
			return fmt.Errorf("/goto %s: no spot in %q", o.place, r.Text)
		}
		fmt.Printf("%s [%s] /goto %s: %s\n", stamp(), bt.name, o.place, r.Text)
	}
	time.Sleep(3 * time.Second)
	for i, bt := range []*bot{a, b} {
		x, z := gx, gz+float32(2*i)
		if _, err := bt.gm(fmt.Sprintf("/tp %.1f %.1f", x, z)); err != nil {
			return err
		}
		time.Sleep(500 * time.Millisecond)
		bt.mu.Lock()
		y := bt.y
		bt.mu.Unlock()
		bt.moveTo(x, y, z)
	}
	time.Sleep(7 * time.Second)
	r, err := a.gm("/spawn " + species + " 1")
	if err != nil {
		return err
	}
	m := spawnIDs.FindStringSubmatch(r.Text)
	if m == nil {
		return fmt.Errorf("cannot read the spawn: %q", r.Text)
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	var sx, sz float32
	if i := strings.Index(r.Text, ") at "); i >= 0 {
		fmt.Sscanf(r.Text[i+5:], "%f, %f", &sx, &sz)
	}
	mu.Lock()
	monster, mx, mz = id, sx, sz
	mu.Unlock()
	fmt.Printf("%s spawned %s #%d: %s; A=%d B=%d\n", stamp(), species, id, r.Text, a.id, b.id)
	time.Sleep(1200 * time.Millisecond)

	// hit clicks the monster once. A click on the monster the keep-up
	// already swings at is answered by nothing, so no answer is no error.
	hit := func(bt *bot) *session.AttackResult {
		bt.send(session.OpAttack, (&session.AttackRequest{CharacterName: bt.name, TargetMonsterID: id}).Encode())
		p, err := bt.awaitOther(session.OpAttackResult, 2*time.Second)
		if err != nil {
			fmt.Printf("%s [%s] click on %d: no answer (the keep-up runs)\n", stamp(), bt.name, id)
			return nil
		}
		ar, err := session.DecodeAttackResult(p.Data)
		if err != nil {
			return nil
		}
		fmt.Printf("%s [%s] BLOW on %d: damage %d, monster HP %d, error %q, died %v\n", stamp(), bt.name, id, ar.MonsterDamage,
			ar.MonsterRemainingHP, ar.Error, ar.MonsterDied)
		return ar
	}
	// A tags the monster once and stops swinging: a click on another
	// player (B, outside any PvP, so refused) ends A's keep-up -- the
	// handler cancels it before it measures a player target. A stays the
	// target, with the little hate of its one blow.
	if ar := hit(a); ar == nil || ar.Error != "" {
		return fmt.Errorf("A's blow: %+v", ar)
	}
	time.Sleep(200 * time.Millisecond)
	a.send(session.OpAttack, (&session.AttackRequest{CharacterName: a.name, TargetMonsterID: b.id, TargetKind: session.PvPTargetCharacter}).Encode())
	if p, err := a.awaitOther(session.OpAttackResult, 2*time.Second); err == nil {
		if ar, err := session.DecodeAttackResult(p.Data); err == nil {
			fmt.Printf("%s [%s] click on player %d (ends the keep-up): error %q\n", stamp(), a.name, b.id, ar.Error)
		}
	}
	time.Sleep(o.every)
	// B follows the monster (its last leg's end, OpMonsterMoved) and keeps
	// swinging: its hate passes A's.
	for i := 0; i < o.blows; i++ {
		mu.Lock()
		x, z := mx, mz
		mu.Unlock()
		b.mu.Lock()
		by := b.y
		b.mu.Unlock()
		b.moveTo(x, by, z+1.5)
		if ar := hit(b); ar != nil && ar.MonsterDied {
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
