package main

import (
	"context"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/ctf"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// startCaptureTheFlag starts the event (round 1041) at times, with its prize.
func startCaptureTheFlag(ctx context.Context, times string, d session.CtfDeps, logger *slog.Logger) (err error) {
	if d.Times, err = ctf.ParseTimes(times); err != nil {
		return err
	}
	if lookup, ok := d.Items.(interface {
		GetItemByCode(ctx context.Context, code string) (*refdata.Item, error)
	}); ok {
		if it, err := lookup.GetItemByCode(ctx, session.CtfPrizeCode); err == nil && it != nil {
			d.PrizeID = it.ID
		}
	}
	if d.PrizeID == 0 {
		logger.Warn("capture the flag pays no prize: no item " + session.CtfPrizeCode)
	}
	d.Logger = logger
	return session.StartCaptureTheFlag(ctx, d)
}
