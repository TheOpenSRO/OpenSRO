package session

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npctalk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The round 895 skill withdrawal. Every id, level, cost and amount below is
// synthetic: a three-level chain (group 1700: ids 101/102/103, mastery 257 at
// 1/3/5, 10/20/30 SP), a skill of another group needing it at level 2
// (group 1701, id 201, mastery 257 at 4), and mastery 257 at level 10.

const (
	wdGroup     = 1700
	wdDependent = 1701
	wdMastery   = 257
)

func wdChain() []*refdata.Skill {
	return []*refdata.Skill{
		{ID: 101, GroupID: wdGroup, BasicLevel: 1, ReqLearnSP: 10, Mastery1: wdMastery, MasteryLevel1: 1},
		{ID: 102, GroupID: wdGroup, BasicLevel: 2, ReqLearnSP: 20, Mastery1: wdMastery, MasteryLevel1: 3},
		{ID: 103, GroupID: wdGroup, BasicLevel: 3, ReqLearnSP: 30, Mastery1: wdMastery, MasteryLevel1: 5},
	}
}

func wdDependentRow() *refdata.Skill {
	return &refdata.Skill{ID: 201, GroupID: wdDependent, BasicLevel: 1, ReqLearnSP: 15, Mastery1: wdMastery,
		MasteryLevel1: 4, ReqLearnSkill1: wdGroup, ReqLearnSkillLevel1: 2}
}

func wdBook(extra ...*refdata.Skill) *withdrawBook {
	return &withdrawBook{
		known:     append(wdChain(), extra...),
		masteries: map[int64]int{wdMastery: 10},
		country:   0, // China: holds 257
		gold:      1_000_000,
		potions:   10,
		goldMin:   7,
		upCost:    func(l int) int { return l + 1 },
	}
}

var (
	flagsHerbalist, _ = WithdrawFlags(PotionHerbalist)
	flagsMall, _      = WithdrawFlags(PotionRestoration)
)

func TestWithdrawFlagsThreePotions(t *testing.T) {
	for code, want := range map[string]int{
		PotionHerbalist: 3, "item_qsp_all_potion_1_01": 3, PotionRestoration: 6, PotionOldWoman: 6,
	} {
		if got, ok := WithdrawFlags(code); !ok || got != want {
			t.Errorf("%s: flags %d %v, want %d", code, got, ok, want)
		}
	}
	for _, code := range []string{"ITEM_EVENT_SKILL_RESTORATION_POTION", "ITEM_QSP_ALL_POTION_2_01", "", "ITEM_ETC_HP_POTION_01"} {
		if _, ok := WithdrawFlags(code); ok {
			t.Errorf("%q accepted, want no answer", code)
		}
	}
}

func TestWithdrawRefundArithmetic(t *testing.T) {
	for _, c := range []struct{ sp, herb, full int }{{0, 0, 0}, {9, 8, 9}, {10, 8, 10}, {60, 48, 60}, {99, 80, 99}, {1, 1, 1}, {5, 4, 5}} {
		if got := skill.WithdrawRefund(c.sp, false); got != c.herb {
			t.Errorf("80%% of %d: %d, want %d", c.sp, got, c.herb)
		}
		if got := skill.WithdrawRefund(c.sp, true); got != c.full {
			t.Errorf("100%% of %d: %d, want %d", c.sp, got, c.full)
		}
	}
}

func TestSkillWithdrawRefusals(t *testing.T) {
	for _, c := range []struct {
		name   string
		book   *withdrawBook
		id     int64
		target int
		flags  int
		want   uint16
	}{
		{"not learned", wdBook(), 999, 0, flagsMall, skill.WithdrawFailNotLearn},
		{"a lower level of a learned group", wdBook(), 102, 0, flagsMall, skill.WithdrawFailNotLearn},
		{"target at the level", wdBook(), 103, 3, flagsMall, skill.WithdrawFailInvalidLevel},
		{"target above the level", wdBook(), 103, 5, flagsMall, skill.WithdrawFailInvalidLevel},
		{"no gold table: a zero cost", func() *withdrawBook { b := wdBook(); b.goldMin = 0; return b }(), 103, 2, flagsHerbalist, skill.WithdrawFailUnknown},
		{"short of gold", func() *withdrawBook { b := wdBook(); b.gold = 100; return b }(), 103, 2, flagsHerbalist, skill.WithdrawFailNotEnoughGold},
		{"short of potions", func() *withdrawBook { b := wdBook(); b.potions = 1; return b }(), 103, 1, flagsMall, skill.WithdrawFailNotEnoughItem},
		{"forget a needed group", wdBook(wdDependentRow()), 103, 0, flagsMall, skill.WithdrawFailDependency},
		{"below a needed level", wdBook(wdDependentRow()), 103, 1, flagsMall, skill.WithdrawFailDependency},
		{"a row that costs nothing", &withdrawBook{known: []*refdata.Skill{{ID: 9, GroupID: 9, BasicLevel: 1}}, potions: 5}, 9, 0, flagsMall, skill.WithdrawFailUnknown},
		{"the target level not held", &withdrawBook{known: []*refdata.Skill{{ID: 103, GroupID: wdGroup, BasicLevel: 3, ReqLearnSP: 30}}, potions: 5}, 103, 1, flagsMall, skill.WithdrawFailUnknown},
	} {
		if got, _ := c.book.skill(c.id, c.target, c.flags); got != c.want {
			t.Errorf("%s: 0x%04x, want 0x%04x", c.name, got, c.want)
		}
	}
	// Gold is tested before the levels, potions before the dependency.
	b := wdBook(wdDependentRow())
	b.gold, b.potions = 0, 0
	if got, _ := b.skill(103, 0, flagsHerbalist); got != skill.WithdrawFailNotEnoughGold {
		t.Errorf("gold first: 0x%04x", got)
	}
	if got, _ := b.skill(103, 0, flagsMall); got != skill.WithdrawFailNotEnoughItem {
		t.Errorf("potions before the dependency: 0x%04x", got)
	}
}

func TestSkillWithdrawPlans(t *testing.T) {
	// Forget the whole chain at the herbalist: 3 potions, gold per link
	// trunc((m/10+1) * 7*100 + 0.5) for m = 1, 3, 5 = 770 + 910 + 1050, and
	// 80 % of 60 SP.
	code, p := wdBook().skill(103, 0, flagsHerbalist)
	if code != skill.WithdrawOK || p.n != 3 || p.cost != 2730 || p.sp != 48 || p.newID != 0 || len(p.removed) != 3 {
		t.Fatalf("forget at the herbalist: 0x%04x %+v", code, p)
	}
	// The same with the bag potion: no gold, the whole SP.
	code, p = wdBook().skill(103, 0, flagsMall)
	if code != skill.WithdrawOK || p.cost != 0 || p.sp != 60 {
		t.Fatalf("forget with the bag potion: 0x%04x %+v", code, p)
	}
	// Down to level 1: two levels, the level-1 row kept.
	code, p = wdBook().skill(103, 1, flagsHerbalist)
	if code != skill.WithdrawOK || p.n != 2 || p.newID != 101 || p.cost != 910+1050 || p.sp != 40 ||
		len(p.removed) != 2 || p.removed[0] != 102 || p.removed[1] != 103 {
		t.Fatalf("down to 1: 0x%04x %+v", code, p)
	}
	// The dependent skill needs level 2: down to 2 is allowed.
	if code, p = wdBook(wdDependentRow()).skill(103, 2, flagsMall); code != skill.WithdrawOK || p.newID != 102 || p.sp != 30 {
		t.Fatalf("down to the needed level: 0x%04x %+v", code, p)
	}
}

func TestMasteryWithdrawRules(t *testing.T) {
	for _, c := range []struct {
		name   string
		book   *withdrawBook
		id     int64
		target int
		flags  int
		want   uint16
	}{
		{"another race's mastery", wdBook(), 513, 0, flagsMall, skill.WithdrawFailNotLearn},
		{"target at the level", wdBook(), wdMastery, 10, flagsMall, skill.WithdrawFailInvalidLevel},
		{"short of gold", func() *withdrawBook { b := wdBook(); b.gold = 1; return b }(), wdMastery, 9, flagsHerbalist, skill.WithdrawFailNotEnoughGold},
		{"no gold table", func() *withdrawBook { b := wdBook(); b.goldMin = 0; return b }(), wdMastery, 9, flagsHerbalist, skill.WithdrawFailUnknown},
		{"short of potions", func() *withdrawBook { b := wdBook(); b.potions = 2; return b }(), wdMastery, 7, flagsMall, skill.WithdrawFailNotEnoughItem},
		{"a learned skill needs level 5", wdBook(), wdMastery, 4, flagsMall, skill.WithdrawFailDependency},
		{"a level-0 mastery", func() *withdrawBook { b := wdBook(); b.masteries = map[int64]int{}; return b }(), wdMastery, 0, flagsMall, skill.WithdrawFailUnknown},
	} {
		if got, _ := c.book.mastery(c.id, c.target, c.flags); got != c.want {
			t.Errorf("%s: 0x%04x, want 0x%04x", c.name, got, c.want)
		}
	}
	// 10 -> 5 at the herbalist: gold Σ L=5..9 trunc((L/10+1)*700+0.5), SP
	// Σ upCost(L) for L = 5..9 = 6+7+8+9+10 = 40, 80 % = 32.
	code, p := wdBook().mastery(wdMastery, 5, flagsHerbalist)
	if code != skill.WithdrawOK || p.n != 5 || p.cost != 1050+1120+1190+1260+1330 || p.sp != 32 {
		t.Fatalf("10 -> 5 at the herbalist: 0x%04x %+v", code, p)
	}
	if code, p = wdBook().mastery(wdMastery, 5, flagsMall); code != skill.WithdrawOK || p.cost != 0 || p.sp != 40 {
		t.Fatalf("10 -> 5 with the bag potion: 0x%04x %+v", code, p)
	}
	// 1 -> 0 refunds nothing (the first point was free) and is allowed.
	b := &withdrawBook{masteries: map[int64]int{wdMastery: 1}, potions: 1, upCost: func(l int) int { return l + 1 }}
	if code, p = b.mastery(wdMastery, 0, flagsMall); code != skill.WithdrawOK || p.sp != 0 || p.n != 1 {
		t.Fatalf("1 -> 0: 0x%04x %+v", code, p)
	}
	// 2 -> 0: the 1 -> 2 raise's cost back, two potions.
	b.masteries[wdMastery] = 2
	b.potions = 2
	if code, p = b.mastery(wdMastery, 0, flagsMall); code != skill.WithdrawOK || p.sp != 2 {
		t.Fatalf("2 -> 0: 0x%04x %+v", code, p)
	}
}

func TestWithdrawWireCodec(t *testing.T) {
	r := WithdrawRequest{PotionID: 0x01020304, ID: 0x0a0b0c0d, Target: 7}
	b := r.Encode()
	if !bytes.Equal(b, []byte{4, 3, 2, 1, 0x0d, 0x0c, 0x0b, 0x0a, 7}) {
		t.Fatalf("request % x", b)
	}
	if got, ok := DecodeWithdrawRequest(b); !ok || got != r {
		t.Fatalf("decode %+v %v", got, ok)
	}
	if _, ok := DecodeWithdrawRequest(b[:8]); ok {
		t.Fatal("a short request decoded")
	}
	if got := EncodeWithdrawFail(0x7806); !bytes.Equal(got, []byte{2, 0x06, 0x78}) {
		t.Fatalf("fail % x", got)
	}
	if got := EncodeSkillWithdrawOK(101); !bytes.Equal(got, []byte{1, 101, 0, 0, 0}) {
		t.Fatalf("skill ok % x", got)
	}
	if got := EncodeMasteryWithdrawOK(257, 5); !bytes.Equal(got, []byte{1, 1, 1, 0, 0, 5}) {
		t.Fatalf("mastery ok % x", got)
	}
	sp := charmsg.EncodeSkillPoints(70, true)
	if !bytes.Equal(sp, []byte{2, 70, 0, 0, 0, 1}) {
		t.Fatalf("0x304E kind 2 % x", sp)
	}
	if total, show, err := charmsg.DecodeSkillPoints(sp); err != nil || total != 70 || !show {
		t.Fatalf("decode kind 2: %d %v %v", total, show, err)
	}
}

// wdItems is the three potions and one other item.
type wdItems struct{}

func (wdItems) GetItem(_ context.Context, id int64) (*refdata.Item, error) {
	switch id {
	case 3001:
		return &refdata.Item{ID: 3001, CodeName: PotionHerbalist, TypeID1: 3, TypeID2: 3, TypeID3: 9}, nil
	case 3002:
		return &refdata.Item{ID: 3002, CodeName: PotionRestoration, TypeID1: 3, TypeID2: 3, TypeID3: 13}, nil
	case 3003:
		return &refdata.Item{ID: 3003, CodeName: "ITEM_ETC_SYNTHETIC", TypeID1: 3, TypeID2: 3, TypeID3: 13}, nil
	}
	return nil, errors.New("no such item")
}

// The withdrawal over a real socket: the herbalist's line opens the window
// only with the potion; an unknown potion gets no answer; a refusal is
// {2, code}; a success uses the potions, sends the bag, the SP (0x304E kind
// 2) and {1, id}, and the stores hold the result.
func TestSkillWithdrawOverTheWire(t *testing.T) {
	ctx := context.Background()
	// No level table: the gold minimum is 0 and the mastery costs are the
	// disclosed fallback (masteryUpCost).
	savedTable := levelTable
	levelTable = nil
	t.Cleanup(func() { levelTable = savedTable })
	accounts := account.NewMemStore()
	chars := character.NewMemStore()
	accounts.Add("Wdr", "pw")
	if _, err := chars.Create(ctx, 1, "Wdr"); err != nil {
		t.Fatal(err)
	}
	hub := world.NewHub()
	npc := npcAt(7, 100, 0, npcspawn.FromNest)
	npc.Code = "NPC_CH_POTION"
	npc.Shop = true
	npc.Flags, npc.Interact = npcspawn.FlagInteractions, []byte{1, 2}
	installNPCsForTest(t, npc)
	inv := inventory.NewMemStore(nil)
	skills := skill.NewMemStore()
	refs := mapSkillRef{}
	for _, r := range append(wdChain(), wdDependentRow()) {
		refs[r.ID] = r
	}
	d := SkillWithdrawDeps{Chars: chars, Inv: inv, Items: wdItems{}, Refs: refs, Skills: skills, Hub: hub}
	t.Cleanup(func() { withdrawRT.Store(nil) })
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, nil, hub), NPCTalkHandler(hub, trade.NewHub()),
		SkillWithdrawHandler(d))
	srv := &gateway.Server{Addr: freeAddr(t), Handle: handle}
	sctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.ListenAndServe(sctx)
	conn := dialTestServer(t, srv.Addr)
	t.Cleanup(func() { conn.Close() })
	c := &chatClient{t: t, conn: conn, r: bufio.NewReader(conn)}
	c.send(OpLogin, (&LoginRequest{Username: "Wdr", Password: "pw"}).Encode())
	if lr, err := DecodeLoginResult(c.next(OpLoginResult).Data); err != nil || !lr.OK {
		t.Fatalf("login: %v %+v", err, lr)
	}
	c.send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Wdr"}).Encode())
	if er, err := DecodeEnterWorldResult(c.next(OpEnterWorldResult).Data); err != nil || !er.OK {
		t.Fatalf("enter: %v %+v", err, er)
	}
	e, ok := hub.FindByName("Wdr")
	if !ok {
		t.Fatal("not in the world")
	}
	cid := e.CharacterID
	t.Cleanup(func() { ForgetNPCInteraction(e.Session.ID()) })
	for _, id := range []int64{101, 102, 103} {
		if err := skills.Learn(ctx, cid, id); err != nil {
			t.Fatal(err)
		}
	}

	// The herbalist's line at level 20: no potion, no window; with one, 0x3204.
	hub.SetLevel(cid, 20)
	uid := npc.UID
	c.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
	c.next(npctalk.OpSelectResult)
	c.send(npctalk.OpOpen, npctalk.EncodeOpen(uid, npctalk.IDWithdrawSkill))
	c.next(npctalk.OpOpenResult)
	c.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
	if p := wdNextAny(c); p.Opcode != npctalk.OpEndResult {
		t.Fatalf("without the potion 0x%04x came before the end's answer", p.Opcode)
	}
	if err := inv.AddItem(ctx, cid, 3001, 1); err != nil {
		t.Fatal(err)
	}
	c.send(npctalk.OpSelect, npctalk.EncodeEntity(uid))
	c.next(npctalk.OpSelectResult)
	c.send(npctalk.OpOpen, npctalk.EncodeOpen(uid, npctalk.IDWithdrawSkill))
	c.next(npctalk.OpOpenResult)
	if p := c.next(OpSkillWithdrawWindow); len(p.Data) != 0 {
		t.Fatalf("0x3204 carries % x, want nothing", p.Data)
	}
	c.send(npctalk.OpEnd, npctalk.EncodeEntity(uid))
	c.next(npctalk.OpEndResult)

	// An item that is not a potion: no answer. A refusal next is the first
	// answer read: two levels with one bag potion held.
	if err := inv.AddItem(ctx, cid, 3002, 1); err != nil {
		t.Fatal(err)
	}
	c.send(OpSkillWithdraw, WithdrawRequest{PotionID: 3003, ID: 103, Target: 0}.Encode())
	c.send(OpSkillWithdraw, WithdrawRequest{PotionID: 3002, ID: 103, Target: 1}.Encode())
	if got := c.next(OpSkillWithdrawResult).Data; !bytes.Equal(got, EncodeWithdrawFail(skill.WithdrawFailNotEnoughItem)) {
		t.Fatalf("two levels on one potion: % x", got)
	}
	// One level with the bag potion: the potion goes, the SP comes back
	// whole, level 2 is what is left.
	c.send(OpSkillWithdraw, WithdrawRequest{PotionID: 3002, ID: 103, Target: 2}.Encode())
	c.next(OpInventoryListResult)
	spMsg := c.next(charmsg.OpCharInfo).Data
	if total, _, err := charmsg.DecodeSkillPoints(spMsg); err != nil || total != 30 {
		t.Fatalf("0x304E kind 2: %d %v", total, err)
	}
	if got := c.next(OpSkillWithdrawResult).Data; !bytes.Equal(got, EncodeSkillWithdrawOK(102)) {
		t.Fatalf("success: % x", got)
	}
	if known, _ := skills.Knows(ctx, cid, 103); known {
		t.Fatal("level 3 still known")
	}
	if known, _ := skills.Knows(ctx, cid, 102); !known {
		t.Fatal("level 2 forgotten")
	}
	if _, n := potionStacks(ctx, inv, cid, 3002); n != 0 {
		t.Fatalf("%d bag potions left", n)
	}
	// The mastery: not held by this race is 0x7801 on 0xB203.
	c.send(OpMasteryWithdraw, WithdrawRequest{PotionID: 3001, ID: 513, Target: 0}.Encode())
	if got := c.next(OpMasteryWithdrawResult).Data; !bytes.Equal(got, EncodeWithdrawFail(skill.WithdrawFailNotLearn)) {
		t.Fatalf("another race's mastery: % x", got)
	}
	// 3 -> 2 with the herbalist's potion: no gold table loaded here, so the
	// cost is 0 and the engine's answer is 0x7803.
	if err := skills.SetMasteryLevel(ctx, cid, wdMastery, 3); err != nil {
		t.Fatal(err)
	}
	c.send(OpMasteryWithdraw, WithdrawRequest{PotionID: 3001, ID: wdMastery, Target: 2}.Encode())
	if got := c.next(OpMasteryWithdrawResult).Data; !bytes.Equal(got, EncodeWithdrawFail(skill.WithdrawFailUnknown)) {
		t.Fatalf("no gold table: % x", got)
	}
	// Level 2's skill needs mastery 3: down to 2 is refused, a forget of the
	// skill first lets it go.
	if err := inv.AddItem(ctx, cid, 3002, 5); err != nil {
		t.Fatal(err)
	}
	c.send(OpMasteryWithdraw, WithdrawRequest{PotionID: 3002, ID: wdMastery, Target: 2}.Encode())
	if got := c.next(OpMasteryWithdrawResult).Data; !bytes.Equal(got, EncodeWithdrawFail(skill.WithdrawFailDependency)) {
		t.Fatalf("mastery below a skill's need: % x", got)
	}
	c.send(OpSkillWithdraw, WithdrawRequest{PotionID: 3002, ID: 102, Target: 0}.Encode())
	if got := c.next(OpSkillWithdrawResult).Data; !bytes.Equal(got, EncodeSkillWithdrawOK(102)) {
		t.Fatalf("forget: % x (the removed id)", got)
	}
	c.send(OpMasteryWithdraw, WithdrawRequest{PotionID: 3002, ID: wdMastery, Target: 2}.Encode())
	if got := c.next(OpMasteryWithdrawResult).Data; !bytes.Equal(got, EncodeMasteryWithdrawOK(wdMastery, 2)) {
		t.Fatalf("mastery 3 -> 2: % x", got)
	}
	if lv, _ := skills.MasteryLevels(ctx, cid); lv[wdMastery] != 2 {
		t.Fatalf("mastery level %d, want 2", lv[wdMastery])
	}
	// SP: 30 (level 3) + 30 (levels 1-2) + masteryUpCost(2) with no table
	// (the disclosed fallback 2+1 = 3).
	if sp, _ := skills.SkillPoints(ctx, cid); sp != 63 {
		t.Fatalf("skill points %d, want 63", sp)
	}
	if _, n := potionStacks(ctx, inv, cid, 3002); n != 2 {
		t.Fatalf("%d bag potions left, want 2", n)
	}
}

// wdNextAny is the next packet whatever its opcode.
func wdNextAny(c *chatClient) *proto.Packet {
	c.t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	p, err := proto.Read(c.r, nil, nil)
	if err != nil {
		c.t.Fatalf("reading: %v", err)
	}
	return p
}
