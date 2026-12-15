package main

import (
	"io"
	"log/slog"
	"strings"
	"testing"
)

// Round 907: the bot flags. The defaults keep today's behaviour (allowed,
// no limit); a policy outside the three names or a negative limit stops the
// server with the flag's name.
func TestBot907Flags(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	policy, limit := *botPolicy, *maxBotsPerIP
	t.Cleanup(func() { *botPolicy, *maxBotsPerIP = policy, limit })
	if policy != "allowed" || limit != 0 {
		t.Fatalf("defaults %q %d", policy, limit)
	}
	if err := checkBotRules(logger); err != nil {
		t.Fatal(err)
	}
	for _, good := range []string{"allowed", "builtin", "refused"} {
		*botPolicy = good
		if err := checkBotRules(logger); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	*botPolicy = "sometimes"
	if err := checkBotRules(logger); err == nil || !strings.Contains(err.Error(), "-bot-policy") {
		t.Fatalf("a bad policy: %v", err)
	}
	*botPolicy, *maxBotsPerIP = "allowed", -1
	if err := checkBotRules(logger); err == nil || !strings.Contains(err.Error(), "-max-bots-per-ip") {
		t.Fatalf("a negative limit: %v", err)
	}
}
