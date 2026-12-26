// Package leveldrop is the loot every monster gives by its level: gold,
// equipment, potions, cures, arrows and bolts, scrolls, elixirs, stones and
// tablets, and what a unique adds (round 1027). It is the part of a kill that
// is not written against the monster itself: refdata.MonsterDrop is that one.
//
// READ, SR_GameServer.exe: GObjPC::FUN_007245c0 (the kill), FUN_00726a70 (one
// class draw), FUN_007244f0 (the class table), FUN_00724120 (the item),
// FUN_00724400 (the plus), FUN_00724330 / FUN_00726900 (the gold),
// FUN_00725990 (a monster's own rules), FUN_00726020 (a unique's extra),
// FUN_00725600 / FUN_00725720 (its equipment). docs/protocol/level_drops.md.
//
// The tables are server data and are not in this repository: an operator
// brings them (LoadDir). Without them nothing here runs.
package leveldrop

import (
	"math"
	"sort"
	"strings"
)

// Rand is the roll's source. Intn must be safe for concurrent use.
type Rand interface{ Intn(n int) int }

// Class is a drop class: one probability table and one set of item lists.
type Class int

// The classes, in the server's own numbering (FUN_00723980's 22 lists; the
// class tables' slots). 7 has no probability table: nothing of it drops.
const (
	Equip Class = iota
	RareEquip
	Recover
	Cure
	Ammo
	Scroll
	Reinforce
	classUnused
	MagicStone
	AttrStone
	Tablet
	numClasses
)

// classNames are the names dropclass.csv uses.
var classNames = map[string]Class{
	"equip": Equip, "rareequip": RareEquip, "recover": Recover, "cure": Cure, "ammo": Ammo,
	"scroll": Scroll, "reinforce": Reinforce, "magicstone": MagicStone, "attrstone": AttrStone, "tablet": Tablet,
}

// groupCount is how many item lists a class has per country (READ).
var groupCount = [numClasses]int{36, 36, 7, 14, 6, 3, 2, 12, 12, 12, 12}

// The rules a monster can carry, by their group number (FUN_00725990's
// switch and the lookups in FUN_007245c0, FUN_00726900 and FUN_00726a70).
const (
	RuleEquip     = 0  // P1..P2 pieces; a row with Command 4 adds an option
	RuleRare      = 1  // P1: rare gear 1 in P1; P2: divides the class draw
	RuleReinforce = 6  // P1..P2 elixirs
	RuleTablet    = 10 // P1..P2 tablets of its level
	RuleGold      = 11 // P1: gold times; P2: rounds
	RuleDraws     = 12 // P1: tries per draw; P2: rounds
	RuleReturn    = 14 // P1..P2 return scrolls
	numRules      = 16
)

// Item is what the roll reads off a reference item.
type Item struct {
	ID       int64
	Code     string
	TypeID1  int
	TypeID2  int
	TypeID3  int
	TypeID4  int
	Country  int // 0 China, 1 Europe, 3 every one
	Rarity   int // 2 a Seal item
	Class    int // ItemClass: three to a degree
	ReqLevel int
}

// IsEquip is TypeID 3/1.
func (it *Item) IsEquip() bool { return it.TypeID1 == 3 && it.TypeID2 == 1 }

// IsAccessory is an earring, necklace or ring.
func (it *Item) IsAccessory() bool { return it.IsEquip() && (it.TypeID3 == 5 || it.TypeID3 == 12) }

// classOf is the class an item is listed under (FUN_0051a050's tests), or
// false for one no class takes.
func classOf(it *Item) (Class, bool) {
	if it.IsEquip() {
		if it.Rarity == 2 {
			return RareEquip, true
		}
		return Equip, true
	}
	if it.TypeID1 != 3 || it.TypeID2 != 3 {
		return 0, false
	}
	switch it.TypeID3 {
	case 1:
		return Recover, true
	case 2:
		return Cure, true
	case 3:
		return Scroll, true
	case 4:
		return Ammo, true
	case 10:
		return Reinforce, true
	case 11:
		switch it.TypeID4 {
		case 1, 7:
			return MagicStone, true
		case 2:
			return AttrStone, true
		case 3:
			return Tablet, true
		}
		return classUnused, true
	}
	return 0, false
}

type assigned struct {
	item     *Item
	absolute int
	count    int
	total    int // the running weight up to and with this one
}

// list is one group's items for one country.
type list struct {
	items []assigned
	total int
}

// pick is a weighted draw (FUN_0072e140): the first item whose running
// weight reaches rand % total.
func (l *list) pick(r Rand) *assigned {
	if l.total <= 0 || len(l.items) == 0 {
		return nil
	}
	n := r.Intn(l.total)
	i := sort.Search(len(l.items), func(i int) bool { return l.items[i].total >= n })
	if i == len(l.items) {
		i--
	}
	return &l.items[i]
}

// pickLike is an even draw among the items of another's kind (FUN_0072e040).
func (l *list) pickLike(r Rand, like *Item) *assigned {
	var same []int
	for i := range l.items {
		if it := l.items[i].item; it.TypeID3 == like.TypeID3 && it.TypeID4 == like.TypeID4 {
			same = append(same, i)
		}
	}
	if len(same) == 0 {
		return nil
	}
	return &l.items[same[r.Intn(len(same))]]
}

type gold struct {
	percent  int
	min, max int64
}

type threshold struct {
	upTo  int // the running probability, per million
	group int
}

type rule struct {
	rarity, command, group int
	p                      [5]int
	option                 string // a Command 4 row's option
}

// Tables is a loaded set. It is read only once built.
type Tables struct {
	gold    map[int]gold
	plus    []threshold // group is the plus
	classes [numClasses]map[int][]threshold
	lists   [numClasses][3][]list
	rules   map[string][]rule
	elixirs []*Item
	scroll  *Item
	options map[int64][]Option
	merits  map[int][]merit

	// Items is how many items the lists hold, Unknown the names no
	// reference item has, Unclassed the ones no class takes.
	Items, Unknown, Unclassed int
}

// Monster is what the roll reads off the dead monster.
type Monster struct {
	Code    string
	Level   int
	Rarity  int
	Party   bool
	Country int
}

// Drop is one stack. A gold pile has Gold set and no item.
type Drop struct {
	Item  *Item
	Count int
	Gold  bool
	Plus  int
	// Options are named options added on top of the rolled ones (a unique's
	// not-repairable).
	Options []string
	// Built is whatever the Roller made of the piece; nil for one the caller
	// still has to roll.
	Built any
}

// Roller makes a unique's own piece as it is drawn, so that one that rolls no
// blue options is thrown away where the server throws it away: it answers
// whether the piece is kept, and leaves in Options the named ones that went on.
type Roller func(d *Drop) bool

// perMillion is the server's (rand << 15 | rand) % 1,000,000.
func perMillion(r Rand) int { return r.Intn(1000000) }

// between is min..max, even.
func between(r Rand, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return lo + r.Intn(hi-lo+1)
}

func (t *Tables) ruleOf(m Monster, group int) *rule {
	rs := t.rules[strings.ToUpper(m.Code)]
	for i := range rs {
		if rs[i].group == group && rs[i].rarity == m.Rarity {
			return &rs[i]
		}
	}
	return nil
}

func (t *Tables) hasRules(m Monster) bool {
	for _, r := range t.rules[strings.ToUpper(m.Code)] {
		if r.rarity == m.Rarity {
			return true
		}
	}
	return false
}

// Limits is how many stacks a kill may leave and how many rounds it draws
// (FUN_007245c0's switch on the rarity).
func Limits(m Monster) (stacks, rounds int) {
	switch m.Rarity {
	case 1:
		return 9, 2
	case 3:
		if strings.EqualFold(m.Code, "MOB_RM_ROC") {
			return 250, 10
		}
		return 60, 10
	case 4:
		return 30, 5
	case 5:
		return 60, 60
	case 6:
		return 20, 4
	case 7:
		return 30, 8
	case 8:
		return 60, 10
	}
	return 8, 1
}

// Extra is what a unique, or a monster with rules of its own, drops before
// anything else. It is not held to the stack limit (READ).
func (t *Tables) Extra(m Monster, r Rand, build Roller) []Drop {
	if t.hasRules(m) {
		return t.byRules(m, r, build)
	}
	if m.Rarity == 3 || m.Rarity == 8 {
		return t.unique(m, r, build)
	}
	return nil
}

// Rounds is the by-level loot, on top of the `have` stacks the kill already
// has. itemRate scales the class draws, goldRate the piles.
func (t *Tables) Rounds(m Monster, have int, itemRate, goldRate float64, r Rand) []Drop {
	limit, rounds := Limits(m)
	if ru := t.ruleOf(m, RuleGold); ru != nil {
		rounds = ru.p[1]
	} else if ru := t.ruleOf(m, RuleDraws); ru != nil {
		rounds = ru.p[1]
	}
	var out []Drop
	add := func(d *Drop) {
		if d != nil {
			out = append(out, *d)
		}
	}
	for n := 0; n < rounds; n++ {
		for slot := 0; slot < 8; slot++ {
			if have+len(out) >= limit {
				return out
			}
			switch slot {
			case 0:
				add(t.goldPile(m, goldRate, r))
			case 1:
				add(t.draw(m, Equip, itemRate, r))
			case 2:
				add(t.draw(m, Recover, itemRate, r))
			case 3:
				add(t.draw(m, Cure, itemRate, r))
			case 4:
				add(t.draw(m, Reinforce, itemRate, r))
			case 5:
				add(t.draw(m, Tablet, itemRate, r))
			case 6:
				add(t.draw(m, Ammo+Class(r.Intn(2)), itemRate, r))
			case 7:
				add(t.draw(m, MagicStone+Class(r.Intn(2)), itemRate, r))
			}
		}
	}
	return out
}

func (t *Tables) goldPile(m Monster, rate float64, r Rand) *Drop {
	g, ok := t.gold[m.Level]
	if !ok || r.Intn(101) > g.percent {
		return nil
	}
	// The span is scaled by rand / 32767 and cut (READ).
	amount := g.min + int64(float64(g.max-g.min)*float64(r.Intn(32768))/32767)
	if amount <= 0 {
		return nil
	}
	if m.Party {
		amount *= 9
	}
	if m.Rarity == 7 {
		amount *= 4
	}
	if t.hasRules(m) {
		if ru := t.ruleOf(m, RuleGold); ru != nil {
			amount *= int64(ru.p[0])
		}
	} else if m.Rarity == 3 || m.Rarity == 8 {
		amount *= 30
	} else if m.Rarity == 4 {
		amount *= 4
	}
	amount = int64(math.Round(float64(amount) * rate))
	if amount <= 0 {
		return nil
	}
	return &Drop{Gold: true, Count: int(min(amount, math.MaxInt32))}
}

// draw is one class draw (FUN_00726a70): up to `tries` tries, the first that
// gives an item ends it.
func (t *Tables) draw(m Monster, c Class, rate float64, r Rand) *Drop {
	tries, party := 1, 1
	if m.Party {
		tries, party = 9, 9
	}
	divide := 1
	if !t.hasRules(m) {
		switch m.Rarity {
		case 3:
			if strings.EqualFold(m.Code, "MOB_TQ_WHITESNAKE") {
				tries *= 60
			} else {
				tries *= 30
			}
		case 4:
			tries = 4 * party
		case 8:
			tries = 30 * party
		}
		if c == Equip && r.Intn(1000) == 1 {
			c = RareEquip
		}
	} else {
		if ru := t.ruleOf(m, RuleDraws); ru != nil {
			tries = party * ru.p[0]
		}
		odds := 1000
		if ru := t.ruleOf(m, RuleRare); ru != nil {
			odds, divide = max(1, ru.p[0]), max(1, ru.p[1])
		}
		// `rand % P1 == 1`: with a P1 of 1 it never is (READ).
		if c == Equip && r.Intn(odds) == 1 {
			c = RareEquip
		}
	}
	for ; tries > 0; tries-- {
		group := t.group(c, m.Level, rate, divide, r)
		if group < 0 {
			continue
		}
		a := t.item(c, m.Country, group, m.Level, c <= RareEquip, r)
		if a == nil {
			continue
		}
		if !a.item.IsEquip() {
			return &Drop{Item: a.item, Count: a.count}
		}
		plus := t.rollPlus(r)
		if plus > maxPlus(a.item.Class) {
			continue
		}
		return &Drop{Item: a.item, Count: 1, Plus: plus}
	}
	return nil
}

// maxPlus is the table FUN_00723c00 fills: 8 for the first 23 item classes,
// 0 past them.
func maxPlus(itemClass int) int {
	if itemClass >= 1 && itemClass <= 23 {
		return 8
	}
	return 0
}

// group is FUN_007244f0: which of the class's item lists, -1 for none.
func (t *Tables) group(c Class, level int, rate float64, divide int, r Rand) int {
	table := t.classes[c][level]
	if len(table) == 0 || rate <= 0 {
		return -1
	}
	n := perMillion(r) % max(1, 1000000/max(1, divide))
	if rate != 1 {
		n = int(float64(n) / rate)
	}
	for _, g := range table {
		if g.upTo >= n {
			return g.group
		}
	}
	return -1
}

// rollPlus is FUN_00724400: a drop's plus, 0 to 7.
func (t *Tables) rollPlus(r Rand) int {
	n := perMillion(r)
	for _, p := range t.plus {
		if n <= p.upTo {
			return min(max(p.group, 0), 7)
		}
	}
	return 0
}

// item is FUN_00724120. An empty equipment group steps down to the nearest
// lower one that has items (rare gear three at a time, a degree's worth), and
// a piece above maxLevel is swapped for one of its own kind further down.
func (t *Tables) item(c Class, country, group, maxLevel int, stepDown bool, r Rand) *assigned {
	if country == 3 {
		country = r.Intn(2)
	}
	if country < 0 || country > 2 {
		return nil
	}
	lists := t.lists[c][country]
	if group < 0 || group >= len(lists) {
		return nil
	}
	step := 1
	if c == RareEquip {
		step = 3
	}
	if len(lists[group].items) == 0 {
		if !stepDown {
			return nil
		}
		for group -= step; group >= 0 && len(lists[group].items) == 0; group -= step {
		}
	}
	var got *assigned
	for ; group >= 0; group -= step {
		if len(lists[group].items) == 0 {
			continue
		}
		if got == nil {
			got = lists[group].pick(r)
		} else {
			got = lists[group].pickLike(r, got.item)
		}
		if got == nil {
			return nil
		}
		if !got.item.IsEquip() || got.item.ReqLevel <= maxLevel {
			break
		}
	}
	if got == nil || r.Intn(100) > got.absolute {
		return nil
	}
	return got
}

// levelBands are FUN_00723c00's steps: a unique's own gear comes from the
// first band that reaches its level, one list up from the band's number.
var levelBands = [...]int{1, 3, 5, 8, 10, 13, 16, 18, 21, 24, 26, 29, 32, 35, 38, 42, 45, 48, 52, 56, 60, 64, 68, 72,
	76, 80, 85, 90, 94, 99, 104, 109, 114, 120, 127, 134, 141, 148, 156, 164, 173, 183}

// gear is one of a unique's own pieces (FUN_00725600): +1 to +5, the lower of
// two throws. An accessory is refused (accessory true).
func (t *Tables) gear(m Monster, r Rand, options []string, build Roller) (d *Drop, accessory bool) {
	band := sort.SearchInts(levelBands[:], m.Level)
	if band == len(levelBands) {
		return nil, false
	}
	a := t.item(Equip, m.Country, band+1, m.Level, true, r)
	if a == nil {
		return nil, false
	}
	if a.item.IsAccessory() {
		return nil, true
	}
	d = &Drop{Item: a.item, Count: 1, Plus: min(r.Intn(5), r.Intn(5)) + 1, Options: options}
	if build != nil && !build(d) {
		return nil, false
	}
	return d, false
}

// NotRepairable is the option a unique's own gear carries.
const NotRepairable = "MATTR_NOT_REPARABLE"

// unique is FUN_00726020.
func (t *Tables) unique(m Monster, r Rand, build Roller) []Drop {
	is := func(code string) bool { return strings.EqualFold(m.Code, code) }
	sub := m.Rarity == 8
	var out []Drop
	n := between(r, 5, 8)
	if sub {
		n = between(r, 1, 2)
	} else if is("MOB_RM_ROC") {
		n = between(r, 50, 80)
	}
	redraws := 0
	for i := 0; i < n; i++ {
		d, accessory := t.gear(m, r, []string{NotRepairable}, build)
		if d != nil {
			out = append(out, *d)
		} else if accessory && redraws < 1000 {
			// An accessory does not count (READ). Capped (OURS): lists of
			// nothing but accessories would never end.
			redraws++
			i--
		}
	}
	n = r.Intn(3)
	switch {
	case is("MOB_TK_BONELORD"):
		n = r.Intn(2)
	case is("MOB_TQ_WHITESNAKE"):
		n = between(r, 1, 3)
	case is("MOB_RM_ROC"):
		n = between(r, 10, 20)
	case sub:
		n = 0
	}
	for ; n > 0; n-- {
		if d, _ := t.gear(m, r, nil, build); d != nil {
			out = append(out, *d)
		}
	}
	n = r.Intn(3)
	switch {
	case is("MOB_TQ_WHITESNAKE"):
		n = between(r, 1, 3)
	case is("MOB_RM_ROC"):
		n = between(r, 50, 100)
	case sub:
		n = between(r, 1, 2)
	}
	out = append(out, t.someElixirs(n, r)...)
	n = between(r, 10, 20)
	switch {
	case sub:
		n = 0
	case is("MOB_RM_ROC"):
		n = between(r, 100, 150)
	}
	return append(out, t.scrolls(n)...)
}

func (t *Tables) someElixirs(n int, r Rand) []Drop {
	var out []Drop
	for ; n > 0 && len(t.elixirs) > 0; n-- {
		if it := t.elixirs[r.Intn(len(t.elixirs))]; it != nil {
			out = append(out, Drop{Item: it, Count: 1})
		}
	}
	return out
}

func (t *Tables) scrolls(n int) []Drop {
	var out []Drop
	for ; n > 0 && t.scroll != nil; n-- {
		out = append(out, Drop{Item: t.scroll, Count: 1})
	}
	return out
}

// byRules is FUN_00725990 over the groups a monster has a rule in.
func (t *Tables) byRules(m Monster, r Rand, build Roller) []Drop {
	var out []Drop
	count := func(ru *rule) int { return between(r, ru.p[0], ru.p[1]) }
	if ru := t.ruleOf(m, RuleEquip); ru != nil {
		for n := count(ru); n > 0; n-- {
			var options []string
			// The option rows are read whatever their rarity (READ).
			for _, o := range t.rules[strings.ToUpper(m.Code)] {
				if o.group == RuleEquip && o.command == 4 && o.option != "" && r.Intn(101) < o.p[1] {
					options = append(options, o.option)
				}
			}
			d, _ := t.gear(m, r, options, build)
			if d == nil {
				continue
			}
			// A level 8 rarity's piece without the option is not kept.
			if m.Rarity == 8 && !hasOption(d.Options, NotRepairable) {
				continue
			}
			out = append(out, *d)
		}
	}
	if ru := t.ruleOf(m, RuleReinforce); ru != nil {
		out = append(out, t.someElixirs(count(ru), r)...)
	}
	if ru := t.ruleOf(m, RuleTablet); ru != nil {
		for n := count(ru); n > 0; n-- {
			group := t.group(Tablet, m.Level, 1000000, 1, r)
			if group < 0 {
				continue
			}
			a := t.item(Tablet, m.Country, group, m.Level, false, r)
			if a == nil {
				break
			}
			out = append(out, Drop{Item: a.item, Count: 1})
		}
	}
	if ru := t.ruleOf(m, RuleReturn); ru != nil && m.Rarity != 8 {
		out = append(out, t.scrolls(count(ru))...)
	}
	return out
}

func hasOption(options []string, name string) bool {
	for _, o := range options {
		if strings.EqualFold(o, name) {
			return true
		}
	}
	return false
}
