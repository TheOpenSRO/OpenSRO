package main

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The quest run (round 785): one character takes real quests from the right
// NPC, does them and is paid, on the server's real wire.
//
//	partybot -mode quest -addr HOST:PORT -name Q -race china|europe -level N \
//	         -quests-dir DIR -npcs-csv npcs.csv -npcpos-csv npcpos.csv QUEST [QUEST...]
//
// The character walks nowhere: a GM /tp puts it beside each NPC (from the
// NPC table and npcpos), kills are GM-spawned monsters of the mission's own
// species brought to 1 HP by /damage and finished with a real blow, and
// every quest message is printed.

func isQuestOp(op uint16) bool {
	switch op {
	case quest.OpUpdate, quest.OpTalkPage, quest.OpRewardWindow, quest.OpTakeRewardResult, quest.OpMark, quest.OpUnmark,
		quest.OpLog, quest.OpAbandonResult, quest.OpClaimResult, quest.OpUseBar, quest.OpEventMessage, session.OpInventoryListResult, npctalk.OpSelectResult, npctalk.OpOpenResult, npctalk.OpEndResult,
		charmsg.OpCharInfo:
		return true
	}
	return false
}

type npcSpot struct {
	refID  uint32
	region int
	x, z   float64
}

func loadNPCSpots(npcsCSV, npcposCSV string) (map[string][]npcSpot, error) {
	read := func(p string) ([][]string, error) {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return csv.NewReader(f).ReadAll()
	}
	npcs, err := read(npcsCSV)
	if err != nil {
		return nil, err
	}
	pos, err := read(npcposCSV)
	if err != nil {
		return nil, err
	}
	codeOf := map[string]string{}
	for _, r := range npcs[1:] {
		codeOf[r[0]] = r[1]
	}
	out := map[string][]npcSpot{}
	for _, r := range pos[1:] {
		code, ok := codeOf[r[0]]
		if !ok {
			continue
		}
		id, _ := strconv.Atoi(r[0])
		reg, _ := strconv.Atoi(r[1])
		x, _ := strconv.ParseFloat(r[2], 64)
		z, _ := strconv.ParseFloat(r[4], 64)
		out[code] = append(out[code], npcSpot{refID: uint32(id), region: reg, x: x, z: z})
	}
	return out, nil
}

// zoneWorld is worldmap.ToZoneWorld, and under -full-map (the one world
// frame, worldmap.WorldBucket) worldmap.ToWorld at WorldOrigin (round 802).
func zoneWorld(zone string, rx, ry int, x, z float64) (float64, float64, bool) {
	if zone == worldmap.WorldBucket {
		wx, wz := worldmap.ToWorld(rx, ry, x, z, worldmap.WorldOrigin[0], worldmap.WorldOrigin[1])
		return wx, wz, true
	}
	return worldmap.ToZoneWorld(zone, rx, ry, x, z)
}

type questRun struct {
	b       *bot
	cat     *quest.Catalog
	spots   map[string][]npcSpot
	gold    int64
	addr    string
	gateRef uint32
	fellow  *questRun
}

// questMsg waits for the next quest-side message with op (others are printed
// and skipped).
func (r *questRun) questMsg(op uint16, d time.Duration) (*proto.Packet, error) {
	deadline := time.After(d)
	for {
		select {
		case p, open := <-r.b.quest:
			if !open {
				return nil, fmt.Errorf("connection closed waiting for 0x%04x", op)
			}
			r.print(p)
			if p.Opcode == op {
				return p, nil
			}
		case <-deadline:
			return nil, fmt.Errorf("%s: no 0x%04x within %v", r.b.name, op, d)
		}
	}
}

func readStr(b []byte) (string, []byte) {
	if len(b) < 2 {
		return "", nil
	}
	n := int(binary.LittleEndian.Uint16(b))
	if len(b) < 2+n {
		return "", nil
	}
	return string(b[2 : 2+n]), b[2+n:]
}

func (r *questRun) print(p *proto.Packet) {
	name := r.b.name
	switch p.Opcode {
	case quest.OpUpdate:
		kind, id := p.Data[0], binary.LittleEndian.Uint32(p.Data[1:])
		q := r.cat.ByID[int64(id)]
		code := "?"
		if q != nil {
			code = q.Code
		}
		line := fmt.Sprintf("[%s] <- 0x30D5 kind %d quest %d %s", name, kind, id, code)
		if (kind == 1 || kind == 2) && len(p.Data) > 9 {
			b := p.Data[5:]
			if b[2]&4 != 0 { // the time left (round 1035)
				t := binary.LittleEndian.Uint32(b[3:])
				line += fmt.Sprintf(" time %02d:%02d (%#x)", t>>15&31, t>>20&63, t)
				b = append(append([]byte{}, b[:3]...), b[7:]...)
			}
			status := b[3]
			n := int(b[4])
			b = b[5:]
			line += fmt.Sprintf(" status %d missions:", status)
			for i := 0; i < n && len(b) > 2; i++ {
				idx, open := b[0], b[1]
				var text string
				text, b = readStr(b[2:])
				m := int(b[0])
				vals := []string{}
				for j := 0; j < m; j++ {
					vals = append(vals, strconv.Itoa(int(binary.LittleEndian.Uint32(b[1+4*j:]))))
				}
				b = b[1+4*m:]
				line += fmt.Sprintf(" [%d %s open=%d count=%s]", idx, text, open, strings.Join(vals, ","))
			}
		}
		fmt.Println(line)
	case quest.OpTalkPage:
		text, rest := readStr(p.Data[1:])
		line := fmt.Sprintf("[%s] <- 0x30D4 type %d %s", name, p.Data[0], text)
		if p.Data[0] == quest.PageList && len(rest) > 0 {
			n := int(rest[0])
			rest = rest[1:]
			for i := 0; i < n; i++ {
				var l string
				l, rest = readStr(rest)
				line += fmt.Sprintf(" | %d. %s", i+1, l)
			}
		}
		fmt.Println(line)
	case quest.OpRewardWindow:
		text, _ := readStr(p.Data[5:])
		fmt.Printf("[%s] <- 0x3514 reward window quest %d %s\n", name, binary.LittleEndian.Uint32(p.Data), text)
	case quest.OpTakeRewardResult:
		fmt.Printf("[%s] <- 0xB515 % x\n", name, p.Data)
	case quest.OpLog:
		fmt.Printf("[%s] <- 0x00B1 quest log %d bytes: % x\n", name, len(p.Data), p.Data[:min(len(p.Data), 16)])
	case charmsg.OpCharInfo:
		if g, _, err := charmsg.DecodeGold(p.Data); err == nil {
			fmt.Printf("[%s] <- 0x304E gold %d\n", name, g)
			r.gold = g
		}
	case quest.OpUseBar:
		fmt.Printf("[%s] <- 0x30DA bar quest %d, %d s\n", name, binary.LittleEndian.Uint32(p.Data), p.Data[4])
	case quest.OpEventMessage:
		key, _ := readStr(p.Data)
		fmt.Printf("[%s] <- 0x30EC %s\n", name, key)
	case session.OpInventoryListResult:
	case quest.OpMark, quest.OpUnmark:
		// many; not printed one by one
	default:
		fmt.Printf("[%s] <- 0x%04x % x\n", name, p.Opcode, p.Data[:min(len(p.Data), 24)])
	}
}

// goTo teleports beside the NPC code and returns its unique id, read off the
// NPC spawns that arrive.
func (r *questRun) goTo(code string) (uint32, error) {
	if strings.HasPrefix(r.b.zone, "dungeon/") { // out of the ground first
		if _, err := r.b.gm("/goto jangan"); err != nil {
			return 0, err
		}
		time.Sleep(2 * time.Second)
	}
	spots := r.spots[code]
	if len(spots) == 0 {
		return 0, fmt.Errorf("no placement of %s in npcpos", code)
	}
	var target npcSpot
	var x, z float64
	found := false
	for _, s := range spots {
		rx, ry := worldmap.RegionXY(s.region)
		if wx, wz, ok := zoneWorld(worldmap.WorldBucket, rx, ry, s.x, s.z); ok {
			target, x, z, found = s, wx, wz, true
			break
		}
	}
	if !found {
		return 0, fmt.Errorf("%s is not in the %s frame", code, r.b.zone)
	}
	res, err := r.b.gm(fmt.Sprintf("/tp %.1f %.1f", x+8, z))
	if err != nil {
		return 0, err
	}
	fmt.Printf("[%s] /tp %.0f %.0f for %s: %s\n", r.b.name, x+8, z, code, res.Text)
	// The /tp only tells a client where to stand; the client then moves
	// there (botMode's note).
	r.b.moveTo(float32(x+8), r.b.y, float32(z))
	for i := 0; i < 30; i++ {
		time.Sleep(200 * time.Millisecond)
		r.b.mu.Lock()
		uid, ok := r.b.uidByRef[target.refID]
		r.b.mu.Unlock()
		if ok {
			// Said again once there: the first may cross the zone's change.
			time.Sleep(700 * time.Millisecond)
			r.b.moveTo(float32(x+8), r.b.y, float32(z))
			time.Sleep(700 * time.Millisecond)
			fmt.Printf("[%s] beside %s (uid %d)\n", r.b.name, code, uid)
			return uid, nil
		}
	}
	r.b.mu.Lock()
	seen := len(r.b.uidByRef)
	r.b.mu.Unlock()
	return 0, fmt.Errorf("%s (ref %d) did not spawn near %.0f, %.0f (%d NPCs spawned since the /tp)", code, target.refID, x, z, seen)
}

// talk opens the NPC's talk page and returns the line for quest q (0-based).
func (r *questRun) talk(uid uint32, q *quest.Quest) (int, error) {
	r.b.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
	p, err := r.questMsg(npctalk.OpSelectResult, 3*time.Second)
	if err != nil {
		return 0, err
	}
	sel, err := npctalk.DecodeSelectNPC(p.Data)
	if err != nil {
		return 0, fmt.Errorf("select refused % x", p.Data)
	}
	if !strings.Contains(string(sel.IDs), string([]byte{npctalk.IDTalk})) {
		return 0, fmt.Errorf("the NPC offers no talk (ids % x)", sel.IDs)
	}
	r.b.send(npctalk.OpOpen, npctalk.EncodeOpen(uid, npctalk.IDTalk))
	if _, err := r.questMsg(npctalk.OpOpenResult, 3*time.Second); err != nil {
		return 0, err
	}
	p, err = r.questMsg(quest.OpTalkPage, 3*time.Second)
	if err != nil {
		return 0, err
	}
	_, rest := readStr(p.Data[1:])
	n := int(rest[0])
	rest = rest[1:]
	for i := 0; i < n; i++ {
		var l string
		l, rest = readStr(rest)
		if l == q.TextName {
			return i, nil
		}
	}
	return 0, fmt.Errorf("%s is not on the page", q.Code)
}

func (r *questRun) end(uid uint32) {
	r.b.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
	r.questMsg(npctalk.OpEndResult, 2*time.Second)
}

// accept takes q from its NPC.
func (r *questRun) accept(q *quest.Quest) error {
	uid, err := r.goTo(q.StartNPCs[0])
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
	r.b.send(quest.OpTalkAnswer, []byte{quest.RespAccept})
	if _, err := r.questMsg(quest.OpUpdate, 3*time.Second); err != nil {
		return err
	}
	r.questMsg(quest.OpTalkPage, 3*time.Second)
	r.end(uid)
	return nil
}

// do runs one quest from acceptance to reward.
func (r *questRun) do(code string) error {
	q := r.cat.ByCode[code]
	if q == nil {
		return fmt.Errorf("no quest %s in the catalogue", code)
	}
	fmt.Printf("== %s (id %d, level %d, %s): start %v, complete %s, %d missions, reward gold %d EXP %d skill EXP %d items %v\n",
		q.Code, q.ID, q.Level, q.Source, q.StartNPCs, q.CompleteNPC(), len(q.Missions), q.Reward.Gold, q.Reward.Exp, q.Reward.SPExp, q.Reward.Items)
	if q.Rule != nil && q.Rule.World != nil && q.Rule.World.Party {
		if err := r.withFellow(q); err != nil {
			return err
		}
	}
	uid, err := r.goTo(q.StartNPCs[0])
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
	if q.Rule != nil && q.Rule.Kind == quest.RuleTalk { // the conversation is the quest
		for range q.Rule.Pages {
			r.b.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
			if p, err := r.questMsg(quest.OpTalkPage, 1500*time.Millisecond); err != nil || p == nil {
				break
			}
		}
		fmt.Printf("== %s talked to its end\n", q.Code)
		return nil
	}
	r.b.send(quest.OpTalkAnswer, []byte{quest.RespAccept})
	if _, err := r.questMsg(quest.OpUpdate, 3*time.Second); err != nil {
		return err
	}
	r.questMsg(quest.OpTalkPage, 3*time.Second)
	r.end(uid)
	if q.Rule != nil && q.Rule.World != nil {
		return r.world(q)
	}
	if q.Rule != nil {
		if done, err := r.rule(q); err != nil || done {
			return err
		}
	}
	// The fights are away from the town: "x z", $PARTYBOT_FIELD.
	if f := os.Getenv("PARTYBOT_FIELD"); f != "" {
		var x, z float32
		if _, err := fmt.Sscan(f, &x, &z); err != nil {
			return err
		}
		if _, err := r.b.gm("/tp " + f); err != nil {
			return err
		}
		for i := 0; i < 2; i++ { // the first may cross the zone's change
			r.b.moveTo(x, r.b.y, z)
			time.Sleep(time.Second)
		}
	}
	for _, m := range q.Missions {
		if m.Aux {
			continue
		}
		switch m.Type {
		case quest.MissionKillMonster, quest.MissionGatherFromMonster:
			need := quest.Required(m)
			got, misses := 0, 0
			for kills := 0; got < need && kills < need*30+20; kills++ {
				if _, err := r.b.kill(m.Targets[0]); err != nil {
					if misses++; misses > 5 {
						return err
					}
					continue
				}
				if p, err := r.questMsg(quest.OpUpdate, 1500*time.Millisecond); err == nil && p.Data[0] == quest.UpdateChange {
					got++
				}
			}
			if got < need {
				return fmt.Errorf("%s mission %d: %d of %d after the kills", q.Code, m.Index, got, need)
			}
		case quest.MissionDeliverItem, quest.MissionDialog:
			npc := m.NPC
			if m.Type == quest.MissionDialog {
				npc = q.CompleteNPC()
			}
			uid, err := r.goTo(npc)
			if err != nil {
				return err
			}
			line, err := r.talk(uid, q)
			if err != nil {
				return err
			}
			r.b.send(quest.OpTalkAnswer, []byte{byte(quest.RespListBase + line)})
			if _, err := r.questMsg(quest.OpUpdate, 3*time.Second); err != nil {
				return err
			}
			if npc != q.CompleteNPC() {
				r.questMsg(quest.OpTalkPage, 2*time.Second)
				r.end(uid)
			} else {
				return r.claim(uid, q, true)
			}
		}
	}
	uid, err = r.goTo(q.CompleteNPC())
	if err != nil {
		return err
	}
	return r.claim(uid, q, false)
}

// questItems names the item ids of the codes the quests use (round 1035):
// "id,code" lines, $PARTYBOT_ITEMS.
func questItems() map[string]int64 {
	out := map[string]int64{}
	b, _ := os.ReadFile(os.Getenv("PARTYBOT_ITEMS"))
	for _, l := range strings.Split(string(b), "\n") {
		if id, code, ok := strings.Cut(strings.TrimSpace(l), ","); ok {
			out[code], _ = strconv.ParseInt(id, 10, 64)
		}
	}
	return out
}

// held is the bag's first slot of an item (-1: none) and how many it has.
func (r *questRun) held(code string) (int, int, error) {
	r.b.send(session.OpInventoryList, (&session.CharacterNameRequest{Name: r.b.name}).Encode())
	p, err := r.questMsg(session.OpInventoryListResult, 3*time.Second)
	if err != nil {
		return -1, 0, err
	}
	list, err := session.DecodeInventoryListResult(p.Data)
	if err != nil {
		return -1, 0, err
	}
	slot, n := -1, 0
	for _, s := range list.Slots {
		if s.ItemID == questItems()[code] {
			if slot < 0 {
				slot = s.Slot
			}
			n += s.Quantity
		}
	}
	return slot, n, nil
}

// useOn uses a quest item, on a monster when id is not 0.
func (r *questRun) useOn(code string, id int64) error {
	slot, _, err := r.held(code)
	if err != nil || slot < 0 {
		return fmt.Errorf("no %s in the bag (%v)", code, err)
	}
	req := session.UseItemRequest{CharacterName: r.b.name, InventorySlot: int32(slot)}
	if id != 0 {
		req.Option, req.Target = session.UseOptionMonster, uint32(id)
	}
	return r.b.send(session.OpUseItem, req.Encode())
}

// rule does what a quest asks beside its missions (round 1035): the uses at a
// place, the captures. done reports a quest claimed on the way.
func (r *questRun) rule(q *quest.Quest) (bool, error) {
	ru := q.Rule
	switch ru.Kind {
	case quest.RulePlace:
		if _, n, err := r.held(ru.Use); err != nil {
			return false, err
		} else if n < ru.Need {
			if res, err := r.b.gm(fmt.Sprintf("/give %d %d", questItems()[ru.Use], 3*ru.Need)); err != nil {
				return false, err
			} else {
				fmt.Printf("[%s] %s\n", r.b.name, res.Text)
			}
		}
		if err := r.useOn(ru.Use, 0); err != nil { // away from the place
			return false, err
		}
		r.questMsg(quest.OpEventMessage, 2*time.Second)
		for try := 0; try < 60*ru.Need; try++ {
			_, n, err := r.held(ru.Give)
			if err != nil {
				return false, err
			}
			fmt.Printf("[%s] %d of %d %s\n", r.b.name, n, ru.Need, ru.Give)
			if n >= ru.Need {
				return false, nil
			}
			if _, left, _ := r.held(ru.Use); left == 0 { // a failed try takes it
				r.b.gm(fmt.Sprintf("/give %d 5", questItems()[ru.Use]))
			}
			r.b.gm("/heal")
			sp := ru.Spots[0]
			if ru.InTurn {
				sp = ru.Spots[n]
			}
			rx, ry := worldmap.RegionXY(int(sp.Region))
			x, z, ok := zoneWorld(worldmap.WorldBucket, rx, ry, sp.X, sp.Z)
			if !ok {
				return false, fmt.Errorf("the place is not in the %s frame", r.b.zone)
			}
			if _, err := r.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z)); err != nil {
				return false, err
			}
			r.b.moveTo(float32(x), r.b.y, float32(z))
			time.Sleep(700 * time.Millisecond)
			if err := r.useOn(ru.Use, 0); err != nil {
				return false, err
			}
			if _, err := r.questMsg(quest.OpUseBar, 3*time.Second); err != nil {
				return false, err
			}
			time.Sleep(time.Duration(sp.Seconds)*time.Second + 1500*time.Millisecond)
		}
		return false, fmt.Errorf("the place never gave enough")
	case quest.RuleCatch, quest.RuleTrap, quest.RuleTarget:
		for try := 0; try < 400; try++ {
			if _, n, _ := r.held(ru.Use); n == 0 {
				if _, err := r.b.gm(fmt.Sprintf("/give %d 5", questItems()[ru.Use])); err != nil {
					return false, err
				}
			}
			res, err := r.b.gm("/spawn " + ru.Targets[0] + " 1")
			if err != nil {
				return false, err
			}
			m := spawnIDs.FindStringSubmatch(res.Text)
			if m == nil {
				return false, fmt.Errorf("cannot read the spawn: %q", res.Text)
			}
			id, _ := strconv.ParseInt(m[1], 10, 64)
			if err := r.useOn(ru.Use, id); err != nil {
				return false, err
			}
			if p, err := r.questMsg(quest.OpUpdate, 1500*time.Millisecond); err == nil {
				if p.Data[0] == quest.UpdateChange {
					fmt.Printf("[%s] caught %s #%d on try %d\n", r.b.name, ru.Targets[0], id, try+1)
					return true, r.finish(q)
				}
			}
			r.b.gm(fmt.Sprintf("/damage 9999999 %d", id))
		}
		return false, fmt.Errorf("never caught one")
	case quest.RuleSummon:
		if err := r.call(q); err != nil {
			return false, err
		}
		return true, r.finish(q)
	case quest.RuleConvert:
		if _, err := r.b.gm(fmt.Sprintf("/give %d %d", questItems()[ru.From], ru.Need)); err != nil {
			return false, err
		}
	}
	return false, nil
}

// finish goes to the complete NPC, walks a moment beside it and is paid.
func (r *questRun) finish(q *quest.Quest) error {
	uid, err := r.goTo(q.CompleteNPC())
	if err != nil {
		return err
	}
	time.Sleep(5 * time.Second)
	return r.claim(uid, q, false)
}

func (r *questRun) claim(uid uint32, q *quest.Quest, opened bool) error {
	if !opened {
		line, err := r.talk(uid, q)
		if err != nil {
			return err
		}
		r.b.send(quest.OpTalkAnswer, []byte{byte(quest.RespListBase + line)})
		if q.Rule != nil && q.Rule.World != nil {
			for range q.Rule.Pages { // told before the pay
				if _, err := r.questMsg(quest.OpTalkPage, 3*time.Second); err != nil {
					return err
				}
				r.b.send(quest.OpTalkAnswer, []byte{quest.RespListBase})
			}
		}
	}
	if _, err := r.questMsg(quest.OpRewardWindow, 3*time.Second); err != nil {
		return err
	}
	_, gains := r.b.lastGain()
	r.b.send(quest.OpTakeReward, append(binary.LittleEndian.AppendUint32(nil, uint32(q.ID)), 0))
	p, err := r.questMsg(quest.OpTakeRewardResult, 3*time.Second)
	if err != nil {
		return err
	}
	if p.Data[0] != 1 {
		return fmt.Errorf("%s: reward refused % x", q.Code, p.Data)
	}
	time.Sleep(300 * time.Millisecond)
	if g, n := r.b.lastGain(); n > gains {
		fmt.Printf("[%s] reward EXP %d skill EXP %d level-up %v\n", r.b.name, g.Exp, g.SkillExp, g.LevelUp)
	}
	r.end(uid)
	fmt.Printf("== %s done\n", q.Code)
	return nil
}

func questScenario(addr, name, race string, level int, questsDir, npcsCSV, npcposCSV string, codes []string) error {
	cat, err := quest.LoadDir(questsDir)
	if err != nil {
		return err
	}
	spots, err := loadNPCSpots(npcsCSV, npcposCSV)
	if err != nil {
		return err
	}
	create := chinaKit
	if race == "europe" {
		create = europeKit
	}
	b, err := connectAs(addr, strings.ToLower(name), name, level, create)
	if err != nil {
		return err
	}
	r := &questRun{b: b, cat: cat, spots: spots, addr: addr}
	r.gateRef = 19076 // INS_QUEST_TELEPORT
	if _, err := r.questMsg(quest.OpLog, 5*time.Second); err != nil {
		return err
	}
	for _, code := range codes {
		if err := r.do(code); err != nil {
			return err
		}
	}
	return nil
}

var (
	chinaKit  = session.LobbyRequest{Action: session.LobbyCreate, RefObjID: 1909, Scale: 0x22, Chest: 3643, Legs: 3644, Feet: 3645, Weapon: 3632}
	europeKit = session.LobbyRequest{Action: session.LobbyCreate, RefObjID: 14723, Scale: 0x22, Chest: 11459, Legs: 11460, Feet: 11461, Weapon: 10731}
)

// noteNPCs files the NPC records of a group spawn by reference id.
func (b *bot) noteNPCs(frames []npcspawn.GroupFrame) {
	kind, recs, _, err := npcspawn.DecodeGroup(frames)
	if os.Getenv("PARTYBOT_TRACE") != "" {
		fmt.Printf("[%s] group kind %d records %d err %v\n", b.name, kind, len(recs), err)
	}
	if kind != npcspawn.GroupSpawn {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.uidByRef == nil {
		b.uidByRef = map[uint32]uint32{}
	}
	for _, r := range recs {
		b.uidByRef[r.RefID] = r.UID
	}
}
