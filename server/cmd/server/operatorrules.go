package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// The operator's blocked skills, items and job kinds and the job limits
// (round 913, OURS throughout; internal/settings operator913.go, enforced in
// session/operatorrules.go). Every one defaults to nothing blocked and no
// limit. The lists are comma-separated here and in the variables, JSON
// arrays in the control API; an entry is a ref id or a code name (a skill's
// stands for its whole skill group, every level), a job kind trader, thief
// or hunter. An entry the tables do not have stops the server (exit 2).

var (
	blockedSkills = flag.String("blocked-skills", os.Getenv("OPENSRO_BLOCKED_SKILLS"),
		"skills nobody may use or learn, comma-separated ref ids or code names; an entry blocks its whole skill group (every level "+
			"and chain step), so naming any level blocks the skill. Refused with the client's own message (env OPENSRO_BLOCKED_SKILLS; "+
			"default none)")
	blockedItems = flag.String("blocked-items", os.Getenv("OPENSRO_BLOCKED_ITEMS"),
		"items nobody may use, comma-separated ref ids or code names; refused as an unusable item (env OPENSRO_BLOCKED_ITEMS; "+
			"default none)")
	blockedJobs = flag.String("blocked-jobs", os.Getenv("OPENSRO_BLOCKED_JOBS"),
		"job kinds nobody may join or wear the suit of, comma-separated: trader, thief, hunter (env OPENSRO_BLOCKED_JOBS; "+
			"default none)")
)

// rulesFile is the scoped rules' boot value (round 934, OURS;
// internal/settings rules934.go, enforced in session/scopedrules.go): a file
// holding the JSON array the control API's "rules" field takes. None by
// default: no rule, nothing changes.
var rulesFile = flag.String("rules-file", os.Getenv("OPENSRO_RULES_FILE"),
	"a JSON file with the scoped rules: an array of {id, what {skills, items, actions}, where {regions, zones, worlds, town, "+
		"job_mode}, to {regions, zones, worlds, town}, when {hours, days}, message}, each refusing its skills, items or actions "+
		"(exchange, stall, party, pk, trade, teleport, teleport_gate, teleport_walk_in, teleport_scroll, teleport_portal, "+
		"teleport_recall) only where (and when) its scope holds (docs/CONTROL_API.md, \"Scoped rules\"). A bad file stops the "+
		"server (env OPENSRO_RULES_FILE; default none)")

// scopedRulesFromFile reads -rules-file: none for "".
func scopedRulesFromFile(path string) (settings.Rules, error) {
	if path == "" {
		return settings.Rules{}, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return settings.Rules{}, fmt.Errorf("-rules-file: %w", err)
	}
	r, err := settings.ParseRules(b)
	if err != nil {
		return settings.Rules{}, fmt.Errorf("-rules-file %s: %w", path, err)
	}
	return r, nil
}

var maxJobsPerIPEnv, maxJobsPerIPEnvErr = envInt("OPENSRO_MAX_JOBS_PER_IP", 0)
var maxJobsPerDeviceEnv, maxJobsPerDeviceEnvErr = envInt("OPENSRO_MAX_JOBS_PER_DEVICE", 0)

var (
	maxJobsPerIP = flag.Int("max-jobs-per-ip", maxJobsPerIPEnv,
		"characters from one address that may wear a job suit at once; the next suit is refused. 0 is no limit. A suit already "+
			"worn stays on; GM accounts are exempt (env OPENSRO_MAX_JOBS_PER_IP; default 0)")
	maxJobsPerDevice = flag.Int("max-jobs-per-device", maxJobsPerDeviceEnv,
		"characters from one device (the client's device id) that may wear a job suit at once; 0 is no limit (env "+
			"OPENSRO_MAX_JOBS_PER_DEVICE; default 0)")
)

// refLookup is what the catalog reads: both reference stores have it.
type refLookup interface {
	GetItem(ctx context.Context, id int64) (*refdata.Item, error)
	GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
	GetSkill(ctx context.Context, id int64) (*refdata.Skill, error)
	GetSkillByCode(ctx context.Context, code string) (*refdata.Skill, error)
}

// refCatalog is settings.Catalog over the server's item and skill tables.
type refCatalog struct{ ref refLookup }

func (c refCatalog) Skill(entry string) (settings.Ref, bool) {
	ctx := context.Background()
	var sk *refdata.Skill
	var err error
	if id, perr := strconv.ParseInt(entry, 10, 64); perr == nil {
		sk, err = c.ref.GetSkill(ctx, id)
	} else {
		sk, err = c.ref.GetSkillByCode(ctx, entry)
	}
	if err != nil || sk == nil {
		return settings.Ref{}, false
	}
	return settings.Ref{ID: sk.ID, Code: sk.BasicCode, Group: sk.GroupID}, true
}

func (c refCatalog) Item(entry string) (settings.Ref, bool) {
	ctx := context.Background()
	var it *refdata.Item
	var err error
	if id, perr := strconv.ParseInt(entry, 10, 64); perr == nil {
		it, err = c.ref.GetItem(ctx, id)
	} else {
		it, err = c.ref.GetItemByCode(ctx, entry)
	}
	if err != nil || it == nil {
		return settings.Ref{}, false
	}
	return settings.Ref{ID: it.ID, Code: it.CodeName}, true
}

// setRuleCatalog registers the reference tables the lists are checked
// against, before any list goes in the registry. A store without the
// lookups leaves the lists checked for their form only.
func setRuleCatalog(ref any, logger *slog.Logger) {
	if r, ok := ref.(refLookup); ok {
		settings.SetCatalog(refCatalog{ref: r})
		return
	}
	logger.Warn("the reference store cannot look up code names; blocked lists are checked for their form only")
}

// operatorRulesFromFlags puts the five flags in the registry, which checks
// them (against the catalog, when one is set).
func operatorRulesFromFlags() (settings.Settings, error) {
	rules, err := scopedRulesFromFile(*rulesFile)
	if err != nil {
		return settings.Get(), err
	}
	return settings.Update(func(s *settings.Settings) {
		s.Rules = rules
		s.BlockedSkills = settings.ParseRefList(*blockedSkills)
		s.BlockedItems = settings.ParseRefList(*blockedItems)
		s.BlockedJobs = settings.ParseJobList(*blockedJobs)
		s.MaxJobsPerIP = *maxJobsPerIP
		s.MaxJobsPerDevice = *maxJobsPerDevice
	})
}

// applyOperatorRules puts the flags in the settings registry, where each
// request reads them and the control API changes them live. It runs after
// the bot rules and before the control state file's overrides; an entry the
// tables do not have, or a limit out of range, stops the server.
func applyOperatorRules(logger *slog.Logger) {
	for _, e := range []struct {
		name string
		err  error
	}{{"OPENSRO_MAX_JOBS_PER_IP", maxJobsPerIPEnvErr}, {"OPENSRO_MAX_JOBS_PER_DEVICE", maxJobsPerDeviceEnvErr}} {
		if e.err != nil {
			logger.Warn(e.name+" is not a number; its default applies unless the flag is given", "err", e.err)
		}
	}
	s, err := operatorRulesFromFlags()
	if err != nil {
		logger.Error("operator rules (-blocked-skills, -blocked-items, -blocked-jobs, -max-jobs-per-ip, -max-jobs-per-device, -rules-file)", "err", err)
		os.Exit(2)
	}
	logger.Info("operator rules (round 913)", "blocked_skills", s.BlockedSkills.String(), "blocked_items", s.BlockedItems.String(),
		"blocked_jobs", s.BlockedJobs.String(), "max_jobs_per_ip", s.MaxJobsPerIP, "max_jobs_per_device", s.MaxJobsPerDevice, "rules", s.Rules.Len())
}
