package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func rogueRow999(id int64, marker string, reach int) *refdata.Skill {
	r := &refdata.Skill{ID: id, GroupID: id, BasicLevel: 1, Mastery1: 257, ReqLearnSP: 1, ReqLearnRace: 3, Activity: 2, ActionKind: 3, Range: 150, NoCombatParam: true, ZeroDamage: true, TargetRequired: true, Lnks: true, LnksGroup: id, LnksMax: 1, DuraMs: 3000, Offensive: true, Nbuf: true}
	if marker == "hntp" {
		r.TargetAlly = true
		r.TargetParty = true
	}
	r.ParamWords = words(3, run("dura", r.DuraMs), run(marker), run("lnks", int(id), reach, 1, 1))
	return r
}

func TestScorn999(t *testing.T) {
	row := rogueRow999(999260, "hitm", 200)
	row.ParamWords = words(3, run("dura", 3000), run("hitm"), run("efr", 1, 2, 100, 3, 0, 8), run("lnks", 16, 200, 1, 1))
	w := startFriendWorld(t, row)
	w.waitForPair(t)
	a, b := w.aria.id, w.bram.id
	ctx := context.Background()
	primary, _ := w.hub.EntityByCharacterID(b)
	for i := 0; i < 4; i++ {
		id := int64(i + 3)
		p := primary.Pos
		p.X += float64(i + 1)
		sess := gateway.NewRemoteSession(uint64(id+908), recoverySink{}, nil)
		w.hub.Enter(sess, id, "Secondary", 50, primary.Zone, p)
		t.Cleanup(func() { w.hub.Leave(sess) })
	}
	for _, id := range []int64{a, b, 3, 4, 5, 6} {
		if id <= 2 {
			if err := w.chars.SetLeveling(ctx, id, 50, 0, 0, 60, 60); err != nil {
				t.Fatal(err)
			}
			w.hub.SetLevel(id, 50)
		}
		buffBooks.EndAll(id)
		jobStates.Store(id, jobs.StateTrader)
		t.Cleanup(func() { jobStates.Delete(id); buffBooks.EndAll(id); forgetRows(false, id) })
	}
	jobStates.Store(a, jobs.StateThief)
	jobStates.Store(int64(3), jobs.StateThief)
	if ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: w.monster}); ar.Error != invalidTargetRefusal {
		t.Fatalf("monster target: %+v", ar)
	}
	req := &UseSkillRequest{SkillID: row.ID, TargetMonsterID: b, TargetType: TargetCharacter, HasTargetType: true}
	if ar := w.cast(t, req); ar.Error != "" || ar.MonsterDamage != 0 {
		t.Fatalf("Scorn: %+v", ar)
	}
	for _, client := range []*friendClient{w.aria, w.bram} {
		var got *BuffStart
		for got == nil || got.OwnerID != b {
			packet := client.expect(t, OpBuffStart)
			var err error
			got, err = DecodeBuffStart(packet.Data)
			if err != nil {
				t.Fatal(err)
			}
		}
		if got.FocusID != 0 && client.id != b || client.id == b && got.FocusID != a {
			t.Fatalf("client %d received %+v", client.id, got)
		}
	}
	now := time.Now()
	for _, id := range []int64{a, b, 3, 4, 5, 6} {
		want := int64(0)
		if id == b || id == 4 || id == 5 {
			want = a
		}
		if got := buffBooks.ForcedTarget(id, now); got != want {
			t.Errorf("target %d forced to %d want %d", id, got, want)
		}
	}
	if !canFocus(b, true, a, now) || canFocus(b, false, a, now) || canFocus(b, true, 4, now) {
		t.Fatal("target kind or character check failed")
	}
	if !canFocus(b, true, 4, now.Add(5*time.Second)) {
		t.Fatal("expired lock still denies casts")
	}
	if _, ok := w.hub.Relocate(primary.Session, world.Position{X: primary.Pos.X + 500, Y: primary.Pos.Y, Z: primary.Pos.Z}, world.MoveRelocate, 0); !ok {
		t.Fatal("move failed")
	}
	expireBuffs(w.hub, time.Now())
	if buffBooks.ForcedTarget(b, time.Now()) != 0 {
		t.Fatal("Scorn survived link range")
	}
}

func TestRogueLink999(t *testing.T) {
	row := rogueRow999(999261, "hntp", 10000)
	w := startFriendWorld(t, row)
	a, b := w.aria.id, w.bram.id
	ar := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: b, TargetType: TargetCharacter, HasTargetType: true})
	if ar.Error != "" {
		t.Fatal(ar.Error)
	}
	// Round 1153: the caster hears where the marked player is, again only from
	// another block, and the end of it.
	hears := func(on byte) []byte {
		t.Helper()
		p := w.aria.expect(t, OpHuntingPoint)
		if len(p.Data) < 9 || p.Data[0] != on || int64(binary.LittleEndian.Uint64(p.Data[1:])) != b {
			t.Fatalf("hunting point %v, want on %d", p.Data, on)
		}
		return p.Data
	}
	expireBuffs(w.hub, time.Now())
	first := hears(1)
	marked, _ := w.hub.EntityByCharacterID(b)
	if name := string(first[26:]); name != marked.Name {
		t.Fatalf("marked player %q", name)
	}
	expireBuffs(w.hub, time.Now())
	if _, ok := w.hub.Relocate(marked.Session, world.Position{X: marked.Pos.X + 330, Y: marked.Pos.Y, Z: marked.Pos.Z}, world.MoveRelocate, 0); !ok {
		t.Fatal("move failed")
	}
	expireBuffs(w.hub, time.Now())
	if next := hears(1); bytes.Equal(next, first) {
		t.Fatal("the same place was told again")
	}
	r := buffBooks.Active(b)
	if len(r) != 1 || r[0].RogueRange != 10000 || !canFocus(b, false, a, time.Now()) {
		t.Fatalf("tag point %+v", r)
	}
	if _, _, why, _ := buffBooks.Start(b, buff.Spec{SkillID: 999262, GroupID: 999262, CasterID: b, DuraMs: 3000, Sight: buff.Sight{Hide: 2, Rank: 1}}, time.Now()); why != 0 {
		t.Fatal(why)
	}
	expireBuffs(w.hub, time.Now())
	if len(buffBooks.Active(b)) != 1 || buffBooks.CanSee(a, b) {
		t.Fatal("lost concealment or retained tracking")
	}
	hears(0)
}

// The request's kind matters even when an object and player share an ID.
// An ordinary swing, like a skill, must be checked on the server.
func TestScorn999RejectsWrongSwing(t *testing.T) {
	z, _ := defenseWorld(t)
	a, b := z.ariaChar, z.bramChar
	row := rogueRow999(999269, "hitm", 200)
	if _, _, why, _ := buffBooks.Start(a, buffSpec(row, b), time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	z.aria.write(t, OpAttack, (&AttackRequest{CharacterName: z.aria.name, TargetMonsterID: b}).Encode())
	_, pkt := z.aria.readUntil(t, OpAttackResult, time.Second)
	if pkt == nil {
		t.Fatal("no reply")
	}
	ar, err := DecodeAttackResult(pkt.Data)
	if err != nil || ar.Error != invalidTargetRefusal || ar.MonsterDamage != 0 {
		t.Fatalf("swing %+v %v", ar, err)
	}
}

func TestScorn999RejectsWrongSkill(t *testing.T) {
	w := startFriendWorld(t)
	a, b := w.aria.id, w.bram.id
	row := rogueRow999(999270, "hitm", 200)
	if _, _, why, _ := buffBooks.Start(a, buffSpec(row, b), time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	if ar := w.cast(t, &UseSkillRequest{SkillID: skSmashA1, TargetMonsterID: w.monster}); ar.Error != invalidTargetRefusal {
		t.Fatalf("skill %+v", ar)
	}
}
