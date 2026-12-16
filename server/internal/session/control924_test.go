package session

// Round 924: the session layer's half of the control API's writes over real
// connections. A character in the world changes through the game (0x3054 to
// its view and its own level-up for a level up, none for a level down, 0x304E
// for the gold and the skill points), one that is not changes in its stores
// (its place on the navigation rules, refused when positions are not kept);
// a bag slot taken whole is 0xB034 type 0x0F, part of one the bag again; a
// worn item comes off without a bag slot; the account storage is sent again
// to the account's character in the world; the guild changes reach the
// members in the world as 0x38F5 and the union's as 0x3102; the game's
// refusals; a claim applied once, also after a lost commit acknowledgement.

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guildstorage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	blade924  = 9101
	potion924 = 9102
)

type writeWorld924 struct {
	*deadWorldFixture
	cyra      int64 // offline, account 3
	guilds    *guild.MemStore
	inv       *inventory.MemStore
	eq        *equipment.MemStore
	warehouse *inventory.MemStore
	chest     *inventory.MemStore
	vault     *guildstorage.MemGold
	skills    *skill.MemStore
	accounts  *account.MemStore
	online    *OnlineAccounts
	w         *control.Writes
}

func newWriteWorld924(t *testing.T) *writeWorld924 {
	t.Helper()
	ctx := context.Background()
	tbl, err := leveldata.ParseCSV(strings.NewReader("level,exp,mastery_sp,exp_unit\n" +
		"1,100,1,10\n2,100,1,10\n3,100,1,10\n4,100,1,10\n5,100,1,10\n6,100,1,10\n7,100,1,10\n8,100,1,10\n9,100,1,10\n10,100,1,10\n"))
	if err != nil {
		t.Fatal(err)
	}
	prev := levelTable
	SetLevelTable(tbl)
	t.Cleanup(func() { SetLevelTable(prev) })

	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: blade924, CodeName: "ITEM_TEST_BLADE", MaxStack: 1, TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 2, CanPick: true},
		{ID: potion924, CodeName: "ITEM_TEST_POTION", MaxStack: 50, TypeID1: 3, TypeID2: 3, TypeID3: 1, TypeID4: 1, CanPick: true},
	}); err != nil {
		t.Fatal(err)
	}
	ww := &writeWorld924{guilds: guild.NewMemStore(), inv: inventory.NewMemStore(items), warehouse: inventory.NewMemStore(items),
		chest: inventory.NewMemStore(items), vault: guildstorage.NewMemGold(), skills: skill.NewMemStore(),
		accounts: account.NewMemStore(), online: NewOnlineAccounts()}
	ww.eq = equipment.NewMemStore(ww.inv)
	ww.deadWorldFixture = startDeadWorldFixtureWith(t, func(chars character.Store, hub *world.Hub) gateway.Handler {
		return testGuildHandler(t, chars, ww.guilds, hub)
	})
	for _, n := range []string{"alice", "bob", "carol"} {
		ww.accounts.Add(n, "pw")
	}
	cyra, err := ww.chars.Create(ctx, 3, "Cyra")
	if err != nil {
		t.Fatal(err)
	}
	ww.cyra = cyra.ID
	ea, _ := ww.hub.EntityByCharacterID(ww.aria)
	ww.online.Claim(1, ea.Session, nil)
	ww.w = ControlWrites(ControlWriteDeps{Hub: ww.hub, Online: ww.online,
		GM:        &gm.Deps{Chars: ww.chars, Inv: ww.inv, Equip: ww.eq, Items: items, Skills: ww.skills, AccountLookup: ww.accounts},
		Warehouse: ww.warehouse, StorageGold: ww.accounts, GuildChest: ww.chest, GuildGold: ww.vault, Guilds: ww.guilds})
	return ww
}

func set924(n int64) *control.Change { return &control.Change{Set: &n} }
func add924(n int64) *control.Change { return &control.Change{Add: &n} }

func refusal924(t *testing.T, err error, status int, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no refusal, want %d %s", status, code)
	}
	got, gotCode := control.ErrorOf(err)
	if got != status || (code != "" && gotCode != code) {
		t.Fatalf("%v: %d %q, want %d %q", err, got, gotCode, status, code)
	}
}

// A character in the world: the level through the game, the gold and the
// skill points with 0x304E, the refusals, a claim applied once.
func TestControl924CharacterLive(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	before, _ := w.chars.GetByID(ctx, w.aria)

	res, err := w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Level: set924(5), Claim: "control921:character_patch:panel:c1"})
	if err != nil || res.Source != "live" || res.Values.Level != 5 || res.Account != "alice" {
		t.Fatalf("level 5: %+v %v", res, err)
	}
	if len(res.Changes) == 0 || res.Changes[0].Field != "level" || res.Values.StatPoints != before.StatPoints+4*leveldata.StatPointsPerLevel {
		t.Fatalf("changes %+v values %+v", res.Changes, res.Values)
	}
	// 0x3054 to Aria and to Bram, who sees her; her own level-up.
	if p := nextOp(t, w.connA, w.rA, OpLevelUpEffect); !bytes.Equal(p.Data, LevelUpEffect(w.aria)) {
		t.Fatalf("Aria's 0x3054 % x", p.Data)
	}
	nextOp(t, w.connA, w.rA, OpLevelUp)
	if p := nextOp(t, w.connB, w.rB, OpLevelUpEffect); !bytes.Equal(p.Data, LevelUpEffect(w.aria)) {
		t.Fatalf("Bram's 0x3054 % x", p.Data)
	}
	if e, _ := w.hub.EntityByCharacterID(w.aria); e.Level != 5 {
		t.Fatalf("the world's level %d", e.Level)
	}
	// The same claim again: nothing.
	res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Level: set924(5), Claim: "control921:character_patch:panel:c1"})
	if err != nil || !res.Duplicate {
		t.Fatalf("the retry: %+v %v", res, err)
	}

	// A level down: kept stat points, no 0x3054.
	res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Level: set924(3)})
	if err != nil || res.Values.Level != 3 || res.Values.StatPoints != before.StatPoints+12 {
		t.Fatalf("level 3: %+v %v", res, err)
	}
	noOp(t, w.connB, w.rB, OpLevelUpEffect)

	// Gold and skill points: 0x304E kinds 1 and 2.
	res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Gold: add924(100), SP: set924(50)})
	if err != nil || res.Values.Gold != before.Gold+100 || res.Values.SP != 50 {
		t.Fatalf("gold and sp: %+v %v", res, err)
	}
	if p := nextOp(t, w.connA, w.rA, charmsg.OpCharInfo); !bytes.Equal(p.Data, charmsg.EncodeGold(before.Gold+100, false)) {
		t.Fatalf("gold 0x304E % x", p.Data)
	}
	if p := nextOp(t, w.connA, w.rA, charmsg.OpCharInfo); !bytes.Equal(p.Data, charmsg.EncodeSkillPoints(50, false)) {
		t.Fatalf("sp 0x304E % x", p.Data)
	}
	// A decrease needs items.take (GoldTake).
	_, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Gold: add924(-10)})
	refusal924(t, err, 403, "disabled")
	if res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Gold: add924(-10), GoldTake: true}); err != nil ||
		res.Values.Gold != before.Gold+90 {
		t.Fatalf("gold take %+v %v", res, err)
	}
	// The commit's acknowledgement lost: the ledger says it stands.
	restore := txn.SetAfterCommitHookForTest(func(context.Context) error { return errors.New("timeout after the commit") })
	res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Gold: add924(10), Claim: "control921:character_patch:panel:c2"})
	restore()
	if err != nil || res.Duplicate || res.Values.Gold != before.Gold+100 {
		t.Fatalf("the lost acknowledgement: %+v %v", res, err)
	}
	if res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Gold: add924(10), Claim: "control921:character_patch:panel:c2"}); err != nil ||
		!res.Duplicate || res.Values.Gold != before.Gold+100 {
		t.Fatalf("its retry: %+v %v", res, err)
	}
	// EXP: an add past the level is a level-up; a set past it, an add
	// below 0, a level past the table: 400s naming the field.
	if res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria", Exp: add924(150)}); err != nil ||
		res.Values.Level != 4 || res.Values.Exp != 50 {
		t.Fatalf("exp add: %+v %v", res, err)
	}
	for _, p := range []struct {
		patch control.CharacterPatch
		field string
	}{
		{control.CharacterPatch{Exp: set924(100)}, "exp"},
		{control.CharacterPatch{Exp: add924(-51)}, "exp"},
		{control.CharacterPatch{Level: set924(11)}, "level"},
		{control.CharacterPatch{Level: set924(0)}, "level"},
		{control.CharacterPatch{StatPoints: set924(70000)}, "stat_points"},
		{control.CharacterPatch{SP: add924(1 << 40)}, "sp"},
		{control.CharacterPatch{Position: &control.PositionChange{Region: 0}}, "region"},
	} {
		p.patch.CharacterID, p.patch.Name = w.aria, "Aria"
		_, err := w.w.Character(ctx, p.patch)
		refusal924(t, err, 400, "")
		if !strings.Contains(err.Error(), p.field) {
			t.Errorf("%+v: %v", p.patch, err)
		}
	}
	// A place: a warp in the world.
	res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.aria, Name: "Aria",
		Position: &control.PositionChange{Region: 25000, X: 500, Z: 600, Y: 0, HasY: true}})
	if err != nil || res.Values.Position == nil || res.Values.Position.Region != 25000 ||
		res.Values.Position.X < 499 || res.Values.Position.X > 501 || res.Values.Position.Z < 599 || res.Values.Position.Z > 601 {
		t.Fatalf("warp: %+v %v", res, err)
	}
	if res.Values.Position != nil {
		t.Logf("after the warp: %+v", *res.Values.Position)
	}
	// The stats were pushed: her row and the world agree.
	if c, _ := w.chars.GetByID(ctx, w.aria); c.Level != 4 || c.Gold != before.Gold+100 {
		t.Fatalf("row %+v", c)
	}
}

// A character not in the world: the stores, no packet; its place kept only
// when positions are; the region form placed in its region.
func TestControl924CharacterStored(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	cyra, _ := w.chars.GetByID(ctx, w.cyra)
	res, err := w.w.Character(ctx, control.CharacterPatch{CharacterID: w.cyra, Name: "Cyra", Level: set924(4), Gold: add924(7)})
	if err != nil || res.Source != "stored" || res.Values.Level != 4 || res.Values.Gold != cyra.Gold+7 || res.Account != "carol" {
		t.Fatalf("stored: %+v %v", res, err)
	}
	noOp(t, w.connA, w.rA, OpLevelUpEffect)

	saved := persistPosition.Load()
	t.Cleanup(func() { persistPosition.Store(saved) })
	persistPosition.Store(false)
	_, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.cyra, Name: "Cyra", Position: &control.PositionChange{Town: true}})
	refusal924(t, err, 409, "position_not_kept")

	persistPosition.Store(true)
	res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.cyra, Name: "Cyra",
		Position: &control.PositionChange{Region: 25000, X: 100, Z: 200, Y: 5, HasY: true}})
	if err != nil || res.Values.Position == nil || res.Values.Position.Region != 25000 {
		t.Fatalf("region form: %+v %v", res, err)
	}
	if p := res.Values.Position; p.X < 99.5 || p.X > 100.5 || p.Z < 199.5 || p.Z > 200.5 {
		t.Fatalf("placed at %+v", p)
	}
	if len(res.Changes) != 1 || res.Changes[0].Field != "position" {
		t.Fatalf("changes %+v", res.Changes)
	}
	// Town: the return point.
	if res, err = w.w.Character(ctx, control.CharacterPatch{CharacterID: w.cyra, Name: "Cyra",
		Position: &control.PositionChange{Town: true}}); err != nil || res.Values.Position == nil {
		t.Fatalf("town: %+v %v", res, err)
	}
	for _, pc := range []control.PositionChange{{Region: 25000, X: -1, Z: 5}, {Region: 25000, X: 5, Z: 2000}, {Region: 70000, X: 1, Z: 1}} {
		pc := pc
		_, err := w.w.Character(ctx, control.CharacterPatch{CharacterID: w.cyra, Name: "Cyra", Position: &pc})
		refusal924(t, err, 400, "")
	}
}

// The takes: a whole bag slot (0xB034 type 0x0F), part of one (the bag
// again), more than a slot holds (409), an empty slot (404), a worn item
// (off, no bag slot used), the account storage (sent again to Aria), the
// gold of a storage, a claim once.
func TestControl924Takes(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	must924(t, w.inv.AddItem(ctx, w.aria, potion924, 10))
	slots, _ := w.inv.List(ctx, w.aria)
	slot := slots[0].Index

	res, err := w.w.TakeItem(ctx, control.TakeRequest{Container: "inventory", CharacterID: w.aria, Owner: "Aria", Slot: slot, Count: 4,
		Claim: "control921:character_item_take:panel:t1"})
	if err != nil || res.Count != 4 || res.Left != 6 || res.RefID != potion924 || res.Code != "ITEM_TEST_POTION" || res.Source != "live" {
		t.Fatalf("part: %+v %v", res, err)
	}
	nextOp(t, w.connA, w.rA, OpInventoryListResult)
	if res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "inventory", CharacterID: w.aria, Owner: "Aria", Slot: slot, Count: 4,
		Claim: "control921:character_item_take:panel:t1"}); err != nil || !res.Duplicate {
		t.Fatalf("retry: %+v %v", res, err)
	}
	_, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "inventory", CharacterID: w.aria, Owner: "Aria", Slot: slot, Count: 7})
	refusal924(t, err, 409, "not_enough")
	res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "inventory", CharacterID: w.aria, Owner: "Aria", Slot: slot})
	if err != nil || res.Count != 6 || res.Left != 0 {
		t.Fatalf("whole: %+v %v", res, err)
	}
	want := []byte{itemOpOK, ItemMoveConsumed, byte(slot + ItemWireBagOffset), itemConsumedReason}
	if p := nextOp(t, w.connA, w.rA, OpItemMoveResult); !bytes.Equal(p.Data, want) {
		t.Fatalf("0xB034 % x, want % x", p.Data, want)
	}
	_, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "inventory", CharacterID: w.aria, Owner: "Aria", Slot: slot})
	refusal924(t, err, 404, "")

	// A worn blade: off, gone, the bag untouched.
	must924(t, w.inv.AddItem(ctx, w.aria, blade924, 1))
	slots, _ = w.inv.List(ctx, w.aria)
	must924(t, w.eq.Equip(ctx, w.aria, equipment.SlotWeapon, slots[0].Index))
	res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "equipment", CharacterID: w.aria, Owner: "Aria", Slot: int(equipment.SlotWeapon)})
	if err != nil || res.RefID != blade924 || res.Count != 1 {
		t.Fatalf("worn: %+v %v", res, err)
	}
	if worn, _ := w.eq.Get(ctx, w.aria); len(worn) != 0 {
		t.Fatalf("still worn %+v", worn)
	}
	if left, _ := w.inv.List(ctx, w.aria); len(left) != 0 {
		t.Fatalf("the bag %+v", left)
	}
	_, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "equipment", CharacterID: w.aria, Owner: "Aria", Slot: int(equipment.SlotWeapon)})
	refusal924(t, err, 404, "")

	// The account storage: Aria (alice's) is sent it again.
	must924(t, w.warehouse.AddItem(ctx, 1, potion924, 3))
	res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "storage", AccountID: 1, Owner: "alice", Slot: 0, Count: 1})
	if err != nil || res.Count != 1 || res.Left != 2 || res.Refreshed != 1 {
		t.Fatalf("storage: %+v %v", res, err)
	}
	nextOp(t, w.connA, w.rA, OpStorageListResult)
	nextOp(t, w.connA, w.rA, OpStorageGoldResult)
	// Bob's: nobody in the world to tell.
	must924(t, w.warehouse.AddItem(ctx, 2, potion924, 3))
	if res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "storage", AccountID: 2, Owner: "bob", Slot: 0}); err != nil || res.Refreshed != 0 {
		t.Fatalf("bob's storage: %+v %v", res, err)
	}
	// Gold out of a storage.
	must924(t, w.accounts.AddStorageGold(ctx, 2, 50))
	_, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "storage", AccountID: 2, Owner: "bob", Gold: 60})
	refusal924(t, err, 409, "not_enough_gold")
	if res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "storage", AccountID: 2, Owner: "bob", Gold: 20}); err != nil ||
		res.Gold != 20 || res.GoldLeft != 30 {
		t.Fatalf("storage gold: %+v %v", res, err)
	}
	// The guild storage: its gold, an item.
	g, err := w.guilds.Create(ctx, "Lions", w.aria, "Aria")
	must924(t, err)
	must924(t, w.vault.AddGold(ctx, g.ID, 100))
	must924(t, w.chest.AddItem(ctx, g.ID, potion924, 5))
	if res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "guild_storage", GuildID: g.ID, Owner: "Lions", Gold: 40}); err != nil ||
		res.GoldLeft != 60 {
		t.Fatalf("guild gold: %+v %v", res, err)
	}
	if res, err = w.w.TakeItem(ctx, control.TakeRequest{Container: "guild_storage", GuildID: g.ID, Owner: "Lions", Slot: 0, Count: 2}); err != nil ||
		res.Left != 3 {
		t.Fatalf("guild item: %+v %v", res, err)
	}
}

// The gives: an item into the account storage (sent again to Aria), gold;
// the guild storage refuses items below the level that opens it, takes
// gold; a claim once; the item table's refusals.
func TestControl924Gives(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	res, err := w.w.StorageGive(ctx, control.StorageGiveRequest{Container: "storage", AccountID: 1, Owner: "alice", Item: "ITEM_TEST_BLADE",
		Count: 1, Plus: 3, Claim: "control921:account_storage_give:panel:g1"})
	if err != nil || res.RefID != blade924 || len(res.Slots) != 1 || res.Refreshed != 1 {
		t.Fatalf("give: %+v %v", res, err)
	}
	nextOp(t, w.connA, w.rA, OpStorageListResult)
	if held, _ := w.warehouse.List(ctx, 1); len(held) != 1 || held[0].OptLevel != 3 {
		t.Fatalf("storage %+v", held)
	}
	if res, err = w.w.StorageGive(ctx, control.StorageGiveRequest{Container: "storage", AccountID: 1, Owner: "alice", Item: "ITEM_TEST_BLADE",
		Count: 1, Plus: 3, Claim: "control921:account_storage_give:panel:g1"}); err != nil || !res.Duplicate {
		t.Fatalf("retry %+v %v", res, err)
	}
	if held, _ := w.warehouse.List(ctx, 1); len(held) != 1 {
		t.Fatalf("given twice: %+v", held)
	}
	if res, err = w.w.StorageGive(ctx, control.StorageGiveRequest{Container: "storage", AccountID: 2, Owner: "bob", Gold: 70}); err != nil ||
		res.GoldAfter != 70 || res.Refreshed != 0 {
		t.Fatalf("gold %+v %v", res, err)
	}
	for _, r := range []control.StorageGiveRequest{
		{Item: "NOPE", Count: 1},
		{Item: "ITEM_TEST_POTION", Count: 51},
		{Item: "ITEM_TEST_POTION", Count: 1, Plus: 1},
		{Item: "ITEM_TEST_BLADE", Count: 2},
	} {
		r.Container, r.AccountID, r.Owner = "storage", 1, "alice"
		if _, err := w.w.StorageGive(ctx, r); err == nil {
			t.Errorf("%+v was given", r)
		}
	}
	g, err := w.guilds.Create(ctx, "Lions", w.aria, "Aria")
	must924(t, err)
	_, err = w.w.StorageGive(ctx, control.StorageGiveRequest{Container: "guild_storage", GuildID: g.ID, Owner: "Lions", Item: "ITEM_TEST_POTION", Count: 1})
	refusal924(t, err, 409, "no_storage")
	if res, err = w.w.StorageGive(ctx, control.StorageGiveRequest{Container: "guild_storage", GuildID: g.ID, Owner: "Lions", Gold: 30}); err != nil ||
		res.GoldAfter != 30 {
		t.Fatalf("guild gold %+v %v", res, err)
	}
}

// The guild changes: the name (0x38F5 to the members, refusals of the
// game's rules), the notice, level and GP, the storage gold; the kick (not
// the master), the master change, the disband.
func TestControl924Guilds(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	g, err := w.guilds.Create(ctx, "Lions", w.aria, "Aria")
	must924(t, err)
	_, err = w.guilds.Join(ctx, g.ID, w.bram, "Bram")
	must924(t, err)
	_, err = w.guilds.Create(ctx, "Tigers", w.cyra, "Cyra")
	must924(t, err)
	name := "Pumas"
	res, err := w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, Name: &name, Notice: &control.Notice{Title: "Hunt", Body: "At nine"},
		Level: set924(3), GP: add924(500), StorageGold: add924(25)})
	if err != nil || res.Guild.Name != "Pumas" || res.Values.Level != 3 || res.Values.GP != 500 || res.Values.StorageGold != 25 ||
		res.Told != 2 || len(res.Changes) != 5 {
		t.Fatalf("patch: %+v %v", res, err)
	}
	for _, c := range []struct {
		conn net.Conn
		r    *bufio.Reader
	}{{w.connA, w.rA}, {w.connB, w.rB}} {
		if p := nextOp(t, c.conn, c.r, guild.OpUpdate); len(p.Data) == 0 {
			t.Fatal("no 0x38F5")
		}
	}
	if got, _ := w.guilds.Get(ctx, g.ID); got.Name != "Pumas" || got.NoticeTitle != "Hunt" || got.Level != 3 {
		t.Fatalf("stored %+v", got)
	}
	taken, short, quote := "Tigers", "P", "Hi"
	_, err = w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, Name: &taken})
	refusal924(t, err, 409, "name_taken")
	_, err = w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, Name: &short})
	refusal924(t, err, 400, "")
	_, err = w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, Notice: &control.Notice{Title: quote, Body: "it's"}})
	refusal924(t, err, 400, "")
	_, err = w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, Level: set924(6)})
	refusal924(t, err, 400, "")
	_, err = w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, StorageGold: add924(-5)})
	refusal924(t, err, 403, "disabled")
	// A level down past an item in the storage: refused.
	w.chest.SetCapacity(guildstorage.MaxSlots)
	must924(t, w.chest.AddItem(ctx, g.ID, potion924, 1))
	if sl, _ := w.chest.List(ctx, g.ID); len(sl) == 1 {
		if sl[0].Index >= guildstorage.Capacity(1) {
			_, err = w.w.Guild(ctx, control.GuildPatch{GuildID: g.ID, Level: set924(1)})
			refusal924(t, err, 409, "storage_over_capacity")
		}
	}

	// Kick: not the master; Bram goes, both hear it.
	_, err = w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpKick, GuildID: g.ID, CharacterID: w.aria, Character: "Aria"})
	refusal924(t, err, 409, "is_master")
	_, err = w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpKick, GuildID: g.ID, CharacterID: w.cyra, Character: "Cyra"})
	refusal924(t, err, 409, "not_member")
	mr, err := w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpKick, GuildID: g.ID, CharacterID: w.bram, Character: "Bram",
		Claim: "control921:guild_kick:panel:k1"})
	if err != nil || mr.Told != 2 { // Bram hears it too
		t.Fatalf("kick %+v %v", mr, err)
	}
	removed := guild.EncodeMemberRemoved(w.bram, guild.RemovedExpelled)
	if p := nextOp(t, w.connB, w.rB, guild.OpUpdate); !bytes.Equal(p.Data, removed) {
		t.Fatalf("Bram's 0x38F5 % x", p.Data)
	}
	if got, _ := w.guilds.Get(ctx, g.ID); len(got.Members) != 1 {
		t.Fatalf("members %+v", got.Members)
	}
	if mr, err = w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpKick, GuildID: g.ID, CharacterID: w.bram, Character: "Bram",
		Claim: "control921:guild_kick:panel:k1"}); err != nil || !mr.Duplicate {
		t.Fatalf("kick retry %+v %v", mr, err)
	}
	// Master: Bram back in, made master.
	_, err = w.guilds.Join(ctx, g.ID, w.bram, "Bram")
	must924(t, err)
	_, err = w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpMaster, GuildID: g.ID, CharacterID: w.aria, Character: "Aria"})
	refusal924(t, err, 409, "already_master")
	if mr, err = w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpMaster, GuildID: g.ID, CharacterID: w.bram, Character: "Bram"}); err != nil ||
		mr.From != "Aria" || mr.To != "Bram" {
		t.Fatalf("master %+v %v", mr, err)
	}
	if got, _ := w.guilds.Get(ctx, g.ID); got.LeaderID != w.bram {
		t.Fatalf("leader %d", got.LeaderID)
	}
	// Disband: everyone hears it, the guild is gone.
	if mr, err = w.w.GuildManage(ctx, control.GuildManageRequest{Op: control.OpDisband, GuildID: g.ID}); err != nil || mr.Members != 2 {
		t.Fatalf("disband %+v %v", mr, err)
	}
	if p := nextOp(t, w.connA, w.rA, guild.OpUpdate); !bytes.Equal(p.Data, guild.EncodeDisbanded()) {
		// The hand-over's updates may come first.
		if p = nextOp(t, w.connA, w.rA, guild.OpUpdate); !bytes.Equal(p.Data, guild.EncodeDisbanded()) {
			for !bytes.Equal(p.Data, guild.EncodeDisbanded()) {
				p = nextOp(t, w.connA, w.rA, guild.OpUpdate)
			}
		}
	}
	if _, err := w.guilds.Get(ctx, g.ID); !errors.Is(err, guild.ErrGuildNotFound) {
		t.Fatalf("still there: %v", err)
	}
}

// The unions: the leader change (OURS: 0x3102 to every member), a guild put
// out (the leading one refused), the disband.
func TestControl924Unions(t *testing.T) {
	w := newWriteWorld924(t)
	ctx := context.Background()
	lions, err := w.guilds.Create(ctx, "Lions", w.aria, "Aria")
	must924(t, err)
	tigers, err := w.guilds.Create(ctx, "Tigers", w.bram, "Bram")
	must924(t, err)
	bears, err := w.guilds.Create(ctx, "Bears", w.cyra, "Cyra")
	must924(t, err)
	u, err := w.guilds.JoinUnion(ctx, tigers.ID, lions.ID)
	must924(t, err)
	_, err = w.guilds.JoinUnion(ctx, bears.ID, lions.ID)
	must924(t, err)
	if u.LeaderGuildID() != lions.ID {
		t.Fatalf("leader %d", u.LeaderGuildID())
	}
	_, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpRemove, UnionID: u.ID, GuildID: lions.ID})
	refusal924(t, err, 409, "union_leader_guild")
	_, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpLeader, UnionID: u.ID, GuildID: lions.ID})
	refusal924(t, err, 409, "already_leader")
	res, err := w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpLeader, UnionID: u.ID, GuildID: tigers.ID})
	if err != nil || res.To == nil || res.To.Name != "Tigers" || res.From.Name != "Lions" || len(res.Guilds) != 3 {
		t.Fatalf("leader %+v %v", res, err)
	}
	nextOp(t, w.connA, w.rA, guild.OpUnionInfo)
	nextOp(t, w.connB, w.rB, guild.OpUnionInfo)
	dir := guild.Directory(w.guilds)
	if now, _ := dir.UnionByID(ctx, u.ID); now.LeaderGuildID() != tigers.ID {
		t.Fatalf("stored leader %d", now.LeaderGuildID())
	}
	// Bears out: the union goes on with two.
	res, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpRemove, UnionID: u.ID, GuildID: bears.ID,
		Claim: "control921:union_remove:panel:u1"})
	if err != nil || res.Broken || len(res.Guilds) != 2 {
		t.Fatalf("remove %+v %v", res, err)
	}
	if res, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpRemove, UnionID: u.ID, GuildID: bears.ID,
		Claim: "control921:union_remove:panel:u1"}); err != nil || !res.Duplicate {
		t.Fatalf("retry %+v %v", res, err)
	}
	_, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpRemove, UnionID: u.ID, GuildID: bears.ID})
	refusal924(t, err, 409, "not_in_union")
	if res, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpDisband, UnionID: u.ID}); err != nil || !res.Broken {
		t.Fatalf("disband %+v %v", res, err)
	}
	_, err = w.w.UnionManage(ctx, control.UnionManageRequest{Op: control.OpDisband, UnionID: u.ID})
	refusal924(t, err, 404, "")
}

func must924(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
