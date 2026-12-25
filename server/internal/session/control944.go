package session

// Round 944 (OURS): the session layer's half of PATCH /v1/characters/{name}'s
// round-944 fields (internal/control writes944.go, docs/CONTROL_API.md
// "Writes"): round 931's reads made writable, each the game's own way.
//
//   - The title: the engine's hwan level update. CGObjChar::UpdateHwanLevel
//     (s:0x4a9f40) stores the byte on the object, GObjPC::FUN_004a9e20 writes
//     it to the character row (dirty bit 0x2000) and GObjPC::FUN_004a9f70
//     sends 0x30DF {u32 uid, u8 level} to the object's view (READ). A custom
//     title's text (OURS, round 838) goes first, as the scroll sends it.
//   - The murder record: the counters as the engine's setters tell them to
//     their owner (0x30CD penalty, 0x30CE daily, 0x30D3 total; s:0x4eae70,
//     s:0x4eb140, s:0x4eafd0), through the PK book (pkChange) for a character
//     in the world. The state is what the penalty setter leaves (s:0x4eae70,
//     READ): a positive penalty is a murderer; none is an assaulter while the
//     relation map holds anyone, else neutral, unless the character is dead
//     (it keeps its state until it stands again). "state": "neutral" empties
//     the relation map, as a revive does (GObjPC::Revive s:0x4df290), and puts
//     the penalty at 0 -- the state then ends as the penalty's end ends it,
//     0x30BF kind 7 to the player and the view (s:0x4e2940).
//   - The berserk orbs: GObjPC::AddHwanCount (s:0x4e4d00, READ): the count
//     clamped to 0..5, no gain while berserk, 0x304E {4, count, 0} to the
//     player alone (the tracker's notifier), the row's hwan_count.
//   - The buffs: ended as the game ends a buff, the buff end (retail 0xB072,
//     OpBuffEnd) to the owner's view with the speed and the stats again
//     (broadcastBuffEnd, as an expiry or a cancel).
//
// Offline, the stored record changes where one is kept (the title, the
// counters, the orbs); the PvP state and the buff book exist only in the
// world, so those are refused (409 not_in_world).

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/berserk"
	"github.com/TheOpenSRO/OpenSRO/server/internal/buff"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/pvp"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// plan944 is the round-944 part of a character change, worked out before
// anything is written.
type plan944 struct {
	title             bool
	level, levelWas   uint8
	custom, customWas string

	pk      bool
	pkTo    pvp.Counters
	keeper  int
	neutral bool

	orbs     bool
	orbCount int

	buffs *control.BuffsChange
}

func (p plan944) any() bool { return p.title || p.pk || p.orbs || p.buffs != nil }

// notInWorld is the 409 for a field that exists only in the world.
func notInWorld(name, field, why string) error {
	return control.RefusedAs("not_in_world", fmt.Sprintf("%s: %s is not in the world on this server; %s", field, name, why))
}

// pkBookOf is characterID's murder book in the world: its counters, its
// keeper's seconds and its state; ok false before its arrival loaded it.
func pkBookOf(characterID int64) (c pvp.Counters, keeper int, state byte, ok bool) {
	pks.mu.Lock()
	defer pks.mu.Unlock()
	r := pks.m[characterID]
	if r == nil {
		return pvp.Counters{}, 0, 0, false
	}
	return r.c, r.keeper, r.state, true
}

// change944 applies ch to cur within 0..max; the error names the field.
func change944(field string, ch *control.Change, cur, top int, rule string) (int, error) {
	v, ok := ch.Apply(int64(cur))
	if !ok || v > int64(top) {
		return 0, control.BadRequest(fmt.Sprintf("%s: 0..%d (%s)", field, top, rule))
	}
	return int(v), nil
}

// plan944 validates the round-944 fields against c and the world.
func (w *ctlWrites) plan944(ctx context.Context, c *character.Character, r control.CharacterPatch, online bool) (plan944, error) {
	var p plan944
	chars := w.d.GM.Chars
	if r.HwanLevel != nil || r.CustomTitle != nil {
		st, ok := chars.(character.TitleStore)
		if !ok {
			return p, control.Unavailable("the title changes (no title store)")
		}
		cur, curText, err := st.Title(ctx, c.ID)
		if err != nil {
			return p, err
		}
		level := int(character.CustomTitleLevel)
		if r.HwanLevel != nil {
			if level, err = change944("hwan_level", r.HwanLevel, int(cur), 255,
				"the title byte, _CHAR.HwanLevel: 0 none, 255 the custom title"); err != nil {
				return p, err
			}
		}
		custom := ""
		switch {
		case r.CustomTitle != nil:
			if level != int(character.CustomTitleLevel) {
				return p, control.BadRequest("custom_title: only with the custom title, hwan_level 255 (leave hwan_level out)")
			}
			text, why := customTitleOf(*r.CustomTitle)
			if why != "" {
				return p, control.BadRequest("custom_title: " + why)
			}
			custom = text
		case level == int(character.CustomTitleLevel):
			if cur != character.CustomTitleLevel || curText == "" {
				return p, control.BadRequest("hwan_level: 255 is the custom title; give its text as custom_title")
			}
			custom = curText
		}
		p.title, p.level, p.custom, p.levelWas, p.customWas = true, uint8(level), custom, cur, curText
	}
	if r.PK != nil {
		store, ok := chars.(character.PKStore)
		if !ok {
			return p, control.Unavailable("the murder record changes (no PK store)")
		}
		var cur pvp.Counters
		if online {
			got, keeper, _, ok := pkBookOf(c.ID)
			if !ok {
				return p, notInWorld(c.Name, "pk", "it has not arrived yet; try again")
			}
			cur, p.keeper = got, keeper
		} else {
			if r.PK.Neutral {
				return p, notInWorld(c.Name, "pk.state",
					"the PvP state exists only in the world (set pk.penalty to 0: a character enters neutral without a penalty)")
			}
			rec, err := store.PK(ctx, c.ID)
			if err != nil {
				return p, err
			}
			cur, p.keeper = pvp.Counters{Daily: rec.Daily, Total: rec.Total, Penalty: rec.Penalty}, rec.Keeper
		}
		to := cur
		var err error
		if r.PK.Daily != nil {
			if to.Daily, err = change944("pk.daily", r.PK.Daily, cur.Daily, pvp.MaxDaily, "DailyPK"); err != nil {
				return p, err
			}
		}
		if r.PK.Total != nil {
			if to.Total, err = change944("pk.total", r.PK.Total, cur.Total, pvp.MaxTotal, "TotalPK"); err != nil {
				return p, err
			}
		}
		if r.PK.Penalty != nil {
			if to.Penalty, err = change944("pk.penalty", r.PK.Penalty, cur.Penalty, pvp.MaxPenalty, "PKPenaltyPoint"); err != nil {
				return p, err
			}
		}
		if r.PK.Neutral {
			if r.PK.Penalty != nil && to.Penalty != 0 {
				return p, control.BadRequest("pk.state: neutral needs the penalty at 0 (a positive penalty is the murderer state); leave pk.penalty out or set it to 0")
			}
			to.Penalty = 0
		}
		// Round 945: the keeper the change leaves, by the game's rule
		// (pvp.KeeperAfter): none without a TotalPK; a new one when the
		// penalty is 0 and none runs -- a TotalPK set alone starts it at
		// once, in the world or not, instead of at the next login. In the
		// world pkChange works out the same keeper and saves it.
		p.keeper = pvp.KeeperAfter(to, p.keeper, pvp.Changed{Penalty: to.Penalty != cur.Penalty, Total: to.Total != cur.Total})
		p.pk, p.pkTo, p.neutral = true, to, r.PK.Neutral
	}
	if r.BerserkOrbs != nil {
		cur := c.HwanCount
		zerk := w.d.GM.Berserk
		if online {
			if zerk == nil {
				return p, control.Unavailable("the berserk orb changes (no berserk tracker)")
			}
			zerk.EnsureSeeded(c.ID, c.HwanCount)
			cur = zerk.Charges(c.ID)
		}
		n, err := change944("berserk.orbs", r.BerserkOrbs, cur, berserk.Orbs, "_CHAR.RemainHwanCount")
		if err != nil {
			return p, err
		}
		if online && n > cur && zerk.Active(c.ID) {
			return p, control.RefusedAs("berserk_active", c.Name+" is berserk: the game gives no orbs while a berserk runs (lower them, or wait for its end)")
		}
		p.orbs, p.orbCount = true, n
	}
	if r.Buffs != nil {
		if !online {
			return p, notInWorld(c.Name, "buffs", "the server keeps no buff book for a character that is not in the world")
		}
		if len(r.Buffs.Remove) > 0 {
			active := map[int64]bool{}
			now := time.Now()
			for _, rec := range buffBooks.Active(c.ID) {
				if !rec.Expired(now) {
					active[rec.SkillID] = true
				}
			}
			var missing []string
			for _, id := range r.Buffs.Remove {
				if !active[id] {
					missing = append(missing, fmt.Sprint(id))
				}
			}
			if len(missing) > 0 {
				return p, control.RefusedAs("buff_not_active", fmt.Sprintf("buffs.remove: %s has no buff of skill %s now (GET /v1/characters/%s lists them); nothing was changed",
					c.Name, strings.Join(missing, ", "), c.Name))
			}
		}
		p.buffs = r.Buffs
	}
	return p, nil
}

// store944 writes the stored records in the change's transaction: the
// title, the counters (with the keeper), the orbs.
func (w *ctlWrites) store944(ctx context.Context, characterID int64, p plan944) error {
	chars := w.d.GM.Chars
	if p.title {
		if err := chars.(character.TitleStore).SetTitle(ctx, characterID, p.level, p.custom); err != nil {
			return err
		}
	}
	if p.pk {
		if err := chars.(character.PKStore).SetPK(ctx, characterID, character.PK{Daily: p.pkTo.Daily, Total: p.pkTo.Total,
			Penalty: p.pkTo.Penalty, Keeper: p.keeper}); err != nil {
			return err
		}
	}
	if p.orbs {
		if err := chars.SetHwanCount(ctx, characterID, p.orbCount); err != nil {
			return err
		}
	}
	return nil
}

// tell944 is the running game's half for a character in the world, after
// the commit.
func (w *ctlWrites) tell944(ctx context.Context, c *character.Character, p plan944) {
	hub := hubOfChar(w.d.Hub, c.ID)
	if p.title && (p.level != p.levelWas || p.custom != p.customWas) {
		noteTitle(c.ID, p.level, p.custom)
		to := equipObservers(hub, c.ID)
		if p.custom != "" {
			sendAboutOwner(to, c.ID, OpCustomTitle, encodeCustomTitle(c.ID, p.custom))
		}
		sendAboutOwner(to, c.ID, OpHwanLevel, encodeHwanLevel(c.ID, p.level))
	}
	if p.pk {
		pkControlSet(ctx, hub, c.ID, p.pkTo, p.neutral)
	}
	if p.orbs {
		// The tracker's notifier sends 0x304E kind 4 (the count was stored
		// in the transaction, under the same berserk turn).
		w.d.GM.Berserk.SetCharges(c.ID, p.orbCount)
	}
	if p.buffs != nil {
		endBuffsByControl(ctx, hub, c.ID, p.buffs)
	}
}

// pkControlSet puts characterID's book at want: the counters through
// pkChange (their messages, the state the penalty setter leaves, the keeper,
// the save); neutral first empties the relation map as a revive does, and an
// alive character left an assaulter with no penalty is put in the rest state,
// as the emptied map leaves it (Relations.Tick, s:0x52aa90).
func pkControlSet(ctx context.Context, hub *world.Hub, characterID int64, want pvp.Counters, neutral bool) {
	if neutral {
		pks.mu.Lock()
		if r := pks.m[characterID]; r != nil {
			r.rel.Clear()
		}
		pks.mu.Unlock()
	}
	pkChange(ctx, hub, characterID, func(c *pvp.Counters) pvp.Changed {
		var ch pvp.Changed
		ch.Daily = c.AddDaily(want.Daily - c.Daily)
		ch.Total = c.AddTotal(want.Total - c.Total)
		ch.Penalty = c.AddPenalty(want.Penalty - c.Penalty)
		return ch
	})
	if !neutral {
		return
	}
	dead := false
	if hub != nil {
		if e, ok := hub.EntityByCharacterID(characterID); ok {
			dead = e.Life == world.LifeDead
		}
	}
	if c, _, state, ok := pkBookOf(characterID); ok && !dead && c.Penalty == 0 && state != pvp.StateNeutral {
		setPKState(hub, characterID, pvp.StateNeutral)
	}
}

// endBuffsByControl ends characterID's buffs as the game ends one: the
// records of the named skills, or every record (clear: an item's running
// skill job too, unlike a death, which keeps it -- the operator asked for
// none). An item's skill job ended is forgotten, as the player's own cancel
// forgets it, so it does not come back at the next entry. The buff end goes
// to the owner's view with the new speed, the stats again.
//
// Round 1100: a premium's buff takes the rest of its premium with it, and a
// clear ends every premium (premiumset.go).
func endBuffsByControl(ctx context.Context, hub *world.Hub, characterID int64, b *control.BuffsChange) {
	want := map[int64]bool{}
	for _, id := range b.Remove {
		want[id] = true
	}
	now, refs, items, keeper := useItemClock(), skillRefsNow(), premiumItems(), compositeKeeperNow()
	var premiums []premiumParts
	if b.Clear {
		premiums = append(premiums, premiumOf(ctx, items, refs, keeper, characterID, 0, now))
	} else if jobs, err := jobStore().List(ctx, characterID); err == nil {
		for _, j := range jobs {
			if want[j.SkillID] && j.ItemID != 0 && isPremiumSkill(ctx, refs, j.SkillID) {
				premiums = append(premiums, premiumOf(ctx, items, refs, keeper, characterID, j.ItemID, now))
			}
		}
	}
	endNamedBuffs(hub, characterID, func(r buff.Record) bool { return b.Clear || want[r.SkillID] })
	for _, p := range premiums {
		if p.any() {
			endPremium(ctx, hub, keeper, characterID, p)
		}
	}
}

// endNamedBuffs ends the records end names and forgets their item skill jobs.
func endNamedBuffs(hub *world.Hub, characterID int64, end func(buff.Record) bool) {
	l := buffLock(characterID)
	l.Lock()
	defer l.Unlock()
	ended, sp := buffBooks.EndWhere(characterID, end)
	for _, r := range ended {
		if r.SelfCast() {
			forgetSkillJob(characterID, r.SkillID)
		}
	}
	if len(ended) > 0 || sp.Changed {
		broadcastBuffEnd(zoneOf(hub, characterID), characterID, ended, sp)
	}
}

// values944 fills v's round-944 fields: the title from its store, the orbs
// (the tracker's for a character in the world), the murder record (its book
// in the world, else the stored one) and the buffs in the world.
func (w *ctlWrites) values944(ctx context.Context, v *control.CharacterValues, c *character.Character, online bool) {
	chars := w.d.GM.Chars
	if st, ok := chars.(character.TitleStore); ok {
		if level, text, err := st.Title(ctx, c.ID); err == nil {
			n := int(level)
			v.HwanLevel, v.CustomTitle = &n, &text
		}
	}
	v.BerserkOrbs = c.HwanCount
	if zerk := w.d.GM.Berserk; online && zerk != nil {
		zerk.EnsureSeeded(c.ID, c.HwanCount)
		v.BerserkOrbs = zerk.Charges(c.ID)
	}
	if got, keeper, state, ok := pkBookOf(c.ID); online && ok {
		st := control.PKStateName(state)
		v.PK = &control.PKJSON{State: &st, Daily: got.Daily, Total: got.Total, Penalty: got.Penalty, KeeperSeconds: keeper}
	} else if store, ok := chars.(character.PKStore); ok {
		if rec, err := store.PK(ctx, c.ID); err == nil {
			v.PK = &control.PKJSON{Daily: rec.Daily, Total: rec.Total, Penalty: rec.Penalty, KeeperSeconds: rec.Keeper}
		}
	}
	if online {
		now := time.Now()
		v.Buffs = []control.BuffJSON{}
		for _, r := range buffBooks.Active(c.ID) {
			if r.Expired(now) {
				continue
			}
			b := control.BuffJSON{SkillID: r.SkillID, Level: r.Level}
			if r.Timed() {
				ms := r.Remaining(now).Milliseconds()
				b.RemainingMs = &ms
			}
			v.Buffs = append(v.Buffs, b)
		}
	}
}

// buffIDs are a values' buffs' skill ids, sorted.
func buffIDs(bs []control.BuffJSON) []int64 {
	out := make([]int64, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.SkillID)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// changes944 are the round-944 fields that moved between a and b, for the
// fields the request named (a buff ending or the keeper counting down on its
// own is not this change's).
func changes944(r control.CharacterPatch, a, b control.CharacterValues) []events.Change {
	var out []events.Change
	add := func(field string, from, to any) { out = append(out, events.Change{Field: field, From: from, To: to}) }
	if r.HwanLevel != nil || r.CustomTitle != nil {
		if fa, fb := intOr(a.HwanLevel), intOr(b.HwanLevel); fa != fb {
			add("hwan_level", fa, fb)
		}
		if ta, tb := strOr(a.CustomTitle), strOr(b.CustomTitle); ta != tb {
			add("custom_title", ta, tb)
		}
	}
	if r.PK != nil && a.PK != nil && b.PK != nil {
		if a.PK.Daily != b.PK.Daily {
			add("pk.daily", a.PK.Daily, b.PK.Daily)
		}
		if a.PK.Total != b.PK.Total {
			add("pk.total", a.PK.Total, b.PK.Total)
		}
		if a.PK.Penalty != b.PK.Penalty {
			add("pk.penalty", a.PK.Penalty, b.PK.Penalty)
		}
		if sa, sb := strOr(a.PK.State), strOr(b.PK.State); sa != sb {
			add("pk.state", sa, sb)
		}
	}
	if r.BerserkOrbs != nil && a.BerserkOrbs != b.BerserkOrbs {
		add("berserk.orbs", a.BerserkOrbs, b.BerserkOrbs)
	}
	if r.Buffs != nil {
		ia, ib := buffIDs(a.Buffs), buffIDs(b.Buffs)
		if fmt.Sprint(ia) != fmt.Sprint(ib) {
			add("buffs", ia, ib)
		}
	}
	return out
}

func intOr(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func strOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
