package main

import (
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// A straight road of eleven nodes with a gate in its middle.
func warRoad() (*warNav, *warStruct) {
	gate := &warStruct{Name: "gate", Kind: siege.Gate, At: warPoint{275, 0, 0}, Line: [4]float64{275, -80, 275, 80}}
	n := &warNav{near: closeBy, tall: 100, gates: []*warStruct{gate}, fields: map[string][]int32{}}
	for i := 0; i <= 10; i++ {
		n.nodes = append(n.nodes, warPoint{float64(i) * warStep, 0, 0})
	}
	n.edges = make([][]warEdge, len(n.nodes))
	for i := 0; i < 10; i++ {
		g := n.gateOn(n.nodes[i], n.nodes[i+1])
		n.edges[i] = append(n.edges[i], warEdge{int32(i + 1), g, warStep})
		n.edges[i+1] = append(n.edges[i+1], warEdge{int32(i), g, warStep})
	}
	return n, gate
}

func TestWarFieldLeadsThroughAGateOnlyForWhoMayBreakIt(t *testing.T) {
	n, gate := warRoad()
	goal := n.nodes[10]
	if f := n.field("goal", goal, false); f[0] != 1 || f[5] != 6 {
		t.Errorf("an attacker's way: %v", f)
	}
	if f := n.field("goal", goal, true); f[0] != -1 || f[5] != -1 || f[6] != 7 {
		t.Errorf("the holder's way past a shut gate: %v", f)
	}
	gate.Broken = true
	if f := n.field("goal", goal, true); f[0] != 1 || f[5] != 6 {
		t.Errorf("the holder's way past a broken gate: %v", f)
	}
}

func TestWarGateLineIsCrossedOnlyWhereItStands(t *testing.T) {
	n, _ := warRoad()
	if n.gateOn(warPoint{250, 0, 0}, warPoint{300, 0, 0}) != 0 {
		t.Error("walking through the gate does not meet it")
	}
	if n.gateOn(warPoint{250, 0, 100}, warPoint{300, 0, 100}) != -1 {
		t.Error("walking beside the gate meets it")
	}
	if n.gateOn(warPoint{250, 300, 0}, warPoint{300, 300, 0}) != -1 {
		t.Error("walking far above the gate meets it")
	}
}
