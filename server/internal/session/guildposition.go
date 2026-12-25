package session

import (
	"context"
	"encoding/binary"
	"log/slog"
	"slices"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1065: the fortress positions a guild's master gives (docs/protocol/siege.md,
// "The guild's positions").

// positionLimits is how many members may hold each position (READ s:0x5c7bb0).
var positionLimits = map[uint8]int{
	siege.SiegeDeputy: 4, siege.SiegeEngineer: 10,
	siege.SiegeBattleManager: 1, siege.SiegeProducer: 1, siege.SiegeTrainerAdmin: 1,
}

// needsFortress are the positions of a fortress's holder alone.
var needsFortress = []uint8{siege.SiegeBattleManager, siege.SiegeProducer, siege.SiegeTrainerAdmin}

// handlePosition is s:0x5c7bb0, its tests in its order.
func (d guildOpsDeps) handlePosition(ctx context.Context, sess *gateway.Session, e world.Entity, data []byte) error {
	if len(data) < 5 {
		return nil
	}
	to, position := int64(binary.LittleEndian.Uint32(data)), data[4]
	fail := func(code uint16) error {
		sendGuild(sess, guild.OpPositionResult, guild.EncodeFail(code))
		return nil
	}
	g, err := d.guilds.GetByCharacter(ctx, e.CharacterID)
	if err != nil {
		return fail(guild.CodeNotInGuild)
	}
	if g.LeaderID != e.CharacterID {
		return fail(guild.CodePermissionDenied)
	}
	if fortressWarOf(ctx, g.ID) {
		return fail(guild.CodeFortressPeriod)
	}
	m, ok := memberOf(g, to)
	if !ok {
		return fail(3)
	}
	limit, known := positionLimits[position]
	switch {
	case to == g.LeaderID && position == guild.SiegeNone, position == guild.SiegeCommander:
		return fail(guild.CodePositionMaster)
	case position == guild.SiegeNone && m.SiegeAuthority == guild.SiegeNone:
		return fail(guild.CodePositionNone)
	case position != guild.SiegeNone && (to == g.LeaderID || m.SiegeAuthority != guild.SiegeNone):
		return fail(guild.CodePositionHeld)
	case position == guild.SiegeNone:
	case !known: // OURS
		return fail(guild.CodeFailed)
	case slices.Contains(needsFortress, position) && !holdsAnyFortress(ctx, g.ID):
		return fail(guild.CodePositionNoFort)
	default:
		held := 0
		for _, o := range g.Members {
			if o.SiegeAuthority == position {
				held++
			}
		}
		if held >= limit {
			return fail(guild.CodePositionTaken)
		}
	}
	if !d.setPositions(ctx, g.ID, []guild.PositionChange{{CharacterID: to, Position: position}}) {
		return fail(guild.CodeFailed)
	}
	out := binary.LittleEndian.AppendUint32([]byte{1}, uint32(e.CharacterID))
	sendGuild(sess, guild.OpPositionResult, append(binary.LittleEndian.AppendUint32(out, uint32(to)), position))
	slog.Info("guild position given", "guild_id", g.ID, "to", to, "position", position)
	return nil
}

// setPositions stores positions and tells the members (READ s:0x5c57c0).
func (d guildOpsDeps) setPositions(ctx context.Context, guildID int64, changes []guild.PositionChange) bool {
	m := d.manage()
	if m == nil {
		return false
	}
	after, err := m.SetSiegePositions(ctx, guildID, changes)
	if err != nil {
		slog.Warn("guild positions not saved", "guild_id", guildID, "err", err)
		return false
	}
	for _, c := range changes {
		if mm, ok := memberOf(after, c.CharacterID); ok {
			d.toMembers(after, guild.OpUpdate, guild.EncodeMemberFields(guild.MemberFieldSiege, mm, guild.MemberLive{}), 0)
			refreshGuildPlate(d.hub, c.CharacterID, after) // its line names the position (round 1094)
		}
	}
	return true
}

// dropFortressPositions takes from a guild that lost its fortress the positions
// only a holder has (READ s:0x5c5960).
func dropFortressPositions(ctx context.Context, guildID int64) {
	d := guildOps.Load()
	if d == nil {
		return
	}
	g, err := d.guilds.Get(ctx, guildID)
	if err != nil {
		return
	}
	var gone []guild.PositionChange
	for _, m := range g.Members {
		if m.CharacterID != g.LeaderID && slices.Contains(needsFortress, m.SiegeAuthority) {
			gone = append(gone, guild.PositionChange{CharacterID: m.CharacterID})
		}
	}
	if len(gone) > 0 {
		d.setPositions(ctx, guildID, gone)
	}
}

// holdsAnyFortress reports a guild that holds a fortress.
func holdsAnyFortress(ctx context.Context, guildID int64) bool {
	rt := fortressRT.Load()
	if rt == nil {
		return false
	}
	fs, err := rt.store.List(ctx)
	return err == nil && slices.ContainsFunc(fs, func(f siege.Fortress) bool { return f.Holder() == guildID })
}

// fortressWarOf reports a war a guild is in, as a holder or signed up (READ
// s:0x5c5760).
func fortressWarOf(ctx context.Context, guildID int64) bool {
	rt := fortressRT.Load()
	if rt == nil || fortressPeriods()&siege.PeriodWar == 0 {
		return false
	}
	if holdsAnyFortress(ctx, guildID) {
		return true
	}
	rs, err := rt.store.Requests(ctx)
	return err == nil && slices.ContainsFunc(rs, func(r siege.Request) bool { return r.GuildID == guildID })
}
