package gameworld

import (
	"math"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// TableObjectString is the client archive's navmesh\objectstring.ifo as the
// export writes it (OURS file name, round 870): one row per named position
// {Region, X, Y, Z, Yaw, Name}, region-local (dungeon space for a 0x80xx
// region), the yaw in radians.
//
// READ (round 870): the game server loads the same file into its region
// manager's named positions at start-up (RegionManagerBody::FUN_0098c7f0
// s:0x98c7f0: "%x %x %d %d %x %x %x %x" and the quoted name, lower-cased),
// and CMainProcess::FUN_005304e0 (s:0x5304e0) looks every _RefEventZone row
// up there by its ZoneName (the position kept at the zone's +0xdc); a zone of
// kind OBJECT whose region this server holds is filed for its structure
// (s:0x6a2e20). So a trigger door (POS_STRUCTURE_GOD_*) stands where
// objectstring.ifo names it -- the placement round 869 left OPEN.
const TableObjectString = "objectstring"

// ObjectStringColumns are the export's columns, in order.
var ObjectStringColumns = []string{"Region", "X", "Y", "Z", "Yaw", "Name"}

// ZoneEventObject is the EventName of an event zone shown by a structure.
const ZoneEventObject = "OBJECT"

// DoorRefObjID is the object a trigger door travels as: 36513
// STORE_EVENTZONE_DEFAULT, the only not-bionic TypeID 4/2 row (MEASURED), which
// the client builds as a CIEventRuntimeObj (READ c:0x9c1fa0 -> c:0x9c1cc0)
// and draws with its event zone's model (c:0x535750).
const DoorRefObjID uint32 = 36513

// DoorCode is its codename (DoorRef: its number in this data set).
const DoorCode = "STORE_EVENTZONE_DEFAULT"

// angleOfYaw is the wire angle (u16, 65536 to a turn) that the client turns
// into the same facing as a map object placed with yaw (radians): the client
// adds a quarter turn to every object's wire angle (c:0x9c40b0; the client's
// RemoteFacing.from_wire_angle) and draws a map object at -yaw (NavGraph's
// godot_yaw). INFERRED: the original server's conversion of the
// objectstring yaw for the zone's structure was not read.
func angleOfYaw(yaw float64) uint16 {
	t := (yaw - math.Pi/2) / (2 * math.Pi)
	t -= math.Floor(t)
	return uint16(int(math.Round(t*65536)) & 0xffff)
}

// placeYaw is a named position's yaw as an object stands by it. MEASURED: in a
// dungeon the rows carry a quarter turn less than in the field -- every gate
// that stands unturned has -pi/2 there and 0 here, and the Zealots Hideout's
// doors (121 wide, 59 deep) stand across their doorways only with the quarter
// added (round 1039).
func placeYaw(region uint16, yaw float64) float64 {
	if worldmap.IsDungeonRegion(int(region)) {
		return yaw + math.Pi/2
	}
	return yaw
}

// inRegion is a field row's point inside the region the row names. MEASURED
// (round 1312): 11 of the file's field rows lie past their region's edge, by up
// to a region and a bit, and the map object of the same region and number
// stands exactly one region back, on the floor; the 242 rows inside theirs have
// their object where they say. So the row's region is right and its point was
// left as the neighbour counted it. Seven of the Forgotten World's doors are
// among them: taken as written they stood 1,920 units off, in the hills, and
// their doorways were open. READ: the client's loader (c:0x413ca0) keeps the
// numbers as they are; where the original puts them right was not found (OPEN).
func inRegion(region uint16, x, z float64) (float64, float64) {
	if worldmap.IsDungeonRegion(int(region)) {
		return x, z // a dungeon counts in its own space
	}
	return wrapLocal(x), wrapLocal(z)
}

func wrapLocal(v float64) float64 {
	if v >= 0 && v <= worldmap.RegionSpan {
		return v
	}
	return v - math.Floor(v/worldmap.RegionSpan)*worldmap.RegionSpan
}

// NamedPlace is a named position of objectstring.ifo, without case.
func (r *Ref) NamedPlace(name string) (StartPos, bool) {
	if r == nil {
		return StartPos{}, false
	}
	p, ok := r.named[strings.ToLower(name)]
	return p, ok
}

// buildZonePlaces fills ref.ZonePlaces: the named position of each OBJECT
// event zone and of each fortress's structure (round 1058), matched by name without case (the loader lower-cases the names).
func buildZonePlaces(ref *Ref, t *reftable.Table) {
	ref.ZonePlaces = map[string]ZonePlace{}
	ref.named = map[string]StartPos{}
	if t == nil {
		return
	}
	byName := map[string][]string{}
	for _, r := range t.Rows {
		n := strings.ToLower(t.Get(r, "Name"))
		byName[n] = r
		region := uint16(t.Int(r, "Region"))
		x, z := inRegion(region, t.Float(r, "X"), t.Float(r, "Z"))
		ref.named[n] = StartPos{Region: region, X: x, Y: t.Float(r, "Y"), Z: z}
	}
	for name, z := range ref.EventZones {
		if !strings.EqualFold(z.Event, ZoneEventObject) && !z.ofFortress() {
			continue
		}
		r, ok := byName[strings.ToLower(name)]
		if !ok {
			continue
		}
		at := ref.named[strings.ToLower(name)]
		yaw := placeYaw(at.Region, t.Float(r, "Yaw"))
		ref.ZonePlaces[name] = ZonePlace{Region: at.Region, X: at.X, Y: at.Y, Z: at.Z, Angle: angleOfYaw(yaw), Yaw: yaw}
	}
}
