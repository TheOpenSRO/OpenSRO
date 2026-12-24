package session

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

// Round 1071: a war outlives a restart of the server (docs/protocol/siege.md,
// "The battle record").

// fortressKeepEvery is how often a war's structures and hearts are stored
// while blows fall on them. OURS: the original stores each blow.
const fortressKeepEvery = 10 * time.Second

// keepWar stores what changed since the last time.
func (f *fortressField) keepWar(ctx context.Context, now time.Time) {
	f.mu.Lock()
	if len(f.battles) == 0 {
		f.kept, f.keptHeart, f.keptBuilt = nil, nil, nil
		f.mu.Unlock()
		return
	}
	if now.Sub(f.keptAt) < fortressKeepEvery {
		f.mu.Unlock()
		return
	}
	f.keptAt = now
	first := f.kept == nil
	if first {
		f.kept, f.keptHeart, f.keptBuilt = map[uint32]siege.Saved{}, map[int64]int64{}, map[int64][]siege.Built{}
	}
	var changed []siege.Saved
	for _, s := range f.structs {
		if s.Kind > siege.Position || f.battles[s.fortress] == nil {
			continue
		}
		v := s.saved()
		if f.kept[s.uid] != v {
			if !first {
				changed = append(changed, v)
			}
			f.kept[s.uid] = v
		}
	}
	hearts, built := map[int64][]siege.Damage{}, map[int64][]siege.Built{}
	for id, b := range f.battles {
		all := b.Heart()
		var sum int64
		for _, d := range all {
			sum += d.Sum
		}
		if f.keptHeart[id] != sum {
			f.keptHeart[id], hearts[id] = sum, all
		}
		if all := f.builtOn(id); !slices.Equal(all, f.keptBuilt[id]) {
			f.keptBuilt[id], built[id] = all, all
		}
	}
	f.mu.Unlock()
	for _, v := range changed {
		f.saveOne(ctx, v)
	}
	for id, all := range hearts {
		keepHeart(ctx, id, all)
	}
	if rt := fortressRT.Load(); rt != nil && rt.store != nil {
		for id, all := range built {
			if err := rt.store.SaveBuilt(ctx, id, all); err != nil {
				slog.Error("fortress: keeping what was built", "fortress", id, "err", err)
			}
		}
	}
}

func keepHeart(ctx context.Context, fortress int64, all []siege.Damage) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	if err := rt.store.SaveHeart(ctx, fortress, all); err != nil {
		slog.Error("fortress: keeping the heart's damage", "fortress", fortress, "err", err)
	}
}

func forgetWar(ctx context.Context) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	if err := rt.store.ClearBattles(ctx); err != nil {
		slog.Error("fortress: forgetting the war", "err", err)
	}
}

// settleMissedWar gives a fortress to who held it when the server went down
// before its war's end. OURS: without the war's reward.
func settleMissedWar(ctx context.Context) {
	rt := fortressRT.Load()
	if rt == nil {
		return
	}
	all, err := rt.store.List(ctx)
	if err != nil {
		slog.Error("fortress: reading the owners", "err", err)
		return
	}
	for _, fort := range all {
		if fort.TempGuildID == 0 {
			continue
		}
		if err := rt.store.SetOwner(ctx, fort.ID, fort.TempGuildID); err != nil {
			slog.Error("fortress: storing the owner", "fortress", fort.ID, "owner", fort.TempGuildID, "err", err)
			continue
		}
		if fort.GuildID != 0 && fort.GuildID != fort.TempGuildID {
			dropFortressPositions(ctx, fort.GuildID)
		}
		slog.Info("fortress: a war ended while the server was down", "fortress", fort.ID, "owner", fort.TempGuildID)
	}
	forgetWar(ctx)
}
