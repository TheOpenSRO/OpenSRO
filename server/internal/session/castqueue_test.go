package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func TestRapidAttackCastOrder(t *testing.T) {
	first, second := r785Rows()[r785Link], r785Rows()[r785Link]
	first.ID, first.GroupID = 1003101, 1003101
	first.PreparingTimeMs, first.CastingTimeMs, first.ActionDurationMs = 50, 130, 120
	first.Activity, first.ActionKind = 2, 1
	second.Activity, second.CastingTimeMs = 2, 70
	w := chainFighters(t, first, second)
	cast := func(id int64) {
		req := &UseSkillRequest{CharacterName: "Aria", SkillID: id, TargetMonsterID: w.bram.id, TargetType: TargetCharacter, HasTargetType: true}
		w.aria.send(t, OpUseSkill, req.Encode())
	}
	start := time.Now()
	cast(first.ID)
	a := w.expectCast(t, w.aria, CastPhaseStart)
	b := w.expectCast(t, w.bram, CastPhaseStart)
	if a.CastID != b.CastID || a.SkillID != first.ID {
		t.Fatal(a, b)
	}
	cast(second.ID)
	firstAct := w.expectCast(t, w.bram, CastPhaseAct)
	if firstAct.CastID != a.CastID || firstAct.Action == nil {
		t.Fatal(firstAct)
	}
	c := w.expectCast(t, w.bram, CastPhaseStart)
	if c.SkillID != second.ID || c.CastID == a.CastID || time.Since(start) < 300*time.Millisecond {
		t.Fatal(time.Since(start), c)
	}
	secondAct := w.expectCast(t, w.bram, CastPhaseAct)
	if secondAct.CastID != c.CastID || secondAct.Action == nil {
		t.Fatal(secondAct)
	}
	for _, id := range []int64{first.ID, second.ID} {
		got, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
		if err != nil || got.SkillID != id || got.Error != "" || got.MonsterDamage <= 0 {
			t.Fatal(err, got)
		}
	}
}

// The third click replaces the second. A subsequent interruption ends
// the active shot and the replacement without charging either follow-up.
func TestQueuedAttackCancellation(t *testing.T) {
	for _, how := range []string{"move", "cancel", "action reset"} {
		t.Run(how, func(t *testing.T) {
			row := r785Rows()[r785Link]
			row.Activity, row.CastingTimeMs, row.ActionDurationMs = 2, 400, 100
			w := startR785World(t, row)
			id := w.spawn(10, 0, 1000)
			cast := func(skill int64) {
				w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skill, TargetMonsterID: id}).Encode())
			}
			refused := func(skill int64) {
				t.Helper()
				r, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
				if err != nil || r.Error != silentRefusal || r.SkillID != skill || r.MonsterID != id {
					t.Fatal(skill, r, err)
				}
			}
			cast(row.ID)
			start, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
			if err != nil || start.Phase != CastPhaseStart {
				t.Fatal(err, start)
			}
			cast(r785AoE)
			cast(r785Knock)
			refused(r785AoE)
			switch how {
			case "move":
				w.send(t, proto.OpMovementRequest, clickTo(w.me.Pos.X-40, 0, w.me.Pos.Z))
			case "cancel":
				w.send(t, OpCharacterActionRequest, []byte{actionCancel})
			case "action reset":
				cancelActions(w.aria)
			}
			stop, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
			if err != nil || stop.Phase != CastPhaseCancel || stop.CastID != start.CastID {
				t.Fatal(err, stop)
			}
			refused(row.ID)
			refused(r785Knock)
			if m, _ := w.monsters.Get(id); m.HP != 1000 {
				t.Fatal(m)
			}
			for _, skill := range []int64{r785AoE, r785Knock} {
				if _, ever, err := w.skills.LastUsed(context.Background(), w.aria, skill); err != nil || ever {
					t.Fatal(skill, ever, err)
				}
			}
		})
	}
}

func TestQueuedAttackAfterChain(t *testing.T) {
	head, link := r785Rows()[r785Head], r785Rows()[r785Link]
	head.Activity, head.ActionDurationMs = 2, 675
	link.Activity, link.ActionDurationMs, link.AutoAttackType = 2, 80, 1
	w := startR785World(t, head, link)
	id := w.spawn(8, 0, 100000)
	started := time.Now()
	w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetMonsterID: id})
	w.send(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: id}).Encode())
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: r785AoE, TargetMonsterID: id}).Encode())
	plain, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || plain.Error != silentRefusal || plain.SkillID != 0 || plain.MonsterID != id {
		t.Fatal("superseded basic attack", plain, err)
	}
	for _, phase := range []uint8{CastPhaseStart, CastPhaseAct} {
		sc, err := DecodeSkillCast(w.next(t, OpSkillCast).Data)
		if err != nil || sc.SkillID != link.ID || sc.Phase != phase {
			t.Fatal(sc, err)
		}
	}
	res, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || res.Error != "" || res.SkillID != r785AoE || time.Since(started) < 255*time.Millisecond {
		t.Fatal(err, res, time.Since(started))
	}
	if _, active := keepUp.Target(w.aria); active {
		t.Fatal("link armed a stale plain attack")
	}
}

func TestBasicClickDuringShot(t *testing.T) {
	row := r785Rows()[r785Link]
	row.Activity, row.CastingTimeMs, row.ActionDurationMs = 2, 130, 120
	w := startR785World(t, row)
	id := w.spawn(4, 0, 10000)
	started := time.Now()
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: row.ID, TargetMonsterID: id}).Encode())
	w.next(t, OpSkillCast)
	w.send(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: id}).Encode())
	shot, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || shot.Error != "" || shot.SkillID != row.ID {
		t.Fatal(err, shot)
	}
	plain, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || plain.Error != "" || plain.SkillID != 0 || time.Since(started) < 250*time.Millisecond {
		t.Fatal(err, plain, time.Since(started))
	}
	keepUp.Cancel(w.aria)
}

func TestRapidRepeatOfRunningSkill(t *testing.T) {
	row := r785Rows()[r785Link]
	row.Activity, row.CastingTimeMs, row.ActionDurationMs = 2, 160, 40
	w := startR785World(t, row)
	id := w.spawn(7, 0, 1000)
	req := &UseSkillRequest{CharacterName: "Aria", SkillID: row.ID, TargetMonsterID: id}
	w.send(t, OpUseSkill, req.Encode())
	w.next(t, OpSkillCast)
	w.send(t, OpUseSkill, req.Encode())
	repeat, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || repeat.Error != silentRefusal || repeat.SkillID != row.ID || repeat.MonsterID != id {
		t.Fatal(repeat, err)
	}
	released, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || released.Error != "" || released.SkillID != row.ID || released.MonsterDamage == 0 {
		t.Fatal(released, err)
	}
	time.Sleep(80 * time.Millisecond)
	if next := w.cast(t, req); next.MonsterDamage == 0 {
		t.Fatal(next)
	}
}

func TestRapidAttackRefusalKeepsTarget(t *testing.T) {
	for _, kind := range []uint8{TargetEntity, TargetCharacter, TargetNone, TargetGround} {
		req := &UseSkillRequest{SkillID: 901101, TargetMonsterID: 33, HasTargetType: true, TargetType: kind}
		got, err := DecodeAttackResult(echoed(req, &AttackResult{Error: "skill on cooldown"}).Encode())
		want := int64(0)
		if kind == TargetCharacter || kind == TargetEntity {
			want = 33
		}
		if err != nil || got.SkillID != req.SkillID || got.MonsterID != want || got.EchoedTargetType() != kind {
			t.Fatal(kind, got, err)
		}
	}
}

func TestQueuedAttackLostTarget(t *testing.T) {
	row := r785Rows()[r785Link]
	row.Activity, row.CastingTimeMs, row.ActionDurationMs = 2, 120, 180
	w := startR785World(t, row)
	id := w.spawn(8, 0, 1)
	for _, skill := range []int64{row.ID, r785AoE} {
		w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skill, TargetMonsterID: id}).Encode())
		if skill == row.ID {
			w.next(t, OpSkillCast)
		}
	}
	hit, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || hit.Error != "" || !hit.MonsterDied || hit.SkillID != row.ID {
		t.Fatal(hit, err)
	}
	refused, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || refused.Error == "" || refused.SkillID != r785AoE || refused.MonsterID != id {
		t.Fatal(refused, err)
	}
	if _, ever, err := w.skills.LastUsed(context.Background(), w.aria, r785AoE); err != nil || ever {
		t.Fatal("spent cooldown after target died", ever, err)
	}
}

// The last validation and damage settlement are separate transactions.
// Another attacker can finish the monster between those two calls.
func TestCastLosesTargetAtRelease(t *testing.T) {
	w := startFriendWorld(t)
	w.waitForPair(t)
	from, ok := w.hub.EntityByCharacterID(w.aria.id)
	if !ok {
		t.Fatal("caster missing")
	}
	start := SkillCast{CasterID: w.aria.id, CasterKind: OwnerCharacter, SkillID: skSmashA1, CastID: nextCastID(), Phase: CastPhaseStart, TargetType: TargetEntity, TargetID: w.monster}
	req := &UseSkillRequest{CharacterName: "Aria", SkillID: skSmashA1, TargetMonsterID: w.monster, started: &start}
	sendCast(zoneOf(w.hub, from.CharacterID), start)
	for _, client := range []*friendClient{w.aria, w.bram} {
		w.expectCast(t, client, CastPhaseStart)
	}
	w.monsters.Remove(w.monster)
	d := combatDeps{hub: w.hub, monsters: w.monsters, chars: w.chars}
	if err := performSkillAttack(context.Background(), d, from.Session, w.aria.id, nil, req, skillBlowTerms{}, nil); err != nil {
		t.Fatal(err)
	}
	refusal, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
	if err != nil || refusal.Error != "target not found" || refusal.MonsterID != w.monster || refusal.SkillID != req.SkillID {
		t.Fatal(refusal, err)
	}
	for _, client := range []*friendClient{w.aria, w.bram} {
		if got := w.expectCast(t, client, CastPhaseCancel); got.CastID != start.CastID || got.TargetType != TargetNone || got.TargetID != 0 {
			t.Fatal(got)
		}
	}
}

// A new command can change both the queued skill and the target. Repeating
// the running skill must still leave that choice alone.
func TestReplaceQueuedAttack(t *testing.T) {
	opener, skipped, last := r785Rows()[r785Link], r785Rows()[r785AoE], r785Rows()[r785Knock]
	opener.Activity, opener.CastingTimeMs, opener.ActionDurationMs = 2, 180, 120
	skipped.Activity, skipped.ConsumeMP = 2, 9
	last.Activity, last.ConsumeMP = 2, 3
	w := startR785World(t, opener, skipped, last)
	first, other := w.spawn(6, 0, 10000), w.spawn(8, 0, 10000)
	w.mp.Set(w.aria, 20)
	cast := func(skill, target int64) {
		w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skill, TargetMonsterID: target}).Encode())
	}
	check := func(skill, target int64, reason string) {
		t.Helper()
		hit, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
		if err != nil || hit.SkillID != skill || hit.MonsterID != target || hit.Error != reason {
			t.Fatalf("want skill %d on %d (%q), got %+v err=%v", skill, target, reason, hit, err)
		}
	}
	started := time.Now()
	cast(opener.ID, first)
	w.next(t, OpSkillCast)
	cast(skipped.ID, first)
	cast(last.ID, other)
	cast(opener.ID, first)
	cast(skipped.ID, other+1) // missing target
	check(skipped.ID, first, silentRefusal)
	check(opener.ID, first, silentRefusal)
	check(skipped.ID, other+1, silentRefusal)
	check(opener.ID, first, "")
	check(last.ID, other, "")
	if elapsed := time.Since(started); elapsed < handOffDelay(opener) {
		t.Fatalf("early follow-up after %v", elapsed)
	}
	if _, used, err := w.skills.LastUsed(context.Background(), w.aria, skipped.ID); err != nil || used {
		t.Fatal("skipped skill used", used, err)
	}
	if mp, ok := w.mp.Peek(w.aria); !ok || mp != 17 {
		t.Fatalf("MP after replacement = %d, want 17", mp)
	}
}

// A kill stops the rest of the combo, not the command for a second monster.
func TestQueuedAttackAfterMonsterKill(t *testing.T) {
	for _, how := range []string{"head", "link", "windup", "basic", "move", "both dead"} {
		t.Run(how, func(t *testing.T) {
			head, link, next := r785Rows()[r785Head], r785Rows()[r785Link], r785Rows()[r785Knock]
			head.Activity, head.ActionDurationMs = 2, 800
			link.Activity, link.ActionDurationMs = 2, 190
			next.Activity, next.ConsumeMP = 2, 3
			hp := 1000
			if how != "link" && how != "windup" {
				hp = 1
			}
			if how == "windup" {
				head.CastingTimeMs = 900
			}
			w := startR785World(t, head, link, next)
			first, other := w.spawn(5, 0, hp), w.spawn(4, 0, 10000)
			w.mp.Set(w.aria, 20)
			send := func(skill, target int64) {
				w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: skill, TargetMonsterID: target}).Encode())
			}
			read := func() *AttackResult {
				t.Helper()
				hit, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
				if err != nil {
					t.Fatal(err)
				}
				return hit
			}
			start := time.Now()
			send(head.ID, first)
			posts, _ := chainTiming([]*refdata.Skill{head, link})
			earliest := time.Duration(posts[0]) * time.Millisecond
			if how == "windup" {
				w.next(t, OpSkillCast)
				send(next.ID, other)
				send(head.ID, first) // duplicate reply proves the second request was processed
				if dup := read(); dup.Error != silentRefusal || dup.SkillID != head.ID {
					t.Fatal(dup)
				}
				w.monsters.Remove(first)
				if lost := read(); lost.Error != invalidTargetRefusal || lost.MonsterID != first {
					t.Fatal(lost)
				}
				earliest = 0
			} else {
				if hit := read(); hit.Error != "" || hit.MonsterID != first || hit.MonsterDied != (how != "link") {
					t.Fatal(hit)
				}
				if how == "link" {
					m, _ := w.monsters.Get(first)
					w.monsters.ApplyDamage(first, m.HP-1)
					earliest += handOffDelay(link)
				}
				if how == "basic" {
					w.send(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: other}).Encode())
				} else {
					send(next.ID, other)
				}
				if how == "move" {
					w.send(t, proto.OpMovementRequest, clickTo(w.me.Pos.X-40, 0, w.me.Pos.Z))
				}
				if how == "both dead" {
					send(head.ID, first)
					if dup := read(); dup.Error != silentRefusal || dup.SkillID != head.ID {
						t.Fatal(dup)
					}
					w.monsters.Remove(other)
				}
			}
			got := read()
			elapsed := time.Since(start)
			wantSkill, wantMP := next.ID, 17
			if how == "basic" {
				wantSkill, wantMP = 0, 20
			}
			if how == "move" || how == "both dead" {
				if got.MonsterID != other || got.SkillID != next.ID || got.Error != silentRefusal || got.MonsterDamage != 0 {
					t.Fatal(got)
				}
				wantMP = 20
			} else if got.MonsterID != other || got.SkillID != wantSkill || got.Error != "" || got.MonsterDamage <= 0 || elapsed < earliest {
				t.Fatalf("follow-up after %v (earliest %v): skill %d target %d damage %d error %q", elapsed, earliest, got.SkillID, got.MonsterID, got.MonsterDamage, got.Error)
			}
			if _, ok := w.monsters.Get(first); ok {
				t.Fatal("first monster still alive")
			}
			if mp, ok := w.mp.Peek(w.aria); !ok || mp != wantMP {
				t.Fatalf("MP after follow-up = %d, want %d", mp, wantMP)
			}
		})
	}
}

// A knockback puts the first monster beyond the next link's reach.
// The command behind it has its own target and its own reach test.
func TestQueuedAttackAfterKnockback(t *testing.T) {
	for _, how := range []string{"other monster", "other retreats", "move"} {
		t.Run(how, func(t *testing.T) {
			head, link, next := r785Rows()[r785Knock], r785Rows()[r785Link], r785Rows()[r785Head]
			head.Activity, head.BasicChainCode, head.ActionDurationMs = 2, link.ID, 750
			link.Activity, link.Range, link.ConsumeMP = 2, 8, 7
			next.Activity, next.BasicChainCode, next.Range, next.ConsumeMP = 2, 0, 8, 3
			w := startR785World(t, head, link, next)
			first, other := w.spawn(5, 0, 1000), w.spawn(9, 0, 1000)
			defer forgetKnock(first)
			w.mp.Set(w.aria, 20)
			start := time.Now()
			hit := w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetMonsterID: first})
			w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: next.ID, TargetMonsterID: other}).Encode())
			wantErr, wantMP := "", 17
			switch how {
			case "other retreats":
				// Wait for the duplicate reply so the request has passed
				// its initial reach check before the other monster moves.
				w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: head.ID, TargetMonsterID: first}).Encode())
				if dup, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || dup.Error != silentRefusal || dup.SkillID != head.ID {
					t.Fatal(dup, err)
				}
				w.monsters.Place(other, w.me.Pos.X+60, w.me.Pos.Z)
				wantErr, wantMP = refusedTooFar, 20
			case "move":
				w.send(t, proto.OpMovementRequest, clickTo(w.me.Pos.X-40, 0, w.me.Pos.Z))
				wantErr, wantMP = silentRefusal, 20
			}
			got, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
			if err != nil || got.SkillID != next.ID || got.MonsterID != other || got.Error != wantErr || (got.MonsterDamage > 0) != (wantErr == "") {
				t.Fatalf("want %d on %d (%q), got %+v err=%v", next.ID, other, wantErr, got, err)
			}
			if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
				t.Fatalf("follow-up before the next link was due: %v", elapsed)
			}
			if m, ok := w.monsters.Get(first); !ok || m.X-w.me.Pos.X < 29 || m.HP != 1000-int(hit.MonsterDamage) {
				t.Fatalf("expected only the knockback to land: %+v", m)
			}
			if mp, ok := w.mp.Peek(w.aria); !ok || mp != wantMP {
				t.Fatalf("MP after follow-up = %d, want %d", mp, wantMP)
			}
		})
	}
}
