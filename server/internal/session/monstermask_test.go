package session

import (
	"bufio"
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// TestMaskOfTheMonster (round 1152, monstermask.go): a corpse goes into a
// mask once, the mask gives the monster's shape, speed and plain attack.
func TestMaskOfTheMonster(t *testing.T) {
	const (
		skMask, skShape, skBite = 1152001, 1152002, 1152003
		itMask                  = 1152100
		refTame, refHigh, refQ  = 501, 502, 503
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	prevAfter := swapCastAfter(func(_ time.Duration, f func()) { f() })
	defer swapCastAfter(prevAfter)
	prevSpecies := maskSpeciesOf.Load()
	defer maskSpeciesOf.Store(prevSpecies)
	SetMaskSpecies(func(id int64) (MaskSpecies, bool) {
		sp := MaskSpecies{RefObjID: id, CodeName: "MOB_TEST", Level: 1, TypeID4: 1, Skill: skBite, WalkSpeed: 12, RunSpeed: 33}
		switch id {
		case refHigh:
			sp.Level = 40
		case refQ:
			sp.TypeID4 = mobQuest
		case refTame:
		default:
			return MaskSpecies{}, false
		}
		return sp, true
	})
	accounts, chars, ref := account.NewMemStore(), character.NewMemStore(), refdata.NewMemStore()
	accounts.Add("alice", "pw")
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	// Its id is not the one 'mcap' names: the item is found by its code.
	if err := ref.ImportItems(ctx, []refdata.Item{{ID: itMask, CodeName: maskItemCode, MaxStack: 1, TypeID1: 3, TypeID2: 2, TypeID3: 2,
		CanUse: true, Desc1: "SKILL_TEST_SHAPE"}}); err != nil {
		t.Fatal(err)
	}
	if err := ref.ImportSkills(ctx, []refdata.Skill{
		{ID: skMask, GroupID: skMask, BasicLevel: 1, ReqLearnSP: 1, Activity: 2, TargetRequired: true, NoCombatParam: true, ZeroDamage: true,
			ParamWords: words(0, run("mcap", 20, 999))},
		{ID: skShape, GroupID: skShape, BasicCode: "SKILL_TEST_SHAPE", BasicLevel: 1, ActionKind: 3, DuraMs: 900000, NoCombatParam: true, ZeroDamage: true,
			ParamWords: words(3, run("msch", 1))},
		{ID: skBite, GroupID: skBite, BasicCode: "SKILL_TEST_BITE", BasicLevel: 1, Range: 30, AttackPercent: 100},
	}); err != nil {
		t.Fatal(err)
	}
	inv, skills := inventory.NewMemStore(ref), skill.NewMemStore()
	eq := equipment.NewMemStore(inv)
	if err := skills.Learn(ctx, c.ID, skMask); err != nil {
		t.Fatal(err)
	}
	hub, monsters := world.NewHub(), combat.NewHub()
	handle := gateway.Chain(LoginHandler(accounts), WorldHandler(chars, eq, hub),
		UseSkillHandler(chars, eq, ref, skills, hub, monsters, quest.NewMemStore(), inv, ref, nil, mana.NewTracker(), party.NewHub()),
		UseItemHandler(chars, inv, ref, nil, nil, nil, hub, nil, nil, nil, nil))
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	send := func(op uint16, data []byte, answer uint16) []byte {
		t.Helper()
		if err := proto.Write(conn, &proto.Packet{Opcode: op, Data: data}, nil, nil); err != nil {
			t.Fatal(err)
		}
		for {
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			p, err := proto.Read(r, nil, nil)
			if err != nil {
				t.Fatalf("waiting for %#x: %v", answer, err)
			}
			if p.Opcode == answer {
				return p.Data
			}
		}
	}
	send(OpLogin, (&LoginRequest{Username: "alice", Password: "pw"}).Encode(), OpLoginResult)
	send(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode(), OpEnterWorldResult)
	defer buffBooks.EndAll(c.ID)
	e, ok := hub.EntityByCharacterID(c.ID)
	if !ok {
		t.Fatal("not in the world")
	}
	spawn := func(refID int64, dx float64) int64 {
		m := monsters.SpawnSpecies(e.Zone, combat.Species{Name: "m", CodeName: "MOB_TEST", RefObjID: refID, Level: map[int64]int{refHigh: 40}[refID] + 1},
			e.Pos.X+dx, 0, e.Pos.Z, 10, 0, 0, 0)
		return m.ID
	}
	champion := func() int64 {
		return monsters.SpawnSpecies(e.Zone, combat.Species{Name: "m", CodeName: "MOB_TEST", RefObjID: refTame, Level: 1, Rarity: 1},
			e.Pos.X+10, 0, e.Pos.Z, 10, 0, 0, 0).ID
	}
	kill := func(id int64) int64 {
		t.Helper()
		if _, died, _, _, _ := damageMonsterWatched(hub, monsters, id, c.ID, 100); !died {
			t.Fatal("not dead")
		}
		return id
	}
	cast := func(id int64) string {
		t.Helper()
		res, err := DecodeAttackResult(send(OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skMask, TargetType: TargetEntity, HasTargetType: true, TargetMonsterID: id}).Encode(), OpAttackResult))
		if err != nil {
			t.Fatal(err)
		}
		return res.Error
	}
	masks := func() []inventory.Slot {
		slots, _ := inv.List(ctx, c.ID)
		return slots
	}

	for name, tc := range map[string]struct {
		id   int64
		want string
	}{
		"alive":     {spawn(refTame, 10), invalidTargetRefusal},
		"too high":  {kill(spawn(refHigh, 10)), maskLevelRefusal},
		"champion":  {kill(champion()), maskClassRefusal},
		"a quest's": {kill(spawn(refQ, 10)), invalidTargetRefusal},
		"unknown":   {kill(spawn(777, 10)), invalidTargetRefusal},
		"far":       {kill(spawn(refTame, 500)), "too far away"},
	} {
		if got := cast(tc.id); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	if len(masks()) != 0 {
		t.Fatal("a refused cast gave a mask")
	}
	corpse := kill(spawn(refTame, 10))
	if got := cast(corpse); got != "" {
		t.Fatalf("the capture: %q", got)
	}
	bag := masks()
	if len(bag) != 1 || bag[0].ItemID != itMask || bag[0].Variance != refTame {
		t.Fatalf("the bag: %+v", bag)
	}
	// The item's record names the monster (round 1153).
	if infos := slotItemInfos(ctx, bag, ref); len(infos) != 1 || !bytes.Equal(infos[0].Tail, []byte{refTame & 0xff, refTame >> 8, 0, 0}) {
		t.Errorf("the mask's record: %+v", infos)
	}
	if got := cast(corpse); got != invalidTargetRefusal {
		t.Errorf("a corpse caught twice: %q", got)
	}
	noteMonsterCorpse(combat.Monster{ID: 9001, RefObjID: refTame, Zone: e.Zone}, time.Now().Add(-monsterCorpseTime))
	if _, ok := corpseOf(9001, time.Now()); ok {
		t.Error("a corpse past its time")
	}

	// The use.
	use := func() *UseItemResult {
		t.Helper()
		res, err := DecodeUseItemResult(send(OpUseItem, (&UseItemRequest{CharacterName: "Aria", InventorySlot: int32(bag[0].Index)}).Encode(), OpUseItemResult))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	hub.SetLevel(c.ID, 0)
	if res := use(); res.Error != shapeLevelRefusal || len(masks()) != 1 {
		t.Fatalf("below the monster's level: %+v", res)
	}
	hub.SetLevel(c.ID, 20)
	foot := buffBooks.RunSpeed(c.ID)
	if _, _, refused, _ := buffBooks.Start(c.ID, buffSpec(hiddenSkill(1), c.ID), time.Now()); refused != buff.NotRefused {
		t.Fatalf("hide buff refused: %v", refused)
	}
	// A skill that does not start: 5, the mask and the hide stay. A row with
	// a capped stat cannot start while the skill stores are not set.
	shape, err := ref.GetSkill(ctx, skShape)
	if err != nil {
		t.Fatal(err)
	}
	failing := *shape
	failing.ParamWords = words(3, run("stri", 10, 50), run("msch", 1))
	if err := ref.ImportSkills(ctx, []refdata.Skill{failing}); err != nil {
		t.Fatal(err)
	}
	deps := periodicDeps.Swap(nil)
	res := use()
	periodicDeps.Store(deps)
	if res.Code != 5 || res.Remaining != 1 || transformActive(c.ID) || buffBooks.Sight(c.ID).Hide == 0 {
		t.Fatalf("a skill that does not start: %+v, hide %d", res, buffBooks.Sight(c.ID).Hide)
	}
	if left := masks(); len(left) != 1 || left[0].ItemID != itMask || left[0].Variance != refTame {
		t.Fatalf("the mask after a skill that did not start: %+v", left)
	}
	bag = masks()
	if err := ref.ImportSkills(ctx, []refdata.Skill{*shape}); err != nil {
		t.Fatal(err)
	}
	if res := use(); res.Error != "" || len(masks()) != 0 {
		t.Fatalf("the use: %+v, bag %v", res, masks())
	}
	if buffBooks.Sight(c.ID).Hide != 0 {
		t.Fatal("the monster capsule left the hide buff active")
	}
	sp, ok := shapeOf(c.ID)
	if !ok || sp.RefObjID != refTame || !transformActive(c.ID) {
		t.Fatalf("the shape: %+v %v", sp, ok)
	}
	look, err := DecodeEntityEntered([]byte(buffBooks.Active(c.ID)[0].Disguise))
	if err != nil || look.RefObjID != refTame || look.Gender != "MOB_TEST" {
		t.Errorf("the look: %+v %v", look, err)
	}
	if got := buffBooks.RunSpeed(c.ID); got != 33 || footWalkSpeed(c.ID) != 12 {
		t.Errorf("speeds %d / %v, want the monster's", got, footWalkSpeed(c.ID))
	}
	if row, refusal := baseAttackOf(ctx, c.ID, eq, ref); refusal != "" || row == nil || row.ID != skBite {
		t.Errorf("the plain attack: %+v %q", row, refusal)
	}
	for i := 0; i < 200; i++ {
		if d := shapeDamage(20); d < 100 || d >= 200 {
			t.Fatalf("a hit of %d at level 20", d)
		}
	}
	endMonsterShape(hub, c.ID)
	if _, ok := shapeOf(c.ID); ok || buffBooks.RunSpeed(c.ID) != foot {
		t.Errorf("after the end: speed %d, want %d", buffBooks.RunSpeed(c.ID), foot)
	}
}
