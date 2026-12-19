package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/nest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
)

// Every value in this file is made up for the test: no row of a game table.

func TestLevelsAreParsedAndSpreadOverTheRange(t *testing.T) {
	for in, want := range map[string][2]int{"1-110": {1, 110}, "20": {20, 20}, " 5 - 9 ": {5, 9}} {
		lo, hi, err := parseLevels(in)
		if err != nil || lo != want[0] || hi != want[1] {
			t.Errorf("parseLevels(%q) = %d, %d, %v", in, lo, hi, err)
		}
	}
	for _, bad := range []string{"", "0-5", "9-3", "a-b", "5-"} {
		if _, _, err := parseLevels(bad); err == nil {
			t.Errorf("parseLevels(%q) was accepted", bad)
		}
	}
	for _, c := range []struct{ n, lo, hi int }{{200, 1, 100}, {10, 1, 100}, {7, 30, 30}, {1, 5, 9}} {
		got := spreadLevels(3, c.n, c.lo, c.hi)
		if len(got) != c.n {
			t.Fatalf("%+v: %d levels", c, len(got))
		}
		low, high := got[0], got[0]
		for _, l := range got {
			if l < c.lo || l > c.hi {
				t.Fatalf("%+v: level %d out of range", c, l)
			}
			low, high = min(low, l), max(high, l)
		}
		if span := c.hi - c.lo; c.n >= 10 && (low > c.lo+span/5 || high < c.hi-span/5) {
			t.Errorf("%+v: only %d..%d", c, low, high)
		}
		if !reflect.DeepEqual(got, spreadLevels(3, c.n, c.lo, c.hi)) {
			t.Errorf("%+v: the same seed gave other levels", c)
		}
	}
	if reflect.DeepEqual(spreadLevels(3, 50, 1, 100), spreadLevels(4, 50, 1, 100)) {
		t.Error("another seed gave the same order")
	}
}

func TestOnlyOrdinaryFieldNestsAreSpots(t *testing.T) {
	const field = 0x6a87 // a region id outside the dungeons
	ok := spotCheck{Cat: nest.Matched, HasNest: true, Type4: fieldMonster, Region: field, MaxCount: 4, Level: 20}
	if got := ok.dropped(); got != "" {
		t.Fatalf("an ordinary field nest was dropped: %s", got)
	}
	change := func(f func(*spotCheck)) spotCheck { c := ok; f(&c); return c }
	for name, c := range map[string]spotCheck{
		"no nest":           change(func(c *spotCheck) { c.HasNest = false }),
		"another's nest":    change(func(c *spotCheck) { c.Cat = nest.Matched + 1 }),
		"a rotation":        change(func(c *spotCheck) { c.Rotation = true }),
		"a champion":        change(func(c *spotCheck) { c.Rarity = 1 }),
		"a unique":          change(func(c *spotCheck) { c.Rarity = 3 }),
		"a job monster":     change(func(c *spotCheck) { c.Type4 = 2 }),
		"a structure":       change(func(c *spotCheck) { c.Type4 = 4 }),
		"a dungeon":         change(func(c *spotCheck) { c.Region = 0x8001 }),
		"an event nest":     change(func(c *spotCheck) { c.NestType = 1 }),
		"hatches nothing":   change(func(c *spotCheck) { c.MaxCount = 0 }),
		"a row of no level": change(func(c *spotCheck) { c.Level = 0 }),
	} {
		if c.dropped() == "" {
			t.Errorf("%s was kept as a training spot", name)
		}
	}
}

func testSpots() []*trainSpot {
	var out []*trainSpot
	for level := 1; level <= 60; level++ {
		for k := 0; k < 3; k++ {
			out = append(out, &trainSpot{Region: 0x6a87 + k, X: float64(100 * k), Z: float64(10 * level), Species: int64(1000 + level),
				Code: "MOB_TEST", Name: "Test monster", Level: level, Radius: 100, Cap: 5})
		}
	}
	return out
}

func TestSpotsFitTheLevelAndAreNotCrowded(t *testing.T) {
	p := newSpotPicker(9, testSpots(), 2)
	seen := map[*trainSpot]int{}
	for i := 0; i < 36; i++ { // the band 17..22 holds 18 spots: 36 places
		s := p.pick(20)
		if s == nil || s.Level < 20-bandBelow || s.Level > 20+bandAbove {
			t.Fatalf("bot %d of level 20 got %+v", i, s)
		}
		seen[s]++
	}
	for s, n := range seen {
		if n > 2 {
			t.Errorf("%d bots on the spot of level %d", n, s.Level)
		}
	}
	if p.Widened != 0 || p.Over != 0 {
		t.Errorf("widened %d, over %d while the band had room", p.Widened, p.Over)
	}
	// The band is full: the next bot goes to a wider band, still a spot with room.
	if s := p.pick(20); s == nil || s.bots > 2 || p.Widened != 1 {
		t.Errorf("the 37th bot: %+v, widened %d", s, p.Widened)
	}
	// A level far above every spot: the band widens up to its limit and no further.
	if s := p.pick(60 + bandBelow + widenSteps); s == nil || s.Level != 60 {
		t.Errorf("the highest spot was not given: %+v", s)
	}
	if s := p.pick(60 + bandBelow + widenSteps + 1); s != nil {
		t.Errorf("a level 60 spot for a bot %d levels above it", bandBelow+widenSteps+1)
	}
	// Everything near is full: the least crowded, and it is counted.
	one := newSpotPicker(1, []*trainSpot{{Level: 5}, {Level: 5}}, 1)
	for i := 0; i < 5; i++ {
		if one.pick(5) == nil {
			t.Fatal("no spot")
		}
	}
	if one.Over != 3 {
		t.Errorf("over = %d, want 3", one.Over)
	}
	// The same seed picks the same spots.
	a, b := newSpotPicker(4, testSpots(), 2), newSpotPicker(4, testSpots(), 2)
	for i := 0; i < 50; i++ {
		x, y := a.pick(1+i%50), b.pick(1+i%50)
		if x.Region != y.Region || x.Level != y.Level {
			t.Fatalf("pick %d differs", i)
		}
	}
}

func TestABuildSpendsItsPointsAndKeepsTheMasteryCaps(t *testing.T) {
	var china, europe, magic build
	for _, b := range builds {
		switch {
		case b.Race == character.RaceChina && !b.Int:
			china = b
		case b.Race == character.RaceEurope && !b.Int:
			europe = b
		case b.Race == character.RaceEurope && b.Int:
			magic = b
		}
	}
	if s, i := china.stats(1); s != 20 || i != 20 {
		t.Errorf("level 1: %d/%d", s, i)
	}
	if s, i := china.stats(30); s != 20+29+87 || i != 20+29 {
		t.Errorf("a strength build at 30: %d/%d", s, i)
	}
	if s, i := magic.stats(30); s != 20+29 || i != 20+29+87 {
		t.Errorf("a magic build at 30: %d/%d", s, i)
	}
	for _, b := range builds {
		for level := 1; level <= 130; level++ {
			total := 0
			for m, l := range b.masteryLevels(level) {
				if l < 1 || l > level {
					t.Fatalf("%s at %d: mastery %d at %d", b.Name, level, m, l)
				}
				total += l
			}
			limit := 330
			if b.Race == character.RaceEurope {
				limit = min(240, 2*level)
			}
			if total > limit || total == 0 {
				t.Fatalf("%s at %d: %d mastery levels, the cap is %d", b.Name, level, total, limit)
			}
			if got := b.masteryLevels(level)[b.Masteries[0]]; got != level {
				t.Fatalf("%s at %d: its weapon mastery is %d", b.Name, level, got)
			}
		}
		if !slicesContain(skill.DefaultMasteries(b.Race), b.Masteries) {
			t.Errorf("%s names a mastery its race does not have", b.Name)
		}
	}
	if got := europe.masteryLevels(130); got[europe.Masteries[0]] != 130 || got[europe.Masteries[1]] != 110 {
		t.Errorf("Europe at 130: %v", got)
	}
}

func slicesContain(all, want []int64) bool {
	have := map[int64]bool{}
	for _, m := range all {
		have[m] = true
	}
	for _, m := range want {
		if !have[m] {
			return false
		}
	}
	return true
}

// testBook is a small skill table for the "blade and fire" build
// (masteries 257 and 275).
func testBook() *skillBook {
	row := func(id, group int64, code string, level int, mastery int64, mlevel int, f func(*skillRow)) *skillRow {
		s := &skillRow{ID: id, Group: group, Code: code, Level: level, Mastery: mastery, MasteryLevel: mlevel, LearnSP: 10 * level,
			LearnRace: character.RaceChina, Weapon1: weaponBlade, Action: actionAttack, Target: true, Offensive: true, ReuseMs: 4000}
		if f != nil {
			f(s)
		}
		return s
	}
	buff := func(s *skillRow) {
		s.Action, s.Target, s.Offensive, s.Weapon1, s.Buff, s.DuraMs = actionCast, false, false, weaponAny, true, 600000
	}
	return newSkillBook([]*skillRow{
		row(1, 1, "SKILL_TEST_BASE_01", 1, 0, 0, func(s *skillRow) { s.LearnSP = 0 }),
		row(11, 10, "SKILL_TEST_CUT_A_01", 1, 257, 1, nil),
		row(12, 10, "SKILL_TEST_CUT_A_02", 2, 257, 10, nil),
		row(13, 10, "SKILL_TEST_CUT_A_03", 3, 257, 30, nil),
		row(21, 20, "SKILL_TEST_CUT_B_01", 1, 257, 5, func(s *skillRow) { s.Req[0] = [2]int64{10, 2} }), // needs group 10 at 2
		row(31, 30, "SKILL_TEST_SPEAR_01", 1, 257, 1, func(s *skillRow) { s.Weapon1 = weaponSpear }),
		row(41, 40, "SKILL_TEST_EU_01", 1, 257, 1, func(s *skillRow) { s.LearnRace = character.RaceEurope }),
		row(51, 50, "SKILL_TEST_GUARD_01", 1, 275, 3, buff),
		row(52, 50, "SKILL_TEST_GUARD_02", 2, 275, 12, buff),
		row(61, 60, "SKILL_TEST_GIGONGTA_FIRE_01", 1, 275, 1, func(s *skillRow) {
			s.Action, s.Target, s.Weapon1 = actionCast, false, weaponAny
		}),
		row(71, 70, "SKILL_TEST_PASSIVE_01", 1, 275, 1, func(s *skillRow) {
			s.Action, s.Target, s.Offensive, s.Weapon1 = actionPassive, false, false, weaponAny
		}),
		row(81, 80, "SKILL_TEST_OTHER_MASTERY_01", 1, 258, 1, nil),
	})
}

func TestABuildLearnsWhatItsLevelAndWeaponAllow(t *testing.T) {
	book, b := testBook(), builds[0]
	if b.Name != "blade and fire" {
		t.Fatalf("the first build is %q", b.Name)
	}
	ids, top := book.learnt(b, 12)
	// Group 10 up to its second row (the third asks mastery 30); group 20
	// once its prerequisite is known; the buff twice; the imbue; the passive.
	// Not the spear's, Europe's, or another mastery's.
	if want := []int64{11, 12, 21, 51, 52, 61, 71}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("learnt %v, want %v", ids, want)
	}
	if top[10].ID != 12 || top[50].ID != 52 {
		t.Errorf("highest rows: %d, %d", top[10].ID, top[50].ID)
	}
	if got := book.spent(ids); got != 10+20+10+10+20+10+10 {
		t.Errorf("skill points spent: %d", got)
	}
	if ids, _ := book.learnt(b, 4); !reflect.DeepEqual(ids, []int64{11, 51, 61, 71}) {
		t.Errorf("at level 4: %v", ids)
	}
	attacks := attackSkills(b, top)
	if len(attacks) != 2 || attacks[0].ID != 12 || attacks[1].ID != 21 || attacks[0].Reuse <= 0 {
		t.Errorf("attacks: %+v", attacks)
	}
	buffs := buffSkills(b, top)
	if len(buffs) != 2 || buffs[0].ID != 61 || buffs[1].ID != 52 {
		t.Errorf("buffs (the imbue first, then the buff): %+v", buffs)
	}
	if book.base[weaponBlade] != 1 {
		t.Errorf("the plain attack of the blade: %d", book.base[weaponBlade])
	}
}

// testItems is a small item table: blades, shields, a bow, arrows, heavy
// armour of China and of Europe, accessories, potions and scrolls.
func testItems() *huntItems {
	id := int64(100)
	var list []*huntItem
	add := func(code string, t2, family, kind, country, gender, level, stack int, f func(*huntItem)) *huntItem {
		id++
		it := &huntItem{ID: id, Code: code, T2: t2, Family: family, Kind: kind, Country: country, ReqGender: gender, MaxStack: stack}
		if level > 0 {
			it.Reqs[0] = [2]int{equipment.ReqLevelTypeCharacter, level}
		}
		if f != nil {
			f(it)
		}
		list = append(list, it)
		return it
	}
	eq, any := equipment.TypeEquipment, equipment.ReqGenderAny
	ch, eu := character.RaceChina, character.RaceEurope
	add("ITEM_CH_BLADE_01_A", eq, equipment.FamilyWeapon, weaponBlade, ch, any, 1, 1, nil)
	add("ITEM_CH_BLADE_03_A", eq, equipment.FamilyWeapon, weaponBlade, ch, any, 16, 1, nil)
	add("ITEM_CH_BLADE_03_A_RARE", eq, equipment.FamilyWeapon, weaponBlade, ch, any, 16, 1, nil) // a seal: never worn
	add("ITEM_CH_BLADE_05_A", eq, equipment.FamilyWeapon, weaponBlade, ch, any, 32, 1, nil)
	add("ITEM_CH_BLADE_01_A_DEF", eq, equipment.FamilyWeapon, weaponBlade, ch, any, 1, 1, nil) // the starting kit
	add("ITEM_CH_SHIELD_02_B", eq, equipment.FamilyShield, shieldKindCH, ch, any, 8, 1, nil)
	add("ITEM_CH_BOW_02_C", eq, equipment.FamilyWeapon, weaponBow, ch, any, 8, 1, nil)
	add("ITEM_EU_TSWORD_02_A", eq, equipment.FamilyWeapon, weaponTwoHanded, eu, any, 8, 1, nil)
	for _, piece := range []int{equipment.PieceHelm, equipment.PieceShoulderGuard, equipment.PieceMail, equipment.PiecePants,
		equipment.PieceGauntlet, equipment.PieceBoots} {
		add("ITEM_CH_M_HEAVY_02_HA_A", eq, equipment.FamilyChinaArmor, piece, ch, character.SexMan, 10, 1, nil)
		add("ITEM_CH_W_HEAVY_02_HA_A", eq, equipment.FamilyChinaArmor, piece, ch, character.SexWoman, 10, 1, nil)
		add("ITEM_CH_M_LIGHT_02_HA_A", eq, equipment.FamilyChinaProtector, piece, ch, character.SexMan, 10, 1, nil)
		// Europe's heavy armour asks the warrior's mastery, not the level.
		add("ITEM_EU_M_HEAVY_02_HA_A", eq, equipment.FamilyEuropeHeavy, piece, eu, character.SexMan, 0, 1,
			func(it *huntItem) { it.Reqs[0] = [2]int{513, 10} })
	}
	for _, piece := range []int{equipment.PieceEarring, equipment.PieceNecklace, equipment.PieceRing} {
		add("ITEM_CH_RING_02_A", eq, equipment.FamilyChinaAccessory, piece, ch, any, 5, 1, nil)
		add("ITEM_EU_RING_02_A", eq, equipment.FamilyEuropeAccessory, piece, eu, any, 5, 1, nil)
	}
	for g := 1; g <= potionGrades; g++ {
		add("ITEM_ETC_HP_POTION_0"+string(rune('0'+g)), 3, famPotion, kindHealth, 3, any, 0, 50, nil)
		add("ITEM_ETC_MP_POTION_0"+string(rune('0'+g)), 3, famPotion, kindMana, 3, any, 0, 50, nil)
	}
	add("ITEM_ETC_HP_POTION_01_EVENT", 3, famPotion, kindHealth, 3, any, 0, 50, nil)
	add("ITEM_ETC_SCROLL_RETURN_01", 3, famScroll, kindReturn, 3, any, 0, 50, nil)
	add("ITEM_ETC_AMMO_ARROW_01", 3, equipment.FamilyAmmunition, kindArrow, 3, any, 0, 250, nil)
	add("ITEM_ETC_AMMO_BOLT_01", 3, equipment.FamilyAmmunition, kindBolt, 3, any, 0, 250, nil)
	add(resurrectCode, 3, 13, 6, 3, any, 0, 50, nil)
	return newHuntItems(list)
}

func TestGearFitsTheLevelTheRaceAndTheSex(t *testing.T) {
	h := testItems()
	blade := func(level int) string {
		it := h.best(equipment.FamilyWeapon, weaponBlade, character.RaceChina, character.SexMan, level, nil)
		if it == nil {
			return ""
		}
		return it.Code
	}
	for level, want := range map[int]string{1: "ITEM_CH_BLADE_01_A", 15: "ITEM_CH_BLADE_01_A", 16: "ITEM_CH_BLADE_03_A", 31: "ITEM_CH_BLADE_03_A", 90: "ITEM_CH_BLADE_05_A"} {
		if got := blade(level); got != want {
			t.Errorf("the blade at level %d: %s, want %s", level, got, want)
		}
	}
	if it := h.best(equipment.FamilyWeapon, weaponBlade, character.RaceEurope, character.SexMan, 50, nil); it != nil {
		t.Errorf("a European got %s", it.Code)
	}
	if it := h.best(equipment.FamilyChinaArmor, equipment.PieceMail, character.RaceChina, character.SexWoman, 50, nil); it == nil || it.Code != "ITEM_CH_W_HEAVY_02_HA_A" {
		t.Errorf("a woman's mail: %+v", it)
	}
	// A mastery requirement: met by the mastery, whatever the level.
	heavy := func(masteries map[int64]int) *huntItem {
		return h.best(equipment.FamilyEuropeHeavy, equipment.PieceMail, character.RaceEurope, character.SexMan, 50, masteries)
	}
	if heavy(map[int64]int{513: 9}) != nil || heavy(map[int64]int{514: 50}) != nil {
		t.Error("heavy armour without the warrior's mastery at 10")
	}
	if heavy(map[int64]int{513: 10}) == nil {
		t.Error("no heavy armour with the warrior's mastery at 10")
	}
	for level, want := range map[int]int{1: 1, 20: 1, 21: 2, 40: 2, 41: 3, 80: 4, 81: 5, 130: 5} {
		if got := potionGrade(level); got != want {
			t.Errorf("potion grade at %d: %d, want %d", level, got, want)
		}
	}
}

func kitOf(t *testing.T, h *huntItems, name string, sex, level, potions int) (map[equipment.Slot]wornRow, []bagRow) {
	t.Helper()
	for _, b := range builds {
		if b.Name == name {
			worn, bag := h.kit(2, 0, b, sex, level, potions)
			out := map[equipment.Slot]wornRow{}
			for _, w := range worn {
				if _, twice := out[w.Slot]; twice {
					t.Fatalf("%s: two rows in slot %d", name, w.Slot)
				}
				if w.Opt < 0 || w.Opt > 3 || w.Quantity < 1 {
					t.Fatalf("%s: %+v", name, w)
				}
				out[w.Slot] = w
			}
			return out, bag
		}
	}
	t.Fatalf("no build %q", name)
	return nil, nil
}

func TestTheKitFillsEverySlotAndTheBag(t *testing.T) {
	h := testItems()
	worn, bag := kitOf(t, h, "blade and fire", character.SexMan, 20, 120)
	// A weapon, a shield, six pieces of armour, an earring, a necklace, two rings.
	if len(worn) != 12 {
		t.Errorf("blade and fire wears %d rows, want 12: %+v", len(worn), worn)
	}
	if worn[equipment.SlotShield].Item == nil || worn[equipment.SlotShield].Item.Code != "ITEM_CH_SHIELD_02_B" {
		t.Errorf("the shield slot: %+v", worn[equipment.SlotShield])
	}
	if worn[equipment.SlotRingLeft].Item == nil || worn[equipment.SlotRingRight].Item == nil {
		t.Error("a ring is missing")
	}
	count := map[string]int{}
	for i, b := range bag {
		if b.Slot != i || b.Quantity < 1 || b.Quantity > b.Item.MaxStack {
			t.Fatalf("bag row %d: %+v", i, b)
		}
		count[b.Item.Code] += b.Quantity
	}
	if want := map[string]int{"ITEM_ETC_HP_POTION_01": 120, "ITEM_ETC_MP_POTION_01": 120, "ITEM_ETC_SCROLL_RETURN_01": 5}; !reflect.DeepEqual(count, want) {
		t.Errorf("the bag: %v", count)
	}
	if len(bag) != 3+3+1 { // 120 potions in stacks of 50, twice, and the scrolls
		t.Errorf("%d bag rows", len(bag))
	}
	// A bow: the arrows are worn in the shield's slot, and more are carried.
	worn, bag = kitOf(t, h, "bow and fire", character.SexMan, 45, 10)
	if q := worn[equipment.SlotShield]; q.Item == nil || q.Item.Code != "ITEM_ETC_AMMO_ARROW_01" || q.Quantity != 250 {
		t.Errorf("the bow's shield slot: %+v", q)
	}
	arrows, grade := 0, ""
	for _, b := range bag {
		if b.Item.Code == "ITEM_ETC_AMMO_ARROW_01" {
			arrows += b.Quantity
		}
		if strings.HasPrefix(b.Item.Code, "ITEM_ETC_HP_POTION") {
			grade = b.Item.Code
		}
	}
	if arrows != bagAmmoStacks*250 || grade != "ITEM_ETC_HP_POTION_03" {
		t.Errorf("%d arrows carried, potions %s", arrows, grade)
	}
	// The same seed and bot: the same kit.
	a, _ := h.kit(2, 7, builds[0], 0, 40, 10)
	b, _ := h.kit(2, 7, builds[0], 0, 40, 10)
	if !reflect.DeepEqual(a, b) {
		t.Error("the kit is not reproducible")
	}
}

func TestTheAutoPotionSettingIsTheStoredForm(t *testing.T) {
	// Health under 60 % on the first key, mana under 40 % on the second, a
	// second's delay.
	if got, want := autoPotion(60, 40), []byte{0x11, 0xbc, 0x12, 0xa8, 0, 0, 0x8a}; !bytes.Equal(got, want) {
		t.Errorf("autoPotion(60, 40) = % x, want % x", got, want)
	}
	if got := autoPotion(75, 40); len(got) != 7 || got[1] != 0x80|75 {
		t.Errorf("autoPotion(75, 40) = % x", got)
	}
}

func testData() *serverData {
	return &serverData{Spots: testSpots(), Default: map[int][]int64{3: {1}, character.RaceChina: {2}, character.RaceEurope: {3}},
		Bodies: map[[2]int][]uint32{
			{character.RaceChina, character.SexMan}: {5001, 5002}, {character.RaceChina, character.SexWoman}: {5011},
			{character.RaceEurope, character.SexMan}: {5021}, {character.RaceEurope, character.SexWoman}: {5031},
		}}
}

func TestThePlanIsReproducibleAndWhole(t *testing.T) {
	hc := huntConfig{perSpot: 2, potions: 100, scrolls: 10}
	plans, picker, skipped := planHunt(5, "hunta", 60, 1, 60, testData(), testBook(), testItems(), hc)
	if len(plans) != 60 || skipped != 0 || picker.Over != 0 {
		t.Fatalf("%d plans, %d skipped, %d over", len(plans), skipped, picker.Over)
	}
	races := map[int]int{}
	for i, p := range plans {
		races[p.Build.Race]++
		if p.Name != botName("hunta", i) || p.Level < 1 || p.Level > 60 || p.Spot == nil || p.Body == 0 {
			t.Fatalf("plan %d: %+v", i, p)
		}
		if p.Spot.Level < p.Level-bandBelow || p.Spot.Level > p.Level+bandAbove {
			t.Errorf("%s of level %d hunts level %d", p.Name, p.Level, p.Spot.Level)
		}
		if s, n := p.Build.stats(p.Level); s != p.Str || n != p.Int {
			t.Errorf("%s: stats %d/%d", p.Name, p.Str, p.Int)
		}
		if p.Skills[0] != 1 || len(p.Bag) == 0 || p.Health == nil || p.Mana == nil || p.Resurrect == nil {
			t.Errorf("%s: skills %v, %d bag rows", p.Name, p.Skills, len(p.Bag))
		}
		for k, b := range p.Bag {
			if b.Slot != k {
				t.Errorf("%s: bag row %d in slot %d", p.Name, k, b.Slot)
			}
		}
	}
	if races[character.RaceChina] == 0 || races[character.RaceEurope] == 0 {
		t.Errorf("races: %v", races)
	}
	again, _, _ := planHunt(5, "hunta", 60, 1, 60, testData(), testBook(), testItems(), hc)
	for i := range plans {
		a, b := plans[i], again[i]
		if a.Level != b.Level || a.Build.Name != b.Build.Name || a.Sex != b.Sex || a.Body != b.Body || a.Spot.Region != b.Spot.Region || a.Spot.Level != b.Spot.Level {
			t.Fatalf("plan %d differs on the same seed", i)
		}
	}
	// A server with no creatable body of a race makes bots of the other only.
	d := testData()
	delete(d.Bodies, [2]int{character.RaceEurope, character.SexMan})
	delete(d.Bodies, [2]int{character.RaceEurope, character.SexWoman})
	plans, _, _ = planHunt(5, "hunta", 20, 1, 60, d, testBook(), testItems(), hc)
	for _, p := range plans {
		if p.Build.Race != character.RaceChina {
			t.Fatalf("%s is of a race with no body", p.Name)
		}
	}
}

func TestTheProfileNamesTheSpotTheSkillsAndNoPassword(t *testing.T) {
	plans, _, _ := planHunt(5, "hunta", 40, 1, 60, testData(), testBook(), testItems(), huntConfig{perSpot: 2, potions: 100, scrolls: 10})
	var p *huntPlan
	for _, q := range plans {
		if q.Build.Name == "blade and fire" && q.Level >= 12 {
			p = q
		}
	}
	if p == nil {
		t.Fatal("no blade and fire bot of level 12 or more among 40")
	}
	text := p.profile("127.0.0.1:15779", "gold")
	for _, want := range []string{
		`addr = "127.0.0.1:15779"`, `user = "` + p.Name + `"`, `character = "` + p.Name + `"`,
		"[hunt]", "area = { x = ", "skills = [{ id = ", "[buffs]", "gold_only = true",
		"[potions]", "health_below = 60", "health_items = [", "mana_items = [",
		"[revive]", "at_present_point = false", "scroll = true", "scroll_items = [",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the profile lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(strings.ToLower(text), "password") {
		t.Error("the profile names a password")
	}
	low := *p
	low.Level = 10
	if !strings.Contains(low.profile("a:1", "none"), "at_present_point = true") || strings.Contains(low.profile("a:1", "none"), "[loot]") {
		t.Error("a level 10 bot revives where it lies; -loot none writes no [loot]")
	}
	mx, my := p.Spot.Minimap()
	rx, ry := p.Spot.RegionXY()
	if wantX, wantY := (ry-135)*192+int(p.Spot.X/10), (rx-92)*192+int(p.Spot.Z/10); mx != wantX || my != wantY {
		t.Errorf("minimap %d, %d, want %d, %d", mx, my, wantX, wantY)
	}
}

func TestProfilesAreWrittenAndOnlyTheSwarmsOwnAreRemoved(t *testing.T) {
	plans, _, _ := planHunt(5, "hunta", 7, 1, 60, testData(), testBook(), testItems(), huntConfig{perSpot: 2, potions: 10})
	dir := filepath.Join(t.TempDir(), "profiles")
	dirs, err := writeProfiles(dir, "hunta", "127.0.0.1:15779", "gold", plans, 3)
	if err != nil || len(dirs) != 3 {
		t.Fatal(dirs, err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "fleet*", "hunta*.toml"))
	if len(files) != 7 {
		t.Fatalf("%d profiles", len(files))
	}
	where, _ := os.ReadFile(filepath.Join(dir, whereFile))
	if n := strings.Count(string(where), "\n"); n != 7 || !strings.Contains(string(where), "hunta0000  level") {
		t.Errorf("%s: %d lines:\n%s", whereFile, n, where)
	}
	// What a fleet writes beside the profiles goes too; a stranger's file stays.
	for _, name := range []string{statsFile, fleetLog, stopFile} {
		os.WriteFile(filepath.Join(dirs[0], name), []byte("x"), 0o600)
	}
	keep := filepath.Join(dirs[1], "notes.txt")
	os.WriteFile(keep, []byte("mine"), 0o600)
	// Another prefix must not remove them.
	if err := removeProfiles(dir, "huntb"); err == nil {
		t.Error("another prefix removed the profiles")
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "fleet*", "hunta*.toml")); len(files) != 7 {
		t.Fatal("profiles were removed by another prefix")
	}
	if err := removeProfiles(dir, "hunta"); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*", "*"))
	if len(left) != 1 || left[0] != keep {
		t.Errorf("left: %v", left)
	}
	if _, err := os.Stat(filepath.Join(dir, markerFile)); !os.IsNotExist(err) {
		t.Error("the marker is still there")
	}
	// A directory that is not the swarm's (no marker) is left alone.
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "fleet00"), 0o700)
	os.WriteFile(filepath.Join(other, "fleet00", "hunta0000.toml"), []byte("x"), 0o600)
	if err := removeProfiles(other, "hunta"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, "fleet00", "hunta0000.toml")); err != nil {
		t.Error("a file in a directory without the marker was removed")
	}
}

func TestFleetLinesAreReadAndSummed(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.MkdirAll(a, 0o700)
	os.MkdirAll(b, 0o700)
	os.WriteFile(filepath.Join(a, statsFile), []byte(`{"t":10,"bots":5,"in_world":1,"kills":1}
{"t":15,"bots":5,"in_world":5,"kills":40,"deaths":2,"step_us_avg":80,"login_ms_max":30,"errors":{"refused":1}}
{"t":20,"bots":5,"in_w`), 0o600) // the last line is half written
	os.WriteFile(filepath.Join(b, statsFile), []byte(`{"t":16,"bots":3,"in_world":2,"kills":7,"step_us_avg":120,"errors":{"refused":2,"lost":1}}
`), 0o600)
	if _, ok := lastStats(filepath.Join(dir, "none")); ok {
		t.Error("a missing file gave a line")
	}
	got := fleetTotal([]string{a, b, filepath.Join(dir, "none")})
	if got.Time != 16 || got.Bots != 8 || got.InWorld != 7 || got.Kills != 47 || got.Deaths != 2 || got.StepUsAvg != 120 || got.LoginMsMax != 30 ||
		got.Errors["refused"] != 3 || got.Errors["lost"] != 1 {
		t.Errorf("total: %+v", got)
	}
}

func TestEveryTableTheHuntWritesIsCleaned(t *testing.T) {
	cleaned := map[string]bool{}
	for _, r := range cleanupRefs {
		if r.Column == "character_id" {
			cleaned[r.Table] = true
		}
	}
	for _, table := range huntTables {
		if !cleaned[table] {
			t.Errorf("%s is written by the hunt and not in cleanupRefs", table)
		}
	}
}

// TestHuntersAreSeededAndRemovedOnTheRealSchema seeds bots into the schema
// the server's stores make, seeds them again (a second `up`), and removes
// them: nothing of theirs is left and a real player's rows are untouched.
func TestHuntersAreSeededAndRemovedOnTheRealSchema(t *testing.T) {
	db := testSchemaDB(t)
	inv, err := inventory.NewSQLStoreOwned(db, nil, inventory.DefaultTable, "character_id")
	if err != nil {
		t.Fatal(err)
	}
	for _, open := range []func() error{
		func() error { _, err := account.NewSQLStore(db); return err },
		func() error { _, err := character.NewSQLStore(db); return err },
		func() error { _, err := equipment.NewSQLStore(db, inv); return err },
		func() error { _, err := skill.NewSQLStore(db); return err },
	} {
		if err := open(); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	// A real player whose name starts like a bot's, with rows in every table
	// the hunt writes.
	var realAcc, realChar int64
	db.QueryRow(`INSERT INTO accounts (username, password_hash) VALUES ('huntaway', 'x') RETURNING id`).Scan(&realAcc)
	db.QueryRow(`INSERT INTO characters (account_id, name) VALUES ($1, 'huntaway') RETURNING id`, realAcc).Scan(&realChar)
	exec(`INSERT INTO equipment_slots (character_id, slot, item_id, opt_level) VALUES ($1, 6, 9, 1)`, realChar)
	exec(`INSERT INTO inventory_slots (character_id, slot, item_id, quantity) VALUES ($1, 0, 9, 1)`, realChar)
	exec(`INSERT INTO character_skills (character_id, skill_id) VALUES ($1, 1)`, realChar)
	exec(`INSERT INTO character_skill_points (character_id, points) VALUES ($1, 77)`, realChar)
	exec(`INSERT INTO character_mastery_levels (character_id, mastery_id, level) VALUES ($1, 257, 9)`, realChar)
	realRows := func() int {
		n := 0
		for _, table := range huntTables {
			n += count(`SELECT count(*) FROM `+quoteIdent(table)+` WHERE character_id = $1`, realChar)
		}
		return n
	}

	plans, _, _ := planHunt(5, "hunta", 8, 5, 60, testData(), testBook(), testItems(), huntConfig{perSpot: 2, potions: 120, scrolls: 10})
	for _, p := range plans {
		exec(`INSERT INTO accounts (username, password_hash) VALUES ($1, 'x')`, p.Name)
	}
	// An account that is not a bot's cannot be seeded.
	stranger := *plans[0]
	stranger.Name = "huntaway"
	if _, err := seedHunter(ctx, db, "hunta", &stranger); err == nil {
		t.Fatal("a character was seeded on an account that is not a bot's")
	}
	check := func(round string) {
		for _, p := range plans {
			var id int64
			var level, maxLevel, str, intel, hp, points int
			var zone, frame, gender string
			var auto []byte
			var x, z float64
			if err := db.QueryRowContext(ctx, `SELECT id, level, max_level, str, intel, hp, stat_points, latest_zone, latest_frame, gender, auto_potion, pos_x, pos_z
				FROM characters WHERE name = $1`, p.Name).Scan(&id, &level, &maxLevel, &str, &intel, &hp, &points, &zone, &frame, &gender, &auto, &x, &z); err != nil {
				t.Fatalf("%s %s: %v", round, p.Name, err)
			}
			rx, ry := p.Spot.RegionXY()
			wx, wz := p.Spot.World()
			if level != p.Level || maxLevel != p.Level || str != p.Str || intel != p.Int || points != 0 || hp != character.MaxHPFor(p.Str, p.Level) ||
				zone != strconv.Itoa(rx)+"/"+strconv.Itoa(ry) || frame != "97/168" || gender != p.Gender() || x != wx || z != wz || !bytes.Equal(auto, autoPotion(p.drinkAt())) {
				t.Errorf("%s %s: level %d/%d str %d int %d hp %d points %d zone %s frame %s gender %s at %v, %v auto % x",
					round, p.Name, level, maxLevel, str, intel, hp, points, zone, frame, gender, x, z, auto)
			}
			if got := count(`SELECT count(*) FROM character_skills WHERE character_id = $1`, id); got != len(p.Skills) {
				t.Errorf("%s %s: %d skills, want %d", round, p.Name, got, len(p.Skills))
			}
			if got := count(`SELECT count(*) FROM equipment_slots WHERE character_id = $1`, id); got != len(p.Worn) {
				t.Errorf("%s %s: %d worn rows, want %d", round, p.Name, got, len(p.Worn))
			}
			if got := count(`SELECT count(*) FROM inventory_slots WHERE character_id = $1`, id); got != len(p.Bag) {
				t.Errorf("%s %s: %d bag rows, want %d", round, p.Name, got, len(p.Bag))
			}
			if got := count(`SELECT coalesce(sum(quantity), 0) FROM inventory_slots WHERE character_id = $1 AND item_id = $2`, id, p.Health.ID); got != 120 {
				t.Errorf("%s %s: %d health potions", round, p.Name, got)
			}
			if got := count(`SELECT count(*) FROM character_mastery_levels WHERE character_id = $1`, id); got != len(skill.DefaultMasteries(p.Build.Race)) {
				t.Errorf("%s %s: %d mastery rows", round, p.Name, got)
			}
			if got := count(`SELECT coalesce(sum(level), 0) FROM character_mastery_levels WHERE character_id = $1`, id); got != sumOf(p.Masteries) {
				t.Errorf("%s %s: %d mastery levels, want %d", round, p.Name, got, sumOf(p.Masteries))
			}
			if got := count(`SELECT points FROM character_skill_points WHERE character_id = $1`, id); got != 0 {
				t.Errorf("%s %s: %d skill points left", round, p.Name, got)
			}
		}
		if got := count(`SELECT count(*) FROM characters`); got != len(plans)+1 {
			t.Errorf("%s: %d characters", round, got)
		}
	}
	for _, round := range []string{"first", "second"} {
		for _, p := range plans {
			if _, err := seedHunter(ctx, db, "hunta", p); err != nil {
				t.Fatalf("%s: %v", round, err)
			}
		}
		check(round)
		// What a session leaves between two runs is put right by the next.
		exec(`UPDATE characters SET level = 99, exp = 5, stat_points = 9 WHERE name = $1`, plans[0].Name)
		exec(`DELETE FROM inventory_slots WHERE character_id = (SELECT id FROM characters WHERE name = $1)`, plans[0].Name)
	}
	if got := realRows(); got != 5 {
		t.Fatalf("the real player has %d rows after the seeding, want 5", got)
	}
	if _, err := cleanup(ctx, db, "hunta"); err != nil {
		t.Fatal(err)
	}
	if got := count(`SELECT count(*) FROM characters`); got != 1 {
		t.Errorf("%d characters after the cleanup", got)
	}
	if got := count(`SELECT count(*) FROM accounts`); got != 1 {
		t.Errorf("%d accounts after the cleanup", got)
	}
	for _, table := range huntTables {
		if got := count(`SELECT count(*) FROM ` + quoteIdent(table)); got != 1 {
			t.Errorf("%s holds %d rows after the cleanup, want the real player's one", table, got)
		}
	}
	if got := realRows(); got != 5 {
		t.Errorf("the real player has %d rows after the cleanup, want 5", got)
	}
}

func sumOf(m map[int64]int) (n int) {
	for _, v := range m {
		n += v
	}
	return n
}
