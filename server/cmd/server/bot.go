package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// The bot policy (round 907, OURS throughout -- docs/protocol/bot_hello.md).
// Kept out of main's long flag block, as the device id's rules are
// (device.go). Both default to today's behaviour: any declared bot is
// accepted and there is no per-address limit, so nothing is refused.
//
// A bot that declares itself (0x000C) falls under these; a bot that does not
// say so is not detected by them, and nothing here tries to.

var botPolicyEnv = func() string {
	if v := os.Getenv("OPENSRO_BOT_POLICY"); v != "" {
		return v
	}
	return bot.PolicyNameAllowed
}()

var botPolicy = flag.String("bot-policy", botPolicyEnv,
	"what the server answers a client that declares a bot (0x000C, docs/protocol/bot_hello.md): allowed (any declared bot is "+
		"accepted), builtin (only the client's built-in bot) or refused (none). Refused before the login, the connection is closed; "+
		"after it, the session stays and is not a bot (env OPENSRO_BOT_POLICY; default allowed). It is what the client says: a bot "+
		"that does not declare itself is not detected by this")

var maxBotsPerIPEnv, maxBotsPerIPEnvErr = envInt("OPENSRO_MAX_BOTS_PER_IP", 0)

var maxBotsPerIP = flag.Int("max-bots-per-ip", maxBotsPerIPEnv,
	"sessions from one address that may have a declared bot on at once; the next declaration from it is refused (verdict 4). "+
		"0 is no limit (env OPENSRO_MAX_BOTS_PER_IP; default 0). Only declared bots are counted")

// checkBotRules checks the bot flags right after the flags are parsed. A bad
// value stops the server, as the other login settings do.
func checkBotRules(logger *slog.Logger) error {
	if maxBotsPerIPEnvErr != nil {
		logger.Warn("OPENSRO_MAX_BOTS_PER_IP is not a number; its default applies unless the flag is given", "err", maxBotsPerIPEnvErr)
	}
	if _, err := bot.ParsePolicy(*botPolicy); err != nil {
		return fmt.Errorf("-bot-policy: %w", err)
	}
	if *maxBotsPerIP < 0 || *maxBotsPerIP > settings.MaxMaxPlayers {
		return fmt.Errorf("-max-bots-per-ip %d: want 0..%d", *maxBotsPerIP, settings.MaxMaxPlayers)
	}
	return nil
}

// applyBotRules puts the bot flags in the settings registry, where every
// hello reads them (session.LiveBotRules) and the control API changes them
// live. It runs after the server rules fill the registry and before the
// control state file's overrides go over it.
func applyBotRules(logger *slog.Logger) {
	s, err := settings.Update(func(s *settings.Settings) {
		s.BotPolicy = *botPolicy
		s.MaxBotsPerIP = *maxBotsPerIP
	})
	if err != nil {
		logger.Error("bot rules", "err", err)
		os.Exit(2)
	}
	logger.Info("declared bots (round 907)", "bot_policy", s.BotPolicy, "max_bots_per_ip", s.MaxBotsPerIP)
}
