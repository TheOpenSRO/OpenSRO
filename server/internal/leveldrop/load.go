package leveldrop

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// The files LoadDir reads, each with a header row naming its columns
// (docs/protocol/level_drops.md, "The files"). Rows name items and monsters by
// code name: numeric ids differ between data sets.
const (
	GoldFile   = "dropgold.csv"     // MonLevel,DropProb,GoldMin,GoldMax
	PlusFile   = "dropoptlevel.csv" // OptLevel,Prob (running)
	ClassFile  = "dropclass.csv"    // Class,MonLevel,Prob1,Prob2,...
	AssignFile = "dropassign.csv"   // CodeName,Weight,Absolute,Group,Count
	RulesFile  = "droprules.csv"    // MonsterCodeName,Rarity,Command,Group,P1..P5,Option (optional file)
	OptionFile = "dropoptions.csv"  // MagicGroup,OptionID,Value (optional file)
	MeritFile  = "alchemymerit.csv" // Group,Level,Value (optional file)
)

// The items a unique's extras name (READ, FUN_00725990 / FUN_00726020).
var elixirCodes = []string{
	"ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_WEAPON_B", "ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_SHIELD_B",
	"ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_ARMOR_B", "ITEM_ETC_ARCHEMY_REINFORCE_RECIPE_ACCESSARY_B",
}

const returnScrollCode = "ITEM_ETC_SCROLL_RETURN_02"

// Lookup finds a reference item by code name, nil for none.
type Lookup func(ctx context.Context, code string) (*Item, error)

// LoadDir reads the tables from dir.
func LoadDir(ctx context.Context, dir string, find Lookup) (*Tables, error) {
	t := &Tables{gold: map[int]gold{}, rules: map[string][]rule{}, options: map[int64][]Option{}}
	for c := range t.classes {
		t.classes[c] = map[int][]threshold{}
		for country := range t.lists[c] {
			t.lists[c][country] = make([]list, groupCount[c])
		}
	}
	for _, f := range []struct {
		name     string
		required int // the columns every row must have
		optional bool
		row      func(row) error
	}{
		{GoldFile, 4, false, t.addGold},
		{PlusFile, 2, false, t.addPlus},
		{ClassFile, 3, false, t.addClass},
		{AssignFile, 5, false, func(r row) error { return t.addItem(ctx, r, find) }},
		{RulesFile, 9, true, t.addRule},
		{OptionFile, 3, true, t.addOption},
		{MeritFile, 3, true, t.addMerit},
	} {
		if err := readFile(filepath.Join(dir, f.name), f.required, f.row); err != nil {
			if f.optional && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("leveldrop: %w", err)
		}
	}
	for _, code := range elixirCodes {
		it, err := find(ctx, code)
		if err != nil {
			return nil, fmt.Errorf("leveldrop: %s: %w", code, err)
		}
		t.elixirs = append(t.elixirs, it) // nil: that draw gives nothing
	}
	it, err := find(ctx, returnScrollCode)
	if err != nil {
		return nil, fmt.Errorf("leveldrop: %s: %w", returnScrollCode, err)
	}
	t.scroll = it
	return t, nil
}

// row is one CSV row; its readers keep the first error.
type row struct {
	f   []string
	err *error
}

func (r row) str(i int) string {
	if i >= len(r.f) {
		return ""
	}
	return strings.TrimSpace(r.f[i])
}

func (r row) num(i int) float64 {
	s := r.str(i)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	// The bounds also refuse NaN and the infinities.
	if err != nil || !(v >= -1e12 && v <= 1e12) {
		if *r.err == nil {
			*r.err = fmt.Errorf("column %d: bad number %q", i+1, s)
		}
		return 0
	}
	return v
}

func (r row) int(i int) int { return int(r.num(i)) }

// prob is a chance, 0 to 1.
func (r row) prob(i int) float64 {
	v := r.num(i)
	if v < 0 || v > 1 {
		if *r.err == nil {
			*r.err = fmt.Errorf("column %d: %v is not a chance from 0 to 1", i+1, v)
		}
		return 0
	}
	return v
}

func readFile(path string, required int, add func(row) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	cr := csv.NewReader(f)
	cr.FieldsPerRecord = -1
	for line := 1; ; line++ {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			if line < 3 {
				return fmt.Errorf("%s: no rows", filepath.Base(path))
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		if line == 1 {
			continue // the header
		}
		if len(rec) < required {
			return fmt.Errorf("%s line %d: %d columns, want %d", filepath.Base(path), line, len(rec), required)
		}
		var bad error
		err = add(row{f: rec, err: &bad})
		if bad != nil {
			err = bad
		}
		if err != nil {
			return fmt.Errorf("%s line %d: %w", filepath.Base(path), line, err)
		}
	}
}

func (t *Tables) addGold(r row) error {
	g := gold{percent: int(r.prob(1)*100 + 1e-6), min: int64(r.num(2)), max: int64(r.num(3))}
	if g.min < 0 || g.max < g.min {
		return fmt.Errorf("gold %d to %d", g.min, g.max)
	}
	t.gold[r.int(0)] = g
	return nil
}

func (t *Tables) addPlus(r row) error {
	th := threshold{upTo: int(r.prob(1)*1e6 + 1e-6), group: r.int(0)}
	if n := len(t.plus); n > 0 && (th.group <= t.plus[n-1].group || th.upTo < t.plus[n-1].upTo) {
		return errors.New("the plus levels and their running chances must rise")
	}
	t.plus = append(t.plus, th)
	return nil
}

// addClass is one level of a class table (FUN_00496360): the chances above
// 0.000001 are summed, and the running total is each group's threshold.
func (t *Tables) addClass(r row) error {
	c, ok := classNames[strings.ToLower(r.str(0))]
	if !ok {
		return fmt.Errorf("unknown class %q", r.str(0))
	}
	level := r.int(1)
	var sum float64
	var out []threshold
	for i := 2; i < len(r.f); i++ {
		p := r.prob(i)
		if p <= 0.000001 {
			continue
		}
		if i-2 >= groupCount[c] {
			return fmt.Errorf("class %s has %d groups, not %d", r.str(0), groupCount[c], i-1)
		}
		sum += p
		out = append(out, threshold{upTo: int(sum*1e6 + 1e-6), group: i - 2})
	}
	t.classes[c][level] = out
	return nil
}

// addItem lists an item under its class (FUN_0051a050): Group is counted from
// 1, and a negative one is the item's own ItemClass. An item of every country
// (3) goes on all three lists. One this server does not have, or that no class
// takes, is counted and left out.
func (t *Tables) addItem(ctx context.Context, r row, find Lookup) error {
	it, err := find(ctx, r.str(0))
	if err != nil {
		return err
	}
	if it == nil {
		t.Unknown++
		return nil
	}
	c, ok := classOf(it)
	group := r.int(3)
	if group < 0 {
		group = it.Class
	}
	if !ok || group < 1 || group > groupCount[c] || it.Country < 0 || it.Country > 3 {
		t.Unclassed++
		return nil
	}
	weight := r.int(1)
	if weight < 0 {
		return fmt.Errorf("weight %d", weight)
	}
	t.Items++
	if weight == 0 {
		return nil
	}
	for country := 0; country < 3; country++ {
		if it.Country != 3 && it.Country != country {
			continue
		}
		l := &t.lists[c][country][group-1]
		l.total += weight
		l.items = append(l.items, assigned{item: it, absolute: r.int(2), count: max(1, r.int(4)), total: l.total})
	}
	return nil
}

func (t *Tables) addRule(r row) error {
	ru := rule{rarity: r.int(1), command: r.int(2), group: r.int(3), option: r.str(9)}
	if r.str(0) == "" || ru.group < 0 || ru.group >= numRules {
		return fmt.Errorf("monster %q, group %d", r.str(0), ru.group)
	}
	for i := range ru.p {
		if ru.p[i] = r.int(4 + i); ru.p[i] < 0 || ru.p[i] > 1000000 {
			return fmt.Errorf("P%d is %d", i+1, ru.p[i])
		}
	}
	code := strings.ToUpper(r.str(0))
	t.rules[code] = append(t.rules[code], ru)
	return nil
}

// Option is one fixed blue option of a drop group's gear: a _RefMagicOptGroup
// row. A Value of 0 is rolled.
type Option struct {
	ID    uint16
	Value uint32
}

func (t *Tables) addOption(r row) error {
	id, v := r.int(1), r.num(2)
	if id < 1 || id > 0xffff || v < 0 || v > 0xffffffff {
		return fmt.Errorf("option %d with value %v", id, v)
	}
	g := int64(r.int(0))
	t.options[g] = append(t.options[g], Option{ID: uint16(id), Value: uint32(v)})
	return nil
}

// The merit groups an equipment piece's advanced elixir is read from (READ,
// s:0x50a5b0's lookups).
const (
	meritRarity = 0
	meritPlus   = 1
	meritGrade  = 5
	meritClass  = 6
)

type merit struct {
	level int
	value float64
}

func (t *Tables) addMerit(r row) error {
	if t.merits == nil {
		t.merits = map[int][]merit{}
	}
	g := r.int(0)
	t.merits[g] = append(t.merits[g], merit{r.int(1), r.num(2)})
	sort.SliceStable(t.merits[g], func(i, j int) bool { return t.merits[g][i].level < t.merits[g][j].level })
	return nil
}

// meritOf is a group's value at a level: that level's, else the next higher
// one's, else the last.
func (t *Tables) meritOf(group, level int) float64 {
	rows := t.merits[group]
	for _, m := range rows {
		if m.level >= level {
			return m.value
		}
	}
	if len(rows) == 0 {
		return 0
	}
	return rows[len(rows)-1].value
}

// ElixirGrade is the advanced elixir a broken piece gives: 0 none, 1 the
// first grade, 2 the second. class is the piece's place in its degree, 1..3.
// The white and blue stats' merits, which the server adds too, never reach a
// whole step (MEASURED) and are left out.
func (t *Tables) ElixirGrade(rarity, class, plus int) int {
	return int(t.meritOf(meritGrade, int(t.meritOf(meritRarity, rarity)*t.meritOf(meritClass, class)+t.meritOf(meritPlus, plus))))
}

// Stone draws an attribute stone, or a magic one, from its degree's list; nil
// for an empty list.
func (t *Tables) Stone(magic bool, degree int, r Rand) *Item {
	c := AttrStone
	if magic {
		c = MagicStone
	}
	lists := t.lists[c][0]
	if degree < 1 || degree > len(lists) {
		return nil
	}
	if got := lists[degree-1].pick(r); got != nil {
		return got.item
	}
	return nil
}

// Options are a magic group's options, and whether any group was loaded.
func (t *Tables) Options(group int64) ([]Option, bool) {
	return t.options[group], len(t.options) > 0
}

// OptionGroups is how many magic groups the option file holds, for the log.
func (t *Tables) OptionGroups() int { return len(t.options) }

// Levels is how many monster levels a class table covers, for the log.
func (t *Tables) Levels() int { return len(t.classes[Equip]) }

// Rules is how many monsters carry rules of their own.
func (t *Tables) Rules() int { return len(t.rules) }
