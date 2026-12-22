package cos

import "testing"

// A walking COS's destination: i16 on the open ground, i32 in a dungeon.
func TestSpawnRecordDest(t *testing.T) {
	size := func(region uint16) int {
		return len(AppendSpawnRecord(nil, SpawnRecord{TypeID4: KindEscort, HasDest: true, DestRegion: region, DestX: 290, DestY: -35, DestZ: 13930}))
	}
	if open, dungeon := size(0x62a8), size(0x8003); dungeon != open+6 {
		t.Fatalf("%d and %d bytes", open, dungeon)
	}
}
