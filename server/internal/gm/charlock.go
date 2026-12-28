package gm

// The account PIN's operator commands (OURS, docs/protocol/pin.md): /unpin
// removes a PIN that the owner cannot enter, and /unlock lifts the lock a
// run of wrong entries raised while keeping the PIN. Both name the account
// by one of its characters or as @account, as /block does.

import (
	"context"
	"errors"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/charlock"
)

// unpin is /unpin <character|@account>: removes the account's PIN, its
// failure count, the lock and every remembered PC. OURS -- the PIN is
// OpenSRO's own feature and so is this command.
func (d *Deps) unpin(ctx context.Context, actor Actor, args []string) Result {
	const usage = "usage: /unpin <character|@account>"
	if len(args) != 1 {
		return refuse(usage)
	}
	if d.Locks == nil {
		return refuse("no account PIN store on this server")
	}
	t, errText := d.resolveAccount(ctx, args[0])
	if errText != "" {
		return refuse(errText)
	}
	if !d.pinTargetAllowed(actor, t) {
		return refuse("refusing to change another game master's PIN")
	}
	switch err := d.Locks.ClearPin(ctx, t.acc.ID); {
	case errors.Is(err, charlock.ErrNoPin):
		return refuse(t.String() + " has no PIN")
	case err != nil:
		return refuse("could not clear the PIN: " + err.Error())
	}
	return Result{Text: "cleared the PIN of " + t.String()}
}

// unlock is /unlock <character|@account>: clears the PIN's lock and failure
// count, keeping the PIN and the remembered PCs.
func (d *Deps) unlock(ctx context.Context, actor Actor, args []string) Result {
	const usage = "usage: /unlock <character|@account>"
	if len(args) != 1 {
		return refuse(usage)
	}
	if d.Locks == nil {
		return refuse("no account PIN store on this server")
	}
	t, errText := d.resolveAccount(ctx, args[0])
	if errText != "" {
		return refuse(errText)
	}
	if !d.pinTargetAllowed(actor, t) {
		return refuse("refusing to change another game master's PIN")
	}
	st, _, err := d.Locks.Query(ctx, t.acc.ID, "", false)
	if err != nil {
		return refuse("could not read the PIN: " + err.Error())
	}
	if !st.HasPin {
		return refuse(t.String() + " has no PIN")
	}
	if err := d.Locks.ClearLock(ctx, t.acc.ID); err != nil {
		return refuse("could not clear the PIN lock: " + err.Error())
	}
	return Result{Text: fmt.Sprintf("cleared the PIN lock of %s (the PIN is still set)", t.String())}
}

// pinTargetAllowed is the rule both PIN commands apply to their target: a
// game master's account is refused unless it is the caller's own, and with
// no GM gate to ask it refuses every account but the caller's own, so a
// server without the hook cannot lose a GM's PIN.
func (d *Deps) pinTargetAllowed(actor Actor, t target) bool {
	if t.acc.Username == actor.Account {
		return true
	}
	if d.IsGMAccount == nil {
		return false
	}
	return !d.IsGMAccount(t.acc.Username)
}
