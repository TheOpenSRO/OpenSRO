package session

import (
	"context"
	"encoding/binary"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// gateOf is the gate a pulley works, nil without one.
func (f *fortressField) gateOf(pulley string) *fortressStruct {
	zone := siege.GateOfPulley(pulley)
	if zone == "" {
		return nil
	}
	for _, s := range f.structs {
		if s.post == zone {
			return s
		}
	}
	return nil
}

// pulleyWord is the state of the gate a pulley works, sent with its select.
func pulleyWord(code string) uint16 {
	f := fortressStanding.Load()
	if f == nil {
		return 0
	}
	s := f.gateOf(code)
	if s == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return s.State
}

// operate opens or shuts the gate of the pulley npc for an officer of the
// holder's guild, body starting at the fortress (READ s:0x634c90).
func (rt *fortressRuntime) operate(ctx context.Context, sess *gateway.Session, e world.Entity, pulley string, body []byte) {
	refuse := func(code uint16) {
		sendStall(sess, siege.ResponseOpcode, siege.EncodeRefusal(siege.CmdOperate, code))
	}
	f := fortressStanding.Load()
	if f == nil || len(body) < 6 {
		refuse(siege.ErrFailed)
		return
	}
	id, state := int64(binary.LittleEndian.Uint32(body)), binary.LittleEndian.Uint16(body[4:])
	if state != 0 && state != siege.StateOpen {
		refuse(siege.ErrFailed)
		return
	}
	s := f.gateOf(pulley)
	switch {
	case s == nil && state == 0:
		refuse(siege.ErrPulleyCannotShut)
		return
	case s == nil:
		refuse(siege.ErrPulleyCannotOpen)
		return
	case s.fortress != id:
		refuse(siege.ErrPulleyElsewhere)
		return
	}
	fort, err := rt.store.Get(ctx, id)
	if err != nil {
		refuse(siege.ErrNotFound)
		return
	}
	g := guildOfCharacter(ctx, e.CharacterID)
	if g == nil || fort.Holder() != g.ID {
		refuse(siege.ErrNotOwner)
		return
	}
	may := e.CharacterID == g.LeaderID
	for _, m := range g.Members {
		may = may || m.CharacterID == e.CharacterID && siege.MayOperate(m.SiegeAuthority)
	}
	if !may {
		refuse(siege.ErrUpgradeRank)
		return
	}
	f.mu.Lock()
	if s.Broken() {
		f.mu.Unlock()
		refuse(siege.ErrGateBroken)
		return
	}
	changed := s.State != state
	s.State = state
	v := s.saved()
	f.mu.Unlock()
	if changed {
		f.saveOne(ctx, v)
		slog.Info("fortress: gate worked", "fortress", id, "structure", s.ID, "state", state, "character_id", e.CharacterID)
		toEveryone(&proto.Packet{Opcode: siege.OpInfo, Data: siege.EncodeStructState(id, s.uid, s.ID, state)})
	}
	sendStall(sess, siege.ResponseOpcode, siege.EncodeOperated(id, s.ID, state))
}
