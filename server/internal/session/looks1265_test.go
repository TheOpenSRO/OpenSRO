package session

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1265: what finds nothing to change only looks, beside others that
// read, and what does find something still changes it.
func TestBlowsOnTheUnafflictedOnlyLook(t *testing.T) {
	s := newStatusRuntime()
	m := combat.Monster{ID: 7}
	s.mobs[8] = &statuseffect.Holder{} // holds nothing
	s.mu.RLock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.hitCharacter(nil, 5, true)
		s.hitMonster(combatDeps{}, m, true)
		s.hitMonster(combatDeps{}, combat.Monster{ID: 8}, true)
		s.forgetMonster(7)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("a blow on somebody with no state waited for a reader")
	}
	s.mu.RUnlock()
	<-done

	h := &statuseffect.Holder{}
	h.Put(statuseffect.Record{Slot: statuseffect.SlotSleep})
	s.mobs[7] = h
	if !h.Breakable() {
		t.Fatal("precondition: sleep can be broken")
	}
	s.hitMonster(combatDeps{}, m, false)
	if h.Holds(statuseffect.SlotSleep) {
		t.Error("the blow did not wake the monster")
	}
	s.forgetMonster(7)
	if s.mobs[7] != nil {
		t.Error("a dead monster's states stayed")
	}
}

// More holders than one hold of the lock takes are all stepped.
func TestStatusStepReachesEverybody(t *testing.T) {
	s := newStatusRuntime()
	monsters := combat.NewHub()
	s.mons = monsters
	now := time.Now()
	for range 3*statusStride + 5 {
		m := monsters.Spawn("jangan", "Mangyang", 0, 0, 0, 100, 0, 0, 0)
		h := &statuseffect.Holder{}
		h.Put(statuseffect.Record{Slot: statuseffect.SlotStun, StartMs: s.ms(now), DurationMs: 1000})
		s.mobs[m.ID] = h
	}
	s.step(context.Background(), now.Add(time.Minute))
	if len(s.mobs) != 0 {
		t.Errorf("%d holders kept a state that had run out", len(s.mobs))
	}
}

// A state that lands while others are looking is found by the next blow:
// whatever a look saw, the change is decided under the lock.
func TestAStateBesideBlowsIsNeverMissed(t *testing.T) {
	s := newStatusRuntime()
	m := combat.Monster{ID: 7}
	stop := make(chan struct{})
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					s.hitMonster(combatDeps{}, m, false)
					s.hitCharacter(nil, 7, false)
				}
			}
		})
	}
	for i := range 3000 {
		s.mu.Lock()
		for _, in := range []map[int64]*statuseffect.Holder{s.mobs, s.pcs} {
			h := &statuseffect.Holder{}
			h.Put(statuseffect.Record{Slot: statuseffect.SlotSleep})
			in[7] = h
		}
		s.mu.Unlock()
		s.hitMonster(combatDeps{}, m, false)
		s.hitCharacter(nil, 7, false)
		s.mu.RLock()
		if s.mobs[7].Holds(statuseffect.SlotSleep) || s.pcs[7].Holds(statuseffect.SlotSleep) {
			t.Errorf("round %d: still asleep after a blow", i)
		}
		s.mu.RUnlock()
		if i%10 == 0 {
			s.forgetMonster(7)
		}
	}
	close(stop)
	all.Wait()
}

// A state's damage reaches nobody who left between the pass's look and it.
func TestATickOnSomebodyWhoLeftHurtsNobody(t *testing.T) {
	ctx := context.Background()
	chars := character.NewMemStore()
	c, err := chars.Create(ctx, 1, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	s := newStatusRuntime()
	d := strikeDeps{chars: chars, hub: world.NewHub()}
	tick := characterTick{id: c.ID, tick: statuseffect.Tick{Damage: 5, SourceID: 9, SourceIsMonster: true}}
	if !s.dealCharacterTick(ctx, d, RegenDeps{}, tick) {
		t.Error("the rest of the ticks go on")
	}
	if now, err := chars.GetByID(ctx, c.ID); err != nil || now.HP != c.HP {
		t.Errorf("HP %d (%v), want %d", now.HP, err, c.HP)
	}
}
