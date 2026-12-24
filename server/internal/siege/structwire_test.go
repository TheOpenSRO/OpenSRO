package siege

import (
	"encoding/hex"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
)

// The same bytes are read by client/scripts/net/siege_struct_net_test.gd.
func TestAppendStruct1058(t *testing.T) {
	const body = "0700000001020000803f0000004000004040" + "0040" + "0001000040" + "01000000" + "0000000000000000" + "0000c842" + "00" + "00"
	rec := npcspawn.Record{RefID: 5, UID: 7, Region: 0x0201, X: 1, Y: 2, Z: 3, Angle: 0x4000}
	for _, c := range []struct {
		s    Struct
		name string
		want string
	}{
		{Struct{ID: 84, Kind: Gate, HP: 1000, Guild: 9}, "Keepers", "05000000" + "e8030000" + "54000000" + "0000" + body},
		{Struct{ID: 85, Kind: Headquarters, HP: 0, State: StateBroken}, "", "05000000" + "00000000" + "55000000" + "0100" + body + "00000000"},
		{Struct{ID: 85, Kind: Headquarters, HP: 2, Guild: 9}, "Keepers", "05000000" + "02000000" + "55000000" + "0000" + body + "09000000" + "0700" + "4b656570657273"},
	} {
		if got := hex.EncodeToString(AppendStruct(nil, &c.s, rec, c.name)); got != c.want {
			t.Errorf("structure %d:\n got %s\nwant %s", c.s.ID, got, c.want)
		}
	}
}

func TestRankNews1058(t *testing.T) {
	if got := EncodeRank(3); string(got) != "\x0e\x01\x03" {
		t.Errorf("% x", got)
	}
	if got := EncodeTopRank("Ab", 6); string(got) != "\x0e\x00\x02\x00Ab\x06" {
		t.Errorf("% x", got)
	}
}
