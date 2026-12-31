package main

// Round 904: the server's rules -- rates, level minimums, per-action delays,
// the logout countdown, the highest plus and the level cap -- as flags with
// OPENSRO_* variables, filled into internal/settings once at startup. The
// registry is what every rule reads while the server runs, so a later control
// API changes them there without a restart. deploy/README.md, "Server rules",
// lists them; every default is the behaviour before round 904 (the logout
// countdown, new, defaults to the original's 5 seconds).

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/rates"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// ruleFlags are the flags defineRuleFlags registers.
type ruleFlags struct {
	exp, partyExp, sp, partySP, dropItem, gold *string

	globalChatMinLevel, exchangeMinLevel, stallMinLevel, partyMatchMinLevel, partyCreateMinLevel *int
	globalChatDelay, exchangeDelay, stallDelay                                                   *int
	logoutSeconds, logoutTradeSeconds, maxPlus, levelCap                                         *int
	welcomeText, welcomeAs                                                                       *string

	envErrs map[string]error
}

// The rules' variables (beside rates.Env*).
const (
	envGlobalChatMinLevel  = "OPENSRO_GLOBAL_CHAT_MIN_LEVEL"
	envExchangeMinLevel    = "OPENSRO_EXCHANGE_MIN_LEVEL"
	envStallMinLevel       = "OPENSRO_STALL_MIN_LEVEL"
	envPartyMatchMinLevel  = "OPENSRO_PARTY_MATCH_MIN_LEVEL"
	envPartyCreateMinLevel = "OPENSRO_PARTY_CREATE_MIN_LEVEL"
	envGlobalChatDelay     = "OPENSRO_GLOBAL_CHAT_DELAY_SECONDS"
	envExchangeDelay       = "OPENSRO_EXCHANGE_DELAY_SECONDS"
	envStallDelay          = "OPENSRO_STALL_DELAY_SECONDS"
	envLogoutSeconds       = "OPENSRO_LOGOUT_SECONDS"
	envLogoutTradeSeconds  = "OPENSRO_LOGOUT_TRADE_SECONDS"
	envMaxPlus             = "OPENSRO_MAX_PLUS"
	envLevelCap            = "OPENSRO_LEVEL_CAP"
	envWelcomeText         = "OPENSRO_WELCOME_TEXT"
	envWelcomeAs           = "OPENSRO_WELCOME_AS"
)

// defineRuleFlags registers the rules' flags, each defaulting to its
// variable (or today's behaviour when unset). Call before flag.Parse.
func defineRuleFlags() *ruleFlags {
	f := &ruleFlags{envErrs: map[string]error{}}
	rate := func(name, env, what string) *string {
		return flag.String(name, os.Getenv(env), what+", a percentage: 100 is 1x, below 100 is 1x (the engine's floor), "+
			fmt.Sprintf("capped at %d (%gx; OURS, the engine's cap is lower) (env %s)", int(rates.MaxRatio*100), rates.MaxRatio, env))
	}
	f.exp = rate("exp-ratio", rates.EnvExp, "the EXP rate of a character not in a party (ExpRatio)")
	f.partyExp = rate("exp-ratio-party", rates.EnvPartyExp, "the EXP rate of a character in a party (ExpRatioParty)")
	f.sp = flag.String("sp-ratio", os.Getenv(rates.EnvSP), "the SP rate of a character not in a party, a percentage like -exp-ratio; "+
		"empty (the default) follows -exp-ratio, the engine's coupling (OURS; env "+rates.EnvSP+")")
	f.partySP = flag.String("sp-ratio-party", os.Getenv(rates.EnvPartySP), "the SP rate in a party; empty follows -exp-ratio-party (OURS; env "+rates.EnvPartySP+")")
	f.dropItem = rate("drop-item-ratio", rates.EnvDropItem, "the drop rate (DropItemRatio): it scales what monsters drop by their level")
	f.gold = rate("drop-gold-amount-coef", rates.EnvGold, "the gold a kill drops (DropGoldAmountCoef)")

	num := func(name, env string, def int, what string) *int {
		v, err := envInt(env, def)
		if err != nil {
			f.envErrs[env] = err
		}
		return flag.Int(name, v, what+" (env "+env+")")
	}
	f.globalChatMinLevel = num("global-chat-min-level", envGlobalChatMinLevel, 0,
		"the level a character needs to use the global chatting item; 0 none (OURS, default 0)")
	f.exchangeMinLevel = num("exchange-min-level", envExchangeMinLevel, 0,
		"the level both sides of an exchange need, the asker and the one asked; 0 none (OURS, default 0)")
	f.stallMinLevel = num("stall-min-level", envStallMinLevel, 0,
		"the level a character needs to open a stall; 0 none (OURS, default 0)")
	f.partyMatchMinLevel = num("party-match-min-level", envPartyMatchMinLevel, 0,
		"the level a character needs to register or join a party-matching entry; 0 none (OURS, default 0)")
	f.partyCreateMinLevel = num("party-create-min-level", envPartyCreateMinLevel, settings.DefaultPartyCreateMinLevel,
		"the level a character needs to form a party (READ default 5, the engine's CheckCanCreate)")
	f.globalChatDelay = num("global-chat-delay-seconds", envGlobalChatDelay, 0,
		"seconds between two global messages of one character; 0 none (OURS, default 0)")
	f.exchangeDelay = num("exchange-delay-seconds", envExchangeDelay, 0,
		"seconds between two exchange requests of one character; 0 none (OURS, default 0)")
	f.stallDelay = num("stall-delay-seconds", envStallDelay, 0,
		"seconds between two stalls opened by one character; 0 none (OURS, default 0)")
	f.logoutSeconds = num("logout-seconds", envLogoutSeconds, settings.DefaultLogoutSeconds,
		"the logout countdown in seconds, 0-255 (READ default 5)")
	f.logoutTradeSeconds = num("logout-trade-seconds", envLogoutTradeSeconds, settings.DefaultLogoutTradeSeconds,
		"the logout countdown with trade goods on the transport, 0-255 (READ default 60)")
	f.maxPlus = num("max-plus", envMaxPlus, settings.DefaultMaxPlus,
		"maximum base plus, 0-250 (default 250). Advanced elixirs add a separate bonus")
	f.levelCap = num("level-cap", envLevelCap, 0,
		"the level EXP stops at, the EXP held just below the next level as at the table's last; 0 is the table's own (OURS, default 0)")
	f.welcomeText = flag.String("welcome-text", os.Getenv(envWelcomeText),
		"a welcome shown to every character entering the world, {name} its name; empty none (OURS, round 906; env "+envWelcomeText+")")
	welcomeAs := os.Getenv(envWelcomeAs)
	if welcomeAs == "" {
		welcomeAs = settings.WelcomeAsNotice
	}
	f.welcomeAs = flag.String("welcome-as", welcomeAs,
		"how the welcome shows: notice (a notice line to that character, as a GM notice looks) or banner (the big centred notice) "+
			"(OURS, round 906; env "+envWelcomeAs+")")
	return f
}

// settingsFrom builds the registry's first snapshot from the parsed flags and
// the settings main already has.
func settingsFrom(f *ruleFlags, maxPlayers int, inspection bool, maxPerIP int) settings.Settings {
	s := settings.Default()
	s.Rates = rates.FromRaw(*f.exp, *f.partyExp, *f.sp, *f.partySP, *f.dropItem, *f.gold, os.Getenv(rates.EnvHwanGain))
	s.MaxPlayers = maxPlayers
	s.Inspection = inspection
	s.MaxUsersPerIP = maxPerIP
	s.GlobalChatMinLevel = *f.globalChatMinLevel
	s.ExchangeMinLevel = *f.exchangeMinLevel
	s.StallMinLevel = *f.stallMinLevel
	s.PartyMatchMinLevel = *f.partyMatchMinLevel
	s.PartyCreateMinLevel = *f.partyCreateMinLevel
	s.GlobalChatDelay = time.Duration(*f.globalChatDelay) * time.Second
	s.ExchangeDelay = time.Duration(*f.exchangeDelay) * time.Second
	s.StallDelay = time.Duration(*f.stallDelay) * time.Second
	s.LogoutSeconds = *f.logoutSeconds
	s.LogoutTradeSeconds = *f.logoutTradeSeconds
	s.MaxPlus = *f.maxPlus
	s.LevelCap = *f.levelCap
	s.WelcomeText = *f.welcomeText
	s.WelcomeAs = *f.welcomeAs
	return s
}

// applyRuleFlags fills the registry; a value out of its range stops the
// server with the reason, as the login rules do.
func applyRuleFlags(f *ruleFlags, maxPlayers int, inspection bool, maxPerIP int, logger *slog.Logger) {
	for env, err := range f.envErrs {
		logger.Warn(env+" is not a number; its default applies unless the flag is given", "err", err)
	}
	s := settingsFrom(f, maxPlayers, inspection, maxPerIP)
	if err := settings.Set(s); err != nil {
		logger.Error("server rules", "err", err)
		os.Exit(2)
	}
	if s.Rates != rates.Default() {
		r := s.Rates
		logger.Info("rates configured",
			"exp", r.Exp, "party_exp", r.PartyExp, "sp", r.SPFor(false), "party_sp", r.SPFor(true),
			"gold", r.Gold, "drop_item", r.DropItem, "hwan_gain", r.HwanGain)
	}
	d := settings.Default()
	d.Rates, d.MaxPlayers, d.Inspection, d.MaxUsersPerIP = s.Rates, s.MaxPlayers, s.Inspection, s.MaxUsersPerIP
	if s != d {
		logger.Info("server rules configured (round 904)",
			"global_chat_min_level", s.GlobalChatMinLevel, "exchange_min_level", s.ExchangeMinLevel,
			"stall_min_level", s.StallMinLevel, "party_match_min_level", s.PartyMatchMinLevel,
			"party_create_min_level", s.PartyCreateMinLevel, "global_chat_delay", s.GlobalChatDelay,
			"exchange_delay", s.ExchangeDelay, "stall_delay", s.StallDelay, "logout_seconds", s.LogoutSeconds,
			"logout_trade_seconds", s.LogoutTradeSeconds, "max_plus", s.MaxPlus, "level_cap", s.LevelCap,
			"welcome", s.WelcomeText != "", "welcome_as", s.WelcomeAs)
	}
}
