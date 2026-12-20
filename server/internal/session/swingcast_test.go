package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
)

func observerSwingFixture(t *testing.T) (*strikeZone, int64) {
	t.Helper()
	z := startStrikeZoneWithSkills(t, map[int64]*refdata.Skill{
		9354: {ID: 9354, BasicCode: "SKILL_EU_CROSSBOW_BASE_01", PreparingTimeMs: 110, CastingTimeMs: 220, ActionDurationMs: 350, ReuseDelayMs: 680},
	})
	t.Cleanup(func() { keepUp.Cancel(z.ariaChar) })
	z.items[102].TypeID4 = 12
	ctx := context.Background()
	if err := z.inv.AddItem(ctx, z.ariaChar, 102, 1); err != nil {
		t.Fatal(err)
	}
	if err := z.eq.Equip(ctx, z.ariaChar, equipment.SlotWeapon, 0); err != nil {
		t.Fatal(err)
	}
	m := z.monsters.Spawn("jangan", "Dummy", z.aria.x+4, 0, z.aria.z, 100000, 0, 0, 0)
	z.aria.write(t, OpMonsterList, []byte{MonsterListFlagSwing})
	z.aria.barrier(t)
	return z, m.ID
}

func expectSwingPhase(t *testing.T, c *strikeClient, phase uint8, id uint32) *SkillCast {
	t.Helper()
	ps, p := c.readUntil(t, OpSkillCast, 2*time.Second)
	if p == nil {
		t.Fatal("missing swing phase", phase, opcodesOf(ps))
	}
	for _, other := range ps {
		if other.Opcode == OpAttackResult || other.Opcode == OpMonsterDamaged || other.Opcode == OpMonsterDied {
			t.Fatal("outcome before phase", phase)
		}
	}
	sc, e := DecodeSkillCast(p.Data)
	if e != nil || sc.Phase != phase || sc.CastID == 0 || (id != 0 && sc.CastID != id) || sc.Action != nil || sc.SkillID != 9354 {
		t.Fatal(sc, e)
	}
	return sc
}

func TestTimedSwingStartBeforeHit(t *testing.T) {
	z, target := observerSwingFixture(t)
	z.aria.write(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: target}).Encode())
	var last uint32
	for i := 0; i < 2; i++ {
		start := expectSwingPhase(t, z.bram, CastPhaseStart, 0)
		at := time.Now()
		actor := expectSwingPhase(t, z.aria, CastPhaseStart, start.CastID)
		if start.CastID == last || start.TargetID != target || start.TargetType != TargetEntity || *actor != *start {
			t.Fatal(start, actor)
		}
		last = start.CastID
		expectSwingPhase(t, z.bram, CastPhaseAct, last)
		if elapsed := time.Since(at); elapsed < 250*time.Millisecond {
			t.Fatalf("released only %s after windup began", elapsed)
		}
		hits, hit := z.aria.readUntil(t, OpAttackResult, time.Second)
		results, hp := z.bram.readUntil(t, OpMonsterDamaged, time.Second)
		if hit == nil || hp == nil {
			t.Fatal("missing impact")
		}
		for _, p := range append(append(hits, results...), z.cyra.barrier(t)...) {
			if p.Opcode == OpSkillCast {
				t.Fatal("extra cast")
			}
		}
	}
}

func TestTimedSwingInterrupted(t *testing.T) {
	for _, why := range []string{"move", "target gone", "replaced"} {
		t.Run(why, func(t *testing.T) {
			z, target := observerSwingFixture(t)
			z.aria.write(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: target}).Encode())
			start := expectSwingPhase(t, z.bram, CastPhaseStart, 0)
			expectSwingPhase(t, z.aria, CastPhaseStart, start.CastID)
			switch why {
			case "move":
				z.aria.write(t, OpMove, (&MoveRequest{X: float32(z.aria.x + 1), Y: 0, Z: float32(z.aria.z)}).Encode())
			case "target gone":
				z.monsters.Remove(target)
			case "replaced":
				keepUp.Arm(z.ariaChar, target+1, time.Second, func() (time.Duration, bool) { return 0, false })
			}
			expectSwingPhase(t, z.bram, CastPhaseCancel, start.CastID)
			expectSwingPhase(t, z.aria, CastPhaseCancel, start.CastID)
			for _, p := range append(append(z.aria.barrier(t), z.bram.barrier(t)...), z.cyra.barrier(t)...) {
				if p.Opcode == OpSkillCast || p.Opcode == OpMonsterDamaged || p.Opcode == OpAttackResult {
					t.Fatalf("unexpected packet %x", p.Opcode)
				}
			}
		})
	}
}

// One viewer acquires the body mid-shot, then loses it before the next
// release. It gets a complete pair on the first shot and no late ACT.
func TestTimedSwingVisibility(t *testing.T) {
	z, target := observerSwingFixture(t)
	v := playerViewOf(z.bramChar)
	if v == nil {
		t.Fatal("observer view missing")
	}
	v.mu.Lock()
	at := v.known[z.ariaChar]
	delete(v.known, z.ariaChar)
	v.mu.Unlock()
	z.aria.write(t, OpAttack, (&AttackRequest{CharacterName: "Aria", TargetMonsterID: target}).Encode())
	first := expectSwingPhase(t, z.aria, CastPhaseStart, 0)
	z.aria.barrier(t) // start fan-out finished
	for _, p := range z.bram.barrier(t) {
		if p.Opcode == OpSkillCast {
			t.Fatal("exposed unknown caster")
		}
	}
	v.mu.Lock()
	v.known[z.ariaChar] = at
	v.mu.Unlock()
	expectSwingPhase(t, z.bram, CastPhaseStart, first.CastID)
	expectSwingPhase(t, z.bram, CastPhaseAct, first.CastID)
	if _, p := z.bram.readUntil(t, OpMonsterDamaged, time.Second); p == nil {
		t.Fatal("missing impact")
	}
	expectSwingPhase(t, z.bram, CastPhaseStart, 0)
	v.mu.Lock()
	delete(v.known, z.ariaChar)
	v.mu.Unlock()
	ps, p := z.bram.readUntil(t, OpMonsterDamaged, time.Second)
	if p == nil {
		t.Fatal("missing second impact")
	}
	for _, q := range ps {
		if q.Opcode == OpSkillCast {
			t.Fatal("late ACT exposed unknown caster")
		}
	}
}
