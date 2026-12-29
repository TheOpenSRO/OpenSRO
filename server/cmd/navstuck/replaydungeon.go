package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/navmesh"
)

// replayDungeon checks one line of a dungeon's walks, dungeon space:
// "P region x y z | ok x height z room" a point's floor, and
// "W region x y z room tx tz | flags ex ey ez room steps leg" a walk.
func replayDungeon(w *navmesh.World, line string) (kind string, same, dungeon bool) {
	var rid, room, end, ok int
	var flags uint32
	var x, y, z, tx, tz, ex, ey, ez float64
	switch {
	case strings.HasPrefix(line, "P "):
		if _, err := fmt.Sscanf(line, "P %x %f %f %f | %d %f %f %f %d", &rid, &x, &y, &z, &ok, &ex, &ey, &ez, &room); err != nil {
			return "bad line", false, true
		}
		d := w.Dungeon(rid)
		if d == nil {
			return "no dungeon", false, true
		}
		r, found := d.Resolve(x, y, z)
		switch {
		case found != (ok != 0):
			return fmt.Sprintf("floor found %v, want %v", found, ok != 0), false, true
		case found && (int(r.Object) != room || math.Abs(r.Y-ey)+math.Abs(r.X-ex)+math.Abs(r.Z-ez) > 0.01):
			return "another floor", false, true
		}
		return "", true, true
	case strings.HasPrefix(line, "W "):
		if _, err := fmt.Sscanf(line, "W %x %f %f %f %d %f %f | %x %f %f %f %d", &rid, &x, &y, &z, &room, &tx, &tz, &flags, &ex, &ey, &ez, &end); err != nil {
			return "bad line", false, true
		}
		d := w.Dungeon(rid)
		if d == nil {
			return "no dungeon", false, true
		}
		if s, _ := d.Resolve(x, y, z); int(s.Object) != room {
			return "start", false, true
		}
		r := d.Walk(navmesh.Foot{}, x, y, z, tx, tz)
		stopped := flags&0x10000001 != 0
		off := math.Hypot(r.X-ex, r.Z-ez)
		switch {
		case off > 0.5 && math.Hypot(r.X-x, r.Z-z) > math.Hypot(ex-x, ez-z):
			return fmt.Sprintf("further (flags %x)", flags), false, true
		case off > 0.5:
			return fmt.Sprintf("shorter (flags %x)", flags), false, true
		case stopped != r.Blocked:
			return fmt.Sprintf("blocked %v, want %v", r.Blocked, stopped), false, true
		case r.On != end || math.Abs(r.Y-ey) > 0.5:
			return "footing", false, true
		}
		return "", true, true
	}
	return "", false, false
}
