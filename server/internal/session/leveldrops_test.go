package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/grounditem"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldrop"
	"github.com/TheOpenSRO/OpenSRO/server/internal/magicopt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Round 1027: a whole kill under the by-level tables. Every number is made up.

const testLevelSword int64 = 9001

func useLevelDrops(t *testing.T, recover, equip string, files ...string) *refdata.MemStore {
	t.Helper()
	ctx := context.Background()
	ref := refdata.NewMemStore()
	if err := ref.ImportItems(ctx, []refdata.Item{
		{ID: testLevelSword, CodeName: "LV_SWORD", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, ItemClass: 1,
			ReqLevelType1: 1, ReqLevel1: 1, DurabilityMin: 60, DurabilityMax: 80, MaxMagicOptions: 5},
		{ID: 9002, CodeName: "LV_POTION", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, Country: 3, ItemClass: 1},
	}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, body := range map[string]string{
		leveldrop.GoldFile:   "MonLevel,DropProb,GoldMin,GoldMax\n5,1,10,10\n",
		leveldrop.PlusFile:   "OptLevel,Prob\n0,0\n1,0\n2,0\n3,1\n",
		leveldrop.ClassFile:  "Class,MonLevel,Prob1\nRecover,5," + recover + "\nEquip,5," + equip + "\n",
		leveldrop.AssignFile: "CodeName,Weight,Absolute,Group,Count\nLV_SWORD,1,100,-1,1\nLV_POTION,1,100,1,1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i+1 < len(files); i += 2 {
		if err := os.WriteFile(filepath.Join(dir, files[i]), []byte(files[i+1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tables, err := leveldrop.LoadDir(ctx, dir, func(ctx context.Context, code string) (*leveldrop.Item, error) {
		it, err := ref.GetItemByCode(ctx, code)
		if err != nil {
			return nil, nil
		}
		return &leveldrop.Item{ID: it.ID, Code: code, TypeID1: it.TypeID1, TypeID2: it.TypeID2, TypeID3: it.TypeID3, TypeID4: it.TypeID4,
			Country: it.Country, Class: it.ItemClass, ReqLevel: it.ReqLevel1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	SetLevelDrops(tables)
	SetDropOptions(ref, nil)
	t.Cleanup(func() { SetLevelDrops(nil); SetDropOptions(nil, nil) })
	return ref
}

var levelMob = combat.Monster{ID: 1, Name: "Mangyang", CodeName: "MOB_LV", RefObjID: testMangyangRefObjID, Level: 5, Zone: "z"}

func TestALevelDropReplacesTheStandInAndCarriesItsPlusIntoTheBag(t *testing.T) {
	ctx := context.Background()
	ref := useLevelDrops(t, "1", "1")
	src := realDropStore(t,
		[]refdata.MonsterDrop{{MonsterID: testMangyangRefObjID, ItemGroupID: testDropGroup, DropAmountMin: 1, DropAmountMax: 1, DropRatio: 1}},
		[]refdata.DropGroupEntry{{GroupID: testDropGroup, ItemID: testRealItem, SelectRatio: 1}})

	// 1 in 1000 draws of gear looks for rare gear, which this table lacks.
	var drops []LootDrop
	for i := 0; i < 50 && len(drops) != 4; i++ {
		drops = dropsForKill(ctx, src, levelMob)
	}
	if len(drops) != 4 || drops[0].ItemID != testRealItem || !drops[1].Gold || drops[1].Quantity != 10 ||
		drops[2].ItemID != testLevelSword || drops[3].ItemID != 9002 {
		t.Fatalf("want the assigned item, 10 gold, a sword and a potion, got %+v", drops)
	}

	ground := grounditem.NewHub()
	items := dropKillLoot(ground, nil, levelMob, 7, 0, drops)
	if len(items) != 4 || !items[1].Gold || items[1].ItemID != 1 || items[1].Quantity != 10 {
		t.Fatalf("on the ground: %+v", items)
	}
	sword := items[2]
	if sword.Instance == nil || sword.Instance.OptLevel != 3 || sword.Instance.Durability < 60 {
		t.Fatalf("the sword lies as %+v", sword.Instance)
	}
	inv := inventory.NewMemStore(ref)
	if err := applyPickup(ctx, txn.For(nil, inv), nil, inv, sword, pickupLedgerKey(sword), 7, nil); err != nil {
		t.Fatal(err)
	}
	slots, err := inv.List(ctx, 7)
	if err != nil || len(slots) != 1 || slots[0].OptLevel != 3 || slots[0].Variance != sword.Instance.Variance ||
		slots[0].Durability != sword.Instance.Durability {
		t.Errorf("the bag holds %+v (%v), want the +3 sword as it lay", slots, err)
	}
}

func TestALevelKillThatRollsNothingGivesNoStandInPotion(t *testing.T) {
	useLevelDrops(t, "0", "0")
	for i := 0; i < 50; i++ {
		for _, d := range dropsForKill(context.Background(), nil, levelMob) {
			if !d.Gold {
				t.Fatalf("dropped %+v: the stand-in table ran beside the level tables", d)
			}
		}
	}
	bot := levelMob
	bot.CodeName = "MOB_AUTOMOB"
	if d := dropsForKill(context.Background(), nil, bot); len(d) != 0 {
		t.Errorf("MOB_AUTOMOB dropped %+v", d)
	}
}

// Without a ground hub grantKill pays the flat gold, so a pile must not be
// added to the bag as an item.
func TestALevelKillStraightToTheBagLeavesTheGoldToTheKill(t *testing.T) {
	ref := useLevelDrops(t, "1", "0")
	inv := inventory.NewMemStore(ref)
	got := rollLoot(context.Background(), inv, 7, levelMob, nil)
	if len(got) != 1 || got[0].ItemID != 9002 {
		t.Errorf("landed %+v, want the potion alone", got)
	}
}

// A unique's own piece is kept only with blue options, and its not-repairable
// option adds the row's percentage to the durability.
func TestAUniquesPieceIsNotRepairableAndTougher(t *testing.T) {
	ctx := context.Background()
	ref := useLevelDrops(t, "0", "0")
	tbl, err := magicopt.LoadCSV(strings.NewReader("11,MATTR_STR,1,1,7566450,65538,196608,0,0,weapon,+\n" +
		"65,MATTR_NOT_REPARABLE,1,1,1852990832,6,400,0,0,weapon,-\n"))
	if err != nil {
		t.Fatal(err)
	}
	assign, err := magicopt.LoadAssignCSV(strings.NewReader("0,6,2,MATTR_STR\n"))
	if err != nil {
		t.Fatal(err)
	}
	SetMagicOptions(tbl)
	SetDropOptions(ref, assign)
	t.Cleanup(func() { SetMagicOptions(nil) })
	const n = 5000
	kept := 0
	for i := 0; i < n; i++ {
		d := leveldrop.Drop{Item: &leveldrop.Item{ID: testLevelSword}, Count: 1, Plus: 4, Options: []string{leveldrop.NotRepairable}}
		if !buildUniqueGear(ctx, &d) {
			continue
		}
		kept++
		inst := d.Built.(*inventory.Instance)
		last := inst.MagParams[len(inst.MagParams)-1]
		if inst.OptLevel != 4 || len(inst.MagParams) != 2 || inventory.MagParamOption(last) != 65 || len(d.Options) != 1 ||
			inst.Durability < 60*5 || inst.Durability > 80*5 {
			t.Fatalf("kept %+v with %v", inst, d.Options)
		}
	}
	if p := float64(kept) / n; p < 0.27 || p > 0.35 {
		t.Errorf("%.3f of the pieces were kept, want 31 in 101", p)
	}
}

// A drop group's gear carries exactly its magic group's options, no plus, and no
// random option, and picks up as it lay.
func TestADropGroupsGearCarriesItsGroupsOptions(t *testing.T) {
	ctx := context.Background()
	useLevelDrops(t, "0", "0", leveldrop.OptionFile, "MagicGroup,OptionID,Value\n4,11,6\n4,12,0\n4,99,3\n5,12,9\n")
	tbl, err := magicopt.LoadCSV(strings.NewReader("11,MATTR_STR,1,1,7566450,65538,196608,0,0,weapon,+\n" +
		"12,MATTR_INT,1,1,6909556,131074,0,0,0,weapon,+\n"))
	if err != nil {
		t.Fatal(err)
	}
	SetMagicOptions(tbl)
	t.Cleanup(func() { SetMagicOptions(nil) })
	src := realDropStore(t,
		[]refdata.MonsterDrop{{MonsterID: testMangyangRefObjID, ItemGroupID: testDropGroup, DropAmountMin: 2, DropAmountMax: 2, DropRatio: 1}},
		[]refdata.DropGroupEntry{{GroupID: testDropGroup, ItemID: testLevelSword, SelectRatio: 1, MagicGroupID: 4}})
	var gear []LootDrop
	for _, d := range dropsForKill(ctx, src, levelMob) {
		if !d.Gold {
			gear = append(gear, d)
		}
	}
	if len(gear) != 2 {
		t.Fatalf("dropped %+v, want two swords", gear)
	}
	for _, d := range gear {
		if d.Instance == nil || d.Instance.OptLevel != 0 || d.Instance.Durability < 60 || len(d.Instance.MagParams) != 2 ||
			d.Instance.MagParams[0] != inventory.MagParam(11, 6) || d.Instance.MagParams[1] != inventory.MagParam(12, 2) {
			t.Errorf("a sword came as %+v, want options 11 at 6 and 12 rolled at 2", d.Instance)
		}
	}
}

// The group rows go before the assigned ones, and an assigned row stops at the
// room the kill has left.
func TestAssignedDropsComeAfterTheGroupsAndStopAtTheRoom(t *testing.T) {
	src := realDropStore(t,
		[]refdata.MonsterDrop{
			{MonsterID: 5, ItemGroupID: 1, Assigned: true, DropAmountMin: 6, DropAmountMax: 6, DropRatio: 1},
			{MonsterID: 5, ItemGroupID: 2, DropAmountMin: 3, DropAmountMax: 3, DropRatio: 1}},
		[]refdata.DropGroupEntry{{GroupID: 1, ItemID: 71, SelectRatio: 1}, {GroupID: 2, ItemID: 72, SelectRatio: 1}})
	for _, tc := range []struct{ room, groups, all int }{{100, 3, 9}, {5, 3, 5}, {1, 3, 3}, {0, 0, 0}} {
		got, ok := realDrops(context.Background(), src, combat.Monster{RefObjID: 5}, tc.room)
		n := 0
		for n < len(got) && got[n].ItemID == 72 {
			n++
		}
		if !ok || n != tc.groups || len(got) != tc.all {
			t.Errorf("room %d: %d group pieces first of %d, want %d of %d", tc.room, n, len(got), tc.groups, tc.all)
		}
	}
}

func TestAKillsGoldPileIsAsLargeAsItsAmount(t *testing.T) {
	ground := grounditem.NewHub()
	for amount, item := range map[int64]int64{1: 1, 999: 1, 1000: 2, 9999: 2, 10000: 3} {
		flat := dropKillLoot(ground, nil, levelMob, 7, amount, nil)
		rolled := dropKillLoot(ground, nil, levelMob, 7, 0, []LootDrop{{Quantity: int32(amount), Gold: true}})
		for _, got := range [][]grounditem.Item{flat, rolled} {
			if len(got) != 1 || got[0].ItemID != item || !got[0].Gold || int64(got[0].Quantity) != amount {
				t.Errorf("%d gold lies as %+v, want item %d", amount, got, item)
			}
		}
	}
}
