package session

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func chainFighters(t *testing.T, rows ...*refdata.Skill) *friendWorld {
	t.Helper()
	forgetR786Passives(t)
	w := startFriendWorld(t, rows...)
	w.waitForPair(t) // a cast reaches only a client that holds the caster's body
	ctx := context.Background()
	for _, id := range []int64{w.aria.id, w.bram.id} {
		if err := w.chars.SetLeveling(ctx, id, 70, 0, 0, 120, 120); err != nil {
			t.Fatal(err)
		}
		w.hub.SetLevel(id, 70)
		if err := w.chars.ResetHP(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	jobStates.Store(w.aria.id, jobs.StateThief)
	jobStates.Store(w.bram.id, jobs.StateTrader)
	t.Cleanup(func() { cancelActions(w.aria.id); jobStates.Delete(w.aria.id); jobStates.Delete(w.bram.id) })
	return w
}

// A chain has one client request and one reply. Each subsequent row
// has an independent strike and a separate, paired cast on both clients.
func TestPvPChainOrderAndHandOff(t *testing.T) {
	head, first, last := r785Rows()[r785Head], r785Rows()[r785Link], r785Rows()[r785Link]
	last.ID, last.GroupID = 1003012, 1003012
	head.ActionDurationMs = 610
	first.BasicChainCode, first.ActionDurationMs, first.HitCount = last.ID, 80, 2
	last.AutoAttackType, last.ActionDurationMs = 1, 60
	w := chainFighters(t, head, first, last)
	started := time.Now()
	ar := w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetMonsterID: w.bram.id, TargetType: TargetCharacter, HasTargetType: true})
	if ar.Error != "" || ar.MonsterDied {
		t.Fatalf("head %+v", ar)
	}
	w.bram.expect(t, OpPlayerStruck)
	w.aria.expect(t, OpPlayerStruck)
	w.expectCast(t, w.bram, CastPhaseStart)
	w.expectCast(t, w.bram, CastPhaseAct)
	remaining := ar.MonsterRemainingHP
	var prior uint32
	for i, link := range []*refdata.Skill{first, last} {
		a := w.aria.expect(t, OpPlayerStruck).Data
		if time.Since(started) < time.Duration(110+80*i)*time.Millisecond {
			t.Fatalf("early link %d", i)
		}
		b := w.bram.expect(t, OpPlayerStruck).Data
		damage := int32(binary.LittleEndian.Uint32(a[9:]))
		remaining -= damage
		if damage <= 0 || a[13]&80 != 80 || b[13]&80 != 80 || int32(binary.LittleEndian.Uint32(b[14:])) != remaining {
			t.Fatalf("link %d strike %x / %x", i, a, b)
		}
		var cast uint32
		for _, c := range []*friendClient{w.aria, w.bram} {
			start := w.expectCast(t, c, CastPhaseStart)
			act := w.expectCast(t, c, CastPhaseAct)
			if start.SkillID != link.ID || act.SkillID != link.ID || start.TargetID != w.bram.id || start.TargetType != TargetCharacter || start.CastID == 0 || act.CastID != start.CastID || start.CastID == prior || cast != 0 && start.CastID != cast || act.Action == nil || len(act.Action.Targets) != 1 || len(act.Action.Targets[0].Hits) == 0 || act.Action.Target != uint32(w.bram.id) {
				t.Fatalf("link %d cast %+v / %+v", i, start, act)
			}
			cast = start.CastID
		}
		prior = cast
	}
	// 110 + 80 + 60 + the 500 carried from the head.
	plain, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
	if err != nil || plain.Error != "" || plain.MonsterID != w.bram.id || plain.TargetType != TargetCharacter || plain.SkillID == first.ID || plain.SkillID == last.ID || time.Since(started) < 750*time.Millisecond {
		t.Fatalf("premature or unexpected plain attack %+v %v", plain, err)
	}
}

func TestPvPChainStopsBeforeInvalidLink(t *testing.T) {
	for _, kind := range []string{"cancel", "hide", "far", "arrival", "peace"} {
		t.Run(kind, func(t *testing.T) {
			head, link := r785Rows()[r785Head], r785Rows()[r785Link]
			head.ActionDurationMs = 690
			link.Range = 15
			w := chainFighters(t, head, link)
			a, b := w.aria.id, w.bram.id
			ar := w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetType: TargetCharacter, TargetMonsterID: b, HasTargetType: true})
			if ar.Error != "" || ar.MonsterDied {
				t.Fatalf("head %+v", ar)
			}
			target := entity(t, w.hub, b)
			switch kind {
			case "cancel":
				cancelActions(a)
			case "hide":
				if _, _, why, _ := buffBooks.Start(b, buff.Spec{SkillID: 1003017, GroupID: 1003017, CasterID: b, DuraMs: 3000, Sight: buff.Sight{Hide: 2, Rank: 1}}, time.Now()); why != 0 || buffBooks.CanSee(a, b) {
					t.Fatalf("hide %v", why)
				}
			case "far":
				pos := target.Pos
				pos.X += 500
				w.hub.Relocate(target.Session, pos, world.MoveRelocate, 0)
			case "arrival":
				w.hub.ChangeZone(target.Session, target.Zone, target.Pos)
			case "peace":
				old := playerKilling.Swap(true)
				t.Cleanup(func() { playerKilling.Store(old) })
				jobStates.Delete(a)
				jobStates.Delete(b)
			}
			w.aria.expectNone(t, OpSkillCast, 300*time.Millisecond)
			c, err := w.chars.GetByID(context.Background(), b)
			if err != nil || int32(c.HP) != ar.MonsterRemainingHP {
				t.Fatalf("target still took damage: %+v %v", c, err)
			}
		})
	}
}

func TestPvPChainPet(t *testing.T) {
	head, link := r785Rows()[r785Head], r785Rows()[r785Link]
	w := chainFighters(t, head, link)
	owner := entity(t, w.hub, w.bram.id)
	pet := &cosObj{kind: cos.KindGrowth, owner: owner.CharacterID, zone: owner.Zone, pos: owner.Pos, rec: cos.Record{ID: 71, Level: 30, HP: 10000}, row: species.Row{Level: 30, MaxHP: 10000}}
	cosWorld.add(pet)
	t.Cleanup(func() { cosWorld.remove(pet) })
	ar := w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetType: TargetEntity, TargetMonsterID: int64(pet.uid), HasTargetType: true})
	if ar.Error != "" || ar.MonsterDied {
		t.Fatalf("pet head %+v", ar)
	}
	w.aria.expect(t, OpPlayerStruck)
	linkMsg := w.aria.expect(t, OpPlayerStruck).Data
	if linkMsg[4] != 2 || linkMsg[13]&16 == 0 || binary.LittleEndian.Uint32(linkMsg[5:]) != pet.uid || int32(binary.LittleEndian.Uint32(linkMsg[14:])) >= ar.MonsterRemainingHP {
		t.Fatalf("pet link %x", linkMsg)
	}
	start := w.expectCast(t, w.aria, CastPhaseStart)
	if start.TargetType != TargetEntity || start.TargetID != int64(pet.uid) || start.SkillID != link.ID {
		t.Fatalf("pet cast %+v", start)
	}
	w.expectCast(t, w.aria, CastPhaseAct)
}

func TestChainLookupAndPayment(t *testing.T) {
	ctx := context.Background()
	head, link := r785Rows()[r785Head], r785Rows()[r785Link]
	ref := friendSkillRef{extra: map[int64]*refdata.Skill{head.ID: head, link.ID: link}}
	if chainLinks(ctx, nil, ref) != nil || chainLinks(ctx, head, nil) != nil {
		t.Fatal("nil lookup")
	}
	link.BasicChainCode = head.ID
	if links := chainLinks(ctx, head, ref); len(links) != 1 || links[0] != link {
		t.Fatalf("cycled %+v", links)
	}
	w := chainFighters(t)
	a := w.aria.id
	link.ConsumeHP, link.ConsumeMP, link.ReuseDelayMs = 5, 7, 10000
	d := combatDeps{hub: w.hub, chars: w.chars, skills: skill.NewMemStore(), mp: mana.NewTracker()}
	c, _ := w.chars.GetByID(ctx, a)
	d.mp.Refill(a, c.MaxMP())
	if !payChainLink(ctx, d, a, link) || payChainLink(ctx, d, a, link) {
		t.Fatal("implicit link reuse")
	}
	after, _ := w.chars.GetByID(ctx, a)
	if after.HP != c.HP-5 || d.mp.Current(a, c.MaxMP()) != c.MaxMP()-7 {
		t.Fatal("link cost not paid exactly once")
	}
	caster := entity(t, w.hub, a)
	if _, ok := pvpLinkTarget(ctx, d, caster, pvpTarget{}, nil); ok {
		t.Fatal("nil link")
	}
	if _, ok := pvpLinkTarget(ctx, d, caster, pvpTarget{kind: PvPTargetCharacter, uid: 1003017}, link); ok {
		t.Fatal("nonexistent target")
	}
}

// The final link's automatic swing must not find a new arrival by ID.
func TestPvPChainHandOffCannotFollowTeleport(t *testing.T) {
	head, last := r785Rows()[r785Head], r785Rows()[r785Link]
	head.ActionDurationMs = 90
	last.AutoAttackType, last.ActionDurationMs = 1, 190
	w := chainFighters(t, head, last)
	ar := w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetType: TargetCharacter, TargetMonsterID: w.bram.id, HasTargetType: true})
	if ar.Error != "" || ar.MonsterDied {
		t.Fatalf("head %+v", ar)
	}
	w.expectCast(t, w.aria, CastPhaseStart)
	w.expectCast(t, w.aria, CastPhaseAct)
	deadline := time.Now().Add(100 * time.Millisecond)
	for {
		if _, ok := pvpKeepUp.Target(w.aria.id); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no hand-off")
		}
		time.Sleep(time.Millisecond)
	}
	target := entity(t, w.hub, w.bram.id)
	w.hub.ChangeZone(target.Session, target.Zone, target.Pos)
	w.aria.expectNone(t, OpAttackResult, 300*time.Millisecond)
}
