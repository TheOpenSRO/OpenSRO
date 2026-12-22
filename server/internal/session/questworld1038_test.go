package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/quest"
)

// Round 1038: a story whose worlds lead into each other, on made-up quests.

func storyRig(t *testing.T) (*qwRig, *quest.Quest) {
	next := &quest.Quest{ID: 98, Code: "QNO_T_NEXT", CompleteNPCs: []string{"NPC_T"}, StartNPCs: []string{"NPC_T"},
		Rule: &quest.Rule{Kind: quest.RuleWorld, Texts: map[string]string{quest.TextStranded: "SN_GONE", quest.TextFail: "SN_LATE"},
			Spots: []quest.Spot{{Region: 26045, X: 1022, Y: -37, Z: 796, Radius: 100}},
			World: &quest.WorldRule{World: "INS_T_NEXT", Millis: 1800000, Shape: gameworld.QuestWorldEscort, SceneSecs: 5, Scene: "scene_n", Escort: "NPC_T_COS",
				Add: "MOB_ADD", AddEvery: 60, Near: 90, Far: 100, Lines: []quest.WorldLine{{Key: "SN_L", Secs: 5}}, Auto: true, Back: "QNO_T"}},
		Missions: []quest.Mission{{Type: quest.MissionCatchMonster, Count: 1}}}
	first := &quest.Rule{Texts: map[string]string{quest.TextPage: "SN_PAGE", quest.TextEnter: "SN_ENTER"},
		World: &quest.WorldRule{Shape: gameworld.QuestWorldScene, Scene: "scene_t", SceneSecs: 10, Auto: true, Next: "QNO_T_NEXT", Toll: "ITEM_T_FROM"}}
	r := newQWRig(t, first, 0, next)
	SetCOSDeps(cos.NewMemStore(), nil, cosFixtureTable(t), nil, nil, nil, r.chars, r.hub, nil, nil)
	t.Cleanup(func() { SetCOSDeps(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil) })
	return r, next
}

func (r *qwRig) stateOf(p *gwPlayer, q *quest.Quest) quest.State {
	ql, _ := r.rt.logOf(r.ctx, p.charID)
	return ql.snapshot(q.ID)
}

// The scene pays the first quest and leads into the second one's world,
// whose way ends where the player stands already.
func TestQuestStoryGoesOn(t *testing.T) {
	r, next := storyRig(t)
	a := r.players["Aria"]
	e, _ := r.hub.EntityByCharacterID(a.charID)
	if _, no := r.rt.worldRefusal(r.ctx, a.sess, e, r.q); !no {
		t.Fatal("in without the letter")
	}
	r.rt.addItem(r.ctx, a.charID, "ITEM_T_FROM", 1)
	qw := r.enter("Aria")
	if r.rt.countItem(r.ctx, a.charID, "ITEM_T_FROM") != 0 {
		t.Error("the letter is still there")
	}
	now := r.ticks(time.Now(), 11)
	eventually(t, "the next world", func() bool { w := questWorldWith(a.charID); return w != nil && w != qw })
	n := questWorldWith(a.charID)
	if st := r.state(a); st.Status != quest.StatusAchieved {
		t.Fatalf("the first: %+v", st)
	}
	if st := r.stateOf(a, next); st.Status != quest.StatusAchieving {
		t.Fatalf("the second: %+v", st)
	}
	// The first world stands a while longer; the companion is not its.
	now = r.ticks(now, 7)
	o := escortOf(a.charID)
	if o == nil || n.escort.Load() != o {
		t.Fatalf("no companion: %+v", o)
	}
	// It follows inside the instance, and has that world's monsters.
	me, _ := n.w.Hub.EntityByCharacterID(a.charID)
	cosWorld.mu.Lock()
	o.pos.X += 200
	from := o.pos
	cosWorld.mu.Unlock()
	cosWorld.tick(r.ctx, now)
	cosWorld.tick(r.ctx, now.Add(time.Second))
	cosWorld.mu.Lock()
	at := o.at(now.Add(time.Second))
	cosWorld.mu.Unlock()
	if cosDistance(at, me.Pos) >= cosDistance(from, me.Pos) {
		t.Errorf("the companion stands at %+v, its player at %+v", at, me.Pos)
	}
	if cd := cosDepsIn(combatDeps{}, n.w.Hub); cd.hub != n.w.Hub || cd.monsters != n.w.Monsters || cd.ground != n.w.Ground {
		t.Error("a pet in an instance looks at another world")
	}
	now = r.ticks(now, 2)
	if qw.w.Closed() || escortOf(a.charID) != o {
		t.Fatal("the first world sent the companion away")
	}
	r.ticks(now, 5)
	if st := r.stateOf(a, next); st.Status != quest.StatusAchieved {
		t.Fatalf("not paid at the end: %+v", st)
	}
	eventually(t, "back where it began", func() bool {
		_, in := r.hub.EntityByCharacterID(a.charID)
		return in && escortOf(a.charID) == nil
	})
}

// Given up, the first is to be done again.
func TestQuestStoryGivenUp(t *testing.T) {
	r, next := storyRig(t)
	a := r.players["Aria"]
	ql, _ := r.rt.logOf(r.ctx, a.charID)
	ql.log[r.q.ID].Status, ql.log[r.q.ID].Achieved = quest.StatusAchieved, 1
	e, _ := r.hub.EntityByCharacterID(a.charID)
	if !r.rt.startNow(r.ctx, e, next) || !r.rt.startNow(r.ctx, e, next) {
		t.Fatal("it did not start")
	}
	talk := &questTalk{characterID: a.charID, npc: "NPC_T"}
	if !r.rt.worldPage(r.ctx, a.sess, e, talk, next, r.stateOf(a, next)) || talk.stage != talkWorld {
		t.Fatal("no page for a story whose world is gone")
	}
	r.rt.answerWorld(r.ctx, a.sess, e, talk, next, quest.RespListBase)
	if ql.log[next.ID] != nil || ql.log[r.q.ID] != nil {
		t.Fatalf("left: %+v %+v", ql.log[next.ID], ql.log[r.q.ID])
	}
	if r.rt.startNow(r.ctx, e, r.q); ql.log[r.q.ID] == nil {
		t.Error("the first cannot be done again")
	}
}

// A boss's world leads the leader into the next; a fellow is asked again.
func TestQuestBossesGoOn(t *testing.T) {
	rule := partyRule()
	st := rule.World.Stages
	st[0].World, st[0].Millis, st[0].Fight = "INS_T_QUEST", 1800000, 20
	st[1].World, st[1].Millis, st[1].Fight = "INS_T_NEXT", 1800000, 30
	r := newQWRig(t, rule, 1)
	a, b := r.players["Aria"], r.players["Bela"]
	if _, err := r.parties.Form(party.Member{CharacterID: a.charID}, party.Member{CharacterID: b.charID}, 3); err != nil {
		t.Fatal(err)
	}
	qw := r.enter("Aria")
	be, _ := r.hub.EntityByCharacterID(b.charID)
	questInviteAnswer(r.ctx, b.sess, be, []byte{1, 1})
	now := r.ticks(time.Now(), 40)
	dead, _, _ := qw.w.Monsters.ApplyDamage(only(t, qw.w, "MOB_FIRST").ID, 1000)
	questOnKill(r.ctx, a.sess, a.charID, dead)
	now = r.ticks(now, 25) // the kill's minute runs from the real clock, 40 s behind
	eventually(t, "the leader is on", func() bool { w := questWorldWith(a.charID); return w != nil && w != qw })
	n := questWorldWith(a.charID)
	if questWorldWith(b.charID) != qw {
		t.Fatal("the fellow was taken along unasked")
	}
	eventually(t, "the fellow is asked", func() bool {
		questWorlds.mu.Lock()
		defer questWorlds.mu.Unlock()
		return questWorlds.invites[b.charID].qw == n
	})
	be, _ = qw.w.Hub.EntityByCharacterID(b.charID)
	questInviteAnswer(r.ctx, b.sess, be, []byte{1, 1})
	if questWorldWith(b.charID) != n {
		t.Fatal("the fellow did not follow")
	}
	r.ticks(now, 40)
	if s := r.state(a); s.Left != 1800 || s.Status != quest.StatusAchieving {
		t.Fatalf("the last fight: %+v", s)
	}
	only(t, n.w, "MOB_LAST")
}

// Whoever speaks is named by its text key, not its code.
func TestQuestSpeaker(t *testing.T) {
	SetCOSDeps(cos.NewMemStore(), nil, cosFixtureTable(t), nil, nil, nil, nil, nil, nil, nil)
	t.Cleanup(func() { SetCOSDeps(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil) })
	was := gameWorldDeps()
	t.Cleanup(func() { SetGameWorldDeps(was) })
	SetGameWorldDeps(GameWorldDeps{NameKey: func(code string) string {
		return map[string]string{"MOB_T_TWO": "SN_MOB_T_CLON"}[code]
	}})
	for code, want := range map[string]string{"NPC_T_COS": "NPC_T_FRIEND", "MOB_T_TWO": "MOB_T_CLON", "MOB_T_NONE": "MOB_T_NONE"} {
		if got := speaker(code); got != want {
			t.Errorf("%s speaks as %q, want %q", code, got, want)
		}
	}
}
