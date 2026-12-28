package session

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// A gate's static line keeps the blows of its two sides from each other in
// any state (docs/protocol/siege.md "Blows through a gate").
func TestFortressGateStopsBlows1069(t *testing.T) {
	ctx := context.Background()
	z := startItemField(t, rankSkills{})
	d := combatDeps{hub: z.hub, chars: z.chars, parties: party.NewHub()}
	aria := z.aria
	bram := z.bram
	bram.Zone, bram.Pos = aria.Zone, aria.Pos
	bram.Pos.Z += 40
	p := aria.Pos
	gate := &fortressStruct{fortress: 1, uid: fortressUIDBase + 9, zone: aria.Zone, pos: p, line: [4]float64{p.X - 80, p.Z + 20, p.X + 80, p.Z + 20},
		Struct: siege.Struct{ID: 9, Kind: siege.Gate, Level: 1, HP: 5, MaxHP: 5}}
	z.f.structs = append(z.f.structs, gate)
	mob := combat.Monster{ID: 77, HP: 5, Zone: aria.Zone, X: p.X, Y: p.Y, Z: p.Z + 40}
	heart, _ := z.monsters.Get(int64(z.f.structs[0].uid))
	heart.Z += 40
	self := combat.Monster{ID: int64(gate.uid), HP: 5, Zone: aria.Zone, X: p.X, Y: p.Y, Z: p.Z + 20, Structure: true}
	check := func(what string, stopped bool) {
		t.Helper()
		want := uint16(0)
		if stopped {
			want = jobs.ErrPathBlocked
		}
		if code, in := groundAttack(ctx, d, aria, bram); code != want || !in {
			t.Errorf("%s: the player %#x %v", what, code, in)
		}
		if mayStrikeMonster(aria.CharacterID, mob) == stopped || outOfMobsReach(mob, aria.CharacterID) != stopped {
			t.Errorf("%s: the monster", what)
		}
		if maySwingAt(aria.CharacterID, heart) == stopped {
			t.Errorf("%s: the heart", what)
		}
		if !maySwingAt(aria.CharacterID, self) {
			t.Errorf("%s: the gate itself", what)
		}
		if mayStrikeMonster(aria.CharacterID, self) {
			t.Errorf("%s: a skill at the gate", what)
		}
	}
	check("a shut gate", true)
	past, beside := p, p
	past.Z += 40
	beside.Z += 19
	if !claimThroughDoor(z.hub, aria, past) || claimThroughDoor(z.hub, aria, beside) {
		t.Error("a claimed step through the shut gate")
	}
	if got := monsterStrikeRefusal(aria.CharacterID, heart); got != "UIIT_SKILL_USE_FAIL_PATH_INTERRUPTED" {
		t.Errorf("the refusal %q", got)
	}
	gate.State = siege.StateOpen
	check("an open gate", true)
	if claimThroughDoor(z.hub, aria, past) {
		t.Error("an open gate stops a claimed step")
	}
	gate.State = siege.StateBroken
	check("a broken gate", true)
	gate.State, gate.Kind = 0, siege.Barricade
	check("a barricade", false)
	if !claimThroughDoor(z.hub, aria, past) {
		t.Error("a claimed step through a barricade")
	}
	gate.gone = true
	if claimThroughDoor(z.hub, aria, past) {
		t.Error("stopped where no barricade stands")
	}
	gate.gone, gate.Kind = false, siege.Gate
	bram.Pos.Y += gateHeight + 1
	if code, _ := groundAttack(ctx, d, aria, bram); code != 0 {
		t.Errorf("one on the wall: %#x", code)
	}
	delete(z.f.battles, 1)
	if mayStrikeMonster(aria.CharacterID, mob) {
		t.Error("a gate lets blows through in peace")
	}
}

// A reach refusal's resync is for a monster that walks: a structure's body must
// not be moved by it.
func TestStructureIsNotResynced1069(t *testing.T) {
	z := startItemField(t, rankSkills{})
	sends := func(id int64) (n int) {
		z.strikeZone.aria.barrier(t)
		resyncMonster(z.aria.Session, z.monsters, id)
		for _, p := range z.strikeZone.aria.barrier(t) {
			if p.Opcode == OpMonsterMoved {
				n++
			}
		}
		return n
	}
	p := z.aria.Pos
	walker := z.monsters.Spawn(z.aria.Zone, "Walker", p.X+5, p.Y, p.Z, 10, 0, 0, 0)
	if a, b := sends(walker.ID), sends(int64(z.f.structs[0].uid)); a != 1 || b != 0 {
		t.Errorf("a monster's place sent %d times, a structure's %d", a, b)
	}
}
