package session

// The Jupiter Temple (round 1039, docs/protocol/jupiter_temple.md): the
// Mirror Dimension, a shared field behind a gate in Eastern Europe, and the
// temple's six instances behind the gate at its middle. The rooms, doors,
// monsters and portals are the data's own (the trigger tables); this file
// stands the fixed gates and names where each leads, which no table does.

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
)

// The temple's worlds and the codes of its gates.
const (
	JupiterField = "INS_JUPITER_FIELD"

	jupiterGateIn     = "GATE_EU_TO_JUPITER_FIELD"
	jupiterGateOut    = "GATE_JUPITER_FIELD_TO_EU"
	jupiterGateTemple = "GATE_JUPITER_FIELD_TO_JUPITER"
)

// The client's names of the places (textuisystem).
const (
	jupiterFieldName = "UIIT_STT_FIELD_JUPITER"
	jupiterHallName  = "UIIT_STT_JUPITER_A"
)

// jupiterDoors is the temple gate's list, in its order (OURS: the data links
// the gate to nothing). The solo versions carry the halls' plain names.
var jupiterDoors = []struct{ world, name string }{
	{"INS_JUPITER_A3", "UIIT_STT_JUPITER_A"},
	{"INS_JUPITER_A", "UIIT_STT_FIELD_JUPITER_TEMPLE_2"},
	{"INS_JUPITER_A2", "UIIT_STT_FIELD_JUPITER_TEMPLE"},
	{"INS_JUPITER_B3", "UIIT_STT_JUPITER_B"},
	{"INS_JUPITER_B", "UIIT_STT_DUNGEON_JUPITER2_2"},
	{"INS_JUPITER_B2", "UIIT_STT_DUNGEON_JUPITER2_1"},
}

// jupiterRooms names the boss rooms' dungeons for the portals into them.
var jupiterRooms = map[uint16]string{
	0x8013: "UIIT_STT_JUPITER_A_BOSS1", 0x8014: "UIIT_STT_JUPITER_A_BOSS2", 0x8015: "UIIT_STT_JUPITER_A_BOSS3",
}

// isJupiterWorld reports one of the temple's instances.
func isJupiterWorld(code string) bool {
	for _, d := range jupiterDoors {
		if d.world == code {
			return true
		}
	}
	return false
}

// StartJupiterTemple opens the Mirror Dimension and stands its gates. The
// error says what the data lacks; the server runs on without the temple.
func StartJupiterTemple(ctx context.Context, logger *slog.Logger) error {
	m := GameWorlds()
	if m == nil {
		return fmt.Errorf("no game worlds")
	}
	if clusterOn() {
		return fmt.Errorf("the temple is not carried on a cluster")
	}
	ref := m.Ref()
	field := ref.WorldByCode(JupiterField)
	in, out, temple := ref.FixedGateByCode(jupiterGateIn), ref.FixedGateByCode(jupiterGateOut), ref.FixedGateByCode(jupiterGateTemple)
	if field == nil || len(field.Starts) == 0 || in == nil || out == nil || temple == nil {
		return fmt.Errorf("the data has no %s with its gates", JupiterField)
	}
	var doors []PortalDest
	for _, d := range jupiterDoors {
		if w := ref.WorldByCode(d.world); w != nil && w.Instanced() && len(w.Starts) > 0 {
			doors = append(doors, PortalDest{Ref: w, NameKey: d.name})
		}
	}
	w, err := m.OpenShared(ctx, field.ID)
	if err != nil {
		return err
	}
	undo := func(what string) error {
		w.CloseManually()
		return fmt.Errorf("%s cannot stand", what)
	}
	if !standFixedGate(w, out, []PortalDest{{World: w, Out: true, At: &in.Arrival}}) {
		return undo(out.Code)
	}
	if len(doors) > 0 && !standFixedGate(w, temple, doors) {
		return undo(temple.Code)
	}
	if !standOpenGate(w, in, []PortalDest{{World: w, At: &out.Arrival, NameKey: jupiterFieldName}}) {
		return undo(in.Code)
	}
	logger.Info("jupiter temple open", "field", w.ID.String(), "temples", len(doors))
	return nil
}

// standJupiterExits stands an instance's own gates, each back to the temple's
// front in the Mirror Dimension.
func standJupiterExits(w *gameworld.World) {
	if w == nil || w.Ref == nil || !isJupiterWorld(w.Ref.Code) {
		return
	}
	m := w.Mgr()
	ref := m.Ref()
	field, front := ref.WorldByCode(JupiterField), ref.FixedGateByCode(jupiterGateTemple)
	if field == nil || front == nil {
		return
	}
	for i := range ref.FixedGates {
		g := &ref.FixedGates[i]
		if g.World == w.ID.World {
			standFixedGate(w, g, []PortalDest{{Shared: field.ID, At: &front.Arrival, NameKey: jupiterFieldName}})
		}
	}
}

// standFixedGate stands g in its own world in.
func standFixedGate(in *gameworld.World, g *gameworld.FixedGate, dests []PortalDest) bool {
	bucket, pos, ok := InstancePlace(in, g.At.Region, g.At.X, g.At.Y, g.At.Z)
	if !ok {
		return false
	}
	standListGate(&fgwGate{in: in, hub: in.Hub, zone: bucket, pos: pos}, g.Object, g.At, dests)
	return true
}

// standOpenGate stands g in the open world; it goes with world owner.
func standOpenGate(owner *gameworld.World, g *gameworld.FixedGate, dests []PortalDest) bool {
	hub := openHub(nil)
	_, bucket, pos, _, ok := placeRegion(int(g.At.Region), g.At.X, g.At.Y, g.At.Z, false)
	if hub == nil || !ok {
		return false
	}
	standListGate(&fgwGate{in: owner, hub: hub, zone: bucket, pos: pos}, g.Object, g.At, dests)
	return true
}

func standListGate(g *fgwGate, object string, at gameworld.StartPos, dests []PortalDest) {
	g.UID, g.Object = nextGateUID(), object
	g.region, g.lx, g.lz, g.angle = at.Region, at.X, at.Z, gateYaw()
	g.dest, g.dests = &gameworld.StartPos{}, dests
	standGate(g, &Portal{UID: g.UID, Access: gameworld.AccessEveryone, Destinations: len(dests), Dests: dests, gate: g})
}
