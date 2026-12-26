package session

import (
	"encoding/binary"
	"math"
	"sync"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1153: the Rogue's Hunting Point ('hntp') shows its caster where the
// marked player is. READ: the skill's record on the target makes the caster
// an observer of it (s:0x593540, s:0x5872c0), told the target's position
// (0x3028 {u16 region, 3 x f32, u16 angle, u32 uid}) whenever it enters
// another block of the world grid (s:0x4a9410 -> 0x433270 -> 0x4a73f0), however
// far away; the client marks it on the maps while the skill's buff runs
// (c:0x8a50e0, c:0x9bff40).

// OpHuntingPoint is OURS (server -> client): 0x3028's fields with the marked
// player's name, and the end of the mark, which a caster out of its sight
// would not hear of: {u8 on, i64 character id, [u16 region, f32 x, y, z, u16
// angle, u8 length, name]}. x and z are the region's own, as a move's.
const OpHuntingPoint uint16 = 0x014A

// huntingBlock is a block's side (CMsgBlock).
const huntingBlock = 320.0

type huntingMark struct {
	caster, target int64
	block          [3]int
}

// huntingMarks are the marks the casters show, by the buff's token.
var huntingMarks = struct {
	sync.Mutex
	byToken map[uint32]huntingMark
}{byToken: map[uint32]huntingMark{}}

// tellHuntingPoints tells the casters of links, the running ones, where their
// marked players went, and the end of every mark not among them.
func tellHuntingPoints(hub *world.Hub, links []buff.Record) {
	m := &huntingMarks
	m.Lock()
	defer m.Unlock()
	if len(m.byToken) == 0 && len(links) == 0 {
		return
	}
	running := map[uint32]bool{}
	for _, r := range links {
		if r.Scorn {
			continue
		}
		h := hubOfChar(hub, r.OwnerID)
		if h == nil {
			continue
		}
		target, ok := h.EntityByCharacterID(r.OwnerID)
		caster, in := h.EntityByCharacterID(r.CasterID)
		if !ok || !in || caster.Session == nil {
			continue
		}
		running[r.Token] = true
		region, x, z := regionLocalOf(target.Zone, target.Pos)
		block := [3]int{int(region), int(math.Floor(x / huntingBlock)), int(math.Floor(z / huntingBlock))}
		if was, told := m.byToken[r.Token]; told && was.block == block {
			continue
		}
		m.byToken[r.Token] = huntingMark{caster: r.CasterID, target: r.OwnerID, block: block}
		_ = caster.Session.Send(&proto.Packet{Opcode: OpHuntingPoint, Data: encodeHuntingPoint(target, region, x, z)})
	}
	for token, was := range m.byToken {
		if running[token] {
			continue
		}
		delete(m.byToken, token)
		if h := hubOfChar(hub, was.caster); h != nil {
			if caster, ok := h.EntityByCharacterID(was.caster); ok && caster.Session != nil {
				_ = caster.Session.Send(&proto.Packet{Opcode: OpHuntingPoint,
					Data: binary.LittleEndian.AppendUint64([]byte{0}, uint64(was.target))})
			}
		}
	}
}

func encodeHuntingPoint(e world.Entity, region uint16, x, z float64) []byte {
	out := binary.LittleEndian.AppendUint64([]byte{1}, uint64(e.CharacterID))
	out = binary.LittleEndian.AppendUint16(out, region)
	for _, v := range []float64{x, e.Pos.Y, z} {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
	}
	out = binary.LittleEndian.AppendUint16(out, proto.EncodeMovementAngle(world.WireAngle(e.Heading)))
	name := e.Name
	if len(name) > 255 {
		name = name[:255]
	}
	return append(append(out, byte(len(name))), name...)
}
