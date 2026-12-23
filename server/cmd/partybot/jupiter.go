package main

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The Jupiter Temple's walk (round 1039, -mode jupiter -name A [-invite B]
// DOOR...): through the real gates into the temple gate's DOOR (0 to 5), then
// round its doors, NPCs and nests until nothing new comes, each monster
// wounded by a GM and killed by a real blow, each portal taken. The rooms are
// read from $PARTYBOT_DATA's nest DB and game-world folders.

type jupSpot struct {
	region  int
	x, y, z float64
	what    string
}

type jupGate struct {
	uid     uint32
	region  int
	x, y, z float64
}

type jupRun struct {
	unhit map[int64]int // monsters no blow reached, left alone after twenty rounds
	b     *bot
	mu    sync.Mutex
	gates map[uint32]jupGate
	lists chan *session.MonsterListResult
	sel   chan []byte
	acks  chan []byte
	npcs  map[uint32]bool
	said  map[string]int
	// start and at tie region-local points to the layer's frame.
	start jupSpot
	at    [2]float64
}

func jupCSV(path string) []map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	rows, _ := r.ReadAll()
	var out []map[string]string
	for _, row := range rows[min(1, len(rows)):] {
		m := map[string]string{}
		for i, h := range rows[0] {
			if i < len(row) {
				m[strings.TrimPrefix(h, "\ufeff")] = row[i]
			}
		}
		out = append(out, m)
	}
	return out
}

func jf(s string) float64 { v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64); return v }

func (j *jupRun) tap(p *proto.Packet) {
	switch p.Opcode {
	case session.OpMonsterListResult:
		if l, err := session.DecodeMonsterListResult(p.Data); err == nil {
			select {
			case j.lists <- l:
			default:
			}
		}
	case session.OpUniqueNotice:
		if len(p.Data) > 5 && binary.LittleEndian.Uint16(p.Data) == 0x0C1C && p.Data[2] == 1 {
			j.mu.Lock()
			j.said[string(p.Data[5:])]++
			j.mu.Unlock()
			fmt.Printf("%s [%s] notice %s\n", time.Now().Format("15:04:05"), j.b.name, p.Data[5:])
		}
	case 0x3015:
		if len(p.Data) >= 22 {
			ref, uid := binary.LittleEndian.Uint32(p.Data), binary.LittleEndian.Uint32(p.Data[4:])
			if uid >= 0x7d400000 && uid < 0x7d800000 {
				f := func(i int) float64 {
					return float64(math.Float32frombits(binary.LittleEndian.Uint32(p.Data[i:])))
				}
				g := jupGate{uid, int(binary.LittleEndian.Uint16(p.Data[8:])), f(10), f(14), f(18)}
				j.mu.Lock()
				if _, had := j.gates[uid]; !had {
					fmt.Printf("%s [%s] gate %#x ref %d in %d at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), j.b.name, uid, ref, g.region, g.x, g.y, g.z)
				}
				j.gates[uid] = g
				j.mu.Unlock()
			}
		}
	case npctalk.OpSelectResult:
		select {
		case j.sel <- p.Data:
		default:
		}
	case proto.OpTeleportUseAck:
		select {
		case j.acks <- p.Data:
		default:
		}
	}
}

// place is s in the character's frame; ok is false in another frame.
func (j *jupRun) place(s jupSpot) (x, y, z float64, ok bool) {
	if worldmap.IsDungeonRegion(s.region) {
		if j.b.zone != worldmap.DungeonZone(s.region) {
			return 0, 0, 0, false
		}
		x, y, z = worldmap.DungeonToWorld(s.x, s.y, s.z)
		return x, y, z, true
	}
	if strings.HasPrefix(j.b.zone, "dungeon/") || worldmap.IsDungeonRegion(j.start.region) {
		return 0, 0, 0, false
	}
	sx, sy := worldmap.RegionXY(j.start.region)
	rx, ry := worldmap.RegionXY(s.region)
	ox, oz := worldmap.ToWorld(sx, sy, j.start.x, j.start.z, sx, sy)
	wx, wz := worldmap.ToWorld(rx, ry, s.x, s.z, sx, sy)
	return j.at[0] + wx - ox, s.y, j.at[1] + wz - oz, true
}

// use selects gate g and takes its destination i; it answers the refusal.
func (j *jupRun) use(g jupGate, i int) (uint16, error) {
	x, y, z, ok := j.place(jupSpot{region: g.region, x: g.x, y: g.y, z: g.z})
	if !ok {
		return 0, fmt.Errorf("the gate is in another frame")
	}
	for range 2 {
		j.b.moveTo(float32(x+8), float32(y), float32(z))
		time.Sleep(700 * time.Millisecond)
	}
	for len(j.sel) > 0 {
		<-j.sel
	}
	for len(j.acks) > 0 {
		<-j.acks
	}
	was := j.b.arrivals
	j.b.send(npctalk.OpSelect, npctalk.EncodeEntity(g.uid))
	select {
	case d := <-j.sel:
		fmt.Printf("%s [%s] gate window %q\n", time.Now().Format("15:04:05"), j.b.name, d)
	case <-time.After(3 * time.Second):
		return 0, fmt.Errorf("no window from gate %#x", g.uid)
	}
	j.b.send(proto.OpTeleportUse, append(binary.LittleEndian.AppendUint32(nil, g.uid), 3, byte(i)))
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); {
		select {
		case d := <-j.acks:
			if len(d) >= 3 && d[0] == 2 && binary.LittleEndian.Uint16(d[1:]) != 1 {
				return binary.LittleEndian.Uint16(d[1:]), nil
			}
		case <-time.After(100 * time.Millisecond):
		}
		if j.b.arrivals != was {
			time.Sleep(1500 * time.Millisecond)
			fmt.Printf("%s [%s] now in %s at %.0f, %.0f, %.0f\n", time.Now().Format("15:04:05"), j.b.name, j.b.zone, j.b.x, j.b.y, j.b.z)
			return 0, nil
		}
	}
	return 0, fmt.Errorf("gate %#x took nobody anywhere", g.uid)
}

func (j *jupRun) nearest(region int, x, z float64) (jupGate, bool) {
	for range 40 {
		j.mu.Lock()
		best, d, ok := jupGate{}, 1e9, false
		for _, g := range j.gates {
			if e := math.Hypot(g.x-x, g.z-z); g.region == region && e < d {
				best, d, ok = g, e, true
			}
		}
		j.mu.Unlock()
		if ok && d < 5 {
			return best, true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return jupGate{}, false
}

// sweep kills what stands in view, naming the species it had not met.
func (j *jupRun) sweep(met map[string]int) int {
	killed := 0
	for try := 0; try < 60; try++ {
		for len(j.lists) > 0 {
			<-j.lists
		}
		j.b.send(session.OpMonsterList, (&session.CharacterNameRequest{Name: j.b.name}).Encode())
		var l *session.MonsterListResult
		select {
		case l = <-j.lists:
		case <-time.After(2 * time.Second):
			continue
		}
		live := l.Monsters[:0]
		for _, m := range l.Monsters {
			if m.HP > 0 && j.unhit[m.ID] < 20 {
				live = append(live, m)
			}
		}
		if len(live) == 0 {
			return killed
		}
		for _, m := range live {
			if met[m.CodeName] == 0 {
				fmt.Printf("%s [%s] meets %s level %d HP %d\n", time.Now().Format("15:04:05"), j.b.name, m.CodeName, m.Level, m.MaxHP)
			}
			j.b.moveTo(m.X+1, m.Y, m.Z)
			if m.HP > 1 {
				j.b.gm(fmt.Sprintf("/damage %d %d", m.HP-1, m.ID))
			}
			died, last := false, ""
			for range 6 {
				j.b.gm("/heal")
				j.b.send(session.OpAttack, (&session.AttackRequest{CharacterName: j.b.name, TargetMonsterID: m.ID}).Encode())
				p, err := j.b.awaitOther(session.OpAttackResult, time.Second)
				if err == nil {
					if ar, err := session.DecodeAttackResult(p.Data); err == nil && ar.MonsterDied {
						killed++
						met[m.CodeName]++
						died = true
						break
					}
					last = fmt.Sprintf("%x", p.Data)
				}
				time.Sleep(250 * time.Millisecond)
			}
			if !died {
				if j.unhit[m.ID]++; j.unhit[m.ID]%10 == 0 {
					fmt.Printf("%s [%s] cannot hit %s %d at %.0f,%.0f from %.0f,%.0f: %s\n", time.Now().Format("15:04:05"), j.b.name, m.CodeName, m.ID, m.X, m.Z, j.b.x, j.b.z, last)
				}
			}
		}
		j.b.gm("/heal")
	}
	return killed
}

func jupiterScenario(addr, name, fellow string, level int, args []string) error {
	dir := os.Getenv("PARTYBOT_DATA")
	hives, spots := map[string]string{}, map[string][]jupSpot{}
	for _, h := range jupCSV(filepath.Join(dir, "nestdb", "tab_refhive.csv")) {
		hives[h["dwHiveID"]] = h["GameWorldID"]
	}
	for _, n := range jupCSV(filepath.Join(dir, "nestdb", "tab_refnest.csv")) {
		w := hives[n["dwHiveID"]]
		spots[w] = append(spots[w], jupSpot{int(jf(n["nRegionDBID"])) & 0xffff, jf(n["fLocalPosX"]), jf(n["fLocalPosY"]), jf(n["fLocalPosZ"]), "nest"})
	}
	starts := map[string]jupSpot{}
	for _, s := range jupCSV(filepath.Join(dir, "gameworld", "_RefInstance_World_Start_Pos.csv")) {
		starts[s["WorldID"]] = jupSpot{int(jf(s["RegionID"])) & 0xffff, jf(s["PosX"]), jf(s["PosY"]), jf(s["PosZ"]), "start"}
	}
	var doors []jupSpot
	for _, o := range jupCSV(filepath.Join(dir, "gameworld", "objectstring.csv")) {
		if strings.Contains(o["Name"], "JUPITER") {
			doors = append(doors, jupSpot{int(jf(o["Region"])), jf(o["X"]), jf(o["Y"]), jf(o["Z"]), "door"})
		}
	}
	gates := map[string]map[string]string{}
	for _, g := range jupCSV(filepath.Join(dir, "gameworld", "instancegates.csv")) {
		gates[g["CodeName128"]] = g
	}
	gateAt := func(code string) jupSpot {
		g := gates[code]
		return jupSpot{int(jf(g["ObjRegionID"])) & 0xffff, jf(g["ObjX"]), jf(g["ObjY"]), jf(g["ObjZ"]), code}
	}
	worlds := []string{"93", "86", "88", "94", "87", "89"}
	var runs []*jupRun
	for _, n := range []string{name, fellow} {
		if n == "" {
			continue
		}
		b, err := connectAs(addr, strings.ToLower(n), n, level, chinaKit)
		if err != nil {
			return err
		}
		runs = append(runs, &jupRun{b: b, gates: map[uint32]jupGate{}, lists: make(chan *session.MonsterListResult, 1),
			sel: make(chan []byte, 4), acks: make(chan []byte, 8), said: map[string]int{}, unhit: map[int64]int{}})
	}
	if len(runs) == 2 {
		if err := form(runs[0].b, runs[1].b, party.Flags(7)); err != nil {
			return err
		}
	}
	in, field := gateAt("GATE_EU_TO_JUPITER_FIELD"), starts["90"]
	for _, j := range runs {
		j.b.tap = j.tap
		j.b.sink()
		rx, ry := worldmap.RegionXY(in.region)
		x, z, ok := zoneWorld(worldmap.WorldBucket, rx, ry, in.x+10, in.z)
		if !ok {
			return fmt.Errorf("the entrance is not in the world's frame")
		}
		j.b.gm(fmt.Sprintf("/tp %.1f %.1f", x+3000, z)) // away first: the gate's spawn is heard
		time.Sleep(3 * time.Second)
		j.b.gm(fmt.Sprintf("/tp %.1f %.1f", x, z))
		time.Sleep(3 * time.Second)
		j.start, j.at = jupSpot{region: in.region, x: in.x + 10, z: in.z}, [2]float64{x, z}
		g, ok := j.nearest(in.region, in.x, in.z)
		if !ok {
			return fmt.Errorf("no gate at the entrance")
		}
		if code, err := j.use(g, 0); err != nil || code != 0 {
			return fmt.Errorf("into the field: %#x %v", code, err)
		}
		j.start, j.at = field, [2]float64{float64(j.b.x), float64(j.b.z)}
	}
	met := map[string]int{}
	fmt.Printf("== the field: %d killed near the gate\n", runs[0].sweep(met))
	front := gateAt("GATE_JUPITER_FIELD_TO_JUPITER")
	for _, a := range args {
		door, _ := strconv.Atoi(a)
		w := worlds[door]
		for _, j := range runs {
			x, y, z, _ := j.place(jupSpot{region: front.region, x: front.x + 10, y: front.y, z: front.z})
			for range 3 {
				j.b.moveTo(float32(x), float32(y), float32(z))
				time.Sleep(time.Second)
			}
			g, ok := j.nearest(front.region, front.x, front.z)
			if !ok {
				return fmt.Errorf("no temple gate")
			}
			code, err := j.use(g, door)
			if err != nil {
				return err
			}
			if code != 0 {
				fmt.Printf("== door %d refused %#x\n", door, code)
				break
			}
			j.start, j.at = starts[w], [2]float64{float64(j.b.x), float64(j.b.z)}
		}
		if err := runs[0].temple(w, spots[w], doors); err != nil {
			fmt.Printf("== world %s: %v\n", w, err)
		}
		for i, j := range runs { // out by the temple's own gate
			if i > 0 {
				j.b.gm("/heal")
			}
			for _, g := range gates {
				at := gateAt(g["CodeName128"])
				if g["WorldID"] != w {
					continue
				}
				if x, y, z, ok := j.place(at); ok {
					j.b.moveTo(float32(x+8), float32(y), float32(z))
					time.Sleep(time.Second)
					if gt, ok := j.nearest(at.region, at.x, at.z); ok {
						if code, err := j.use(gt, 0); err != nil || code != 0 {
							return fmt.Errorf("the way out: %#x %v", code, err)
						}
						j.start, j.at = field, [2]float64{}
						fx, fz := float64(j.b.x), float64(j.b.z)
						arr := gates["GATE_JUPITER_FIELD_TO_JUPITER"]
						j.start = jupSpot{region: int(jf(arr["RegionID"])) & 0xffff, x: jf(arr["X"]), z: jf(arr["Z"])}
						j.at = [2]float64{fx, fz}
						break
					}
				}
			}
		}
	}
	out := gateAt("GATE_JUPITER_FIELD_TO_EU")
	for _, j := range runs {
		x, y, z, _ := j.place(jupSpot{region: out.region, x: out.x + 10, y: out.y, z: out.z})
		for range 3 {
			j.b.moveTo(float32(x), float32(y), float32(z))
			time.Sleep(time.Second)
		}
		g, ok := j.nearest(out.region, out.x, out.z)
		if !ok {
			return fmt.Errorf("no gate home")
		}
		if code, err := j.use(g, 0); err != nil || code != 0 {
			return fmt.Errorf("home: %#x %v", code, err)
		}
	}
	return nil
}

// temple tours the layer: its doors, its NPCs and its nests, over and over
// while a pass still kills or a portal still leads on.
func (j *jupRun) temple(w string, nests, doors []jupSpot) error {
	met, took, total := map[string]int{}, map[uint32]bool{}, 0
	home := map[uint32]bool{}
	tour := append(append([]jupSpot(nil), doors...), nests...)
	for pass := 0; pass < 40; pass++ {
		got := 0
		for _, s := range tour {
			x, y, z, ok := j.place(s)
			if !ok {
				continue
			}
			j.b.moveTo(float32(x), float32(y), float32(z))
			time.Sleep(60 * time.Millisecond)
			if s.what == "door" {
				time.Sleep(300 * time.Millisecond)
			}
			got += j.sweep(met)
			got += j.clickNPCs()
		}
		total += got
		fmt.Printf("%s == world %s pass %d in %s: %d killed\n", time.Now().Format("15:04:05"), w, pass, j.b.zone, got)
		if got > 0 {
			continue
		}
		moved := false
		j.mu.Lock()
		var gs []jupGate
		for _, g := range j.gates {
			if !took[g.uid] && !home[g.uid] {
				gs = append(gs, g)
			}
		}
		j.mu.Unlock()
		sort.Slice(gs, func(a, b int) bool { return gs[a].uid < gs[b].uid })
		for _, g := range gs {
			if _, _, _, ok := j.place(jupSpot{region: g.region, x: g.x, y: g.y, z: g.z}); !ok {
				continue
			}
			if !j.leadsOn(g) {
				home[g.uid] = true
				continue
			}
			took[g.uid] = true
			if code, err := j.use(g, 0); err == nil && code == 0 {
				moved = true
				break
			}
		}
		if !moved {
			break
		}
	}
	var names []string
	for n, k := range met {
		names = append(names, fmt.Sprintf("%s x%d", strings.TrimPrefix(n, "MOB_JUPITER_"), k))
	}
	sort.Strings(names)
	fmt.Printf("== world %s: %d killed: %s\n", w, total, strings.Join(names, ", "))
	j.mu.Lock()
	defer j.mu.Unlock()
	var said []string
	for k := range j.said {
		said = append(said, strings.TrimPrefix(k, "UIIT_STT_JUPITER_"))
	}
	sort.Strings(said)
	fmt.Printf("== world %s said %v\n", w, said)
	j.said = map[string]int{}
	return nil
}

// leadsOn reads gate g's window: true for a portal that stays in the temple.
func (j *jupRun) leadsOn(g jupGate) bool {
	x, y, z, _ := j.place(jupSpot{region: g.region, x: g.x, y: g.y, z: g.z})
	for range 2 {
		j.b.moveTo(float32(x+8), float32(y), float32(z))
		time.Sleep(700 * time.Millisecond)
	}
	for len(j.sel) > 0 {
		<-j.sel
	}
	j.b.send(npctalk.OpSelect, npctalk.EncodeEntity(g.uid))
	select {
	case d := <-j.sel:
		return len(d) > 8 && d[0] == 1 && !strings.Contains(string(d), "UIIT_STT_FIELD_JUPITER")
	case <-time.After(2 * time.Second):
		return false
	}
}

// clickNPCs selects each NPC the client knows until it answers once; it
// answers how many did, since a click can open a door.
func (j *jupRun) clickNPCs() int {
	answered := 0
	j.b.mu.Lock()
	var ids []uint32
	if j.npcs == nil {
		j.npcs = map[uint32]bool{}
	}
	for ref, uid := range j.b.uidByRef {
		if ((ref >= 36187 && ref <= 36218) || (ref >= 38645 && ref <= 38651)) && !j.npcs[uid] {
			j.npcs[uid] = true
			ids = append(ids, uid)
		}
	}
	j.b.mu.Unlock()
	for _, uid := range ids {
		for len(j.sel) > 0 {
			<-j.sel
		}
		j.b.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
		select {
		case d := <-j.sel:
			if len(d) > 0 && d[0] == 1 {
				fmt.Printf("%s [%s] clicked NPC %#x: % x\n", time.Now().Format("15:04:05"), j.b.name, uid, d)
			}
			if d[0] == 1 {
				answered++
			} else { // too far away: again later
				j.npcs[uid] = false
			}
		case <-time.After(2 * time.Second):
			j.npcs[uid] = false
		}
		j.b.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
	}
	return answered
}
