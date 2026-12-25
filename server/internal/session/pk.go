package session

import (
	"context"
	"encoding/binary"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Murder (PK), round 897 (docs/protocol/pvp.md 3; the rules are
// internal/pvp's). READ, SR_GameServer.exe:
//
//   - The PvP state (chardata+0xc: 0 neutral, 1 assaulter, 2 murderer) is set
//     by s:0x4e2940, which tells 0x30BF {u32 uid, 7, state} to the player and
//     the view; it is the spawn's row 23.
//   - A landed blow (s:0x4e25c0) puts the target in the attacker's relation
//     map (pc+0x2030) for 20 s unless the fight is lawful (cape, job or war
//     enemies, a murderer target), and a neutral attacker becomes an
//     assaulter. A victim who is an assaulter puts his attacker in his own
//     map (s:0x4e1df0). PeriodicUpdate (s:0x52aa90) ages the map once a
//     second and ends the state.
//   - The counters (s:0x4eae70, s:0x4eb140, s:0x4eafd0) are told to their
//     owner as 0x30CD {i32 penalty}, 0x30CE {u8 daily}, 0x30D3 {i16 total}.
//   - A kill by an assaulter or murderer (s:0x4e1f60) raises TotalPK, the
//     penalty and DailyPK; the victim's death (s:0x4e6980) costs the flagged
//     multipliers and SP when his penalty is positive, and its tail lowers
//     the penalty and DailyPK.
//   - The PenaltyKeeper (CTJ_PenaltyKeeper::Tick s:0x652080, created by
//     s:0x4eae70 when the penalty comes to 0 with TotalPK above 0, round
//     945's reading; pvp.KeeperAfter) counts 172800 one-second ticks
//     of the PC's update, then lowers TotalPK by 1 (s:0x6523f0 ->
//     s:0x4eafd0(-1)) and counts again while TotalPK stays above 0.
//   - DailyPK goes back to 0 for every player in the world when the server's
//     local calendar day changes (CMainProcess s:0x413fb0 -> s:0x4eb200).
//   - A monster kill lowers a positive penalty by the level gap's step
//     (s:0x4eb6b0, pvp.WorkOff).
//
// OURS, disclosed: murder attacks are behind -player-killing (the engine's
// PK-off byte, CMainProcess+0x42404); the counters, their costs and their
// decay run with the flag either way. Nothing drops at any death (the user's
// standing decision; the engine's chance table s:0x4e6930 is not used). The
// keeper's seconds are kept in a column of their own (the engine keeps the
// timed job in its own table). DailyPK of a player offline at midnight is
// not reset until the next midnight he is online for (OPEN: the engine's
// offline players). The relation map is not saved; a login starts it empty.
// s:0x4fc880(2) and s:0x656500 after a state change, and the event-world
// test s:0x4eb590, are not modelled.

// playerKilling is -player-killing: murder attacks allowed (on) or refused
// 0x3025 (off).
var playerKilling atomic.Bool

// SetPlayerKilling sets -player-killing (cmd/server).
func SetPlayerKilling(on bool) { playerKilling.Store(on) }

// pkSkills is the SP store a flagged death takes its SP from.
var pkSkills atomic.Pointer[skill.Store]

// SetPKSkills installs the SP store (cmd/server).
func SetPKSkills(s skill.Store) {
	if s == nil {
		pkSkills.Store(nil)
		return
	}
	pkSkills.Store(&s)
}

// pkParties is the party hub the relation map's party rule reads.
var pkParties atomic.Pointer[party.Hub]

// SetPKParties installs the party hub (cmd/server).
func SetPKParties(p *party.Hub) { pkParties.Store(p) }

// pkRec is one player's murder book while in the world.
type pkRec struct {
	c      pvp.Counters
	keeper int // the PenaltyKeeper's seconds left; 0 none
	state  byte
	rel    pvp.Relations
	store  character.PKStore
	since  int // seconds since the keeper was last saved
}

var pks = struct {
	mu  sync.Mutex
	m   map[int64]*pkRec
	day time.Time // the last day the daily reset saw
}{m: map[int64]*pkRec{}}

// pkStateOf is characterID's PvP state (0 for one not in the book).
func pkStateOf(characterID int64) byte {
	pks.mu.Lock()
	defer pks.mu.Unlock()
	if r := pks.m[characterID]; r != nil {
		return r.state
	}
	return pvp.StateNeutral
}

// pkCountersOf is characterID's counters.
func pkCountersOf(characterID int64) pvp.Counters {
	pks.mu.Lock()
	defer pks.mu.Unlock()
	if r := pks.m[characterID]; r != nil {
		return r.c
	}
	return pvp.Counters{}
}

// pkHolds reports target in attacker's relation map (vslot_394 step 15).
func pkHolds(attacker, target int64) bool {
	pks.mu.Lock()
	defer pks.mu.Unlock()
	r := pks.m[attacker]
	return r != nil && r.rel.Has(uint32(target))
}

// EncodePKPenalty is 0x30CD {i32}.
func EncodePKPenalty(v int) []byte { return binary.LittleEndian.AppendUint32(nil, uint32(int32(v))) }

// EncodePKDaily is 0x30CE {u8}.
func EncodePKDaily(v int) []byte { return []byte{byte(v)} }

// EncodePKTotal is 0x30D3 {i16}.
func EncodePKTotal(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(int16(v))) }

// sendPKCounters tells sess the counters ch names.
func sendPKCounters(sess *gateway.Session, c pvp.Counters, ch pvp.Changed) {
	if sess == nil {
		return
	}
	if ch.Penalty {
		_ = sess.Send(&proto.Packet{Opcode: OpPKPenalty, Data: EncodePKPenalty(c.Penalty)})
	}
	if ch.Daily {
		_ = sess.Send(&proto.Packet{Opcode: OpPKDaily, Data: EncodePKDaily(c.Daily)})
	}
	if ch.Total {
		_ = sess.Send(&proto.Packet{Opcode: OpPKTotal, Data: EncodePKTotal(c.Total)})
	}
}

// pkSave writes characterID's book.
func pkSave(ctx context.Context, characterID int64, store character.PKStore, c pvp.Counters, keeper int) {
	if store == nil {
		return
	}
	if err := store.SetPK(ctx, characterID, character.PK{Daily: c.Daily, Total: c.Total, Penalty: c.Penalty, Keeper: keeper}); err != nil {
		slog.Warn("saving the PK record failed", "character_id", characterID, "err", err)
	}
}

// pkArrived loads a player's book at his first arrival after a login
// (s:0x4e1120) and tells him his counters; a warp's arrival finds it loaded.
func pkArrived(ctx context.Context, chars character.Store, hub *world.Hub, e world.Entity) {
	store, _ := chars.(character.PKStore)
	pks.mu.Lock()
	if old, ok := pks.m[e.CharacterID]; ok && old.store == store {
		pks.mu.Unlock()
		return
	}
	r := &pkRec{}
	pks.m[e.CharacterID] = r
	pks.mu.Unlock()
	var rec character.PK
	if store != nil {
		if got, err := store.PK(ctx, e.CharacterID); err == nil {
			rec = got
		}
	}
	pks.mu.Lock()
	r.store = store
	r.c = pvp.Counters{Daily: rec.Daily, Total: rec.Total, Penalty: rec.Penalty}
	r.keeper = rec.Keeper
	// s:0x4e1120 (READ): a penalty at login is the murderer state, and no
	// keeper is looked for (the keeper starts when the penalty ends). With
	// no penalty, a TotalPK needs its keeper; the original's "record empty"
	// (s:0x4e1219) sets the penalty to 1 and the murderer state when there
	// is none. OURS: a new keeper instead, as the penalty's end would have
	// started (round 945).
	if r.c.Total >= 1 && r.c.Penalty < 1 && r.keeper <= 0 {
		r.keeper = pvp.KeeperSeconds
	}
	if r.c.Total < 1 {
		r.keeper = 0
	}
	r.state = pvp.LoginState(r.c.Penalty, r.rel.Len() == 0)
	c, state := r.c, r.state
	pks.mu.Unlock()
	// OURS: the original carries the counters in its own-character data,
	// which OpenSRO's is not; the ones not 0 are told here (a client starts
	// them at 0).
	sendPKCounters(e.Session, c, pvp.Changed{Penalty: c.Penalty != 0, Daily: c.Daily != 0, Total: c.Total != 0})
	if state != pvp.StateNeutral {
		bumpPlayerState(e.CharacterID)
		// OURS: the client's own state, which the original's own-character
		// data carries.
		if e.Session != nil {
			_ = e.Session.Send(&proto.Packet{Opcode: OpStateChange, Data: (&StateChange{ObjectID: uint32(e.CharacterID), Kind: StateKindPvP, Value: state}).Encode()})
		}
	}
}

// SaveAllPK saves and drops the book of every player still in the world, for
// a server stop (round 1122): the gateway runs no OnDisconnect for a session
// still open then, and a leave under way would find the store closed. An
// empty book is not written: a counter is saved when it changes.
func SaveAllPK(ctx context.Context) {
	pks.mu.Lock()
	left := pks.m
	pks.m = map[int64]*pkRec{}
	pks.mu.Unlock()
	for id, r := range left {
		if r.c != (pvp.Counters{}) || r.keeper > 0 {
			pkSave(ctx, id, r.store, r.c, r.keeper)
		}
	}
}

// pkLeft saves and drops a leaving player's book.
func pkLeft(characterID int64) {
	pks.mu.Lock()
	r := pks.m[characterID]
	delete(pks.m, characterID)
	pks.mu.Unlock()
	capeDeaths.Delete(characterID)
	if r != nil {
		pkSave(context.Background(), characterID, r.store, r.c, r.keeper)
	}
}

// setPKState is s:0x4e2940: on a change, the byte and 0x30BF kind 7 to the
// player and the view.
func setPKState(hub *world.Hub, characterID int64, state byte) {
	pks.mu.Lock()
	r := pks.m[characterID]
	if r == nil || r.state == state {
		pks.mu.Unlock()
		return
	}
	r.state = state
	pks.mu.Unlock()
	bumpPlayerState(characterID)
	if hub != nil {
		sendAboutPlayerPacket(hub, characterID, true, OpStateChange,
			(&StateChange{ObjectID: uint32(characterID), Kind: StateKindPvP, Value: state}).Encode())
	}
}

// pkChange runs fn on characterID's counters, then tells and saves what it
// changed and, for a penalty change, sets the state and the keeper
// (s:0x4eae70).
func pkChange(ctx context.Context, hub *world.Hub, characterID int64, fn func(c *pvp.Counters) pvp.Changed) pvp.Changed {
	// The hub is read before the book's lock (no lock is taken under it).
	var e world.Entity
	var inWorld bool
	if hub != nil {
		e, inWorld = hub.EntityByCharacterID(characterID)
	}
	pks.mu.Lock()
	r := pks.m[characterID]
	if r == nil {
		pks.mu.Unlock()
		return pvp.Changed{}
	}
	ch := fn(&r.c)
	if ch == (pvp.Changed{}) {
		pks.mu.Unlock()
		return ch
	}
	state, setState := byte(0), false
	if ch.Penalty {
		state, setState = pvp.StateAfterPenalty(r.c.Penalty, r.rel.Len() == 0, inWorld && e.Life == world.LifeDead)
	}
	// Round 945: the keeper starts when the penalty ends, not when it
	// starts (pvp.KeeperAfter).
	r.keeper = pvp.KeeperAfter(r.c, r.keeper, ch)
	c, keeper, store := r.c, r.keeper, r.store
	pks.mu.Unlock()
	if inWorld {
		sendPKCounters(e.Session, c, ch)
	}
	if setState {
		setPKState(hub, characterID, state)
	}
	pkSave(ctx, characterID, store, c, keeper)
	return ch
}

// pkSide is s:0x4e2260's reading of e for the assault test.
func pkSide(ctx context.Context, e world.Entity, hostile bool) pvp.Side {
	s := pvp.Side{Cape: capeOf(e.CharacterID), InJob: inJobMode(ctx, e.CharacterID), Guild: hostile, Level: e.Level}
	if p := pkParties.Load(); p != nil {
		if pt, ok := p.Get(e.CharacterID); ok && pt != nil {
			s.PartyID = int64(pt.ID)
		}
	}
	return s
}

// pkBlow is a landed PvP blow by attacker on victim (a COS's owner for a
// COS): s:0x4e25c0 on the attacker, s:0x4e1df0's map half on the victim.
func pkBlow(ctx context.Context, hub *world.Hub, attacker, victim world.Entity) {
	if attacker.CharacterID == victim.CharacterID {
		return
	}
	hostile := guildsHostile(ctx, attacker.CharacterID, victim.CharacterID)
	as, vs := pkSide(ctx, attacker, hostile), pkSide(ctx, victim, hostile)
	opposed := jobs.Opposed(jobStateNow(ctx, attacker.CharacterID), jobStateNow(ctx, victim.CharacterID))
	pks.mu.Lock()
	ar, vr := pks.m[attacker.CharacterID], pks.m[victim.CharacterID]
	if ar == nil || vr == nil {
		pks.mu.Unlock()
		return
	}
	as.State, vs.State = ar.state, vr.state
	becomes := false
	if playerKilling.Load() {
		becomes = pvp.Assault(&ar.rel, as, vs, uint32(victim.CharacterID), opposed, hostile, true)
	}
	if vr.state == pvp.StateAssaulter {
		vr.rel.Put(uint32(attacker.CharacterID))
	}
	pks.mu.Unlock()
	if becomes {
		setPKState(hub, attacker.CharacterID, pvp.StateAssaulter)
	}
}

// pkKillCredit is a cause-3 kill's pay and credit: the killer is paid
// Formula_MonsterExpReward for the victim, doubled for a murderer victim
// (s:0x4e6980), and an assaulter or murderer killer takes the murder
// credit (s:0x4e1f60).
func pkKillCredit(ctx context.Context, d combatDeps, killer, victim world.Entity, flagged bool) {
	if levelTable != nil {
		if exp, ok := levelTable.KillExp(killer.Level, victim.Level, false); ok && exp > 0 {
			if flagged {
				exp *= 2
			}
			giveCharacterExp(ctx, d, killer, exp)
		}
	}
	if pkStateOf(killer.CharacterID) > pvp.StateNeutral {
		pkChange(ctx, d.hub, killer.CharacterID, func(c *pvp.Counters) pvp.Changed {
			return c.KillCredit(killer.Level, victim.Level)
		})
	}
}

// pkDeathCost is OnDeath's SP loss and tail for victim (the exp loss is
// finishKill's): flagged takes 20 SP (a player's kill) or 60 (a monster's)
// above level 10, then the penalty and DailyPK fall by the cause.
func pkDeathCost(ctx context.Context, hub *world.Hub, victim *character.Character, cause int, flagged bool) {
	if flagged && victim.Level > 10 {
		sp := 60
		if cause == pvp.CausePK {
			sp = 20
		}
		if s := pkSkills.Load(); s != nil {
			if total, err := (*s).AddSkillPoints(ctx, victim.ID, -sp); err == nil && hub != nil {
				if e, ok := hub.EntityByCharacterID(victim.ID); ok && e.Session != nil {
					_ = e.Session.Send(&proto.Packet{Opcode: charmsg.OpCharInfo, Data: charmsg.EncodeSkillPoints(uint32(total), true)})
				}
			}
		}
	}
	pkChange(ctx, hub, victim.ID, func(c *pvp.Counters) pvp.Changed { return c.DeathTail(cause) })
}

// pkWorkOff is s:0x4eb6b0 for a monster kill by characterID.
func pkWorkOff(ctx context.Context, hub *world.Hub, characterID int64, playerLevel, monsterLevel int) {
	if pkCountersOf(characterID).Penalty <= 0 {
		return
	}
	step := pvp.WorkOff(monsterLevel - playerLevel)
	pkChange(ctx, hub, characterID, func(c *pvp.Counters) pvp.Changed {
		if c.Penalty <= 0 {
			return pvp.Changed{}
		}
		return pvp.Changed{Penalty: c.AddPenalty(-step)}
	})
}

// capeDeaths are the characters whose last death was a cape enemy's kill
// (cause 2, kept at +0x72d until the next death): their revive is in place
// whatever they ask (deadstate.go).
var capeDeaths sync.Map // int64 -> struct{}

// noteCapeDeath records whether characterID's death now is cause 2.
func noteCapeDeath(characterID int64, cape bool) {
	if cape {
		capeDeaths.Store(characterID, struct{}{})
		return
	}
	capeDeaths.Delete(characterID)
}

// diedToCape reports characterID's last death a cape enemy's kill.
func diedToCape(characterID int64) bool {
	_, ok := capeDeaths.Load(characterID)
	return ok
}

// pkRevived is GObjPC::Revive's map step (s:0x4df290): an assaulter's map
// is emptied and he is neutral again; a murderer's map is emptied.
func pkRevived(hub *world.Hub, characterID int64) {
	pks.mu.Lock()
	r := pks.m[characterID]
	if r == nil {
		pks.mu.Unlock()
		return
	}
	was := r.state
	r.rel.Clear()
	pks.mu.Unlock()
	if was == pvp.StateAssaulter {
		setPKState(hub, characterID, pvp.StateNeutral)
	}
}

// pkTick is one second of PeriodicUpdate for every player in the book (the
// relation map, the keeper) and the daily reset, at now.
func pkTick(def *world.Hub, now time.Time) {
	type stateSet struct {
		id    int64
		state byte
	}
	type counted struct {
		id     int64
		c      pvp.Counters
		ch     pvp.Changed
		keeper int
		store  character.PKStore
	}
	type seen struct {
		dead  bool
		party map[uint32]bool
	}
	var sets []stateSet
	var told []counted
	parties := pkParties.Load()
	// The hub and the parties are read first, outside the book's lock.
	pks.mu.Lock()
	ids := make([]int64, 0, len(pks.m))
	for id := range pks.m {
		ids = append(ids, id)
	}
	pks.mu.Unlock()
	info := make(map[int64]seen, len(ids))
	for _, id := range ids {
		var s seen
		if hub := hubOfChar(def, id); hub != nil {
			if e, ok := hub.EntityByCharacterID(id); ok {
				s.dead = e.Life == world.LifeDead
			}
		}
		if parties != nil {
			if pt, in := parties.Get(id); in && pt != nil {
				s.party = map[uint32]bool{}
				for _, mb := range pt.Members {
					s.party[uint32(mb.CharacterID)] = true
				}
			}
		}
		info[id] = s
	}
	pks.mu.Lock()
	newDay := false
	y, m, d := now.Date()
	if py, pm, pd := pks.day.Date(); !pks.day.IsZero() && (y != py || m != pm || d != pd) {
		newDay = true
	}
	pks.day = now
	for id, r := range pks.m {
		s := info[id]
		var same func(uint32) bool
		if s.party != nil {
			same = func(uid uint32) bool { return s.party[uid] }
		}
		if st, set := r.rel.Tick(same, r.c.Penalty, s.dead); set && st != r.state {
			sets = append(sets, stateSet{id, st})
		}
		var ch pvp.Changed
		if r.keeper > 0 {
			r.keeper--
			r.since++
			if r.keeper == 0 {
				ch.Total = r.c.AddTotal(-1)
				if r.c.Total > 0 {
					r.keeper = pvp.KeeperSeconds
				}
			}
		}
		if newDay && r.c.Daily > 0 {
			ch.Daily = r.c.AddDaily(-r.c.Daily)
		}
		if ch != (pvp.Changed{}) || r.since >= 300 {
			r.since = 0
			told = append(told, counted{id, r.c, ch, r.keeper, r.store})
		}
	}
	pks.mu.Unlock()
	for _, s := range sets {
		setPKState(hubOfChar(def, s.id), s.id, s.state)
	}
	for _, t := range told {
		if t.ch != (pvp.Changed{}) {
			if hub := hubOfChar(def, t.id); hub != nil {
				if e, ok := hub.EntityByCharacterID(t.id); ok {
					sendPKCounters(e.Session, t.c, t.ch)
				}
			}
		}
		pkSave(context.Background(), t.id, t.store, t.c, t.keeper)
	}
	battleTick(def, now)
}

// RunPK runs pkTick once a second until ctx ends (cmd/server).
func RunPK(ctx context.Context, hub *world.Hub) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			pkTick(hub, now)
		}
	}
}
