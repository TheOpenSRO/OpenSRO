package leveldrop

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every number here is made up: the real tables are the operator's.

var testItems = func() map[string]*Item {
	m := map[string]*Item{}
	id := int64(100)
	add := func(it Item) { id++; it.ID = id; m[it.Code] = &it }
	for c := 1; c <= 30; c++ {
		add(Item{Code: fmt.Sprintf("CH_SWORD_%d", c), TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, Class: c, ReqLevel: 4 * c})
		add(Item{Code: fmt.Sprintf("EU_SWORD_%d", c), TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 7, Country: 1, Class: c, ReqLevel: 4 * c})
	}
	add(Item{Code: "CH_RING_3", TypeID1: 3, TypeID2: 1, TypeID3: 5, TypeID4: 3, Class: 3, ReqLevel: 1})
	add(Item{Code: "CH_SEAL_1", TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, Rarity: 2, Class: 1, ReqLevel: 1})
	add(Item{Code: "HP", TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, Country: 3, Class: 1})
	add(Item{Code: "MP", TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 2, Country: 3, Class: 1})
	add(Item{Code: "ARROW", TypeID1: 3, TypeID2: 3, TypeID3: 4, TypeID4: 1, Country: 3, Class: 1})
	add(Item{Code: "TABLET", TypeID1: 3, TypeID2: 3, TypeID3: 11, TypeID4: 3, Country: 3, Class: 1})
	add(Item{Code: "QUEST", TypeID1: 3, TypeID2: 3, TypeID3: 9, TypeID4: 1, Country: 3, Class: 1})
	add(Item{Code: returnScrollCode, TypeID1: 3, TypeID2: 3, TypeID3: 3, TypeID4: 1, Country: 3, Class: 2})
	for _, c := range elixirCodes {
		add(Item{Code: c, TypeID1: 3, TypeID2: 3, TypeID3: 10, TypeID4: 1, Country: 3, Class: 2})
	}
	return m
}()

func find(_ context.Context, code string) (*Item, error) { return testItems[code], nil }

type files map[string]string

func baseFiles() files {
	var assign strings.Builder
	assign.WriteString("CodeName,Weight,Absolute,Group,Count\n")
	for c := 1; c <= 30; c++ {
		fmt.Fprintf(&assign, "CH_SWORD_%d,50,100,-1,1\nEU_SWORD_%d,50,100,-1,1\n", c, c)
	}
	assign.WriteString("HP,100,100,1,1\nMP,50,100,1,1\nARROW,50,100,1,100\nCH_SEAL_1,50,100,-1,1\nNOT_AN_ITEM,1,100,1,1\nQUEST,1,100,1,1\n" +
		returnScrollCode + ",50,100,1,1\nTABLET,50,100,1,1\n")
	return files{
		GoldFile:   "MonLevel,DropProb,GoldMin,GoldMax\n20,0.5,100,200\n",
		PlusFile:   "OptLevel,Prob\n0,0.8\n1,0.9\n2,1\n",
		ClassFile:  "Class,MonLevel,Prob1,Prob2,Prob3,Prob4,Prob5\nRecover,20,0.1\nEquip,20,0,0,0,0,0.05\nAmmo,20,0.2\nTablet,20,0.03\n",
		AssignFile: assign.String(),
	}
}

func load(t *testing.T, f files) *Tables {
	t.Helper()
	tb, err := tryLoad(t, f)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func tryLoad(t *testing.T, f files) (*Tables, error) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range f {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return LoadDir(context.Background(), dir, find)
}

func near(t *testing.T, what string, got, n int, want float64) {
	t.Helper()
	sigma := math.Sqrt(want * (1 - want) / float64(n))
	if p := float64(got) / float64(n); math.Abs(p-want) > 5*sigma {
		t.Errorf("%s: %d of %d = %.5f, want %.5f (+-%.5f)", what, got, n, p, want, 5*sigma)
	}
}

const kills = 200000

func TestAnOrdinaryKillRollsEachClassOnce(t *testing.T) {
	tb := load(t, baseFiles())
	if tb.Items != 66 || tb.Unknown != 1 || tb.Unclassed != 1 {
		t.Errorf("items %d unknown %d unclassed %d, want 66, 1, 1", tb.Items, tb.Unknown, tb.Unclassed)
	}
	r := rand.New(rand.NewSource(1))
	n := map[string]int{}
	for i := 0; i < kills; i++ {
		for _, d := range tb.Rounds(Monster{Code: "MOB_A", Level: 20}, 0, 1, 1, r) {
			if d.Gold {
				n["gold"]++
				if d.Count < 100 || d.Count > 200 {
					t.Fatalf("a pile of %d", d.Count)
				}
				continue
			}
			n[d.Item.Code]++
			if d.Item.IsEquip() {
				n[fmt.Sprintf("+%d", d.Plus)]++
			}
			if d.Item.Code == "ARROW" && d.Count != 100 {
				t.Fatalf("%d arrows", d.Count)
			}
		}
	}
	near(t, "gold", n["gold"], kills, 51.0/101)
	near(t, "HP", n["HP"], kills, 0.1*2/3)
	near(t, "MP", n["MP"], kills, 0.1/3)
	near(t, "arrows: every other kill draws a scroll instead", n["ARROW"], kills, 0.2/2)
	near(t, "gear", n["CH_SWORD_5"], kills, 0.05*999/1000)
	near(t, "+0 gear", n["+0"], n["+0"]+n["+1"]+n["+2"], 0.8)
	near(t, "+2 gear", n["+2"], n["+0"]+n["+1"]+n["+2"], 0.1)
	if n["EU_SWORD_5"] != 0 {
		t.Errorf("a monster of China dropped %d European swords", n["EU_SWORD_5"])
	}
}

func TestTheItemRateScalesTheItemsAndTheGoldRateThePiles(t *testing.T) {
	tb := load(t, baseFiles())
	r := rand.New(rand.NewSource(2))
	potions, gear := 0, 0
	for i := 0; i < kills; i++ {
		for _, d := range tb.Rounds(Monster{Level: 20}, 0, 2, 10, r) {
			if d.Gold && (d.Count < 1000 || d.Count > 2000) {
				t.Fatalf("a pile of %d at a gold rate of 10", d.Count)
			}
			if !d.Gold && d.Item.TypeID3 == 1 {
				potions++
			}
			if !d.Gold && d.Item.IsEquip() {
				gear++
			}
		}
	}
	near(t, "potions at a rate of 2", potions, kills, 0.2)
	near(t, "gear at a rate of 2", gear, kills, 0.1*999/1000)
	for i := 0; i < 1000; i++ {
		if d := tb.Rounds(Monster{Level: 20}, 0, 0, 0, r); len(d) != 0 {
			t.Fatalf("rates of 0 dropped %v", d)
		}
	}
}

func TestRankAndPartyTakeMoreDraws(t *testing.T) {
	tb := load(t, baseFiles())
	r := rand.New(rand.NewSource(3))
	average := func(m Monster) (items, gold float64) {
		const n = 20000
		for i := 0; i < n; i++ {
			out := tb.Rounds(m, 0, 1, 1, r)
			if limit, _ := Limits(m); len(out) > limit {
				t.Fatalf("%+v left %d stacks, over %d", m, len(out), limit)
			}
			for _, d := range out {
				if d.Gold {
					gold += float64(d.Count) / n
				} else {
					items += 1.0 / n
				}
			}
		}
		return
	}
	i0, g0 := average(Monster{Level: 20})
	i1, _ := average(Monster{Level: 20, Rarity: 1})
	ip, gp := average(Monster{Level: 20, Party: true})
	i4, g4 := average(Monster{Level: 20, Rarity: 4})
	if math.Abs(i1/i0-2) > 0.15 {
		t.Errorf("a champion drops %.2f times the items, want 2", i1/i0)
	}
	if math.Abs(gp/g0-9) > 0.4 || ip < 4*i0 {
		t.Errorf("a party monster: %.2f times the gold (want 9), %.2f the items", gp/g0, ip/i0)
	}
	if math.Abs(g4/g0-20) > 1 || i4 < 8*i0 {
		t.Errorf("a giant: %.2f times the gold (want 4 x 5 rounds), %.2f the items", g4/g0, i4/i0)
	}
	if out := tb.Rounds(Monster{Level: 20}, 8, 1, 1, r); len(out) != 0 {
		t.Errorf("a kill already at its limit dropped %d more", len(out))
	}
}

func TestGearNeverOutranksTheMonsterAndEmptyListsStepDown(t *testing.T) {
	f := baseFiles()
	f[ClassFile] = "Class,MonLevel,Prob1,Prob2,Prob3,Prob4,Prob5,Prob6,Prob7,Prob8\nEquip,20,0,0,0,0,0,0,0,1\n"
	tb := load(t, f)
	r := rand.New(rand.NewSource(4))
	seen := 0
	for i := 0; i < 2000; i++ {
		for _, d := range tb.Rounds(Monster{Level: 20}, 0, 1, 1, r) {
			if d.Gold || d.Item.Rarity == 2 {
				continue
			}
			seen++
			if d.Item.Code != "CH_SWORD_5" { // list 8 needs level 32: the first within 20 is 5
				t.Fatalf("a level 20 monster dropped %s", d.Item.Code)
			}
		}
	}
	if seen < 1900 {
		t.Errorf("%d pieces in 2000 kills of a certain drop", seen)
	}
	// Nothing in lists 6 to 8: the nearest lower list with items.
	for c := 6; c <= 30; c++ {
		f[AssignFile] = strings.Replace(f[AssignFile], fmt.Sprintf("CH_SWORD_%d,50,100,-1,1\n", c), "", 1)
	}
	if a := load(t, f).item(Equip, 0, 7, 20, true, r); a == nil || a.item.Code != "CH_SWORD_5" {
		t.Errorf("stepping down from an empty list gave %+v", a)
	}
	if a := load(t, f).item(Equip, 0, 7, 20, false, r); a != nil {
		t.Errorf("without the step down the empty list gave %+v", a)
	}
}

func TestAMonsterOfEitherCountryDropsBoth(t *testing.T) {
	tb := load(t, baseFiles())
	r := rand.New(rand.NewSource(5))
	n := map[string]int{}
	for i := 0; i < kills; i++ {
		for _, d := range tb.Rounds(Monster{Level: 20, Country: 3}, 0, 1, 1, r) {
			if !d.Gold {
				n[d.Item.Code]++
			}
		}
	}
	near(t, "Chinese swords", n["CH_SWORD_5"], n["CH_SWORD_5"]+n["EU_SWORD_5"], 0.5)
}

func TestAUniqueDropsItsExtras(t *testing.T) {
	tb := load(t, baseFiles())
	r := rand.New(rand.NewSource(6))
	keep := func(d *Drop) bool { d.Built = d; return true }
	for i := 0; i < 500; i++ {
		gear, elixirs, scrolls, named := 0, 0, 0, 0
		for _, d := range tb.Extra(Monster{Code: "MOB_U", Level: 20, Rarity: 3}, r, keep) {
			switch {
			case d.Item.IsEquip():
				gear++
				if d.Plus < 1 || d.Plus > 5 || d.Built == nil {
					t.Fatalf("a unique's piece: %+v", d)
				}
				named += len(d.Options)
			case d.Item.Code == returnScrollCode:
				scrolls++
			default:
				elixirs++
			}
		}
		if named < 5 || named > 8 || gear < named || gear > named+2 || elixirs > 2 || scrolls < 10 || scrolls > 20 {
			t.Fatalf("%d pieces (%d not repairable), %d elixirs, %d return scrolls", gear, named, elixirs, scrolls)
		}
	}
	none := tb.Extra(Monster{Code: "MOB_U", Level: 20, Rarity: 3}, r, func(*Drop) bool { return false })
	for _, d := range none {
		if d.Item.IsEquip() {
			t.Fatal("a refused piece was dropped")
		}
	}
	if d := tb.Extra(Monster{Level: 20}, r, keep); d != nil {
		t.Errorf("an ordinary monster gave extras: %v", d)
	}
}

func TestAMonstersOwnRulesReplaceTheUniquesExtras(t *testing.T) {
	f := baseFiles()
	f[RulesFile] = "MonsterCodeName,Rarity,Command,Group,P1,P2,P3,P4,P5,Option\n" +
		"MOB_BOSS,3,1,11,7,4,,,,\nMOB_BOSS,3,2,0,2,2,,,,\nMOB_BOSS,3,4,0,65,101,0,,," + NotRepairable + "\n" +
		"MOB_BOSS,3,2,6,3,3,,,,\nMOB_BOSS,3,2,10,2,2,,,,\nMOB_BOSS,3,2,14,1,1,,,,\n" +
		"MOB_NOTHING,0,1,11,0,0,,,,\nMOB_NOTHING,0,1,12,0,0,,,,\n"
	tb := load(t, f)
	r := rand.New(rand.NewSource(7))
	boss := Monster{Code: "mob_boss", Level: 20, Rarity: 3}
	n := map[Class]int{}
	for _, d := range tb.Extra(boss, r, nil) {
		c, _ := classOf(d.Item)
		n[c]++
		if d.Item.IsEquip() && !hasOption(d.Options, NotRepairable) {
			t.Errorf("a piece without its option: %+v", d)
		}
	}
	if n[Equip] != 2 || n[Reinforce] != 3 || n[Tablet] != 2 || n[Scroll] != 1 {
		t.Errorf("the rules gave %v", n)
	}
	piles := 0
	for i := 0; i < 1000; i++ {
		for _, d := range tb.Rounds(boss, 0, 1, 1, r) {
			if d.Gold {
				piles++
				if d.Count < 700 || d.Count > 1400 {
					t.Fatalf("a pile of %d, want 7 times 100-200", d.Count)
				}
			}
		}
	}
	near(t, "piles over four rounds", piles, 4000, 51.0/101)
	for i := 0; i < 1000; i++ {
		if d := tb.Rounds(Monster{Code: "MOB_NOTHING", Level: 20}, 0, 1, 1, r); len(d) != 0 {
			t.Fatalf("a monster ruled to drop nothing dropped %v", d)
		}
	}
	// The rules are for one rank: another falls back to the ordinary loot.
	if stacks := tb.Rounds(Monster{Code: "MOB_NOTHING", Level: 20, Rarity: 4}, 0, 1000, 1, r); len(stacks) == 0 {
		t.Error("a rule for rank 0 silenced rank 4")
	}
}

func TestBadFilesAreRefused(t *testing.T) {
	for name, change := range map[string]func(files){
		"missing file":     func(f files) { delete(f, GoldFile) },
		"a chance over 1":  func(f files) { f[ClassFile] = "h\nRecover,20,1.5\n" },
		"NaN":              func(f files) { f[ClassFile] = "h\nRecover,20,NaN\n" },
		"an unknown class": func(f files) { f[ClassFile] = "h\nCheese,20,0.5\n" },
		"too many groups":  func(f files) { f[ClassFile] = "h\nReinforce,20,0.1,0.1,0.1\n" },
		"gold upside down": func(f files) { f[GoldFile] = "h\n1,0.5,20,10\n" },
		"falling plus":     func(f files) { f[PlusFile] = "h\n0,0.9\n1,0.5\n" },
		"no rows":          func(f files) { f[AssignFile] = "h\n" },
		"a short row":      func(f files) { f[AssignFile] = "h\nHP,1\n" },
		"a bad rule":       func(f files) { f[RulesFile] = "h\nMOB,3,1,99,0,0,0,0,0\n" },
		"a negative rule":  func(f files) { f[RulesFile] = "h\nMOB,3,1,1,-4,0,0,0,0\n" },
	} {
		f := baseFiles()
		change(f)
		if _, err := tryLoad(t, f); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestBrokenGearDrawsStonesAndAnElixirGrade(t *testing.T) {
	f := baseFiles()
	if tb := load(t, f); tb.ElixirGrade(2, 3, 0) != 0 {
		t.Error("a grade without a merit file")
	}
	f[MeritFile] = "Group,Level,Value\n0,2,4\n0,0,1\n1,5,3\n1,0,1\n6,1,1\n6,2,2\n5,0,0\n5,5,1\n5,9,2\n"
	tb := load(t, f)
	for _, c := range []struct{ rarity, class, plus, want int }{
		{0, 1, 0, 1}, // 1*1+1 = 2: the next level up is 5
		{2, 2, 0, 2}, // 4*2+1 = 9
		{2, 3, 9, 2}, // past every row: the last
	} {
		if got := tb.ElixirGrade(c.rarity, c.class, c.plus); got != c.want {
			t.Errorf("%+v: grade %d", c, got)
		}
	}
	r := rand.New(rand.NewSource(1))
	if tb.Stone(true, 0, r) != nil || tb.Stone(true, 99, r) != nil {
		t.Error("a stone of no degree")
	}
}
