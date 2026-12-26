package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// itemField is a war on the ground Aria and Bram stand on: her guild attacks,
// his holds.
type itemField struct {
	*strikeZone
	f            *fortressField
	aria, bram   world.Entity
	ours, theirs *guild.Guild
}

func (r rankSkills) GetSkillByCode(_ context.Context, code string) (*refdata.Skill, error) {
	for _, s := range r {
		if s.BasicCode == code {
			return s, nil
		}
	}
	return nil, errors.New("no such skill")
}

// areaSkill is a row that works on who is near.
func areaSkill(id int64, efr []int, states string) *refdata.Skill {
	return &refdata.Skill{ID: id, GroupID: id, ActionKind: 3, StatusParams: states, ParamWords: words(3, run("puls", 5000), run("dru", 10, 10), run("efr", efr...))}
}

func startItemField(t *testing.T, skills rankSkills) *itemField {
	t.Helper()
	ctx := context.Background()
	z := startStrikeZone(t)
	guilds := guild.NewMemStore()
	old, refs := guildPlateStore.Load(), skillJobRefs.Load()
	deps := periodicDeps.Swap(nil) // an earlier test's stores
	SetGuildPlateStore(guilds)
	skillJobRefs.Store(&skillRefHolder{r: skills})
	fortressAt(t, "14:00")
	aria, _ := z.hub.EntityByCharacterID(z.ariaChar)
	bram, _ := z.hub.FindByName("Bram")
	region, x, zz := regionLocalOf(aria.Zone, aria.Pos)
	worlds := reftable.New("ID", "WorldCodeName128")
	worlds.Append("2", siege.Defs[0].World)
	regions := reftable.New("WorldID", "RegionID")
	regions.Append("2", itoa(int(region)))
	tables := map[string]*reftable.Table{gameworld.TableWorld: worlds, gameworld.TableRegion: regions}
	ref, err := gameworld.Build(func(name string) *reftable.Table { return tables[name] })
	if err != nil {
		t.Fatal(err)
	}
	objects := map[string]gameworld.FortressObject{
		"FLAG": {ID: 21, Code: "FLAG", Kind: 7, MaxHP: 5, Skill: 60}, "CAMP_01": {ID: 31, Code: "CAMP_01", Kind: 5, MaxHP: 9, Skill: 61},
		"CAMP_00": {ID: 30, Code: "CAMP_00", Kind: 5}, "WALL_01": {ID: 41, Code: "WALL_01", Kind: 6, MaxHP: 8}, "HEART_01": {ID: 51, Code: "HEART_01", Kind: 1, MaxHP: 50, Skill: 62}}
	stand := func(uid uint32, zone int, code string, s siege.Struct) *fortressStruct {
		s.ID = zone
		return &fortressStruct{Struct: s, fortress: 1, uid: fortressUIDBase + uid, codeName: code, refID: objects[code].ID, zone: aria.Zone, pos: aria.Pos,
			place: gameworld.ZonePlace{Region: region, X: x, Z: zz}}
	}
	z2 := &itemField{strikeZone: z, aria: aria, bram: bram}
	z2.f = &fortressField{hub: z.hub, monsters: z.monsters, objects: objects, battles: map[int64]*siege.Battle{}, guards: map[int64]*fortressGuard{},
		worlds: map[int64]*gameworld.WorldRef{1: ref.Worlds[2]}, structs: []*fortressStruct{
			stand(1, 1, "HEART_01", siege.Struct{Kind: siege.Heart, HP: 40, MaxHP: 50, Level: 1}),
			stand(2, 2, "CAMP_00", siege.Struct{Kind: siege.Headquarters}),
			stand(3, 3, "WALL_01", siege.Struct{Kind: siege.Barricade, Level: 1, HP: 8, MaxHP: 8})}}
	z2.f.structs[2].gone = true
	z.monsters.SpawnStructure(z2.f.structs[0].monster())
	fortressStanding.Store(z2.f)
	fortressRT.Store(&fortressRuntime{chars: z.chars, hub: z.hub})
	t.Cleanup(func() {
		SetGuildPlateStore(nil)
		guildPlateStore.Store(old)
		skillJobRefs.Store(refs)
		periodicDeps.Store(deps)
		fortressStanding.Store(nil)
		fortressRT.Store(nil)
		fortressGuardSpecs.Store(nil)
		guardsOut.Store(0)
		for _, id := range []int64{z.ariaChar, bram.CharacterID} {
			buffBooks.EndAll(id)
			statusFX.endCharacter(z.hub, id)
		}
	})
	if z2.ours, err = guilds.Create(ctx, "One", aria.CharacterID, "Aria"); err != nil {
		t.Fatal(err)
	}
	if z2.theirs, err = guilds.Create(ctx, "Two", bram.CharacterID, "Bram"); err != nil {
		t.Fatal(err)
	}
	z2.f.battles[1] = siege.NewBattle(siege.Fortress{ID: 1, GuildID: z2.theirs.ID}, []*siege.Struct{&z2.f.structs[0].Struct, &z2.f.structs[1].Struct}, []siege.Request{{Fortress: 1, GuildID: z2.ours.ID}}, nil, guildsAllied)
	return z2
}

// use tests one use and, when nothing is against it, carries it out.
func (z *itemField) use(e world.Entity, g *guild.Guild, it refdata.Item, req UseItemRequest) uint16 {
	ctx := context.Background()
	it.TypeID1, it.TypeID2, it.Range = 3, 3, 100
	u := &fortressUse{f: z.f, kind: fortressItemKind(&it), it: &it, req: &req, me: e, guild: g}
	act, code := u.check(ctx)
	if code != 0 {
		return code
	}
	return act(ctx)
}

func (z *itemField) point(e world.Entity) UseItemRequest {
	region, x, zz := regionLocalOf(e.Zone, e.Pos)
	return UseItemRequest{Option: UseOptionFortPoint, Place: siege.Place{Fortress: 1, Region: region, X: float32(x), Y: float32(e.Pos.Y), Z: float32(zz)}}
}

var (
	flagItem   = refdata.Item{TypeID3: 3, TypeID4: 9, Desc1: "FLAG", Param5: 3}
	campItem   = refdata.Item{TypeID3: 3, TypeID4: 8, Desc1: "CAMP_01", Param5: 3}
	wallItem   = refdata.Item{TypeID3: 3, TypeID4: 8, Desc1: "WALL_01", Param5: 7}
	tabletItem = refdata.Item{TypeID3: 3, TypeID4: 6, Desc1: "GUARD_001", Param5: 1}
	kitItem    = refdata.Item{TypeID3: 1, TypeID4: 10, Desc1: "MEND", Param5: 3}
	bombItem   = refdata.Item{TypeID3: 6, TypeID4: 2, Desc1: "BANG"}
)

func (z *itemField) want(t *testing.T, what string, got, want uint16) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %#x, want %#x", what, got, want)
	}
}

func TestFortressFlag1064(t *testing.T) {
	ctx := context.Background()
	efr := []int{3, 1, 200, 10, 0, 32}
	z := startItemField(t, rankSkills{60: areaSkill(60, efr, "")})
	z.want(t, "a far point", z.use(z.aria, z.ours, flagItem, func() UseItemRequest {
		r := z.point(z.aria)
		r.Place.X += 150
		return r
	}()), siege.ErrUseTooFar)
	z.want(t, "another fortress", z.use(z.aria, z.ours, flagItem, UseItemRequest{Option: UseOptionFortPoint, Place: siege.Place{Fortress: 3}}), siege.ErrUseWrongFort)
	z.want(t, "a flag", z.use(z.aria, z.ours, flagItem, z.point(z.aria)), 0)
	if len(z.f.flags) != 1 {
		t.Fatal("no flag stands")
	}
	flag := z.f.flags[0]
	now := time.Now()
	z.f.tend(ctx, now)
	has := func(id int64) bool {
		for _, r := range buffBooks.Active(id) {
			if r.SkillID == 60 {
				return true
			}
		}
		return false
	}
	if !has(z.aria.CharacterID) || has(z.bram.CharacterID) {
		t.Errorf("the flag is on Aria %v, on Bram %v", has(z.aria.CharacterID), has(z.bram.CharacterID))
	}
	// Broken, it is gone and so is what it gave.
	z.f.mu.Lock()
	z.f.fall(flag)
	z.f.mu.Unlock()
	for i := 0; i < 100 && has(z.aria.CharacterID); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if _, stands := z.monsters.Get(int64(flag.uid)); stands || has(z.aria.CharacterID) || len(z.f.flags) != 0 {
		t.Error("the broken flag is still there")
	}
	z.want(t, "a second flag", z.use(z.aria, z.ours, flagItem, z.point(z.aria)), 0)
	z.f.tend(ctx, time.Now().Add(siege.FlagTime+time.Second))
	if len(z.f.flags) != 0 {
		t.Error("the flag outlives its two minutes")
	}
	delete(z.f.battles, 1)
	z.want(t, "without a war here", z.use(z.aria, z.ours, flagItem, z.point(z.aria)), siege.ErrUseOutside)
}

func TestFortressManuals1064(t *testing.T) {
	z := startItemField(t, rankSkills{})
	site := func(id int) UseItemRequest {
		return UseItemRequest{Option: UseOptionFortSite, Place: siege.Place{Fortress: 1, Zone: id}}
	}
	camp, wall := z.f.structs[1], z.f.structs[2]
	z.want(t, "an attacker's barricade", z.use(z.aria, z.ours, wallItem, site(3)), siege.ErrUseNotHolder)
	z.want(t, "a holder's headquarters", z.use(z.bram, z.theirs, campItem, site(2)), siege.ErrUseOnlyAttack)
	z.want(t, "a headquarters at a barricade's place", z.use(z.aria, z.ours, campItem, site(3)), siege.ErrUseWrongFort)
	z.want(t, "a headquarters", z.use(z.aria, z.ours, campItem, site(2)), 0)
	if camp.Level != 1 || camp.Guild != z.ours.ID || camp.HP != 9 || camp.codeName != "CAMP_01" || camp.guildName != "One" {
		t.Errorf("the headquarters: %+v %s %s", camp.Struct, camp.codeName, camp.guildName)
	}
	z.want(t, "a second one", z.use(z.aria, z.ours, campItem, site(2)), siege.ErrUseHasCamp)
	z.want(t, "a barricade", z.use(z.bram, z.theirs, wallItem, site(3)), 0)
	if m, ok := z.monsters.Get(int64(wall.uid)); !ok || m.HP != 8 || wall.gone {
		t.Error("no barricade stands")
	}
	z.want(t, "a barricade where one is", z.use(z.bram, z.theirs, wallItem, site(3)), siege.ErrUseOccupied)
	n := len(z.f.battles[1].Structs)
	z.f.mu.Lock()
	z.f.battles[1].Hit(&wall.Struct, z.ours.ID, 99, true)
	z.f.fall(wall)
	z.f.mu.Unlock()
	if _, ok := z.monsters.Get(int64(wall.uid)); ok || !wall.gone || len(z.f.battles[1].Structs) != n-1 {
		t.Error("the broken barricade is still there")
	}
	z.want(t, "a new barricade there", z.use(z.bram, z.theirs, wallItem, site(3)), 0)
	z.f.clearItems(1)
	if !wall.gone || camp.Level != 0 || camp.codeName != "CAMP_00" || camp.guildName != "" {
		t.Errorf("after the capture: %v %+v %s", wall.gone, camp.Struct, camp.codeName)
	}
}

func TestFortressGuards1064(t *testing.T) {
	z := startItemField(t, rankSkills{})
	SetFortressGuards(func(code string) *combat.MinionSpec {
		if code != "GUARD_001" {
			return nil
		}
		return &combat.MinionSpec{Species: combat.Species{Name: "Guard", CodeName: code}, MaxHP: 10}
	}, func(string) *combat.MinionSpec { return nil })
	z.want(t, "an attacker's tablet", z.use(z.aria, z.ours, tabletItem, z.point(z.aria)), siege.ErrUseNotHolder)
	z.want(t, "a tablet", z.use(z.bram, z.theirs, tabletItem, z.point(z.bram)), 0)
	if len(z.f.guards) != 1 {
		t.Fatalf("%d guards", len(z.f.guards))
	}
	var id int64
	for id = range z.f.guards {
	}
	if guardStrikeCode(z.bram.CharacterID, id) == 0 || guardMinds(id, z.bram.CharacterID) {
		t.Error("the guard is its own guild's enemy")
	}
	if guardStrikeCode(z.aria.CharacterID, id) != 0 || !guardMinds(id, z.aria.CharacterID) {
		t.Error("the guard is no enemy of the attacker's")
	}
	if !guardMinds(id+1, z.bram.CharacterID) {
		t.Error("a common monster minds nobody")
	}
	z.f.tend(context.Background(), time.Now().Add(siege.GuardTime+time.Second))
	if _, ok := z.monsters.Get(id); ok || len(z.f.guards) != 0 || guardsOut.Load() != 0 {
		t.Error("the guard outstays its time")
	}
	// A line that is only among the ordinary monsters (round 1071).
	SetFortressGuards(func(string) *combat.MinionSpec { return nil }, func(code string) *combat.MinionSpec {
		return &combat.MinionSpec{Species: combat.Species{Name: "Beast", CodeName: code}, MaxHP: 10}
	})
	z.want(t, "a common line's tablet", z.use(z.bram, z.theirs, tabletItem, z.point(z.bram)), 0)
	if len(z.f.guards) != 1 {
		t.Errorf("%d guards of a common line", len(z.f.guards))
	}
}

func TestFortressKitAndBomb1064(t *testing.T) {
	mend := &refdata.Skill{ID: 70, BasicCode: "MEND", DuraMs: 60, ParamWords: words(3, run("dura", 60), run("puls", 20), run("heal", 0, 10, 0, 0))}
	bang := areaSkill(71, []int{1, 2, 60, 10, 0, 24}, "st:5000,100,1")
	bang.BasicCode, bang.ActionKind, bang.Offensive = "BANG", 0, true
	z := startItemField(t, rankSkills{70: mend, 71: bang})
	heart := z.f.structs[0]
	at := UseItemRequest{Option: UseOptionFortThing, Target: uint32(heart.uid)}
	z.want(t, "an attacker's kit", z.use(z.aria, z.ours, kitItem, at), siege.ErrUseNotHolder)
	z.want(t, "a kit on nothing", z.use(z.bram, z.theirs, kitItem, UseItemRequest{}), siege.ErrUseTarget)
	z.want(t, "a kit", z.use(z.bram, z.theirs, kitItem, at), 0)
	hp := func() int {
		z.f.mu.Lock()
		defer z.f.mu.Unlock()
		return heart.HP
	}
	for i := 0; i < 200 && hp() < 50; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if hp() != 50 {
		t.Errorf("the heart has %d of 50", hp())
	}
	z.want(t, "a kit on a whole one", z.use(z.bram, z.theirs, kitItem, at), siege.ErrUseWrongThing)

	z.want(t, "a bomb at a structure", z.use(z.aria, z.ours, bombItem, at), siege.ErrUseWrongThing)
	z.want(t, "a bomb at oneself", z.use(z.aria, z.ours, bombItem, UseItemRequest{Option: UseOptionFortTarget, Target: uint32(z.aria.CharacterID)}), siege.ErrUseFriend)
	z.want(t, "a bomb", z.use(z.aria, z.ours, bombItem, UseItemRequest{Option: UseOptionFortTarget, Target: uint32(z.bram.CharacterID)}), 0)
	statusFX.mu.Lock()
	h := statusFX.pcs[z.bram.CharacterID]
	stunned := h != nil && !h.CanAct()
	statusFX.mu.Unlock()
	if !stunned {
		t.Error("the bomb leaves him able to act")
	}
}

// Round 1171: the bar's cancel stops the kit; another skill's does not.
func TestFortressKitCancel1171(t *testing.T) {
	mend := &refdata.Skill{ID: 70, BasicCode: "MEND", DuraMs: 400, ParamWords: words(3, run("dura", 400), run("puls", 100), run("heal", 0, 2, 0, 0))}
	z := startItemField(t, rankSkills{70: mend})
	heart := z.f.structs[0]
	z.want(t, "a kit", z.use(z.bram, z.theirs, kitItem, UseItemRequest{Option: UseOptionFortThing, Target: uint32(heart.uid)}), 0)
	id := z.bram.CharacterID
	if cancelMending(id, 71) || cancelMending(z.aria.CharacterID, 70) {
		t.Error("somebody else's cancel, or another skill's, stopped it")
	}
	if !cancelMending(id, 70) || cancelMending(id, 70) {
		t.Error("the cancel does not stop it once")
	}
	z.f.mu.Lock()
	before := heart.HP
	z.f.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	z.f.mu.Lock()
	defer z.f.mu.Unlock()
	if heart.HP != before {
		t.Errorf("the heart went from %d to %d after the cancel", before, heart.HP)
	}
}

// The heart hurts who attacks it, not who holds it.
func TestHeartPulse1064(t *testing.T) {
	z := startItemField(t, rankSkills{62: areaSkill(62, []int{3, 1, 300, 64, 0, 24}, "bu:100,100,40")})
	z.f.tend(context.Background(), time.Now())
	burns := func(id int64) bool {
		statusFX.mu.Lock()
		defer statusFX.mu.Unlock()
		h := statusFX.pcs[id]
		return h != nil && h.Mask() != 0
	}
	if !burns(z.aria.CharacterID) || burns(z.bram.CharacterID) {
		t.Errorf("Aria %v, Bram %v", burns(z.aria.CharacterID), burns(z.bram.CharacterID))
	}
}
