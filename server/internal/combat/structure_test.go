package combat

import "testing"

func TestStructure1058(t *testing.T) {
	h := NewHub()
	h.LogDeaths(true)
	const id = int64(0x7d800001)
	h.SpawnStructure(Monster{ID: id, Zone: "jangan", X: 10, Z: 10, HP: 100, MaxHP: 100})
	m := h.Spawn("jangan", "Dummy", 10, 0, 10, 50, 0, 0, 0)
	if got := h.InWindow(nil, CellOf("jangan", 10, 10), 1); len(got) != 1 || got[0].ID != m.ID {
		t.Errorf("the window holds %d", len(got))
	}
	if got := h.InZone("jangan"); len(got) != 1 {
		t.Errorf("the zone holds %d", len(got))
	}
	if s, died, ok, _ := h.ApplyDamageFrom(id, 7, 60); !ok || died || s.HP != 40 {
		t.Errorf("a blow: %+v %v %v", s, died, ok)
	}
	// It breaks and stays; it is no kill.
	if s, died, ok, _ := h.ApplyDamageFrom(id, 7, 60); !ok || died || s.HP != 0 {
		t.Errorf("the last blow: %+v %v %v", s, died, ok)
	}
	if s, ok := h.Get(id); !ok || s.HP != 0 {
		t.Error("a broken structure is gone")
	}
	if d := h.DrainDeaths(nil); len(d) != 0 {
		t.Errorf("deaths %v", d)
	}
	if !h.SetStructureHP(id, 80, 80) || len(h.Hits(id)) != 0 {
		t.Error("it is not restored")
	}
	if s, _ := h.Get(id); s.HP != 80 || s.MaxHP != 80 {
		t.Errorf("restored to %d/%d", s.HP, s.MaxHP)
	}
	if h.SetStructureHP(m.ID, 1, 1) {
		t.Error("a monster is no structure")
	}
}
