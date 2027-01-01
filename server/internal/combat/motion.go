package combat

import "math"

// The monster motion core (round 536): the engine's per-tick mover, and the
// hub calls a monster AI uses to start, stop and advance a leg. The monster AI
// tick (session/monsterai.go, round 537) is the only caller, and it runs only
// with cmd/server's -monster-ai on (off by default); otherwise a spawned
// monster stands where it was put, exactly as before.

// MoverMaxStep is the most a mover advances an object in one step, whatever
// the speed and the elapsed time: the .rdata float at 0x00b45ea8, 0x43200000
// = 160.0f, which CGObjMoverByDest::FUN_0048bff0 clamps |speed x dt| to
// (docs/protocol/monster_ai.md, "TrueSRO's own monster protocol").
const MoverMaxStep = 160.0

// MoverStep is one step of the engine's destination mover, on the ground
// plane. It is the two functions together:
//
//   - CGObjMoverByDest::FUN_0048bff0 builds the step: the owner's unit
//     heading (+0x24/+0x2c) times min(|speed(+0x174) x dt|, 160.0f), y = 0;
//   - its caller, CGObjMoverByDest::vslot_003 (0x0048c4e0), takes dest -
//     position (FUN_00430ad0, called at 0x48c5a9: across regions, y = 0),
//     compares the two lengths (fcompp at 0x48c622, `test ah,0x41`) and, only
//     when the step is the LONGER, replaces it with dest - position
//     (0x48c62b..0x48c63c).
//
// So a mover never overshoots: a step that would reach or pass the
// destination lands on it, and arrived is true. speed is in world units per
// second and dt in seconds.
//
// Two simplifications, disclosed. The heading is taken as the direction from
// (x, z) toward the destination: the engine sets it that way at every
// destination move's start (CGObjMoverByDest 0x48c330 -> its slot 10,
// 0x48c660, SetHeading toward the destination) and a straight leg keeps it,
// so the two agree up to float rounding. And FUN_0048bff0's zeroing of a step
// component under 0.01f (0xb45df8) is not modelled.
func MoverStep(x, z, destX, destZ, speed, dt float64) (nx, nz float64, arrived bool) {
	s := math.Min(math.Abs(speed*dt), MoverMaxStep)
	dx, dz := destX-x, destZ-z
	remaining := math.Hypot(dx, dz)
	if s >= remaining {
		// vslot_003's clamp: the remainder replaces a longer step.
		return destX, destZ, true
	}
	return x + dx/remaining*s, z + dz/remaining*s, false
}

// SetMotion starts monster id walking to (destX, destZ) at speed (world units
// per second) with clip mode mode (0 walk, 1 run), and returns the updated
// copy -- whose X/Z are where the leg starts, the position an OpMonsterMoved
// push carries. ok is false when the monster is gone.
func (h *Hub) SetMotion(id int64, destX, destZ, speed float64, mode uint8) (Monster, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.byID[id]
	if !ok {
		return Monster{}, false
	}
	m.DestX, m.DestZ = destX, destZ
	m.MoveSpeed = speed
	m.MoveMode = mode
	m.Moving = true
	h.moving[id] = m
	// The facing follows the leg, as the brain's heading does (monsterai.go
	// startLeg); a leg onto the monster's own spot leaves it as it was.
	if dx, dz := destX-m.X, destZ-m.Z; dx != 0 || dz != 0 {
		h.facing[id] = math.Atan2(dz, dx)
	}
	return *m, true
}

// SetY is monster id's height (round 879): the surface the navigation mesh's
// walk puts a leg's end on, for a monster that carries one (HasHeight). ok is
// false when the monster is gone.
func (h *Hub) SetY(id int64, y float64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.byID[id]
	if !ok {
		return false
	}
	m.Y = y
	return true
}

// StopMotion ends monster id's leg where it stands: its destination becomes
// its own position and Moving is cleared. The speed and mode are left as they
// were, so the stop push can carry them (docs/protocol/monster_ai.md,
// "TrueSRO's own monster protocol", the stop). ok is false when the monster
// is gone.
func (h *Hub) StopMotion(id int64) (Monster, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.byID[id]
	if !ok {
		return Monster{}, false
	}
	m.DestX, m.DestZ = m.X, m.Z
	m.Moving = false
	delete(h.moving, id)
	return *m, true
}

// SetShape puts a live monster in shape (Monster.Shape). ok is false when it
// is gone.
func (h *Hub) SetShape(id int64, shape uint8) (Monster, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.byID[id]
	if !ok {
		return Monster{}, false
	}
	m.Shape = shape
	return *m, true
}

// Awake is what of the world a step moves. Its answers hold for the whole step.
type Awake struct {
	// Times is how many times dt the monsters of a cell walk: 0 asleep, 1, or
	// more for a cell that is stepped only now and then (round 1195). Asked
	// once a step for each cell somebody walks in.
	Times func(c Cell) float64
	// Always is whether monster id walks dt wherever it is (round 656's
	// review): the monster AI keeps one in BATTLE or HOMING running.
	Always func(id int64) bool
}

// stepStride is how many legs StepCells takes in one hold of the lock.
const stepStride = 256

// StepCells advances every moving monster whose cell awake answers true for
// (nil: every monster) by dt seconds with MoverStep and clears Moving on
// arrival, appending to dst and returning a CellChange for each one the step
// carried over a region line, re-filed under its new cell. It holds h.mu for
// stepStride monsters at a time, the lock ApplyDamage deletes a killed monster
// under, and looks each one up in that hold, so a monster killed mid-leg is
// simply absent here: it is neither stepped nor brought back. Round 656 made it the hub's one step (it was StepAll, every
// monster, no crossings) and has it walk the moving set, not every monster
// alive. A monster whose cell
// is asleep keeps its leg and its place until its cell wakes (session's
// monster AI puts a cell to sleep when no player is near it -- OURS).
//
// awake nil steps every monster by dt.
func (h *Hub) StepCells(dt float64, awake *Awake, dst []CellChange) []CellChange {
	h.mu.RLock()
	under := make([]int64, 0, len(h.moving))
	for id := range h.moving {
		under = append(under, id)
	}
	h.mu.RUnlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.steps++
	this := h.steps
	for i, id := range under {
		if i%stepStride == stepStride-1 {
			h.mu.Unlock() // the blows that wait get their turn (round 1265)
			h.mu.Lock()
		}
		m, ok := h.moving[id]
		if !ok {
			continue // stopped or dead meanwhile
		}
		step := dt
		if awake != nil {
			b := h.cellOf[id]
			if b.step != this {
				b.step, b.times = this, awake.Times(b.cell)
			}
			times := b.times
			if times != 1 && awake.Always(id) {
				times = 1
			}
			if step *= times; step <= 0 {
				continue
			}
		}
		var arrived bool
		m.X, m.Z, arrived = MoverStep(m.X, m.Z, m.DestX, m.DestZ, m.MoveSpeed, step)
		if arrived {
			m.Moving = false
			delete(h.moving, id)
		}
		if ch, changed := h.refileLocked(m); changed {
			dst = append(dst, ch)
		}
	}
	return dst
}
