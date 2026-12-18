package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func hiddenSkill(kind int32) *refdata.Skill {
	return &refdata.Skill{ID: 41, GroupID: 41, ActionKind: 3, Activity: 2, Hide: true, SkcEnd: 10, DuraMs: 60000, ParamWords: []int32{3, skillparamWord("hide"), kind, 4, 50}}
}

func TestConcealmentViewAndCombat(t *testing.T) {
	hide := hiddenSkill(1)
	hide.BasicLevel, hide.ReqLearnSP = 1, 1
	hide.NoCombatParam, hide.ZeroDamage = true, true
	skills := skill.NewMemStore()
	f := startDeadWorldFixtureWith(t, func(chars character.Store, hub *world.Hub) gateway.Handler {
		items := stubCombatItems{}
		inv := inventory.NewMemStore(items)
		return UseSkillHandler(chars, equipment.NewMemStore(inv), items, skills, hub, combat.NewHub(), quest.NewMemStore(), inv, csvSkillRef{hide.ID: hide}, nil, mana.NewTracker(), nil)
	})
	now := time.Now()
	a, b := f.aria, f.bram
	// This fixture reuses character IDs. Begin outside combat.
	battleStates.Delete(a)
	battleStates.Delete(b)
	t.Cleanup(func() { buffBooks.EndAll(a); buffBooks.EndAll(b) })
	viewer, _ := f.hub.EntityByCharacterID(b)
	if err := skills.Learn(context.Background(), a, hide.ID); err != nil {
		t.Fatal(err)
	}
	w := &stackWorld{aria: a, conn: f.connA, r: f.rA}
	if err := w.cast(t, hide.ID); err != "" {
		t.Fatalf("hide refused: %s", err)
	}
	expectPlayerDespawn(t, f.connB, f.rB, a)
	if !holds(a, b) || holds(b, a) || buffBooks.RunSpeed(a) != PlayerRunSpeed/2 {
		t.Fatal("hide changed the wrong view or speed")
	}
	if _, ok := resolvePvPTarget(f.hub, viewer, PvPTargetCharacter, a); ok {
		t.Fatal("targeted a hidden opponent by id")
	}
	if !concealedFromMob(combat.Monster{}, a) || concealedFromMob(combat.Monster{Tactics: &combat.Tactics{Flags: 0x200}}, a) {
		t.Fatal("monster sight flag")
	}
	// A crossing or refresh cannot rediscover an undetected opponent.
	target, _ := f.hub.EntityByCharacterID(a)
	spawnPlayersTo(playerViewOf(b).deps, viewer, zoneOf(f.hub, b))
	spawnPlayerToOthers(playerViewOf(a).deps, target, zoneOf(f.hub, a))
	if holds(b, a) {
		t.Fatal("hidden player spawned on crossing")
	}
	detect := &refdata.Skill{ID: 42, GroupID: 42, DuraMs: 2000, ActionKind: 3, Activity: 2, Dtt: true, ParamWords: []int32{3, skillparamWord("dtt"), 5, 4}}
	if startCasterBuffLocked(zoneOf(f.hub, b), detect, b, now) != startDone {
		t.Fatal("detect refused")
	}
	recs := expectPlayerSpawn(t, f.connB, f.rB, a)
	if len(recs) != 1 || recs[0].BodyMode != 6 {
		t.Fatalf("detected body: %+v", recs)
	}
	if _, ok := resolvePvPTarget(f.hub, viewer, PvPTargetCharacter, a); !ok {
		t.Fatal("detected opponent untargetable")
	}
	expireBuffs(f.hub, now.Add(3*time.Second))
	if holds(b, a) {
		t.Fatal("expired detection still revealing player")
	}
	standOnHit(f.hub, a, 0)
	if holds(b, a) {
		t.Fatal("zero damage broke hide")
	}
	standOnHit(f.hub, a, 1)
	if !holds(b, a) || buffBooks.RunSpeed(a) != PlayerRunSpeed {
		t.Fatal("damaging hit did not restore body and speed")
	}
}

func TestConcealmentBattleRefusal(t *testing.T) {
	w := startReview636World(t)
	battleStates.Store(w.aria, &battleState{until: time.Now().Add(time.Minute)})
	t.Cleanup(func() { battleStates.Delete(w.aria) })
	before := w.mana(t)
	if got := w.cast(t, 9374); got != "UIIT_STT_SKILLUSE_FAIL_CANT_BATTLE_STATE" || before != w.mana(t) {
		t.Fatalf("in battle: %q, mana before %d now %d", got, before, w.mana(t))
	}
}

func TestConcealmentPartyAndReveal(t *testing.T) {
	f := startDeadWorldFixture(t)
	now := time.Now()
	a, b := f.aria, f.bram
	t.Cleanup(func() { buffBooks.EndAll(a); buffBooks.EndAll(b) })
	caster, _ := f.hub.EntityByCharacterID(a)
	parties := party.NewHub()
	if _, err := parties.Form(party.Member{CharacterID: a}, party.Member{CharacterID: b}, 0); err != nil {
		t.Fatal(err)
	}
	hide := hiddenSkill(2)
	hide.ParamWords = append(hide.ParamWords, skillparamWord("efr"), 1, 1, 200, 8, 0, 5)
	spreadSight(f.hub, parties, caster, hide, now)
	if buffBooks.Sight(b).BodyMode() != 7 || holds(a, b) {
		t.Fatal("party member did not turn invisible")
	}
	reveal := &refdata.Skill{ID: 43, GroupID: 43, DuraMs: 2000, ActionKind: 3, Activity: 2, HasDttp: true, Dttp0: 5, Dttp1: 4, ParamWords: []int32{3, skillparamWord("efr"), 1, 1, 100, 0, 0, 10}}
	spreadSight(f.hub, nil, caster, reveal, now)
	if holds(a, b) {
		t.Fatal("rogue detector revealed wizard")
	}
	reveal.Dttp0 = 6
	reveal.Dttp1 = 3
	spreadSight(f.hub, nil, caster, reveal, now)
	if holds(a, b) {
		t.Fatal("weaker detector revealed wizard")
	}
	reveal.Dttp1 = 4
	spreadSight(f.hub, nil, caster, reveal, now)
	if !holds(a, b) || !buffBooks.CanSee(99, b) {
		t.Fatal("mark did not reveal wizard to all observers")
	}
	expireBuffs(f.hub, now.Add(3*time.Second))
	if holds(a, b) {
		t.Fatal("expired mark kept wizard visible")
	}
	breakHideOnAttack(f.hub, b)
	if !holds(a, b) || buffBooks.Sight(b).Hide != 0 {
		t.Fatal("ordinary attack did not end party cloak")
	}
	trap := hiddenSkill(4)
	trap.Trap = true
	if s := buffSpec(trap, a); s.Sight.Hide != 0 || s.HideSlow != 0 {
		t.Fatal("trap concealed caster")
	}
}
