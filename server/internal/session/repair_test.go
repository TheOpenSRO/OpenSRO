package session

import (
	"bufio"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/alchemy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/magicopt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func TestRepairResultRoundTrip(t *testing.T) {
	in := &RepairResult{Code: 0, GoldSpent: 297, Durabilities: []DurabilitySnapshot{
		{Slot: 6, Durability: 76, MaxDurability: 76},
	}}
	out, err := DecodeRepairResult(in.Encode())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Code != 0 || out.GoldSpent != 297 || len(out.Durabilities) != 1 || out.Durabilities[0] != in.Durabilities[0] {
		t.Errorf("round trip mismatch: %+v", out)
	}
}

// The durability block is additive: a client that stops after the counted
// slots (an older build) still reads every slot; only the trailing block is
// invisible to it. Encoding with a block and decoding the pre-block prefix
// must yield the same slots.
func TestInventoryListDurabilityBlockIsAdditive(t *testing.T) {
	full := &InventoryListResult{
		Slots: []InventorySlotSnapshot{{Slot: 0, ItemID: 100, Quantity: 1}},
		Durabilities: []DurabilitySnapshot{
			{Slot: 0, Durability: 40, MaxDurability: 76},
		},
	}
	// A new client reads both.
	got, err := DecodeInventoryListResult(full.Encode())
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Slots) != 1 || got.Slots[0].ItemID != 100 {
		t.Fatalf("slots not decoded: %+v", got.Slots)
	}
	if len(got.Durabilities) != 1 || got.Durabilities[0].Durability != 40 {
		t.Errorf("durability block not decoded: %+v", got.Durabilities)
	}
	// The slots (error + count + records) come first and are byte-identical
	// whether or not a durability block follows, so a client that reads only
	// them is unaffected. The empty-block encoding's own trailing 2-byte
	// count marks where that prefix ends.
	empty := (&InventoryListResult{Slots: full.Slots}).Encode()
	slotPrefix := empty[:len(empty)-2] // drop the empty block's count
	withBlock := full.Encode()
	if len(withBlock) <= len(slotPrefix) {
		t.Fatal("the block should add bytes after the slots")
	}
	for i := range slotPrefix {
		if withBlock[i] != slotPrefix[i] {
			t.Fatalf("the block changed a slot byte at %d: an old client would misread", i)
		}
	}
}

// End to end: a nearly-broken worn weapon is repaired for gold, and the
// result reports it back at full durability.
func TestRepairHandlerRestoresAndCharges(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	items := refdata.NewMemStore()
	// ITEM_CH_SWORD_01_A: Dur_L 62, Dur_U 76, full-repair cost 297.
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 100, MaxStack: 1, DurabilityMin: 62, DurabilityMax: 76, RepairCost: 198,
			TypeID1: equipment.TypeItem, TypeID2: equipment.TypeEquipment, Country: equipment.CountryChina},
	}); err != nil {
		t.Fatalf("import: %v", err)
	}
	inv := inventory.NewMemStore(items)
	inv.SetDurabilityLookup(items)
	eq := equipment.NewMemStore(inv)

	if err := inv.AddItem(ctx, c.ID, 100, 1); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := eq.Equip(ctx, c.ID, equipment.SlotWeapon, 0); err != nil {
		t.Fatalf("equip: %v", err)
	}
	// Batter it down to 1 point.
	if err := eq.SetDurability(ctx, c.ID, equipment.SlotWeapon, 1); err != nil {
		t.Fatalf("set durability: %v", err)
	}

	before, _ := chars.GetByID(ctx, c.ID)
	goldBefore := before.Gold

	handle := gateway.Chain(LoginHandler(accounts), RepairHandlerWithBag(chars, eq, nil, items, nil, nil))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	send := func(op uint16, data []byte) *proto.Packet {
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatalf("write: %v", err)
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return resp
	}
	if lr, err := DecodeLoginResult(send(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode()).Data); err != nil || !lr.OK {
		t.Fatalf("login: %v %+v", err, lr)
	}

	resp := send(OpRepair, (&RepairRequest{CharacterName: "Aria", Slot: int32(equipment.SlotWeapon)}).Encode())
	res, err := DecodeRepairResult(resp.Data)
	if err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if res.Code != 0 {
		t.Fatalf("repair refused with 0x%x", res.Code)
	}
	if res.GoldSpent <= 0 {
		t.Errorf("repair charged nothing")
	}
	after, _ := chars.GetByID(ctx, c.ID)
	if after.Gold != goldBefore-res.GoldSpent {
		t.Errorf("gold %d, want %d", after.Gold, goldBefore-res.GoldSpent)
	}
	worn, _ := eq.Get(ctx, c.ID)
	var dur, max int
	for _, e := range worn {
		if e.Slot == equipment.SlotWeapon {
			dur = e.Durability
			max = durabilityMaxForTest(e.Variance)
		}
	}
	if dur != max {
		t.Errorf("weapon repaired to %d, want its max %d", dur, max)
	}
	// The result's block reports the same.
	if len(res.Durabilities) != 1 || res.Durabilities[0].Durability != res.Durabilities[0].MaxDurability {
		t.Errorf("result block does not show a full weapon: %+v", res.Durabilities)
	}
}

func durabilityMaxForTest(variance uint64) int {
	// mirrors durability.MaxDurability(62, 76, variance)
	q := float64(int((variance)&0x1f)) / 31
	m := int(62 + q*(76-62) + 0.5)
	if m < 1 {
		m = 1
	}
	return m
}

// Round 829: a repair-all mends the bag too (the retail server's 0x703E
// type 2 walks every slot), reporting a bag item as RepairBagSlotBase + its
// slot; and a single repair names a bag item the same way.
func TestRepairHandlerMendsTheBag(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 100, MaxStack: 1, DurabilityMin: 62, DurabilityMax: 76, RepairCost: 198,
			TypeID1: equipment.TypeItem, TypeID2: equipment.TypeEquipment, Country: equipment.CountryChina},
	}); err != nil {
		t.Fatalf("import: %v", err)
	}
	inv := inventory.NewMemStore(items)
	inv.SetDurabilityLookup(items)
	eq := equipment.NewMemStore(inv)
	prev := magicOptions.Load()
	t.Cleanup(func() { SetMagicOptions(prev) })
	SetMagicOptions(magicopt.New([]*magicopt.Row{{ID: 7, Code: "MATTR_DUR", Tag: alchemy.TagDur, Level: 1}}))
	// Bag 0 worn as the weapon, bag 1 and 2 two spare swords left in the bag.
	for i := 0; i < 3; i++ {
		if err := inv.AddItem(ctx, c.ID, 100, 1); err != nil {
			t.Fatalf("add: %v", err)
		}
		if err := inv.SetInstance(ctx, c.ID, i, inventory.Instance{Durability: 150, MagParams: []uint64{inventory.MagParam(7, 200)}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := eq.Equip(ctx, c.ID, equipment.SlotWeapon, 0); err != nil {
		t.Fatalf("equip: %v", err)
	}
	// 150 is already above the base of 62 but still below the boosted 186.
	worn, _ := eq.Get(ctx, c.ID)
	if ds := equipmentDurabilities(ctx, worn, items); len(ds) != 1 || ds[0].MaxDurability != 186 || ds[0].Durability != 150 {
		t.Fatalf("boosted maximum: %+v", ds)
	}
	bag, _ := inv.List(ctx, c.ID)
	var spare []int
	for _, b := range bag {
		spare = append(spare, b.Index)
		_ = inv.SetDurability(ctx, c.ID, b.Index, 5)
	}
	if len(spare) != 2 {
		t.Fatalf("want two spare swords in the bag, got %d", len(spare))
	}
	handle := gateway.Chain(LoginHandler(accounts), RepairHandlerWithBag(chars, eq, inv, items, nil, nil))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	send := func(op uint16, data []byte) *proto.Packet {
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatalf("write: %v", err)
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return resp
	}
	if lr, err := DecodeLoginResult(send(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode()).Data); err != nil || !lr.OK {
		t.Fatalf("login: %v %+v", err, lr)
	}
	// One bag sword alone.
	res, err := DecodeRepairResult(send(OpRepair, (&RepairRequest{CharacterName: "Aria", Slot: int32(RepairBagSlotBase + spare[0])}).Encode()).Data)
	if err != nil || res.Code != 0 {
		t.Fatalf("a single bag repair: %v code 0x%x", err, res.Code)
	}
	bag, _ = inv.List(ctx, c.ID)
	for _, b := range bag {
		full := b.Durability > 5
		if (b.Index == spare[0]) != full {
			t.Errorf("bag slot %d at %d after repairing slot %d alone", b.Index, b.Durability, spare[0])
		}
	}
	// Then everything: the weapon and the other spare.
	res, err = DecodeRepairResult(send(OpRepair, (&RepairRequest{CharacterName: "Aria", Slot: RepairAllSlots}).Encode()).Data)
	if err != nil || res.Code != 0 {
		t.Fatalf("repair all: %v code 0x%x", err, res.Code)
	}
	sawBag := false
	for _, d := range res.Durabilities {
		if d.MaxDurability != 186 || d.Durability != 186 {
			t.Errorf("wrong boosted repair: %+v", d)
		}
		if d.Slot == RepairBagSlotBase+spare[1] && d.Durability == d.MaxDurability {
			sawBag = true
		}
	}
	if !sawBag {
		t.Errorf("the reply does not report bag slot %d mended: %+v", spare[1], res.Durabilities)
	}
	worn, _ = eq.Get(ctx, c.ID)
	if worn[0].Durability != 186 {
		t.Errorf("the weapon was not mended: %d", worn[0].Durability)
	}
}

// Round 829: 0x3052's payload is the retail {u8 slot, u32 durability}.
func TestEncodeDurabilityChanged(t *testing.T) {
	got := EncodeDurabilityChanged(RepairBagSlotBase+2, 300)
	want := []byte{15, 0x2c, 0x01, 0, 0}
	if string(got) != string(want) {
		t.Errorf("EncodeDurabilityChanged = %v, want %v", got, want)
	}
}

// Round 829: a broken item pays its restore fee (ReviveCost) and is mended
// as from 1 -- the same total the client quotes (RepairQuote.cost: the fee
// plus the points from 1 times CostRepair / max, cut).
func TestRepairChargesTheReviveFee(t *testing.T) {
	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	items := refdata.NewMemStore()
	if err := items.ImportItems(ctx, []refdata.Item{
		{ID: 100, MaxStack: 1, DurabilityMin: 62, DurabilityMax: 76, RepairCost: 198, ReviveCost: 297,
			TypeID1: equipment.TypeItem, TypeID2: equipment.TypeEquipment, Country: equipment.CountryChina},
	}); err != nil {
		t.Fatalf("import: %v", err)
	}
	inv := inventory.NewMemStore(items)
	inv.SetDurabilityLookup(items)
	eq := equipment.NewMemStore(inv)
	if err := inv.AddItem(ctx, c.ID, 100, 1); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := eq.Equip(ctx, c.ID, equipment.SlotWeapon, 0); err != nil {
		t.Fatalf("equip: %v", err)
	}
	_ = eq.SetDurability(ctx, c.ID, equipment.SlotWeapon, 0)
	worn, _ := eq.Get(ctx, c.ID)
	max := durabilityMaxForTest(worn[0].Variance)
	want := int64(297) + int64(float64(max-1)*(198.0/float64(max)))
	handle := gateway.Chain(LoginHandler(accounts), RepairHandlerWithBag(chars, eq, inv, items, nil, nil))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	send := func(op uint16, data []byte) *proto.Packet {
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatalf("write: %v", err)
		}
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		resp, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		return resp
	}
	if lr, err := DecodeLoginResult(send(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode()).Data); err != nil || !lr.OK {
		t.Fatalf("login: %v %+v", err, lr)
	}
	res, err := DecodeRepairResult(send(OpRepair, (&RepairRequest{CharacterName: "Aria", Slot: RepairAllSlots}).Encode()).Data)
	if err != nil || res.Code != 0 {
		t.Fatalf("repair: %v code 0x%x", err, res.Code)
	}
	if res.GoldSpent != want {
		t.Errorf("a broken weapon cost %d, want the fee and the rest from 1: %d", res.GoldSpent, want)
	}
	worn, _ = eq.Get(ctx, c.ID)
	if worn[0].Durability != max {
		t.Errorf("mended to %d, want %d", worn[0].Durability, max)
	}
}
