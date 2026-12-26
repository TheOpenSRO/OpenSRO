package session

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The battle aide's work on a fortress's structures (round 1062,
// docs/protocol/siege.md "Repair and upgrade").

// loadFortressStructs brings the structures to what was last saved of them.
func loadFortressStructs(ctx context.Context) {
	f, rt := fortressStanding.Load(), fortressRT.Load()
	if f == nil || rt == nil {
		return
	}
	saved, err := rt.store.SavedStructs(ctx)
	if err != nil {
		slog.Error("fortress: reading the structures", "err", err)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range saved {
		s := f.structOf(v.Fortress, v.ID)
		o, ok := f.objects[v.Code]
		if s == nil || !ok || o.Kind != uint8(s.Kind) {
			slog.Warn("fortress: a saved structure is not there", "fortress", v.Fortress, "structure", v.ID, "code", v.Code)
			continue
		}
		s.Level, s.State, s.made = structLevel(v.Code), v.State, v.Made
		f.become(s, o)
		s.HP = min(max(v.HP, 0), o.MaxHP)
		f.show(s)
	}
}

// become makes s the object o. f.mu is held.
func (f *fortressField) become(s *fortressStruct, o gameworld.FortressObject) {
	s.refID, s.codeName, s.MaxHP = o.ID, o.Code, o.MaxHP
	if m, ok := f.monsters.Get(int64(s.uid)); ok {
		m.Name, m.CodeName, m.RefObjID = o.Code, o.Code, int64(o.ID)
		f.monsters.SpawnStructure(m)
	}
}

func (f *fortressField) structOf(fortress int64, id int) *fortressStruct {
	for _, s := range f.structs {
		if s.fortress == fortress && s.ID == id {
			return s
		}
	}
	return nil
}

func (s *fortressStruct) saved() siege.Saved {
	return siege.Saved{Fortress: s.fortress, ID: s.ID, Code: s.codeName, HP: s.HP, State: s.State, Made: s.made}
}

// save keeps a fortress's lasting structures.
func (f *fortressField) save(ctx context.Context, fortress int64) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	f.mu.Lock()
	var all []siege.Saved
	for _, s := range f.structs {
		if s.fortress == fortress && s.Kind <= siege.Position {
			all = append(all, s.saved())
		}
	}
	f.mu.Unlock()
	for _, v := range all {
		f.saveOne(ctx, v)
	}
}

func (f *fortressField) saveOne(ctx context.Context, v siege.Saved) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	if err := rt.store.SaveStruct(ctx, v); err != nil {
		slog.Error("fortress: saving a structure", "fortress", v.Fortress, "structure", v.ID, "err", err)
	}
}

// aide serves the battle aide's commands, body starting at the fortress.
func (rt *fortressRuntime) aide(ctx context.Context, sess *gateway.Session, e world.Entity, cmd byte, body []byte) {
	reply := func(b []byte) { sendStall(sess, siege.ResponseOpcode, b) }
	f := fortressStanding.Load()
	if len(body) < 4 || f == nil {
		reply(siege.EncodeRefusal(cmd, siege.ErrFailed))
		return
	}
	id := int64(binary.LittleEndian.Uint32(body))
	fort, err := rt.store.Get(ctx, id)
	if err != nil {
		reply(siege.EncodeRefusal(cmd, siege.ErrNotFound))
		return
	}
	g := guildOfCharacter(ctx, e.CharacterID)
	if g == nil || fort.Holder() != g.ID {
		reply(siege.EncodeRefusal(cmd, siege.ErrNotOwner))
		return
	}
	// OURS: the asker gets the list at once, beside its usual times (tellMap).
	list := func() { sendStall(sess, siege.OpInfo, siege.EncodeStructs(id, f.rows(id))) }
	if cmd == siege.CmdUpgrades {
		list()
		reply(siege.EncodeUpgrades(id, f.waits(id)))
		return
	}
	if len(body) < 8 {
		reply(siege.EncodeRefusal(cmd, siege.ErrFailed))
		return
	}
	structure := int(binary.LittleEndian.Uint32(body[4:]))
	var code uint16
	var done []byte
	if cmd == siege.CmdRepair {
		var hp int
		if hp, code = rt.repair(ctx, f, e.CharacterID, id, structure); code == 0 {
			done = siege.EncodeRepaired(id, structure, hp)
		}
	} else {
		class := uint8(0xff)
		if len(body) > 8 {
			class = body[8]
		}
		if code = rt.upgrade(ctx, f, g, e.CharacterID, id, structure, class); code == 0 {
			done = siege.EncodeUpgraded(id, structure, class)
		}
	}
	if code != 0 {
		reply(siege.EncodeRefusal(cmd, code))
		return
	}
	list()
	reply(done)
	// Without f.mu: the doors' window takes it under its own lock.
	f.resend(id, fortressUIDBase+uint32(structure))
	tellGold(ctx, rt.chars, rt.hub, e.CharacterID, false)
}

// rows are a fortress's structures for the battle aide's map.
func (f *fortressField) rows(fortress int64) []siege.StructRow {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []siege.StructRow
	for _, s := range f.structs {
		if s.fortress == fortress {
			r := siege.StructRow{ID: s.ID, Object: s.refID, HP: s.HP, State: uint16(s.State)}
			if s.gone {
				r.HP = 0
			}
			if s.Kind == siege.Headquarters && !s.gone {
				r.Guild = s.guildName
			}
			out = append(out, r)
		}
	}
	return out
}

func (f *fortressField) waits(fortress int64) []siege.Wait {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []siege.Wait
	for _, s := range f.structs {
		if s.fortress == fortress && s.Kind <= siege.Position {
			out = append(out, siege.Wait{ID: s.ID, Left: siege.UpgradeWait(s.made, f.objects[s.codeName].Minutes, fortressNow())})
		}
	}
	return out
}

// repair makes a structure whole for the character's gold (READ s:0x634950).
// f.mu is held throughout, so that two payers cannot repair the same damage.
func (rt *fortressRuntime) repair(ctx context.Context, f *fortressField, characterID, fortress int64, id int) (int, uint16) {
	if fortressPeriods()&siege.PeriodWar != 0 {
		return 0, siege.ErrWarRunning
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.structOf(fortress, id)
	if s == nil || s.Kind > siege.Position {
		return 0, siege.ErrRepairUnknown
	}
	gold, ok := siege.RepairPrice(f.objects[s.codeName].RepairGold, s.HP, s.MaxHP)
	if !ok {
		return 0, siege.ErrRepairWhole
	}
	v := s.saved()
	v.HP, v.State = s.MaxHP, s.State&^siege.StateBroken
	err := txn.For(rt.store, rt.chars).Run(ctx, func(ctx context.Context) error {
		if err := rt.chars.DeductGold(ctx, characterID, gold); err != nil {
			return err
		}
		return rt.store.SaveStruct(ctx, v)
	})
	if errors.Is(err, character.ErrInsufficientGold) {
		return 0, siege.ErrRepairGold
	} else if err != nil {
		slog.Warn("fortress: repairing", "fortress", fortress, "structure", id, "err", err)
		return 0, siege.ErrFailed
	}
	s.HP, s.State = v.HP, v.State
	f.show(s)
	slog.Info("fortress: repaired", "fortress", fortress, "structure", id, "character_id", characterID, "gold", gold)
	return s.HP, 0
}

// upgrade raises a structure to one of its next objects, in the order of the
// original's tests (READ s:0x634350). f.mu is held as in repair.
func (rt *fortressRuntime) upgrade(ctx context.Context, f *fortressField, g *guild.Guild, characterID, fortress int64, id int, class uint8) uint16 {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.structOf(fortress, id)
	switch {
	case s == nil:
		return siege.ErrUpgradeUnknown
	case s.Kind > siege.Position:
		return siege.ErrUpgradeCannot
	case fortressPeriods()&siege.PeriodWar != 0:
		return siege.ErrWarRunning
	case class > 3 || f.objects[s.codeName].Up[class] == "":
		return siege.ErrUpgradeClass
	case s.HP != s.MaxHP || s.Broken():
		return siege.ErrUpgradeDamaged
	}
	now, next := f.objects[s.codeName], f.objects[f.objects[s.codeName].Up[class]]
	may := false
	for _, m := range g.Members {
		if m.CharacterID == characterID {
			may = characterID == g.LeaderID || m.SiegeAuthority == siege.SiegeCommander || m.SiegeAuthority == siege.SiegeBattleManager
		}
	}
	if !may {
		return siege.ErrUpgradeRank
	}
	c, err := rt.chars.GetByID(ctx, characterID)
	d := guildOps.Load()
	if err != nil || c == nil || d == nil {
		return siege.ErrFailed
	}
	spender, ok := d.guilds.(guild.GPSpendStore)
	switch {
	case !ok:
		return siege.ErrFailed
	case c.Level < next.ReqLevel:
		return siege.ErrUpgradeLevel
	case c.Gold < now.Gold:
		return siege.ErrUpgradeGold
	case int64(g.GatheredSP) < now.GP:
		return siege.ErrUpgradeGP
	case siege.UpgradeWait(s.made, now.Minutes, fortressNow()) > 0:
		return siege.ErrUpgradeEarly
	}
	v := siege.Saved{Fortress: fortress, ID: id, Code: next.Code, HP: next.MaxHP, Made: fortressNow().Truncate(time.Second)}
	after, err := spender.SpendPoints(ctx, g.LeaderID, now.GP, func() error {
		return txn.For(rt.store, rt.chars).Run(ctx, func(ctx context.Context) error {
			if err := rt.chars.DeductGold(ctx, characterID, now.Gold); err != nil {
				return err
			}
			return rt.store.SaveStruct(ctx, v)
		})
	})
	switch {
	case errors.Is(err, guild.ErrGuildStoreLackGP):
		return siege.ErrUpgradeGP
	case errors.Is(err, character.ErrInsufficientGold):
		return siege.ErrUpgradeGold
	case err != nil:
		slog.Warn("fortress: upgrading", "fortress", fortress, "structure", id, "err", err)
		return siege.ErrFailed
	}
	s.Level, s.made = structLevel(next.Code), v.Made
	f.become(s, next)
	s.HP = next.MaxHP
	f.show(s)
	d.toMembers(after, guild.OpUpdate, guild.EncodeGuildFields(guild.GuildFieldGP, after), 0)
	logGPUse(ctx, d.guilds, g.ID, c.Name, now.GP, guild.GPUseFortressStructure)
	slog.Info("fortress: upgraded", "fortress", fortress, "structure", id, "code", next.Code, "character_id", characterID, "gold", now.Gold, "gp", now.GP)
	return 0
}
