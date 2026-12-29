package main

import (
	"context"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

func TestGMUniqueAttackAndName1290(t *testing.T) {
	tab := synthSpeciesSkills(t, [][6]string{
		{"1954", "MOB_CH_TIGERWOMAN", "3", "110", "299360", "1"},
	}, [][species.NumSkills]int64{{100, 3049, 0, 0, 0, 0, 0, 0, 0, 0}})
	skills := map[int64]species.SkillRow{
		100:  {ReuseMs: 3000, Range: 10, AttMin: 5, AttMax: 6, Chance: 100, ChanceKnown: true},
		3049: {ReuseMs: 500, Chance: 80, ChanceKnown: true}, // a summon/trigger: no attack value
	}
	lookup := func(id int64) (species.SkillRow, bool) { r, ok := skills[id]; return r, ok }

	us := gmUniques(tab, lookup, nil)
	u, ok := gm.Species{}, false
	for _, sp := range us {
		if sp.Name == "Tiger Girl" {
			u, ok = sp, true
		}
	}
	if !ok {
		t.Fatalf("without the nest DB: no Tiger Girl in %+v", us)
	}
	if len(u.Skills) != 1 || u.Skills[0].ID != 100 || u.AttackReuseMs != 3000 || u.AttackRange != 10 {
		t.Errorf("without the nest DB the attacks: %+v (reuse %d range %d)", u.Skills, u.AttackReuseMs, u.AttackRange)
	}
	// Without a monster table the unique is as before.
	plain := gmUniques(nil, nil, nil)
	found := false
	for _, sp := range plain {
		if sp.Name == "Tiger Girl" {
			found = true
			if sp.AttackReuseMs != 0 {
				t.Errorf("without a monster table: %+v", sp)
			}
		}
	}
	if !found {
		t.Errorf("without a monster table: no Tiger Girl in %+v", plain)
	}
	// /spawnunique still finds it by the plain name.
	d := &gm.Deps{Monsters: combat.NewHub(), Uniques: us}
	if r := d.Run(context.Background(), gm.Actor{Zone: "jangan"}, "/spawnunique tiger girl"); r.Refused || !strings.Contains(r.Text, "Tiger Girl") {
		t.Errorf("/spawnunique tiger girl: %+v", r)
	}
}
