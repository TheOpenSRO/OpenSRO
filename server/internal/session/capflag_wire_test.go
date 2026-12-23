package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1043, over the wire: a swing and a skill at a monster behind a closed
// door are answered with the original's refusal and hurt nothing; the same two
// land once the door is open.
func TestABlowThroughAClosedDoor(t *testing.T) {
	w := startR785World(t)
	red, blue := &gameworld.Barrier{}, &gameworld.Barrier{}
	m := &ctfMatch{w: &gameworld.World{Hub: w.hub}, doors: [2]*gameworld.Barrier{red, blue}}
	ctfRuntime.Store(&ctfRun{playing: map[int64]*ctfMatch{w.aria: m}})
	eventTeams.Store(w.aria, uint8(0))
	t.Cleanup(func() { ctfRuntime.Store(nil); eventTeams.Delete(w.aria) })
	w.hub.ChangeZone(w.me.Session, w.me.Zone, world.Position{X: 1300, Z: 110})
	w.me, _ = w.hub.EntityByCharacterID(w.aria)
	const hp = 1000000
	id := w.spawn(0, -14, hp)
	hurt := func() bool { mob, _ := w.monsters.Get(id); return mob.HP < hp }
	const want = "UIIT_SKILL_USE_FAIL_PATH_INTERRUPTED"
	w.send(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: id}).Encode())
	if r, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || r.Error != want {
		t.Fatalf("a swing through the door: %v %+v", err, r)
	}
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: r785Knock, TargetMonsterID: id}).Encode())
	if r, err := DecodeAttackResult(w.next(t, OpAttackResult).Data); err != nil || r.Error != want {
		t.Fatalf("a skill through the door: %v %+v", err, r)
	}
	time.Sleep(300 * time.Millisecond)
	if hurt() {
		t.Fatal("hurt through a closed door")
	}
	red.Open()
	if r := w.cast(t, &UseSkillRequest{CharacterName: "Aria", SkillID: r785Knock, TargetMonsterID: id}); r.Error != "" || !hurt() {
		t.Fatalf("through the open door: %+v", r)
	}
}
