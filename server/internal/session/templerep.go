package session

// The Job Temple's reputation (round 1144, internal/temple,
// docs/protocol/job_temple.md): the quests' points, the side an opening goes
// to, the window's messages and the icon.

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	reputation "github.com/TheOpenSRO/OpenSRO/server/internal/temple"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// templeBoard is the running reputation, nil on a server without the temple.
var templeBoard atomic.Pointer[reputation.Board]

// SetTempleReputation takes up what store kept.
func SetTempleReputation(ctx context.Context, store reputation.Store) error {
	b, err := reputation.NewBoard(ctx, store)
	if err == nil {
		templeBoard.Store(b)
	}
	return err
}

// templeOpenings are the schedule rows of the temples that keep a reputation.
var templeOpenings = [reputation.Count]string{reputation.Anubis: "anubis", reputation.Haroeris: "haroeris"}

// templePoints gives a finished quest's points to its job's side. The quest
// asks for the job at its start; that the job at the end is the same one is
// INFERRED.
func templePoints(ctx context.Context, characterID int64, q *quest.Quest) {
	b := templeBoard.Load()
	id, ok := reputation.ByCode(q.Temple)
	if b == nil || !ok {
		return
	}
	won, err := b.Add(ctx, id, uint8(q.JobType), uint32(q.TemplePoints))
	if err != nil {
		slog.Warn("temple: the reputation was not saved", "err", err)
	}
	if won {
		slog.Info("temple: reputation won", "character_id", characterID, "quest", q.Code, "temple", q.Temple,
			"job", q.JobType, "points", q.TemplePoints)
	}
}

// sideAt is the side the opening of the hour at goes to (READ m:0x434d60).
func (t *jobTemple) sideAt(ctx context.Context, o gameworld.TempleOpening, at time.Time) uint8 {
	b := templeBoard.Load()
	if t.everyone || b == nil {
		return gameworld.TempleSideAll
	}
	for id, name := range templeOpenings {
		if name != o.Name {
			continue
		}
		side, err := b.Settle(ctx, reputation.ID(id), at)
		if err != nil {
			slog.Warn("temple: the opening's side was not saved", "err", err)
		}
		return side
	}
	return gameworld.TempleSideAll // Selkis and Neith
}

// templePeriods are each temple's last and next opening.
func templePeriods(now time.Time) (out [reputation.Count]reputation.Period) {
	for id, name := range templeOpenings {
		for _, o := range gameworld.TempleOpenings {
			if o.Name == name {
				out[id].Last, out[id].Next = openingsAround(o.Times, now)
			}
		}
	}
	return out
}

// appendOpenings adds a temple's last and next opening to its notice; Selkis'
// and Neith's carries none (READ s:0x67c1a0, s:0x67d0c0, c:0x876123).
func appendOpenings(b []byte, rooms string, now time.Time) []byte {
	for id, name := range templeOpenings {
		if name == rooms {
			return templePeriods(now)[id].Append(b)
		}
	}
	return b
}

// openingsAround is the latest opening not after now and the first after it.
func openingsAround(times []time.Duration, now time.Time) (last, next time.Time) {
	y, m, d := now.Date()
	for day := -1; day <= 1; day++ {
		for _, t := range times {
			at := time.Date(y, m, d+day, int(t/time.Hour), int(t/time.Minute)%60, int(t/time.Second)%60, 0, now.Location())
			if at.After(now) {
				if next.IsZero() || at.Before(next) {
					next = at
				}
			} else if at.After(last) {
				last = at
			}
		}
	}
	return last, next
}

// The associates of the two sides (READ s:0x51ad80).
var templeAssociates = map[string]uint8{
	"NPC_SD_M_AREA_MERCHANT": gameworld.TempleSideMerchantHunters,
	"NPC_SD_M_AREA_HUNTER":   gameworld.TempleSideMerchantHunters,
	"NPC_SD_T_AREA_THIEF":    gameworld.TempleSideThieves,
}

// TempleHandler answers the reputation window (READ s:0x51ad80, s:0x51b240).
func TempleHandler(hub *world.Hub) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != reputation.OpBoard && p.Opcode != reputation.OpPoints {
			return nil
		}
		e, ok := hub.For(sess).EntityBySession(sess.ID())
		if !ok {
			return nil
		}
		b := templeBoard.Load()
		if p.Opcode == reputation.OpPoints {
			if b == nil {
				return nil
			}
			return sess.Send(&proto.Packet{Opcode: reputation.OpPointsAck, Data: reputation.EncodePoints(b.All())})
		}
		if r, refused := templeBoardRefusal(ctx, e, p.Data); refused || b == nil {
			return sess.Send(&proto.Packet{Opcode: reputation.OpBoardAck, Data: reputation.EncodeRefusal(r)})
		}
		return sess.Send(&proto.Packet{Opcode: reputation.OpBoardAck, Data: reputation.EncodeBoard(b.All(), templePeriods(time.Now()))})
	}
}

func templeBoardRefusal(ctx context.Context, e world.Entity, data []byte) (reputation.Refusal, bool) {
	job := jobStateNow(ctx, e.CharacterID)
	if job == 0 {
		return reputation.RefuseJob, true
	}
	if e.Level < reputation.MinLevel {
		return reputation.RefuseLevel, true
	}
	npc, icon, ok := reputation.DecodeBoard(data)
	if !ok {
		return reputation.RefuseError, true
	}
	if icon {
		return 0, false
	}
	pl, code := npcTarget(e, npc)
	if code != 0 || pl.npc == nil || templeAssociates[pl.npc.Code] == 0 {
		return reputation.RefusePlace, true
	}
	if !gameworld.JobMayUse(gameworld.TempleAccess(templeAssociates[pl.npc.Code]), job) {
		return reputation.RefuseSide, true
	}
	return 0, false
}

// templeWorlds are the worlds that show the reputation icon (READ s:0x51abb0).
var templeWorlds = map[string]bool{gameworld.TempleHall: true, gameworld.TempleSelkis: true, gameworld.TempleNeith: true,
	gameworld.TempleAnubis: true, gameworld.TempleIsis: true, gameworld.TempleHaroeris: true, gameworld.TempleSeth: true}

// templeIcon shows the reputation icon to a character arriving in the temple
// and hides it from one arriving anywhere else, from level 105 (READ
// s:0x51abb0); held arrivals get it with their others.
func templeIcon(sess *gateway.Session, characterID int64, level int, to *world.Hub, held bool) {
	if level < reputation.MinLevel || templeBoard.Load() == nil {
		return
	}
	on := byte(0)
	if w := instanceOf(to); w != nil && w.Ref != nil && templeWorlds[w.Ref.Code] {
		on = 1
	}
	pkt := &proto.Packet{Opcode: reputation.OpIcon, Data: []byte{on}}
	if held {
		queueForArrival(characterID, pkt, true)
		return
	}
	_ = sess.Send(pkt)
}
