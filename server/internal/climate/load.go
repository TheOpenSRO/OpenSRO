package climate

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func read(path, header string, apply func([]int) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	row, err := r.Read()
	if err != nil || strings.Join(row, ",") != header {
		return fmt.Errorf("%s: expected header %s", path, header)
	}
	for i := 2; ; i++ {
		row, err = r.Read()
		if err == io.EOF && i > 2 {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s row %d: %w", path, i, err)
		}
		values := make([]int, len(row))
		for j, v := range row {
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
			if err != nil {
				return fmt.Errorf("%s row %d: %w", path, i, err)
			}
			values[j] = int(n)
		}
		if err := apply(values); err != nil {
			return fmt.Errorf("%s row %d: %w", path, i, err)
		}
	}
}

const climateHeader = "ID,InitialWeather,InitialAmount,ChangeWeather,Division,Duration,DurationVariance,Snowfall,SnowfallVariance,ProbSnow,Rainfall,RainfallVariance,ProbRain"

// Load reads operator-provided numeric tables. An unconfigured world
// retains clear skies while still receiving decorations and HUD settings.
func Load(dir string) (*Engine, error) {
	e := New()
	if dir == "" {
		return e, nil
	}
	err := read(filepath.Join(dir, "climates.csv"), climateHeader, func(v []int) error {
		id := v[0]
		if id <= 0 || e.cycles[id] != nil {
			return fmt.Errorf("invalid or duplicate climate %d", id)
		}
		for _, n := range v {
			if n < 0 {
				return fmt.Errorf("negative climate parameter")
			}
		}
		if v[1] < 1 || v[1] > 3 || v[2] > 255 || v[3] > 1 || v[7]+v[8] > 255 || v[10]+v[11] > 255 || v[9]+v[12] > 100 {
			return fmt.Errorf("invalid climate %d", id)
		}
		p := profile{initial: Weather{byte(v[1]), byte(v[2])}, duration: min(1800000, max(30000, v[5])), variance: v[6],
			snow: v[7], snowVar: v[8], snowChance: v[9], rain: v[10], rainVar: v[11], rainChance: v[12]}
		if p.initial.Amount == 0 {
			p.initial.Amount = byte(50 + e.random()%151)
		}
		if v[3] != 0 {
			p.interval = (12600000 / time.Duration(min(60, max(1, v[4])))) * time.Millisecond
		}
		e.cycles[id] = &cycle{profile: p, current: p.initial, target: p.initial}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = read(filepath.Join(dir, "regions.csv"), "RegionID,Climate", func(v []int) error {
		rid := uint16(v[0])
		if v[0] < -32768 || v[0] > 65535 || e.regions[rid] != nil || e.cycles[v[1]] == nil {
			return fmt.Errorf("invalid or duplicate region %d or unknown climate %d", v[0], v[1])
		}
		e.regions[rid] = e.cycles[v[1]]
		return nil
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}
