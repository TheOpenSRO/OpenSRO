package gameworld

import (
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/reftable"
)

// TableInstanceGates is the file of the gates that always stand in a world
// (OURS file name, round 1039): a _RefTeleport row joined with its object's
// _RefObjCommon place. A server without it has none.
const TableInstanceGates = "instancegates"

// FixedGate is one of its rows: a gate object and where its arrivals stand.
type FixedGate struct {
	Code    string // GATE_JUPITER_A_1
	Object  string // STORE_JUPITER_A_1_GATE
	World   uint16
	At      StartPos // the object
	Arrival StartPos // the teleport row's own point
}

func buildFixedGates(ref *Ref, t *reftable.Table) {
	if t == nil {
		return
	}
	for _, r := range t.Rows {
		if !inService(t, r) {
			continue
		}
		ref.FixedGates = append(ref.FixedGates, FixedGate{Code: t.Get(r, "CodeName128"), Object: t.Get(r, "ObjCodeName128"),
			World:   uint16(t.Int(r, "WorldID")),
			At:      StartPos{Region: uint16(t.Int(r, "ObjRegionID")), X: t.Float(r, "ObjX"), Y: t.Float(r, "ObjY"), Z: t.Float(r, "ObjZ")},
			Arrival: StartPos{Region: uint16(t.Int(r, "RegionID")), X: t.Float(r, "X"), Y: t.Float(r, "Y"), Z: t.Float(r, "Z")}})
	}
}

// FixedGateByCode is the gate of a code, nil for none.
func (r *Ref) FixedGateByCode(code string) *FixedGate {
	if r == nil {
		return nil
	}
	for i := range r.FixedGates {
		if strings.EqualFold(r.FixedGates[i].Code, code) {
			return &r.FixedGates[i]
		}
	}
	return nil
}
