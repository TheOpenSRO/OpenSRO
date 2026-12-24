package siege

import (
	"bytes"
	"testing"
	"time"
)

func TestPulley1066(t *testing.T) {
	for code, want := range map[string]string{"STRUCTURE_GATE_PULLEY_JA_01": "STRUCTURE_POS_JA_GATE_01",
		"STRUCTURE_GATE_PULLEY_BJ_02": "STRUCTURE_POS_BJ_GATE_02", "STRUCTURE_GATE_PULLEY_JA": "", "NPC_CH_SMITH": ""} {
		if got := GateOfPulley(code); got != want {
			t.Errorf("the gate of %s: %q, want %q", code, got, want)
		}
	}
	for position, want := range map[uint8]bool{0: false, 1: true, 2: true, 4: true, 8: false, 0x10: false, 0x20: false} {
		if MayOperate(position) != want {
			t.Errorf("position %d: want %v", position, want)
		}
	}
	if got := EncodeOperated(3, 185, StateOpen); !bytes.Equal(got, []byte{0x15, 1, 3, 0, 0, 0, 185, 0, 0, 0, 2, 0}) {
		t.Errorf("the answer: % x", got)
	}
}

// A war that starts with its towers still broken has no seal; a gate that
// breaks in it does not start one.
func TestNoSealWithoutTowers1066(t *testing.T) {
	now := time.Now()
	b, _, gate := testBattle()
	b.Structs = append(b.Structs, &Struct{ID: 8, Kind: GuardTower, Guild: 10, MaxHP: 1, State: StateBroken})
	if c := b.HeartSealed(now); c != 0 {
		t.Errorf("sealed: %#x", c)
	}
	b.Hit(gate, 20, 500, true)
	if b.Unseal(gate, now) || b.HeartSealed(now) != 0 {
		t.Error("a broken gate seals the heart")
	}
}
