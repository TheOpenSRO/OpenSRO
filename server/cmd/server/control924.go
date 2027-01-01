package main

// Round 924 (OURS): the control API's write routes (internal/control
// writes924.go, docs/CONTROL_API.md "Writes") over the running game
// (session.ControlWrites), and the switch that turns on the groups that are
// off by default (-control-enabled-routes, the registry's
// control_enabled_routes).

import (
	"flag"
	"log/slog"
	"os"

	"github.com/TrueSRO/TrueSRO/server/internal/account"
	"github.com/TrueSRO/TrueSRO/server/internal/control"
	"github.com/TrueSRO/TrueSRO/server/internal/gm"
	"github.com/TrueSRO/TrueSRO/server/internal/guild"
	"github.com/TrueSRO/TrueSRO/server/internal/guildstorage"
	"github.com/TrueSRO/TrueSRO/server/internal/inventory"
	"github.com/TrueSRO/TrueSRO/server/internal/session"
	"github.com/TrueSRO/TrueSRO/server/internal/settings"
	"github.com/TrueSRO/TrueSRO/server/internal/trade"
	"github.com/TrueSRO/TrueSRO/server/internal/world"
)

var controlEnabledRoutes = flag.String("control-enabled-routes", os.Getenv("TRUESRO_CONTROL_ENABLED_ROUTES"),
	"the control API's off-by-default route groups to turn on, comma-separated names as GET /v1/capabilities lists them "+
		"(items.take, guilds.manage, unions.manage): taking items and gold, kicking a member, changing a master, disbanding a "+
		"guild, and the union's. Changeable live as the setting control_enabled_routes (env TRUESRO_CONTROL_ENABLED_ROUTES; "+
		"default none). -control-disabled-routes wins. An unknown name stops the server")

// applyControlEnabledRoutes puts -control-enabled-routes in the settings
// registry, before the control state file's overrides; an unknown group
// stops the server.
func applyControlEnabledRoutes(logger *slog.Logger) {
	s, err := settings.Update(func(s *settings.Settings) {
		s.ControlEnabledRoutes = settings.ParseRouteList(*controlEnabledRoutes)
	})
	if err != nil {
		logger.Error("-control-enabled-routes", "err", err)
		os.Exit(2)
	}
	if s.ControlEnabledRoutes.Len() > 0 {
		logger.Info("control API route groups turned on (round 924)", "groups", s.ControlEnabledRoutes.String())
	}
}

// controlWrites are the write routes' hooks, set by main before
// startControl (nil: the write routes answer 503 and the capabilities say
// false).
var controlWrites *control.Writes

// writeStores are what the writes change, as main holds them.
type writeStores struct {
	gm          *gm.Deps
	hub         *world.Hub
	online      *session.OnlineAccounts
	trades      *trade.Hub
	warehouse   inventory.Store
	storageGold account.StorageGoldStore
	chestSizes  account.ChestSizeStore
	guildChest  inventory.Store
	guildGold   guildstorage.GoldStore
	guilds      guild.Store
}

// buildControlWrites wires control.Writes to the running game.
func buildControlWrites(st writeStores) *control.Writes {
	return session.ControlWrites(session.ControlWriteDeps{Hub: st.hub, Online: st.online, GM: st.gm, Trades: st.trades,
		Warehouse: st.warehouse, StorageGold: st.storageGold, ChestSizes: st.chestSizes,
		GuildChest: st.guildChest, GuildGold: st.guildGold, Guilds: st.guilds})
}
