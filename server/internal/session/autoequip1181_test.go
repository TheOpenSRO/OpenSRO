package session

// Round 1181: auto-equip over real connections. The set follows what is
// worn, up to the degree under the level cap's; the character's own pieces go
// to the bag; pressing again changes nothing; an upgrade touches only marked
// pieces and replaces them where they are; a European gets a cleric rod that
// is upgraded too; without room nothing changes; the clients are told; a
// teleport is in the feed for a player's client.

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// levels1181 is the level a degree's gear asks for here.
var levels1181 = map[int]int{1: 1, 9: 76, 10: 90, 11: 101}

// items1181 is a small table of the real one's shape: every kind for both
// races and sexes at degrees 1, 9, 10 and 11, each as a plain piece and as a
// Seal of Star, plus rows auto-equip must never pick.
func items1181() ([]refdata.Item, map[string]int64) {
	var out []refdata.Item
	ids := map[string]int64{}
	add := func(code string, country, sex, t3, t4, degree int, twoHanded bool) {
		for _, suffix := range []string{"", "_RARE"} {
			it := refdata.Item{ID: int64(20001 + len(out)), CodeName: code + suffix, MaxStack: 1, TypeID1: 3, TypeID2: 1,
				TypeID3: t3, TypeID4: t4, Country: country, ReqGender: sex, ReqLevelType1: 1, ReqLevel1: levels1181[degree],
				ReqLevelType2: -1, ReqLevelType3: -1, ReqLevelType4: -1,
				ItemClass: (degree-1)*3 + 1, TwoHanded: twoHanded, CanSell: true, DurabilityMin: 60, DurabilityMax: 80}
			ids[it.CodeName] = it.ID
			out = append(out, it)
		}
	}
	for degree := range map[int]bool{1: true, 9: true, 10: true, 11: true} {
		for _, race := range []struct {
			tag          string
			country, acc int
			shield       int
			armour       map[string]int
			weapons      map[string]int
			two          map[string]bool
		}{
			{"CH", 0, 5, 1, map[string]int{"CLOTHES": 1, "LIGHT": 2, "HEAVY": 3},
				map[string]int{"SWORD": 2, "BLADE": 3, "SPEAR": 4, "TBLADE": 5, "BOW": 6}, map[string]bool{"SPEAR": true, "TBLADE": true, "BOW": true}},
			{"EU", 1, 12, 2, map[string]int{"CLOTHES": 9, "LIGHT": 10, "HEAVY": 11},
				map[string]int{"SWORD": 7, "TSWORD": 8, "DARKSTAFF": 10, "TSTAFF": 11, "CROSSBOW": 12, "HARP": 14, "STAFF": 15},
				map[string]bool{"TSWORD": true, "TSTAFF": true, "CROSSBOW": true, "HARP": true}},
		} {
			for name, family := range race.armour {
				for sex, s := range []string{"W", "M"} {
					for piece, p := range []string{"HA", "SA", "BA", "LA", "AA", "FA"} {
						add(fmt.Sprintf("ITEM_%s_%s_%s_%02d_%s_A", race.tag, s, name, degree, p), race.country, sex, family, piece+1, degree, false)
						// European armour asks for a mastery's level (READ).
						for i := len(out) - 2; race.country == 1 && i < len(out); i++ {
							kinds := map[string][4]int{"HEAVY": {513, -1, -1, -1}, "LIGHT": {513, 515, 518, -1}, "CLOTHES": {514, 516, 517, 518}}[name]
							it := &out[i]
							it.ReqLevelType1, it.ReqLevelType2, it.ReqLevelType3, it.ReqLevelType4 = kinds[0], kinds[1], kinds[2], kinds[3]
							it.ReqLevel2, it.ReqLevel3, it.ReqLevel4 = it.ReqLevel1, it.ReqLevel1, it.ReqLevel1
						}
					}
				}
			}
			for name, kind := range race.weapons {
				add(fmt.Sprintf("ITEM_%s_%s_%02d_A", race.tag, name, degree), race.country, 2, 6, kind, degree, race.two[name])
			}
			add(fmt.Sprintf("ITEM_%s_SHIELD_%02d_A", race.tag, degree), race.country, 2, 4, race.shield, degree, false)
			for piece, p := range []string{"EARRING", "NECKLACE", "RING"} {
				add(fmt.Sprintf("ITEM_%s_%s_%02d_A", race.tag, p, degree), race.country, 2, race.acc, piece+1, degree, false)
			}
		}
	}
	// Never picked: an event copy, a set piece, another grade.
	for _, code := range []string{"ITEM_EVENT_CH_SWORD_10_A_RARE", "ITEM_CH_SWORD_10_SET_A_RARE", "ITEM_CH_SWORD_10_B_RARE"} {
		it := out[0]
		it.ID, it.CodeName = int64(100+len(ids)), code
		it.TypeID3, it.TypeID4, it.Country, it.ReqGender, it.ReqLevel1, it.ItemClass = 6, 2, 0, 2, 1, 30
		ids[code] = it.ID
		out = append(out, it)
	}
	return out, ids
}

type auto1181 struct {
	deps *gm.Deps
	*writeWorld924
	ids   map[string]int64
	codes map[int64]string
}

func newAuto1181(t *testing.T, gender string, level int) *auto1181 {
	t.Helper()
	ctx := context.Background()
	ww := newWriteWorld924(t)
	table := refdata.NewMemStore()
	rows, ids := items1181()
	if err := table.ImportItems(ctx, rows); err != nil {
		t.Fatal(err)
	}
	a := &auto1181{writeWorld924: ww, ids: ids, codes: map[int64]string{}}
	for code, id := range ids {
		a.codes[id] = code
	}
	ww.inv = inventory.NewMemStore(table)
	ww.eq = equipment.NewMemStore(ww.inv)
	a.deps = &gm.Deps{Chars: ww.chars, Inv: ww.inv, Equip: ww.eq, Items: table, Skills: ww.skills, AccountLookup: ww.accounts}
	ww.w = ControlWrites(ControlWriteDeps{Hub: ww.hub, Online: ww.online, GM: a.deps})
	if err := ww.chars.SetGender(ctx, ww.aria, gender); err != nil {
		t.Fatal(err)
	}
	a.level(t, level)
	if _, err := settings.Update(func(s *settings.Settings) { s.LevelCap = 110 }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(settings.Reset)
	return a
}

func (a *auto1181) level(t *testing.T, level int) {
	t.Helper()
	if err := a.chars.SetLeveling(context.Background(), a.aria, level, 0, 0, 20, 20); err != nil {
		t.Fatal(err)
	}
}

// mastery raises a mastery to the level.
func (a *auto1181) mastery(t *testing.T, id int64, level int) {
	t.Helper()
	ctx := context.Background()
	have, err := a.skills.MasteryLevels(ctx, a.aria)
	if err != nil {
		t.Fatal(err)
	}
	for n := have[id]; n < level; n++ {
		if _, err := a.skills.RaiseMastery(ctx, a.aria, id, 0, 120); err != nil {
			t.Fatal(err)
		}
	}
}

func (a *auto1181) wear(t *testing.T, slot equipment.Slot, code string) {
	t.Helper()
	if a.ids[code] == 0 {
		t.Fatalf("no item %s", code)
	}
	if err := a.eq.PutWorn(context.Background(), a.aria, slot, a.ids[code], inventory.Instance{Durability: 60}); err != nil {
		t.Fatal(err)
	}
}

func (a *auto1181) run(t *testing.T, mode string) control.AutoEquipResult {
	t.Helper()
	res, err := a.w.AutoEquip(context.Background(), control.AutoEquipRequest{Character: "Aria", Mode: mode, Grade: "star", Plus: 5,
		Stats: 80, BelowTop: 1, ClericRod: true})
	if err != nil {
		t.Fatalf("%s: %v", mode, err)
	}
	return res
}

func (a *auto1181) worn(t *testing.T) map[equipment.Slot]string {
	t.Helper()
	on, err := a.eq.Get(context.Background(), a.aria)
	if err != nil {
		t.Fatal(err)
	}
	out := map[equipment.Slot]string{}
	for _, e := range on {
		out[e.Slot] = a.codes[e.ItemID]
	}
	return out
}

func (a *auto1181) bag(t *testing.T) []inventory.Slot {
	t.Helper()
	b, err := a.inv.List(context.Background(), a.aria)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func want1181(t *testing.T, what string, got, want map[equipment.Slot]string) {
	t.Helper()
	for slot, code := range want {
		if got[slot] != code {
			t.Errorf("%s: slot %d has %q, want %q", what, slot, got[slot], code)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: %d pieces worn, want %d: %v", what, len(got), len(want), got)
	}
}

func set1181(race, sex, armour, weapon string, shield bool, degree int) map[equipment.Slot]string {
	piece := func(p string) string {
		return fmt.Sprintf("ITEM_%s_%s_%s_%02d_%s_A_RARE", race, sex, armour, degree, p)
	}
	one := func(k string) string { return fmt.Sprintf("ITEM_%s_%s_%02d_A_RARE", race, k, degree) }
	out := map[equipment.Slot]string{equipment.SlotHelm: piece("HA"), equipment.SlotShoulderGuard: piece("SA"), equipment.SlotMail: piece("BA"),
		equipment.SlotPants: piece("LA"), equipment.SlotGauntlet: piece("AA"), equipment.SlotBoots: piece("FA"), equipment.SlotWeapon: one(weapon),
		equipment.SlotEarring: one("EARRING"), equipment.SlotNecklace: one("NECKLACE"), equipment.SlotRingLeft: one("RING"), equipment.SlotRingRight: one("RING")}
	if shield {
		out[equipment.SlotShield] = one("SHIELD")
	}
	return out
}

func TestAutoEquip1181Set(t *testing.T) {
	ctx := context.Background()
	a := newAuto1181(t, character.GenderChinaMan, 110)
	// The starting set: garment, a blade and its shield.
	a.wear(t, equipment.SlotMail, "ITEM_CH_M_CLOTHES_01_BA_A")
	a.wear(t, equipment.SlotWeapon, "ITEM_CH_BLADE_01_A")
	a.wear(t, equipment.SlotShield, "ITEM_CH_SHIELD_01_A")

	res := a.run(t, control.AutoEquipAll)
	if res.Degree != 10 || res.Account != "alice" || len(res.Worn) != 12 || len(res.Bag) != 0 {
		t.Fatalf("the press: %+v", res)
	}
	want1181(t, "the press", a.worn(t), set1181("CH", "M", "CLOTHES", "BLADE", true, 10))
	// The pieces: +5, marked, every white stat reading 80 %.
	on, _ := a.eq.Get(ctx, a.aria)
	for _, e := range on {
		if e.OptLevel != 5 || e.Creator != inventory.AutoGear || e.Durability <= 0 {
			t.Fatalf("slot %d: %+v", e.Slot, e)
		}
		for g := 0; g < durability.Groups; g++ {
			if pct := math.Floor(float64(durability.Group(e.Variance, g)) * 100 / durability.GroupMax); pct != 80 {
				t.Fatalf("slot %d group %d reads %v%%", e.Slot, g, pct)
			}
		}
	}
	// What it wore is in the bag, unmarked.
	if b := a.bag(t); len(b) != 3 || b[0].Creator != "" || b[1].Creator != "" || b[2].Creator != "" {
		t.Fatalf("the bag %+v", b)
	}
	// The client hears the worn list and the bag; Bram sees the weapon.
	nextOp(t, a.connA, a.rA, OpEquipmentResult)
	nextOp(t, a.connA, a.rA, OpInventoryListResult)
	nextOp(t, a.connB, a.rB, OpEquipBroadcast)

	// Again: nothing changes, and no second set appears.
	if res = a.run(t, control.AutoEquipAll); len(res.Worn) != 0 || len(a.bag(t)) != 3 {
		t.Fatalf("again: %+v, bag %d", res, len(a.bag(t)))
	}
	// Taken off and pressed: the copy in the bag is used up.
	if err := a.eq.Unequip(ctx, a.aria, equipment.SlotWeapon); err != nil {
		t.Fatal(err)
	}
	a.run(t, control.AutoEquipAll)
	want1181(t, "taken off", a.worn(t), set1181("CH", "M", "CLOTHES", "SWORD", true, 10))
	if b := a.bag(t); len(b) != 4 { // the blade, whose type an empty hand does not say
		t.Fatalf("the bag has %d", len(b))
	}
	if err := a.eq.Unequip(ctx, a.aria, equipment.SlotEarring); err != nil {
		t.Fatal(err)
	}
	a.run(t, control.AutoEquipAll)
	if b := a.bag(t); len(b) != 4 {
		t.Fatalf("an earring taken off and pressed: the bag has %d", len(b))
	}
}

func TestAutoEquip1181Upgrade(t *testing.T) {
	ctx := context.Background()
	a := newAuto1181(t, character.GenderEuropeWoman, 80)
	a.mastery(t, 515, 80)
	a.wear(t, equipment.SlotMail, "ITEM_EU_W_LIGHT_01_BA_A")
	a.wear(t, equipment.SlotWeapon, "ITEM_EU_CROSSBOW_01_A")
	// Nothing marked: an upgrade changes nothing.
	if res := a.run(t, control.AutoEquipUpgrade); len(res.Worn)+len(res.Bag) != 0 {
		t.Fatalf("an upgrade before the first press: %+v", res)
	}
	res := a.run(t, control.AutoEquipAll)
	want1181(t, "level 80", a.worn(t), set1181("EU", "W", "LIGHT", "CROSSBOW", false, 9))
	if len(res.Bag) != 1 || res.Bag[0].Code != "ITEM_EU_STAFF_09_A_RARE" || res.Bag[0].Plus != 5 {
		t.Fatalf("the cleric rod: %+v", res.Bag)
	}
	bag := len(a.bag(t))
	// Its own ring, and a crossbow raised to +7.
	if err := a.eq.DiscardWorn(ctx, a.aria, equipment.SlotRingLeft); err != nil {
		t.Fatal(err)
	}
	a.wear(t, equipment.SlotRingLeft, "ITEM_EU_RING_01_A")
	on, _ := a.eq.Get(ctx, a.aria)
	for _, e := range on {
		if e.Slot == equipment.SlotWeapon {
			i := e.Instance()
			i.OptLevel = 7
			if err := a.eq.SetInstance(ctx, a.aria, e.Slot, i); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.level(t, 110)
	a.mastery(t, 515, 110)
	res = a.run(t, control.AutoEquipUpgrade)
	want := set1181("EU", "W", "LIGHT", "CROSSBOW", false, 10)
	want[equipment.SlotRingLeft] = "ITEM_EU_RING_01_A"
	want1181(t, "level 110", a.worn(t), want)
	if len(res.Bag) != 1 || res.Bag[0].Code != "ITEM_EU_STAFF_10_A_RARE" || len(a.bag(t)) != bag {
		t.Fatalf("the rod %+v, bag %d, want %d", res.Bag, len(a.bag(t)), bag)
	}
	for _, p := range res.Worn {
		if p.Slot == int(equipment.SlotWeapon) && p.Item.Plus != 7 {
			t.Fatalf("the raised plus: %+v", p)
		}
	}
	if res = a.run(t, control.AutoEquipUpgrade); len(res.Worn)+len(res.Bag) != 0 {
		t.Fatalf("a second upgrade: %+v", res)
	}
	// The rod in the hand, the crossbow in the bag: no second rod.
	for _, s := range a.bag(t) {
		if a.codes[s.ItemID] == "ITEM_EU_STAFF_10_A_RARE" {
			if err := a.eq.Equip(ctx, a.aria, equipment.SlotWeapon, s.Index); err != nil {
				t.Fatal(err)
			}
		}
	}
	if res = a.run(t, control.AutoEquipAll); len(res.Bag) != 0 {
		t.Fatalf("a second rod: %+v", res.Bag)
	}
	want1181(t, "the rod", a.worn(t), set1181("EU", "W", "LIGHT", "STAFF", true, 10))
}

// Every plan holds the wear rules, for each race and sex and each mastery
// with nothing worn; no piece is of a kind it should not be.
func TestAutoEquip1181Plan(t *testing.T) {
	rows, _ := items1181()
	all := make([]*refdata.Item, len(rows))
	for i := range rows {
		all[i] = &rows[i]
	}
	table := newAutoTable(all)
	for _, c := range []struct{ levelCap, top int }{{0, 11}, {110, 11}, {100, 10}, {80, 9}, {20, 1}} {
		if got := table.top(c.levelCap); got != c.top {
			t.Errorf("top at cap %d is %d, want %d", c.levelCap, got, c.top)
		}
	}
	for _, c := range []struct {
		gender  string
		mastery int64
		race    string
		sex     string
		armour  string
		weapon  string
		shield  bool
	}{
		{character.GenderChinaMan, 257, "CH", "M", "HEAVY", "SWORD", true},
		{character.GenderChinaWoman, 258, "CH", "W", "LIGHT", "SPEAR", false},
		{character.GenderChinaMan, 259, "CH", "M", "LIGHT", "BOW", false},
		{character.GenderEuropeMan, 513, "EU", "M", "HEAVY", "SWORD", true},
		{character.GenderEuropeWoman, 514, "EU", "W", "CLOTHES", "TSTAFF", false},
		{character.GenderEuropeMan, 515, "EU", "M", "LIGHT", "CROSSBOW", false},
		{character.GenderEuropeMan, 516, "EU", "M", "CLOTHES", "DARKSTAFF", true},
		{character.GenderEuropeWoman, 517, "EU", "W", "CLOTHES", "HARP", false},
		{character.GenderEuropeWoman, 518, "EU", "W", "CLOTHES", "STAFF", true},
	} {
		p := planAutoGear(table, &character.Character{Gender: c.gender, Level: 110}, nil, map[int64]int{c.mastery: 100}, "A", 10, true)
		got := map[equipment.Slot]string{}
		for _, w := range p.wear {
			got[w.slot] = w.item.CodeName
		}
		want1181(t, fmt.Sprint(c.gender, " ", c.mastery), got, set1181(c.race, c.sex, c.armour, c.weapon, c.shield, 10))
		if rod := p.rod != nil; rod != (c.race == "EU" && c.mastery != 518) {
			t.Errorf("%s %d: a cleric rod in the bag: %v", c.gender, c.mastery, rod)
		}
	}
	// A warrior in the robe it was made with may wear no Seal robe: it gets
	// the armour of its mastery. One with a caster's mastery too keeps robes.
	robe := &refdata.Item{TypeID1: 3, TypeID2: 1, TypeID3: equipment.FamilyEuropeRobe, TypeID4: 3}
	for _, c := range []struct {
		levels map[int64]int
		code   string
	}{{map[int64]int{513: 100}, "ITEM_EU_M_HEAVY_10_BA_A_RARE"}, {map[int64]int{513: 100, 518: 100}, "ITEM_EU_M_CLOTHES_10_BA_A_RARE"}, {nil, ""}} {
		got := ""
		for _, w := range planAutoGear(table, &character.Character{Gender: character.GenderEuropeMan, Level: 110},
			map[equipment.Slot]*refdata.Item{equipment.SlotMail: robe}, c.levels, "A", 10, false).wear {
			if w.slot == equipment.SlotMail {
				got = w.item.CodeName
			}
		}
		if got != c.code {
			t.Errorf("a robe worn, masteries %v: mail %q, want %q", c.levels, got, c.code)
		}
	}
	// A two-handed weapon takes a worn shield off.
	spear, shield := &refdata.Item{TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 4, TwoHanded: true}, &refdata.Item{TypeID1: 3, TypeID2: 1, TypeID3: 4, TypeID4: 1}
	p := planAutoGear(table, &character.Character{Gender: character.GenderChinaMan, Level: 110},
		map[equipment.Slot]*refdata.Item{equipment.SlotWeapon: spear, equipment.SlotShield: shield}, nil, "A", 10, true)
	off := false
	for _, w := range p.wear {
		off = off || w.slot == equipment.SlotShield && w.item == nil
	}
	if !off {
		t.Error("the shield stays beside a spear")
	}
}

func TestAutoEquip1181Refusals(t *testing.T) {
	ctx := context.Background()
	a := newAuto1181(t, character.GenderChinaMan, 110)
	ask := control.AutoEquipRequest{Character: "Aria", Mode: control.AutoEquipAll, Grade: "star", Plus: 5, Stats: 80, BelowTop: 1}
	r := ask
	r.Character = "Nobody"
	_, err := a.w.AutoEquip(ctx, r)
	refusal924(t, err, 404, "not_found")
	r = ask
	r.BelowTop = 11
	_, err = a.w.AutoEquip(ctx, r)
	refusal924(t, err, 503, "")
	if _, err := settings.Update(func(s *settings.Settings) { s.MaxPlus = 4 }); err != nil {
		t.Fatal(err)
	}
	_, err = a.w.AutoEquip(ctx, ask)
	refusal924(t, err, 400, "bad_request")
	_, _ = settings.Update(func(s *settings.Settings) { s.MaxPlus = 14 })
	// A claim applies once.
	ask.Claim = "control921:autoequip:tool:" + t.Name()
	if res, err := a.w.AutoEquip(ctx, ask); err != nil || res.Duplicate || len(res.Worn) == 0 {
		t.Fatalf("the first: %+v %v", res, err)
	}
	if res, err := a.w.AutoEquip(ctx, ask); err != nil || !res.Duplicate || len(res.Worn) != 0 {
		t.Fatalf("the retry: %+v %v", res, err)
	}
}

func TestTeleported1181(t *testing.T) {
	w := newUIWorld949(t)
	e, _ := w.hub.EntityByCharacterID(1)
	b, _ := w.hub.EntityByCharacterID(2)
	place := feedPlace908()
	publishTeleported(e, enterWorldVia)   // a login
	publishTeleported(b, "gate teleport") // no UI hook: a bot
	publishTeleported(e, "gate teleport")
	got := events921(place, events.KindTeleported)
	if len(got) != 1 || got[0].Code != "gate" || got[0].Character != "Aria" || got[0].Account != "alice" || got[0].Zone != e.Zone {
		t.Fatalf("teleported %+v", got)
	}
}

// A real warp: nothing in the feed until the client has loaded.
func TestTeleported1181AfterLoading(t *testing.T) {
	guardOn(t, time.Hour, 0)
	rig := newArrivalRig(t)
	e := rig.entity("Aria")
	uiEnsure(e.Session).version = 1
	place := feedPlace908()
	rig.bothIn()
	if got := events921(place, events.KindTeleported); len(got) != 0 {
		t.Fatalf("a login is no teleport: %+v", got)
	}
	e = rig.entity("Aria")
	if _, err := warpVia(context.Background(), e.Session, nil, rig.chars, rig.hub, nil, e.Zone, e.Zone,
		world.Position{X: e.Pos.X + 500, Y: e.Pos.Y, Z: e.Pos.Z + 500}, "", "gate teleport"); err != nil {
		t.Fatal(err)
	}
	if got := events921(place, events.KindTeleported); len(got) != 0 {
		t.Fatalf("still loading: %+v", got)
	}
	rig.ready("Aria")
	if got := events921(place, events.KindTeleported); len(got) != 1 || got[0].Code != "gate" {
		t.Fatalf("loaded: %+v", got)
	}
}

// The set grows with the character: each slot moves up at its own piece's
// level, and the others keep the degree below until theirs.
func TestAutoEquip1181GrowsBySlot(t *testing.T) {
	var all []*refdata.Item
	add := func(code string, t3, t4, degree, level int) {
		all = append(all, &refdata.Item{ID: int64(len(all) + 1), CodeName: code, TypeID1: 3, TypeID2: 1, TypeID3: t3, TypeID4: t4,
			ReqGender: 2, ReqLevelType1: 1, ReqLevel1: level, ReqLevelType2: -1, ReqLevelType3: -1, ReqLevelType4: -1, ItemClass: degree*3 - 2})
	}
	add("ITEM_CH_SWORD_11_A", 6, 2, 11, 101)
	for degree, level := range map[int]int{2: 8, 3: 16} {
		add(fmt.Sprintf("ITEM_CH_SWORD_%02d_A_RARE", degree), 6, 2, degree, level)
		add(fmt.Sprintf("ITEM_CH_SHIELD_%02d_A_RARE", degree), 4, 1, degree, level)
		add(fmt.Sprintf("ITEM_CH_M_CLOTHES_%02d_SA_A_RARE", degree), 1, 2, degree, level+1)
		add(fmt.Sprintf("ITEM_CH_M_CLOTHES_%02d_BA_A_RARE", degree), 1, 3, degree, level+4)
	}
	table := newAutoTable(all)
	worn := map[equipment.Slot]*refdata.Item{equipment.SlotMail: {TypeID1: 3, TypeID2: 1, TypeID3: 1, TypeID4: 3}}
	for _, c := range []struct{ level, weapon, shield, shoulder, mail int }{
		{15, 2, 2, 2, 2}, {16, 3, 3, 2, 2}, {17, 3, 3, 3, 2}, {19, 3, 3, 3, 2}, {20, 3, 3, 3, 3},
	} {
		got := map[equipment.Slot]int{}
		for _, w := range planAutoGear(table, &character.Character{Gender: character.GenderChinaMan, Level: c.level}, worn, nil, "A", 10, true).wear {
			got[w.slot] = itemDegree(w.item)
		}
		if got[equipment.SlotWeapon] != c.weapon || got[equipment.SlotShield] != c.shield ||
			got[equipment.SlotShoulderGuard] != c.shoulder || got[equipment.SlotMail] != c.mail {
			t.Errorf("level %d: %v, want %+v", c.level, got, c)
		}
	}
}

func TestAutoEquipHigherDegree(t *testing.T) {
	for _, marked := range []bool{false, true} {
		t.Run(fmt.Sprintf("marked=%t", marked), func(t *testing.T) {
			a := newAuto1181(t, character.GenderChinaMan, 110)
			full := set1181("CH", "M", "CLOTHES", "BLADE", true, 11)
			for slot, code := range full {
				a.wear(t, slot, code)
			}
			if marked {
				_, err := a.w.AutoEquip(context.Background(), control.AutoEquipRequest{Character: "Aria", Mode: control.AutoEquipAll, Grade: "star", Plus: 5, BelowTop: 0})
				if err != nil {
					t.Fatal(err)
				}
			}
			before := len(a.bag(t))
			for _, mode := range []string{control.AutoEquipAll, control.AutoEquipUpgrade} {
				res := a.run(t, mode)
				if len(res.Worn) != 0 || len(res.Bag) != 0 || len(a.bag(t)) != before {
					t.Fatalf("downgrade: %+v", res)
				}
				want1181(t, mode, a.worn(t), full)
			}
			if autoAvailable(context.Background(), a.deps, a.aria, &uihook.AutoEquip{Grade: "star", BelowTop: 1, Plus: 5}) {
				t.Fatal("button for a complete higher set")
			}
		})
	}
}

func TestAutoEquipMixedHigherShield(t *testing.T) {
	a := newAuto1181(t, character.GenderChinaMan, 110)
	a.mastery(t, 259, 90)
	a.wear(t, equipment.SlotShield, "ITEM_CH_SHIELD_11_A_RARE")
	a.wear(t, equipment.SlotRingRight, "ITEM_CH_RING_11_A_RARE")
	a.run(t, control.AutoEquipAll)
	worn := a.worn(t)
	if worn[equipment.SlotShield] != "ITEM_CH_SHIELD_11_A_RARE" || worn[equipment.SlotWeapon] != "" || worn[equipment.SlotRingRight] != "ITEM_CH_RING_11_A_RARE" || worn[equipment.SlotRingLeft] != "ITEM_CH_RING_10_A_RARE" || len(a.bag(t)) != 0 {
		t.Fatalf("mixed set: %v", worn)
	}
}

func TestAutoEquipMenuFinalSet(t *testing.T) {
	a := newAuto1181(t, character.GenderChinaMan, 76)
	uiResetMenu949()
	t.Cleanup(uiResetMenu949)
	sess := mustSession949(t, a.hub, "Aria")
	for _, name := range []string{"Aria", "Bram"} {
		st := uiEnsure(mustSession949(t, a.hub, name))
		st.mu.Lock()
		st.version = 1
		st.mu.Unlock()
	}
	ui := ControlUI(a.hub, a.deps)
	full := []uihook.Entry{{ID: "events", Label: "Events"}, {ID: "gear", Label: "Dress", AutoEquip: &uihook.AutoEquip{Grade: "star", Plus: 5, BelowTop: 1}}}
	check := func(entries []uihook.Entry) {
		t.Helper()
		pkt := nextOp(t, a.connA, a.rA, uihook.OpMenu)
		if !bytes.Equal(pkt.Data, uihook.EncodeMenu(entries)) {
			t.Fatalf("menu %x want %x", pkt.Data, uihook.EncodeMenu(entries))
		}
	}
	ui.SetMenu(full)
	check(full)
	a.run(t, control.AutoEquipAll)
	uiAfterEnter(sess)
	check(full) // no immediate upgrade, but one more degree to go
	a.level(t, 110)
	a.run(t, control.AutoEquipUpgrade)
	check(full[:1])
	uiAfterEnter(sess)
	check(full[:1])
	ui.SetMenu(full)
	check(full[:1])
	for i := 0; i < 2; i++ {
		if pkt := nextOp(t, a.connB, a.rB, uihook.OpMenu); !bytes.Equal(pkt.Data, uihook.EncodeMenu(full)) {
			t.Fatalf("other player's menu: %x", pkt.Data)
		}
	}
	if len(ui.Menu()) != 2 {
		t.Fatal("filtered the shared menu")
	}
	full[1].AutoEquip = &uihook.AutoEquip{Grade: "star", Plus: 5, BelowTop: 0}
	ui.SetMenu(full)
	check(full)
	_, err := a.w.AutoEquip(context.Background(), control.AutoEquipRequest{Character: "Aria", Grade: "star", Mode: control.AutoEquipAll, Plus: 5, BelowTop: 0})
	if err != nil {
		t.Fatal(err)
	}
	check(full[:1])
}

func TestAutoEquipFinalMasteryAndRod(t *testing.T) {
	a := newAuto1181(t, character.GenderEuropeWoman, 110)
	a.mastery(t, 514, 76)
	ctx := context.Background()
	g := &uihook.AutoEquip{Grade: "star", Plus: 5, BelowTop: 1, ClericRod: true}
	a.run(t, control.AutoEquipAll)
	if !autoAvailable(ctx, a.deps, a.aria, g) {
		t.Fatal("armour can still grow")
	}
	a.mastery(t, 514, 110)
	a.run(t, control.AutoEquipUpgrade)
	if autoAvailable(ctx, a.deps, a.aria, g) {
		t.Fatal("armour and rod are complete")
	}
}
