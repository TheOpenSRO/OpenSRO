package session

// Round 923 (OURS): the session layer's half of the control API's read
// routes (internal/control reads.go, docs/CONTROL_API.md "Reads"): an online
// character's state the running world holds -- where it stands, its life,
// its level and the live MP the mana tracker keeps. The rest of a character
// the game writes to its stores as it plays, and the API reads those.

import (
	"time"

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
			// The zone label the character was given (the one a position
			// save writes, so the live answer and the stored one agree);
			// the hub's bucket when there is none (under -full-map the
			// bucket is "world" for every framed label).
			zone := e.Zone
			if p, ok := placeOf(e.Session); ok && p.zone != "" {
				zone = p.zone
			}
			// Round 927: Local is the region-local point PATCH takes back
			// as its position (playerLocal; none inside an instance).
			lv := control.LiveCharacter{Zone: zone, Region: regionOf(e), X: e.Pos.X, Y: e.Pos.Y, Z: e.Pos.Z, Level: e.Level,
				Dead: e.Life == world.LifeDead, Local: playerLocal(e)}
			if t := carriedMana.Load(); t != nil {
				lv.MP, lv.HasMP = t.Peek(characterID)
			}
			// Round 931: the berserk, the PK book, the suit, the buffs.
			liveFields931(&lv, characterID, time.Now())
			return lv, true
		}
		return control.LiveCharacter{}, false
	}
}
