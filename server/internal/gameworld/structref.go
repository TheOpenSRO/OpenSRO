package gameworld

import "sync/atomic"

// The runtime structures' RefObjIDs (round 1029). An object's number is its
// data set's own -- INS_QUEST_TELEPORT is 19556 in one client's
// teleportbuilding table and 19076 in another's -- so a gate or a door sent
// under a fixed number is no object at all to a client of another set. The
// server's own teleportbuilding table names them by code.
var structureRefs atomic.Pointer[map[string]uint32]

// SetStructureRefs records the structures' numbers by code; nil clears them.
func SetStructureRefs(refs map[string]uint32) { structureRefs.Store(&refs) }

// StructureRef is the RefObjID of the structure code, def without one.
func StructureRef(code string, def uint32) uint32 {
	if m := structureRefs.Load(); m != nil {
		if id, ok := (*m)[code]; ok {
			return id
		}
	}
	return def
}

// GateRef is the hole's and the tomb's gate; DoorRef a trigger door.
func GateRef() uint32 { return StructureRef(GateCode, GateRefObjID) }
func DoorRef() uint32 { return StructureRef(DoorCode, DoorRefObjID) }
