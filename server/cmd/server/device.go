package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// The device id's rules (round 905, OURS throughout --
// docs/protocol/device_id.md). Kept out of main's long flag block, as the
// account PIN's are (charlock.go), so lanes touching main.go meet on a few
// lines only. Both default to today's behaviour: no per-device limit, and a
// client that sends no device id is let in.

var maxAccountsPerDeviceEnv, maxAccountsPerDeviceEnvErr = envInt("OPENSRO_MAX_ACCOUNTS_PER_DEVICE", 0)

var maxAccountsPerDevice = flag.Int("max-accounts-per-device", maxAccountsPerDeviceEnv,
	"accounts that may be logged in from one device id at once; past it the login is refused with the "+
		"per-address message ([2,8]) and the connection closed. 0 is no limit (env OPENSRO_MAX_ACCOUNTS_PER_DEVICE; "+
		"default 0). The id is what the client says: a modified client can send any. A client that sends none is never counted")

var requireDeviceEnv, requireDeviceEnvErr = envBool("OPENSRO_REQUIRE_DEVICE_ID")

var requireDevice = flag.Bool("require-device-id", requireDeviceEnv,
	"refuse a login whose client sent no device id: clients older than round 905 and the original client on the "+
		"retail listener ([2,6], closed). Default OFF: such a client is an unknown device and let in "+
		"(env OPENSRO_REQUIRE_DEVICE_ID)")

// applyDeviceRules checks the device flags and puts them in rules. A bad
// value stops the server, as the other login settings do.
func applyDeviceRules(rules *session.LoginRules, logger *slog.Logger) error {
	if maxAccountsPerDeviceEnvErr != nil {
		logger.Warn("OPENSRO_MAX_ACCOUNTS_PER_DEVICE is not a number; its default applies unless the flag is given", "err", maxAccountsPerDeviceEnvErr)
	}
	if requireDeviceEnvErr != nil {
		logger.Warn("OPENSRO_REQUIRE_DEVICE_ID is not a boolean; a device id is optional unless -require-device-id is given", "err", requireDeviceEnvErr)
	}
	if *maxAccountsPerDevice < 0 {
		return fmt.Errorf("-max-accounts-per-device %d: want 0 or more", *maxAccountsPerDevice)
	}
	rules.MaxPerDevice = *maxAccountsPerDevice
	rules.RequireDevice = *requireDevice
	return nil
}

// deviceBans opens the device ban list beside the accounts -- the accounts'
// own database when they are on one, memory otherwise. The process exits
// when the database cannot be prepared.
func deviceBans(accounts account.Store, rules session.LoginRules, logger *slog.Logger) device.Store {
	var store device.Store
	where := "memory"
	if t, ok := accounts.(txn.TxDBer); ok && t.TxDB() != nil {
		s, err := device.NewSQLStore(t.TxDB())
		if err != nil {
			logger.Error("opening the device ban list", "err", err)
			os.Exit(1)
		}
		store, where = s, "database"
	} else {
		store = device.NewMemStore()
	}
	logger.Info("device ids (round 905)", "max_accounts_per_device", rules.MaxPerDevice,
		"require_device_id", rules.RequireDevice, "bans", where)
	return store
}
