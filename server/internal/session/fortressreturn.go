package session

import (
	"context"
	"encoding/binary"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// timedJobFortReturn is the wait between two returns to the fortress, kept
// across a relog (OURS number).
const timedJobFortReturn = 0x61

// returnToFortress serves siege.OpReturn.
func (rt *fortressRuntime) returnToFortress(ctx context.Context, sess *gateway.Session, data []byte) {
	hub := rt.hub.For(sess)
	e, ok := hub.EntityBySession(sess.ID())
	if !ok || len(data) < 4 {
		return
	}
	if code := rt.takeToFortress(ctx, sess, hub, e, int64(binary.LittleEndian.Uint32(data))); code != 0 {
		sendStall(sess, siege.OpReturnResult, siege.EncodeReturnRefusal(code))
	}
}

func (rt *fortressRuntime) takeToFortress(ctx context.Context, sess *gateway.Session, hub *world.Hub, e world.Entity, id int64) uint16 {
	g := guildOfCharacter(ctx, e.CharacterID)
	if g == nil || !holdsFortress(id, g.ID) {
		return siege.ErrReturnNotHeld
	}
	if inJobMode(ctx, e.CharacterID) {
		return siege.ErrReturnInSuit
	}
	field := fortressStanding.Load()
	_, event := eventTeams.Load(e.CharacterID)
	// A dead character is OURS to refuse.
	if field == nil || event || hub != rt.hub || e.Life == world.LifeDead {
		return siege.ErrReturnNotHere
	}
	now, timed := time.Now(), gameWorldDeps().Timed
	if fortReturnWait(ctx, e.CharacterID, now) > 0 {
		return siege.ErrReturnTooSoon
	}
	at, ok := field.atPoint(id, revivalGate)
	if !ok {
		return siege.ErrReturnNotHere
	}
	moved, err := warpGuarded(ctx, sess, gameWorldDeps().Equipment, rt.chars, hub, gameWorldDeps().Zerk, at, "return to the fortress")
	if err != nil || !moved {
		slog.Warn("fortress: returning to it", "fortress", id, "character_id", e.CharacterID, "err", err)
		return siege.ErrReturnNotHere
	}
	if timed != nil {
		if err := timed.Put(ctx, timedjob.Job{CharID: e.CharacterID, Type: timedJobFortReturn, Start: now, End: now.Add(siege.ReturnWait)}); err != nil {
			slog.Warn("fortress: keeping a return's wait", "character_id", e.CharacterID, "err", err)
		}
	}
	sendStall(sess, proto.OpTimedJobPush, siege.EncodeReturnWait(siege.ReturnWait))
	slog.Info("fortress: returned to it", "fortress", id, "character_id", e.CharacterID, "guild_id", g.ID)
	return 0
}

// fortReturnWait is what is left of characterID's wait.
func fortReturnWait(ctx context.Context, characterID int64, now time.Time) time.Duration {
	timed := gameWorldDeps().Timed
	if timed == nil {
		return 0
	}
	jobs, err := timed.List(ctx, characterID)
	if err != nil {
		return 0
	}
	for _, j := range jobs {
		if j.Type == timedJobFortReturn && now.Before(j.End) {
			return j.End.Sub(now)
		}
	}
	return 0
}
