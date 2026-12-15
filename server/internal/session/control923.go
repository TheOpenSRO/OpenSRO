package session

// Round 923 (OURS): the session layer's half of the control API's read
// routes (internal/control reads.go, docs/CONTROL_API.md "Reads"): an online
// character's state the running world holds -- where it stands, its life,
// its level and the live MP the mana tracker keeps. The rest of a character
// the game writes to its stores as it plays, and the API reads those.

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// ControlLive is control.Reads.Live over this process's worlds (the default
// hub and every game world's): a snapshot of the character's entity, taken
// under the hub's own short read lock, never the game loop's. false when
// the character is not in the world here.
func ControlLive(hub *world.Hub) func(characterID int64) (control.LiveCharacter, bool) {
	return func(characterID int64) (control.LiveCharacter, bool) {
		for _, e := range allEntitiesAnywhere(hub) {
			if e.Session == nil || e.CharacterID != characterID {
				continue
			}
			lv := control.LiveCharacter{Zone: e.Zone, Region: regionOf(e), X: e.Pos.X, Y: e.Pos.Y, Z: e.Pos.Z, Level: e.Level,
				Dead: e.Life == world.LifeDead}
			if t := carriedMana.Load(); t != nil {
				lv.MP, lv.HasMP = t.Peek(characterID)
			}
			return lv, true
		}
		return control.LiveCharacter{}, false
	}
}
