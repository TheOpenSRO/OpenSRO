package main

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// Round 913: the operator's flags. The defaults block nothing and limit
// nothing; the lists are checked against the reference tables (an id or a
// code name, any case), and an entry the tables do not have is an error
// naming it (main exits 2).
func TestOperator913Flags(t *testing.T) {
	saved := []string{*blockedSkills, *blockedItems, *blockedJobs}
	ip, dev := *maxJobsPerIP, *maxJobsPerDevice
	t.Cleanup(func() {
		*blockedSkills, *blockedItems, *blockedJobs = saved[0], saved[1], saved[2]
		*maxJobsPerIP, *maxJobsPerDevice = ip, dev
		settings.SetCatalog(nil)
		settings.Reset()
	})
	if saved[0] != "" || saved[1] != "" || saved[2] != "" || ip != 0 || dev != 0 {
		t.Fatalf("defaults %q %d %d", saved, ip, dev)
	}
	ctx := context.Background()
	ref := refdata.NewMemStore()
	if err := ref.ImportSkills(ctx, []refdata.Skill{
		{ID: 901, GroupID: 40, BasicCode: "SKILL_TEST_SPEAR_A_01"},
		{ID: 902, GroupID: 40, BasicCode: "SKILL_TEST_SPEAR_A_02"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ref.ImportItems(ctx, []refdata.Item{{ID: 7001, CodeName: "ITEM_TEST_SCROLL"}}); err != nil {
		t.Fatal(err)
	}
	setRuleCatalog(ref, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if r, ok := (refCatalog{ref: ref}).Skill("902"); !ok || r.Group != 40 || r.Code != "SKILL_TEST_SPEAR_A_02" {
		t.Fatalf("a skill by id: %+v %v", r, ok)
	}

	*blockedSkills, *blockedItems, *blockedJobs = "skill_test_spear_a_01, 902", "7001,ITEM_TEST_SCROLL", "Robber,hunter"
	*maxJobsPerIP, *maxJobsPerDevice = 2, 1
	s, err := operatorRulesFromFlags()
	if err != nil {
		t.Fatal(err)
	}
	if s.BlockedSkills.String() != "SKILL_TEST_SPEAR_A_01,902" || s.BlockedItems.String() != "7001,ITEM_TEST_SCROLL" ||
		s.BlockedJobs.String() != "thief,hunter" || s.MaxJobsPerIP != 2 || s.MaxJobsPerDevice != 1 {
		t.Fatalf("registry %+v", s)
	}
	*blockedSkills, *blockedItems = "SKILL_TEST_SPEAR_A_09", "ITEM_GONE"
	if _, err := operatorRulesFromFlags(); err == nil || !strings.Contains(err.Error(), `no such skill: "SKILL_TEST_SPEAR_A_09"`) ||
		!strings.Contains(err.Error(), `no such item: "ITEM_GONE"`) {
		t.Fatalf("unknown entries: %v", err)
	}
	*blockedSkills, *blockedItems, *blockedJobs = "", "", "farmer"
	if _, err := operatorRulesFromFlags(); err == nil || !strings.Contains(err.Error(), `not a job kind: "farmer"`) {
		t.Fatalf("a bad kind: %v", err)
	}
	*blockedJobs, *maxJobsPerDevice = "", -1
	if _, err := operatorRulesFromFlags(); err == nil || !strings.Contains(err.Error(), "max jobs per device -1") {
		t.Fatalf("a negative limit: %v", err)
	}
}
