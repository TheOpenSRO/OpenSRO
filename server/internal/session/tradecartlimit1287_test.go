package session

import (
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/specialty"
)

func TestCartValueLimit1287(t *testing.T) {
	lt, err := leveldata.ParseCSV(strings.NewReader("level,exp\n30,100,1,1,15000000,15000000,15000000,1000\n"))
	if err != nil {
		t.Fatal(err)
	}
	old := levelTable
	SetLevelTable(lt)
	t.Cleanup(func() { SetLevelTable(old) })
	// levelgold 1000: 10*1000*0.125 = 1250; x (1428/348 = 4) x 348 = 1,740,000;
	// x 40/40 (rarity 1) = 1,740,000.
	if got := cartValueLimit(30, 1, specialty.ShardThresholds); got != 1740000 {
		t.Errorf("cartValueLimit = %d, want 1740000", got)
	}
	if got := cartValueLimit(30, 2, specialty.ShardThresholds); got != 1740000*40/30 {
		t.Errorf("cartValueLimit rarity 2 = %d, want %d", got, 1740000*40/30)
	}
}
