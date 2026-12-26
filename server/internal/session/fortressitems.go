package session

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1064: what a guild uses in its war (docs/protocol/siege.md, "Using the
// made items"): flags, barricades, a headquarters, called guards, repair kits
// and the shock bomb. siege has the rules.

// The use request's options of those items (OURS; the bodies behind them are
// the original's, READ c:0x796660).
const (
	// UseOptionFortPoint carries siege.DecodePoint's place.
	UseOptionFortPoint byte = 0xC9
	// UseOptionFortSite carries siege.DecodeSite's.
	UseOptionFortSite byte = 0xCA
	// UseOptionFortTarget carries u32 a character or, with UseOptionFortThing,
	// a monster or a structure.
	UseOptionFortTarget byte = 0xCB
	UseOptionFortThing  byte = 0xCC
)

// fortressUse is one use of an item, looked up.
type fortressUse struct {
	f        *fortressField
	kind     siege.ItemKind
	it       *refdata.Item
	req      *UseItemRequest
	me       world.Entity
	guild    *guild.Guild
	fortress int64
}

func fortressItemKind(it *refdata.Item) siege.ItemKind {
	return siege.ItemKindOf(it.TypeID1, it.TypeID2, it.TypeID3, it.TypeID4)
}

// useFortressItem uses a fortress's item: every test first, then the item goes,
// then it does what it does.
func useFortressItem(ctx context.Context, sess *gateway.Session, fail func(string) error, inv inventory.Store, hub *world.Hub,
	characterID int64, it *refdata.Item, held inventory.Slot, have int, req *UseItemRequest) error {
	now := useItemClock()
	if it.CooltimeMs > 0 && !itemCooldowns.ReadyItem(characterID, it.ID, it.CooltimeGroup, now) {
		return fail(reuseDelayRefusal)
	}
	f := fortressStanding.Load()
	if f == nil || hub == nil {
		return fail(siege.UseText(siege.ErrUseOutside))
	}
	me, ok := hub.For(sess).EntityBySession(sess.ID())
	if !ok || me.CharacterID != characterID {
		return fail("lookup failed")
	}
	u := &fortressUse{f: f, kind: fortressItemKind(it), it: it, req: req, me: me, guild: guildOfCharacter(ctx, characterID)}
	act, code := u.check(ctx)
	if code != 0 {
		return fail(siege.UseText(code))
	}
	if err := inv.RemoveItem(ctx, characterID, held.Index, 1); err != nil {
		return fail("using failed")
	}
	if code := act(ctx); code != 0 {
		// Somebody was faster: the item comes back.
		if err := inv.AddItem(ctx, characterID, it.ID, 1); err != nil {
			slog.Error("fortress: giving an unused item back", "character_id", characterID, "item", it.ID, "err", err)
		}
		return fail(siege.UseText(code))
	}
	if it.CooltimeMs > 0 {
		armItemCoolTime(ctx, characterID, it, now)
	}
	slog.Info("fortress: item used", "fortress", u.fortress, "item", it.CodeName, "character_id", characterID, "guild_id", u.guild.ID)
	return sess.Send(&proto.Packet{Opcode: OpUseItemResult, Data: (&UseItemResult{Remaining: int32(have - 1)}).Encode()})
}

// check makes the tests of the item's kind, in the original's order, and
// answers what the use then does.
func (u *fortressUse) check(ctx context.Context) (func(context.Context) uint16, uint16) {
	war := fortressPeriods()&siege.PeriodWar != 0
	if u.kind == siege.ItemSentinel {
		if war {
			return nil, siege.ErrUseOnlyPeace
		}
		u.fortress = u.f.fortressAt(u.me.Zone, u.me.Pos)
		if u.fortress == 0 {
			return nil, siege.ErrUseOutside
		}
		if u.guild == nil || !holdsFortress(u.fortress, u.guild.ID) {
			return nil, siege.ErrUseNotHolder
		}
		if !u.positioned() {
			return nil, siege.ErrUsePosition
		}
		return u.putDown()
	}
	if u.kind == siege.ItemScroll {
		return u.scroll(war)
	}
	if !war {
		return nil, siege.ErrUseOnlyWar
	}
	u.fortress = u.f.fightingAt(u.me)
	if u.fortress == 0 {
		return nil, siege.ErrUseOutside
	}
	if u.guild == nil {
		return nil, siege.ErrUseUnknown
	}
	side, _ := u.f.sideIn(ctx, u.fortress, u.me.CharacterID)
	if side == siege.Outsider {
		return nil, siege.ErrUseOutside
	}
	switch u.kind {
	case siege.ItemRepair:
		return u.repairKit()
	case siege.ItemBomb:
		return u.bomb(ctx)
	}
	if !u.positioned() {
		return nil, siege.ErrUsePosition
	}
	if u.kind == siege.ItemManual {
		return u.manual()
	}
	return u.putDown()
}

// positioned reports a guild position the item allows (READ, its Param5).
func (u *fortressUse) positioned() bool {
	for _, m := range u.guild.Members {
		if m.CharacterID == u.me.CharacterID {
			return siege.MayUse(u.it.Param5, m.SiegeAuthority, u.me.CharacterID == u.guild.LeaderID)
		}
	}
	return false
}

// holder reports the guild that holds the fortress now.
func (u *fortressUse) holder() bool {
	u.f.mu.Lock()
	defer u.f.mu.Unlock()
	b := u.f.battles[u.fortress]
	return b != nil && b.Holder == u.guild.ID
}

// holdsFortress reports a fortress's guild outside its war.
func holdsFortress(fortress, guildID int64) bool {
	rt := fortressRT.Load()
	if rt == nil {
		return false
	}
	fs, err := rt.store.List(context.Background())
	return err == nil && slices.ContainsFunc(fs, func(f siege.Fortress) bool { return f.ID == fortress && f.Holder() == guildID })
}

func (u *fortressUse) object() (gameworld.FortressObject, bool) {
	o, ok := u.f.objects[strings.TrimSpace(u.it.Desc1)]
	return o, ok
}

// putDown is a flag's or a tablet's use: a point near the user that can be
// walked to (READ s:0x49dc80, s:0x49e0b0).
func (u *fortressUse) putDown() (func(context.Context) uint16, uint16) {
	if u.kind == siege.ItemTablet && !u.holder() {
		return nil, siege.ErrUseNotHolder
	}
	at := u.req.Place
	if u.req.Option != UseOptionFortPoint || at.Fortress != u.fortress {
		return nil, siege.ErrUseWrongFort
	}
	_, bucket, pos, _, ok := placeRegion(int(at.Region), float64(at.X), float64(at.Y), float64(at.Z), false)
	if !ok || bucket != u.me.Zone || u.f.fortressAt(bucket, pos) != u.fortress {
		return nil, siege.ErrUseWrongFort
	}
	if groundDistance(u.me.Pos, pos) > float64(u.it.Range) {
		return nil, siege.ErrUseTooFar
	}
	if w, ok := navWalk(bucket, u.me.Pos.X, u.me.Pos.Y, u.me.Pos.Z, pos.X, pos.Z); ok {
		if w.Blocked {
			return nil, siege.ErrUseBlocked
		}
		pos.Y = w.Y
	}
	if _, _, blocked := doorStop(u.f.hub, u.me, u.me.Pos.X, u.me.Pos.Z, pos.X, pos.Z); blocked {
		return nil, siege.ErrUseBlocked
	}
	if u.kind == siege.ItemTablet || u.kind == siege.ItemSentinel {
		code := siege.CalledCode(strings.TrimSpace(u.it.Desc1), u.level())
		spec := calledSpec(&fortressGuardSpecs, code)
		if spec == nil && u.kind == siege.ItemTablet {
			// Four of the nine tablets' lines are ordinary monsters' rows, the
			// scrolls' too.
			spec = calledSpec(&fortressScrollSpecs, code)
		}
		if spec == nil {
			return nil, siege.ErrUseUnknown
		}
		if u.kind == siege.ItemSentinel {
			return func(ctx context.Context) uint16 { return u.f.postGuard(ctx, u.fortress, u.guild, spec, bucket, pos) }, 0
		}
		return func(context.Context) uint16 { return u.f.callGuard(u.fortress, u.guild, spec, bucket, pos) }, 0
	}
	o, ok := u.object()
	if !ok || siege.StructKind(o.Kind) != siege.Flag {
		return nil, siege.ErrUseUnknown
	}
	place := gameworld.ZonePlace{Region: at.Region, X: float64(at.X), Y: pos.Y, Z: float64(at.Z)}
	return func(ctx context.Context) uint16 {
		return u.f.plantFlag(ctx, u.fortress, u.guild, o, bucket, pos, place)
	}, 0
}

func (u *fortressUse) level() int {
	if rt := fortressRT.Load(); rt != nil && rt.chars != nil {
		if c, err := rt.chars.GetByID(context.Background(), u.me.CharacterID); err == nil && c != nil {
			return c.Level
		}
	}
	return 1
}

// scroll is a monster scroll's use: the holder's guild calls a monster to fight
// it, on its own ground and in peace only (READ s:0x49e620; the item's Param2
// and Param3).
func (u *fortressUse) scroll(war bool) (func(context.Context) uint16, uint16) {
	u.fortress = u.f.fortressAt(u.me.Zone, u.me.Pos)
	if u.fortress == 0 {
		return nil, siege.ErrUseOutside
	}
	if u.guild == nil || !holdsFortress(u.fortress, u.guild.ID) {
		return nil, siege.ErrUseNotHolder
	}
	if !u.positioned() {
		return nil, siege.ErrUsePosition
	}
	if war {
		return nil, siege.ErrUseOnlyPeace
	}
	spec := calledSpec(&fortressScrollSpecs, siege.CalledCode(strings.TrimSpace(u.it.Desc1), u.level()))
	if spec == nil {
		return nil, siege.ErrUseUnknown
	}
	return func(context.Context) uint16 {
		p := u.me.Pos
		m := u.f.monsters.SpawnHatched(u.me.Zone, spec.Species, p.X, p.Y, p.Z, spec.MaxHP, spec.Defense, spec.Attack, spec.Gold,
			combat.Hatch{HomeX: p.X, HomeZ: p.Z, Tactics: spec.Tactics, HasHeight: true})
		BroadcastMonsterSpawned(u.f.hub, u.f.monsters, m.ID)
		return 0
	}, 0
}

// manual is a manual's use: a barricade at one of the fortress's places for
// one, or a headquarters (READ s:0x49e3f0, s:0x49ea20, s:0x49eb10).
func (u *fortressUse) manual() (func(context.Context) uint16, uint16) {
	o, ok := u.object()
	if !ok {
		return nil, siege.ErrUseUnknown
	}
	kind := siege.StructKind(o.Kind)
	if holder := u.holder(); kind == siege.Barricade && !holder {
		return nil, siege.ErrUseNotHolder
	} else if kind == siege.Headquarters && holder {
		return nil, siege.ErrUseOnlyAttack
	}
	if u.req.Option != UseOptionFortSite || u.req.Place.Fortress != u.fortress {
		return nil, siege.ErrUseWrongFort
	}
	s := u.f.structOf(u.fortress, u.req.Place.Zone)
	if s == nil || s.Kind != kind || s.zone != u.me.Zone {
		return nil, siege.ErrUseWrongFort
	}
	if groundDistance(u.me.Pos, s.pos) > float64(u.it.Range) {
		return nil, siege.ErrUseTooFar
	}
	build := func(context.Context) uint16 { return u.f.build(u.fortress, u.guild, s) }
	u.f.mu.Lock()
	defer u.f.mu.Unlock()
	return build, u.f.mayBuild(u.fortress, u.guild.ID, s)
}

// mayBuild is why a guild cannot build at s, 0 when it can. f.mu is held.
func (f *fortressField) mayBuild(fortress, guildID int64, s *fortressStruct) uint16 {
	if f.battles[fortress] == nil {
		return siege.ErrUseOnlyWar
	}
	if s.Kind == siege.Headquarters {
		switch {
		case f.campOf(fortress, guildID) != nil:
			return siege.ErrUseHasCamp
		case s.Level > 0:
			return siege.ErrUseBuilt
		}
		return 0
	}
	if !s.gone {
		return siege.ErrUseOccupied
	}
	n := 0
	for _, o := range f.structs {
		if o.fortress == fortress && o.Kind == siege.Barricade && !o.gone {
			n++
		}
	}
	if _, most := siege.Limits(fortress); n >= most {
		return siege.ErrUseTooMany
	}
	return 0
}

// campOf is a guild's headquarters, nil for none. f.mu is held.
func (f *fortressField) campOf(fortress, guildID int64) *fortressStruct {
	for _, s := range f.structs {
		if s.fortress == fortress && s.Kind == siege.Headquarters && s.Level > 0 && s.Guild == guildID {
			return s
		}
	}
	return nil
}

func (f *fortressField) build(fortress int64, g *guild.Guild, s *fortressStruct) uint16 {
	f.mu.Lock()
	if code := f.mayBuild(fortress, g.ID, s); code != 0 {
		f.mu.Unlock()
		return code
	}
	f.raise(f.battles[fortress], g, s)
	f.mu.Unlock()
	f.resend(fortress, s.uid)
	slog.Info("fortress: built", "fortress", fortress, "structure", s.ID, "code", s.codeName, "guild_id", g.ID)
	return 0
}

// raise stands a barricade or a headquarters of g's at s. f.mu is held.
func (f *fortressField) raise(b *siege.Battle, g *guild.Guild, s *fortressStruct) {
	s.Guild, s.guildName, s.State = g.ID, g.Name, 0
	if s.Kind == siege.Headquarters {
		s.Level = 1
		f.show(s)
		s.HP = s.MaxHP
		s.aura = f.auraOf(s)
	} else {
		s.gone, s.HP = false, s.MaxHP
		b.Structs = append(b.Structs, &s.Struct)
	}
	f.monsters.SpawnStructure(s.monster())
}

// monster is the structure as the hub keeps it.
func (s *fortressStruct) monster() combat.Monster {
	return combat.Monster{ID: int64(s.uid), Name: s.codeName, CodeName: s.codeName, RefObjID: int64(s.refID),
		Zone: s.zone, X: s.pos.X, Y: s.pos.Y, Z: s.pos.Z, HasHeight: true, HP: s.HP, MaxHP: s.MaxHP, Footprint: s.foot}
}

// standFlag stands a flag. f.mu is held.
func (f *fortressField) standFlag(fortress int64, g *guild.Guild, o gameworld.FortressObject, zone string, pos world.Position, place gameworld.ZonePlace, until time.Time) *fortressStruct {
	f.nextFlag = (f.nextFlag + 1) % 0x10000
	s := &fortressStruct{fortress: fortress, uid: flagUIDBase + f.nextFlag, refID: o.ID, codeName: o.Code, zone: zone, pos: pos, place: place,
		until: until, guildName: g.Name,
		Struct: siege.Struct{Kind: siege.Flag, Guild: g.ID, HP: o.MaxHP, MaxHP: o.MaxHP}}
	s.aura = f.auraOf(s)
	f.flags = append(f.flags, s)
	f.monsters.SpawnStructure(s.monster())
	return s
}

func (f *fortressField) plantFlag(_ context.Context, fortress int64, g *guild.Guild, o gameworld.FortressObject, zone string, pos world.Position, place gameworld.ZonePlace) uint16 {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.battles[fortress] == nil {
		return siege.ErrUseOnlyWar
	}
	f.standFlag(fortress, g, o, zone, pos, place, time.Now().Add(siege.FlagTime))
	return 0
}

// fall is what else happens to a structure whose health ran out: a barricade
// and a flag are no more, a headquarters is a bare place again. f.mu is held.
func (f *fortressField) fall(s *fortressStruct) {
	switch s.Kind {
	case siege.Barricade:
		s.gone = true
		if b := f.battles[s.fortress]; b != nil {
			for i, o := range b.Structs {
				if o == &s.Struct {
					b.Structs = append(b.Structs[:i:i], b.Structs[i+1:]...)
					break
				}
			}
		}
		f.monsters.RemoveStructure(int64(s.uid))
	case siege.Flag:
		f.takeFlag(s)
	case siege.Headquarters:
		s.Unbuild()
		s.aura.stop(f)
		s.aura, s.guildName = nil, ""
		f.show(s)
	}
}

// takeFlag takes a flag away. f.mu is held.
func (f *fortressField) takeFlag(s *fortressStruct) {
	s.aura.stop(f)
	for i, o := range f.flags {
		if o == s {
			f.flags = append(f.flags[:i:i], f.flags[i+1:]...)
			break
		}
	}
	f.monsters.RemoveStructure(int64(s.uid))
}

// clearItems takes away what the guilds put on a fortress's ground, as its
// capture and its war's end do (READ, the original's procedures for them).
func (f *fortressField) clearItems(fortress int64) {
	f.mu.Lock()
	var gone []uint32
	for _, s := range append([]*fortressStruct(nil), f.standing()...) {
		if s.fortress == fortress && s.Kind >= siege.Headquarters && (s.Kind != siege.Headquarters || s.guildName != "") {
			f.fall(s)
			gone = append(gone, s.uid)
		}
	}
	var guards []int64
	for id, g := range f.guards {
		if g.fortress == fortress {
			guards = append(guards, id)
		}
	}
	f.mu.Unlock()
	if len(gone) > 0 {
		f.resend(fortress, gone...)
	}
	f.dismiss(guards)
}

// repairKit is a kit's use on a damaged structure the user's guild holds (READ
// s:0x49cc80).
func (u *fortressUse) repairKit() (func(context.Context) uint16, uint16) {
	if u.req.Option != UseOptionFortThing {
		return nil, siege.ErrUseTarget
	}
	s := u.f.byUID(int64(u.req.Target))
	if s == nil || s.Kind == siege.Flag {
		return nil, siege.ErrUseWrongThing
	}
	if !u.holder() || s.fortress != u.fortress {
		return nil, siege.ErrUseNotHolder
	}
	if !u.positioned() {
		return nil, siege.ErrUsePosition
	}
	u.f.mu.Lock()
	whole := s.HP >= s.MaxHP || s.Broken()
	u.f.mu.Unlock()
	if whole {
		return nil, siege.ErrUseWrongThing
	}
	if s.zone != u.me.Zone || groundDistance(u.me.Pos, s.pos) > float64(u.it.Range) {
		return nil, siege.ErrUseKitTooFar
	}
	row := fortressSkillByCode(u.it.Desc1)
	if row == nil || !row.HasParams() {
		return nil, siege.ErrUseUnknown
	}
	return func(context.Context) uint16 { u.f.mend(s, u.me.CharacterID, row); return 0 }, 0
}

// mend heals a structure by the row's 'heal' every 'puls' while its 'dura' runs.
func (f *fortressField) mend(s *fortressStruct, characterID int64, row *refdata.Skill) {
	r := row.Runs()
	every, left := time.Duration(r.Value("puls", 0))*time.Millisecond, 0
	if every > 0 {
		left = int(time.Duration(row.DuraMs) * time.Millisecond / every)
	}
	flat, percent := int(r.Value("heal", 0)), int(r.Value("heal", 1))
	d := f.combatDeps()
	if m, ok := f.monsters.Get(int64(s.uid)); ok {
		startMonsterDebuff(d, row, characterID, m, time.Now())
	}
	work := &mending{uid: int64(s.uid), skill: row.ID}
	f.mu.Lock()
	b, owner := f.battles[s.fortress], s.Guild
	if f.mends == nil {
		f.mends = map[int64]*mending{}
	}
	f.mends[characterID] = work
	f.mu.Unlock()
	var tick func()
	tick = func() {
		// INFERRED: it ends with the player who does it.
		if e, in := f.hub.EntityByCharacterID(characterID); !in || e.Life != world.LifeAlive {
			f.stopMending(characterID, work)
		}
		f.mu.Lock()
		if left == 1 && f.mends[characterID] == work {
			delete(f.mends, characterID)
		}
		if work.stopped || f.battles[s.fortress] != b || b == nil || s.gone || s.Broken() || s.Guild != owner || s.HP <= 0 {
			f.mu.Unlock()
			return
		}
		s.HP = min(s.MaxHP, s.HP+flat+s.MaxHP*percent/100)
		f.monsters.SetStructureHP(int64(s.uid), s.HP, s.MaxHP)
		hp := s.HP
		f.mu.Unlock()
		f.tellHealth(s, hp)
		if left--; left > 0 {
			time.AfterFunc(every, tick)
		}
	}
	if left > 0 {
		time.AfterFunc(every, tick)
	}
}

// mending is a repair kit at work.
type mending struct {
	uid, skill int64
	stopped    bool // under the field's mu
}

// stopMending calls a character's repair off; only is the one meant, nil for
// whichever runs. It reports whether there was one.
func (f *fortressField) stopMending(characterID int64, only *mending) bool {
	f.mu.Lock()
	work := f.mends[characterID]
	if work == nil || only != nil && work != only {
		f.mu.Unlock()
		return false
	}
	work.stopped = true
	delete(f.mends, characterID)
	f.mu.Unlock()
	for _, r := range monsterBooks.Active(work.uid) {
		if r.SkillID != work.skill || r.CasterID != characterID {
			continue
		}
		ended, _ := monsterBooks.EndToken(work.uid, r.Token)
		if m, ok := f.monsters.Get(work.uid); ok && len(ended) > 0 {
			pushMonsterBuffEnd(f.combatDeps(), m, ended)
		}
	}
	return true
}

// cancelMending is the casting bar's cancel (READ c:0x81efea: the same
// message as a buff's, with the skill). It reports whether skillID was a
// repair of the character's.
func cancelMending(characterID, skillID int64) bool {
	f := fortressStanding.Load()
	if f == nil {
		return false
	}
	f.mu.Lock()
	work := f.mends[characterID]
	f.mu.Unlock()
	return work != nil && work.skill == skillID && f.stopMending(characterID, work)
}

// tellHealth gives a structure's watchers its health.
func (f *fortressField) tellHealth(s *fortressStruct, hp int) {
	p := &proto.Packet{Opcode: OpMonsterDamaged, Data: (&MonsterDamaged{MonsterID: int64(s.uid), RemainingHP: int32(hp)}).Encode()}
	for _, e := range structureWatchers(f.hub, s.zone, combat.CellOf(s.zone, s.pos.X, s.pos.Z)) {
		if e.Session != nil {
			sendMonsterPush(e.Session, p)
		}
	}
}

// bomb is the shock bomb's use on an enemy (READ s:0x49cf90): it stuns and
// throws back who stands near.
func (u *fortressUse) bomb(ctx context.Context) (func(context.Context) uint16, uint16) {
	var zone string
	var pos world.Position
	switch u.req.Option {
	case UseOptionFortTarget:
		t, ok := u.f.hub.EntityByCharacterID(int64(u.req.Target))
		if !ok || t.Life != world.LifeAlive || !buffBooks.CanSee(u.me.CharacterID, t.CharacterID) {
			return nil, siege.ErrUseTarget
		}
		if foes, in := fortressFoes(ctx, u.me, t); !in || !foes {
			return nil, siege.ErrUseFriend
		}
		zone, pos = t.Zone, t.Pos
	case UseOptionFortThing:
		m, ok := u.f.monsters.Get(int64(u.req.Target))
		if !ok || m.HP <= 0 {
			return nil, siege.ErrUseTarget
		}
		if m.Structure {
			return nil, siege.ErrUseWrongThing
		}
		if guardStrikeCode(u.me.CharacterID, m.ID) != 0 {
			return nil, siege.ErrUseFriend
		}
		zone, pos = m.Zone, world.Position{X: m.X, Y: m.Y, Z: m.Z}
	default:
		return nil, siege.ErrUseTarget
	}
	if zone != u.me.Zone || groundDistance(u.me.Pos, pos) > float64(u.it.Range) {
		return nil, siege.ErrUseTooFar
	}
	if w, ok := navWalk(zone, u.me.Pos.X, u.me.Pos.Y, u.me.Pos.Z, pos.X, pos.Z); ok && w.Blocked {
		return nil, siege.ErrUseWrongThing
	}
	row := fortressSkillByCode(u.it.Desc1)
	v, ok := efrRun(row)
	if !ok {
		return nil, siege.ErrUseUnknown
	}
	return func(ctx context.Context) uint16 {
		at := u.me
		at.Pos = pos
		u.f.explode(ctx, at, row, v)
		return 0
	}, 0
}

// explode lands the bomb's states and its push on everybody hostile near at,
// whose character is the thrower.
func (f *fortressField) explode(ctx context.Context, at world.Entity, row *refdata.Skill, v []int32) {
	d := f.combatDeps()
	caster, ok := f.hub.EntityByCharacterID(at.CharacterID)
	if !ok {
		return
	}
	victims := hostileCircle(d, at, caster, v, float64(v[2]), v[5])
	detonate(d, at, row, victims)
	kb, ok := row.Runs().Values("kb")
	if !ok || len(kb) < 2 {
		return
	}
	now := time.Now()
	for _, t := range victims {
		if !t.player || !playerKnockable(t.ID, now) || !rollKnock(int(kb[0]), at.CharacterID, chanceKnockback) {
			continue
		}
		if e, ok := f.hub.EntityByCharacterID(t.ID); ok && e.Session != nil && e.Life == world.LifeAlive {
			landPlayerKnock(f.hub, e, at.Pos, HitKindKnockback, float64(kb[1]), knockbackHold, now)
		}
	}
	slog.Info("fortress: shock bomb", "character_id", at.CharacterID, "victims", len(victims))
}

// fortressStores are the wars' own, for effects before anybody's first cast.
var fortressStores atomic.Pointer[RegenDeps]

// combatDeps are the stores a skill's effects go through.
func (f *fortressField) combatDeps() combatDeps {
	d, _ := skillDeps()
	d.hub, d.monsters = f.hub, f.monsters
	if rt := fortressRT.Load(); rt != nil && d.chars == nil {
		d.chars = rt.chars
	}
	if s := fortressStores.Load(); s != nil && d.eq == nil {
		d.eq, d.items, d.skills, d.mp, d.zerk = s.Equipment, s.Items, s.Skills, s.Mana, s.Berserk
	}
	return d
}

// fortressSkillByCode is the skill an item's Desc128_1 names, nil for none.
func fortressSkillByCode(code string) *refdata.Skill {
	h := skillJobRefs.Load()
	if h == nil {
		return nil
	}
	by, ok := h.r.(skillByCode)
	if !ok {
		return nil
	}
	row, err := by.GetSkillByCode(context.Background(), strings.TrimSpace(code))
	if err != nil {
		return nil
	}
	return row
}

// barricadeHalfWidths are half the models' widths, by the number their codes
// end in (MEASURED).
var barricadeHalfWidths = map[int]float64{1: 50, 2: 101, 3: 151, 4: 201, 5: 250, 6: 77.5, 7: 117.5, 8: 67, 9: 130.5}

// barricadeLine is where a barricade shuts the way.
func barricadeLine(bucket string, p gameworld.ZonePlace, code string) [4]float64 {
	return lineAcross(bucket, p, math.Max(barricadeHalfWidths[structLevel(code)], 50))
}
