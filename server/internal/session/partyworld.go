package session

// The instances a field gate opens for a party (round 1030,
// docs/protocol/pharaoh_tomb.md): Pharaoh's Tomb behind the King's Valley
// gate, one world for each difficulty. READ unless marked: the world's entry
// test, a running instance first, the day's entries, then the party -- its
// master opens a layer, a member follows the master's.
//
// OURS: the layer opens at once (the original's shard manager opens it and
// the master waits for that). Not carried on a cluster.

import (
	"context"
	"encoding/binary"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/registry"
	"github.com/TheOpenSRO/OpenSRO/server/internal/teleport"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// noticeDifficulty {u16 world} is the 0x300C word that tells a party which
// difficulty its master chose.
const noticeDifficulty uint16 = 0x0C1B

// partyWorldNow is the clock of the day's entries, a test's own.
var partyWorldNow = time.Now

// partyWorldAt is the party instance teleport point p stands in, nil for any
// other world's point.
func partyWorldAt(p teleport.Point) *gameworld.WorldRef {
	m := GameWorlds()
	if m == nil || inOpenWorld(p) || clusterOn() {
		return nil
	}
	ref := m.Ref().World(uint16(p.WorldID))
	if ref == nil || !ref.Instanced() || !(ref.Config.Party || ref.Config.SoloParty) || len(ref.Starts) == 0 {
		return nil
	}
	return ref
}

// partyWorldLayer is the layer of ref that e enters, or the refusal. fresh is
// a layer opened by this call.
func partyWorldLayer(ctx context.Context, e world.Entity, ref *gameworld.WorldRef, gm bool) (w *gameworld.World, fresh bool, code uint16) {
	m, d, now := GameWorlds(), gameWorldDeps(), partyWorldNow()
	if c := gameworld.CanEnterNew(ref, entrantOf(ctx, e, gm, now), now); c != 0 {
		return nil, false, gameworld.ReplyCode(c)
	}
	// 1. An instance of the character's own that still runs (s:0x60a5b0): back
	// into it, and into no other.
	var row gameworld.CharInstance
	if d.Instances != nil {
		rows, err := d.Instances.List(ctx, e.CharacterID)
		if err != nil {
			return nil, false, gameworld.CodeRefused
		}
		for _, r := range rows {
			if r.World == ref.ID {
				row = r
			}
			own := m.Get(registry.InstanceID{World: r.World, Layer: r.Layer})
			if !r.Activated || own == nil || own.Closed() || own.Key != r.Key {
				continue
			}
			if r.World == ref.ID {
				return own, false, 0
			}
			if ref.Config.Assigned {
				return nil, false, gameworld.CodeAssigned
			}
		}
	}
	// 2. The day's entries (s:0x60a650).
	if ref.Config.EntryMax > 0 && row.EntriesOn(now) >= ref.Config.EntryMax {
		return nil, false, gameworld.CodeEntryMax
	}
	// 3. The party (s:0x60a7f0).
	if d.Parties == nil {
		return nil, false, gameworld.CodeParty
	}
	p, in := d.Parties.Get(e.CharacterID)
	if !in && ref.Config.SoloParty {
		// ENTER_LIMIT_CONDITION_SOLO_N_PARTY (round 1039), INFERRED from its
		// name: alone, a layer of one's own.
		w, err := m.Open(ctx, ref.ID, e.CharacterID, 0)
		if err != nil {
			return nil, false, gameworld.CodeNoLayer
		}
		return w, true, 0
	}
	if !in {
		return nil, false, gameworld.CodeParty
	}
	if p.LeaderID != e.CharacterID {
		w := instanceOf(hubOfChar(openHub(nil), p.LeaderID))
		if w == nil || w.Closed() || w.ID.World != ref.ID {
			return nil, false, gameworld.CodeMasterLayer
		}
		if ref.MaxUsers > 0 && !gm && len(w.Members()) >= ref.MaxUsers {
			return nil, false, gameworld.CodeMaxUsers
		}
		return w, false, 0
	}
	w, err := m.Open(ctx, ref.ID, e.CharacterID, int64(p.ID))
	if err != nil {
		if d.Logger != nil {
			d.Logger.Warn("party instance not opened", "world", ref.Code, "character_id", e.CharacterID, "err", err)
		}
		return nil, false, gameworld.CodeNoLayer
	}
	pkt := noticePacket(binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(nil, noticeDifficulty), ref.ID))
	for _, mem := range p.Members {
		if mem.CharacterID == p.LeaderID {
			continue
		}
		if hub := hubOfChar(openHub(nil), mem.CharacterID); hub != nil {
			if o, ok := hub.EntityByCharacterID(mem.CharacterID); ok && o.Session != nil {
				_ = o.Session.Send(pkt)
			}
		}
	}
	return w, true, 0
}
