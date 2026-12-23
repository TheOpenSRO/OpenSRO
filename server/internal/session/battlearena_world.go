package session

// What the arena does to a layer and a character (round 1040).

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// addWorldNPC stands an NPC of a codename in a running layer; its uid, 0 when
// it cannot stand.
func addWorldNPC(w *gameworld.World, code string, region uint16, x, y, z float64) uint32 {
	mk, rt := gameWorldDeps().NPCAt, runtimeOfWorld(w)
	if mk == nil || rt == nil {
		return 0
	}
	n, ok := mk(code, region, x, y, z)
	if !ok {
		return 0
	}
	bucket, pos, ok := InstancePlace(w, region, x, y, z)
	if !ok {
		return 0
	}
	rt.npcs(w).add(&n, bucket, pos.X, pos.Z, w.Hub.AllEntities())
	return n.UID
}

// npcs is the layer's NPC runtime, made empty for a layer without nests.
func (rt *worldRuntime) npcs(w *gameworld.World) *npcWorld {
	if rt.npc == nil {
		bucket, fx, fy, _ := InstanceFrame(w)
		rt.npc = newNPCWorldAt(nil, nil, bucket, fx, fy)
	}
	return rt.npc
}

// removeWorldNPC takes an NPC out of a running layer.
func removeWorldNPC(w *gameworld.World, uid uint32) {
	if rt := runtimeOfWorld(w); rt != nil && rt.npc != nil {
		rt.npc.remove(uid, w.Hub.AllEntities())
	}
}

func groundDistance(a, b world.Position) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }

func bagListPacket(ctx context.Context, inv inventory.Store, id int64, slots []inventory.Slot, items ItemLookup) *proto.Packet {
	return &proto.Packet{Opcode: OpInventoryListResult, Data: bagListResult(ctx, inv, id, slots, items).Encode()}
}

// arenaFactor is a reward factor of a world's config, 1 when it has none
// (READ s:0x662830).
func arenaFactor(ref *gameworld.WorldRef, key string) float64 {
	if v, err := strconv.ParseFloat(arenaConfig(ref, key), 64); err == nil {
		return v
	}
	return 1
}

// arenaCarryBuff puts the carried flag on a character's back or takes it off.
func arenaCarryBuff(hub *world.Hub, id int64, on bool) {
	r := arenaRuntime.Load()
	if r == nil {
		return
	}
	lookup, ok := r.d.SkillRefs.(skillByCode)
	if !ok {
		return
	}
	row, err := lookup.GetSkillByCode(context.Background(), arenaCarry)
	if err != nil || row == nil {
		return
	}
	l := buffLock(id)
	l.Lock()
	defer l.Unlock()
	now := time.Now()
	if on {
		startBuffOnLocked(hub, row, id, id, now)
		return
	}
	ended, sp := buffBooks.EndWhere(id, func(r buff.Record) bool { return r.SkillID == row.ID })
	broadcastBuffEnd(zoneOf(hub, id), id, ended, sp)
}
