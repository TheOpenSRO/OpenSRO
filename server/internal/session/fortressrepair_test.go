package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Aria's guild holds fortress 1, whose tower 5 is damaged and gate 6 whole.
func TestFortressRepair1062(t *testing.T) {
	f := startFortress1055(t)
	ctx := context.Background()
	aide := npcAt(9, 100, 0, npcspawn.FromNest)
	aide.Code, aide.Flags, aide.Interact = "NPC_T_AIDE", npcspawn.FlagInteractions, []byte{siege.BattleAideInteraction}
	installNPCsForTest(t, aide)
	field := &fortressField{hub: f.hub, monsters: combat.NewHub(), battles: map[int64]*siege.Battle{}, objects: map[string]gameworld.FortressObject{
		"T_01": {ID: 11, Code: "T_01", Kind: 2, MaxHP: 1000, RepairGold: 2000, Gold: 100, GP: 10, Up: [4]string{"L_02", "D_02"}},
		"L_02": {ID: 12, Code: "L_02", Kind: 2, MaxHP: 2000, Down: "T_01"},
		"D_02": {ID: 13, Code: "D_02", Kind: 2, MaxHP: 3000, ReqLevel: 1, Minutes: 60, Gold: 1, Up: [4]string{"D_03"}, Down: "T_01"},
		"D_03": {ID: 14, Code: "D_03", Kind: 2, MaxHP: 4000, ReqLevel: 200, Down: "D_02"},
	}}
	stand := func() *fortressStruct {
		s := &fortressStruct{fortress: 1, uid: fortressUIDBase + 5, codeName: "T_01", refID: 11, Struct: siege.Struct{ID: 5, Kind: siege.GuardTower, Level: 1, HP: 1000, MaxHP: 1000}}
		field.structs = []*fortressStruct{s}
		field.monsters.SpawnStructure(combat.Monster{ID: int64(s.uid), HP: 1000, MaxHP: 1000})
		return s
	}
	s := stand()
	fortressStanding.Store(field)
	at := time.Unix(1_000_000, 0)
	oldNow, oldTimes := fortressNow, fortressTimes.Load()
	fortressNow = func() time.Time { return at }
	fortressTimes.Store(nil)
	t.Cleanup(func() { fortressStanding.Store(nil); fortressNow = oldNow; fortressTimes.Store(oldTimes) })

	id := func(n uint32, more ...byte) []byte { return append(binary.LittleEndian.AppendUint32(nil, n), more...) }
	want := func(what string, cmd byte, body, answer []byte) {
		t.Helper()
		if got := f.ask(t, f.connA, f.rA, aide.UID, cmd, 1, body...); !bytes.Equal(got, answer) {
			t.Errorf("%s: % x, want % x", what, got, answer)
		}
	}
	refused := func(what string, cmd byte, body []byte, code uint16) {
		t.Helper()
		want(what, cmd, body, siege.EncodeRefusal(cmd, code))
	}
	gold := func() int64 { c, _ := f.chars.GetByID(ctx, f.aria); return c.Gold }
	setGold := func(n int64) {
		if err := f.chars.AddGold(ctx, f.aria, n-gold()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.ask(t, f.connB, f.rB, aide.UID, siege.CmdRepair, 1, id(5)...); !bytes.Equal(got, siege.EncodeRefusal(siege.CmdRepair, siege.ErrNotOwner)) {
		t.Errorf("a stranger: % x", got)
	}

	// Repair.
	setGold(1999)
	refused("whole", siege.CmdRepair, id(5), siege.ErrRepairWhole)
	refused("no such one", siege.CmdRepair, id(9), siege.ErrRepairUnknown)
	s.HP, s.State = 0, siege.StateBroken
	refused("damaged", siege.CmdUpgrade, id(5, 0), siege.ErrUpgradeDamaged)
	setGold(1997)
	refused("too little gold", siege.CmdRepair, id(5), siege.ErrRepairGold)
	setGold(1999)
	want("repair", siege.CmdRepair, id(5), siege.EncodeRepaired(1, 5, 1000))
	if m, _ := field.monsters.Get(int64(s.uid)); gold() != 1 || s.HP != 1000 || s.Broken() || m.HP != 1000 {
		t.Errorf("after the repair: gold %d, %+v, hub %d", gold(), s.Struct, m.HP)
	}

	// Upgrade to the tower's second class.
	refused("no such class", siege.CmdUpgrade, id(5, 2), siege.ErrUpgradeClass)
	refused("no gold", siege.CmdUpgrade, id(5, 1), siege.ErrUpgradeGold)
	setGold(1000)
	refused("no GP", siege.CmdUpgrade, id(5, 1), siege.ErrUpgradeGP)
	if err := guildOps.Load().guilds.AddPoints(ctx, guildOfCharacter(ctx, f.aria).ID, f.aria, 15); err != nil {
		t.Fatal(err)
	}
	want("upgrade", siege.CmdUpgrade, id(5, 1), siege.EncodeUpgraded(1, 5, 1))
	m, _ := field.monsters.Get(int64(s.uid))
	if g := guildOfCharacter(ctx, f.aria); gold() != 900 || g.GatheredSP != 5 || s.codeName != "D_02" || s.Level != 2 || s.HP != 3000 || m.MaxHP != 3000 || m.RefObjID != 13 {
		t.Errorf("after the upgrade: gold %d, GP %d, %s %+v, hub %+v", gold(), g.GatheredSP, s.codeName, s.Struct, m)
	}
	refused("the level", siege.CmdUpgrade, id(5, 0), siege.ErrUpgradeLevel)
	want("the waits", siege.CmdUpgrades, nil, siege.EncodeUpgrades(1, []siege.Wait{{ID: 5, Left: time.Hour}}))
	o := field.objects["D_03"]
	o.ReqLevel = 0
	field.objects["D_03"] = o
	refused("too soon", siege.CmdUpgrade, id(5, 0), siege.ErrUpgradeEarly)

	// It outlives a restart, and a lost war takes its class.
	s = stand()
	loadFortressStructs(ctx)
	if s.codeName != "D_02" || s.HP != 3000 || !s.made.Equal(at) {
		t.Errorf("after a restart: %s %+v %v", s.codeName, s.Struct, s.made)
	}
	if hp := field.maxHP(1)(siege.GuardTower, 1); hp != 1000 {
		t.Errorf("the lowest level's health: %d", hp)
	}
	s.Level = 1
	field.show(s)
	if s.codeName != "T_01" || s.HP != 1000 {
		t.Errorf("a level lower: %s %+v", s.codeName, s.Struct)
	}
}
