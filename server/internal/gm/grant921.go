package gm

// Round 921 (OURS): the control API's silk grant (POST /v1/silk,
// docs/CONTROL_API.md) -- /silk's change, for any account, online or not.
// The balances are the account's (account.SilkStore), so an offline account
// is changed the same way; the session layer tells an online one (0x3154,
// then 0x3153, as /silk does).

import (
	"context"
	"errors"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// MaxSilkGrant bounds one grant's amount either way (OURS).
const MaxSilkGrant = 1_000_000

// APISilkKinds are the API's names for the three balances (account.Silk,
// docs/protocol/item_mall_wire.md section 2.1, READ): "silk" is own silk,
// "gift" gift silk, "point" the silk points (the shard's Mileage). Each
// carries 0x3154's cash type (0 own, 1 gift, 2 point; s:0x4f0750).
var APISilkKinds = map[string]struct {
	Kind account.SilkKind
	Cash byte
}{
	"silk": {account.SilkOwn, 0}, "gift": {account.SilkGift, 1}, "point": {account.SilkPoint, 2},
}

// SilkGrant is a grant's outcome.
type SilkGrant struct {
	AccountID int64
	Account   string
	// Character is the character the grant named, "" when it named the
	// account.
	Character string
	// After are the balances after the grant (now, for a Duplicate).
	After account.Silk
	// Change is what moved, for the client's 0x3154; nil when nothing did
	// (a subtraction from 0, or a Duplicate).
	Change *SilkChange
	// Duplicate is a grant whose claim key the ledger already held: it was
	// applied before, and nothing changed now.
	Duplicate bool
}

// Delta is the signed change: Offset, negative for a subtraction.
func (c SilkChange) Delta() int64 {
	if c.Reason == silkReasonSub {
		return -c.Offset
	}
	return c.Offset
}

// Balance is the balance of kind in s.
func Balance(s account.Silk, kind account.SilkKind) int64 { return balanceOf(s, kind) }

// Refusals GrantSilk answers besides the store's.
var (
	// ErrNoSuchTarget: no account or character of that name.
	ErrNoSuchTarget = errors.New("gm: no such account or character")
	// ErrNoStore: this server has no silk or account store.
	ErrNoStore = errors.New("gm: no silk or account store")
)

// GrantSilk moves one balance of an account by amount (negative takes away,
// never below 0): the account named by its user name (account) or by one of
// its characters (character), exactly one of them. claim, when not empty,
// is an idempotency key (txn.Claim) written in the same transaction, so a
// second grant with the same key changes nothing and comes back as a
// Duplicate. A refusal that names no such target wraps ErrNoSuchTarget.
func (d *Deps) GrantSilk(ctx context.Context, accountName, characterName string, kind account.SilkKind, cash byte,
	amount int64, claim string) (SilkGrant, error) {
	var g SilkGrant
	if d.Silk == nil || d.AccountLookup == nil {
		return g, ErrNoStore
	}
	var acc *account.Account
	if characterName != "" {
		owners, ok := d.Chars.(character.OwnerStore)
		if !ok {
			return g, ErrNoStore
		}
		c, err := owners.ByName(ctx, characterName)
		if errors.Is(err, character.ErrNotFound) {
			return g, errors.Join(ErrNoSuchTarget, errors.New("no character named "+characterName))
		}
		if err != nil {
			return g, err
		}
		g.Character = c.Name
		if acc, err = d.AccountLookup.AccountByID(ctx, c.AccountID); err != nil {
			return g, err
		}
	} else {
		var err error
		acc, err = d.AccountLookup.AccountByName(ctx, strings.TrimSpace(accountName))
		if errors.Is(err, account.ErrNoSuchAccount) {
			return g, errors.Join(ErrNoSuchTarget, errors.New("no account named "+accountName))
		}
		if err != nil {
			return g, err
		}
	}
	g.AccountID, g.Account = acc.ID, acc.Username
	var before, after account.Silk
	err := txn.For(d.Silk).Run(ctx, func(ctx context.Context) error {
		if claim != "" {
			if err := txn.Claim(ctx, claim); err != nil {
				return err
			}
		}
		var err error
		if before, err = d.Silk.Silk(ctx, acc.ID); err != nil {
			return err
		}
		after, err = d.Silk.AddSilk(ctx, acc.ID, kind, amount)
		return err
	})
	if err != nil && claim != "" && !errors.Is(err, txn.ErrAlreadyApplied) {
		// An error after the commit (its acknowledgement lost): the ledger
		// says whether the grant stands.
		if ok, aerr := txn.For(d.Silk).Applied(ctx, claim); aerr == nil && ok {
			err = nil
		}
	}
	if errors.Is(err, txn.ErrAlreadyApplied) {
		now, rerr := d.Silk.Silk(ctx, acc.ID)
		if rerr != nil {
			return g, rerr
		}
		g.After, g.Duplicate = now, true
		return g, nil
	}
	if err != nil {
		return g, err
	}
	g.After = after
	moved := balanceOf(after, kind) - balanceOf(before, kind)
	if moved != 0 {
		reason := silkReasonAdd
		if moved < 0 {
			reason, moved = silkReasonSub, -moved
		}
		g.Change = &SilkChange{Reason: reason, CashType: cash, Offset: moved, After: after}
	}
	return g, nil
}
