package session

import (
	"context"
	"encoding/binary"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// remove serves CmdDismiss and CmdTakeDown on the guard or barricade uid, body
// being the fortress (READ s:0x633ec0, s:0x634020).
func (rt *fortressRuntime) remove(ctx context.Context, sess *gateway.Session, e world.Entity, uid uint32, cmd byte, body []byte) {
	answer, code := []byte{cmd, 1}, uint16(siege.ErrFailed)
	if f := fortressStanding.Load(); f != nil && len(body) >= 4 {
		g, fortress := guildOfCharacter(ctx, e.CharacterID), int64(binary.LittleEndian.Uint32(body))
		if cmd == siege.CmdDismiss {
			code = f.dismissFor(g, e.CharacterID, int64(uid), fortress)
		} else {
			answer, code = f.takeDown(g, e.CharacterID, uid, fortress)
		}
	}
	if code != 0 {
		answer = siege.EncodeRefusal(cmd, code)
	}
	sendStall(sess, siege.ResponseOpcode, answer)
}

func (f *fortressField) dismissFor(g *guild.Guild, characterID, id, fortress int64) uint16 {
	v := guardOf(id)
	switch {
	case v == nil:
		return siege.ErrNotAGuard
	case g == nil || g.ID != v.guild:
		return siege.ErrNotGuilds
	case !positioned(g, characterID, siege.MayDismiss):
		return siege.ErrDismissRank
	case v.fortress != fortress:
		return siege.ErrFailed
	}
	f.dismiss([]int64{id})
	slog.Info("fortress: guard dismissed", "fortress", fortress, "guild_id", g.ID, "monster", id, "character_id", characterID)
	return 0
}

func (f *fortressField) takeDown(g *guild.Guild, characterID int64, uid uint32, fortress int64) ([]byte, uint16) {
	f.mu.Lock()
	var s *fortressStruct
	for _, o := range f.structs {
		if o.uid == uid && o.Kind == siege.Barricade && !o.gone {
			s = o
		}
	}
	code := uint16(0)
	switch {
	case s == nil:
		code = siege.ErrNotBuilt
	case g == nil || g.ID != s.Guild:
		code = siege.ErrNotGuilds
	case !positioned(g, characterID, siege.MayOperate):
		code = siege.ErrTakeDownRank
	case s.fortress != fortress:
		code = siege.ErrFailed
	}
	if code != 0 {
		f.mu.Unlock()
		return nil, code
	}
	f.fall(s)
	f.mu.Unlock()
	// The same news as a broken one's (READ s:0x63417f).
	toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeStructState(fortress, uid, s.ID, siege.StateBroken)})
	f.resend(fortress, uid)
	slog.Info("fortress: barricade taken down", "fortress", fortress, "guild_id", g.ID, "structure", s.ID, "character_id", characterID)
	return siege.EncodeTakenDown(s.ID), 0
}
