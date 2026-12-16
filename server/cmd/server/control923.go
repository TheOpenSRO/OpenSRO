package main

// Round 923 (OURS): the control API's read routes (internal/control
// reads.go, docs/CONTROL_API.md "Reads") over the server's own stores, and
// the switch that turns an optional route group off
// (-control-disabled-routes, the registry's control_disabled_routes).

import (
	"context"
	"flag"
	"log/slog"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guildstorage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/magicopt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

var controlDisabledRoutes = flag.String("control-disabled-routes", os.Getenv("OPENSRO_CONTROL_DISABLED_ROUTES"),
	"the control API's optional route groups to turn off, comma-separated names as GET /v1/capabilities lists them "+
		"(e.g. characters.read,storage.read): their routes answer 403 and the capabilities say false. Changeable live as "+
		"the setting control_disabled_routes (env OPENSRO_CONTROL_DISABLED_ROUTES; default none). An unknown name stops the server")

// applyControlRoutes puts -control-disabled-routes in the settings
// registry, before the control state file's overrides; an unknown group
// stops the server.
func applyControlRoutes(logger *slog.Logger) {
	s, err := settings.Update(func(s *settings.Settings) {
		s.ControlDisabledRoutes = settings.ParseRouteList(*controlDisabledRoutes)
	})
	if err != nil {
		logger.Error("-control-disabled-routes", "err", err)
		os.Exit(2)
	}
	if s.ControlDisabledRoutes.Len() > 0 {
		logger.Info("control API route groups turned off (round 923)", "groups", s.ControlDisabledRoutes.String())
	}
}

// controlReads are the read routes' stores, set by main before
// startControl (nil: the read routes answer 503 and the capabilities say
// false).
var controlReads *control.Reads

// readStores are the stores the reads come from, as main holds them.
type readStores struct {
	chars                                        character.Store
	accounts                                     account.Store
	storageGold                                  account.StorageGoldStore
	chestSizes                                   account.ChestSizeStore
	bag, avatars, warehouse, cosBags, guildChest inventory.Store
	eq                                           equipment.Store
	cos                                          cos.Store
	skills                                       skill.Store
	jobs                                         jobs.Store
	guilds                                       guild.Store
	guildGold                                    guildstorage.GoldStore
	items                                        refItemStore
	magicOptions                                 *magicopt.Table
	hub                                          *world.Hub
}

// peeker is a container's read-only listing, nil when it has none (or no
// container).
func peeker(st inventory.Store) inventory.Peeker {
	p, _ := st.(inventory.Peeker)
	return p
}

// buildControlReads wires control.Reads to the server's stores; a store
// without the read a group needs leaves that group off.
func buildControlReads(st readStores, logger *slog.Logger) *control.Reads {
	r := &control.Reads{
		StorageGold: st.storageGold, ChestSizes: st.chestSizes,
		Bag: peeker(st.bag), Avatars: peeker(st.avatars), Warehouse: peeker(st.warehouse), COSBags: peeker(st.cosBags),
		GuildChest: peeker(st.guildChest), MagicOptions: st.magicOptions,
		Live: session.ControlLive(st.hub),
	}
	if st.eq != nil {
		r.Equipment = st.eq
	}
	if st.cos != nil {
		r.COS = st.cos
	}
	if st.skills != nil {
		r.SkillPoints = st.skills
	}
	if st.jobs != nil {
		r.Jobs = st.jobs
	}
	if st.guildGold != nil {
		r.GuildGold = st.guildGold
	}
	if st.items != nil {
		r.Items = st.items
	}
	r.Characters, _ = st.chars.(control.CharacterReader)
	r.Accounts, _ = st.accounts.(account.AccountLookup)
	r.Silk, _ = st.accounts.(account.SilkPeeker)
	r.Guilds, _ = st.guilds.(control.GuildReader)
	// Round 931: the title and the PK record are the character store's; a
	// buff's code is the skill table's.
	r.Titles, _ = st.chars.(control.TitleReader)
	r.PK, _ = st.chars.(control.PKReader)
	if st.items != nil {
		r.Skills = st.items
	}
	// The in-memory character store has no accounts table to search: it is
	// given the account store's names.
	if mem, ok := st.chars.(*character.MemStore); ok && r.Accounts != nil {
		lookup := r.Accounts
		mem.SetAccountNames(func(id int64) string {
			if a, err := lookup.AccountByID(context.Background(), id); err == nil {
				return a.Username
			}
			return ""
		})
	}
	var missing []string
	for name, ok := range map[string]bool{"characters": r.Characters != nil, "accounts": r.Accounts != nil, "bag": r.Bag != nil,
		"warehouse": r.Warehouse != nil, "guilds": r.Guilds != nil} {
		if !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		logger.Warn("control API reads: stores without the read their routes need; those groups are off", "stores", missing)
	}
	return r
}
