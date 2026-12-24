package session

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Fortress War's battle in the world (round 1058): siege.Battle has the
// rules, this puts the players' blows to it.

// fortressStrikeCode is why characterID may not hit structure m, 0 when it
// may (READ s:0x52c500).
func fortressStrikeCode(characterID int64, m combat.Monster) int {
	f := fortressStanding.Load()
	if f == nil {
		return siege.ErrOnlyDuringWar
	}
	s := f.byUID(m.ID)
	if s == nil {
		return siege.ErrOnlyDuringWar
	}
	g := guildOfCharacter(context.Background(), characterID)
	f.mu.Lock()
	defer f.mu.Unlock()
	b, owner := f.battles[s.fortress], s.Guild
	t := siege.AttackTarget{WarPeriodActive: b != nil}
	if g != nil && owner != 0 {
		t.SameGuild = g.ID == owner
		t.AlliedGuild = guildsAllied(g.ID, owner)
	}
	if code := siege.CanAttack(t); code != 0 {
		return code
	}
	if s.Kind == siege.Heart {
		if code := b.HeartSealed(time.Now()); code != 0 {
			return code
		}
	}
	// OURS: who has no part in this war cannot hit either. The original
	// sends them out of the fortress's world as the war begins.
	if g == nil || b.SideOf(g.ID) == siege.Outsider {
		return siege.ErrCannotAttackFort
	}
	return 0
}

// guildsAllied reports two guilds of one union.
func guildsAllied(a, b int64) bool {
	u := unionOfGuild(context.Background(), a)
	return u != nil && u.Has(b)
}

// fortressRefusalText is the client's text key for a refused blow.
func fortressRefusalText(code int) string {
	switch code {
	case siege.ErrCannotAttackAlly:
		return "UIIT_MSG_FORT_BATTLE_ERR_CANT_ATTACK_ALLYGUILD"
	case siege.ErrTowersStand:
		return "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_NOTDESTROYGUARD"
	case siege.ErrSealOpening:
		return "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_DELAYTIME"
	case siege.ErrOnlyDuringWar:
		return "UIIT_MSG_FORT_BATTLE_ERR_CAN_ONLYPERIODFORT"
	}
	return "UIIT_MSG_SKILL_USE_FAIL_CANT_ATTACK_FORTRESS"
}

func (f *fortressField) byUID(uid int64) *fortressStruct {
	for _, s := range f.structs {
		if int64(s.uid) == uid {
			return s
		}
	}
	return nil
}

// strikeStructure rolls the hits on a structure (READ s:0x52d920, s:0x40f990):
// the weapon's own roll without skill, mastery or defence. Any other blow than
// the plain swing does nothing.
func (c *castContext) strikeStructure(out targetOutcome, m combat.Monster) (targetOutcome, error) {
	out.blocked = false
	atk := combat.AttackPhysical
	if combat.StructureRollIsMagical(c.kindIn.WeaponTypeID4) {
		atk = combat.AttackMagical
	}
	for range c.terms.hits {
		h := ActionHit{Kind: HitKindDamage, Flags: HitFlagNormal}
		if out.total >= m.HP {
			out.hits = append(out.hits, ActionHit{Kind: HitKindAbsorbed})
			continue
		}
		if c.plain && !out.imbueOnly {
			roll, err := attackerDamageOf(c.ctx, c.casterID, c.str, c.int, c.d.eq, c.d.items, atk, c.level, m.Level, 0)
			if err != nil {
				return targetOutcome{}, err
			}
			h.Damage = uint32(combat.StructureDamage(c.kindIn.WeaponTypeID4, roll))
		}
		out.total += int(h.Damage)
		out.hits = append(out.hits, h)
	}
	return out, nil
}

// landOnStructure puts a resolved blow to the battle and brings the hub's copy
// up to it. The watchers are told as of a monster's.
func (c *castContext) landOnStructure(o *targetOutcome) {
	o.ok = false
	f := fortressStanding.Load()
	if f == nil {
		return
	}
	s, g := f.byUID(o.before.ID), guildOfCharacter(c.ctx, c.casterID)
	if s == nil || g == nil {
		return
	}
	f.mu.Lock()
	b := f.battles[s.fortress]
	if b == nil {
		f.mu.Unlock()
		return
	}
	blow := b.Hit(&s.Struct, g.ID, o.total, c.plain)
	if blow.Refusal != 0 {
		f.mu.Unlock()
		return
	}
	o.total = blow.Damage
	o.updated, _, o.ok, o.watchers, o.killHits = damageMonsterWatched(f.hub, f.monsters, o.before.ID, c.casterID, blow.Damage)
	if blow.Taken != 0 {
		f.mirror(s.fortress)
	}
	unsealed := blow.Broke && b.Unseal(time.Now())
	f.mu.Unlock()
	if !blow.Broke {
		return
	}
	slog.Info("fortress: structure broken", "fortress", s.fortress, "structure", s.ID, "kind", s.Kind, "guild_id", g.ID, "character_id", c.casterID)
	if blow.Taken == 0 {
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeStructState(s.fortress, s.uid, s.ID, siege.StateBroken)})
		if unsealed {
			slog.Info("fortress: the heart's seal comes off", "fortress", s.fortress)
			f.toGround(s.fortress, siege.EncodeUnsealed(s.fortress))
		}
		return
	}
	fortressTaken(c.ctx, s.fortress, blow.Taken)
	f.resend(s.fortress)
}

// toGround sends news to everybody on a fortress's ground.
func (f *fortressField) toGround(fortress int64, data []byte) {
	for _, e := range f.hub.AllEntities() {
		if e.Session != nil && f.fortressAt(e.Zone, e.Pos) == fortress {
			sendStall(e.Session, siege.OpInfo, data)
		}
	}
}

// mirror brings the hub's structures of a fortress to the battle's state, and
// each its object at its level. f.mu is held.
func (f *fortressField) mirror(fortress int64) {
	for _, s := range f.structs {
		if s.fortress != fortress {
			continue
		}
		code := fmt.Sprintf("%s%02d", s.codeName[:max(0, len(s.codeName)-2)], s.Level)
		if o, ok := f.objects[code]; ok {
			s.refID, s.codeName = o.ID, code
		}
		f.monsters.SetStructureHP(int64(s.uid), s.HP, s.MaxHP)
	}
}

// resend takes a fortress's structures from everybody's view; the window's
// next pass sends them as they are now.
func (f *fortressField) resend(fortress int64) {
	for _, e := range f.hub.AllEntities() {
		if e.Session == nil {
			continue
		}
		var pkts []*proto.Packet
		gates.mu.Lock()
		have := gates.sent[e.Session.ID()]
		for _, s := range f.structs {
			if s.fortress == fortress && have[s.uid] {
				delete(have, s.uid)
				pkts = append(pkts, &proto.Packet{Opcode: npcspawn.OpSingleDespawn, Data: npcspawn.SingleDespawn(s.uid)})
			}
		}
		gates.mu.Unlock()
		if len(pkts) > 0 {
			_ = e.Session.SendBatch(pkts...)
		}
	}
}

// fortressTaken stores the war's new holder and sends everybody the list.
func fortressTaken(ctx context.Context, fortress, guildID int64) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	if err := rt.store.SetHolder(ctx, fortress, guildID); err != nil {
		slog.Error("fortress: storing the capture", "fortress", fortress, "guild_id", guildID, "err", err)
	}
	slog.Info("fortress: taken", "fortress", fortress, "guild_id", guildID)
	row := fortressRow(ctx, siege.Fortress{ID: fortress, TempGuildID: guildID})
	toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeTaken(row)})
	sendFortressListToAll(ctx)
}

func sendFortressListToAll(ctx context.Context) {
	for _, e := range localEveryone() {
		if e.Session != nil {
			sendFortressList(ctx, e.Session, e.CharacterID)
		}
	}
}

// startFortressBattles opens a battle over every fortress.
func startFortressBattles(ctx context.Context) {
	f, rt := fortressStanding.Load(), fortressRT.Load()
	if f == nil || rt == nil {
		return
	}
	all, err := rt.store.List(ctx)
	if err != nil {
		slog.Error("fortress: the war starts without its fortresses", "err", err)
		return
	}
	requests, err := rt.store.Requests(ctx)
	if err != nil {
		slog.Error("fortress: the war starts without its sign-ups", "err", err)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, fort := range all {
		var structs []*siege.Struct
		for _, s := range f.structs {
			if s.fortress != fort.ID {
				continue
			}
			if s.Kind <= siege.Position {
				s.Guild = fort.Holder()
			}
			structs = append(structs, &s.Struct)
		}
		if len(structs) == 0 {
			continue
		}
		f.battles[fort.ID] = siege.NewBattle(fort, structs, requests, f.maxHP(fort.ID), guildsAllied)
		slog.Info("fortress: battle begins", "fortress", fort.ID, "holder", fort.Holder(), "structures", len(structs))
	}
}

// maxHP is a kind's health at a level in one fortress, from its objects.
func (f *fortressField) maxHP(fortress int64) func(siege.StructKind, int) int {
	base := map[siege.StructKind]string{}
	for _, s := range f.structs {
		if s.fortress == fortress && len(s.codeName) > 2 {
			base[s.Kind] = s.codeName[:len(s.codeName)-2]
		}
	}
	return func(k siege.StructKind, level int) int {
		return f.objects[fmt.Sprintf("%s%02d", base[k], level)].MaxHP
	}
}

// endFortressBattles closes the battles: who holds a fortress now owns it. The
// structures are whole again (OURS: the original keeps an owner's damage until
// it is repaired, and there is no repair yet). It answers each fortress's
// owner, 0 for none.
func endFortressBattles(ctx context.Context) (owners map[int64]int64) {
	f, rt := fortressStanding.Load(), fortressRT.Load()
	if f == nil || rt == nil {
		return nil
	}
	owners = map[int64]int64{}
	f.mu.Lock()
	for id, b := range f.battles {
		owner, changed := b.Finish()
		for _, s := range b.Structs {
			s.HP, s.State = s.MaxHP, 0
		}
		f.mirror(id)
		delete(f.battles, id)
		owners[id] = owner
		slog.Info("fortress: battle ends", "fortress", id, "owner", owner, "changed", changed)
	}
	f.mu.Unlock()
	for fortress, owner := range owners {
		if err := rt.store.SetOwner(ctx, fortress, owner); err != nil {
			slog.Error("fortress: storing the owner", "fortress", fortress, "owner", owner, "err", err)
		}
		f.resend(fortress)
	}
	if len(owners) > 0 {
		sendFortressListToAll(ctx)
	}
	return owners
}

// structureWatchers is everybody a structure in cell is shown to (doorView's
// reach), so that who sees it from afar knows its health.
func structureWatchers(hub *world.Hub, zone string, cell combat.Cell) []world.Entity {
	var out []world.Entity
	for _, e := range hub.EntitiesInZone(zone) {
		if combat.CellOf(e.Zone, e.Pos.X, e.Pos.Z).Near(cell, structureReach) {
			out = append(out, e)
		}
	}
	return out
}
