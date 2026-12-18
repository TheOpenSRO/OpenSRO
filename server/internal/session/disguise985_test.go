package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestDisguiseCopiesAppearanceOnly(t *testing.T) {
	w := startFriendWorld(t)
	id := w.aria.id
	source := w.bram.id
	req := &UseSkillRequest{SkillID: skCopyLook, TargetType: TargetCharacter, HasTargetType: true, TargetMonsterID: id}
	if ar := w.cast(t, req); ar.Error == "" {
		t.Fatal("accepted self")
	}
	req.TargetMonsterID = source
	w.hub.SetLevel(source, 31)
	if ar := w.cast(t, req); ar.Error == "" {
		t.Fatal("accepted a higher-level target")
	}
	w.hub.SetLevel(source, 30)
	if err := w.chars.SetGender(context.Background(), source, character.GenderChinaWoman); err != nil {
		t.Fatal(err)
	}
	e, _ := w.hub.EntityByCharacterID(source)
	w.hub.ChangeZone(e.Session, e.Zone, world.Position{X: e.Pos.X + 1000})
	if ar := w.cast(t, req); ar.Error != "too far away" {
		t.Fatalf("range refused with %q", ar.Error)
	}
	w.hub.ChangeZone(e.Session, e.Zone, e.Pos)
	if ar := w.cast(t, req); ar.Error != "" {
		t.Fatalf("valid copy failed: %s", ar.Error)
	}
	var snapshot string
	for _, cl := range []*friendClient{w.aria, w.bram} {
		bs, err := DecodeBuffStart(cl.expect(t, OpBuffStart).Data)
		if err != nil || bs.OwnerID != id || bs.Disguise == "" {
			t.Fatalf("bad buff: %+v %v", bs, err)
		}
		if snapshot != "" && snapshot != bs.Disguise {
			t.Fatal("different looks")
		}
		snapshot = bs.Disguise
	}
	s, err := DecodeEntityEntered([]byte(snapshot))
	if err != nil || !s.HasModel || s.Gender != character.GenderChinaWoman || s.CharacterID != 0 || s.Name != "" || s.X != 0 || s.Y != 0 || s.Z != 0 {
		t.Fatalf("not an anonymous outfit: %+v, %v", s, err)
	}
	if transformActive(source) || !transformActive(id) {
		t.Fatal("wrong transform owner")
	}
	rec := buffBooks.Active(id)[0]
	late, err := DecodeBuffStart(buffStartPacket(rec, time.Now(), 0))
	if err != nil || late.Disguise != snapshot {
		t.Fatal("late observer lost the snapshot")
	}
	if ar := w.cast(t, &UseSkillRequest{SkillID: skIllusion, TargetType: TargetNone, HasTargetType: true}); ar.Error != "" {
		t.Fatalf("illusion failed: %s", ar.Error)
	}
	end, err := DecodeBuffEnd(w.bram.expect(t, OpBuffEnd).Data)
	if err != nil || len(end.Tokens) != 1 || end.Tokens[0] != rec.Token {
		t.Fatal("old copy survived a new skill")
	}
	bs, err := DecodeBuffStart(w.bram.expect(t, OpBuffStart).Data)
	if err != nil || bs.Disguise != "" || !transformActive(id) {
		t.Fatal("illusion must block Berserk without copying another player")
	}
	expireBuffs(w.hub, time.Now().Add(time.Minute))
	if transformActive(id) {
		t.Fatal("illusion survived expiry")
	}
}

func TestDisguiseOnlyPublicSlots(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Sample")
	if err != nil {
		t.Fatal(err)
	}
	eq := fixedEquipment{worn: []equipment.Equipped{
		{Slot: equipment.SlotWeapon, ItemID: 110, Model: 120, OptLevel: 6, AdvElixir: 2},
		{Slot: equipment.SlotRingLeft, ItemID: 300},
		{Slot: equipment.SlotJobSuit, ItemID: 400},
	}}
	raw, err := disguiseSnapshot(ctx, chars, eq, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := DecodeEntityEntered([]byte(raw))
	if err != nil || len(out.Equipped) != 1 || out.EquippedIn(equipment.SlotWeapon) != 120 || out.Equipped[0].Plus != 8 {
		t.Fatalf("public slots %+v %v", out, err)
	}
}
