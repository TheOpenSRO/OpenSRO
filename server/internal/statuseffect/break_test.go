package statuseffect

import "testing"

func TestControlBreakOnHit(t *testing.T) {
	var h Holder
	for _, slot := range []int{SlotRoot, SlotSleep, SlotStun, SlotFreeze, SlotFrostbite, SlotBleeding} {
		h.Put(Record{Slot: slot})
	}
	r := &recorder{}
	if !h.BreakOnHit(false, r.roll) || h.Holds(SlotSleep) || !h.Holds(SlotRoot) || !h.Holds(SlotStun) {
		t.Fatalf("physical hit %#x", h.Mask())
	}
	if len(r.chances) != 1 || r.chances[0] != 25 || r.kinds[0] != 16 {
		t.Fatalf("recovery dice %+v", r)
	}
	r.answer = true
	if !h.BreakOnHit(true, r.roll) || h.Holds(SlotRoot) || h.Holds(SlotStun) {
		t.Fatalf("magical hit %#x", h.Mask())
	}
	if h.BreakOnHit(true, r.roll) || len(r.chances) != 2 {
		t.Fatal("rolled without stun or reported a spurious change")
	}
	for _, slot := range []int{SlotFreeze, SlotFrostbite, SlotBleeding} {
		if !h.Holds(slot) {
			t.Fatalf("lost unrelated slot %d", slot)
		}
	}
}

func TestIncubationControlBreak(t *testing.T) {
	for _, release := range []bool{false, true} {
		var h Holder
		r := &recorder{answer: release}
		for _, slot := range []int{SlotRoot, SlotSleep, SlotStun} {
			h.Put(Record{Slot: slot, DurationMs: 5000})
		}
		h.Put(Record{Slot: SlotTimeBomb, DurationMs: 1000, TickValue: 20})
		if h.BreakOnHit(false, r.roll) || !h.BreakOnHit(true, r.roll) || h.Holds(SlotRoot) {
			t.Fatal("only magic may break root during incubation")
		}
		h.Put(Record{Slot: SlotRoot, DurationMs: 5000})
		if ticks, changed := h.StepWithRoll(1000, 80, nil, r.roll); changed || len(ticks) != 0 || !h.Holds(SlotStun) || !h.Holds(SlotSleep) || len(r.chances) != 0 {
			t.Fatal("early release")
		}
		ticks, changed := h.StepWithRoll(1001, 80, nil, r.roll)
		if !changed || len(ticks) != 1 || ticks[0].Damage != 20 || h.Holds(SlotTimeBomb) || h.Holds(SlotRoot) || h.Holds(SlotSleep) || h.Holds(SlotStun) == release {
			t.Fatalf("detonation %#x %+v", h.Mask(), ticks)
		}
		if len(r.chances) != 1 || r.chances[0] != 25 || r.kinds[0] != 16 {
			t.Fatalf("recovery dice %+v", r)
		}
	}
}
