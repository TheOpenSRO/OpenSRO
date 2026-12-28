package session

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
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
// may (READ s:0x52bf90).
func fortressStrikeCode(characterID int64, m combat.Monster) int {
	f := fortressStanding.Load()
	if f == nil {
		return siege.ErrOnlyDuringWar
	}
	s := f.byUID(m.ID)
	if s == nil {
		return siege.ErrOnlyDuringWar
	}
	mine := guildIDOfCharacter(context.Background(), characterID)
	if s.Kind == siege.Flag && mine == 0 {
		return siege.ErrCannotAttackFort
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	b := f.battles[s.fortress]
	if b == nil {
		return siege.ErrOnlyDuringWar
	}
	if code := b.MayHit(&s.Struct, mine); code != 0 {
		return code
	}
	if s.Kind == siege.Heart {
		if code := b.HeartSealed(time.Now()); code != 0 {
			return code
		}
	}
	// OURS: who has no part in this war cannot hit either. The original
	// sends them out of the fortress's world as the war begins.
	if mine == 0 || b.SideOf(mine) == siege.Outsider {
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
	case siege.ErrOnlyDefenders:
		return "UIIT_MSG_FORT_BATTLE_ERR_CAN_ATTACK_DEFGUILD"
	case siege.ErrOnlyAttackers:
		return "UIIT_MSG_FORT_BATTLE_ERR_CAN_ATTACK_ATTGUILD"
	case siege.ErrWrongTarget:
		return invalidTargetRefusal
	case siege.ErrCampEmpty:
		return siege.TextNotAllowed
	case siege.ErrTowersStand:
		return "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_NOTDESTROYGUARD"
	case siege.ErrSealOpening:
		return "UIIT_MSG_FORT_STRUCTURE_ACTION_ERROR_DELAYTIME"
	case siege.ErrOnlyDuringWar:
		return "UIIT_MSG_FORT_BATTLE_ERR_CAN_ONLYPERIODFORT"
	}
	return "UIIT_MSG_SKILL_USE_FAIL_CANT_ATTACK_FORTRESS"
}

// structureUID reports a fortress's structure with that id, which no pet may be
// sent at (READ s:0x52bdc0).
func structureUID(uid int64) bool {
	f := fortressStanding.Load()
	return f != nil && f.byUID(uid) != nil
}

func (f *fortressField) byUID(uid int64) *fortressStruct {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.standing() {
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
	camp := s.guildName
	unsealed := blow.Broke && b.Unseal(&s.Struct, time.Now())
	if blow.Broke {
		f.fall(s)
	}
	broken := s.saved()
	f.mu.Unlock()
	questBlow(questVictim(int64(s.uid)), c.casterID, blow.Damage)
	if !blow.Broke {
		return
	}
	defer questKill(c.ctx, c.d, c.casterID, questVictim(int64(s.uid)), siege.QuestOf(s.Kind))
	slog.Info("fortress: structure broken", "fortress", s.fortress, "structure", s.ID, "kind", s.Kind, "guild_id", g.ID, "character_id", c.casterID)
	if s.Kind >= siege.Headquarters {
		// Told before the thing goes, which has its name (a flag has no news).
		switch s.Kind {
		case siege.Headquarters:
			toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeCampFallen(s.fortress, s.uid, s.ID, camp)})
		case siege.Barricade:
			toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeStructState(s.fortress, s.uid, s.ID, siege.StateBroken)})
		}
		f.resend(s.fortress, s.uid)
		return
	}
	if blow.Taken == 0 {
		f.saveOne(c.ctx, broken)
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeStructState(s.fortress, s.uid, s.ID, siege.StateBroken)})
		if unsealed {
			slog.Info("fortress: the heart's seal comes off", "fortress", s.fortress)
			f.toGround(s.fortress, siege.EncodeUnsealed(s.fortress))
		}
		return
	}
	// Before the ground is cleared: those sent out come back and see the marks.
	f.toGround(s.fortress, siege.EncodeDefenders(s.fortress, defendersOf(c.ctx, blow.Taken)))
	f.clearAfterCapture(s.fortress)
	fortressTaken(c.ctx, s.fortress, blow.Taken)
	keepHeart(c.ctx, s.fortress, nil)
	f.clearItems(s.fortress)
	f.save(c.ctx, s.fortress)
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
		if s.fortress == fortress {
			f.show(s)
		}
	}
}

// show brings one structure's object and its place in the hub to its state.
// f.mu is held.
func (f *fortressField) show(s *fortressStruct) {
	if o, ok := f.objects[f.atLevel(s.codeName, s.Level)]; ok && o.Code != s.codeName {
		whole := s.HP == s.MaxHP
		f.become(s, o)
		if whole || s.HP > s.MaxHP {
			s.HP = s.MaxHP
		}
	}
	f.monsters.SetStructureHP(int64(s.uid), s.HP, s.MaxHP)
}

// structLevel is the upgrade level a structure's code ends in.
func structLevel(code string) int {
	n, _ := strconv.Atoi(code[max(0, len(code)-2):])
	return n
}

// atLevel is the object of code's line at an upgrade level: down the way it
// came, up by the first class.
func (f *fortressField) atLevel(code string, level int) string {
	for structLevel(code) != level {
		next := f.objects[code].Down
		if structLevel(code) < level {
			next = f.objects[code].Up[0]
		}
		if next == "" {
			return fmt.Sprintf("%s%02d", code[:max(0, len(code)-2)], level)
		}
		code = next
	}
	return code
}

// resend takes a fortress's structures from everybody's view; the window's
// next pass sends them as they are now. only names some, none for all.
func (f *fortressField) resend(fortress int64, only ...uint32) {
	var all []uint32
	for _, s := range f.structs {
		if s.fortress == fortress {
			all = append(all, s.uid)
		}
	}
	for _, e := range f.hub.AllEntities() {
		if e.Session == nil {
			continue
		}
		var pkts []*proto.Packet
		gates.mu.Lock()
		have := gates.sent[e.Session.ID()]
		for uid := range have {
			if named := slices.Contains(only, uid); named || len(only) == 0 && slices.Contains(all, uid) {
				delete(have, uid)
				pkts = append(pkts, &proto.Packet{Opcode: npcspawn.OpSingleDespawn, Data: npcspawn.SingleDespawn(uid)})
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

// defendersOf is a holder's guild with its union's (INFERRED: who defends).
func defendersOf(ctx context.Context, guildID int64) []int64 {
	out := []int64{guildID}
	if u := unionOfGuild(ctx, guildID); u != nil {
		for _, id := range u.Slots {
			if id != 0 && id != guildID {
				out = append(out, id)
			}
		}
	}
	return out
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
	records, heart, err := rt.store.Battles(ctx)
	if err != nil {
		slog.Error("fortress: reading what the war was at", "err", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, fort := range all {
		var structs []*siege.Struct
		for _, s := range f.structs {
			if s.fortress != fort.ID || s.gone {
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
		f.battles[fort.ID].Resume(records, heart)
		slog.Info("fortress: battle begins", "fortress", fort.ID, "holder", fort.Holder(), "structures", len(structs))
	}
}

// maxHP is a kind's health at a level in one fortress, from its objects.
func (f *fortressField) maxHP(fortress int64) func(siege.StructKind, int) int {
	base := map[siege.StructKind]string{}
	for _, s := range f.structs {
		if s.fortress == fortress && len(s.codeName) > 2 {
			base[s.Kind] = s.codeName
		}
	}
	return func(k siege.StructKind, level int) int {
		return f.objects[f.atLevel(base[k], level)].MaxHP
	}
}

// endFortressBattles closes the battles: who holds a fortress now owns it, and
// repairs what the war broke. OURS: a fortress without an owner is whole again.
// It answers each fortress's owner, 0 for none.
func endFortressBattles(ctx context.Context) (owners map[int64]int64) {
	f, rt := fortressStanding.Load(), fortressRT.Load()
	if f == nil || rt == nil {
		return nil
	}
	owners = map[int64]int64{}
	f.mu.Lock()
	for id, b := range f.battles {
		owner, changed := b.Finish()
		if owner == 0 {
			for _, s := range b.Structs {
				s.HP, s.State = s.MaxHP, 0
			}
		}
		if changed {
			// READ in a copy of the shard DB (_SiegeFortressFinished ->
			// _SiegeFortressResetStructUpgradeLevel_NoTx): the reset
			// structures get MakeDate = now, so the upgrade time starts over.
			now := fortressNow().Truncate(time.Second)
			for _, s := range f.structs {
				if s.fortress == id {
					s.made = now
				}
			}
		}
		f.mirror(id)
		delete(f.battles, id)
		owners[id] = owner
		slog.Info("fortress: battle ends", "fortress", id, "owner", owner, "changed", changed)
	}
	f.mu.Unlock()
	for fortress, owner := range owners {
		f.clearItems(fortress)
		before, err := rt.store.Get(ctx, fortress)
		if err != nil {
			slog.Error("fortress: reading the owner", "fortress", fortress, "err", err)
		}
		if err := rt.store.SetOwner(ctx, fortress, owner); err != nil {
			slog.Error("fortress: storing the owner", "fortress", fortress, "owner", owner, "err", err)
		} else if before.GuildID != 0 && before.GuildID != owner {
			dropFortressPositions(ctx, before.GuildID)
		}
		f.save(ctx, fortress)
		f.resend(fortress)
	}
	forgetWar(ctx)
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
