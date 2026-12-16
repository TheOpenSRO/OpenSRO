package main

import (
	"log/slog"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// applyServerName puts -retail-shard-name (OPENSRO_RETAIL_SHARD_NAME) in the
// settings registry as server_name (round 936, OURS): the boot value the
// control API can change live, which the retail gateway's server list names
// at each list. A name the registry refuses (empty, over
// settings.MaxServerNameBytes, a space at an end, a control character)
// stops the server with the reason (exit 2), as the other rules do.
func applyServerName(name string, logger *slog.Logger) {
	if _, err := settings.Update(func(s *settings.Settings) { s.ServerName = name }); err != nil {
		logger.Error("-retail-shard-name (the server name)", "err", err)
		os.Exit(2)
	}
	if name != settings.DefaultServerName {
		logger.Info("server name configured (round 936)", "server_name", name)
	}
}
