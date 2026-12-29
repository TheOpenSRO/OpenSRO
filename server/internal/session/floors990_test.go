package session

import (
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

func twoFloors990(t *testing.T) {
	t.Helper()
	r := deckRegion(0)
	r.Objects[0].Y = 60
	SetNavmesh(navmesh.NewWorld(map[uint32]*navmesh.CollisionMesh{879: deckMesh()}, map[int]*navmesh.Region{worldmap.RegionID(97, 168): r}))
	t.Cleanup(func() { SetNavmesh(nil) })
}

func TestRound990FloorFromServer(t *testing.T) {
	twoFloors990(t)
	for _, y := range []float64{0, 60} {
		e := world.Entity{Zone: spawnZone, Pos: world.Position{Y: y}}
		for _, x := range []float64{0, 10} {
			p, ok := resolveClaim(e, world.Position{X: x, Y: 60 - y})
			if !ok || p.Y != y || p.X != x {
				t.Fatalf("start %v, x %v, result %+v ok=%v", y, x, p, ok)
			}
		}
	}
	if y := SurfaceNear(spawnZone, 0, -250, 0); y != 0 {
		t.Fatalf("stale arrival %v", y)
	}
	e := world.Entity{Zone: spawnZone}
	SetNavmesh(navmesh.NewWorld(nil, map[int]*navmesh.Region{worldmap.RegionID(97, 168): wallRegion(990)}))
	if _, ok := resolveClaim(e, world.Position{X: 45}); ok {
		t.Fatal("claimed through wall")
	}
	SetNavmesh(navmesh.NewWorld(nil, nil))
	if end, blocked, checked := navRunWall(nil, spawnZone, e.Pos, 1, 0, 45); !blocked || !checked || end != e.Pos {
		t.Fatal("heading run left the mapped world")
	}
	if _, ok := resolveClaim(e, world.Position{X: 45}); ok {
		t.Fatal("claimed across missing field mesh")
	}
}

func TestRound990BothClientsHearWalkedFloor(t *testing.T) {
	strictPositions(t)
	f := startDeadWorldFixture(t)
	twoFloors990(t)
	now := time.Now()
	f.hub.SetClock(func() time.Time { return now })
	t.Cleanup(func() { f.hub.SetClock(nil) })
	f.send(t, f.connA, proto.OpMovementRequest, clickTo(40, 10, 0))
	for _, c := range []bool{false, true} {
		conn, r := f.connA, f.rA
		if c {
			conn, r = f.connB, f.rB
		}
		p, _ := readOp(t, f, conn, r, proto.OpMovementResponse)
		echo, ok := DecodeMoveEcho(p.Data)
		if !ok || echo.Move.LocalY != 0 || echo.Move.LocalX != 1000 {
			t.Fatalf("bad destination %+v", echo.Move)
		}
	}
	e, _ := f.hub.EntityByCharacterID(f.aria)
	if e.Move == nil || e.Move.Dest.Y != 0 {
		t.Fatalf("stored client height %+v", e.Move)
	}
	f.send(t, f.connA, OpMove, (&MoveRequest{Y: 10, Stopped: true}).Encode())
	for _, c := range []bool{false, true} {
		conn, r := f.connA, f.rA
		if c {
			conn, r = f.connB, f.rB
		}
		p, _ := readOp(t, f, conn, r, OpMovementStop)
		if id, pos, _ := stopWorld(t, spawnZone, p.Data); id != f.aria || pos.Y != 0 {
			t.Fatalf("bad floor after stop %+v", pos)
		}
	}
}
