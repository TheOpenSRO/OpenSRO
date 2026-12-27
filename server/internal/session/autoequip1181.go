package session

// Round 1181 (OURS): auto-equip, POST /v1/characters/{name}/autoequip. The
// game dresses a character in the world in the best Seal gear it may wear,
// one piece per slot, of the kinds it already wears; docs/CONTROL_API.md,
// "Auto-equip". The original has nothing of the kind, and with no tool
// calling the route nothing happens.
//
// The rules (all OURS):
//
//   - the best is the highest degree up to the top one less below_top. The top
//     degree is the highest a plain weapon in the table has within the
//     server's level cap: 11 at cap 110, so 10 with below_top 1. Every wear rule of
//     equipment.Refusal holds (race, sex, level, masteries);
//   - the kinds follow what is worn: the family of the body armour, the
//     weapon's type. An empty body or hand takes them from the character's
//     highest mastery (autoWeapon, autoArmour);
//   - the pieces carry inventory.AutoGear as their name string. That mark is
//     what sells them for 1 gold (shop.SellTaxed) and keeps them from being
//     broken down (compoundFits), and what "upgrade" looks for;
//   - both modes leave higher degrees on. Mode "all" fills other slots and puts the character's own pieces in the
//     bag; a marked piece is replaced where it is and is gone. Mode "upgrade"
//     changes only marked pieces that have a better one;
//   - a European also gets a marked cleric rod in the bag, unless a cleric
//     rod is in its hand. Marked pieces in the bag are upgraded in place;
//   - the whole change is one transaction: without room in the bag for the
//     character's own pieces nothing changes.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/durability"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/uihook"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The weapon types auto-equip names itself (TypeID4 under 3/1/6).
const (
	autoSword     = 2
	autoSpear     = 4
	autoBow       = 6
	autoEUSword   = 7
	autoDarkstaff = 10
	autoTwoStaff  = 11
	autoCrossbow  = 12
	autoHarp      = 14
	autoClericRod = 15
)

// autoCode is a plain Seal piece's code name: the race, the piece, its
// degree and the grade letter. The event, set and model-switch rows, which
// have words of their own in it, do not match.
var autoCode = regexp.MustCompile(`^ITEM_(?:CH|EU)_(?:[MW]_)?[A-Z]+_\d\d_(?:[A-Z]{2}_)?([ABC])_RARE$`)

// autoPlain is a plain white weapon's code name: what says which level a
// degree starts at. Other weapon rows do not (MEASURED: two event rows of
// degree 12 ask for level 5).
var autoPlain = regexp.MustCompile(`^ITEM_(?:CH|EU)_[A-Z]+_\d\d_[ABC]$`)

// autoGrades are the grades' letters (READ, the code names: Star, Moon, Sun).
var autoGrades = map[string]string{"star": "A", "moon": "B", "sun": "C"}

type autoKind struct {
	family, piece int
	grade         string
}

// autoTable is the item table sorted for auto-equip: the Seal pieces by
// kind, and the plain weapons' lowest level by degree.
type autoTable struct {
	pieces map[autoKind][]*refdata.Item
	levels map[int]int
}

func newAutoTable(all []*refdata.Item) *autoTable {
	t := &autoTable{pieces: map[autoKind][]*refdata.Item{}, levels: map[int]int{}}
	for _, it := range all {
		if it == nil || it.TypeID1 != equipment.TypeItem || it.TypeID2 != equipment.TypeEquipment || it.ItemClass < 1 {
			continue
		}
		if it.TypeID3 == equipment.FamilyWeapon && it.ReqLevelType1 == 1 && it.ReqLevel1 > 0 && autoPlain.MatchString(it.CodeName) {
			d := itemDegree(it)
			if low, ok := t.levels[d]; !ok || it.ReqLevel1 < low {
				t.levels[d] = it.ReqLevel1
			}
		}
		if m := autoCode.FindStringSubmatch(it.CodeName); m != nil {
			k := autoKind{it.TypeID3, it.TypeID4, m[1]}
			t.pieces[k] = append(t.pieces[k], it)
		}
	}
	return t
}

// top is the highest degree a character at the level cap can reach (cap 0:
// no cap, the table's highest).
func (t *autoTable) top(levelCap int) int {
	top := 0
	for d, low := range t.levels {
		if (levelCap <= 0 || low <= levelCap) && d > top {
			top = d
		}
	}
	return top
}

// best is the best piece of kind k that c may wear, up to degree; nil: none.
func (t *autoTable) best(c *character.Character, k autoKind, degree int, mastery func(int) (int, bool)) *refdata.Item {
	var best *refdata.Item
	for _, it := range t.pieces[k] {
		if itemDegree(it) > degree {
			continue
		}
		slot, ok := equipment.SlotFor(it)
		if !ok || equipment.Refusal(c, it, slot, mastery) != nil {
			continue
		}
		if best == nil || it.ItemClass > best.ItemClass || it.ItemClass == best.ItemClass && it.ID < best.ID {
			best = it
		}
	}
	return best
}

// autoTables keeps the sorted table per item store: reference data does not
// change while the server runs.
var autoTables struct {
	sync.Mutex
	of ItemLookup
	t  *autoTable
}

func autoTableOf(ctx context.Context, items ItemLookup) (*autoTable, error) {
	autoTables.Lock()
	defer autoTables.Unlock()
	if autoTables.t != nil && autoTables.of == items {
		return autoTables.t, nil
	}
	l, ok := items.(interface {
		ListAll(ctx context.Context) ([]*refdata.Item, error)
	})
	if !ok {
		return nil, control.Unavailable("auto-equip (the item table cannot be listed)")
	}
	all, err := l.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	autoTables.of, autoTables.t = items, newAutoTable(all)
	return autoTables.t, nil
}

// highestMastery is the highest of levels among ids, the first one at a tie
// and when none is raised.
func highestMastery(levels map[int64]int, ids ...int64) int64 {
	best := ids[0]
	for _, id := range ids[1:] {
		if levels[id] > levels[best] {
			best = id
		}
	}
	return best
}

func autoEuropeanMastery(levels map[int64]int) int64 {
	return highestMastery(levels, 513, 514, 515, 516, 517, 518)
}

// autoWeapon is the weapon type for an empty hand (OURS).
func autoWeapon(country int, levels map[int64]int) int {
	if country == equipment.CountryEurope {
		switch autoEuropeanMastery(levels) {
		case 514:
			return autoTwoStaff
		case 515:
			return autoCrossbow
		case 516:
			return autoDarkstaff
		case 517:
			return autoHarp
		case 518:
			return autoClericRod
		}
		return autoEUSword
	}
	switch highestMastery(levels, 257, 258, 259) {
	case 258:
		return autoSpear
	case 259:
		return autoBow
	}
	return autoSword
}

// autoArmour is the armour family for a bare body (OURS). In Europe one the
// mastery may wear (READ, the item table's level types: plate 513, light 513,
// 515 and 518, robes 514 and 516 to 518).
func autoArmour(country int, levels map[int64]int) int {
	if country == equipment.CountryEurope {
		switch autoEuropeanMastery(levels) {
		case 513:
			return equipment.FamilyEuropeHeavy
		case 515:
			return equipment.FamilyEuropeLight
		}
		return equipment.FamilyEuropeRobe
	}
	switch highestMastery(levels, 257, 258, 259, 273, 274, 275, 276) {
	case 257:
		return equipment.FamilyChinaArmor
	case 258, 259:
		return equipment.FamilyChinaProtector
	}
	return equipment.FamilyChinaGarment
}

// autoVariance is every white stat at percent of its range (0..100), as the
// item window shows it: the lowest step that reads at least percent.
func autoVariance(percent int) uint64 {
	step := (percent*durability.GroupMax + 99) / 100
	var v uint64
	for k := 0; k < durability.Groups; k++ {
		v |= uint64(step) << (5 * uint(k))
	}
	return v
}

// autoWear is one slot's planned piece; nil item: the slot is emptied.
type autoWear struct {
	slot equipment.Slot
	item *refdata.Item
}

type autoPlan struct {
	wear []autoWear
	rod  *refdata.Item
}

// autoPieces are the armour slots with their piece (TypeID4).
var autoPieces = []struct {
	slot  equipment.Slot
	piece int
}{{equipment.SlotHelm, 1}, {equipment.SlotShoulderGuard, 2}, {equipment.SlotMail, 3},
	{equipment.SlotPants, 4}, {equipment.SlotGauntlet, 5}, {equipment.SlotBoots, 6}}

var autoAccessories = []struct {
	slot  equipment.Slot
	piece int
}{{equipment.SlotEarring, 1}, {equipment.SlotNecklace, 2}, {equipment.SlotRingLeft, 3}, {equipment.SlotRingRight, 3}}

type autoLoadout struct {
	c      *character.Character
	levels map[int64]int
	rows   map[equipment.Slot]*refdata.Item
	held   map[equipment.Slot]equipment.Equipped
}

func readAutoLoadout(ctx context.Context, gmd *gm.Deps, cid int64) (autoLoadout, error) {
	c, err := gmd.Chars.GetByID(ctx, cid)
	if err != nil {
		return autoLoadout{}, err
	}
	levels, err := gmd.Skills.MasteryLevels(ctx, cid)
	if err != nil {
		return autoLoadout{}, err
	}
	on, err := gmd.Equip.Get(ctx, cid)
	if err != nil {
		return autoLoadout{}, err
	}
	held := map[equipment.Slot]equipment.Equipped{}
	rows := map[equipment.Slot]*refdata.Item{}
	for _, x := range on {
		held[x.Slot] = x
		it, err := gmd.Items.GetItem(ctx, x.ItemID)
		if err != nil {
			return autoLoadout{}, fmt.Errorf("auto-equip: worn item %d: %w", x.ItemID, err)
		}
		rows[x.Slot] = it
	}

	return autoLoadout{c, levels, rows, held}, nil
}

// autoAvailable checks the final set, even if the next piece unlocks later.
// On a store error leave the button available. The grant always checks again.
func autoAvailable(ctx context.Context, gmd *gm.Deps, cid int64, policy *uihook.AutoEquip) bool {
	table, err := autoTableOf(ctx, gmd.Items)
	if err != nil {
		return true
	}
	capLevel := settings.Get().LevelCap
	degree := table.top(capLevel) - policy.BelowTop
	if degree < 1 {
		return false
	}
	load, err := readAutoLoadout(ctx, gmd, cid)
	if err != nil {
		return true
	}
	c := *load.c
	if capLevel == 0 {
		capLevel = settings.MaxLevelSetting
	}
	c.Level = capLevel
	// Keep the actual rankings for weapon and armour selection. Project
	// trained masteries to the cap for the wear requirements only.
	mastery := masteryLookup(characterCountry(&c), load.levels)
	finalMastery := func(id int) (int, bool) {
		n, ok := mastery(id)
		if n > 0 || (characterCountry(&c) == equipment.CountryEurope && int64(id) == autoEuropeanMastery(load.levels)) {
			return capLevel, true
		}
		return n, ok
	}
	grade := autoGrades[policy.Grade]
	plan := planAutoGearWithMastery(table, &c, load.rows, load.levels, grade, degree, policy.ClericRod, finalMastery)
	r := control.AutoEquipRequest{Mode: control.AutoEquipAll, Plus: policy.Plus}
	for _, p := range plan.wear {
		x := load.held[p.slot]
		if p.item != nil && (x.Creator != inventory.AutoGear || autoStale(load.rows[p.slot], p.item, x.Instance(), r)) {
			return true
		}
	}
	// The spare rod and other issued pieces in the bag also grow in place.
	peek, ok := gmd.Inv.(inventory.Peeker)
	if !ok {
		return true
	}
	bag, err := peek.Peek(ctx, cid)
	if err != nil {
		return true
	}
	needRod := plan.rod != nil
	for _, slot := range bag {
		if slot.Creator != inventory.AutoGear {
			continue
		}
		it, err := gmd.Items.GetItem(ctx, slot.ItemID)
		if err != nil || it == nil {
			return true
		}
		if it.TypeID3 == equipment.FamilyWeapon && it.TypeID4 == autoClericRod {
			needRod = false
		}
		want := table.best(&c, autoKind{it.TypeID3, it.TypeID4, grade}, degree, finalMastery)
		if want != nil && want.ItemClass >= it.ItemClass && autoStale(it, want, slot.Instance(), r) {
			return true
		}
	}
	return needRod
}

// planAutoGear is the set for c over what it wears.
func planAutoGear(t *autoTable, c *character.Character, worn map[equipment.Slot]*refdata.Item, levels map[int64]int, grade string, degree int, rod bool) autoPlan {
	return planAutoGearWithMastery(t, c, worn, levels, grade, degree, rod, masteryLookup(characterCountry(c), levels))
}

func planAutoGearWithMastery(t *autoTable, c *character.Character, worn map[equipment.Slot]*refdata.Item, levels map[int64]int, grade string, degree int, rod bool, mastery func(int) (int, bool)) autoPlan {
	var p autoPlan
	country := characterCountry(c)
	best := func(family, piece int) *refdata.Item {
		return t.best(c, autoKind{family, piece, grade}, degree, mastery)
	}
	put := func(slot equipment.Slot, family, piece int) *refdata.Item {
		it := best(family, piece)
		// A protected slot still counts toward the chosen armour family.
		// A two-handed weapon must also be allowed to clear the shield.
		higher := func(slot equipment.Slot) bool {
			old := worn[slot]
			return old != nil && old.TypeID2 == equipment.TypeEquipment && itemDegree(old) > itemDegree(it)
		}
		if it == nil {
			return nil
		}
		if slot == equipment.SlotWeapon && it.TwoHanded && (higher(slot) || higher(equipment.SlotShield)) {
			return nil
		}
		if !higher(slot) {
			p.wear = append(p.wear, autoWear{slot, it})
		}
		return it
	}

	armour := 0
	for _, slot := range []equipment.Slot{equipment.SlotMail, equipment.SlotPants, equipment.SlotHelm,
		equipment.SlotShoulderGuard, equipment.SlotGauntlet, equipment.SlotBoots} {
		if equipment.IsBodyArmour(worn[slot]) {
			armour = worn[slot].TypeID3
			break
		}
	}
	if armour == 0 {
		armour = autoArmour(country, levels)
	}
	set := func(family int) (any bool) {
		for _, a := range autoPieces {
			any = put(a.slot, family, a.piece) != nil || any
		}
		return any
	}
	// European armour asks for a mastery of its kind: a warrior still in the
	// robe it was made with may wear none of the kind it has on.
	if main := autoArmour(country, levels); !set(armour) && main != armour {
		set(main)
	}

	weapon := autoWeapon(country, levels)
	if w := worn[equipment.SlotWeapon]; w != nil {
		weapon = w.TypeID4
	}
	hand := put(equipment.SlotWeapon, equipment.FamilyWeapon, weapon)
	if hand != nil && !hand.TwoHanded {
		shield := 1
		if country == equipment.CountryEurope {
			shield = 2
		}
		put(equipment.SlotShield, equipment.FamilyShield, shield)
	} else if s := worn[equipment.SlotShield]; hand != nil && s != nil && s.TypeID2 == equipment.TypeEquipment {
		p.wear = append(p.wear, autoWear{equipment.SlotShield, nil})
	}

	accessory := equipment.FamilyChinaAccessory
	if country == equipment.CountryEurope {
		accessory = equipment.FamilyEuropeAccessory
	}
	for _, a := range autoAccessories {
		put(a.slot, accessory, a.piece)
	}
	if rod && country == equipment.CountryEurope && weapon != autoClericRod {
		p.rod = best(equipment.FamilyWeapon, autoClericRod)
	}
	return p
}

// autoInstance is the piece auto-equip gives: marked, with the plus, the
// stats and every blue option of its degree. What a player added to the
// piece it replaces -- a higher plus, a drawn model, the sockets -- stays.
func autoInstance(ctx context.Context, items ItemLookup, it *refdata.Item, r control.AutoEquipRequest, was *inventory.Instance) (inventory.Instance, error) {
	inst, ok := perfectInstance(ctx, items, it.ID, uint8(r.Plus), autoVariance(r.Stats))
	if !ok {
		return inst, fmt.Errorf("auto-equip: no instance for item %d", it.ID)
	}
	inst.Creator = inventory.AutoGear
	if was != nil && was.Creator == inventory.AutoGear {
		inst.OptLevel = max(inst.OptLevel, was.OptLevel)
		inst.Model, inst.Sockets = was.Model, was.Sockets
	}
	return inst, nil
}

// autoStale reports whether the marked piece held should become it: a better
// piece, or -- when everything is dressed again -- the same one that lost its
// plus.
func autoStale(held, it *refdata.Item, inst inventory.Instance, r control.AutoEquipRequest) bool {
	if held == nil || held.ID == it.ID {
		return r.Mode == control.AutoEquipAll && int(inst.OptLevel) < r.Plus
	}
	return r.Mode == control.AutoEquipAll || it.ItemClass > held.ItemClass
}

// autoEquip is control.Writes.AutoEquip.
func (w *ctlWrites) autoEquip(ctx context.Context, r control.AutoEquipRequest) (control.AutoEquipResult, error) {
	var out control.AutoEquipResult
	gmd := w.d.GM
	worn, canPut := gmd.Equip.(equipment.Dresser)
	mut, canMutate := gmd.Inv.(inventory.Mutator)
	if !canPut || !canMutate {
		return out, control.Unavailable("auto-equip (the stores cannot change an item in place)")
	}
	grade, ok := autoGrades[r.Grade]
	if !ok {
		return out, control.BadRequest(`grade: "star", "moon" or "sun"`)
	}
	set := settings.Get()
	if r.Plus > set.MaxPlus {
		return out, control.BadRequest(fmt.Sprintf("plus %d: the server's max_plus is %d", r.Plus, set.MaxPlus))
	}
	e, ok := controlFind(w.d.Hub, r.Character)
	if !ok {
		return out, control.NotFound("no character named " + r.Character + " is in the world")
	}
	cid := e.CharacterID
	out.Character = e.Name
	out.Account, _ = AuthenticatedUsername(e.Session)
	if w.d.Trades != nil && w.d.Trades.Busy(cid) {
		return out, control.RefusedAs("trading", e.Name+" is in a trade; its bag is held until the trade ends")
	}
	if _, _, open := stallOf(cid); open {
		return out, control.RefusedAs("stall_open", e.Name+" has a stall open; its bag is for sale")
	}
	if jobChangePending(cid) {
		return out, control.RefusedAs("suit_change", e.Name+" is changing its job suit")
	}
	table, err := autoTableOf(ctx, gmd.Items)
	if err != nil {
		return out, err
	}
	out.Degree = table.top(set.LevelCap) - r.BelowTop
	if out.Degree < 1 {
		return out, control.Unavailable("auto-equip (no degree to give: the item table has no weapons, or below_top is too high)")
	}

	type changed struct {
		slot     equipment.Slot
		was, now int64
	}
	var slots []changed
	var bag bool
	runner := txn.For(gmd.Inv, gmd.Equip)
	run := func(ctx context.Context) error {
		slots, bag, out.Worn, out.Bag = nil, false, nil, nil // a retried transaction starts over
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		load, err := readAutoLoadout(ctx, gmd, cid)
		if err != nil {
			return err
		}
		c, rows, levels, held := load.c, load.rows, load.levels, load.held
		plan := planAutoGear(table, c, rows, levels, grade, out.Degree, r.ClericRod)
		inBag, err := gmd.Inv.List(ctx, cid)
		if err != nil {
			return err
		}

		for _, p := range plan.wear {
			x, has := held[p.slot]
			marked := has && x.Creator == inventory.AutoGear
			if r.Mode == control.AutoEquipUpgrade && !marked {
				continue
			}
			if p.item == nil && r.Mode == control.AutoEquipUpgrade {
				continue
			}
			if marked && p.item != nil && !autoStale(rows[p.slot], p.item, x.Instance(), r) {
				continue
			}
			var was *inventory.Instance
			if marked {
				i := x.Instance()
				was = &i
				if err := worn.DiscardWorn(ctx, cid, p.slot); err != nil {
					return err
				}
			} else if has {
				if err := gmd.Equip.Unequip(ctx, cid, p.slot); err != nil {
					return err
				}
				bag = true
			}
			ch := changed{slot: p.slot, was: x.ItemID}
			if p.item != nil {
				// A copy of the piece from an earlier press is used up, so
				// taking a set off and pressing again makes no second one.
				if i := slices.IndexFunc(inBag, func(s inventory.Slot) bool {
					return s.ItemID == p.item.ID && s.Creator == inventory.AutoGear
				}); i >= 0 {
					s := inBag[i]
					inst, err := inventory.Take(ctx, gmd.Inv, cid, s.Index, s.Quantity, s.ItemID, s.Instance())
					if err != nil {
						return err
					}
					if was == nil {
						was = &inst
					}
					inBag, bag = slices.Delete(inBag, i, i+1), true
				}
				inst, err := autoInstance(ctx, gmd.Items, p.item, r, was)
				if err != nil {
					return err
				}
				if err := worn.PutWorn(ctx, cid, p.slot, p.item.ID, inst); err != nil {
					return err
				}
				ch.now = p.item.ID
				out.Worn = append(out.Worn, control.AutoEquipPiece{Slot: int(p.slot),
					Item: events.Item{ID: p.item.ID, Code: p.item.CodeName, Plus: int(inst.OptLevel)}})
			}
			slots = append(slots, ch)
		}

		// The marked pieces in the bag, each to the best of its kind.
		mastery := masteryLookup(characterCountry(c), levels)
		rod := false
		for _, s := range inBag {
			if s.Creator != inventory.AutoGear {
				continue
			}
			it, err := gmd.Items.GetItem(ctx, s.ItemID)
			if err != nil || it == nil {
				continue
			}
			rod = rod || it.TypeID3 == equipment.FamilyWeapon && it.TypeID4 == autoClericRod
			want := table.best(c, autoKind{it.TypeID3, it.TypeID4, grade}, out.Degree, mastery)
			if want == nil || want.ItemClass < it.ItemClass || !autoStale(it, want, s.Instance(), r) {
				continue
			}
			was := s.Instance()
			inst, err := autoInstance(ctx, gmd.Items, want, r, &was)
			if err != nil {
				return err
			}
			if err := mut.MutateItem(ctx, cid, s.Index, s.ItemID, want.ID, inst); err != nil {
				return err
			}
			bag = true
			out.Bag = append(out.Bag, events.Item{ID: want.ID, Code: want.CodeName, Plus: int(inst.OptLevel)})
		}
		if plan.rod != nil && !rod && r.Mode == control.AutoEquipAll {
			inst, err := autoInstance(ctx, gmd.Items, plan.rod, r, nil)
			if err != nil {
				return err
			}
			if err := gmd.Inv.AddItemInstance(ctx, cid, plan.rod.ID, 1, inst); err != nil {
				return err
			}
			bag = true
			out.Bag = append(out.Bag, events.Item{ID: plan.rod.ID, Code: plan.rod.CodeName, Plus: int(inst.OptLevel)})
		}
		return nil
	}
	err = settle(ctx, runner, r.Claim, runner.Run(ctx, run))
	switch {
	case errors.Is(err, txn.ErrAlreadyApplied):
		out.Duplicate, out.Worn, out.Bag = true, nil, nil
		return out, nil
	case errors.Is(err, inventory.ErrNoRoom):
		out.Worn, out.Bag = nil, nil
		return out, control.RefusedAs("no_room", e.Name+"'s bag has no room for what it wears now")
	case err != nil:
		return out, err
	}

	// The character's client and the players around it, as an equip tells
	// them (handleEquip).
	hub := w.d.Hub.For(e.Session)
	if len(slots) > 0 {
		for _, ch := range slots {
			gearSlotChanged(cid, ch.slot)
		}
		character.InvalidateBonus(cid)
		gearChanged(ctx, hub, cid)
		clampHP(ctx, gmd.Chars, cid)
		_ = sendWornList(ctx, e.Session, gmd.Equip, gmd.Items, cid)
		for _, ch := range slots {
			if ch.now == 0 {
				broadcastUnworn(hub, cid, ch.slot, ch.was)
				continue
			}
			broadcastWorn(ctx, hub, gmd.Equip, gmd.Items, cid, ch.slot)
		}
		pushOwnerStats(cid)
	}
	if bag {
		if now, err := gmd.Inv.List(ctx, cid); err == nil {
			sendToPeer(e.Session, &proto.Packet{Opcode: OpInventoryListResult,
				Data: bagListResult(ctx, gmd.Inv, cid, now, gmd.Items).Encode()})
		}
	}
	if uiCapable(e.Session) {
		uiSendMenu(e.Session, false)
	}
	return out, nil
}

// enterWorldVia is holdArrival's via at a login, not a teleport.
const enterWorldVia = "enter world"

// publishTeleported puts a finished teleport in the feed: the character's
// client has loaded the place and it stands in the world. Only for a client
// that can show the UI hook, a player's: the bots' travels would fill the
// ring.
func publishTeleported(e world.Entity, via string) {
	if via == enterWorldVia || !uiCapable(e.Session) {
		return
	}
	account, _ := AuthenticatedUsername(e.Session)
	id, _ := AuthenticatedAccountID(e.Session)
	ev := events.Event{Kind: events.KindTeleported, Code: metrics.TeleportKind(via), Character: e.Name, Account: account, AccountID: id}
	ev.Zone = e.Zone
	events.Publish(ev)
}
