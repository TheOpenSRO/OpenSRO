package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func mutationRows998() (*refdata.Skill, *refdata.Skill) {
	a := &refdata.Skill{ID: 998101, GroupID: 998101, BasicCode: "SKILL_TEST_SPECIAL_A_02", BasicLevel: 2, ReqLearnSP: 1, ReqLearnRace: 3,
		TargetRequired: true, TargetAlly: true, TargetParty: true, Range: 150, NoCombatParam: true, ZeroDamage: true,
		ParamWords: words(0, run("rmut", 998102), run("heal", 0, 100, 0, 0), run("resu", 70, 15))}
	b := &refdata.Skill{ID: 998102, GroupID: 998102, BasicCode: "SKILL_TEST_SPECIAL_A_BUFF_02", BasicLevel: 2, Activity: 2, ActionKind: 3, DuraMs: 120000,
		ParamWords: words(3, run("dura", 120000), run("hpi", 0, 50), run("odar", 12, 50), run("chcr", 25), run("cmcr", 25), run("msch", 4, 0), run("pmdg", 120000, 50, 50, 2))}
	return a, b
}

func TestMutation998RenumberedLink(t *testing.T) {
	ctx := context.Background()
	a, b := mutationRows998()
	wrong := *b
	wrong.BasicCode = "SKILL_TEST_OTHER"
	wrong.ParamWords = words(3, run("msch", 2, 0))
	b.ID++
	refs := refdata.NewMemStore()
	if err := refs.ImportSkills(ctx, []refdata.Skill{*a, wrong}); err != nil {
		t.Fatal(err)
	}
	if got := resurrectionMutation(ctx, refs, a); got != nil {
		t.Fatalf("unrelated replacement applied: %s", got.BasicCode)
	}
	if err := refs.ImportSkills(ctx, []refdata.Skill{*b}); err != nil {
		t.Fatal(err)
	}
	if got := resurrectionMutation(ctx, refs, a); got == nil || got.ID != b.ID {
		t.Fatalf("matched %v, want rank %s", got, b.BasicCode)
	}
}

func TestMutation998Resurrection(t *testing.T) {
	ctx := context.Background()
	row, form := mutationRows998()
	w := startFriendWorld(t, row, form)
	id := w.bram.id
	t.Cleanup(func() { dropResurrectOffer(id); forgetRows(false, id) })
	c, _ := w.chars.GetByID(ctx, id)
	hp, mp := c.MaxHP(), c.MaxMP()
	if _, dead, err := w.chars.ApplyDamage(ctx, id, hp); err != nil || !dead || !w.hub.SetLifeState(id, world.LifeAlive, world.LifeDead, time.Now()) {
		t.Fatal("fixture death failed")
	}
	cast := func() {
		t.Helper()
		res := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: id, TargetType: TargetCharacter, HasTargetType: true})
		if res.Error != "" {
			t.Fatalf("offer failed: %s", res.Error)
		}
		if p := w.bram.expect(t, party.OpInvitation); len(p.Data) != 5 || p.Data[0] != 8 {
			t.Fatalf("wrong question: %x", p.Data)
		}
	}
	cast()
	w.bram.send(t, party.OpInvitation, []byte{1, 0})
	deadline := time.Now().Add(time.Second)
	for reviewHasOffer(id) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if e, _ := w.hub.EntityByCharacterID(id); reviewHasOffer(id) || transformActive(id) || e.Life != world.LifeDead {
		t.Fatal("decline did not leave the player dead without a mutation")
	}
	cast()
	// A second offer without mutation cannot replace the one on screen.
	ordinary := *row
	ordinary.ParamWords = words(0, run("resu", 70, 15))
	target, _ := w.hub.EntityByCharacterID(id)
	if !offerResurrection(ctx, w.chars, nil, w.aria.id, &ordinary, target) {
		t.Fatal("second offer refused the cast instead of ignoring its question")
	}
	w.bram.send(t, party.OpInvitation, []byte{1, 1})
	w.bram.expect(t, OpReviveResult)
	w.bram.expect(t, OpCharacterStatsResult)
	for _, client := range []*friendClient{w.bram, w.aria} {
		start, err := DecodeBuffStart(client.expect(t, OpBuffStart).Data)
		if err != nil || start.OwnerID != id || start.SkillID != form.ID || start.DurationMs != 120000 || start.Disguise != "" {
			t.Fatalf("start for %d: %+v %v", client.id, start, err)
		}
	}
	if act := w.expectCast(t, w.aria, CastPhaseAct); act.SkillID != form.ID || act.CasterID != id {
		t.Fatalf("mutation activation: %+v", act)
	}
	stats, err := DecodeCharacterStatsResult(w.bram.expect(t, OpCharacterStatsResult).Data)
	if err != nil || int(stats.MaxHP) != hp*3/2 || int(stats.HP) != hp || !transformActive(id) || transformActive(w.aria.id) {
		t.Fatalf("after revival: %+v %v, normal HP %d", stats, err, hp)
	}
	for _, magic := range []bool{false, true} {
		if got := applyPlayerTaken(id, magic, 100); got != 50 {
			t.Errorf("taken %d", got)
		}
		if got := applyBuffDamage(id, magic, 100); got != 50 {
			t.Errorf("dealt %d", got)
		}
	}
	d, _ := skillDeps()
	d.mp.Refill(id, mp)
	expireBuffs(w.hub, time.Now().Add(121*time.Second))
	w.bram.expect(t, OpBuffEnd)
	w.aria.expect(t, OpBuffEnd)
	stats, err = DecodeCharacterStatsResult(w.bram.expect(t, OpCharacterStatsResult).Data)
	if err != nil || int(stats.MaxHP) != hp || int(stats.HP) != hp/4 || int(stats.MP) != mp/4 || transformActive(id) {
		t.Fatalf("end: %+v %v, normal HP/MP %d/%d", stats, err, hp, mp)
	}
}

func TestMutation998DoesNotRefill(t *testing.T) {
	_, form := mutationRows998()
	w := startFriendWorld(t, form)
	id := w.bram.id
	ctx := context.Background()
	d, _ := skillDeps()
	c, _ := w.chars.GetByID(ctx, id)
	if _, _, err := w.chars.ApplyDamage(ctx, id, c.HP-1); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.mp.Spend(id, c.MaxMP(), c.MaxMP()-2); !ok {
		t.Fatal("MP setup")
	}
	t.Cleanup(func() { forgetRows(false, id) })
	l := buffLock(id)
	l.Lock()
	out := startCasterBuffLocked(zoneOf(w.hub, id), form, id, time.Now())
	l.Unlock()
	if out != startDone {
		t.Fatal("form did not start")
	}
	endBuffsOf(w.hub, id)
	c, _ = w.chars.GetByID(ctx, id)
	if c.HP != 1 || d.mp.Current(id, c.MaxMP()) != 2 {
		t.Fatal("ending mutation refilled a low pool")
	}
}
