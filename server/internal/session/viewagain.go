package session

import (
	"context"
	"log/slog"
	"sort"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 910 (OURS; docs/protocol/view_again.md): the view sent again.
//
// A client's bot bridge lets a program attach to a character that is already
// in the world (docs/protocol/bot_bridge.md). The program is handed every
// frame the client receives from then on, but the spawns of the bodies in
// view came before it attached. Monsters and ground items have list
// requests of their own (OpMonsterList, OpGroundItemList); the players, the
// NPCs and the COS had none, so this asks for them: the server sends the
// requesting session, and nobody else, the spawns of what its client holds
// now. Nothing in the world changes and no other session hears of it.
//
// It is OpenSRO's own design: the original game has nothing of the kind.

// OpViewAgain asks for the view's spawns again: client -> server, in the
// world. Payload: u8 version (1). Every request that can be read is
// answered with one OpViewAgainAnswer.
const OpViewAgain uint16 = 0x000E

// OpViewAgainAnswer answers one OpViewAgain: server -> client, u8 version
// (1), u8 verdict (ViewAgainSent, ViewAgainTooSoon, ViewAgainNotInWorld).
// After ViewAgainSent the spawns follow it.
const OpViewAgainAnswer uint16 = 0x000F

// ViewAgainVersion is the only version of the two messages.
const ViewAgainVersion byte = 1

const (
	// ViewAgainSent: the spawns follow.
	ViewAgainSent byte = 1
	// ViewAgainTooSoon: asked again within ViewAgainInterval of a request
	// that was answered ViewAgainSent; nothing is sent.
	ViewAgainTooSoon byte = 2
	// ViewAgainNotInWorld: the session has no character in the world, or
	// its view is not open yet (between a world entry or zone change and
	// its result): the arrival sends the view anyway.
	ViewAgainNotInWorld byte = 3
)

// ViewAgainInterval is the least time between two requests of one session
// that are answered with the spawns (OURS).
const ViewAgainInterval = 5 * time.Second

// viewAgainKey is the gateway.Session value the time of the last request
// answered ViewAgainSent is kept under.
const viewAgainKey = "session.view_again_at"

// ViewAgainHandler answers OpViewAgain (round 910, OURS). After the answer
// ViewAgainSent the session is sent, in this order:
//
//  1. the players its client holds, as group spawns (0x3017 / 0x3019 /
//     0x3018), one group per block, each group followed by what follows a
//     player's spawn at an arrival: its buffs and states, its switched
//     items, its COS (0x3015 each), its plate colours and its title;
//  2. its own COS, each as a 0x3015 and its 0x30C8;
//  3. on the NPC window's next tick (not in this handler's own send), the
//     whole NPC window, as a world entry gets it.
//
// The spawn type bytes are those of a body met on the way, not of one
// that has just appeared. A payload that is not exactly the version byte
// is ignored and gets no answer, as an unreadable bot hello is.
//
// hub is the open world's; a session in an instance is served from its own
// (sessionHub).
func ViewAgainHandler(hub *world.Hub, logger *slog.Logger) gateway.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpViewAgain {
			return nil
		}
		if len(p.Data) != 1 || p.Data[0] != ViewAgainVersion {
			logger.Debug("view again ignored", "addr", sess.RemoteAddr(), "bytes", len(p.Data))
			return nil
		}
		now := time.Now()
		verdict, v, viewer := viewAgainVerdict(hub, sess, now)
		if err := sess.Send(&proto.Packet{Opcode: OpViewAgainAnswer, Data: []byte{ViewAgainVersion, verdict}}); err != nil {
			return err
		}
		if verdict != ViewAgainSent {
			return nil
		}
		players := respawnKnownPlayers(v, viewer, now)
		pets := respawnOwnCOS(ctx, viewer, now)
		// The NPC window (and an instance's gates) forgets what it sent this
		// session: its next tick sends the window whole, to this session
		// only, as after a world entry.
		forgetNPCWindow(sess.ID())
		logger.Info("view again", "character", viewer.Name, "players", players, "own_cos", pets)
		return nil
	}
}

// viewAgainVerdict decides one readable request of sess at now: the verdict
// and, for ViewAgainSent, the view and the entity the spawns are built from.
// ViewAgainSent starts the session's interval.
func viewAgainVerdict(hub *world.Hub, sess *gateway.Session, now time.Time) (byte, *playerView, world.Entity) {
	h := sessionHub(sess)
	if h == nil {
		h = hub
	}
	if h == nil {
		return ViewAgainNotInWorld, nil, world.Entity{}
	}
	viewer, ok := h.EntityBySession(sess.ID())
	if !ok {
		return ViewAgainNotInWorld, nil, world.Entity{}
	}
	v, _ := viewFor(sess, viewer.CharacterID)
	if v == nil || !viewIsOpen(v) {
		return ViewAgainNotInWorld, nil, world.Entity{}
	}
	if last, ok := sess.Get(viewAgainKey); ok {
		if at, ok := last.(time.Time); ok && now.Sub(at) < ViewAgainInterval {
			return ViewAgainTooSoon, nil, world.Entity{}
		}
	}
	sess.Set(viewAgainKey, now)
	return ViewAgainSent, v, viewer
}

// viewIsOpen reports whether v's client has had its result.
func viewIsOpen(v *playerView) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.open
}

// respawnKnownPlayers sends viewer's session the group spawns of the players
// its client holds (v.known) and still sees, one group per block, each
// followed by what follows a spawn (playerSpawn.after), and returns how
// many. The known set is not changed: nobody is added to it or dropped from
// it, so every later message about these players is sent as before. The
// records are read before the view's lock is taken and checked again under
// it, as spawnPlayersTo does.
func respawnKnownPlayers(v *playerView, viewer world.Entity, now time.Time) int {
	d := v.deps
	if d.hub == nil || viewer.Session == nil {
		return 0
	}
	v.mu.Lock()
	ids := make([]int64, 0, len(v.known))
	for id := range v.known {
		ids = append(ids, id)
	}
	v.mu.Unlock()
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var built []playerSpawn
	for _, id := range ids {
		o, ok := d.hub.EntityByCharacterID(id)
		if !ok || o.Session == nil || !d.hub.Sees(viewer.Session.ID(), o.Session.ID()) {
			continue
		}
		if s, ok := buildPlayerSpawn(d, o, now); ok {
			built = append(built, s)
		}
	}
	if len(built) == 0 {
		return 0
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.open || playerViewOf(viewer.CharacterID) != v {
		return 0
	}
	byCell := map[combat.Cell][]playerSpawn{}
	for _, s := range built {
		if _, held := v.known[s.e.CharacterID]; !held || !buffBooks.CanSee(viewer.CharacterID, s.e.CharacterID) {
			continue // despawned since: its client no longer holds it
		}
		s, ok := s.fresh(d)
		if !ok {
			continue
		}
		byCell[s.e.Cell] = append(byCell[s.e.Cell], s)
	}
	var frames []*gateway.Frame
	sent := 0
	for _, c := range ownCellLast(playerCellsInOrder(byCell), viewer.Cell) {
		group := byCell[c]
		sortSpawnsByUID(group)
		var body []byte
		for _, s := range group {
			body = append(body, s.record...)
		}
		gfs, err := npcspawn.GroupFrames(npcspawn.GroupSpawn, len(group), body, pcGroupChunk)
		if err != nil {
			continue
		}
		for _, gf := range gfs {
			frames = append(frames, gateway.MustFrame(&proto.Packet{Opcode: gf.Opcode, Data: gf.Data}))
		}
		for _, s := range group {
			frames = append(frames, s.after...)
		}
		sent += len(group)
	}
	if len(frames) > 0 {
		_ = viewer.Session.SendFrames(frames...)
	}
	return sent
}

// respawnOwnCOS sends viewer its own COS again, where they stand: each one's
// 0x3015 (as one met on the way) and its 0x30C8, as cosArrived sends them at
// an arrival, and returns how many. Nothing is moved.
func respawnOwnCOS(ctx context.Context, viewer world.Entity, now time.Time) int {
	if !cosWorld.depsNow().enabled {
		return 0
	}
	out := cosWorld.owned(viewer.CharacterID)
	for _, o := range out {
		cosWorld.mu.Lock()
		itemID, recID := o.itemID, o.rec.ID
		cosWorld.mu.Unlock()
		sendToCOSOwner(o, npcspawn.OpSingleSpawn, append(cosWorld.spawnRecord(o, now), cosSpawnTypeKnown))
		slot := -1
		if itemID != 0 {
			slot, _ = cosItemSlot(ctx, viewer.CharacterID, recID)
		}
		sendCOSData(o, slot)
	}
	return len(out)
}
