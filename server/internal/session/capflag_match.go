package session

// One match of Capture the Flag (round 1041).

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/arena"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The event's one map, a dungeon, and what stands where in it (READ, the
// game server's constants at s:0xb45b28..0xb45e44). The teams' places are by
// team; the poles are red, blue and white.
const ctfRegion uint16 = 0x8009

var (
	ctfCamps = [2]gameworld.StartPos{{Region: ctfRegion, X: 2104, Z: -8}, {Region: ctfRegion, X: -183, Z: 5}}
	ctfLairs = [2][2]float64{{1314, 255}, {607, 200}}
	ctfPoles = [3][2]float64{{1578, 202}, {339, 198}, {992, -340}}
	ctfHues  = [3]string{"RED", "BLUE", "WHITE"}
	// ctfDoors are the event zones of the teams' doors, named as in the data.
	ctfDoors = [2]string{"STRUCTURE_POS_EVENT_GATE_RED", "STRUCTURE_POS_EVENT_GATE_BLUE"}
)

const (
	ctfPole     = "NPC_EVENT_FLAGWAR_FLAGPOLE_"
	ctfFullPole = "NPC_EVENT_FLAGWAR_FLAP_FLAGPOLE_"
	ctfLoose    = "NPC_EVENT_FLAGWAR_FLAG"
	ctfKey      = "NPC_EVENT_FLAGWAR_MASTERKEY"
	ctfCarry    = "SKILL_EVENT_FLAG_GET_01"
	ctfWhite    = 2
	// ctfLairReach is how far from the lair's middle a monster may stand: the
	// original's 300 is cut by the room's walls, which this server does not
	// hold for a dungeon (OURS).
	ctfLairReach = 150.0
	// ctfDoorHalf is half of the passage a door closes (MEASURED: the
	// passage's floor is 96 wide), with room to spare.
	ctfDoorHalf = 60.0
)

type ctfPhase uint8

const (
	ctfGathers ctfPhase = iota
	ctfPlays
	ctfOver
)

// ctfPoleObj is one pole.
type ctfPoleObj struct {
	full   bool
	uid    uint32
	worker int64
	from   world.Position
	done   time.Time
}

type ctfMatch struct {
	r    *ctfRun
	w    *gameworld.World
	band uint8

	mu      sync.Mutex
	phase   ctfPhase
	names   map[int64]string
	team    map[int64]uint8
	entered time.Time
	began   time.Time
	over    time.Time
	clockAt time.Time
	waits   map[int64]time.Time
	// keyMobs are the two monsters that hold a key and the team it is for,
	// keys those on the ground.
	keyMobs map[int64]uint8
	keys    map[uint32]ctfThing
	doors   [2]*gameworld.Barrier
	doorIDs [2]uint32
	// told is when a player last heard that a door is locked.
	told  map[int64]time.Time
	poles [3]ctfPoleObj
	// loose is the flag on the ground, carrier who has it and since when.
	loose   uint32
	looseAt world.Position
	carrier int64
	since   time.Time
}

// openMatch opens a match's layer and moves its players there.
func (r *ctfRun) openMatch(ctx context.Context, cm ctf.Match, now time.Time) error {
	life := ctf.GatherTime + ctf.Length + ctf.HomeAfter + time.Minute
	w, err := GameWorlds().OpenEvent(ctx, r.ref.ID, life, life)
	if err != nil {
		return err
	}
	m := &ctfMatch{r: r, w: w, band: cm.Band, entered: now, names: map[int64]string{}, team: map[int64]uint8{},
		waits: map[int64]time.Time{}, keyMobs: map[int64]uint8{}, keys: map[uint32]ctfThing{}, told: map[int64]time.Time{}}
	m.shutDoors()
	m.poles[ctfWhite].full = true
	r.mu.Lock()
	r.matches[w] = m
	for side, ps := range cm.Teams {
		for _, p := range ps {
			m.team[p.ID] = uint8(side)
			r.playing[p.ID] = m
			eventTeams.Store(p.ID, uint8(side))
		}
	}
	r.mu.Unlock()
	for _, id := range m.players() {
		if !m.enter(ctx, id) {
			m.leave(id)
		}
	}
	m.mu.Lock()
	for i := range m.poles {
		m.standLocked(i)
	}
	m.mu.Unlock()
	r.d.Logger.Info("capture the flag match open", "world", w.ID.String(), "band", cm.Band, "red", len(cm.Teams[0]), "blue", len(cm.Teams[1]))
	return nil
}

func (m *ctfMatch) enter(ctx context.Context, id int64) bool {
	hub := hubOfChar(openHub(nil), id)
	if hub == nil {
		return false
	}
	e, ok := hub.EntityByCharacterID(id)
	if !ok || e.Session == nil {
		return false
	}
	side, _ := m.teamOf(id)
	at := ctfCamps[side]
	if err := enterInstanceAt(ctx, e.Session, m.w, &at, "capture the flag"); err != nil {
		m.r.d.Logger.Warn("capture the flag entry failed", "character_id", id, "err", err)
		ctfSend(id, ctf.News(ctf.CodeUnfit))
		return false
	}
	m.mu.Lock()
	m.names[id] = e.Name
	m.mu.Unlock()
	ctfSend(id, ctf.NewsTeam(side))
	return true
}

// shutDoors closes both teams' doors: at the cells the map's floors mark with
// the door's event zone (READ s:0x5f1a70: until its key is taken it turns
// everybody back), else, where the export does not have them, at a line across
// the passage at the place the data gives the door (OURS).
func (m *ctfMatch) shutDoors() {
	ref := GameWorlds().Ref()
	for i, name := range ctfDoors {
		if z := ref.EventZones[name]; z != nil {
			m.doorIDs[i] = uint32(z.ID)
		}
		at, ok := ref.NamedPlace(name)
		if !ok {
			m.r.d.Logger.Warn("capture the flag door without a place", "name", name)
			continue
		}
		x, _, z := worldmap.DungeonToWorld(at.X, at.Y, at.Z)
		m.doors[i] = m.w.AddBarrier(gameworld.DoorBlock{Zone: worldmap.DungeonZone(int(at.Region)), X: x, Z: z,
			Event: strings.ToLower(name), Walked: zoneWalked(name),
			Segs: [][4]float64{{x - ctfDoorHalf, z, x + ctfDoorHalf, z}}})
	}
	if zoneWalked(ctfDoors[0]) {
		return // the camps' floors let out and never in, by themselves
	}
	for i, x := range ctfCampDoors {
		out := [2]float64{-1, 0}
		if uint8(i) == ctf.Blue {
			out[0] = 1
		}
		m.w.AddBarrier(gameworld.DoorBlock{Zone: worldmap.DungeonZone(int(ctfRegion)), X: x, Out: out,
			Segs: [][4]float64{{x, -ctfDoorHalf, x, ctfDoorHalf}}})
	}
}

func (m *ctfMatch) players() []int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]int64, 0, len(m.team))
	for id := range m.team {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (m *ctfMatch) tell(data []byte) {
	for _, id := range m.players() {
		ctfSend(id, data)
	}
}

// tellLocked is tell with the match held.
func (m *ctfMatch) tellLocked(data func(team uint8) []byte) {
	for id, t := range m.team {
		ctfSend(id, data(t))
	}
}

func (m *ctfMatch) teamOf(id int64) (uint8, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.team[id]
	return t, ok
}

func (m *ctfMatch) attackCode(attacker, target int64) uint16 {
	e, okE := m.w.Hub.EntityByCharacterID(attacker)
	o, okO := m.w.Hub.EntityByCharacterID(target)
	apart := okE && okO && m.apart(e.Pos, o.Pos)
	m.mu.Lock()
	defer m.mu.Unlock()
	a, okA := m.team[attacker]
	b, okB := m.team[target]
	switch {
	case !okA || !okB || m.phase != ctfPlays:
		return jobs.ErrNoBattleField
	case a == b:
		return jobs.ErrPartyMember
	case m.carrier == attacker:
		return jobs.ErrWrongTarget
	case apart:
		return jobs.ErrPathBlocked
	}
	return 0
}

// tick moves the match along.
func (m *ctfMatch) tick(ctx context.Context, now time.Time) {
	if m.w.Closed() {
		m.forget()
		return
	}
	m.mu.Lock()
	phase, entered, began, over := m.phase, m.entered, m.began, m.over
	m.mu.Unlock()
	switch phase {
	case ctfGathers:
		if now.Sub(entered) >= ctf.GatherTime {
			m.begin(now)
		}
	case ctfPlays:
		m.play(ctx, now)
		if now.Sub(began) >= ctf.Length {
			m.finish(ctx, now, -1)
		}
	case ctfOver:
		if now.Sub(over) >= ctf.HomeAfter {
			m.home(ctx)
		}
	}
}

// begin stands the monsters, one of each ten with a key, and starts the clock.
func (m *ctfMatch) begin(now time.Time) {
	var ids []int64
	code := ctf.Monster(m.band)
	for team, lair := range ctfLairs {
		holder := m.r.dice.Intn(ctf.SideMonsters)
		for i := 0; i < ctf.SideMonsters; i++ {
			turn, far := m.r.dice.Float64()*2*math.Pi, ctfLairReach*math.Sqrt(m.r.dice.Float64())
			id, ok := gameWorldDeps().ArenaMonster(m.w, gameworld.WorldNPC{Code: code, Region: ctfRegion,
				X: lair[0] + far*math.Cos(turn), Z: lair[1] + far*math.Sin(turn)}, 0)
			if !ok {
				m.r.d.Logger.Warn("capture the flag monster missing", "code", code)
				break
			}
			ids = append(ids, id)
			if i == holder {
				m.mu.Lock()
				m.keyMobs[id] = uint8(team)
				m.mu.Unlock()
			}
		}
	}
	worldSpawned(m.w, ids)
	m.mu.Lock()
	m.phase, m.began, m.clockAt = ctfPlays, now, now
	m.tellLocked(ctf.NewsTeam)
	m.mu.Unlock()
	m.tell(ctf.NewsBegin(m.r.ref.ID))
	m.r.d.Logger.Info("capture the flag match begins", "world", m.w.ID.String(), "monsters", len(ids), "code", code)
}

func (m *ctfMatch) play(ctx context.Context, now time.Time) {
	// A player who left the layer -- a return scroll -- is out of the match.
	for _, id := range m.players() {
		if _, ok := m.w.Hub.EntityByCharacterID(id); !ok {
			m.leave(id)
		}
	}
	m.mu.Lock()
	m.worked(now)
	if m.carrier != 0 && now.Sub(m.since) >= ctf.CarryTime {
		m.dropLocked()
	}
	if now.Sub(m.clockAt) >= ctf.ClockEvery {
		m.clockAt = now
		clock := ctf.NewsClock(now.Sub(m.began))
		m.tellLocked(func(uint8) []byte { return clock })
		m.tellLocked(ctf.NewsTeam)
	}
	var up []int64
	for id, at := range m.waits {
		if !now.Before(at) {
			up = append(up, id)
			delete(m.waits, id)
		}
	}
	var here [2]int
	for _, t := range m.team {
		here[t]++
	}
	m.mu.Unlock()
	for _, id := range up {
		if side, ok := m.teamOf(id); ok {
			at := ctfCamps[side]
			reviveInMatch(ctx, m.r.d.Regen, m.r.d.Logger, m.w, id, &at)
		}
	}
	// OURS: a team that has left altogether has lost.
	switch {
	case here[0] == 0 && here[1] == 0:
		m.home(ctx)
	case here[0] == 0:
		m.finish(ctx, now, int(ctf.Blue))
	case here[1] == 0:
		m.finish(ctx, now, int(ctf.Red))
	}
}

// worked ends the five seconds at the poles.
func (m *ctfMatch) worked(now time.Time) {
	for i := range m.poles {
		p := &m.poles[i]
		if p.worker == 0 {
			continue
		}
		id := p.worker
		e, ok := m.w.Hub.EntityByCharacterID(id)
		if !ok || e.Life == world.LifeDead || groundDistance(e.Pos, p.from) > arenaWorkReach {
			p.worker = 0
			continue
		}
		if now.Before(p.done) {
			continue
		}
		p.worker = 0
		team, who := m.team[id], m.names[id]
		if (m.carrier == id) == p.full {
			continue
		}
		if p.full {
			p.full = false
			m.standLocked(i)
			m.takeLocked(id, now)
			continue
		}
		p.full = true
		m.standLocked(i)
		m.carrier = 0
		carryBuff(m.r.d.SkillRefs, ctfCarry, m.w.Hub, id, false)
		news := ctf.NewsPlanted(team, who)
		m.tellLocked(func(uint8) []byte { return news })
		m.r.d.Logger.Info("capture the flag planted", "world", m.w.ID.String(), "character_id", id, "team", team)
	}
}

// standLocked puts up pole i's object, swapping the one of its other state.
func (m *ctfMatch) standLocked(i int) {
	p := &m.poles[i]
	if p.uid != 0 {
		removeWorldNPC(m.w, p.uid)
	}
	code := ctfPole
	if p.full {
		code = ctfFullPole
	}
	p.uid = addWorldNPC(m.w, code+ctfHues[i], ctfRegion, ctfPoles[i][0], 0, ctfPoles[i][1])
}

// takeLocked puts the flag in a player's hands.
func (m *ctfMatch) takeLocked(id int64, now time.Time) {
	m.carrier, m.since = id, now
	carryBuff(m.r.d.SkillRefs, ctfCarry, m.w.Hub, id, true)
	team, who := m.team[id], m.names[id]
	m.tellLocked(func(t uint8) []byte { return ctf.NewsFlagTaken(t == team, who) })
}

// dropLocked lets the flag fall where its carrier is. OURS: with the carrier
// gone from the layer it is back on the white pole, so that it is never lost.
func (m *ctfMatch) dropLocked() {
	id := m.carrier
	if id == 0 {
		return
	}
	m.carrier = 0
	carryBuff(m.r.d.SkillRefs, ctfCarry, m.w.Hub, id, false)
	if e, ok := m.w.Hub.EntityByCharacterID(id); ok {
		region, x, z := regionLocalOf(e.Zone, e.Pos)
		m.loose, m.looseAt = addWorldNPC(m.w, ctfLoose, region, x, e.Pos.Y, z), e.Pos
	}
	if m.loose == 0 {
		m.poles[ctfWhite].full = true
		m.standLocked(ctfWhite)
	}
	m.tellLocked(func(uint8) []byte { return ctf.News(ctf.CodeDropped) })
}

func (m *ctfMatch) quitLocked(id int64) {
	for i := range m.poles {
		if m.poles[i].worker == id {
			m.poles[i].worker = 0
		}
	}
}

// touch is a player's click on object uid; handled is false for anything that
// is not the event's.
func (m *ctfMatch) touch(e world.Entity, uid uint32) (handled bool) {
	id, now := e.CharacterID, m.r.d.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	team, in := m.team[id]
	able := in && m.phase == ctfPlays && e.Life != world.LifeDead
	key := m.keys[uid]
	switch {
	case key.is:
		// OURS (asked for by the player who took the other team's): a key is
		// its own team's alone, so nobody can lock the enemy in for good.
		if able && key.team == team && !m.apart(e.Pos, key.at) {
			m.openDoorLocked(uid, id, team)
		}
		return true
	case uid != 0 && m.loose == uid:
		if able && !m.apart(e.Pos, m.looseAt) {
			m.loose = 0
			removeWorldNPC(m.w, uid)
			m.takeLocked(id, now)
		}
		return true
	}
	for i := range m.poles {
		p := &m.poles[i]
		if p.uid != uid {
			continue
		}
		carries := m.carrier == id
		// The flag comes off the white or the enemy's pole and goes on one's
		// own; anything else does nothing.
		if able && (carries && i == int(team) && !p.full || !carries && i != int(team) && p.full) {
			switch p.worker {
			case id:
			case 0:
				m.quitLocked(id)
				p.worker, p.from, p.done = id, e.Pos, now.Add(ctf.WorkTime)
				news := ctf.NewsWorking(uint32(id))
				m.tellLocked(func(uint8) []byte { return news })
			default:
				ctfSend(id, ctf.News(ctf.CodeBusy))
			}
		}
		return true
	}
	return false
}

// openDoorLocked takes a key off the ground: the door of the team that took it
// opens, for everybody (READ s:0x646ea0, s:0x6460c0). In the original anybody
// may take either key; here touch lets a team take only its own (OURS).
func (m *ctfMatch) openDoorLocked(key uint32, id int64, team uint8) {
	delete(m.keys, key)
	removeWorldNPC(m.w, key)
	if d := m.doors[team]; d != nil {
		d.Open()
	}
	news := ctf.NewsKey(m.doorIDs[team], team, m.names[id])
	m.tellLocked(func(uint8) []byte { return news })
	m.r.d.Logger.Info("capture the flag door open", "world", m.w.ID.String(), "character_id", id, "team", team)
}

// monsterKilled leaves the key where its holder fell.
func (m *ctfMatch) monsterKilled(dead combat.Monster) {
	m.mu.Lock()
	defer m.mu.Unlock()
	team, holds := m.keyMobs[dead.ID]
	if !holds {
		return
	}
	delete(m.keyMobs, dead.ID)
	at := world.Position{X: dead.X, Y: dead.Y, Z: dead.Z}
	if ctfAreaOf(at) != ctfHall(team) {
		// OURS: out of its team's reach (a knock through the wall), the key
		// lies in the middle of the lair.
		at.X, at.Y, at.Z = worldmap.DungeonToWorld(ctfLairs[team][0], 0, ctfLairs[team][1])
	}
	region, x, z := regionLocalOf(dead.Zone, at)
	if uid := addWorldNPC(m.w, ctfKey, region, x, at.Y, z); uid != 0 {
		m.keys[uid] = ctfThing{is: true, team: team, at: at}
	}
}

// playerDied books a death: the flag falls, and an enemy of about the same
// level is worth a prize to the killer. killer is 0 for a monster's.
func (m *ctfMatch) playerDied(id, killer int64) {
	m.mu.Lock()
	t, in := m.team[id]
	kt, kin := m.team[killer]
	pays := in && kin && kt != t && m.phase == ctfPlays
	if in {
		m.quitLocked(id)
		if m.carrier == id {
			m.dropLocked()
		}
	}
	m.mu.Unlock()
	if !pays {
		return
	}
	a, okA := m.w.Hub.EntityByCharacterID(id)
	b, okB := m.w.Hub.EntityByCharacterID(killer)
	if okA && okB && max(a.Level-b.Level, b.Level-a.Level) < ctf.PrizeGap {
		m.pay(context.Background(), killer, "kill")
	}
}

// askRevive is a dead player's wish to stand up: at the camp, half a minute
// later (READ s:0x5f1a00, s:0x644980).
func (m *ctfMatch) askRevive(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, in := m.team[id]; !in || m.phase != ctfPlays || !m.waits[id].IsZero() {
		return
	}
	m.waits[id] = m.r.d.Now().Add(ctf.ReviveAfter)
	ctfSend(id, ctf.News(ctf.CodeRevive))
}

// finish tells everyone the result. winner is a team, or -1 to go by the pole
// the flag is on.
func (m *ctfMatch) finish(ctx context.Context, now time.Time, winner int) {
	m.mu.Lock()
	if m.phase == ctfOver {
		m.mu.Unlock()
		return
	}
	m.phase, m.over = ctfOver, now
	for side := 0; side < ctfWhite && winner < 0; side++ {
		if m.poles[side].full {
			winner = side
		}
	}
	m.mu.Unlock()
	m.r.d.Logger.Info("capture the flag match over", "world", m.w.ID.String(), "winner", winner)
	m.tell(ctf.NewsEnded())
	for _, id := range m.players() {
		t, _ := m.teamOf(id)
		switch {
		case winner < 0:
			ctfSend(id, ctf.News(ctf.CodeDraw))
		case winner == int(t):
			m.pay(ctx, id, "victory")
			ctfSend(id, ctf.News(ctf.CodeWin))
		default:
			ctfSend(id, ctf.News(ctf.CodeLose))
		}
	}
}

// pay gives a player one prize.
func (m *ctfMatch) pay(ctx context.Context, id int64, why string) {
	d := m.r.d
	e, ok := m.w.Hub.EntityByCharacterID(id)
	if !ok || d.Bag == nil || d.PrizeID == 0 {
		return
	}
	if err := d.Bag.AddItem(ctx, id, d.PrizeID, 1); err != nil {
		d.Logger.Info("capture the flag prize not given", "character_id", id, "why", why, "err", err)
		// OURS: the arena's line for a full bag; what the original does then
		// was not read.
		arenaSend(id, arena.NewsBagFull())
		return
	}
	if slots, err := d.Bag.List(ctx, id); err == nil {
		sendToPeer(e.Session, bagListPacket(ctx, d.Bag, id, slots, d.Items))
	}
	d.Logger.Info("capture the flag prize", "character_id", id, "why", why)
}

// home ends the match: everyone up and back to where they came from.
func (m *ctfMatch) home(ctx context.Context) {
	for _, id := range m.players() {
		reviveInMatch(ctx, m.r.d.Regen, m.r.d.Logger, m.w, id, nil)
		ctfSend(id, ctf.NewsClosed())
		ctfSend(id, ctf.NewsTeamElsewhere(ctf.TeamNone))
	}
	m.forget()
	m.w.CloseManually()
}

func (m *ctfMatch) forget() {
	r := m.r
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, x := range r.playing {
		if x == m {
			delete(r.playing, id)
			eventTeams.Delete(id)
		}
	}
	delete(r.matches, m.w)
}

// leave takes a player out of the match.
func (m *ctfMatch) leave(id int64) {
	m.mu.Lock()
	m.quitLocked(id)
	if m.carrier == id {
		m.dropLocked()
	}
	delete(m.team, id)
	delete(m.waits, id)
	m.mu.Unlock()
	m.r.mu.Lock()
	if m.r.playing[id] == m {
		delete(m.r.playing, id)
		eventTeams.Delete(id)
	}
	m.r.mu.Unlock()
	ctfSend(id, ctf.NewsTeamElsewhere(ctf.TeamNone))
}

// lockedDoor tells a player whom a door has stopped so, not oftener than every
// two seconds.
func (m *ctfMatch) lockedDoor(id int64) {
	now := m.r.d.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Sub(m.told[id]) >= 2*time.Second {
		m.told[id] = now
		ctfSend(id, ctf.News(ctf.CodeDoor))
	}
}

// eventTouch is a click on an object of a match of either event.
func eventTouch(ctx context.Context, hub *world.Hub, e world.Entity, uid uint32) bool {
	if m := ctfMatchIn(hub); m != nil {
		return m.touch(e, uid)
	}
	return arenaTouch(ctx, hub, e, uid)
}

// carriesFlag reports a character who may neither strike nor cast: it carries
// a flag of either event.
func carriesFlag(id int64) bool {
	if m := ctfMatchOf(id); m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.carrier == id
	}
	return arenaBusy(id)
}
