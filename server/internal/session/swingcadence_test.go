package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
)

// Delay the store after reservation, before damage. Compare reservations
// rather than packet delivery: a slow write must not buy an early repeat
// or add its entire duration to each cooldown.
type delayedSwingStore struct {
	skill.Store
	uses chan time.Time
}

func (s delayedSwingStore) RecordUse(ctx context.Context, id, row int64, at time.Time) error {
	if err := s.Store.RecordUse(ctx, id, row, at); err != nil {
		return err
	}
	s.uses <- at
	time.Sleep(150 * time.Millisecond)
	return nil
}

func TestInstantSwingCadence(t *testing.T) {
	const reuse = 300 * time.Millisecond
	for _, name := range []string{"monster", "switch", "pvp"} {
		t.Run(name, func(t *testing.T) {
			ref := swordRef(int(reuse / time.Millisecond))
			store := delayedSwingStore{skill.NewMemStore(), make(chan time.Time, 8)}
			var hit func() *AttackResult
			var switchTarget func()
			var target int64
			if name == "pvp" {
				w, e, d := setupPvPSwing(t)
				d.items, d.skills = ref, store
				target = w.bram.id
				if err := handlePvPAttack(context.Background(), e.Session, d, e.CharacterID, PvPTargetCharacter, target); err != nil {
					t.Fatal(err)
				}
				defer pvpKeepUp.cancel(e.CharacterID)
				hit = func() *AttackResult {
					ar, err := DecodeAttackResult(w.aria.expect(t, OpAttackResult).Data)
					if err != nil {
						t.Fatal(err)
					}
					return ar
				}
			} else {
				monsters := combat.NewHub()
				spawn := func() int64 { return monsters.Spawn("jangan", "Mangyang", 2, 0, 0, 100000, 0, 0, 0).ID }
				eq := fixedEquipment{worn: []equipment.Equipped{{Slot: equipment.SlotWeapon, ItemID: 100, Durability: 50}}}
				f := startFightWithSkills(t, ref, monsters, eq, inventory.NewMemStore(ref), store)
				defer keepUp.Cancel(f.id)
				target = spawn()
				f.attack(target)
				hit = func() *AttackResult { ar, _, _ := f.result(); return ar }
				if name == "switch" {
					switchTarget = func() { target = spawn(); f.attack(target); f.attack(target) }
				}
			}
			var prev time.Time
			for i := 0; i < 3; i++ {
				ar := hit()
				if ar.Error != "" || ar.MonsterID != target {
					t.Fatalf("hit %d: %+v, want target %d", i, ar, target)
				}
				select {
				case at := <-store.uses:
					if i > 0 {
						gap := at.Sub(prev)
						t.Logf("swing %d gap %v", i+1, gap)
						if gap < reuse || gap >= reuse+100*time.Millisecond {
							t.Errorf("reservation gap %v, want %v without the store delay", gap, reuse)
						}
					}
					prev = at
				default:
					t.Fatal("hit without cooldown reservation")
				}
				if i == 0 && switchTarget != nil {
					switchTarget()
				}
			}
		})
	}
}

// The skill's recovery starts at acceptance. A hit that took time to
// settle must not restart recovery before the first automatic swing.
func TestInstantSkillHandOffCadence(t *testing.T) {
	w, e, d := setupPvPSwing(t)
	store := delayedSwingStore{skill.NewMemStore(), make(chan time.Time, 8)}
	d.items, d.skills = swordRef(1200), store
	row := r785Rows()[r785Link]
	row.AutoAttackType, row.ActionDurationMs = 1, 300
	posted := time.Now()
	gen := nextChain(e.CharacterID)
	target, ok := resolvePvPTarget(d.hub, e, PvPTargetCharacter, w.bram.id)
	if !ok {
		t.Fatal("missing player")
	}
	time.Sleep(150 * time.Millisecond)
	handOffAttack(e.Session, d, e.CharacterID, w.bram.id, row, &target, gen, posted)
	select {
	case at := <-store.uses:
		gap := at.Sub(posted)
		t.Logf("first swing after %v", gap)
		if gap < handOffDelay(row) || gap >= handOffDelay(row)+100*time.Millisecond {
			t.Fatalf("first swing after %v, want %v without settlement time added", gap, handOffDelay(row))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no swing after skill")
	}
	w.aria.expect(t, OpAttackResult)
}
