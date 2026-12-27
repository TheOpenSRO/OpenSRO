package main

// The live control API (round 906, OURS -- internal/control,
// docs/CONTROL_API.md): its flags, kept out of main's long flag block as the
// device id's are (device.go), and its start. Off by default: with no
// -control-addr nothing listens. The schedule of notices it edits runs
// whenever the API or a state file is set.

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/announce"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// startedAt is the process's start, for /v1/status's uptime.
var startedAt = time.Now()

var controlAddr = flag.String("control-addr", os.Getenv("OPENSRO_CONTROL_ADDR"),
	"serve the live control API (docs/CONTROL_API.md) on this host:port, e.g. 127.0.0.1:9470 (env OPENSRO_CONTROL_ADDR). "+
		"Empty (the default) is off. A non-loopback address is refused unless -control-allow-remote is set: the API has no TLS")

var controlAllowRemoteEnv, controlAllowRemoteEnvErr = envBool("OPENSRO_CONTROL_ALLOW_REMOTE")

var controlAllowRemote = flag.Bool("control-allow-remote", controlAllowRemoteEnv,
	"let -control-addr be a non-loopback address (env OPENSRO_CONTROL_ALLOW_REMOTE). Default off; put your own TLS and firewall in front")

var controlTokenFile = flag.String("control-token-file", os.Getenv("OPENSRO_CONTROL_TOKEN_FILE"),
	"the control API's bearer tokens, one \"name:secret\" (or a bare secret) per line, at least 16 characters each; "+
		"required with -control-addr (env OPENSRO_CONTROL_TOKEN_FILE). Keep it mode 0600")

var controlStateFile = flag.String("control-state-file", os.Getenv("OPENSRO_CONTROL_STATE_FILE"),
	"keep the control API's setting overrides and notice schedule in this JSON file, written atomically, and apply them at boot "+
		"over the flags (env OPENSRO_CONTROL_STATE_FILE). Empty (the default): changes last until the server stops")

var controlEventsSizeEnv, controlEventsSizeEnvErr = envInt("OPENSRO_CONTROL_EVENTS_SIZE", events.DefaultCapacity)

var controlEventsSize = flag.Int("control-events-size", controlEventsSizeEnv,
	fmt.Sprintf("how many of the newest events GET /v1/events keeps in memory (round 908; env OPENSRO_CONTROL_EVENTS_SIZE), 1..%d",
		events.MaxCapacity))

var eventsPlusMinEnv, eventsPlusMinEnvErr = envInt("OPENSRO_EVENTS_PLUS_MIN", session.DefaultEventsPlusMin)

var eventsPlusMin = flag.Int("events-plus-min", eventsPlusMinEnv,
	fmt.Sprintf("the event feed's plus_reached is published for a successful reinforce to this plus or higher "+
		"(round 921; env OPENSRO_EVENTS_PLUS_MIN), 1..%d", settings.DefaultMaxPlus))

// controlTokens checks the control flags right after the flags are parsed: a
// bad address, a missing or bad token file stop the server before anything
// loads. nil tokens: the API is off.
func controlTokens(logger *slog.Logger) ([]control.Token, error) {
	if controlAllowRemoteEnvErr != nil {
		logger.Warn("OPENSRO_CONTROL_ALLOW_REMOTE is not a boolean; loopback only unless -control-allow-remote is given",
			"err", controlAllowRemoteEnvErr)
	}
	// Round 908: the event feed's size, checked whether the API is on or
	// not (the feed fills either way; the API reads it).
	if controlEventsSizeEnvErr != nil {
		return nil, fmt.Errorf("OPENSRO_CONTROL_EVENTS_SIZE: %v", controlEventsSizeEnvErr)
	}
	if *controlEventsSize < 1 || *controlEventsSize > events.MaxCapacity {
		return nil, fmt.Errorf("-control-events-size %d: want 1..%d", *controlEventsSize, events.MaxCapacity)
	}
	events.Default.Resize(*controlEventsSize)
	// Round 921: plus_reached's threshold, checked with the feed's size.
	if eventsPlusMinEnvErr != nil {
		return nil, fmt.Errorf("OPENSRO_EVENTS_PLUS_MIN: %v", eventsPlusMinEnvErr)
	}
	if *eventsPlusMin < 1 || *eventsPlusMin > settings.DefaultMaxPlus {
		return nil, fmt.Errorf("-events-plus-min %d: want 1..%d", *eventsPlusMin, settings.DefaultMaxPlus)
	}
	session.SetEventsPlusMin(*eventsPlusMin)
	if *controlAddr == "" {
		if *controlTokenFile != "" {
			logger.Info("-control-token-file is set but -control-addr is not: the control API is off")
		}
		return nil, nil
	}
	if err := control.CheckAddr(*controlAddr, *controlAllowRemote); err != nil {
		return nil, err
	}
	tokens, open, err := control.LoadTokens(*controlTokenFile)
	if err != nil {
		return nil, err
	}
	if open {
		logger.Warn("the control API's token file can be read by other users; chmod 600 it", "file", *controlTokenFile)
	}
	if *controlAllowRemote {
		logger.Warn("the control API may listen on a non-loopback address (-control-allow-remote): it has no TLS of its own",
			"addr", *controlAddr)
	}
	return tokens, nil
}

// openControlState applies the state file's overrides over the registry the
// flags filled; a bad file stops the server.
func openControlState(logger *slog.Logger) *control.State {
	st, err := control.OpenState(*controlStateFile)
	if err != nil {
		logger.Error("control state file (-control-state-file)", "err", err)
		os.Exit(2)
	}
	if names := st.Overrides(); len(names) > 0 {
		logger.Info("settings overridden by the control state file", "file", st.Path(), "names", names)
	}
	return st
}

// startControl runs the notice schedule and, with tokens, the API. The GM
// deps are the console's, filled by GMCommandHandler before this runs.
func startControl(ctx context.Context, tokens []control.Token, st *control.State, gmDeps *gm.Deps, hub *world.Hub,
	online *session.OnlineAccounts, bots *session.BotSessions, serverName string, logger *slog.Logger) error {
	if tokens == nil && st.Path() == "" {
		return nil
	}
	sched := announce.New(func(text string) int { return session.BroadcastNotice(hub, text) }, nil)
	sched.OnFire(func(e announce.Entry, reached int) {
		logger.Info("scheduled notice sent (control API schedule)", "id", e.ID, "reached", reached, "every_minutes", e.EveryMinutes)
	})
	if err := st.AttachSchedule(sched); err != nil {
		logger.Warn("control state file: schedule entries skipped", "err", err)
	}
	go sched.Run(ctx)
	if tokens == nil {
		logger.Info("notice schedule on (control state file); the control API is off", "entries", len(sched.Entries()))
		return nil
	}
	srv, err := control.New(control.Config{Addr: *controlAddr, Tokens: tokens, Logger: logger}, control.Deps{
		GM: gmDeps, Version: version, Started: startedAt,
		Counts:        func() (int, int) { return session.ControlCounts(hub, online) },
		Players:       func() []control.Player { return session.ControlPlayers(hub, online) },
		BotsOnline:    bots.Count,
		Broadcast:     func(text string) int { return session.BroadcastNotice(hub, text) },
		OnlineDevices: online.DevicesWithPrefix,
		DeviceOwner:   session.ControlDeviceOwner(hub, online),
		Schedule:      sched,
		Events:        events.Default,
		// Round 921: the grants (internal/control/grants921.go).
		Message:     session.ControlMessage(hub),
		SilkChanged: session.ControlSilkChanged(hub, online),
		GiveItem:    session.ControlGiveItem(hub, gmDeps.Inv, gmDeps.Items),
		// Round 923: the read routes (internal/control/reads.go).
		Reads: controlReads,
		// Round 924: the write routes (internal/control/writes924.go).
		Writes: controlWrites,
		// Round 936: the region reads (internal/control/regions936.go).
		Regions: session.ControlRegions(hub),
		// Round 949: the UI hook (internal/control/ui949.go).
		UI: session.ControlUI(hub, gmDeps),
	}, st)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", *controlAddr)
	if err != nil {
		return fmt.Errorf("listening on -control-addr: %w", err)
	}
	go func() {
		if err := srv.ServeListener(ctx, ln); err != nil {
			logger.Error("control API listener exited", "addr", *controlAddr, "err", err)
			os.Exit(1)
		}
	}()
	return nil
}
