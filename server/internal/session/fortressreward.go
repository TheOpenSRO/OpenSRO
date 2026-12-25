package session

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/mana"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// What a fortress war pays its holder at the end (round 1061,
// docs/protocol/siege.md "Rewards").

// FortressDeps is what the war needs of the server.
type FortressDeps struct {
	Regen RegenDeps
	Bag   inventory.Store
	Items ItemLookup
}

// fortressPay is them, for what is paid during a war.
var fortressPay atomic.Pointer[FortressDeps]

// The reward types (READ s:0x626bd0).
const (
	fortressRewardItem = 1
	fortressRewardExp  = 5
)

// payFortressRewards pays guildID, which holds fortress at the war's end: the
// item to its master, wherever in the game they are, and the experience to
// everybody of the guild, or of its union, on the fortress's ground.
func payFortressRewards(ctx context.Context, d FortressDeps, fortress, guildID int64) {
	f, rt, box := fortressStanding.Load(), fortressRT.Load(), guildPlateStore.Load()
	if f == nil || rt == nil || box == nil || guildID == 0 {
		return
	}
	g, err := box.s.Get(ctx, guildID)
	if err != nil || g == nil {
		slog.Error("fortress: no guild to reward", "fortress", fortress, "guild_id", guildID, "err", err)
		return
	}
	paid := false
	for _, r := range f.rewards {
		if r.Fortress != fortress {
			continue
		}
		switch r.Type {
		case fortressRewardItem:
			f.rewardMaster(ctx, d, g.LeaderID, r.Value, r.Count)
		case fortressRewardExp:
			for _, e := range f.holdersOn(ctx, fortress, guildID) {
				c, err := rt.chars.GetByID(ctx, e.CharacterID)
				if err != nil || !levelTable.Loaded() {
					continue
				}
				if unit, ok := levelTable.ExpUnit(c.Level); ok {
					grantExp(ctx, f.hub, rt.chars, d.Regen.Mana, e, r.Value*unit)
				}
			}
		default:
			slog.Error("fortress: unknown reward", "fortress", fortress, "type", r.Type)
			continue
		}
		paid = true
	}
	if !paid {
		return
	}
	for _, e := range f.holdersOn(ctx, fortress, guildID) {
		sendStall(e.Session, siege.OpInfo, []byte{siege.InfoRewarded})
	}
}

// holdersOn is everybody of guildID, or of its union, on fortress's ground.
func (f *fortressField) holdersOn(ctx context.Context, fortress, guildID int64) []world.Entity {
	var out []world.Entity
	for _, e := range f.hub.AllEntities() {
		if e.Session == nil || f.fortressAt(e.Zone, e.Pos) != fortress {
			continue
		}
		if g := guildOfCharacter(ctx, e.CharacterID); g != nil && (g.ID == guildID || guildsAllied(guildID, g.ID)) {
			out = append(out, e)
		}
	}
	return out
}

// rewardMaster puts the item in the master's bag. One who is away gets none
// (READ s:0x626bd0).
func (f *fortressField) rewardMaster(ctx context.Context, d FortressDeps, master, item int64, count int) {
	for _, e := range localEveryone() {
		if e.CharacterID != master || e.Session == nil || d.Bag == nil {
			continue
		}
		if err := d.Bag.AddItem(ctx, master, item, max(count, 1)); err != nil {
			slog.Info("fortress: the reward found no room", "character_id", master, "item_id", item, "err", err)
			sendStall(e.Session, siege.OpInfo, []byte{siege.InfoRewardLost, 0})
			return
		}
		if slots, err := d.Bag.List(ctx, master); err == nil {
			sendToPeer(e.Session, bagListPacket(ctx, d.Bag, master, slots, d.Items))
		}
		slog.Info("fortress: reward", "character_id", master, "item_id", item, "count", count)
		return
	}
	slog.Info("fortress: the master is away, no reward", "character_id", master, "item_id", item)
}

// grantExp is GObjPC_GainExpAndLevel (vtable 0x170) for exp: the level-ups it
// makes and the 0x3056 notice, as a quest's reward pays it (quest.go
// payExp).
func grantExp(ctx context.Context, hub *world.Hub, chars character.Store, mp *mana.Tracker, e world.Entity, exp int64) {
	if levelTable == nil || !levelTable.Loaded() || chars == nil || exp <= 0 {
		return
	}
	id := e.CharacterID
	unlock := character.LockLeveling(id)
	char, err := chars.GetByID(ctx, id)
	if err != nil {
		unlock()
		return
	}
	newLevel, newExp, gained := advanceExp(char.Level, char.Exp, exp)
	// Round 874: a level's points, Str and Int are paid above the max level
	// only (GObjPC_SetLevel s:0x4e4d90), so a level a death took pays nothing
	// when it comes back.
	paid := character.LevelsRewarded(char.Level, newLevel, char.HighestLevel())
	newStatPoints := char.StatPoints + paid*leveldata.StatPointsPerLevel
	newStr := char.Str + paid*character.StatGrowthPerLevel
	newInt := char.Int + paid*character.StatGrowthPerLevel
	if err := chars.SetLeveling(ctx, id, newLevel, newExp, newStatPoints, newStr, newInt); err != nil {
		unlock()
		slog.Warn("paying experience failed", "character_id", id, "err", err)
		return
	}
	var lu *LevelUp
	if gained > 0 {
		hub.SetLevel(id, newLevel)
		chars.ResetHP(ctx, id)
		if mp != nil {
			mp.Refill(id, character.MaxMPWith(newInt, newLevel, character.BonusOf(id)))
		}
		lu = &LevelUp{NewLevel: int32(newLevel), StatPoints: int32(newStatPoints), From: int32(char.Level)}
	}
	unlock()
	g := charmsg.ExpGain{Exp: exp}
	if lu != nil {
		announceLevelUp(hub, id, lu, chars)
		sendStall(e.Session, OpLevelUp, lu.Encode())
		g.LevelUp = true
		g.StatPoints = uint16(lu.StatPoints)
	}
	sendExpGainTo(e.Session, g)
}
