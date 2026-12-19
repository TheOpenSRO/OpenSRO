package session

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func newAreaEnemy(t *testing.T, w *friendWorld, name string, job byte) *friendClient {
	t.Helper()
	ctx := context.Background()
	client := w.enterExtra(name)
	if err := w.chars.SetLeveling(ctx, client.id, 70, 0, 0, 120, 120); err != nil {
		t.Fatal(err)
	}
	w.hub.SetLevel(client.id, 70)
	if err := w.chars.ResetHP(ctx, client.id); err != nil {
		t.Fatal(err)
	}
	jobStates.Store(client.id, job)
	t.Cleanup(func() { jobStates.Delete(client.id); buffBooks.EndAll(client.id) })
	return client
}

func areaRow(kind, limit, flags int) *refdata.Skill {
	row := lifeDrainRow()
	row.ParamWords = words(0, run("lfst", 100), run("efr", 1, kind, 35, limit, 35, flags))
	row.Range = 150
	return row
}
func areaHP(t *testing.T, w *friendWorld, id int64) int {
	t.Helper()
	ch, err := w.chars.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return ch.HP
}
func areaPlace(t *testing.T, w *friendWorld, id int64, dx, dz float64) world.Entity {
	t.Helper()
	pos := entity(t, w.hub, w.aria.id).Pos
	pos.X += dx
	pos.Z += dz
	w.hub.Relocate(entity(t, w.hub, id).Session, pos, world.MoveRelocate, 0)
	return entity(t, w.hub, id)
}

func TestAreaMixedCast(t *testing.T) {
	for _, primary := range []string{"player", "monster"} {
		t.Run(primary, func(t *testing.T) {
			row := areaRow(2, 3, 24)
			row.CastingTimeMs = 120
			w := chainFighters(t, row)
			a, b := w.aria.id, w.bram.id
			third := newAreaEnemy(t, w, "Cara", jobs.StateHunter)
			pos := areaPlace(t, w, b, 15, 0).Pos
			areaPlace(t, w, third.id, 21, 0)
			zone := entity(t, w.hub, a).Zone
			m := w.monsters.Spawn(zone, "Dummy", pos.X+2, pos.Y, pos.Z, 10000, 0, 0, 0)
			outside := w.monsters.Spawn(zone, "Dummy", pos.X+11, pos.Y, pos.Z, 10000, 0, 0, 0)
			hp, _, _ := w.chars.ApplyDamage(context.Background(), a, 500)
			beforeB, beforeC := areaHP(t, w, b), areaHP(t, w, third.id)
			req := &UseSkillRequest{SkillID: row.ID, TargetMonsterID: b, TargetType: TargetCharacter, HasTargetType: true}
			wantB, wantMob := 100, 65
			if primary == "monster" {
				req.TargetType = TargetEntity
				req.TargetMonsterID = m.ID
				wantB, wantMob = 65, 100
			}
			ar := w.cast(t, req)
			if ar.Error != "" || ar.Action == nil || len(ar.Action.Targets) != 3 {
				t.Fatalf("action %+v / %+v", ar, ar.Action)
			}
			actual, _ := w.monsters.Get(m.ID)
			extra, _ := w.monsters.Get(outside.ID)
			if actual.HP != 10000-wantMob || extra.HP != 10000 || areaHP(t, w, b) != beforeB-wantB || areaHP(t, w, third.id) != beforeC-42 {
				t.Fatalf("mob=%d outside=%d B=%d C=%d", 10000-actual.HP, 10000-extra.HP, beforeB-areaHP(t, w, b), beforeC-areaHP(t, w, third.id))
			}
			if ar.MonsterDamage != 100 || int(ar.PlayerHP) != hp+207-int(ar.PlayerDamageTaken) {
				t.Fatalf("primary or drain %+v hp %d", ar, hp)
			}
			for _, client := range []*friendClient{w.bram, third} {
				start := w.expectCast(t, client, CastPhaseStart)
				act := w.expectCast(t, client, CastPhaseAct)
				if act.CastID != start.CastID || act.Action == nil || len(act.Action.Targets) != 3 {
					t.Fatalf("act %+v", act)
				}
				seen := map[uint32]int{}
				for range 2 {
					strike := client.expect(t, OpPlayerStruck).Data
					if strike[13]&64 == 0 {
						t.Fatalf("missing pairing %x", strike)
					}
					seen[binary.LittleEndian.Uint32(strike[5:])] = int(binary.LittleEndian.Uint32(strike[9:]))
				}
				if seen[uint32(b)] != wantB || seen[uint32(third.id)] != 42 {
					t.Fatalf("strikes %v", seen)
				}
			}
		})
	}
}

func TestAreaProtectionAndCap(t *testing.T) {
	row := areaRow(1, 2, 24)
	w := chainFighters(t, row)
	a, b := w.aria.id, w.bram.id
	areaPlace(t, w, b, 15, 0)
	ally := newAreaEnemy(t, w, "Dara", jobs.StateHunter)
	areaPlace(t, w, ally.id, 4, 0)
	if _, err := w.parties.Form(party.Member{Session: gateway.NewTestSession(71), CharacterID: a, Name: "Aria", Level: 70}, party.Member{Session: gateway.NewTestSession(72), CharacterID: ally.id, Name: "Dara"}, party.FlagExpShare); err != nil {
		t.Fatal(err)
	}
	neutral := newAreaEnemy(t, w, "Elin", jobs.StateNone)
	areaPlace(t, w, neutral.id, 2, 0)
	other := newAreaEnemy(t, w, "Faye", jobs.StateHunter)
	areaPlace(t, w, other.id, 8, 0)
	old := playerKilling.Swap(true)
	t.Cleanup(func() { playerKilling.Store(old) })
	before := areaHP(t, w, other.id)
	res := w.cast(t, &UseSkillRequest{SkillID: row.ID, TargetMonsterID: b, TargetType: TargetCharacter, HasTargetType: true})
	if res.Error != "" || res.Action == nil || len(res.Action.Targets) != 2 || areaHP(t, w, other.id) != before-65 || areaHP(t, w, neutral.id) != before || areaHP(t, w, ally.id) != before || pkHolds(a, neutral.id) {
		t.Fatalf("protected target or cap %+v / %+v", res, res.Action)
	}
}

func TestAreaSelection(t *testing.T) {
	w := chainFighters(t)
	a, b := w.aria.id, w.bram.id
	caster := entity(t, w.hub, a)
	victim := areaPlace(t, w, b, 14, 0)
	first := monsterAreaTarget(combat.Monster{ID: b, Zone: caster.Zone, X: caster.Pos.X + 12, Y: caster.Pos.Y, Z: caster.Pos.Z})
	cc := castContext{ctx: context.Background(), d: combatDeps{hub: w.hub}, casterID: a, attacker: caster, now: time.Now()}
	for _, kind := range []int{1, 2, 3, 4, 6} {
		cc.row = areaRow(kind, 2, 8)
		got := cc.collectArea(cc.row, first, 100)
		if len(got) != 2 || got[0].key() == got[1].key() || got[1].ID != b || got[1].Share != 65 {
			t.Fatalf("kind %d: %+v", kind, got)
		}
	}
	cc.row = areaRow(2, 4, 24)
	for _, kind := range []int{cos.KindAbility, cos.KindRide} {
		o := &cosObj{owner: b, kind: kind, zone: victim.Zone, pos: victim.Pos, rec: cos.Record{ID: int64(kind + 90), HP: 1000}, row: species.Row{MaxHP: 1000}}
		cosWorld.add(o)
		t.Cleanup(func() { cosWorld.remove(o) })
		if kind == cos.KindRide {
			riders.Store(b, o)
			t.Cleanup(func() { riders.Delete(b) })
		}
	}
	got := cc.collectArea(cc.row, first, 100)
	if len(got) != 2 || got[1].opponent == nil || got[1].opponent.cos != riderMount(b) {
		t.Fatalf("ride only %+v", got)
	}
	if _, _, why, _ := buffBooks.Start(b, buff.Spec{SkillID: 1004021, GroupID: 1004021, CasterID: b, DuraMs: 30000, Sight: buff.Sight{Hide: 2, Rank: 1}}, time.Now()); why != 0 {
		t.Fatal(why)
	}
	if len(cc.collectArea(cc.row, first, 100)) != 1 {
		t.Fatal("hidden owner leaked through pet")
	}
	block := &ActionBlock{Targets: []ActionTarget{{UID: uint32(b), Kind: ActionTargetCharacter}, {UID: uint32(b), Kind: ActionTargetMonster}}}
	filtered := visibleHits(a, block)
	if len(filtered.Targets) != 1 || filtered.Targets[0].Kind != ActionTargetMonster || len(block.Targets) != 2 {
		t.Fatalf("filter %+v", filtered)
	}
}

// A link picks targets again when its own attack starts. A player who
// joins the other side after the head cannot be struck on the old terms.
func TestAreaChainAndProtection(t *testing.T) {
	head, link := r785Rows()[r785Head], r785Rows()[r785Link]
	head.ActionDurationMs = 810
	link.ParamWords = words(0, run("att", 5, 100, 25, 25, 0), run("efr", 1, 2, 35, 3, 35, 24))
	w := chainFighters(t, head, link)
	b := w.bram.id
	areaPlace(t, w, b, 10, 0)
	other := newAreaEnemy(t, w, "Cara", jobs.StateHunter)
	areaPlace(t, w, other.id, 13, 0)
	withdrawn := newAreaEnemy(t, w, "Dara", jobs.StateHunter)
	areaPlace(t, w, withdrawn.id, 11, 0)
	before := areaHP(t, w, other.id)
	ar := w.cast(t, &UseSkillRequest{SkillID: head.ID, TargetMonsterID: b, TargetType: TargetCharacter, HasTargetType: true})
	if ar.Error != "" || len(ar.Action.Targets) != 1 {
		t.Fatal(ar)
	}
	jobStates.Delete(withdrawn.id)
	w.aria.expect(t, OpPlayerStruck)
	w.expectCast(t, w.aria, CastPhaseStart)
	act := w.expectCast(t, w.aria, CastPhaseAct)
	if act.Action == nil || len(act.Action.Targets) != 2 || act.Action.Targets[1].UID != uint32(other.id) || areaHP(t, w, other.id) >= before || areaHP(t, w, withdrawn.id) != before {
		t.Fatalf("link %+v", act.Action)
	}
}

func TestAreaLightning(t *testing.T) {
	w := chainFighters(t)
	caster := entity(t, w.hub, w.aria.id)
	zone, pos := caster.Zone, caster.Pos
	first := monsterAreaTarget(*w.monsters.Spawn(zone, "Alpha", pos.X+12, pos.Y, pos.Z, 1000, 0, 0, 0))
	areaPlace(t, w, w.bram.id, 14, 0)
	cc := castContext{ctx: context.Background(), d: combatDeps{hub: w.hub, monsters: w.monsters, eq: fixedEquipment{}, items: stubCombatItems{}}, casterID: caster.CharacterID, attacker: caster, now: time.Now()}
	lightning := &refdata.Skill{ParamWords: words(3, run("efr", 1, 6, 35, 2, 80, 24))}
	cc.imbue = &imbueTerms{row: lightning}
	extra := cc.attackArea(first, true)
	if len(extra) != 2 || extra[1].opponent == nil || extra[1].Share != 20 || extra[1].Role != 1 {
		t.Fatalf("jump %+v", extra)
	}
	w.monsters.Spawn(zone, "Beta", pos.X+19, pos.Y, pos.Z, 1000, 0, 0, 0)
	cc.row = areaRow(2, 2, 16)
	normal := cc.attackArea(first, false)
	if len(normal) != 2 || normal[1].opponent != nil || normal[1].Role != 0 || normal[1].Share != 65 {
		t.Fatalf("unexpected jump after area %+v", normal)
	}
}
