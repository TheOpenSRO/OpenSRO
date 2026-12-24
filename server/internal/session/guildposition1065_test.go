package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Aria's guild holds fortress 1; Bram joins it.
func TestGuildPositions1065(t *testing.T) {
	f := startFortress1055(t)
	ctx := context.Background()
	g := guildOfCharacter(ctx, f.aria)
	d := guildOps.Load()
	if _, err := d.guilds.Join(ctx, g.ID, f.bram, "Bram"); err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1_000_000, 0)
	oldNow, oldTimes := fortressNow, fortressTimes.Load()
	fortressNow = func() time.Time { return at }
	fortressTimes.Store(nil)
	t.Cleanup(func() { fortressNow = oldNow; fortressTimes.Store(oldTimes) })

	req := func(to int64, position byte) []byte {
		return append(binary.LittleEndian.AppendUint32(nil, uint32(to)), position)
	}
	give := func(what string, to int64, position byte, code uint16) {
		t.Helper()
		want := append(append(binary.LittleEndian.AppendUint32([]byte{1}, uint32(f.aria)), uidBytes(to)...), position)
		if code != 0 {
			want = guild.EncodeFail(code)
		}
		f.send(t, f.connA, guild.OpPosition, req(to, position))
		if got := nextOp(t, f.connA, f.rA, guild.OpPositionResult).Data; !bytes.Equal(got, want) {
			t.Fatalf("%s: % x, want % x", what, got, want)
		}
	}
	f.send(t, f.connB, guild.OpPosition, req(f.bram, siege.SiegeEngineer))
	if got := nextOp(t, f.connB, f.rB, guild.OpPositionResult).Data; !bytes.Equal(got, guild.EncodeFail(guild.CodePermissionDenied)) {
		t.Fatalf("a member's own: % x", got)
	}
	give("a stranger", 999_999, siege.SiegeEngineer, 3)
	give("nothing to take", f.bram, guild.SiegeNone, guild.CodePositionNone)
	give("a second commander", f.bram, guild.SiegeCommander, guild.CodePositionMaster)
	give("the master's", f.aria, guild.SiegeNone, guild.CodePositionMaster)
	give("the master", f.aria, siege.SiegeEngineer, guild.CodePositionHeld)
	give("no such one", f.bram, 3, guild.CodeFailed)

	hammer := &refdata.Item{TypeID1: 3, TypeID2: 1, TypeID3: 6, TypeID4: 16, Param5: 35}
	if mayWieldFortressWeapon(ctx, f.bram, hammer) || !mayWieldFortressWeapon(ctx, f.aria, hammer) {
		t.Error("a hammer before the position")
	}
	give("an engineer", f.bram, siege.SiegeEngineer, 0)
	up := nextOp(t, f.connB, f.rB, guild.OpUpdate).Data
	if want := append(append([]byte{guild.UpdateMember}, uidBytes(f.bram)...), guild.MemberFieldSiege, siege.SiegeEngineer); !bytes.Equal(up, want) {
		t.Errorf("the members' news % x, want % x", up, want)
	}
	if !mayWieldFortressWeapon(ctx, f.bram, hammer) {
		t.Error("an engineer's hammer")
	}
	arms := itemsAndSkills{items: map[int64]*refdata.Item{19576: hammer}, skills: map[int64]*refdata.Skill{21228: {ID: 21228}}}
	held := fixedEquipment{worn: []equipment.Equipped{{Slot: equipment.SlotWeapon, ItemID: 19576, Durability: 50}}}
	if row, why := baseAttackOf(ctx, f.bram, held, arms); row == nil || why != "" {
		t.Errorf("an engineer's blow: %v, %q", row, why)
	}
	give("two at once", f.bram, siege.SiegeDeputy, guild.CodePositionHeld)
	give("taken back", f.bram, guild.SiegeNone, 0)
	if row, why := baseAttackOf(ctx, f.bram, held, arms); row != nil || why != siege.TextNotAllowed {
		t.Errorf("a blow with the hammer after the position went: %v, %q", row, why)
	}

	give("a producer", f.bram, siege.SiegeProducer, 0)
	if _, err := d.guilds.Join(ctx, g.ID, 77_001, "Cleo"); err != nil {
		t.Fatal(err)
	}
	give("a second producer", 77_001, siege.SiegeProducer, guild.CodePositionTaken)
	give("a deputy", 77_001, siege.SiegeDeputy, 0)

	// The fortress lost: the holder's positions go, a deputy stays.
	dropFortressPositions(ctx, g.ID)
	after := guildOfCharacter(ctx, f.aria)
	if b, _ := memberOf(after, f.bram); b.SiegeAuthority != guild.SiegeNone {
		t.Errorf("the producer keeps %d", b.SiegeAuthority)
	}
	if c, _ := memberOf(after, 77_001); c.SiegeAuthority != siege.SiegeDeputy {
		t.Errorf("the deputy is %d", c.SiegeAuthority)
	}
	if err := f.store.SetOwner(ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	give("without a fortress", f.bram, siege.SiegeProducer, guild.CodePositionNoFort)
	give("an engineer needs none", f.bram, siege.SiegeEngineer, 0)
}
