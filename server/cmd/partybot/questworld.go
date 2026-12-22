package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// A quest's own world (round 1037): in by the NPC's line or the quest's item,
// the party's other bot ($PARTYBOT_FELLOW) asked along, the bosses fought with
// GM wounds and a real last blow, and the pay.

// worldTap prints what the world says and keeps the monster lists; an
// invitation is accepted.
func worldTap(b *bot, lists chan *session.MonsterListResult) func(*proto.Packet) {
	return func(p *proto.Packet) {
		switch p.Opcode {
		case session.OpMonsterListResult:
			if l, err := session.DecodeMonsterListResult(p.Data); err == nil {
				select {
				case lists <- l:
				default:
				}
			}
		case session.OpChatUpdate:
			if c, err := session.DecodeChatUpdate(p.Data); err == nil && c.Type == session.ChatNPC {
				fmt.Printf("%s [%s] %s says %s\n", time.Now().Format("15:04:05"), b.name, c.Sender, c.Message)
			}
		case quest.OpEventMessage:
			fmt.Printf("%s [%s] notice %q\n", time.Now().Format("15:04:05"), b.name, p.Data)
		case session.OpRequestBox:
			if len(p.Data) > 0 && p.Data[0] == 7 {
				fmt.Printf("%s [%s] asked into the quest's world: % x\n", time.Now().Format("15:04:05"), b.name, p.Data)
				go func() {
					time.Sleep(3 * time.Second)
					b.send(party.OpInvitation, []byte{1, 1})
				}()
			}
		}
	}
}

func (b *bot) sink() {
	go func() {
		for range b.in {
		}
	}()
}

// withFellow makes the party a boss' world asks for.
func (r *questRun) withFellow(q *quest.Quest) error {
	if g := os.Getenv("PARTYBOT_GUEST"); g != "" { // a person's client, by character id
		id, err := strconv.ParseInt(g, 10, 64)
		if err != nil {
			return err
		}
		if _, err := r.goTo(q.StartNPCs[0]); err != nil {
			return err
		}
		fmt.Printf("[%s] asks %s into the party\n", r.b.name, g)
		ask := party.EncodeCreate(party.JIDOf(id), party.Flags(7))
		for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); {
			if err := r.b.send(party.OpCreate, ask); err != nil {
				return err
			}
			for wait := time.After(3 * time.Second); wait != nil; {
				select {
				case p := <-r.b.in:
					if p.Opcode == party.OpCreateAck && len(p.Data) > 0 && p.Data[0] == 1 {
						fmt.Printf("[%s] party formed\n", r.b.name)
						return nil
					}
				case <-wait:
					wait = nil
				}
			}
		}
		return fmt.Errorf("%s did not join the party", g)
	}
	name := os.Getenv("PARTYBOT_FELLOW")
	if name == "" {
		return fmt.Errorf("%s asks for a party: set PARTYBOT_FELLOW", q.Code)
	}
	b, err := connectAs(r.addr, strings.ToLower(name), name, 105, chinaKit)
	if err != nil {
		return err
	}
	f := &questRun{b: b, cat: r.cat, spots: r.spots}
	if _, err := f.questMsg(quest.OpLog, 5*time.Second); err != nil {
		return err
	}
	drain(r.b)
	drain(b)
	for _, o := range []*questRun{r, f} { // beside each other
		if _, err := o.goTo(q.StartNPCs[0]); err != nil {
			return err
		}
	}
	drain(r.b)
	drain(b)
	if err := form(r.b, b, party.Flags(7)); err != nil {
		return err
	}
	if err := f.accept(q); err != nil {
		return err
	}
	b.tap = worldTap(b, make(chan *session.MonsterListResult, 1))
	b.sink()
	r.fellow = f
	return nil
}

func (r *questRun) world(q *quest.Quest) error {
	w := q.Rule.World
	lists := make(chan *session.MonsterListResult, 1)
	r.b.tap = worldTap(r.b, lists)
	r.b.sink()
	was := 0
	if w.ByItem {
		sp := q.Rule.Spots[0]
		rx, ry := worldmap.RegionXY(int(sp.Region))
		if sp.Region&0x8000 != 0 {
			return r.dungeonUse(q, lists)
		}
		x, z, ok := zoneWorld(worldmap.WorldBucket, rx, ry, sp.X, sp.Z)
		if !ok {
			return fmt.Errorf("the place (region %d) is not in the %s frame", sp.Region, r.b.zone)
		}
		for _, o := range []*questRun{r.fellow, r} {
			if o != nil {
				o.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
				o.b.moveTo(float32(x), o.b.y, float32(z))
				time.Sleep(time.Second)
				o.b.moveTo(float32(x), o.b.y, float32(z))
			}
		}
		time.Sleep(time.Second)
		was = r.b.arrivals
		if err := r.useOn(q.Rule.Use, 0); err != nil {
			return err
		}
	} else {
		door := q.CompleteNPC()
		if w.Door != "" {
			door = w.Door
		}
		uid, err := r.goTo(door)
		if err != nil {
			return err
		}
		line, err := r.talk(uid, q)
		if err != nil {
			return err
		}
		r.b.send(quest.OpTalkAnswer, []byte{byte(quest.RespListBase + line)})
		if _, err := r.questMsg(quest.OpTalkPage, 3*time.Second); err != nil {
			return err
		}
		was = r.b.arrivals
		r.b.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
	}
	if w.Shape == "scene" || w.Shape == "escort" {
		return r.story(q, was, lists)
	}
	return r.fight(q, was, lists)
}

// story sits through q's scene, or walks with its companion, and goes on into
// the quests that follow by themselves (round 1038).
func (r *questRun) story(q *quest.Quest, was int, lists chan *session.MonsterListResult) error {
	for {
		w := q.Rule.World
		for i := 0; r.b.arrivals == was; i++ {
			if i > 100 {
				return fmt.Errorf("never entered %s", w.World)
			}
			time.Sleep(200 * time.Millisecond)
		}
		in := r.b.arrivals
		fmt.Printf("%s == %s in %s at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), q.Code, r.b.zone, r.b.x, r.b.y, r.b.z)
		if w.Shape == "escort" {
			time.Sleep(time.Duration(w.SceneSecs+70) * time.Second) // the first attackers too
			r.b.gm("/heal")
			r.b.send(session.OpMonsterList, (&session.CharacterNameRequest{Name: r.b.name}).Encode())
			select {
			case l := <-lists:
				for _, m := range l.Monsters {
					fmt.Printf("%s %s level %d HP %d at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), m.CodeName, m.Level, m.MaxHP, m.X, m.Y, m.Z)
				}
			case <-time.After(3 * time.Second):
			}
			sp := q.Rule.Spots[0]
			x, y, z := worldmap.DungeonToWorld(sp.X, sp.Y, sp.Z)
			for range 2 {
				r.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
				r.b.moveTo(float32(x), float32(y), float32(z))
				time.Sleep(time.Second)
			}
			fmt.Printf("%s at the place\n", time.Now().Format("15:04:05"))
			time.Sleep(time.Second)
			in = r.b.arrivals // the GM's jumps arrive too
		}
		for end := time.Now().Add(time.Duration(w.SceneSecs+w.AfterSecs+60) * time.Second); r.b.arrivals == in; time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				return fmt.Errorf("never came out of %s", w.World)
			}
		}
		fmt.Printf("%s == %s over, now in %s at %.0f, %.0f\n", time.Now().Format("15:04:05"), q.Code, r.b.zone, r.b.x, r.b.z)
		if w.Next == "" {
			if w.Auto {
				fmt.Printf("== %s done\n", q.Code)
				return nil
			}
			time.Sleep(3 * time.Second)
			return r.finish(q)
		}
		q, was = r.cat.ByCode[w.Next], in
	}
}

// dungeonUse goes to the item's place in a dungeon and uses it there.
func (r *questRun) dungeonUse(q *quest.Quest, lists chan *session.MonsterListResult) error {
	sp := q.Rule.Spots[0]
	zone := worldmap.DungeonZone(int(sp.Region))
	for _, o := range []*questRun{r.fellow, r} {
		if res, err := o.b.gm("/goto " + zone); err != nil {
			return err
		} else {
			fmt.Printf("[%s] %s\n", o.b.name, res.Text)
		}
		o.b.send(session.OpChangeZone, (&session.ChangeZoneRequest{Zone: zone}).Encode())
		time.Sleep(4 * time.Second)
		for range 2 {
			x, y, z := worldmap.DungeonToWorld(sp.X, sp.Y, sp.Z)
			o.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
			o.b.moveTo(float32(x), float32(y), float32(z))
			time.Sleep(time.Second)
		}
	}
	was := r.b.arrivals
	if err := r.useOn(q.Rule.Use, 0); err != nil {
		return err
	}
	return r.fight(q, was, lists)
}

// fight waits for the world and wins it.
func (r *questRun) fight(q *quest.Quest, was int, lists chan *session.MonsterListResult) error {
	w := q.Rule.World
	for i := 0; r.b.arrivals == was; i++ {
		if i > 100 {
			return fmt.Errorf("never entered %s", w.World)
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Printf("%s == in %s at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), r.b.zone, r.b.x, r.b.y, r.b.z)
	in := r.b.arrivals
	if w.Shape == "ghost" { // only a berserk blow counts
		r.b.gm("/hwan 5")
	}
	for i := range 6 { // a few steps: a boss comes on walked ground
		time.Sleep(1200 * time.Millisecond)
		r.b.moveTo(r.b.x, r.b.y, r.b.z+float32(i)*30)
	}
	foes := []string{w.Boss}
	for _, st := range w.Stages {
		foes = append(foes, st.Monster)
	}
	known, killed, quiet := map[int64]bool{}, 0, time.Now()
	for r.b.arrivals == in && time.Since(quiet) < 100*time.Second {
		r.b.gm("/heal")
		r.b.send(session.OpMonsterList, (&session.CharacterNameRequest{Name: r.b.name}).Encode())
		var l *session.MonsterListResult
		select {
		case l = <-lists:
		case <-time.After(3 * time.Second):
			continue
		}
		var foe *session.MonsterSnapshot
		for i, m := range l.Monsters {
			if !known[m.ID] {
				known[m.ID] = true
				fmt.Printf("%s [%s] %s #%d level %d HP %d at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), r.b.name, m.CodeName, m.ID, m.Level, m.MaxHP, m.X, m.Y, m.Z)
			}
			if slices.Contains(foes, m.CodeName) && m.HP > 0 {
				foe = &l.Monsters[i]
			}
		}
		if foe == nil {
			time.Sleep(time.Second)
			continue
		}
		quiet = time.Now()
		r.b.moveTo(foe.X+1, foe.Y, foe.Z)
		if foe.HP > 1 {
			r.b.gm(fmt.Sprintf("/damage %d %d", foe.HP-1, foe.ID))
		}
		if w.Shape == "ghost" {
			r.b.send(session.OpBerserk, (&session.CharacterNameRequest{Name: r.b.name}).Encode())
		}
		time.Sleep(700 * time.Millisecond)
		r.b.send(session.OpAttack, (&session.AttackRequest{CharacterName: r.b.name, TargetMonsterID: foe.ID}).Encode())
		if p, err := r.b.awaitOther(session.OpAttackResult, 3*time.Second); err == nil {
			if ar, err := session.DecodeAttackResult(p.Data); err == nil && ar.MonsterDied {
				killed++
				fmt.Printf("%s [%s] killed %s #%d\n", time.Now().Format("15:04:05"), r.b.name, foe.CodeName, foe.ID)
				if killed == max(1, len(w.Stages)) {
					break
				}
				if w.Stages[0].World != "" { // the next one has its own world
					for i := 0; i < 500 && r.b.arrivals == in; i++ {
						time.Sleep(200 * time.Millisecond)
					}
					in, quiet = r.b.arrivals, time.Now()
					fmt.Printf("%s == on in %s at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), r.b.zone, r.b.x, r.b.y, r.b.z)
					for i := range 6 {
						time.Sleep(1200 * time.Millisecond)
						r.b.moveTo(r.b.x, r.b.y, r.b.z+float32(i)*30)
					}
				}
			}
		}
	}
	if killed < max(1, len(w.Stages)) {
		return fmt.Errorf("%d of %d bosses dead", killed, max(1, len(w.Stages)))
	}
	// The gate the script leaves, else the world's end.
	for i := 0; i < 900 && r.b.arrivals == in; i++ {
		r.b.mu.Lock()
		uid := r.b.uidByRef[r.gateRef]
		r.b.mu.Unlock()
		if uid != 0 && i%20 == 10 {
			fmt.Printf("%s [%s] the gate %d\n", time.Now().Format("15:04:05"), r.b.name, uid)
			r.b.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
			r.b.send(proto.OpTeleportUse, append(binary.LittleEndian.AppendUint32(nil, uid), 3, 0))
		}
		time.Sleep(200 * time.Millisecond)
	}
	if r.b.arrivals == in {
		return fmt.Errorf("never came out of %s", w.World)
	}
	fmt.Printf("%s == back in %s at %.0f, %.0f\n", time.Now().Format("15:04:05"), r.b.zone, r.b.x, r.b.z)
	if r.fellow != nil {
		time.Sleep(3 * time.Second)
		fmt.Printf("[%s] now in %s\n", r.fellow.b.name, r.fellow.b.zone)
	}
	if q.Rule.Give != "" {
		_, n, err := r.held(q.Rule.Give)
		fmt.Printf("[%s] holds %d %s (%v)\n", r.b.name, n, q.Rule.Give, err)
	}
	return r.finish(q)
}

// call uses a summon's item at its place and fights what comes, until the
// quest has what it asks for.
func (r *questRun) call(q *quest.Quest) error {
	lists := make(chan *session.MonsterListResult, 1)
	r.b.tap = worldTap(r.b, lists)
	defer func() { r.b.tap = nil }()
	sp := q.Rule.Spots[0]
	rx, ry := worldmap.RegionXY(int(sp.Region))
	x, z, ok := zoneWorld(worldmap.WorldBucket, rx, ry, sp.X, sp.Z)
	if !ok {
		return fmt.Errorf("the place is not in the %s frame", r.b.zone)
	}
	r.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
	for range 2 {
		r.b.moveTo(float32(x), r.b.y, float32(z))
		time.Sleep(time.Second)
	}
	need := quest.Required(q.Missions[0])
	for got, try := 0, 0; got < need; try++ {
		if try > 12*need {
			return fmt.Errorf("%d of %d after %d calls", got, need, try)
		}
		if _, n, _ := r.held(q.Rule.Use); n == 0 {
			r.b.gm(fmt.Sprintf("/give %d 5", questItems()[q.Rule.Use]))
		}
		if err := r.useOn(q.Rule.Use, 0); err != nil {
			return err
		}
		time.Sleep(time.Second)
		var foe *session.MonsterSnapshot
		r.b.send(session.OpMonsterList, (&session.CharacterNameRequest{Name: r.b.name}).Encode())
		select {
		case l := <-lists:
			for i, m := range l.Monsters {
				if m.CodeName == q.Rule.Targets[0] && m.HP > 0 {
					foe = &l.Monsters[i]
				}
			}
		case <-time.After(3 * time.Second):
		}
		if foe == nil {
			fmt.Printf("[%s] nothing came\n", r.b.name)
			continue
		}
		fmt.Printf("[%s] called %s #%d\n", r.b.name, foe.CodeName, foe.ID)
		r.b.moveTo(foe.X+1, foe.Y, foe.Z)
		r.b.gm(fmt.Sprintf("/damage %d %d", foe.HP-1, foe.ID))
		for range 30 {
			r.b.send(session.OpAttack, (&session.AttackRequest{CharacterName: r.b.name, TargetMonsterID: foe.ID}).Encode())
			p, err := r.b.awaitOther(session.OpAttackResult, 3*time.Second)
			if err != nil {
				continue
			}
			if ar, err := session.DecodeAttackResult(p.Data); err == nil && ar.MonsterDied {
				break
			}
			time.Sleep(600 * time.Millisecond)
		}
		if p, err := r.questMsg(quest.OpUpdate, 2*time.Second); err == nil && p.Data[0] == quest.UpdateChange {
			got++
		}
		r.b.moveTo(float32(x), r.b.y, float32(z))
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}
