package session

import (
	"bufio"
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// The skill gate's row 13 (s:0x58e186): an offensive skill cast from a town
// is refused 0x3018 ITS_NOT_A_BATTLE_FIELD before its costs are taken.
func TestOffensiveSkillRefusedFromTown(t *testing.T) {
	savedItems, savedGroups := itemCooldowns, skillGroupCooldowns
	t.Cleanup(func() { itemCooldowns, skillGroupCooldowns = savedItems, savedGroups })
	itemCooldowns = newItemCooldownTracker()
	skillGroupCooldowns = itemCooldowns
	installTowns674(t, [][2]int{{97, 168}}, [][2]int{{96, 168}})

	ctx := context.Background()
	accounts := account.NewMemStore()
	accounts.Add("alice", "hunter2")
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatalf("creating character: %v", err)
	}
	defer keepUp.Cancel(c.ID)

	row := &refdata.Skill{ReqLearnSP: 1, ID: 70, BasicLevel: 1, ReuseDelayMs: 60000,
		ConsumeMP: 5, AttackPercent: 100, AttackType: 5, Offensive: true}
	aimed := &refdata.Skill{ReqLearnSP: 1, ID: 71, BasicLevel: 1, ReuseDelayMs: 60000,
		ConsumeMP: 5, AttackPercent: 100, AttackType: 5, Offensive: true, TargetRequired: true}
	activityOne := &refdata.Skill{ReqLearnSP: 1, ID: 72, BasicLevel: 1, ReuseDelayMs: 60000,
		ConsumeMP: 5, AttackPercent: 100, AttackType: 5, Offensive: true, Activity: 1}
	questActivityOne := &refdata.Skill{ReqLearnSP: 1, ID: 73, BasicLevel: 1, ReuseDelayMs: 60000,
		ConsumeMP: 5, AttackPercent: 100, AttackType: 5, Offensive: true, Activity: 1, Qest: true}
	ref := itemsAndSkills{skills: map[int64]*refdata.Skill{70: row, 71: aimed, 72: activityOne, 73: questActivityOne}}
	eq := fixedEquipment{}
	inv := inventory.NewMemStore(ref)
	quests := quest.NewMemStore()
	skills := skill.NewMemStore()
	for _, id := range []int64{row.ID, aimed.ID, activityOne.ID, questActivityOne.ID} {
		if err := skills.Learn(ctx, c.ID, id); err != nil {
			t.Fatalf("Learn %d: %v", id, err)
		}
	}
	hub := world.NewHub()
	monsters := combat.NewHub()
	monster := monsters.Spawn("jangan", "Mangyang", 20, 0, 0, 1000, 0, 0, 0)
	mp := mana.NewTracker()

	handle := gateway.Chain(
		LoginHandler(accounts),
		WorldHandler(chars, eq, hub),
		UseSkillHandler(chars, eq, ref, skills, hub, monsters, quests, inv, ref, nil, mp, nil),
	)
	addr, cleanup := startTestServer(t, handle)
	defer cleanup()
	conn := dialTestServer(t, addr)
	defer conn.Close()
	r := bufio.NewReader(conn)

	write := func(opcode uint16, data []byte) {
		t.Helper()
		if err := proto.Write(conn, &proto.Packet{Opcode: opcode, Data: data}, nil, nil); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	read := func() *proto.Packet {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		p, err := proto.Read(r, nil, nil)
		if err != nil {
			t.Fatalf("reading: %v", err)
		}
		return p
	}
	write(OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(read().Data); err != nil || !lr.OK {
		t.Fatalf("login failed: err=%v result=%+v", err, lr)
	}
	write(OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	if ewr, err := DecodeEnterWorldResult(read().Data); err != nil || !ewr.OK {
		t.Fatalf("enter world failed: err=%v result=%+v", err, ewr)
	}
	if e, ok := hub.EntityByCharacterID(c.ID); !ok || !inTownAt(e) {
		t.Fatalf("the character did not enter a town region: %+v, %v", e, ok)
	}

	cast := func(id int64) *AttackResult {
		t.Helper()
		write(OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: id, TargetMonsterID: monster.ID}).Encode())
		for {
			p := read()
			if p.Opcode != OpAttackResult {
				continue
			}
			ar, err := DecodeAttackResult(p.Data)
			if err != nil {
				t.Fatalf("DecodeAttackResult: %v", err)
			}
			return ar
		}
	}
	if ar := cast(row.ID); ar.Error != skillTownRefusal {
		t.Fatalf("untargeted offensive cast from town: %+v, want %q", ar, skillTownRefusal)
	}
	if ar := cast(questActivityOne.ID); ar.Error != skillTownRefusal {
		t.Fatalf("quest Activity 1 cast from town: %+v, want %q", ar, skillTownRefusal)
	}
	if ar := cast(aimed.ID); ar.Error == skillTownRefusal {
		t.Fatalf("aimed skill at a monster was refused by the town rule: %+v", ar)
	}
	if ar := cast(activityOne.ID); ar.Error == skillTownRefusal {
		t.Fatalf("Activity 1 row without qest was refused by the town rule: %+v", ar)
	}
	if id, ok := hub.EntityByCharacterID(c.ID); ok {
		if !offensiveSkillFromTown(row, id) {
			t.Error("the helper agrees the caster is in town")
		}
		if offensiveSkillFromTown(&refdata.Skill{Offensive: false}, id) {
			t.Error("a non-offensive row is not refused by the town rule")
		}
	}
}
