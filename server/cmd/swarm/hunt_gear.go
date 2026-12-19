package main

// A hunting bot's gear and bag, picked from the database's items table for
// its build and level: the weapon the build holds, a shield or ammunition
// with it, the six armour pieces of the build's family, the four accessory
// slots, and a bag of potions, return scrolls and spare ammunition.
//
// READ: an item's slot is equipment.SlotFor's; ammunition is worn in the
// shield slot and nowhere else (equipment/rules.go, FamilyAmmunition); a
// ring goes in either ring slot (equipment.SlotAccepts). A row's ReqLevel1
// with ReqLevelType1 1 is the character level it asks for.
//
// OURS: an ordinary row (no seal) of the highest required level the bot
// has reached, a small plus, the potion grade for a level, and how much of
// everything goes in the bag.

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"regexp"
	"sort"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

// huntItem is one row of the items table a hunting bot can wear or carry.
type huntItem struct {
	ID        int64
	Code      string
	T2        int // TypeID2
	Family    int // TypeID3
	Kind      int // TypeID4
	Country   int
	ReqGender int
	// ReqLevel is the highest level any of the row's requirements names.
	ReqLevel int
	// Reqs are the row's ReqLevelType1..4 and ReqLevel1..4: type 1 asks the
	// character's level, a mastery id (513..518) that mastery's level.
	Reqs     [4][2]int
	MaxStack int
}

// fits reports whether a character of the level with the masteries meets
// the row's level requirements, as the server reads them
// (equipment.CheckRequirements): every character-level requirement, and one
// of its mastery requirements when it has any.
func (it *huntItem) fits(level int, masteries map[int64]int) bool {
	asked, met := false, false
	for _, r := range it.Reqs {
		switch {
		case r[0] == equipment.ReqLevelTypeCharacter:
			if level < r[1] {
				return false
			}
		case r[0] > equipment.ReqLevelTypeCharacter:
			asked = true
			met = met || masteries[int64(r[0])] >= r[1]
		}
	}
	return !asked || met
}

// Expendable type ids (itemdata's TypeID3/TypeID4 under TypeID2 3), READ in
// oBot's and the server's item handling: 1/1 a health potion, 1/2 a mana
// potion, 3/1 a return scroll, 4/1 arrows, 4/2 bolts.
const (
	famPotion     = 1
	kindHealth    = 1
	kindMana      = 2
	famScroll     = 3
	kindReturn    = 1
	kindArrow     = 1
	kindBolt      = 2
	potionGrades  = 5
	levelsAGrade  = 20 // OURS: a potion grade for every twenty levels
	shieldKindCH  = 1
	shieldKindEU  = 2
	bagAmmoStacks = 2
)

// huntItems is the items table, indexed for a hunting bot's picks.
type huntItems struct {
	// worn rows by (TypeID3, TypeID4), sorted by required level then id.
	worn map[[2]int][]*huntItem
	// potions by kind (health, mana), by grade 1..5.
	potions map[int][potionGrades + 1]*huntItem
	scroll  *huntItem
	ammo    map[int]*huntItem // by kind
	// resurrect is the resurrection scroll (resurrectCode), nil when the
	// table has none.
	resurrect *huntItem
}

var (
	potionRE = regexp.MustCompile(`^ITEM_ETC_(HP|MP)_POTION_0([1-5])$`)
	// An ordinary drop: ITEM_CH_BLADE_05_B, ITEM_EU_M_HEAVY_04_CA_A.
	plainRE = regexp.MustCompile(`^ITEM_(CH|EU)_[A-Z_]+_\d{2}(_[A-Z]{2})?_[ABC]$`)
)

// loadHuntItems reads the rows a hunting bot wears or carries.
func loadHuntItems(ctx context.Context, db *sql.DB) (*huntItems, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, code_name, type_id2, type_id3, type_id4, country, req_gender, max_stack,
			req_level_type1, req_level1, req_level_type2, req_level2, req_level_type3, req_level3, req_level_type4, req_level4
		FROM items WHERE type_id1 = 3 AND ((type_id2 = 1 AND type_id3 IN (1, 2, 3, 4, 5, 6, 9, 10, 11, 12))
			OR (type_id2 = 3 AND type_id3 IN (1, 3, 4)) OR code_name = $1)`, resurrectCode)
	if err != nil {
		return nil, fmt.Errorf("reading the items table: %w", err)
	}
	defer rows.Close()
	var list []*huntItem
	for rows.Next() {
		var it huntItem
		r := &it.Reqs
		if err := rows.Scan(&it.ID, &it.Code, &it.T2, &it.Family, &it.Kind, &it.Country, &it.ReqGender, &it.MaxStack,
			&r[0][0], &r[0][1], &r[1][0], &r[1][1], &r[2][0], &r[2][1], &r[3][0], &r[3][1]); err != nil {
			return nil, err
		}
		list = append(list, &it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return newHuntItems(list), nil
}

func newHuntItems(list []*huntItem) *huntItems {
	h := &huntItems{worn: map[[2]int][]*huntItem{}, potions: map[int][potionGrades + 1]*huntItem{}, ammo: map[int]*huntItem{}}
	for _, it := range list {
		it.ReqLevel = 0
		for _, r := range it.Reqs {
			if r[0] > 0 {
				it.ReqLevel = max(it.ReqLevel, r[1])
			}
		}
		switch {
		case it.Code == resurrectCode:
			h.resurrect = it
		case it.T2 == equipment.TypeEquipment:
			// The ordinary drops only: ITEM_CH_BLADE_05_B, not a seal, an
			// event copy or the starting kit.
			if !plainRE.MatchString(it.Code) {
				continue
			}
			k := [2]int{it.Family, it.Kind}
			h.worn[k] = append(h.worn[k], it)
		case it.Family == famPotion:
			if m := potionRE.FindStringSubmatch(it.Code); m != nil {
				kind := kindHealth
				if m[1] == "MP" {
					kind = kindMana
				}
				p := h.potions[kind]
				p[int(m[2][0]-'0')] = it
				h.potions[kind] = p
			}
		case it.Family == famScroll && it.Kind == kindReturn:
			if it.Code == "ITEM_ETC_SCROLL_RETURN_01" {
				h.scroll = it
			}
		case it.Family == equipment.FamilyAmmunition:
			if it.Code == "ITEM_ETC_AMMO_ARROW_01" || it.Code == "ITEM_ETC_AMMO_BOLT_01" {
				h.ammo[it.Kind] = it
			}
		}
	}
	for _, l := range h.worn {
		sort.Slice(l, func(i, k int) bool {
			if l[i].ReqLevel != l[k].ReqLevel {
				return l[i].ReqLevel < l[k].ReqLevel
			}
			return l[i].ID < l[k].ID
		})
	}
	return h
}

// best is the row of a family and kind with the highest required level the
// character meets (fits), for its race and sex; nil when there is none.
func (h *huntItems) best(family, kind, race, sex, level int, masteries map[int64]int) *huntItem {
	var out *huntItem
	for _, it := range h.worn[[2]int{family, kind}] {
		if it.ReqLevel > level {
			break
		}
		if !it.fits(level, masteries) {
			continue
		}
		if it.Country != race && it.Country != equipment.CountryAny {
			continue
		}
		if it.ReqGender != equipment.ReqGenderAny && it.ReqGender != sex {
			continue
		}
		out = it
	}
	return out
}

// wornRow is one equipment_slots row to write.
type wornRow struct {
	Slot     equipment.Slot
	Item     *huntItem
	Opt      int
	Quantity int
}

// bagRow is one inventory_slots row to write.
type bagRow struct {
	Slot     int
	Item     *huntItem
	Quantity int
}

// potionGrade is the potion grade for a level: 1 up to level 20, 5 from 81.
func potionGrade(level int) int {
	return min(potionGrades, 1+(max(level, 1)-1)/levelsAGrade)
}

// ammoKind is the ammunition a weapon kind shoots, 0 for none.
func ammoKind(weapon int) int {
	switch weapon {
	case weaponBow:
		return kindArrow
	case weaponCrossbow:
		return kindBolt
	}
	return 0
}

// slotOf is the slot the engine puts a row in.
func slotOf(it *huntItem) (equipment.Slot, bool) {
	return equipment.SlotFor(&refdata.Item{TypeID1: equipment.TypeItem, TypeID2: it.T2, TypeID3: it.Family, TypeID4: it.Kind})
}

// kit is bot i's gear and bag for a build at a level. Deterministic in
// (seed, i) and the table. potions is how many health and how many mana
// potions go in the bag.
func (h *huntItems) kit(seed int64, i int, b build, sex, level, potions int) (worn []wornRow, bag []bagRow) {
	r := rand.New(rand.NewSource(seed*65537 + int64(i)*13 + 5))
	plus := func() int { return r.Intn(4) } // +0..+3, OURS
	ms := b.masteryLevels(level)
	wear := func(it *huntItem, slot equipment.Slot, qty int) {
		if it != nil {
			worn = append(worn, wornRow{Slot: slot, Item: it, Opt: plus(), Quantity: qty})
		}
	}
	wearOwn := func(it *huntItem) {
		if it == nil {
			return
		}
		if slot, ok := slotOf(it); ok {
			wear(it, slot, 1)
		}
	}
	wearOwn(h.best(equipment.FamilyWeapon, b.Weapon, b.Race, sex, level, ms))
	if b.Shield {
		kind := shieldKindCH
		if b.Race != 0 {
			kind = shieldKindEU
		}
		wearOwn(h.best(equipment.FamilyShield, kind, b.Race, sex, level, ms))
	}
	ammo := h.ammo[ammoKind(b.Weapon)]
	if ammo != nil {
		worn = append(worn, wornRow{Slot: equipment.SlotShield, Item: ammo, Quantity: max(ammo.MaxStack, 1)})
	}
	for _, piece := range []int{equipment.PieceHelm, equipment.PieceShoulderGuard, equipment.PieceMail,
		equipment.PiecePants, equipment.PieceGauntlet, equipment.PieceBoots} {
		wearOwn(h.best(b.Armour, piece, b.Race, sex, level, ms))
	}
	acc := equipment.FamilyChinaAccessory
	if b.Race != 0 {
		acc = equipment.FamilyEuropeAccessory
	}
	wearOwn(h.best(acc, equipment.PieceEarring, b.Race, sex, level, ms))
	wearOwn(h.best(acc, equipment.PieceNecklace, b.Race, sex, level, ms))
	if ring := h.best(acc, equipment.PieceRing, b.Race, sex, level, ms); ring != nil {
		wear(ring, equipment.SlotRingLeft, 1)
		wear(ring, equipment.SlotRingRight, 1)
	}

	slot := 0
	put := func(it *huntItem, qty int) {
		for qty > 0 && it != nil {
			n := min(qty, max(it.MaxStack, 1))
			bag = append(bag, bagRow{Slot: slot, Item: it, Quantity: n})
			slot++
			qty -= n
		}
	}
	grade := potionGrade(level)
	put(h.potions[kindHealth][grade], potions)
	put(h.potions[kindMana][grade], potions)
	put(h.scroll, 5)
	if ammo != nil {
		put(ammo, bagAmmoStacks*max(ammo.MaxStack, 1))
	}
	return worn, bag
}

// summary describes the table: what a hunting bot can be given from it.
func (h *huntItems) summary() string {
	var b strings.Builder
	n := 0
	for _, l := range h.worn {
		n += len(l)
	}
	fmt.Fprintf(&b, "%d ordinary wearable rows", n)
	for kind, name := range map[int]string{kindHealth: "health", kindMana: "mana"} {
		have := 0
		for _, p := range h.potions[kind] {
			if p != nil {
				have++
			}
		}
		fmt.Fprintf(&b, ", %d %s potion grades", have, name)
	}
	fmt.Fprintf(&b, ", return scroll %t, arrows %t, bolts %t", h.scroll != nil, h.ammo[kindArrow] != nil, h.ammo[kindBolt] != nil)
	return b.String()
}
