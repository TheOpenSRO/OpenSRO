package session

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/climate"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

func TestEnvironmentDelivery(t *testing.T) {
	cur := environment{1, 7, climate.Weather{Kind: 3, Amount: 8}, 5, settings.Buttons{1, 2, 4, 8, 12}, nil}
	first := cur.changes(environment{})
	if len(first) != 2 || first[0].Opcode != 0x3809 || !bytes.Equal(first[0].Data, []byte{3, 8}) || first[1].Opcode != 0x38f0 || !bytes.Equal(first[1].Data, []byte{5, 1, 2, 4, 8, 12}) {
		t.Fatal(first)
	}
	if len(cur.changes(cur)) != 0 {
		t.Fatal("repeated unchanged snapshot")
	}
	next := cur
	next.arrival++
	if len(next.changes(cur)) != 2 {
		t.Fatal("missing re-entry")
	}
	next = cur
	next.region++
	if ps := next.changes(cur); len(ps) != 1 || ps[0].Opcode != opWeather {
		t.Fatal("missing region update")
	}
	next = cur
	next.seasons = 0
	if ps := next.changes(cur); len(ps) != 1 || ps[0].Opcode != opPresentation || ps[0].Data[0] != 0 {
		t.Fatal("missing clear")
	}
}

func TestChristmasSnow(t *testing.T) {
	var h holidaySnow
	now := time.Unix(100, 0)
	for _, test := range []struct {
		minute          int
		christmas, want bool
	}{
		{0, false, false}, {2, true, true}, {6, true, true}, {7, true, false}, {31, true, false}, {32, true, true}, {33, false, false}, {34, true, true},
	} {
		if h.active(now.Add(time.Duration(test.minute)*time.Minute), test.christmas) != test.want {
			t.Fatalf("minute %d", test.minute)
		}
	}
	dir := t.TempDir()
	for file, data := range map[string]string{
		"climates.csv": "ID,InitialWeather,InitialAmount,ChangeWeather,Division,Duration,DurationVariance,Snowfall,SnowfallVariance,ProbSnow,Rainfall,RainfallVariance,ProbRain\n1,2,48,0,0,0,0,0,0,0,0,0,0\n",
		"regions.csv":  "RegionID,Climate\n7,1\n-2,1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := climate.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if regionalWeather(engine, 7, true, true).Kind != climate.Snow ||
		regionalWeather(engine, 7, true, false).Kind != climate.Rain ||
		regionalWeather(engine, 7, false, true).Kind != climate.Clear ||
		regionalWeather(engine, 65534, true, true).Kind != climate.Rain ||
		regionalWeather(engine, 8, true, true).Kind != climate.Clear {
		t.Fatal("regional weather priority")
	}
}
