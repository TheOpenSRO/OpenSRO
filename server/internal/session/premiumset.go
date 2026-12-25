package session

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skilljob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1100: a premium comes and goes as one.
//
// A premium scroll (a 3/3/13/14 composite) starts up to four kinds of timed
// job: the Gold Time (UIU1, type 3), its skill's buff (USU1, type 0), the
// daily scrolls (UIL1) and the stall and quest grants (BFI1, UQL1, type 5).
// READ, SR_GameServer.exe: the jobs do not know of each other. They go
// together because all of them run by the clock for the same period, and
// because a player has no way to end one early:
//
//   - The client ignores a right click on a buff whose skill has 'nbuf' and
//     no 'lnks' (c:0x800954..0x800964), and the premium's skill has 'nbuf'.
//   - The buff's job ends by the clock: the USU1 branch passes the end's
//     __time32 and 1 for the job's Data2 (s:0x49f82e), and
//     CTJ_SkillKeeper's Tick (s:0x6511d0, its +0x78 getter) then compares
//     the clock with the end. An item's own bound skill passes 0, whose time
//     is the seconds spent in the world (round 893, MEASURED).
//
// OURS: what ends a premium early, the Premium Remover and the control API.
// Either ends all of it, since any part left refuses the next premium
// (0x1894).

// premiumParts are a character's running jobs of one premium, or of every one.
type premiumParts struct {
	buffs  []buff.Record
	jobs   []int64 // the skills with a kept job
	grants []int64 // the UIL1 fills' item ids
	extras []compositeExtra
	gold   int64 // the Gold Time's item id, 0 for none
}

func (p premiumParts) any() bool {
	return len(p.buffs) > 0 || len(p.jobs) > 0 || len(p.grants) > 0 || len(p.extras) > 0 || p.gold != 0
}

// premiumItems is the item table the timed jobs' owners were wired with.
func premiumItems() ItemLookup {
	if k := compositeKeeperNow(); k != nil {
		k.mu.Lock()
		items := k.items
		k.mu.Unlock()
		if items != nil {
			return items
		}
	}
	if d := goldTimeDepsNow(); d != nil {
		return d.items
	}
	return nil
}

// isPremiumSkill reports a premium's buff by its skill's code.
func isPremiumSkill(ctx context.Context, refs SkillRefStore, skillID int64) bool {
	if refs == nil {
		return false
	}
	ref, err := refs.GetSkill(ctx, skillID)
	return err == nil && ref != nil && strings.HasPrefix(strings.ToUpper(ref.BasicCode), premiumBuffPrefix)
}

// skillRefsNow is the skill table the item skill jobs are restored through.
func skillRefsNow() SkillRefStore {
	if h := skillJobRefs.Load(); h != nil {
		return h.r
	}
	return nil
}

// premiumScroll reads a composite as a premium: whether it starts a premium's
// buff or a Gold Time, and the Gold Time's item id (0 for none).
func premiumScroll(ctx context.Context, items ItemLookup, itemID int64) (premium bool, gold int64) {
	if items == nil || itemID == 0 {
		return false, 0
	}
	it, err := items.GetItem(ctx, itemID)
	if err != nil || it == nil || !isCompositeScroll(it) {
		return false, 0
	}
	entries, err := parseCompositeDesc(compositeDescOf(it))
	if err != nil {
		return false, 0
	}
	byCode, _ := items.(itemByCode)
	for _, e := range entries {
		switch e.fourCC {
		case "USU1":
			premium = premium || strings.HasPrefix(strings.ToUpper(e.code), premiumBuffPrefix)
		case "UIU1":
			if byCode == nil {
				continue
			}
			if part, err := byCode.GetItemByCode(ctx, e.code); err == nil && isPremiumTime(part) {
				premium, gold = true, part.ID
			}
		}
	}
	return premium, gold
}

// premiumOf collects characterID's running premium: every part of any
// premium for scroll 0, else the parts that scroll started.
func premiumOf(ctx context.Context, items ItemLookup, refs SkillRefStore, keeper *CompositeKeeper, characterID, scroll int64, now time.Time) premiumParts {
	var p premiumParts
	from := map[int64]int64{} // skill -> the item that started its job
	if jobs, err := jobStore().List(ctx, characterID); err == nil {
		for _, j := range jobs {
			if isPremiumSkill(ctx, refs, j.SkillID) && (scroll == 0 || j.ItemID == scroll) {
				p.jobs = append(p.jobs, j.SkillID)
				from[j.SkillID] = j.ItemID
			}
		}
	}
	for _, r := range buffBooks.Active(characterID) {
		if _, ok := from[r.SkillID]; ok || scroll == 0 && isPremiumSkill(ctx, refs, r.SkillID) {
			p.buffs = append(p.buffs, r)
		}
	}
	ours := func(id int64) bool {
		if scroll != 0 {
			return id == scroll
		}
		premium, _ := premiumScroll(ctx, items, id)
		return premium
	}
	if keeper != nil {
		for _, g := range keeper.running(characterID, now) {
			if ours(g.scrollID) {
				p.grants = append(p.grants, g.fillID)
			}
		}
		for _, x := range keeper.extrasOf(characterID, now) {
			if ours(x.scrollID) {
				p.extras = append(p.extras, x)
			}
		}
	}
	if g, ok := goldTimeOf(characterID); ok {
		_, gold := premiumScroll(ctx, items, scroll)
		if scroll == 0 || gold == g.refID {
			p.gold = g.refID
		}
	}
	return p
}

// endPremium ends p's jobs, each as its own end does it: the buff end to the
// owner's view, the fills' and the stall grant's ends, the Gold Time's end
// form to its owner, and their kept rows. The caller holds no buffLock.
func endPremium(ctx context.Context, hub *world.Hub, keeper *CompositeKeeper, characterID int64, p premiumParts) {
	if len(p.buffs) > 0 || len(p.jobs) > 0 {
		l := buffLock(characterID)
		l.Lock()
		tokens := map[uint32]bool{}
		for _, r := range p.buffs {
			tokens[r.Token] = true
		}
		ended, sp := buffBooks.EndWhere(characterID, func(r buff.Record) bool { return tokens[r.Token] })
		for _, skill := range p.jobs {
			forgetSkillJob(characterID, skill)
		}
		if len(ended) > 0 || sp.Changed {
			broadcastBuffEnd(zoneOf(hub, characterID), characterID, ended, sp)
		}
		l.Unlock()
		character.InvalidateBonus(characterID)
	}
	if keeper != nil {
		for _, id := range p.grants {
			keeper.end(characterID, id)
		}
		for _, x := range p.extras {
			keeper.expireExtra(characterID, x.fourCC, x.refID, x.gen)
		}
	}
	if p.gold != 0 {
		endGoldTime(ctx, hub, characterID, p.gold)
	}
	slog.Info("premium: ended early", "character_id", characterID, "buffs", len(p.buffs), "daily", len(p.grants),
		"grants", len(p.extras), "gold_time", p.gold)
}

// extrasOf copies characterID's running BFI1 and UQL1 grants.
func (k *CompositeKeeper) extrasOf(characterID int64, now time.Time) []compositeExtra {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []compositeExtra
	for _, x := range k.extras[characterID] {
		if now.Before(x.until) {
			out = append(out, *x)
		}
	}
	return out
}

// endGoldTime ends characterID's Gold Time refID before its time: the job and
// its row go, and its owner gets the end form (0x3206).
func endGoldTime(ctx context.Context, hub *world.Hub, characterID, refID int64) {
	// The tick writes a row after it let go of the map: not between the two
	// removals, or the job would be back at the next entry.
	goldTimes.saveMu.Lock()
	goldTimes.mu.Lock()
	g, ok := goldTimes.m[characterID]
	ok = ok && g.refID == refID
	if ok {
		delete(goldTimes.m, characterID)
	}
	goldTimes.mu.Unlock()
	if d := goldTimeDepsNow(); ok && d != nil && d.store != nil {
		if err := d.store.Delete(ctx, characterID, timedjob.TypePremium, "", refID); err != nil {
			slog.Warn("gold time: deleting", "character_id", characterID, "err", err)
		}
	}
	goldTimes.saveMu.Unlock()
	if !ok || hub == nil {
		return
	}
	if e, online := hub.EntityByCharacterID(characterID); online {
		sendGoldTimeEnd(e.Session, refID)
	}
}

// runsByClock reports a skill job whose time also runs while its owner is
// away: a composite's (READ, the header).
func runsByClock(ctx context.Context, items ItemLookup, j skilljob.Job) bool {
	if items == nil || j.ItemID == 0 {
		return false
	}
	it, err := items.GetItem(ctx, j.ItemID)
	return err == nil && it != nil && isCompositeScroll(it)
}

// clockEnd is a composite's skill job's end at its owner's entry. Before
// round 1100 such a job waited while its owner was away, so its end moved
// past its scroll's other grants: it is put back on theirs, which never
// moved.
func clockEnd(ctx context.Context, j skilljob.Job, now time.Time) time.Time {
	end := j.Until
	if j.Paused() {
		end = now.Add(j.Left)
	}
	k := compositeKeeperNow()
	if k == nil {
		return end
	}
	k.mu.Lock()
	store := k.store
	k.mu.Unlock()
	if store == nil {
		return end
	}
	rows, err := store.List(ctx, j.CharacterID)
	if err != nil {
		return end
	}
	var last time.Time
	for _, r := range rows {
		if r.Type == timedjob.TypeComposite && r.Key == j.ItemID && r.End.After(last) {
			last = r.End
		}
	}
	if !last.IsZero() && last.Before(end) {
		return last
	}
	return end
}
