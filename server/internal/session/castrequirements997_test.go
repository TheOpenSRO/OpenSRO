package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func downSkill997() *refdata.Skill {
	da := r785Rows()[r785Knock]
	da.ID, da.GroupID = 997023, 997023
	da.ParamWords = words(0, run("att", 5, 100, 10, 10, 100), run("da", 150), run("reqc", 1))
	return da
}

func TestDownAttack997(t *testing.T) {
	forceKnock(t, 100)
	da := downSkill997()
	ko := r785Rows()[r785Knock]
	ko.ParamWords = words(0, run("att", 5, 100, 10, 10, 100), run("ko", 40, 50))
	w := startR785World(t, da, ko)
	p := w.spawn(8, 0, 100000)
	forgetKnock(p)
	t.Cleanup(func() { forgetKnock(p) })
	req := &UseSkillRequest{CharacterName: "Aria", SkillID: da.ID, TargetMonsterID: p}
	refused := func(want string) {
		t.Helper()
		w.send(t, OpUseSkill, req.Encode())
		ar, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
		if err != nil || ar.Error != want {
			t.Fatalf("want %q, got %+v, %v", want, ar, err)
		}
	}
	refused(invalidTargetRefusal)
	setKnock(p, knockState{until: time.Now().Add(time.Second)})
	refused(invalidTargetRefusal)
	forgetKnock(p)
	w.cast(t, &UseSkillRequest{SkillID: ko.ID, TargetMonsterID: p})
	if !knockedDown(p, time.Now()) {
		t.Fatal("knockdown not registered on landing")
	}
	refused("too far away")
	m, _ := w.monsters.Get(p)
	dest := world.Position{X: m.X, Z: m.Z}
	if _, ok := w.hub.Relocate(w.me.Session, dest, world.MoveRelocate, 0); !ok {
		t.Fatal("move")
	}
	if ar := w.cast(t, req); ar.MonsterDamage < 1 {
		t.Fatal("no down damage")
	}
	link := func() bool {
		return chainLinkInReach(context.Background(), combatDeps{}, w.aria, world.Entity{Pos: dest}, m, da)
	}
	if !link() {
		t.Fatal("down link refused before recovery")
	}
	setKnock(p, knockState{down: true, until: time.Now()})
	if link() {
		t.Fatal("down link allowed on recovery")
	}
	refused(invalidTargetRefusal)
}

func TestPvPDownAttack997(t *testing.T) {
	da := downSkill997()
	w := startFriendWorld(t, da)
	a, b := w.aria.id, w.bram.id
	jobStates.Store(a, jobs.StateThief)
	jobStates.Store(b, jobs.StateTrader)
	forgetPlayerKnock(b)
	t.Cleanup(func() { jobStates.Delete(a); jobStates.Delete(b); pvpKeepUp.cancel(a); forgetPlayerKnock(b) })
	caster, _ := w.hub.EntityByCharacterID(a)
	v, _ := w.hub.EntityByCharacterID(b)
	cast := func(dx float64) *AttackResult {
		to := caster.Pos
		to.X += dx
		if _, ok := w.hub.Relocate(v.Session, to, world.MoveRelocate, 0); !ok {
			t.Fatal("move")
		}
		return w.cast(t, &UseSkillRequest{SkillID: da.ID, TargetMonsterID: b, TargetType: TargetCharacter, HasTargetType: true})
	}
	if ar := cast(3); ar.Error != invalidTargetRefusal {
		t.Fatalf("standing %+v", ar)
	}
	now := time.Now()
	setPlayerKnock(b, playerDown{down: true, until: now.Add(3 * time.Second)}, now)
	if ar := cast(40); ar.Error != "too far away" {
		t.Fatalf("reach %+v", ar)
	}
	if ar := cast(3); ar.Error != "" || ar.MonsterDamage < 1 {
		t.Fatalf("down %+v", ar)
	}
}

func TestDance997(t *testing.T) {
	dance := &refdata.Skill{ID: 997002, GroupID: 997002, BasicLevel: 1, Mastery1: 257, ReqLearnSP: 1, ReqLearnRace: 3, Activity: 2, ActionKind: 3, Efr2: true, BuffParams: "onff:5000,1", ParamWords: words(3, run("onff", 5000, 1), run("efr", 2, 1, 100, 8, 0, 5), run("reqc", 32))}
	w := startFriendWorld(t, dance)
	if ar := w.cast(t, &UseSkillRequest{SkillID: dance.ID}); ar.Error != musicRefusal {
		t.Fatalf("unaccompanied %+v", ar)
	}
	a, b := w.aria.id, w.bram.id
	t.Cleanup(func() { buffBooks.EndAll(a); buffBooks.EndAll(b) })
	if _, err := w.parties.Form(party.Member{CharacterID: a}, party.Member{CharacterID: b}, 0); err != nil {
		t.Fatal(err)
	}
	song := *dance
	song.ID, song.GroupID = 997003, 997003
	song.ParamWords = words(3, run("onff", 5000, 1), run("efr", 2, 1, 100, 8, 0, 5), run("scls", 256))
	startCasterBuffOn(nil, &song, b, a, time.Now())
	if !hasMusic(a) {
		t.Fatal("missing music")
	}
	music := buffBooks.Active(a)[0].Token
	if ar := w.cast(t, &UseSkillRequest{SkillID: dance.ID}); ar.Error != "" {
		t.Fatalf("accompanied %+v", ar)
	}
	waitFor := func(owner, listener int) {
		t.Helper()
		end := time.Now().Add(2 * time.Second)
		for time.Now().Before(end) {
			if len(buffBooks.Active(a)) == owner && len(buffBooks.Active(b)) == listener {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("want dancer/listener counts %d/%d, got %d/%d", owner, listener, len(buffBooks.Active(a)), len(buffBooks.Active(b)))
	}
	waitFor(2, 1)
	buffBooks.EndToken(a, music)
	waitFor(0, 0)
}
