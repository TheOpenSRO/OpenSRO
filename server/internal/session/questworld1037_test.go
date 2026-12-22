package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1037: the quests' own worlds, on made-up quests in a made-up world.

type qwRig struct {
	*gwRig
	rt  *questRuntime
	q   *quest.Quest
	ctx context.Context
}

func newQWRig(t *testing.T, rule *quest.Rule, divide int, more ...*quest.Quest) *qwRig {
	t.Helper()
	gwRefExtra = func(tabs map[string]*reftable.Table) {
		tabs[gameworld.TableWorld].Append("41", "INS_T_QUEST", "1", "10", "8", "0", "0", "0", "0", "0", "xxx")
		tabs[gameworld.TableRegion].Append("41", "26045")
		tabs[gameworld.TableStartPos].Append("41", "26045", "1022", "-37", "796", "0")
		tabs[gameworld.TableWorld].Append("42", "INS_T_NEXT", "1", "10", "8", "0", "0", "0", "0", "0", "xxx")
		tabs[gameworld.TableRegion].Append("42", "26045")
		tabs[gameworld.TableStartPos].Append("42", "26045", "1022", "-37", "796", "0")
	}
	defer func() { gwRefExtra = nil }()
	rule.Kind = quest.RuleWorld
	rule.World.World, rule.World.Millis = "INS_T_QUEST", 1800000
	q := &quest.Quest{ID: 97, Code: "QNO_T", DivideType: divide, CompleteNPCs: []string{"NPC_T"}, StartNPCs: []string{"NPC_T"}, Rule: rule,
		Missions: []quest.Mission{{Type: quest.MissionKillMonster, Targets: []string{"MOB_LAST"}, Count: 1}}}
	r := &qwRig{gwRig: newGWRig(t, nil, map[string]int{"Aria": 90, "Bela": 90, "Cato": 90}), q: q, ctx: context.Background()}
	items := refdata.NewMemStore()
	items.ImportItems(r.ctx, []refdata.Item{{ID: 7101, CodeName: "ITEM_T_USE", MaxStack: 50},
		{ID: 7102, CodeName: "ITEM_T_GIVE", MaxStack: 50}, {ID: 7103, CodeName: "ITEM_T_FROM", MaxStack: 50}})
	InstallQuests(quest.NewCatalog(append([]*quest.Quest{q}, more...)), QuestDeps{Store: quest.NewMemStore(), Chars: r.chars, Inv: inventory.NewMemStore(nil),
		Items: items, Hub: r.hub, Parties: r.parties})
	r.rt = questRT.Load()
	d := gameWorldDeps()
	d.SpawnActor = func(w *gameworld.World, code, zone string, x, y, z float64) (int64, bool) {
		return w.Monsters.SpawnSpecies(zone, combat.Species{Name: code, CodeName: code, RefObjID: 3000}, x, y, z, 100, 1, 1, 0).ID, true
	}
	SetGameWorldDeps(d)
	t.Cleanup(func() { questRT.Store(nil) })
	for _, p := range r.players {
		r.take(p)
	}
	return r
}

// take starts the quest as the NPC would.
func (r *qwRig) take(p *gwPlayer) {
	ql, _ := r.rt.logOf(r.ctx, p.charID)
	_, give := quest.Start(ql.log, r.q)
	for _, it := range give {
		r.rt.addItem(r.ctx, p.charID, it.Code, it.Count)
	}
}

func (r *qwRig) state(p *gwPlayer) quest.State {
	ql, _ := r.rt.logOf(r.ctx, p.charID)
	return ql.snapshot(r.q.ID)
}

// enter opens the world for name and answers its layer.
func (r *qwRig) enter(name string) *questWorld {
	r.t.Helper()
	p := r.players[name]
	e, _ := r.hub.EntityByCharacterID(p.charID)
	if why, no := r.rt.worldRefusal(r.ctx, p.sess, e, r.q); no {
		r.t.Fatalf("%s refused: %s", name, why)
	}
	if !r.rt.openWorld(r.ctx, p.sess, e, r.q) {
		r.t.Fatal("no world")
	}
	qw := questWorldWith(p.charID)
	if qw == nil {
		r.t.Fatal("not in the world")
	}
	return qw
}

func (r *qwRig) ticks(from time.Time, n int) time.Time {
	for range n {
		from = from.Add(time.Second)
		for _, p := range r.players {
			forgetArrival(p.charID)
		}
		r.rt.tickWorlds(r.ctx, from)
	}
	return from
}

func only(t *testing.T, w *gameworld.World, code string) combat.Monster {
	t.Helper()
	var found []combat.Monster
	for _, m := range w.Monsters.AppendAll(nil) {
		if m.CodeName == code {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d %s, want one", len(found), code)
	}
	return found[0]
}

func partyRule() *quest.Rule {
	return &quest.Rule{Use: "ITEM_T_USE", From: "ITEM_T_FROM", Give: "ITEM_T_GIVE",
		Texts: map[string]string{quest.TextNotParty: "SN_NOTPARTY", quest.TextNotLeader: "SN_NOTLEADER", quest.TextFar: "SN_FAR"},
		World: &quest.WorldRule{Shape: gameworld.QuestWorldBoss, Party: true, ByItem: true, Hand: true, Fight: 20, Near: 20, Far: 100,
			Stages: []quest.WorldStage{{Monster: "MOB_FIRST", Says: []string{"SN_A"}, Dies: "SN_B", Wins: "SN_C"},
				{Monster: "MOB_LAST", Says: []string{"SN_D"}, Dies: "SN_E", Wins: "SN_F"}}}}
}

// A party's: the leader's item opens it, a fellow follows on the invitation,
// and the last boss's death gives the quest to both.
func TestQuestWorldParty(t *testing.T) {
	r := newQWRig(t, partyRule(), 1)
	a, b, c := r.players["Aria"], r.players["Bela"], r.players["Cato"]
	me := func(p *gwPlayer) string {
		e, _ := r.hub.EntityByCharacterID(p.charID)
		why, _ := r.rt.worldRefusal(r.ctx, p.sess, e, r.q)
		return why
	}
	if why := me(a); why != "SN_NOTPARTY" {
		t.Fatalf("alone: %q", why)
	}
	if _, err := r.parties.Form(party.Member{CharacterID: a.charID}, party.Member{CharacterID: b.charID}, 3); err != nil {
		t.Fatal(err)
	}
	if why := me(b); why != "SN_NOTLEADER" {
		t.Fatalf("the fellow: %q", why)
	}
	// Not at the place: refused, and the item stays.
	r.q.Rule.Spots = []quest.Spot{{Region: 1, Radius: 1}}
	ql, _ := r.rt.logOf(r.ctx, a.charID)
	e, _ := r.hub.EntityByCharacterID(a.charID)
	if act, why := r.rt.planUse(r.ctx, a.sess, e, ql, r.q, r.state(a), 0); act != nil || why != "SN_FAR" {
		t.Fatalf("away from the place: %q", why)
	}
	qw := r.enter("Aria")
	box := r.until("Bela", OpRequestBox).Data
	if len(box) != 22 || box[0] != questInviteKind || box[5] != 6 {
		t.Fatalf("invitation % x", box)
	}
	if questInviteAnswer(r.ctx, c.sess, e, nil) && questWorldWith(c.charID) != nil {
		t.Fatal("a stranger came along")
	}
	be, _ := r.hub.EntityByCharacterID(b.charID)
	if !questInviteAnswer(r.ctx, b.sess, be, []byte{1, 1}) || questWorldWith(b.charID) != qw {
		t.Fatal("the fellow is not in")
	}
	r.ticks(time.Now(), 31)
	boss := only(t, qw.w, "MOB_FIRST")
	if !qw.w.Monsters.Still(boss.ID, time.Now()) {
		t.Error("the boss moves before it has spoken")
	}
	if m, _, _ := qw.w.Monsters.ApplyDamage(boss.ID, 50); m.HP != 100 {
		t.Errorf("hurt before it has spoken: %d", m.HP)
	}
}

// The words, the clock, the kills and the way out.
func TestQuestWorldWon(t *testing.T) {
	r := newQWRig(t, partyRule(), 1)
	a, b := r.players["Aria"], r.players["Bela"]
	if _, err := r.parties.Form(party.Member{CharacterID: a.charID}, party.Member{CharacterID: b.charID}, 3); err != nil {
		t.Fatal(err)
	}
	qw := r.enter("Aria")
	be, _ := r.hub.EntityByCharacterID(b.charID)
	questInviteAnswer(r.ctx, b.sess, be, []byte{1, 1})
	now := r.ticks(time.Now(), 34)
	u, err := DecodeChatUpdate(r.until("Bela", OpChatUpdate).Data)
	if err != nil || u.Type != ChatNPC || u.Sender != "MOB_FIRST" || u.Message != "SN_A" {
		t.Fatalf("its words %+v %v", u, err)
	}
	now = r.ticks(now, 6)
	if st := r.state(b); st.Left != 1200 {
		t.Fatalf("the clock shows %d s", st.Left)
	}
	kill := func(code string) {
		m := only(t, qw.w, code)
		if qw.w.Monsters.Still(m.ID, time.Now()) {
			t.Fatalf("%s still held", code)
		}
		dead, died, _ := qw.w.Monsters.ApplyDamage(m.ID, 1000)
		if !died {
			t.Fatalf("%s lives", code)
		}
		questOnKill(r.ctx, a.sess, a.charID, dead)
	}
	kill("MOB_FIRST")
	if st := r.state(a); st.Status != quest.StatusAchieving {
		t.Fatalf("done after the first: %+v", st)
	}
	now = r.ticks(now, 40)
	kill("MOB_LAST")
	for n, p := range map[string]*gwPlayer{"Aria": a, "Bela": b} {
		if st := r.state(p); st.Status != quest.StatusAchievedButNotPaid || st.Left != 0 {
			t.Errorf("%s: %+v", n, st)
		}
		for code, want := range map[string]int{"ITEM_T_USE": 0, "ITEM_T_FROM": 0, "ITEM_T_GIVE": 1} {
			if got := r.rt.countItem(r.ctx, p.charID, code); got != want {
				t.Errorf("%s holds %d %s, want %d", n, got, code, want)
			}
		}
	}
	if len(gatesIn(qw.w)) != 1 {
		t.Error("no way out")
	}
	r.ticks(now, 61)
	eventually(t, "the world closed and both are back", func() bool {
		_, in := r.hub.EntityByCharacterID(a.charID)
		_, in2 := r.hub.EntityByCharacterID(b.charID)
		return qw.w.Closed() && in && in2
	})
}

// Leaving the party inside puts a player out.
func TestQuestWorldPartyLeft(t *testing.T) {
	r := newQWRig(t, partyRule(), 1)
	a, b := r.players["Aria"], r.players["Bela"]
	if _, err := r.parties.Form(party.Member{CharacterID: a.charID}, party.Member{CharacterID: b.charID}, 3); err != nil {
		t.Fatal(err)
	}
	qw := r.enter("Aria")
	r.ticks(time.Now(), 3)
	if questWorldWith(a.charID) != qw {
		t.Fatal("put out with the party whole")
	}
	r.parties.Remove(b.charID, 0)
	r.ticks(time.Now(), 1)
	if questWorldWith(a.charID) != nil {
		t.Fatal("still in without a party")
	}
}

func soloRule(shape string) *quest.Rule {
	return &quest.Rule{Use: "ITEM_T_USE", Supply: 5, Radius: 300, Targets: []string{"MOB_LAST", "MOB_ADD"},
		Texts: map[string]string{quest.TextPage: "SN_PAGE", quest.TextEnter: "SN_ENTER", quest.TextPass: "SN_PASS", quest.TextFail: "SN_FAIL"},
		World: &quest.WorldRule{Shape: shape, Boss: "MOB_LAST", Add: "MOB_ADD", AddEvery: 30, Near: 90, Far: 100,
			BossAt: &quest.Spot{Region: 26045, X: 1022, Y: -37, Z: 796}}}
}

// The test: a trap holds a soldier, the captain's death passes it.
func TestQuestWorldTest(t *testing.T) {
	r := newQWRig(t, soloRule(gameworld.QuestWorldTest), 0)
	a := r.players["Aria"]
	qw := r.enter("Aria")
	r.ticks(time.Now(), 12)
	boss := only(t, qw.w, "MOB_LAST")
	add := only(t, qw.w, "MOB_ADD")
	e, _ := qw.w.Hub.EntityByCharacterID(a.charID)
	e.Zone, e.Pos.X, e.Pos.Z = add.Zone, add.X, add.Z
	act, why := r.rt.trapSoldier(e, r.q.Rule, add.ID)
	if act == nil {
		t.Fatalf("trap refused: %s", why)
	}
	act()
	if !qw.w.Monsters.Still(add.ID, time.Now()) || qw.w.Monsters.Still(add.ID, time.Now().Add(11*time.Second)) {
		t.Error("not held for ten seconds")
	}
	if m, _, _ := qw.w.Monsters.ApplyDamage(add.ID, 10); m.HP != 90 {
		t.Error("a trapped soldier cannot be hurt")
	}
	dead, _, _ := qw.w.Monsters.ApplyDamage(boss.ID, 1000)
	questOnKill(r.ctx, a.sess, a.charID, dead)
	if st := r.state(a); st.Status != quest.StatusAchievedButNotPaid {
		t.Fatalf("not passed: %+v", st)
	}
	eventually(t, "back", func() bool { _, in := r.hub.EntityByCharacterID(a.charID); return in })
}

// A ghost killed by a wound, with nobody berserk: not counted.
func TestQuestWorldGhostLost(t *testing.T) {
	rule := soloRule(gameworld.QuestWorldGhost)
	rule.World.Scene = "scene_t"
	r := newQWRig(t, rule, 0)
	a := r.players["Aria"]
	qw := r.enter("Aria")
	now := r.ticks(time.Now(), 1)
	if got := r.until("Aria", OpScriptScene).Data; string(got[2:9]) != "scene_t" {
		t.Fatalf("scene % x", got)
	}
	now = r.ticks(now, 13)
	qw.w.Monsters.ApplyDamage(only(t, qw.w, "MOB_LAST").ID, 1000)
	r.ticks(now, 4)
	if st := r.state(a); st.Status != quest.StatusAchieving || st.Left != 0 {
		t.Fatalf("%+v", st)
	}
	if !qw.fight.Leaving() {
		t.Error("the world goes on without its ghost")
	}
}

// A clock saved in a world that is gone runs nowhere and gives nothing up.
func TestQuestWorldClockOutside(t *testing.T) {
	r := newQWRig(t, soloRule(gameworld.QuestWorldTest), 0)
	a := r.players["Aria"]
	ql, _ := r.rt.logOf(r.ctx, a.charID)
	ql.log[r.q.ID].Left = 300
	r.rt.tickRules(r.ctx, time.Now())
	if st := r.state(a); st.Status != quest.StatusAchieving || st.Left != 0 {
		t.Fatalf("%+v", st)
	}
}

// Without a mesh a boss comes where someone has stood, as near the asked
// distance as the trail has it, at that place's height.
func TestQuestWorldTrail(t *testing.T) {
	qw := &questWorld{}
	for x := 0.0; x <= 150; x += 5 {
		qw.walked(world.Entity{Zone: "dungeon/32771", Pos: world.Position{X: x, Y: x / 10, Z: 7}})
	}
	if len(qw.trail) != 16 {
		t.Fatalf("%d steps kept, want one each 10", len(qw.trail))
	}
	here := world.Position{X: 150, Y: 15, Z: 7}
	if got := qw.nearest("dungeon/32771", here, 95); got.X != 50 && got.X != 60 || got.Y != got.X/10 {
		t.Fatalf("at %+v", got)
	}
	if got := qw.nearest("dungeon/32771", here, 195); got.X != 0 {
		t.Fatalf("farther than the trail: %+v", got)
	}
	if got := qw.nearest("jangan", here, 95); got != here {
		t.Fatalf("no trail there: %+v", got)
	}
}
