package session

// Round 924 (OURS): the session layer's half of the control API's writes
// (internal/control/writes924.go, docs/CONTROL_API.md "Writes"). Each hook
// makes its change the way the game makes it:
//
//   - a character in the world is changed through the running game -- the
//     level as the GM's /level and a regained level are (the leveling lock,
//     GObjPC_SetLevel's rules, 0x3054 to its view and its own level-up), the
//     gold and the skill points with 0x304E kinds 1 and 2, the place as a warp
//     (a teleport's arrival), the stats pushed after -- and a character that is
//     not is changed in its stores, its place checked against the navigation
//     mesh;
//   - an item taken from a bag slot is 0xB034 type 0x0F to its owner (the
//     server's own item removal, MEASURED, fgw.go), a worn one comes off as an
//     unequip does (0x3039 to the zone);
//   - a guild's members in the world are sent 0x38F5 for every change (the
//     name, the notice, the level and GP, a member out, a new master, the
//     guild disbanded), and a union's 0x38F5 type 0x12 or 0x3102.
//
// Every store change and its request's ledger key (txn.Claim) are one
// transaction where the stores join one; the guild and union operations,
// whose stores do not, check the ledger first and claim after (a crash
// between the two answers a retry with the game's own refusal -- the member
// is already out, the guild already gone -- never a second change).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guildstorage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/leveldata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/skill"
	"github.com/TheOpenSRO/OpenSRO/server/internal/storage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// ControlWriteDeps are the stores and the world the writes change. Any may be
// nil: the hooks that need it are then left out (their routes answer 503).
type ControlWriteDeps struct {
	Hub    *world.Hub
	Online *OnlineAccounts
	// GM carries the character side: Chars, Inv (the bag), Equip, Items,
	// Skills, Mana, Berserk.
	GM     *gm.Deps
	Trades *trade.Hub
	// The account warehouse (by account id), its gold and its sizes.
	Warehouse   inventory.Store
	StorageGold account.StorageGoldStore
	ChestSizes  account.ChestSizeStore
	// The guild storage (by guild id) and its gold.
	GuildChest inventory.Store
	GuildGold  guildstorage.GoldStore
	Guilds     guild.Store
}

// MaxStatPoints bounds stat_points (OURS): the 0x3056 field that carries the
// unspent points after a level-up is a u16 (expGainFor).
const MaxStatPoints = 0xFFFF

// MaxGuildGP bounds a guild's GP: a dword in the engine (guild.Guild's
// GatheredSP, `_GUILD.GatheredSP`).
const MaxGuildGP = math.MaxUint32

// ControlWrites builds the write hooks over d.
func ControlWrites(d ControlWriteDeps) *control.Writes {
	w := &ctlWrites{d: d}
	out := &control.Writes{}
	if d.GM != nil && d.GM.Chars != nil {
		out.Character = w.character
		if d.GM.Inv != nil {
			out.TakeItem = w.take
		}
		if d.Hub != nil && d.GM.Inv != nil && d.GM.Equip != nil && d.GM.Items != nil && d.GM.Skills != nil {
			out.AutoEquip = w.autoEquip // round 1181
		}
	}
	if d.Warehouse != nil || d.GuildChest != nil {
		out.StorageGive = w.give
	}
	if d.Guilds != nil {
		out.Guild = w.patchGuild
		out.GuildManage = w.manageGuild
		out.UnionManage = w.manageUnion
	}
	return out
}

type ctlWrites struct{ d ControlWriteDeps }

// inWorld is characterID's entity in this process's worlds, with a session.
func (w *ctlWrites) inWorld(characterID int64) (world.Entity, bool) {
	if w.d.Hub == nil {
		return world.Entity{}, false
	}
	e, ok := reachOf(w.d.Hub, characterID)
	if !ok || e.Session == nil {
		return world.Entity{}, false
	}
	return e, true
}

// claimIn claims a request's ledger key in the action's transaction (no key,
// nothing).
func claimIn(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	return txn.Claim(ctx, key)
}

// settle is round 921's lost acknowledgement: an error after the commit
// whose key the ledger holds is the change done.
func settle(ctx context.Context, r txn.Runner, key string, err error) error {
	if err != nil && key != "" && !errors.Is(err, txn.ErrAlreadyApplied) {
		if ok, aerr := r.Applied(context.WithoutCancel(ctx), key); aerr == nil && ok {
			return nil
		}
	}
	return err
}

// ---- PATCH /v1/characters/{name} -------------------------------------------

// charPlan is a character change worked out before anything is written.
type charPlan struct {
	level      int
	exp        int64
	statPoints int
	str, intel int
	leveling   bool
	levelUp    *LevelUp
	expAdded   int64
	goldDelta  int64
	spDelta    int
	sp, spWas  int
	place      *ctlPlace
	town       bool
}

// ctlPlace is a planned arrival.
type ctlPlace struct {
	zone, bucket, frame string
	pos                 world.Position
	region              int
	local               [3]float64
}

func (w *ctlWrites) character(ctx context.Context, r control.CharacterPatch) (control.CharacterPatchResult, error) {
	// Round 950: a rename has its own path (rename950.go).
	if r.Rename {
		return w.rename(ctx, r)
	}
	out := control.CharacterPatchResult{CharacterID: r.CharacterID, Name: r.Name, Source: "stored"}
	chars := w.d.GM.Chars
	e, online := w.inWorld(r.CharacterID)
	if online {
		out.Source = "live"
		out.Account, _ = AuthenticatedUsername(e.Session)
	}
	if r.Claim != "" {
		if ok, err := txn.For(chars).Applied(ctx, r.Claim); err == nil && ok {
			out.Duplicate = true
			return w.characterValues(ctx, out, e, online)
		}
	}
	if r.Gold != nil && w.d.Trades != nil && w.d.Trades.Busy(r.CharacterID) {
		return out, control.RefusedAs("trading", r.Name+" is in a trade; its gold is held until the trade ends")
	}
	// Round 944: the orbs change under the character's berserk turn, as
	// every changer of them does (berserk.Tracker.Turn), from the test to
	// the live count; it is let go before the place's warp, which may end a
	// berserk under the same turn.
	releaseTurn := func() {}
	if r.BerserkOrbs != nil && w.d.GM.Berserk != nil {
		var once sync.Once
		rel := w.d.GM.Berserk.Turn(r.CharacterID)
		releaseTurn = func() { once.Do(rel) }
		defer releaseTurn()
	}
	unlock := character.LockLeveling(r.CharacterID)
	locked := true
	defer func() {
		if locked {
			unlock()
		}
	}()
	c, err := chars.GetByID(ctx, r.CharacterID)
	if err != nil {
		return out, err
	}
	if out.Account == "" && w.d.GM.AccountLookup != nil {
		if a, err := w.d.GM.AccountLookup.AccountByID(ctx, c.AccountID); err == nil {
			out.Account = a.Username
		}
	}
	before, err := w.characterValues(ctx, control.CharacterPatchResult{CharacterID: c.ID, Source: out.Source}, e, online)
	if err != nil {
		return out, err
	}
	plan, err := w.plan(ctx, c, r, online)
	if err != nil {
		return out, err
	}
	more, err := w.plan944(ctx, c, r, online)
	if err != nil {
		return out, err
	}
	stores := []any{chars, w.d.GM.Skills}
	runner := txn.For(stores...)
	err = runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		if plan.leveling {
			if err := chars.SetLeveling(ctx, c.ID, plan.level, plan.exp, plan.statPoints, plan.str, plan.intel); err != nil {
				return err
			}
			if plan.levelUp != nil {
				if err := chars.ResetHP(ctx, c.ID); err != nil {
					return err
				}
			}
		}
		switch {
		case plan.goldDelta > 0:
			if err := chars.AddGold(ctx, c.ID, plan.goldDelta); err != nil {
				return err
			}
		case plan.goldDelta < 0:
			if err := chars.DeductGold(ctx, c.ID, -plan.goldDelta); err != nil {
				return err
			}
		}
		if plan.spDelta != 0 {
			if tx, ok := w.d.GM.Skills.(skill.PointsTxer); ok {
				if _, err := tx.AddSkillPointsTx(ctx, c.ID, plan.spDelta); err != nil {
					return err
				}
			} else if _, err := w.d.GM.Skills.AddSkillPoints(ctx, c.ID, plan.spDelta); err != nil {
				return err
			}
		}
		if plan.place != nil && !online {
			p := plan.place
			if err := chars.SavePosition(ctx, c.ID, p.zone, p.frame, p.pos.X, p.pos.Y, p.pos.Z); err != nil {
				return err
			}
		}
		return w.store944(ctx, c.ID, more)
	})
	err = settle(ctx, runner, r.Claim, err)
	switch {
	case errors.Is(err, txn.ErrAlreadyApplied):
		out.Duplicate = true
		unlock()
		locked = false
		return w.characterValues(ctx, out, e, online)
	case errors.Is(err, character.ErrInsufficientGold):
		return out, control.RefusedAs("gold_changed", r.Name+"'s gold changed while this ran; nothing was changed")
	case err != nil:
		return out, err
	}
	unlock()
	locked = false
	// The rest is the game telling the world: not undone by the request's
	// end.
	live := context.WithoutCancel(ctx)
	if online && more.any() {
		w.tell944(live, c, more)
	}
	releaseTurn()
	if online {
		w.tellCharacter(live, e, c, plan)
	}
	after, err := w.characterValues(live, out, e, online)
	if err != nil {
		return after, err
	}
	after.Changes = append(characterChanges(before.Values, after.Values), changes944(r, before.Values, after.Values)...)
	return after, nil
}

// plan validates the request against c and works out the new values. A
// value out of its bounds is a 400 naming the field.
func (w *ctlWrites) plan(ctx context.Context, c *character.Character, r control.CharacterPatch, online bool) (charPlan, error) {
	p := charPlan{level: c.Level, exp: c.Exp, statPoints: c.StatPoints, str: c.Str, intel: c.Int}
	if r.Level != nil || r.Exp != nil {
		if levelTable == nil || !levelTable.Loaded() {
			return p, control.Unavailable("the level and EXP changes (no level table is loaded: -leveldata-csv)")
		}
	}
	top := 0
	if levelTable != nil && levelTable.Loaded() {
		top = min(levelTable.MaxLevel(), leveldata.MaxCharacterLevel)
		if lc := settings.Get().LevelCap; lc > 0 && lc < top {
			top = lc
		}
	}
	if r.Level != nil {
		v, ok := r.Level.Apply(int64(c.Level))
		if !ok || v < 1 || v > int64(top) {
			return p, control.BadRequest(fmt.Sprintf("level: 1..%d on this server (the level table, and level_cap when it is set)", top))
		}
		if int(v) != c.Level {
			p.level, p.exp, p.leveling = int(v), 0, true
		}
	}
	if r.Exp != nil {
		need, _ := levelTable.ExpToNext(p.level)
		switch {
		case r.Exp.Set != nil:
			if need > 0 && *r.Exp.Set >= need {
				return p, control.BadRequest(fmt.Sprintf("exp: level %d holds 0..%d (more is a level-up: give exp as {\"add\": n})", p.level, need-1))
			}
			p.exp, p.leveling = *r.Exp.Set, true
		case *r.Exp.Add >= 0:
			if *r.Exp.Add > 0 {
				lv, ex, _ := advanceExp(p.level, p.exp, *r.Exp.Add)
				p.expAdded = expAdded(levelTable, p.level, p.exp, lv, ex)
				p.level, p.exp, p.leveling = lv, ex, true
			}
		default:
			v := p.exp + *r.Exp.Add
			if v < 0 {
				return p, control.BadRequest(fmt.Sprintf("exp: would go below 0 (it holds %d; lower the level instead)", p.exp))
			}
			p.exp, p.leveling = v, true
		}
	}
	if p.level > c.Level {
		// GObjPC_SetLevel's rule (round 874): the points, Str and Int of
		// each level above the highest reached.
		paid := character.LevelsRewarded(c.Level, p.level, c.HighestLevel())
		p.statPoints += paid * leveldata.StatPointsPerLevel
		p.str += paid * character.StatGrowthPerLevel
		p.intel += paid * character.StatGrowthPerLevel
	}
	if r.StatPoints != nil {
		v, ok := r.StatPoints.Apply(int64(p.statPoints))
		if !ok || v > MaxStatPoints {
			return p, control.BadRequest(fmt.Sprintf("stat_points: 0..%d", MaxStatPoints))
		}
		if int(v) != p.statPoints {
			p.statPoints, p.leveling = int(v), true
		}
	}
	if p.level > c.Level {
		p.levelUp = &LevelUp{NewLevel: int32(p.level), StatPoints: int32(p.statPoints), From: int32(c.Level)}
	}
	if r.Gold != nil {
		v, ok := r.Gold.Apply(c.Gold)
		if !ok {
			return p, control.BadRequest("gold: 0..9223372036854775807 (the purse is a signed 64-bit number with no other ceiling)")
		}
		if v < c.Gold && !r.GoldTake {
			return p, control.Disabled("items.take")
		}
		p.goldDelta = v - c.Gold
	}
	if r.SP != nil {
		if w.d.GM.Skills == nil {
			return p, control.Unavailable("the skill point changes (no skill store)")
		}
		cur, err := w.d.GM.Skills.SkillPoints(ctx, c.ID)
		if err != nil {
			return p, err
		}
		v, ok := r.SP.Apply(int64(cur))
		if !ok || v > math.MaxInt32 {
			return p, control.BadRequest("sp: 0..2147483647 (GObjPC_AddSkillPoints clamps there)")
		}
		p.sp, p.spWas, p.spDelta = int(v), cur, int(v)-cur
	}
	if r.Position != nil {
		if r.Position.Town {
			p.town = true
			if !online {
				zone, bucket, pos, frame := returnPointFor(ctx, w.d.GM.Chars, c.ID)
				p.place = &ctlPlace{zone: zone, bucket: bucket, pos: pos, frame: frame}
			}
		} else {
			pl, err := ctlPlaceOf(r.Position)
			if err != nil {
				return p, err
			}
			p.place = pl
		}
		if !online && !persistPosition.Load() {
			return p, control.RefusedAs("position_not_kept",
				"this server keeps no character's position (-persist-position is off): an offline character starts where it always does")
		}
	}
	return p, nil
}

// ctlPlaceOf is a region and local point as an arrival: the zone label,
// bucket and frame a teleport into that region gives (teleportArrival's
// rules), the point checked against the navigation mesh when one is
// loaded, its height the mesh's when none is given.
func ctlPlaceOf(p *control.PositionChange) (*ctlPlace, error) {
	if p.Region < -0x8000 || p.Region > 0xFFFF || p.Region == 0 {
		return nil, control.BadRequest("position.region: a region id, 1..65535 (a dungeon's with bit 15 set, or negative as the tables write it)")
	}
	region := p.Region & 0xFFFF
	if p.X < 0 || p.X > worldmap.RegionSpan || p.Z < 0 || p.Z > worldmap.RegionSpan {
		if !worldmap.IsDungeonRegion(region) {
			return nil, control.BadRequest(fmt.Sprintf("position.x and position.z: 0..%g, local to the region", worldmap.RegionSpan))
		}
	}
	out := &ctlPlace{region: region, local: [3]float64{p.X, p.Y, p.Z}}
	if worldmap.IsDungeonRegion(region) {
		if _, served := dungeonEntry(region); !served {
			return nil, control.RefusedAs("no_such_place", fmt.Sprintf("region %d is a dungeon this server does not serve", region))
		}
		out.zone = worldmap.DungeonZone(region)
		x, y, z := worldmap.DungeonToWorld(p.X, p.Y, p.Z)
		out.bucket, out.frame, out.pos = out.zone, out.zone, world.Position{X: x, Y: y, Z: z}
		return out, nil
	}
	rx, ry := worldmap.RegionXY(region)
	out.zone = teleportZoneFor(rx, ry)
	out.bucket, _, out.frame, _ = arrival(out.zone)
	fx, fy, ok := worldmap.ParseRegionLabel(out.frame)
	if !ok {
		return nil, control.RefusedAs("no_such_place", fmt.Sprintf("region %d has no frame on this server", region))
	}
	x, z := worldmap.ToWorld(rx, ry, p.X, p.Z, fx, fy)
	out.pos = world.Position{X: x, Y: spawnPos.Y, Z: z}
	if p.HasY {
		out.pos.Y = p.Y
	}
	if navWorld.Load() != nil {
		probe := out.pos
		if !p.HasY {
			probe.Y = 1e6
		}
		y, ok := navArrivalHeight(out.bucket, probe)
		if !ok {
			return nil, control.BadRequest(fmt.Sprintf("position: (%g, %g) in region %d is not on the navigation mesh", p.X, p.Z, region))
		}
		if !p.HasY {
			out.pos.Y = y
		}
	}
	return out, nil
}

// tellCharacter is the running game's half of a change to a character in
// the world, in the original's order where one is known (tellExpReturned's:
// 0x3054, the level-up, 0x3056), then the gold, the skill points, the stats
// and the place.
func (w *ctlWrites) tellCharacter(ctx context.Context, e world.Entity, c *character.Character, p charPlan) {
	hub := hubOfChar(w.d.Hub, c.ID)
	sess := e.Session
	if p.level != c.Level {
		hub.SetLevel(c.ID, p.level)
		if mp := w.d.GM.Mana; mp != nil {
			maxMP := character.MaxMPWith(p.intel, p.level, character.BonusOf(c.ID))
			if p.levelUp != nil {
				mp.Refill(c.ID, maxMP)
			} else if cur, ok := mp.Peek(c.ID); ok && cur > maxMP {
				mp.Set(c.ID, maxMP)
			}
		}
		gearChanged(ctx, hub, c.ID)
	}
	if p.levelUp != nil {
		announceLevelUp(hub, c.ID, p.levelUp, w.d.GM.Chars)
		_ = sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: p.levelUp.Encode()})
	}
	if p.expAdded > 0 {
		g := charmsg.ExpGain{Exp: p.expAdded}
		if p.levelUp != nil {
			g.LevelUp, g.StatPoints = true, uint16(p.levelUp.StatPoints)
		}
		sendExpGainTo(sess, g)
	}
	if p.goldDelta != 0 {
		tellGold(ctx, w.d.GM.Chars, w.d.Hub, c.ID, false)
	}
	if p.spDelta != 0 {
		if total, err := w.d.GM.Skills.SkillPoints(ctx, c.ID); err == nil {
			_ = sess.Send(&proto.Packet{Opcode: charmsg.OpCharInfo, Data: charmsg.EncodeSkillPoints(uint32(total), false)})
		}
	}
	if p.leveling || p.goldDelta != 0 || p.spDelta != 0 {
		pushOwnerStats(c.ID)
	}
	switch {
	case p.town:
		if _, err := warpHome(ctx, sess, w.d.GM.Equip, w.d.GM.Chars, w.d.Hub, w.d.GM.Berserk, "control api"); err != nil {
			slog.Warn("control api: return to town failed", "character_id", c.ID, "err", err)
		}
	case p.place != nil:
		pl := p.place
		armReturnGuard(sess, pl.zone, pl.pos, time.Now())
		moved, err := warpVia(ctx, sess, w.d.GM.Equip, w.d.GM.Chars, w.d.Hub, w.d.GM.Berserk, pl.zone, pl.bucket, pl.pos, pl.frame, "control api")
		if arrived, in := w.d.Hub.For(sess).EntityBySession(sess.ID()); moved && in {
			bindReturnGuard(sess, arrived.Arrival)
		} else {
			sess.Set(returnGuardKey, (*returnGuard)(nil))
		}
		if err != nil {
			slog.Warn("control api: moving a character failed", "character_id", c.ID, "err", err)
		}
	}
}

// characterValues fills out's values from the stores and, for a character
// in the world, its place now.
func (w *ctlWrites) characterValues(ctx context.Context, out control.CharacterPatchResult, e world.Entity, online bool) (control.CharacterPatchResult, error) {
	c, err := w.d.GM.Chars.GetByID(ctx, out.CharacterID)
	if err != nil {
		return out, err
	}
	out.Name = c.Name
	v := control.CharacterValues{Level: c.Level, Exp: c.Exp, Gold: c.Gold, StatPoints: c.StatPoints}
	if w.d.GM.Skills != nil {
		v.SP, _ = w.d.GM.Skills.SkillPoints(ctx, c.ID)
	}
	if online {
		if now, ok := w.inWorld(c.ID); ok {
			e = now
		}
		if pl, ok := entityLocal(e); ok {
			zone := e.Zone
			if p, known := placeOf(e.Session); known {
				zone = p.zone
			}
			v.Position = &control.PositionJSON{Zone: zone, Region: pl.Region, X: pl.X, Y: *pl.Y, Z: pl.Z}
		}
	} else {
		v.Position = storedPlace(c)
	}
	w.values944(ctx, &v, c, online)
	out.Values = v
	return out, nil
}

// storedPlace is a stored row's place as the reads name one (round 927:
// worldmap.LocalOf, the reads' own "local").
func storedPlace(c *character.Character) *control.PositionJSON {
	if c.Zone == "" {
		return nil
	}
	l, ok := worldmap.LocalOf(c.Zone, c.Frame, c.PosX, c.PosY, c.PosZ)
	if !ok {
		return &control.PositionJSON{Zone: c.Zone, X: c.PosX, Y: c.PosY, Z: c.PosZ}
	}
	return &control.PositionJSON{Zone: c.Zone, Region: l.Region, X: l.X, Y: *l.Y, Z: l.Z}
}

// characterChanges are the fields that differ between a and b.
func characterChanges(a, b control.CharacterValues) []events.Change {
	var out []events.Change
	add := func(field string, from, to any) { out = append(out, events.Change{Field: field, From: from, To: to}) }
	if a.Level != b.Level {
		add("level", a.Level, b.Level)
	}
	if a.Exp != b.Exp {
		add("exp", a.Exp, b.Exp)
	}
	if a.SP != b.SP {
		add("sp", a.SP, b.SP)
	}
	if a.Gold != b.Gold {
		add("gold", a.Gold, b.Gold)
	}
	if a.StatPoints != b.StatPoints {
		add("stat_points", a.StatPoints, b.StatPoints)
	}
	if !samePlace(a.Position, b.Position) {
		add("position", a.Position, b.Position)
	}
	return out
}

func samePlace(a, b *control.PositionJSON) bool {
	if a == nil || b == nil {
		return a == b
	}
	near := func(x, y float64) bool { return math.Abs(x-y) < 0.5 }
	return a.Zone == b.Zone && a.Region == b.Region && near(a.X, b.X) && near(a.Z, b.Z)
}

// ---- item takes ---------------------------------------------------------------

// itemName is an item's code, "" when the table does not have it.
func (w *ctlWrites) itemName(ctx context.Context, id int64) string {
	if w.d.GM == nil || w.d.GM.Items == nil {
		return ""
	}
	if it, err := w.d.GM.Items.GetItem(ctx, id); err == nil && it != nil {
		return it.CodeName
	}
	return ""
}

func (w *ctlWrites) take(ctx context.Context, r control.TakeRequest) (control.TakeResult, error) {
	switch r.Container {
	case "inventory":
		return w.takeBag(ctx, r)
	case "equipment":
		return w.takeWorn(ctx, r)
	case "storage":
		return w.takeWarehouse(ctx, r)
	case "guild_storage":
		return w.takeGuildChest(ctx, r)
	}
	return control.TakeResult{}, control.BadRequest("no such container " + r.Container)
}

// takeCount is how many of a slot holding have a take of count removes (0:
// all), or the refusal.
func takeCount(have, count, slot int) (int, error) {
	if count == 0 {
		return have, nil
	}
	if count > have {
		return 0, control.RefusedAs("not_enough", fmt.Sprintf("slot %d holds %d; nothing was taken", slot, have))
	}
	return count, nil
}

func (w *ctlWrites) takeBag(ctx context.Context, r control.TakeRequest) (control.TakeResult, error) {
	out := control.TakeResult{Container: r.Container, Slot: r.Slot, Character: r.Owner, Source: "stored"}
	inv := w.d.GM.Inv
	e, online := w.inWorld(r.CharacterID)
	if online {
		out.Source = "live"
		out.Account, _ = AuthenticatedUsername(e.Session)
	}
	if w.d.Trades != nil && w.d.Trades.Busy(r.CharacterID) {
		return out, control.RefusedAs("trading", r.Owner+" is in a trade; its bag is held until the trade ends")
	}
	if cosItemOut(ctx, r.CharacterID, r.Slot) {
		return out, control.RefusedAs("pet_out", fmt.Sprintf("slot %d is the summon item of a pet that is out", r.Slot))
	}
	runner := txn.For(inv)
	err := runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		slots, err := inv.List(ctx, r.CharacterID)
		if err != nil {
			return err
		}
		held := findSlot(slots, r.Slot)
		if held == nil {
			return control.NotFound(fmt.Sprintf("%s's bag slot %d is empty", r.Owner, r.Slot))
		}
		n, err := takeCount(held.Quantity, r.Count, r.Slot)
		if err != nil {
			return err
		}
		if _, err := inventory.Take(ctx, inv, r.CharacterID, r.Slot, n, held.ItemID, held.Instance()); err != nil {
			return err
		}
		out.RefID, out.Count, out.Plus, out.Left = held.ItemID, n, int(held.OptLevel), held.Quantity-n
		return nil
	})
	err = settle(ctx, runner, r.Claim, err)
	if errors.Is(err, txn.ErrAlreadyApplied) {
		out.Duplicate = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Code = w.itemName(ctx, out.RefID)
	if online {
		if out.Left == 0 {
			// The server's own removal of a bag slot (MEASURED, fgw.go).
			_ = e.Session.Send(&proto.Packet{Opcode: OpItemMoveResult,
				Data: []byte{itemOpOK, ItemMoveConsumed, byte(r.Slot + ItemWireBagOffset), itemConsumedReason}})
		} else if slots, err := inv.List(ctx, r.CharacterID); err == nil {
			// Part of a stack (OURS): the bag again, as round 921's grant.
			_ = e.Session.Send(&proto.Packet{Opcode: OpInventoryListResult,
				Data: bagListResult(ctx, inv, r.CharacterID, slots, w.d.GM.Items).Encode()})
		}
	}
	return out, nil
}

func findSlot(slots []inventory.Slot, index int) *inventory.Slot {
	for i := range slots {
		if slots[i].Index == index && slots[i].Quantity > 0 {
			return &slots[i]
		}
	}
	return nil
}

func (w *ctlWrites) takeWorn(ctx context.Context, r control.TakeRequest) (control.TakeResult, error) {
	out := control.TakeResult{Container: r.Container, Slot: r.Slot, Character: r.Owner, Source: "stored"}
	eq := w.d.GM.Equip
	ammo, ok := eq.(equipment.AmmoStore)
	if eq == nil || !ok {
		return out, control.Unavailable("the equipment takes (the equipment store cannot remove a worn item)")
	}
	e, online := w.inWorld(r.CharacterID)
	if online {
		out.Source = "live"
		out.Account, _ = AuthenticatedUsername(e.Session)
	}
	if w.d.Trades != nil && w.d.Trades.Established(r.CharacterID) {
		return out, control.RefusedAs("trading", r.Owner+" is in a trade; its equipment is held until the trade ends")
	}
	slot := equipment.Slot(r.Slot)
	if slot == equipment.SlotJobSuit {
		out.Container = "job_slot"
		if inJobMode(ctx, r.CharacterID) {
			return out, control.RefusedAs("job_mode", r.Owner+" is wearing its job suit in job mode; the suit comes off when the job mode ends")
		}
	}
	runner := txn.For(eq, w.d.GM.Inv)
	err := runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		worn, err := eq.Get(ctx, r.CharacterID)
		if err != nil {
			return err
		}
		var held *equipment.Equipped
		for i := range worn {
			if worn[i].Slot == slot {
				held = &worn[i]
			}
		}
		if held == nil {
			return control.NotFound(fmt.Sprintf("%s wears nothing in equipment slot %d", r.Owner, r.Slot))
		}
		n, err := takeCount(held.Count(), r.Count, r.Slot)
		if err != nil {
			return err
		}
		if n < held.Count() {
			left, err := ammo.SpendWorn(ctx, r.CharacterID, slot, n)
			if err != nil {
				return err
			}
			out.Left = left
		} else if err := ammo.DiscardWorn(ctx, r.CharacterID, slot); err != nil {
			return err
		}
		out.RefID, out.Count, out.Plus = held.ItemID, n, int(held.OptLevel)
		return nil
	})
	err = settle(ctx, runner, r.Claim, err)
	if errors.Is(err, txn.ErrAlreadyApplied) {
		out.Duplicate = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Code = w.itemName(ctx, out.RefID)
	if online {
		// As an unequip (handleUnequip): the worn list again, 0x3039 to the
		// zone, the gear counted again.
		hub := hubOfChar(w.d.Hub, r.CharacterID)
		live := context.WithoutCancel(ctx)
		if out.Left == 0 {
			gearSlotChanged(r.CharacterID, slot)
		}
		character.InvalidateBonus(r.CharacterID)
		gearChanged(live, hub, r.CharacterID)
		clampHP(live, w.d.GM.Chars, r.CharacterID)
		_ = sendWornList(live, e.Session, eq, w.d.GM.Items, r.CharacterID)
		if out.Left == 0 {
			broadcastUnworn(hub, r.CharacterID, slot, out.RefID)
		}
		pushOwnerStats(r.CharacterID)
	}
	return out, nil
}

func (w *ctlWrites) takeWarehouse(ctx context.Context, r control.TakeRequest) (control.TakeResult, error) {
	out := control.TakeResult{Container: r.Container, Slot: r.Slot, Account: r.Owner}
	st, gold := w.d.Warehouse, w.d.StorageGold
	if st == nil || (r.Gold > 0 && gold == nil) {
		return out, control.Unavailable("the account storage")
	}
	runner := txn.For(st, gold)
	err := runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		if r.Gold > 0 {
			if err := gold.DeductStorageGold(ctx, r.AccountID, r.Gold); err != nil {
				if errors.Is(err, account.ErrInsufficientStorageGold) {
					have, _ := gold.StorageGold(ctx, r.AccountID)
					return control.RefusedAs("not_enough_gold", fmt.Sprintf("%s's storage holds %d gold; nothing was taken", r.Owner, have))
				}
				return err
			}
			out.Gold = r.Gold
			return nil
		}
		slots, err := st.List(ctx, r.AccountID)
		if err != nil {
			return err
		}
		held := findSlot(slots, r.Slot)
		if held == nil {
			return control.NotFound(fmt.Sprintf("%s's storage slot %d is empty", r.Owner, r.Slot))
		}
		n, err := takeCount(held.Quantity, r.Count, r.Slot)
		if err != nil {
			return err
		}
		if _, err := inventory.Take(ctx, st, r.AccountID, r.Slot, n, held.ItemID, held.Instance()); err != nil {
			return err
		}
		out.RefID, out.Count, out.Plus, out.Left = held.ItemID, n, int(held.OptLevel), held.Quantity-n
		return nil
	})
	err = settle(ctx, runner, r.Claim, err)
	if errors.Is(err, txn.ErrAlreadyApplied) {
		out.Duplicate = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if gold != nil {
		out.GoldLeft, _ = gold.StorageGold(ctx, r.AccountID)
	}
	out.Code = w.itemName(ctx, out.RefID)
	out.Refreshed = w.refreshWarehouse(context.WithoutCancel(ctx), r.AccountID)
	return out, nil
}

// refreshWarehouse sends the account's character in the world its warehouse
// and its gold again (OURS: OpenSRO's warehouse messages are its own, and the
// client takes a list it did not ask for as the warehouse now). It answers
// how many were told (0 or 1).
func (w *ctlWrites) refreshWarehouse(ctx context.Context, accountID int64) int {
	if w.d.Online == nil || w.d.Hub == nil || w.d.Warehouse == nil {
		return 0
	}
	sess, ok := w.d.Online.Session(accountID)
	if !ok {
		return 0
	}
	e, in := w.d.Hub.For(sess).EntityBySession(sess.ID())
	if !in {
		return 0
	}
	slots, err := w.d.Warehouse.List(ctx, accountID)
	if err != nil {
		return 0
	}
	capacity := storage.CapacityOf(w.d.ChestSizes)(ctx, accountID)
	if w.d.ChestSizes == nil {
		capacity = w.d.Warehouse.Capacity()
	}
	snaps := make([]InventorySlotSnapshot, len(slots))
	for i, sl := range slots {
		snaps[i] = InventorySlotSnapshot{Slot: sl.Index, ItemID: sl.ItemID, Quantity: sl.Quantity}
	}
	var items ItemLookup
	if w.d.GM != nil && w.d.GM.Items != nil {
		items = w.d.GM.Items
	}
	result := &StorageListResult{InventoryListResult: InventoryListResult{Slots: snaps}, Capacity: capacity,
		Infos: slotItemInfos(ctx, slots, items)}
	rest := result.splitInfos()
	_ = sess.Send(&proto.Packet{Opcode: OpStorageListResult, Data: result.Encode()})
	for _, data := range EncodeItemInfoMore(ItemInfoWarehouse, rest) {
		_ = sess.Send(&proto.Packet{Opcode: OpItemInfoMore, Data: data})
	}
	if w.d.StorageGold != nil && w.d.GM != nil {
		stored, err1 := w.d.StorageGold.StorageGold(ctx, accountID)
		c, err2 := w.d.GM.Chars.GetByID(ctx, e.CharacterID)
		if err1 == nil && err2 == nil {
			_ = sess.Send(&proto.Packet{Opcode: OpStorageGoldResult, Data: (&StorageGoldResult{OK: true, Carried: c.Gold, Stored: stored}).Encode()})
		}
	}
	return 1
}

// guildChestHeld is the refusal while a member uses the guild's storage
// (READ: the original refuses the guild's own requests then, 0x4c48 with the
// holder's name -- s:0x5c60e6, s:0x5c68b6).
func guildChestHeld(guildID int64, name string) error {
	if _, holder := GuildStorageHolder(guildID); holder != "" {
		return control.RefusedAs("storage_in_use", fmt.Sprintf("%s has %s's guild storage open; try again when it is closed", holder, name))
	}
	return nil
}

func (w *ctlWrites) takeGuildChest(ctx context.Context, r control.TakeRequest) (control.TakeResult, error) {
	out := control.TakeResult{Container: r.Container, Slot: r.Slot, Guild: &events.Ref{ID: r.GuildID, Name: r.Owner}}
	st, gold := w.d.GuildChest, w.d.GuildGold
	if st == nil || (r.Gold > 0 && gold == nil) {
		return out, control.Unavailable("the guild storage")
	}
	if err := guildChestHeld(r.GuildID, r.Owner); err != nil {
		return out, err
	}
	runner := txn.For(st, gold)
	err := runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		if r.Gold > 0 {
			if err := gold.TakeGold(ctx, r.GuildID, r.Gold); err != nil {
				if errors.Is(err, guildstorage.ErrNotEnoughGold) {
					have, _ := gold.Gold(ctx, r.GuildID)
					return control.RefusedAs("not_enough_gold", fmt.Sprintf("%s's guild storage holds %d gold; nothing was taken", r.Owner, have))
				}
				return err
			}
			out.Gold = r.Gold
			return nil
		}
		slots, err := st.List(ctx, r.GuildID)
		if err != nil {
			return err
		}
		held := findSlot(slots, r.Slot)
		if held == nil {
			return control.NotFound(fmt.Sprintf("%s's guild storage slot %d is empty", r.Owner, r.Slot))
		}
		n, err := takeCount(held.Quantity, r.Count, r.Slot)
		if err != nil {
			return err
		}
		if _, err := inventory.Take(ctx, st, r.GuildID, r.Slot, n, held.ItemID, held.Instance()); err != nil {
			return err
		}
		out.RefID, out.Count, out.Plus, out.Left = held.ItemID, n, int(held.OptLevel), held.Quantity-n
		return nil
	})
	err = settle(ctx, runner, r.Claim, err)
	if errors.Is(err, txn.ErrAlreadyApplied) {
		out.Duplicate = true
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if gold != nil {
		out.GoldLeft, _ = gold.Gold(ctx, r.GuildID)
	}
	out.Code = w.itemName(ctx, out.RefID)
	return out, nil
}

// ---- storage gives --------------------------------------------------------------

// giveItem is the item a give names, checked as round 921's grant checks
// one: in the table, the count within its stack, a plus only on equipment
// and no higher than max_plus.
func (w *ctlWrites) giveItem(ctx context.Context, want string, count, plus int) (*refdata.Item, error) {
	if w.d.GM == nil || w.d.GM.Items == nil {
		return nil, control.Unavailable("the storage gives (no item table)")
	}
	it, err := controlItemRef(ctx, w.d.GM.Items, want)
	if err != nil {
		return nil, err
	}
	if stack := max(it.MaxStack, 1); count > stack {
		return nil, control.BadRequest(fmt.Sprintf("count %d: %s stacks to %d", count, it.CodeName, stack))
	}
	if plus > 0 {
		if it.TypeID1 != 3 || it.TypeID2 != 1 {
			return nil, control.BadRequest(fmt.Sprintf("plus %d: %s is not equipment and takes no plus", plus, it.CodeName))
		}
		if mp := settings.Get().MaxPlus; plus > mp {
			return nil, control.BadRequest(fmt.Sprintf("plus %d: this server's highest plus is %d (max_plus)", plus, mp))
		}
	}
	return it, nil
}

// addCounted puts count of it into owner's container as the bag grant does
// (AddItem, the plus on a new slot), and answers the slots it went to; a
// slot at or past capacity (capacity > 0) refuses it whole.
func addCounted(ctx context.Context, st inventory.Store, owner int64, it *refdata.Item, count, plus, capacity int) ([]int, error) {
	before, err := st.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	held := make(map[int]inventory.Slot, len(before))
	for _, sl := range before {
		held[sl.Index] = sl
	}
	if err := st.AddItem(ctx, owner, it.ID, count); err != nil {
		return nil, err
	}
	after, err := st.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	var slots []int
	for _, sl := range after {
		old, was := held[sl.Index]
		if sl.ItemID != it.ID || (was && old.ItemID == sl.ItemID && old.Quantity == sl.Quantity) {
			continue
		}
		if capacity > 0 && sl.Index >= capacity {
			return nil, inventory.ErrNoRoom
		}
		slots = append(slots, sl.Index)
		if plus > 0 && !was {
			inst := sl.Instance()
			inst.OptLevel = uint8(plus)
			if err := st.SetInstance(ctx, owner, sl.Index, inst); err != nil {
				return nil, err
			}
		}
	}
	return slots, nil
}

func (w *ctlWrites) give(ctx context.Context, r control.StorageGiveRequest) (control.StorageGiveResult, error) {
	out := control.StorageGiveResult{Container: r.Container}
	var st inventory.Store
	var owner int64
	var gold func(ctx context.Context) error
	var goldNow func(ctx context.Context) (int64, error)
	capacity := 0
	switch r.Container {
	case "storage":
		out.Account, owner, st = r.Owner, r.AccountID, w.d.Warehouse
		if g := w.d.StorageGold; g != nil {
			gold = func(ctx context.Context) error { return g.AddStorageGold(ctx, r.AccountID, r.Gold) }
			goldNow = func(ctx context.Context) (int64, error) { return g.StorageGold(ctx, r.AccountID) }
		}
	case "guild_storage":
		out.Guild, owner, st = &events.Ref{ID: r.GuildID, Name: r.Owner}, r.GuildID, w.d.GuildChest
		if g := w.d.GuildGold; g != nil {
			gold = func(ctx context.Context) error { return g.AddGold(ctx, r.GuildID, r.Gold) }
			goldNow = func(ctx context.Context) (int64, error) { return g.Gold(ctx, r.GuildID) }
		}
		if err := guildChestHeld(r.GuildID, r.Owner); err != nil {
			return out, err
		}
		if w.d.Guilds != nil {
			g, err := w.d.Guilds.Get(ctx, r.GuildID)
			if err != nil {
				return out, err
			}
			capacity = guildstorage.Capacity(g.Level)
			if capacity <= 0 && r.Gold == 0 {
				return out, control.RefusedAs("no_storage", fmt.Sprintf("%s is level %d: its guild storage opens at level %d", r.Owner, g.Level, guildstorage.MinLevel))
			}
		}
	}
	if st == nil || (r.Gold > 0 && gold == nil) {
		return out, control.Unavailable("the " + r.Container + " gives")
	}
	var it *refdata.Item
	if r.Gold == 0 {
		var err error
		if it, err = w.giveItem(ctx, r.Item, r.Count, r.Plus); err != nil {
			return out, err
		}
		if r.Container == "guild_storage" && !guildstorage.Storable(it) {
			return out, control.RefusedAs("not_storable", it.CodeName+" cannot be kept in a guild storage")
		}
		out.RefID, out.Code, out.Count, out.Plus = it.ID, it.CodeName, r.Count, r.Plus
	} else {
		if cur, err := goldNow(ctx); err == nil && cur > math.MaxInt64-r.Gold {
			return out, control.BadRequest("gold: the stored gold would pass 9223372036854775807")
		}
		out.Gold = r.Gold
	}
	var goldStore any
	if r.Container == "storage" {
		goldStore = w.d.StorageGold
	} else {
		goldStore = w.d.GuildGold
	}
	runner := txn.For(st, goldStore)
	err := runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		if r.Gold > 0 {
			return gold(ctx)
		}
		slots, err := addCounted(ctx, st, owner, it, r.Count, r.Plus, capacity)
		out.Slots = slots
		return err
	})
	err = settle(ctx, runner, r.Claim, err)
	switch {
	case errors.Is(err, txn.ErrAlreadyApplied):
		out.Slots, out.Duplicate = nil, true
		return out, nil
	case errors.Is(err, inventory.ErrNoRoom), errors.Is(err, inventory.ErrInvalidSlot):
		return out, control.RefusedAs("storage_full", fmt.Sprintf("no room in %s's %s for %d x %s: nothing was given",
			r.Owner, map[string]string{"storage": "storage", "guild_storage": "guild storage"}[r.Container], r.Count, out.Code))
	case err != nil:
		return out, err
	}
	if goldNow != nil {
		out.GoldAfter, _ = goldNow(ctx)
	}
	if r.Container == "storage" {
		out.Refreshed = w.refreshWarehouse(context.WithoutCancel(ctx), r.AccountID)
	}
	return out, nil
}

// ---- guilds ------------------------------------------------------------------------

// guildTold is how many of g's members are in the world.
func (w *ctlWrites) guildTold(g *guild.Guild) int {
	n := 0
	for _, m := range g.Members {
		if _, ok := w.inWorld(m.CharacterID); ok {
			n++
		}
	}
	return n
}

// toMembers sends op/data to g's members in the world.
func (w *ctlWrites) toMembers(g *guild.Guild, op uint16, data []byte) {
	if g == nil || w.d.Hub == nil {
		return
	}
	for _, m := range g.Members {
		if e, ok := w.inWorld(m.CharacterID); ok {
			sendGuild(e.Session, op, data)
		}
	}
}

func guildValues(g *guild.Guild, gold int64) control.GuildValues {
	return control.GuildValues{Name: g.Name, Notice: control.Notice{Title: g.NoticeTitle, Body: g.NoticeBody}, Level: g.Level,
		GP: g.GatheredSP, StorageGold: gold}
}

func (w *ctlWrites) patchGuild(ctx context.Context, r control.GuildPatch) (control.GuildPatchResult, error) {
	var out control.GuildPatchResult
	admin, ok := w.d.Guilds.(guild.AdminStore)
	if !ok {
		return out, control.Unavailable("the guild changes (the guild store keeps none)")
	}
	g, err := w.d.Guilds.Get(ctx, r.GuildID)
	if err != nil {
		return out, err
	}
	out.Guild = events.Ref{ID: g.ID, Name: g.Name}
	var gold int64
	if w.d.GuildGold != nil {
		gold, _ = w.d.GuildGold.Gold(ctx, g.ID)
	}
	if r.Claim != "" {
		if ok, err := txn.For(w.d.GuildGold, w.ledgerStore()).Applied(ctx, r.Claim); err == nil && ok {
			out.Duplicate, out.Values = true, guildValues(g, gold)
			return out, nil
		}
	}
	before := guildValues(g, gold)
	// The checks, before anything is written.
	if r.Name != nil && *r.Name != g.Name {
		if !guild.ValidName(*r.Name) {
			return out, control.BadRequest(fmt.Sprintf("name: %d..%d bytes (the game's guild name rule)", guild.MinNameLength, guild.MaxNameLength))
		}
		if !NameFilter().NameOK(*r.Name) {
			return out, control.RefusedAs("name_not_allowed", "the name filter refuses "+strconv.Quote(*r.Name)+" (the game's 0x4c19)")
		}
	}
	if r.Notice != nil {
		switch guild.CheckNotice(r.Notice.Title, r.Notice.Body) {
		case guild.ErrNoticeTitle:
			return out, control.BadRequest(fmt.Sprintf("notice.title: 1..%d bytes", guild.NoticeTitleMaxBytes))
		case guild.ErrNoticeBody:
			return out, control.BadRequest(fmt.Sprintf("notice.body: 1..%d bytes", guild.NoticeBodyMaxBytes))
		}
		if guild.NoticeQuoteRefused(r.Notice.Title) || guild.NoticeQuoteRefused(r.Notice.Body) {
			return out, control.BadRequest(`notice: no ' or " (the game drops a notice with one)`)
		}
	}
	level, gp := g.Level, g.GatheredSP
	if r.Level != nil {
		v, ok := r.Level.Apply(int64(g.Level))
		if !ok || v < guild.FoundingLevel || v > guild.MaxLevel {
			return out, control.BadRequest(fmt.Sprintf("level: %d..%d", guild.FoundingLevel, guild.MaxLevel))
		}
		level = int(v)
		if level < g.Level {
			if n := len(g.Members); n > guild.MaxMembersFor(level) {
				return out, control.RefusedAs("too_many_members", fmt.Sprintf("%s has %d members; level %d holds %d", g.Name, n, level, guild.MaxMembersFor(level)))
			}
			if w.d.GuildChest != nil {
				slots, err := w.d.GuildChest.List(ctx, g.ID)
				if err != nil {
					return out, err
				}
				for _, sl := range slots {
					if sl.Quantity > 0 && sl.Index >= guildstorage.Capacity(level) {
						return out, control.RefusedAs("storage_over_capacity", fmt.Sprintf(
							"%s's guild storage holds an item in slot %d; level %d keeps %d slots", g.Name, sl.Index, level, guildstorage.Capacity(level)))
					}
				}
			}
		}
	}
	if r.GP != nil {
		v, ok := r.GP.Apply(g.GatheredSP)
		if !ok || v > MaxGuildGP {
			return out, control.BadRequest(fmt.Sprintf("gp: 0..%d (a dword in the game)", uint32(MaxGuildGP)))
		}
		gp = v
	}
	var goldDelta int64
	if r.StorageGold != nil {
		if w.d.GuildGold == nil {
			return out, control.Unavailable("the guild storage gold")
		}
		v, ok := r.StorageGold.Apply(gold)
		if !ok {
			return out, control.BadRequest("storage_gold: 0..9223372036854775807")
		}
		if v < gold && !r.GoldTake {
			return out, control.Disabled("items.take")
		}
		if v != gold {
			if err := guildChestHeld(g.ID, g.Name); err != nil {
				return out, err
			}
		}
		goldDelta = v - gold
	}
	runner := txn.For(w.d.GuildGold, w.ledgerStore())
	after := g
	err = runner.Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, r.Claim); err != nil {
			return err
		}
		if r.Name != nil && *r.Name != g.Name {
			ng, err := admin.RenameGuild(ctx, g.ID, *r.Name)
			if errors.Is(err, guild.ErrNameTaken) {
				return control.RefusedAs("name_taken", "another guild is named "+strconv.Quote(*r.Name)+" (the game's 0x4c1a)")
			}
			if err != nil {
				return err
			}
			after = ng
		}
		if r.Notice != nil && (r.Notice.Title != g.NoticeTitle || r.Notice.Body != g.NoticeBody) {
			ng, err := admin.SetGuildNotice(ctx, g.ID, r.Notice.Title, r.Notice.Body)
			if err != nil {
				return err
			}
			after = ng
		}
		if level != g.Level || gp != g.GatheredSP {
			ng, err := admin.SetLevelGP(ctx, g.ID, level, gp)
			if err != nil {
				return err
			}
			after = ng
		}
		switch {
		case goldDelta > 0:
			return w.d.GuildGold.AddGold(ctx, g.ID, goldDelta)
		case goldDelta < 0:
			if err := w.d.GuildGold.TakeGold(ctx, g.ID, -goldDelta); err != nil {
				if errors.Is(err, guildstorage.ErrNotEnoughGold) {
					return control.RefusedAs("gold_changed", g.Name+"'s storage gold changed while this ran; nothing was changed")
				}
				return err
			}
		}
		return nil
	})
	err = settle(ctx, runner, r.Claim, err)
	if errors.Is(err, txn.ErrAlreadyApplied) {
		out.Duplicate, out.Values = true, before
		return out, nil
	}
	if err != nil {
		return out, err
	}
	live := context.WithoutCancel(ctx)
	if fresh, err := w.d.Guilds.Get(live, g.ID); err == nil {
		after = fresh
	}
	if w.d.GuildGold != nil {
		gold, _ = w.d.GuildGold.Gold(live, g.ID)
	}
	out.Values = guildValues(after, gold)
	out.Guild = events.Ref{ID: after.ID, Name: after.Name}
	out.Changes = guildChanges(before, out.Values)
	w.tellGuild(live, g, after, out.Values, before)
	out.Told = w.guildTold(after)
	return out, nil
}

// tellGuild sends the members in the world what changed: 0x38F5 type 5 with
// the changed fields' bits (READ guildWnd FUN_005b7b80 reads the name 0x02,
// the level 0x04, the GP 0x08 and the notice 0x10), each member's guild
// line again for a new name (its plate), and the union's record for a
// union guild renamed.
func (w *ctlWrites) tellGuild(ctx context.Context, was, g *guild.Guild, now, before control.GuildValues) {
	var mask byte
	if now.Name != before.Name {
		mask |= guild.GuildFieldName
	}
	if now.Notice != before.Notice {
		mask |= guild.GuildFieldNotice
	}
	if now.Level != before.Level {
		mask |= guild.GuildFieldLevel
	}
	if now.GP != before.GP {
		mask |= guild.GuildFieldGP
	}
	if mask != 0 {
		w.toMembers(g, guild.OpUpdate, guild.EncodeGuildFields(mask, g))
	}
	if now.Name != before.Name {
		for _, m := range g.Members {
			refreshGuildPlate(w.d.Hub, m.CharacterID, g)
		}
		if u := unionOfGuild(ctx, g.ID); u != nil {
			toGuildMembers(unionGuilds(ctx, u.GuildIDs()), guild.OpUnionInfo, guild.EncodeUnionInfo(u, unionEntries(ctx, u)))
		}
	}
	_ = was
}

func guildChanges(a, b control.GuildValues) []events.Change {
	var out []events.Change
	add := func(field string, from, to any) { out = append(out, events.Change{Field: field, From: from, To: to}) }
	if a.Name != b.Name {
		add("name", a.Name, b.Name)
	}
	if a.Notice != b.Notice {
		add("notice", a.Notice, b.Notice)
	}
	if a.Level != b.Level {
		add("level", a.Level, b.Level)
	}
	if a.GP != b.GP {
		add("gp", a.GP, b.GP)
	}
	if a.StorageGold != b.StorageGold {
		add("storage_gold", a.StorageGold, b.StorageGold)
	}
	return out
}

// claimAfter writes a guild or union operation's ledger key once it is done
// (those stores join no transaction); a failure is logged: the in-process
// answer keeps the request id, and a retry after a restart meets the game's
// own refusal.
func (w *ctlWrites) claimAfter(ctx context.Context, key string) {
	if key == "" {
		return
	}
	err := txn.For(w.d.GuildGold, w.ledgerStore()).Run(context.WithoutCancel(ctx), func(ctx context.Context) error {
		return txn.Claim(ctx, key)
	})
	if err != nil && !errors.Is(err, txn.ErrAlreadyApplied) {
		slog.Warn("control api: the ledger key was not written", "err", err)
	}
}

// applied reports whether key's operation was done before.
func (w *ctlWrites) applied(ctx context.Context, key string) bool {
	if key == "" {
		return false
	}
	ok, err := txn.For(w.d.GuildGold, w.ledgerStore()).Applied(ctx, key)
	return err == nil && ok
}

func (w *ctlWrites) ledgerStore() any {
	if w.d.GM != nil {
		return w.d.GM.Chars
	}
	return nil
}

func (w *ctlWrites) manageGuild(ctx context.Context, r control.GuildManageRequest) (control.GuildManageResult, error) {
	var out control.GuildManageResult
	g, err := w.d.Guilds.Get(ctx, r.GuildID)
	if err != nil {
		return out, err
	}
	out.Guild = events.Ref{ID: g.ID, Name: g.Name}
	out.Character = r.Character
	if w.applied(ctx, r.Claim) {
		out.Duplicate = true
		return out, nil
	}
	ops := guildOpsDeps{chars: w.ledgerChars(), guilds: w.d.Guilds, hub: w.d.Hub}
	live := context.WithoutCancel(ctx)
	switch r.Op {
	case control.OpKick:
		if !isMember(g, r.CharacterID) {
			return out, control.RefusedAs("not_member", r.Character+" is not a member of "+g.Name+" (the game's 0x4c1d)")
		}
		if r.CharacterID == g.LeaderID {
			return out, control.RefusedAs("is_master", r.Character+" is "+g.Name+"'s master and cannot be expelled (the game's 0x4c1f); hand the guild over first")
		}
		if holder, _ := GuildStorageHolder(g.ID); holder == r.CharacterID {
			return out, control.RefusedAs("storage_in_use", r.Character+" has the guild storage open (the game's 0x4c48)")
		}
		if code := guildVoteBlocks(g.ID, r.CharacterID, true); code != 0 {
			return out, control.RefusedAs("vote_running", fmt.Sprintf("%s is on a running vote's list (the game's 0x%x)", r.Character, code))
		}
		if _, err := w.d.Guilds.Remove(live, r.CharacterID); err != nil {
			if errors.Is(err, guild.ErrIsMaster) {
				return out, control.RefusedAs("is_master", r.Character+" is the master")
			}
			if errors.Is(err, guild.ErrNotInGuild) {
				return out, control.RefusedAs("not_member", r.Character+" is not a member of "+g.Name)
			}
			return out, err
		}
		// As the game's expel (removeMember): 0x38F5 type 3 {id, 2} to the
		// members in the world, the expelled one included, its guild line
		// dropped, its penalty.
		w.toMembers(g, guild.OpUpdate, guild.EncodeMemberRemoved(r.CharacterID, guild.RemovedExpelled))
		refreshGuildPlate(w.d.Hub, r.CharacterID, nil)
		ops.penalize(live, r.CharacterID)
		out.Told = w.guildTold(g)
	case control.OpMaster:
		if r.CharacterID == g.LeaderID {
			return out, control.RefusedAs("already_master", r.Character+" is "+g.Name+"'s master already")
		}
		if !isMember(g, r.CharacterID) {
			return out, control.RefusedAs("not_member", r.Character+" is not a member of "+g.Name+" (the game's 0x4c1d)")
		}
		if voteOfGuild(g.ID) != nil {
			return out, control.RefusedAs("vote_running", "a master-release vote is running in "+g.Name+" (the game's 0x4c1e)")
		}
		from, _ := memberOf(g, g.LeaderID)
		after, err := ops.handOver(live, g, r.CharacterID, nil)
		if err != nil {
			if errors.Is(err, guild.ErrNotInGuild) {
				return out, control.RefusedAs("not_member", r.Character+" is not a member of "+g.Name)
			}
			return out, err
		}
		to, _ := memberOf(after, r.CharacterID)
		out.From, out.To = from.Name, to.Name
		out.Told = w.guildTold(after)
	case control.OpDisband:
		if guildAtWar(g.ID) {
			return out, control.RefusedAs("at_war", g.Name+" is at war and cannot disband (the game's 0x4c46)")
		}
		if err := guildChestHeld(g.ID, g.Name); err != nil {
			return out, err
		}
		unionBefore := unionBeforeDisband(live, g.ID)
		was, err := w.d.Guilds.Disband(live, g.ID)
		if err != nil {
			return out, err
		}
		guildVoteDisbanded(g.ID)
		unionLeft(live, unionBefore, was.ID, guild.UnionOutLeft, was)
		DropGuildStorage(live, was.ID)
		w.toMembers(was, guild.OpUpdate, guild.EncodeDisbanded())
		ops.penalize(live, was.LeaderID)
		for _, m := range was.Members {
			refreshGuildPlate(w.d.Hub, m.CharacterID, nil)
		}
		if unionBefore != nil {
			out.UnionID = unionBefore.ID
		}
		out.Members = len(was.Members)
		out.Told = w.guildTold(was)
		slog.Info("guild disbanded (control api)", "guild_id", was.ID, "name", was.Name)
	default:
		return out, control.BadRequest("no such guild operation " + r.Op)
	}
	w.claimAfter(ctx, r.Claim)
	return out, nil
}

func (w *ctlWrites) ledgerChars() character.Store {
	if w.d.GM != nil {
		return w.d.GM.Chars
	}
	return nil
}

// ---- unions ------------------------------------------------------------------------

func (w *ctlWrites) manageUnion(ctx context.Context, r control.UnionManageRequest) (control.UnionManageResult, error) {
	out := control.UnionManageResult{UnionID: r.UnionID}
	us, ok := w.d.Guilds.(guild.UnionStore)
	dir, ok2 := w.d.Guilds.(guild.Directory)
	if !ok || !ok2 {
		return out, control.Unavailable("the union changes (the guild store keeps no unions)")
	}
	u, err := dir.UnionByID(ctx, r.UnionID)
	if errors.Is(err, guild.ErrUnionNotFound) || (err == nil && u == nil) {
		return out, control.NotFound(fmt.Sprintf("no union %d", r.UnionID))
	}
	if err != nil {
		return out, err
	}
	if w.applied(ctx, r.Claim) {
		out.Duplicate = true
		out.Guilds = w.unionRefs(ctx, u)
		return out, nil
	}
	ref := func(id int64) *events.Ref {
		if g, err := w.d.Guilds.Get(ctx, id); err == nil {
			return &events.Ref{ID: g.ID, Name: g.Name}
		}
		return &events.Ref{ID: id}
	}
	live := context.WithoutCancel(ctx)
	switch r.Op {
	case control.OpRemove:
		out.Guild = ref(r.GuildID)
		if !u.Has(r.GuildID) {
			return out, control.RefusedAs("not_in_union", fmt.Sprintf("%s is not in union %d (the game's 0x%x)", out.Guild.Name, u.ID, guild.CodeNotInUnion))
		}
		if u.LeaderGuildID() == r.GuildID {
			return out, control.RefusedAs("union_leader_guild", fmt.Sprintf(
				"%s leads union %d; the leading guild cannot be put out (it leaving breaks the union: DELETE /v1/unions/%d)", out.Guild.Name, u.ID, u.ID))
		}
		before, after, err := us.LeaveUnion(live, r.GuildID)
		if err != nil {
			if errors.Is(err, guild.ErrNoUnion) {
				return out, control.RefusedAs("not_in_union", out.Guild.Name+" is in no union")
			}
			return out, err
		}
		// As the leader's expel (0x70FD): 0x38F5 {0x12, 2, guild} to the
		// union as it was, broken when fewer than two are left.
		unionOut(live, before, r.GuildID, guild.UnionOutExpelled, nil, nil)
		out.Broken = after == nil
		if !out.Broken {
			out.Guilds = w.unionRefs(live, after)
		}
	case control.OpLeader:
		admin, ok := w.d.Guilds.(guild.AdminStore)
		if !ok {
			return out, control.Unavailable("the union leader change (the guild store keeps none)")
		}
		out.To = ref(r.GuildID)
		if !u.Has(r.GuildID) {
			return out, control.RefusedAs("not_in_union", fmt.Sprintf("%s is not in union %d", out.To.Name, u.ID))
		}
		if u.LeaderGuildID() == r.GuildID {
			return out, control.RefusedAs("already_leader", fmt.Sprintf("%s leads union %d already", out.To.Name, u.ID))
		}
		out.From = ref(u.LeaderGuildID())
		after, err := admin.SetUnionLeader(live, u.ID, r.GuildID)
		if err != nil {
			return out, err
		}
		// OURS (the game has no leader change): every member of every union
		// guild is sent the union's record again (0x3102, whose leader field
		// the client keeps) and its guild line.
		all := unionGuilds(live, after.GuildIDs())
		toGuildMembers(all, guild.OpUnionInfo, guild.EncodeUnionInfo(after, unionEntries(live, after)))
		refreshUnionPlates(all)
		out.Guilds = w.unionRefs(live, after)
	case control.OpDisband:
		br, ok := w.d.Guilds.(guild.UnionBreaker)
		if !ok {
			return out, control.Unavailable("the union disband (the guild store keeps none)")
		}
		all := unionGuilds(live, u.GuildIDs())
		if err := br.BreakUnion(live, u.ID); err != nil {
			return out, err
		}
		// As a broken union (unionOut): 0x38F5 {0x12, 3} to every member of
		// its guilds, every guild line again.
		toGuildMembers(all, guild.OpUpdate, guild.EncodeUnionOut(guild.UnionOutBroken, 0))
		refreshUnionPlates(all)
		out.Broken = true
		slog.Info("union disbanded (control api)", "union_id", u.ID, "guilds", len(all))
	default:
		return out, control.BadRequest("no such union operation " + r.Op)
	}
	w.claimAfter(ctx, r.Claim)
	return out, nil
}

func (w *ctlWrites) unionRefs(ctx context.Context, u *guild.Union) []events.Ref {
	var out []events.Ref
	if u == nil {
		return out
	}
	for _, id := range u.GuildIDs() {
		if g, err := w.d.Guilds.Get(ctx, id); err == nil {
			out = append(out, events.Ref{ID: g.ID, Name: g.Name})
		}
	}
	return out
}
