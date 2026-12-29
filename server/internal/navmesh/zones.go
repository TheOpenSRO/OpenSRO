package navmesh

import (
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Which event zone a mesh's event is of (round 1286, READ): a name that ends in
// "_r" and a number is the zone's without that ending, the number its turn in
// degrees (c:0x412120, c:0x4121e0); any other event of an object that
// navmesh\objectstring.ifo has under its region and number is that row's zone --
// the fortresses' own gates, whose meshes only say "EVENT" -- and the rest go by
// their names (c:0x411f60). All in lower case (c:0x413ca0).

// ZonesFile is what an export says of the event zones.
const ZonesFile = "zones.gob"

// ObjectStringPath is the table of the zones' placed objects in Data.pk2.
const ObjectStringPath = `navmesh\objectstring.ifo`

// Zones is ZonesFile: the zone of a placed object, by its region's id << 16 and
// its number in it (MapObject.UID), and every zone some placed mesh carries.
type Zones struct {
	ByObject map[uint32]string
	Placed   map[string]bool
}

// ParseObjectString reads the zones' placed objects from objectstring.ifo:
// `object 0 rx rz x y z yaw "NAME"`. An object of region 0xffff is none.
func ParseObjectString(data []byte) (map[uint32]string, error) {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n")
	if strings.TrimSpace(lines[0]) != "JMXVOBJI1000" {
		return nil, errors.New("not a JMXVOBJI1000 file")
	}
	out := map[uint32]string{}
	for i, l := range lines[1:] {
		head, name, ok := strings.Cut(l, `"`)
		if !ok {
			continue
		}
		f := strings.Fields(head)
		if len(f) == 0 {
			return nil, fmt.Errorf("line %d: no object", i+2)
		}
		id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(f[0]), "0x"), 16, 32)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+2, err)
		}
		if id>>16 != 0xffff {
			out[uint32(id)] = strings.ToLower(strings.TrimRight(strings.TrimSpace(name), `"`))
		}
	}
	return out, nil
}

// zoneOf is the zone of a mesh's event on an object of the zone own ("": none).
func zoneOf(event, own string) string {
	event = strings.ToLower(event)
	n := strings.TrimRight(event, "0123456789")
	if n != event && len(n) > 2 && strings.HasSuffix(n, "_r") {
		return n[:len(n)-2]
	}
	if own != "" {
		return own
	}
	return event
}

// nameEvents gives p the zones of c's events on an object of the zone own.
func (p *Placed) nameEvents(c *CollisionMesh, own string) {
	p.Events = nil
	if c.CellEvents == nil && c.EdgeEvents == nil {
		return
	}
	for _, n := range c.Events {
		p.Events = append(p.Events, zoneOf(n, own))
	}
}

func (o *MapObject) zoneKey() uint32 { return uint32(o.RegionID)<<16 | uint32(o.UID) }

// PlacedZones adds to placed the zones the objects of r carry.
func (z *Zones) PlacedZones(r *Region, meshes map[uint32]*CollisionMesh) {
	for i := range r.Objects {
		if c := meshes[r.Objects[i].ResourceID]; c != nil {
			z.keep(c, z.ByObject[r.Objects[i].zoneKey()])
		}
	}
}

// PlacedRooms is PlacedZones for the dungeons' rooms.
func (z *Zones) PlacedRooms(meshes map[string]*CollisionMesh) {
	for _, c := range meshes {
		if c != nil {
			z.keep(c, "")
		}
	}
}

func (z *Zones) keep(c *CollisionMesh, own string) {
	var p Placed
	p.nameEvents(c, own)
	for _, n := range p.Events {
		z.Placed[n] = true
	}
}

// readZones is dir's ZonesFile, empty for an export from before round 1286.
func readZones(dir string) (z Zones, err error) {
	f, err := os.Open(filepath.Join(dir, ZonesFile))
	if errors.Is(err, os.ErrNotExist) {
		return z, nil
	}
	if err != nil {
		return z, err
	}
	defer f.Close()
	if err := gob.NewDecoder(f).Decode(&z); err != nil {
		return z, fmt.Errorf("%s: %w", ZonesFile, err)
	}
	return z, nil
}

// KnowsZones reports whether the meshes' event zones are known, so that the walk
// asks for them itself (Shut); false for an export from before round 1286.
func (w *World) KnowsZones() bool { return w != nil && len(w.zones.Placed) > 0 }

// HasZone reports an event zone, in lower case, that some placed mesh carries.
func (w *World) HasZone(name string) bool { return w != nil && w.zones.Placed[name] }
