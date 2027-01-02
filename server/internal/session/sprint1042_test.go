package session

import (
	"math"
	"testing"

	"github.com/TrueSRO/TrueSRO/server/internal/navmesh"
	"github.com/TrueSRO/TrueSRO/server/internal/world"
)

const sprint1042 = 950101 // a blow with tel3 [500 100]

// The cast itself, over the wire: the target stands on the far side of the
// wall and the caster is put inside it.
func TestSprintCastStopsAtADungeonWall(t *testing.T) {
	oneRoomDungeon(t, 20.3)
	row := *r785Rows()[r785Knock]
	row.ID, row.GroupID, row.BasicCode = sprint1042, sprint1042, "SKILL_TEST_SPRINT_01"
	row.ParamWords = words(0, run("att", 4|1, 100, 10, 10, 100), run("tel3", 500, 100))
	w := startR785World(t, &row)
	w.hub.ChangeZone(w.me.Session, "dungeon/32777", world.Position{X: 100, Z: 100})
	me, ok := w.hub.EntityByCharacterID(w.aria)
	if !ok || me.Zone != "dungeon/32777" {
		t.Fatalf("not in the dungeon: %+v", me)
	}
	w.me = me
	id := w.spawn(60, 0, 100000)
	w.send(t, OpUseSkill, (&UseSkillRequest{CharacterName: "Aria", SkillID: sprint1042, TargetMonsterID: id}).Encode())
	mv, err := DecodeSkillMove(w.next(t, OpSkillMove).Data)
	if err != nil {
		t.Fatal(err)
	}
	if mv.X < 117 || mv.X > 120.3 || mv.Z != 100 {
		t.Fatalf("put at %v, %v; the wall is at 120.3", mv.X, mv.Z)
	}
	ar, err := DecodeAttackResult(w.next(t, OpAttackResult).Data)
	if err != nil || ar.Error == "" {
		t.Fatalf("expected blocked blow after sprint, got %+v (%v)", ar, err)
	}
	if m, ok := w.monsters.Get(id); !ok || m.HP != 100000 {
		t.Fatal("sprint hit through the wall")
	}
}

// Round 1042: a sprint in a dungeon stops at the wall on its way, and the
// whole-unit point it is put at is on a floor. One room, 40 x 40 with walls
// at +-20.3 so that cutting toward zero alone does not decide it: the room
// stands at x 100, z -100 (dungeon space).
func TestSprintStopsAtADungeonWall(t *testing.T) {
	const h = 20.3
	oneRoomDungeon(t, h)

	const zone = "dungeon/32777"
	caster := world.Entity{Zone: zone, Pos: world.Position{X: 100, Z: 100}}
	for deg := 0; deg < 360; deg += 7 {
		a := float64(deg) * math.Pi / 180
		dest := world.Position{X: 100 + 200*math.Cos(a), Z: 100 + 200*math.Sin(a)}
		stop := skillMoveStop(nil, caster, dest)
		at, _, _, _, _ := truncatedLanding(zone, stop)
		if math.Abs(at.X-100) > h || math.Abs(at.Z-100) > h {
			t.Fatalf("%d degrees: put at %+v, outside the room", deg, at)
		}
		if math.Hypot(at.X-100, at.Z-100) < 17 {
			t.Fatalf("%d degrees: stopped at %+v, well short of the wall", deg, at)
		}
	}
	// A landing inside is kept, and a caster off every floor is not moved.
	in := world.Position{X: 110, Z: 95}
	if got := skillMoveStop(nil, caster, in); got != in {
		t.Errorf("a clear sprint ends at %+v", got)
	}
	caster.Pos.X = 300
	if got := skillMoveStop(nil, caster, in); got != caster.Pos {
		t.Errorf("from off the floor: %+v", got)
	}
}

// oneRoomDungeon installs dungeon 0x8009 as one square room of half side h.
func oneRoomDungeon(t *testing.T, h float32) {
	t.Helper()
	mesh := roomMesh(h)
	w := navmesh.NewWorld(nil, nil)
	w.SetDungeons(&navmesh.DungeonSet{
		Rooms:  map[int][]navmesh.DungeonRoom{0x8009: {{Path: "r", X: 100, Z: -100}}},
		Meshes: map[string]*navmesh.CollisionMesh{"r": mesh}})
	old := navWorld.Load()
	navWorld.Store(w)
	t.Cleanup(func() { navWorld.Store(old) })
}

func roomMesh(h float32) *navmesh.CollisionMesh {
	return &navmesh.CollisionMesh{
		Vertices: []navmesh.CVertex{{X: -h, Z: -h}, {X: h, Z: -h}, {X: h, Z: h}, {X: -h, Z: h}},
		Cells:    []navmesh.CCell{{A: 0, B: 1, C: 2}, {A: 0, B: 2, C: 3}},
		Outline: []navmesh.CEdge{
			{V0: 0, V1: 1, CellFrom: 0, CellTo: navmesh.NoCell, Flags: 3}, {V0: 1, V1: 2, CellFrom: 0, CellTo: navmesh.NoCell, Flags: 3},
			{V0: 2, V1: 3, CellFrom: 1, CellTo: navmesh.NoCell, Flags: 3}, {V0: 3, V1: 0, CellFrom: 1, CellTo: navmesh.NoCell, Flags: 3}},
		Internal: []navmesh.CEdge{{V0: 0, V1: 2, CellFrom: 0, CellTo: 1, Flags: 4}},
	}
}
