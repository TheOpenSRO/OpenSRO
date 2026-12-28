package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
)

// runWriteBehind calls each flush every character.LiveHPFlush (round 1258:
// the hit points and the skills' last uses). stop ends that and flushes one
// last time; what it leaves unwritten is lost.
func runWriteBehind(logger *slog.Logger, flushes ...func(context.Context) error) (stop func()) {
	quit, done := make(chan struct{}), make(chan struct{})
	flushAll := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, flush := range flushes {
			if err := flush(ctx); err != nil {
				logger.Warn("write behind", "err", err)
			}
		}
	}
	go func() {
		defer close(done)
		t := time.NewTicker(character.LiveHPFlush)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				flushAll()
			}
		}
	}()
	return func() {
		close(quit)
		<-done
		flushAll()
	}
}
