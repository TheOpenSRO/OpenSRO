package session

import (
	"bytes"
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

func TestFortressPulley1066(t *testing.T) {
	f := startFortress1055(t)
	ctx := context.Background()
	pulley, loose := npcAt(9, 100, 0, npcspawn.FromNest), npcAt(10, 100, 0, npcspawn.FromNest)
	pulley.Code, loose.Code = "STRUCTURE_GATE_PULLEY_JA_01", "STRUCTURE_GATE_PULLEY_JA_09"
	for _, n := range []*npcspawn.NPC{&pulley, &loose} {
		n.Flags, n.Interact = npcspawn.FlagInteractions, []byte{siege.PulleyInteraction}
	}
	installNPCsForTest(t, pulley, loose)
	gate := &fortressStruct{fortress: 1, uid: fortressUIDBase + 88, codeName: "G_01", post: "STRUCTURE_POS_JA_GATE_01",
		Struct: siege.Struct{ID: 88, Kind: siege.Gate, Level: 1, HP: 10, MaxHP: 10}}
	fortressStanding.Store(&fortressField{hub: f.hub, monsters: combat.NewHub(), structs: []*fortressStruct{gate}, battles: map[int64]*siege.Battle{}, objects: map[string]gameworld.FortressObject{}})
	t.Cleanup(func() { fortressStanding.Store(nil) })
	open, shut := []byte{2, 0}, []byte{0, 0}
	no := func(code uint16) []byte { return siege.EncodeRefusal(siege.CmdOperate, code) }
	aria := func(what string, npc, fortress uint32, body, want []byte) {
		t.Helper()
		if got := f.ask(t, f.connA, f.rA, npc, siege.CmdOperate, fortress, body...); !bytes.Equal(got, want) {
			t.Errorf("%s: % x, want % x", what, got, want)
		}
	}
	if got := f.ask(t, f.connB, f.rB, pulley.UID, siege.CmdOperate, 1, open...); !bytes.Equal(got, no(siege.ErrNotOwner)) || gate.State != 0 {
		t.Errorf("a stranger: % x, state %d", got, gate.State)
	}
	aria("no state", pulley.UID, 1, nil, no(siege.ErrFailed))
	aria("a state there is not", pulley.UID, 1, []byte{1, 0}, no(siege.ErrFailed))
	aria("another fortress", pulley.UID, 3, open, no(siege.ErrPulleyElsewhere))
	aria("open without a gate", loose.UID, 1, open, no(siege.ErrPulleyCannotOpen))
	aria("shut without a gate", loose.UID, 1, shut, no(siege.ErrPulleyCannotShut))
	aria("another NPC's command", f.npc+5, 1, open, no(siege.ErrNotFound))
	aria("open", pulley.UID, 1, open, siege.EncodeOperated(1, 88, siege.StateOpen))
	saved, err := f.store.SavedStructs(ctx)
	if err != nil || len(saved) != 1 || saved[0].State != siege.StateOpen || pulleyWord(pulley.Code) != siege.StateOpen || pulleyWord(loose.Code) != 0 {
		t.Errorf("the open gate: %+v %v, word %d", saved, err, pulleyWord(pulley.Code))
	}
	aria("shut", pulley.UID, 1, shut, siege.EncodeOperated(1, 88, 0))
	gate.HP, gate.State = 0, siege.StateBroken
	aria("a broken one", pulley.UID, 1, open, no(siege.ErrGateBroken))
}
