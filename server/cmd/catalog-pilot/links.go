package main

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/TheOpenSRO/OpenSRO/server/internal/species"
)

// A skill group is not a skill ID. Match groups through the per-level
// codes they share. A split or merge needs an operator's decision.
func skillGroups(old, new catalog) (mapping, error) {
	g := mapping{}
	owner := map[int]int{}
	for _, c := range []catalog{old, new} {
		for _, f := range c.byID {
			id, err := strconv.Atoi(f[2])
			if err != nil || id < 0 || id >= extensionBase {
				return nil, fmt.Errorf("invalid skill group %q", f[2])
			}
		}
	}
	for _, id := range sortedKeys(old.byID) {
		f := old.byID[id]
		from, _ := strconv.Atoi(f[2])
		if from == 0 {
			continue
		}
		if _, ok := g[from]; !ok {
			g[from] = extensionBase + from
		}
		match := new.byCode[f[3]]
		if match == 0 {
			continue
		}
		to, _ := strconv.Atoi(new.byID[match][2])
		if g[from] < extensionBase && g[from] != to {
			g[from] = 0
		} else {
			g[from] = to
		}
		if prev, ok := owner[to]; ok && prev != from {
			g[from] = 0
			g[prev] = 0
		} else {
			owner[to] = from
		}
	}
	return g, nil
}

func (p *plan) remap(old, new map[string]catalog) error {
	groups, err := skillGroups(old["skilldata"], new["skilldata"])
	if err != nil {
		return err
	}
	for _, id := range sortedKeys(groups) {
		if groups[id] == 0 {
			p.issues.add("skillgroup", strconv.Itoa(id), "2", "ambiguous group")
			continue
		}
		p.report.add("skillgroup", strconv.Itoa(id), "", strconv.Itoa(groups[id]), "group", "", "")
	}
	for _, s := range schemas {
		a := old[s.name]
		for _, id := range sortedKeys(a.byID) {
			to := p.ids[s.name][id]
			if to < extensionBase {
				continue
			}
			f := slices.Clone(a.byID[id])
			f[1] = strconv.Itoa(to)
			// Leave no old number in an unresolved foreign key. The original
			// values remain in the private difference and in the issue report.
			link := func(col int, ids mapping) {
				if f[col] == "" || f[col] == "0" {
					return
				}
				key, err := strconv.Atoi(f[col])
				if err != nil || ids[key] == 0 {
					p.issues.add(s.name, strconv.Itoa(id), strconv.Itoa(col), "unresolved "+f[col])
					f[col] = ""
					return
				}
				f[col] = strconv.Itoa(ids[key])
			}
			switch s.name {
			case "characterdata":
				for j := species.ColSkills; j < species.ColSkills+10; j++ {
					link(j, p.ids["skilldata"])
				}
			case "skilldata":
				link(9, p.ids["skilldata"])
				for _, j := range []int{2, 40, 41, 42} {
					link(j, groups)
				}
			case "teleportdata":
				objects := p.ids["teleportbuilding"]
				if n, _ := strconv.Atoi(f[3]); p.ids["characterdata"][n] != 0 {
					objects = p.ids["characterdata"]
				}
				link(3, objects)
			}
			p.extensions[s.name].add(f...)
		}
	}
	return nil
}
