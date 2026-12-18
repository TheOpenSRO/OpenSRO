package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skillparam"
)

func TestBlessingCaps998(t *testing.T) {
	row := func(id int64, params ...[]any) *refdata.Skill {
		return &refdata.Skill{ID: id, GroupID: id, BasicLevel: 1, ReqLearnSP: 1, Activity: 2, ActionKind: 3,
			TargetRequired: true, TargetAlly: true, TargetParty: true, NoCombatParam: true, ZeroDamage: true,
			DuraMs: 60000, ParamWords: words(3, params...)}
	}
	def := row(998401, run("defp", 9, 12, 100), get988("HLBP"), get988("HLSM"))
	attr := row(998402, run("stri", 20, 50), run("inti", 20, 50))
	w := startFriendWorld(t, def, attr)
	owner := w.bram.id
	grant988(t, w.aria.id, map[skillparam.Code]int{"HLBP": 12, "HLSM": 11})
	// A separate defence buff on the recipient. Its flat and percentage
	// entries count toward the cap, while the old blessing itself must not.
	other := row(998403, run("defp", 8, 9, 0), run("defr", 20, 10), run("stri", 1, 0), run("inti", 3, 0))
	if _, _, why, _ := buffBooks.Start(owner, buffSpec(other, owner), time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	c, err := w.chars.GetByID(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	str, intel := c.TotalStr(), c.TotalInt()
	physical := float64(int((float64(str)*0.19 + 8) * 1.2))
	magical := float64(int((float64(intel)*0.305 + 9) * 1.1))
	cast := func(skill *refdata.Skill) {
		t.Helper()
		ar := w.cast(t, &UseSkillRequest{SkillID: skill.ID, TargetMonsterID: owner, TargetType: TargetCharacter, HasTargetType: true})
		if ar.Error != "" {
			t.Fatal(ar.Error)
		}
	}
	for i := 0; i < 2; i++ {
		cast(def)
		got := buffBooks.ParamTotals(owner)
		if got[buff.ParamPhysDefFlat].Flat != 8+physical || got[buff.ParamMagDefFlat].Flat != 9+magical {
			t.Fatalf("cast %d: grants %+v, want defence %.0f/%.0f over 8/9", i, got, physical, magical)
		}
	}
	for i := 0; i < 2; i++ {
		cast(attr)
		got := buffBooks.ParamTotals(owner)
		if got[buff.ParamStr].Flat != 1+float64(str)/2 || got[buff.ParamInt].Flat != 3+float64(intel)/2 {
			t.Fatalf("cast %d: grants %+v, want half of %d/%d over 1/3", i, got, str, intel)
		}
		if got[buff.ParamPhysDefFlat].Flat != 8+physical || got[buff.ParamMagDefFlat].Flat != 9+magical {
			t.Fatal("a later change to STR or INT changed the engaged defence grant")
		}
	}
	if got := buffBooks.ParamTotals(w.aria.id); len(got) > 0 {
		t.Fatalf("caster gained stats: %+v", got)
	}
	if got := buffSpec(def, w.aria.id).Stats; len(got) != 2 || got[0].Value != 21 || got[1].Value != 23 {
		t.Fatalf("altered cast template: %+v", got)
	}
}

func TestHarmonyRegen998(t *testing.T) {
	f := startDeadWorldFixture(t)
	ctx := context.Background()
	c, err := f.chars.GetByID(ctx, f.aria)
	if err != nil {
		t.Fatal(err)
	}
	id, maxHP, maxMP := c.ID, c.MaxHP(), c.MaxMP()
	if _, _, err := f.chars.ApplyDamage(ctx, id, maxHP/2); err != nil {
		t.Fatal(err)
	}
	mp := mana.NewTracker()
	if _, ok := mp.Spend(id, maxMP, maxMP/2); !ok {
		t.Fatal("mana")
	}
	buffBooks.EndAll(id)
	t.Cleanup(func() { buffBooks.EndAll(id) })
	tick := func(hpRate, mpRate float32) {
		t.Helper()
		before, _ := f.chars.GetByID(ctx, id)
		mpBefore := mp.Current(id, maxMP)
		regenPass(ctx, f.hub, f.chars, RegenDeps{Mana: mp}, nil, time.Now(), true)
		after, _ := f.chars.GetByID(ctx, id)
		if got, want := after.HP-before.HP, engineRegen(maxHP, hpRate); got != want {
			t.Fatalf("HP tick %d want %d", got, want)
		}
		if got, want := mp.Current(id, maxMP)-mpBefore, engineRegen(maxMP, mpRate); got != want {
			t.Fatalf("MP tick %d want %d", got, want)
		}
	}
	harmony := &refdata.Skill{ID: 998404, GroupID: 998404, ActionKind: 3, DuraMs: 60000, ParamWords: words(3, run("irgc", 200, 100))}
	if _, _, why, _ := buffBooks.Start(id, buffSpec(harmony, id), time.Now()); why != buff.NotRefused {
		t.Fatal(why)
	}
	tick(2.4, 1.6)
	buffBooks.EndAll(id)
	tick(0.8, 0.8)
}
