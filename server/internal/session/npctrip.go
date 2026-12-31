package session

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// NPCTrip is where a talk line of an NPC of the server owner's own takes a
// player (round 1311, OURS; internal/customnpc), what it costs and who may go.
type NPCTrip struct {
	NPC, Label string
	Region     int
	X, Y, Z    float64
	Fee        int64
	MinLevel   int
	MaxLevel   int // 0: no limit
}

func (tr NPCTrip) point() teleport.Point {
	return teleport.Point{Code: "OWN_NPC_TRIP", Region: tr.Region, X: int(tr.X), Y: int(tr.Y), Z: int(tr.Z)}
}

// Reachable reports whether a player can be put at the trip's end.
func (tr NPCTrip) Reachable() bool {
	if worldmap.IsDungeonRegion(tr.Region) && !ServedDungeon(tr.Region) {
		return false
	}
	_, _, _, _, ok := teleportArrival(tr.point())
	return ok
}

// link is the trip as the gates' rule evaluator reads one: nobody with a
// transport out (rule 2), and the levels (rule 1).
func (tr NPCTrip) link() teleport.Link {
	most := tr.MaxLevel
	if most == 0 {
		most = 255
	}
	return teleport.Link{Fee: tr.Fee, Rules: []teleport.Rule{{Type: 2}, {Type: 1, D1: tr.MinLevel, D2: most}}}
}

// npcTraveller is the gates' teleporter, which the trips use too.
var npcTraveller atomic.Pointer[teleporter]

// trip takes the session's player on tr: a gate's tests in a gate's order
// (teleporter.use), its fee, its receipt and its move. The caller has measured
// the reach to the NPC.
func (t *teleporter) trip(ctx context.Context, sess *gateway.Session, tr NPCTrip) error {
	refuse := func(code uint16, reason string) error {
		if t.logger != nil {
			t.logger.Info("NPC trip refused", "npc", tr.NPC, "trip", tr.Label, "code", code, "reason", reason)
		}
		return sess.Send(&proto.Packet{Opcode: OpTeleportResult, Data: (&TeleportResult{Code: code, Reason: reason}).Encode()})
	}
	hub := t.hub.For(sess)
	current, ok := hub.EntityBySession(sess.ID())
	if !ok {
		return refuse(0, "not in the world")
	}
	if current.Life == world.LifeDead {
		return refuse(0, deadRefusal)
	}
	if scrollCastingOn(sess) {
		return refuse(teleportScrollWorking, teleportRefusalReason(teleportScrollWorking))
	}
	zone, bucket, pos, frame, ok := teleportArrival(tr.point())
	if !ok {
		return refuse(0, "that destination is not a place OpenSRO can put a player yet")
	}
	pos.Y = tr.Y // the floor nearest to it (warpAcross)
	c, err := t.chars.GetByID(ctx, current.CharacterID)
	if err != nil || c == nil {
		return refuse(0, "lookup failed")
	}
	if code := teleport.CheckRestrictions(tr.link(), c.Level, teleport.PvPState(pkStateOf(c.ID)), jobStateNow(ctx, c.ID),
		ownsTransport(c.ID), false); code != 0 {
		return refuse(code, teleportRefusalReason(code))
	}
	if line, refused := scopedTeleportRefusal(ctx, sess, current, settings.RuleActionTeleportGate, tr.point().Code, 0,
		func() (ruleDest, bool) { return destAt(bucket, frame, pos), true }, "", false); refused {
		return refuse(RuleErrScoped, line)
	}
	fee := tr.Fee
	if t.free {
		fee = 0
	}
	if fee > 0 {
		if err := t.chars.DeductGold(ctx, c.ID, fee); err != nil {
			if errors.Is(err, character.ErrInsufficientGold) {
				return refuse(teleport.ErrNotEnoughMoney, teleportRefusalReason(teleport.ErrNotEnoughMoney))
			}
			return refuse(0, "charging the fee failed")
		}
	}
	if t.logger != nil {
		t.logger.Info("NPC trip", "npc", tr.NPC, "trip", tr.Label, "character", c.Name, "zone", zone, "x", pos.X, "z", pos.Z, "fee", fee)
	}
	moved := false
	err = sess.Send(&proto.Packet{Opcode: OpTeleportResult, Data: (&TeleportResult{OK: true, Fee: fee}).Encode()})
	if err == nil {
		moved, err = warpVia(ctx, sess, t.eq, t.chars, t.hub, t.zerk, zone, bucket, pos, frame, "npc trip")
	}
	if !moved && fee > 0 {
		if rerr := t.chars.AddGold(ctx, c.ID, fee); rerr != nil && t.logger != nil {
			t.logger.Error("NPC trip: giving the fee back after a failed move", "character", c.Name, "fee", fee, "err", rerr)
		}
	}
	return err
}
