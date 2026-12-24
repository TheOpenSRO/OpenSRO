package siege

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestFortressItemRules1064(t *testing.T) {
	for _, c := range []struct {
		t3, t4 int
		want   ItemKind
	}{{3, 6, ItemTablet}, {3, 7, ItemSentinel}, {3, 8, ItemManual}, {3, 9, ItemFlag}, {3, 11, ItemScroll}, {1, 10, ItemRepair},
		{6, 2, ItemBomb}, {6, 1, NotAnItem}, {3, 10, NotAnItem}} {
		if got := ItemKindOf(3, 3, c.t3, c.t4); got != c.want {
			t.Errorf("3/3/%d/%d is %d, want %d", c.t3, c.t4, got, c.want)
		}
	}
	if ItemKindOf(3, 1, 3, 6) != NotAnItem {
		t.Error("another item taken for a tablet")
	}
	for _, c := range []struct {
		mask     uint32
		position uint8
		leader   bool
		want     bool
	}{{1, 0, true, true}, {1, 2, false, false}, {3, 2, false, true}, {7, 4, false, true}, {3, 4, false, false}, {0, 0, false, true}} {
		if MayUse(c.mask, c.position, c.leader) != c.want {
			t.Errorf("%+v", c)
		}
	}
	if got := CalledCode("MOB_FW_HANGA_001", 70); got != "MOB_FW_HANGA_070" {
		t.Error(got)
	}
	if got := CalledCode("MOB_FW_HANGA_001", 105); got != "MOB_FW_HANGA_105" {
		t.Error(got)
	}
	b := binary.LittleEndian.AppendUint32(nil, 3)
	b = binary.LittleEndian.AppendUint16(b, 25000)
	for _, v := range []float32{1.5, 2, 1900} {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	p, err := DecodePoint(b)
	if err != nil || p.Fortress != 3 || p.Region != 25000 || p.X != 1.5 || p.Y != 2 || p.Z != 1900 {
		t.Errorf("%+v %v", p, err)
	}
	if _, err := DecodePoint(b[:17]); err == nil {
		t.Error("a short point read")
	}
	if s, err := DecodeSite([]byte{1, 0, 0, 0, 9, 1, 0, 0}); err != nil || s.Fortress != 1 || s.Zone != 265 {
		t.Errorf("%+v %v", s, err)
	}
	for _, code := range []uint16{ErrUseTarget, ErrUseWrongFort, ErrUseOutside, ErrUseOnlyWar, ErrUseTooMany} {
		if UseText(code) == "" {
			t.Errorf("%#x says nothing", code)
		}
	}
}

// A headquarters whose health runs out is a bare place again, and nobody's.
func TestHeadquartersFalls1064(t *testing.T) {
	hq := &Struct{ID: 5, Kind: Headquarters, Guild: 9, Level: 1, HP: 3, MaxHP: 3}
	b := NewBattle(Fortress{ID: 1, GuildID: 77}, []*Struct{hq}, nil, nil, func(a, b int64) bool { return false })
	blow := b.Hit(hq, 4, 3, true)
	if !blow.Broke || blow.Taken != 0 || hq.Guild != 0 || hq.Level != 0 || hq.Broken() {
		t.Errorf("%+v leaves %+v", blow, hq)
	}
}
