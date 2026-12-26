package control

// Round 924 (OURS): the control API's writes -- characters, items, storage,
// guilds and unions -- for an operator's tools. docs/CONTROL_API.md,
// "Writes", has the reference.
//
// The API holds no game rule here either. Every write goes through one hook
// the game wires (Writes, below); the hook makes the change the way the game
// makes it -- an online character through the running game, with the
// original's packets to its client and to the players around it, an offline
// one in its stores -- and answers with the game's own refusals. The API
// checks the request's form, resolves the names, keeps the request_id's
// first answer (round 921's two layers: the answers here, the ledger key the
// hook writes in the change's own transaction), audits and publishes. A
// server that wires no hook answers 503 for its routes and its capabilities
// say false: the game runs complete without any of this.
//
//	PATCH  /v1/characters/{name}                         characters.write
//	POST   /v1/accounts/{name}/storage/items             storage.write
//	POST   /v1/guilds/{guild}/storage/items              storage.write
//	PATCH  /v1/guilds/{guild}                            guilds.write
//	DELETE /v1/characters/{name}/items/{bag}/{slot}      items.take     (off by default)
//	DELETE /v1/accounts/{name}/storage/items/{slot}      items.take     (off by default)
//	DELETE /v1/guilds/{guild}/storage/items/{slot}       items.take     (off by default)
//	DELETE /v1/guilds/{guild}/members/{character}        guilds.manage  (off by default)
//	POST   /v1/guilds/{guild}/master                     guilds.manage  (off by default)
//	DELETE /v1/guilds/{guild}                            guilds.manage  (off by default)
//	DELETE /v1/unions/{id}/guilds/{guild}                unions.manage  (off by default)
//	POST   /v1/unions/{id}/leader                        unions.manage  (off by default)
//	DELETE /v1/unions/{id}                               unions.manage  (off by default)

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
)

// Change is one numeric field's change in a request: exactly one of Set (the
// new value) and Add (a signed amount).
type Change struct {
	Set *int64 `json:"set"`
	Add *int64 `json:"add"`
}

// check is the form: exactly one of set and add, set not negative.
func (ch *Change) check(field string) error {
	if ch == nil {
		return nil
	}
	if (ch.Set == nil) == (ch.Add == nil) {
		return errBad(`%s: give {"set": n} or {"add": n}, exactly one`, field)
	}
	if ch.Set != nil && *ch.Set < 0 {
		return errBad("%s: set must be 0 or more", field)
	}
	return nil
}

// Apply is the new value of a field at cur; ok is false when the result
// would overflow an int64 or go below 0.
func (ch *Change) Apply(cur int64) (int64, bool) {
	if ch.Set != nil {
		return *ch.Set, true
	}
	add := *ch.Add
	if (add > 0 && cur > math.MaxInt64-add) || (add < 0 && cur < math.MinInt64-add) {
		return 0, false
	}
	v := cur + add
	return v, v >= 0
}

// PositionChange is a character's new place: Town (its return point, the
// way the game returns it), or a region and the local coordinates there --
// the original's own form (a region id and x, y, z inside it, 0..1920 on x
// and z; a dungeon's region is its negative rid form, as round 773's).
type PositionChange struct {
	Town    bool
	Region  int
	X, Y, Z float64
	HasY    bool
}

// PositionJSON is a place in an answer: the zone label, the region and the
// local coordinates there.
type PositionJSON struct {
	Zone   string  `json:"zone"`
	Region int     `json:"region"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Z      float64 `json:"z"`
}

// CharacterPatch is PATCH /v1/characters/{name} for the game: the
// character, its changes, and the ledger key.
type CharacterPatch struct {
	CharacterID int64
	Name        string
	Level       *Change
	Exp         *Change
	SP          *Change
	Gold        *Change
	StatPoints  *Change
	Position    *PositionChange
	// Round 944 (writes944.go): the title (HwanLevel, the custom title's
	// text), the murder record and its state, the berserk orbs, the buffs.
	HwanLevel   *Change
	CustomTitle *string
	PK          *PKChange
	BerserkOrbs *Change
	Buffs       *BuffsChange
	// Rename (round 950, rename950.go): the request is a rename to NewName,
	// alone in its request; By is the token ("control:<name>").
	Rename  bool
	NewName string
	By      string
	// GoldTake: the items.take group is on, so the gold may go down.
	GoldTake bool
	Claim    string
}

// CharacterValues are the fields' values after a change.
type CharacterValues struct {
	Level      int           `json:"level"`
	Exp        int64         `json:"exp"`
	SP         int           `json:"sp"`
	Gold       int64         `json:"gold"`
	StatPoints int           `json:"stat_points"`
	Position   *PositionJSON `json:"position"`
	// Round 944, as round 931's reads name them: the title (null without
	// the title store), the murder record (state null for a character not
	// in the world), the orbs held, the buffs (null for a character not in
	// the world).
	HwanLevel   *int       `json:"hwan_level"`
	CustomTitle *string    `json:"custom_title"`
	PK          *PKJSON    `json:"pk"`
	BerserkOrbs int        `json:"berserk_orbs"`
	Buffs       []BuffJSON `json:"buffs"`
}

// CharacterPatchResult is what the game did.
type CharacterPatchResult struct {
	// Source is "live" (through the running game) or "stored".
	Source      string
	CharacterID int64
	Name        string
	Account     string
	Changes     []events.Change
	Values      CharacterValues
	// Duplicate: the ledger had the key; nothing was changed now.
	Duplicate bool
	// Round 950, a rename: the name it had (Name is the new one), and
	// whether the character's connection was closed first (it was in the
	// world or at character select).
	OldName      string
	Disconnected bool
}

// TakeRequest is one of the item routes' takes for the game.
type TakeRequest struct {
	// Container is inventory, equipment, job_slot, storage or guild_storage.
	Container string
	// The owner: CharacterID (inventory, equipment, job_slot), AccountID
	// (storage) or GuildID (guild_storage), and its name.
	CharacterID, AccountID, GuildID int64
	Owner                           string
	Slot                            int
	// Count is how many to take from the slot, 0 the whole stack.
	Count int
	// Gold > 0 takes that much stored gold instead of an item (storage,
	// guild_storage).
	Gold  int64
	Claim string
}

// TakeResult is what was removed.
type TakeResult struct {
	Container string
	Slot      int
	Source    string
	Character string
	Account   string
	Guild     *events.Ref
	RefID     int64
	Code      string
	Count     int
	Plus      int
	// Left is what stays in the slot (0: emptied).
	Left int
	// Gold is the gold taken, GoldLeft the stored gold after.
	Gold, GoldLeft int64
	// Refreshed is how many open windows were told.
	Refreshed int
	Duplicate bool
}

// StorageGiveRequest is a give into storage or guild storage.
type StorageGiveRequest struct {
	Container          string
	AccountID, GuildID int64
	Owner              string
	Item               string
	Count, Plus        int
	// Gold > 0 gives that much stored gold instead.
	Gold  int64
	Claim string
}

// StorageGiveResult is what was given.
type StorageGiveResult struct {
	Container string
	Account   string
	Guild     *events.Ref
	RefID     int64
	Code      string
	Count     int
	Plus      int
	Slots     []int
	Gold      int64
	GoldAfter int64
	Refreshed int
	Duplicate bool
}

// Notice is a guild notice.
type Notice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// GuildPatch is PATCH /v1/guilds/{guild} for the game.
type GuildPatch struct {
	GuildID     int64
	Name        *string
	Notice      *Notice
	Level       *Change
	GP          *Change
	StorageGold *Change
	GoldTake    bool
	Claim       string
}

// GuildValues are a guild's fields after a change.
type GuildValues struct {
	Name        string `json:"name"`
	Notice      Notice `json:"notice"`
	Level       int    `json:"level"`
	GP          int64  `json:"gp"`
	StorageGold int64  `json:"storage_gold"`
}

// GuildPatchResult is what the game did.
type GuildPatchResult struct {
	Guild   events.Ref
	Changes []events.Change
	Values  GuildValues
	// Told is how many members in the world were sent the change.
	Told      int
	Duplicate bool
}

// The guild and union operations (GuildManageRequest.Op,
// UnionManageRequest.Op).
const (
	OpKick    = "kick"
	OpMaster  = "master"
	OpDisband = "disband"
	OpRemove  = "remove"
	OpLeader  = "leader"
)

// GuildManageRequest is a kick, a master change or a disband.
type GuildManageRequest struct {
	Op          string
	GuildID     int64
	CharacterID int64
	Character   string
	Claim       string
}

// GuildManageResult is what the game did.
type GuildManageResult struct {
	Guild     events.Ref
	Character string
	// From and To are a master change's old and new masters.
	From, To string
	// UnionID is the union a disbanded guild left (0 none); Members how many
	// members it had.
	UnionID   int64
	Members   int
	Told      int
	Duplicate bool
}

// UnionManageRequest is a guild put out of a union, a new leading guild, or
// the union broken up.
type UnionManageRequest struct {
	Op      string
	UnionID int64
	GuildID int64
	Claim   string
}

// UnionManageResult is what the game did.
type UnionManageResult struct {
	UnionID int64
	Guild   *events.Ref
	// From and To are a leader change's old and new leading guilds.
	From, To *events.Ref
	// Broken: the union no longer exists.
	Broken bool
	// Guilds are the union's guilds after (none when broken).
	Guilds    []events.Ref
	Duplicate bool
}

// Writes are the write routes' game hooks; each may be nil (its routes 503).
type Writes struct {
	Character   func(ctx context.Context, r CharacterPatch) (CharacterPatchResult, error)
	TakeItem    func(ctx context.Context, r TakeRequest) (TakeResult, error)
	StorageGive func(ctx context.Context, r StorageGiveRequest) (StorageGiveResult, error)
	Guild       func(ctx context.Context, r GuildPatch) (GuildPatchResult, error)
	GuildManage func(ctx context.Context, r GuildManageRequest) (GuildManageResult, error)
	UnionManage func(ctx context.Context, r UnionManageRequest) (UnionManageResult, error)
	// AutoEquip is round 1181's (autoequip1181.go).
	AutoEquip func(ctx context.Context, r AutoEquipRequest) (AutoEquipResult, error)
}

func (s *Server) writes() *Writes {
	if s.deps.Writes == nil {
		return &Writes{}
	}
	return s.deps.Writes
}

// RefusedAs is a 409 with the game's refusal named by code (a word: at_war,
// storage_in_use, not_member ...); a Deps hook answers with it.
func RefusedAs(code, text string) error { return &apiError{http.StatusConflict, code, text} }

// ErrorOf is the status and code an error answers with (500 and "" for an
// error that is not the API's own).
func ErrorOf(err error) (status int, code string) {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.status, ae.code
	}
	return http.StatusInternalServerError, ""
}

// Disabled is the 403 a route of group answers while the group is off; a
// hook answers with it for a part of a request another group covers (a
// gold decrease, items.take).
func Disabled(group string) error { return disabledRoute(group) }

// GroupOn reports whether group is on by the settings (not whether its
// hooks are wired).
func GroupOn(group string) bool { return !groupDisabled(group) }

// routes924 registers the writes.
func (s *Server) routes924(add func(string, endpoint)) {
	add("/v1/characters/{name}", endpoint{http.MethodPatch: {"character_patch", s.patchCharacter}})
	add("/v1/characters/{name}/items/{bag}/{slot}", endpoint{http.MethodDelete: {"character_item_take", s.takeCharacterItem}})
	add("/v1/accounts/{name}/storage/items", endpoint{http.MethodPost: {"account_storage_give", s.giveAccountStorage}})
	add("/v1/accounts/{name}/storage/items/{slot}", endpoint{http.MethodDelete: {"account_storage_take", s.takeAccountStorage}})
	add("/v1/guilds/{guild}", endpoint{http.MethodPatch: {"guild_patch", s.patchGuild},
		http.MethodDelete: {"guild_disband", s.disbandGuild}})
	add("/v1/guilds/{guild}/storage/items", endpoint{http.MethodPost: {"guild_storage_give", s.giveGuildStorage}})
	add("/v1/guilds/{guild}/storage/items/{slot}", endpoint{http.MethodDelete: {"guild_storage_take", s.takeGuildStorage}})
	add("/v1/guilds/{guild}/members/{character}", endpoint{http.MethodDelete: {"guild_kick", s.kickGuildMember}})
	add("/v1/guilds/{guild}/master", endpoint{http.MethodPost: {"guild_master", s.setGuildMaster}})
	add("/v1/unions/{id}", endpoint{http.MethodDelete: {"union_disband", s.disbandUnion}})
	add("/v1/unions/{id}/guilds/{guild}", endpoint{http.MethodDelete: {"union_remove", s.removeUnionGuild}})
	add("/v1/unions/{id}/leader", endpoint{http.MethodPost: {"union_leader", s.setUnionLeader}})
}

// by is an event's actor.
func (c *call) by() string { return "control:" + c.who.Name }

// ---- the shared parts ------------------------------------------------------

// queryOnly takes the query parameters a route allows (each at most once)
// and refuses any other.
func queryOnly(c *call, allowed ...string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range c.r.URL.Query() {
		ok := false
		for _, a := range allowed {
			ok = ok || a == k
		}
		if !ok {
			if len(allowed) == 0 {
				return nil, errBad("unknown parameter %q: this route takes none", k)
			}
			return nil, errBad("unknown parameter %q: this route takes %s", k, strings.Join(allowed, ", "))
		}
		if len(v) > 1 {
			return nil, errBad("%s: give it once", k)
		}
		out[k] = v[0]
	}
	return out, nil
}

// characterNamed is the character a path's key names (exact, then without
// case, as the reads find one).
func (s *Server) characterNamed(c *call, key string) (*character.Character, error) {
	r := s.reads()
	if r.Characters == nil {
		return nil, errUnavailable("the character reads")
	}
	name, err := pathName(c, key)
	if err != nil {
		return nil, err
	}
	found, err := r.Characters.ByName(c.ctx, name)
	if errors.Is(err, character.ErrNotFound) {
		return nil, errNotFound("no character named " + name)
	}
	if err != nil {
		return nil, err
	}
	ch, err := r.Characters.GetByID(c.ctx, found.ID)
	if errors.Is(err, character.ErrNotFound) {
		return nil, errNotFound("no character named " + name)
	}
	return ch, err
}

// accountNamed is the account a path's {name} names.
func (s *Server) accountNamed(c *call) (*account.Account, error) {
	r := s.reads()
	if r.Accounts == nil {
		return nil, errUnavailable("the account reads")
	}
	name, err := pathName(c, "name")
	if err != nil {
		return nil, err
	}
	acc, err := r.Accounts.AccountByName(c.ctx, name)
	if errors.Is(err, account.ErrNoSuchAccount) || errors.Is(err, account.ErrInvalidCredentials) {
		return nil, errNotFound("no account named " + name)
	}
	if err != nil {
		return nil, err
	}
	return acc, nil
}

// guildNamed is the guild a path's {guild} names: an id or a name (round
// 923's findGuild, without its no-parameters rule).
func (s *Server) guildNamed(c *call) (*guild.Guild, error) {
	r := s.reads()
	if r.Guilds == nil {
		return nil, errUnavailable("the guild reads")
	}
	key, err := pathName(c, "guild")
	if err != nil {
		return nil, err
	}
	var g *guild.Guild
	if id, perr := strconv.ParseInt(key, 10, 64); perr == nil {
		if id < 1 {
			return nil, errBad("guild: an id of 1 or more, or a name")
		}
		g, err = r.Guilds.Get(c.ctx, id)
	} else {
		g, err = r.Guilds.GuildByName(c.ctx, key)
	}
	if errors.Is(err, guild.ErrGuildNotFound) {
		return nil, errNotFound("no guild " + key)
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

// slotParam is a path's {slot}: a whole number 0..255.
func slotParam(c *call) (int, error) {
	n, err := strconv.Atoi(c.r.PathValue("slot"))
	if err != nil || n < 0 || n > 255 {
		return 0, errBad("slot: a slot number, 0..255 (GET lists them)")
	}
	return n, nil
}

// countParam is ?count=: 1 or more, absent for the whole slot (0).
func countParam(q map[string]string) (int, error) {
	v, ok := q["count"]
	if !ok {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, errBad("count: a whole number, 1 or more (leave it out to take the whole slot)")
	}
	return n, nil
}

// requestIDParam is a DELETE's ?request_id= (a DELETE has no body).
func requestIDParam(q map[string]string) (string, error) {
	rid := q["request_id"]
	return rid, requestIDOK(rid)
}

// writeFailed audits a failed write and passes its error on.
func (s *Server) writeFailed(c *call, what, target string, err error) error {
	reason := err.Error()
	if _, code := ErrorOf(err); code != "" {
		reason = code + ": " + reason
	}
	s.audit(c, what, target, nil, nil, reason)
	return err
}

// ---- PATCH /v1/characters/{name} -------------------------------------------

func (s *Server) patchCharacter(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	var req struct {
		Level      *Change         `json:"level"`
		Exp        *Change         `json:"exp"`
		SP         *Change         `json:"sp"`
		Gold       *Change         `json:"gold"`
		StatPoints *Change         `json:"stat_points"`
		Position   json.RawMessage `json:"position"`
		RequestID  string          `json:"request_id"`
		// Round 950 (rename950.go): a rename, alone in its request.
		Name json.RawMessage `json:"name"`
		fields944
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	more, err := parse944(req.fields944)
	if err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	if given(req.Name) {
		if req.Level != nil || req.Exp != nil || req.SP != nil || req.Gold != nil || req.StatPoints != nil ||
			given(req.Position) || more.any() {
			return errBad("name: give it alone (with request_id): a rename closes the character's connection first")
		}
		var name string
		if err := json.Unmarshal(req.Name, &name); err != nil {
			return errBad("name: a string, the new name")
		}
		return s.renameCharacter(c, name, req.RequestID)
	}
	for _, f := range []struct {
		name string
		ch   *Change
	}{{"level", req.Level}, {"exp", req.Exp}, {"sp", req.SP}, {"gold", req.Gold}, {"stat_points", req.StatPoints}} {
		if err := f.ch.check(f.name); err != nil {
			return err
		}
	}
	pos, err := positionOf(req.Position)
	if err != nil {
		return err
	}
	if req.Level == nil && req.Exp == nil && req.SP == nil && req.Gold == nil && req.StatPoints == nil && pos == nil && !more.any() {
		return errBad("give at least one of level, exp, sp, gold, stat_points, position, hwan_level, custom_title, pk, berserk and buffs, or name alone")
	}
	hook := s.writes().Character
	if hook == nil {
		return errUnavailable("the character writes")
	}
	ch, err := s.characterNamed(c, "name")
	if err != nil {
		return err
	}
	canon := struct {
		ID                               int64
		Level, Exp, SP, Gold, StatPoints *Change
		Position                         *PositionChange
		More                             parsed944
	}{ch.ID, req.Level, req.Exp, req.SP, req.Gold, req.StatPoints, pos, more}
	target := "character " + ch.Name
	return s.once(c, "character_patch", req.RequestID, canon, func() (any, error) {
		res, err := hook(c.ctx, CharacterPatch{CharacterID: ch.ID, Name: ch.Name, Level: req.Level, Exp: req.Exp, SP: req.SP,
			Gold: req.Gold, StatPoints: req.StatPoints, Position: pos, GoldTake: GroupOn("items.take"),
			HwanLevel: more.HwanLevel, CustomTitle: more.CustomTitle, PK: more.PK, BerserkOrbs: more.BerserkOrbs, Buffs: more.Buffs,
			Claim: claimKey(c, "character_patch", req.RequestID)})
		if err != nil {
			return nil, s.writeFailed(c, "character", target, err)
		}
		out := map[string]any{"ok": true, "character": res.Name, "account": res.Account, "source": res.Source,
			"values": res.Values, "changes": nonNilChanges(res.Changes)}
		if req.RequestID != "" {
			out["request_id"] = req.RequestID
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + req.RequestID + " was applied before; nothing was changed"
			out["changes"] = []events.Change{}
			s.audit(c, "character", target, nil, out, "")
			return out, nil
		}
		s.audit(c, "character", target, nil, map[string]any{"changes": res.Changes, "source": res.Source,
			"request_id": req.RequestID}, "")
		if len(res.Changes) > 0 {
			s.publish(events.Event{Kind: events.KindCharacterChanged, Code: "api", Character: res.Name, Account: res.Account,
				Changes: res.Changes, Source: res.Source, By: c.by(), RequestID: req.RequestID})
		}
		return out, nil
	})
}

func nonNilChanges(ch []events.Change) []events.Change {
	if ch == nil {
		return []events.Change{}
	}
	return ch
}

// positionOf reads "position": "town", or {region, x, y?, z}.
func positionOf(raw json.RawMessage) (*PositionChange, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var word string
	if json.Unmarshal(raw, &word) == nil {
		if word != "town" {
			return nil, errBad(`position: "town" or {"region": id, "x": n, "y": n, "z": n}`)
		}
		return &PositionChange{Town: true}, nil
	}
	var p struct {
		Region *int     `json:"region"`
		X      *float64 `json:"x"`
		Y      *float64 `json:"y"`
		Z      *float64 `json:"z"`
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil || p.Region == nil || p.X == nil || p.Z == nil {
		return nil, errBad(`position: "town" or {"region": id, "x": n, "y": n, "z": n} (y may be left out)`)
	}
	out := &PositionChange{Region: *p.Region, X: *p.X, Z: *p.Z}
	if p.Y != nil {
		out.Y, out.HasY = *p.Y, true
	}
	for _, v := range []float64{out.X, out.Y, out.Z} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errBad("position: x, y and z must be numbers")
		}
	}
	return out, nil
}

// ---- item takes (items.take) ------------------------------------------------

// bagNames are DELETE /v1/characters/{name}/items/{bag}/{slot}'s bags, as
// GET /v1/characters/{name}/items names them (round 923).
var bagNames = map[string]string{"inventory": "inventory", "bag": "inventory", "equipment": "equipment", "job_slot": "job_slot"}

func (s *Server) takeCharacterItem(c *call) error {
	q, err := queryOnly(c, "count", "request_id")
	if err != nil {
		return err
	}
	bag, ok := bagNames[c.r.PathValue("bag")]
	if !ok {
		return errBad("bag: inventory, equipment or job_slot (GET /v1/characters/{name}/items lists them; avatar and pet bags are not taken from)")
	}
	slot, err := slotParam(c)
	if err != nil {
		return err
	}
	if bag == "job_slot" && slot != 8 {
		return errBad("slot: the job slot is equipment slot 8")
	}
	if bag == "equipment" && (slot < 0 || slot > 12 || slot == 8) {
		return errBad("slot: an equipment slot is 0..12 (8, the job suit, is the job_slot bag's)")
	}
	if bag == "job_slot" {
		bag = "equipment"
	}
	count, err := countParam(q)
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	hook := s.writes().TakeItem
	if hook == nil {
		return errUnavailable("the item takes")
	}
	ch, err := s.characterNamed(c, "name")
	if err != nil {
		return err
	}
	return s.take(c, "character_item_take", rid, TakeRequest{Container: bag, CharacterID: ch.ID, Owner: ch.Name, Slot: slot, Count: count},
		"character "+ch.Name)
}

func (s *Server) takeAccountStorage(c *call) error {
	q, err := queryOnly(c, "count", "request_id")
	if err != nil {
		return err
	}
	slot, err := slotParam(c)
	if err != nil {
		return err
	}
	count, err := countParam(q)
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	if s.writes().TakeItem == nil {
		return errUnavailable("the item takes")
	}
	acc, err := s.accountNamed(c)
	if err != nil {
		return err
	}
	return s.take(c, "account_storage_take", rid, TakeRequest{Container: "storage", AccountID: acc.ID, Owner: acc.Username, Slot: slot,
		Count: count}, "account "+acc.Username)
}

func (s *Server) takeGuildStorage(c *call) error {
	q, err := queryOnly(c, "count", "request_id")
	if err != nil {
		return err
	}
	slot, err := slotParam(c)
	if err != nil {
		return err
	}
	count, err := countParam(q)
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	if s.writes().TakeItem == nil {
		return errUnavailable("the item takes")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		return err
	}
	return s.take(c, "guild_storage_take", rid, TakeRequest{Container: "guild_storage", GuildID: g.ID, Owner: g.Name, Slot: slot,
		Count: count}, "guild "+g.Name)
}

// take runs one take (an item, or gold with r.Gold) and answers what went.
func (s *Server) take(c *call, endpoint, rid string, r TakeRequest, target string) error {
	hook := s.writes().TakeItem
	r.Claim = claimKey(c, endpoint, rid)
	canon := r
	canon.Claim = ""
	return s.once(c, endpoint, rid, canon, func() (any, error) {
		res, err := hook(c.ctx, r)
		if err != nil {
			return nil, s.writeFailed(c, "take", target, err)
		}
		out := map[string]any{"ok": true, "container": res.Container}
		switch {
		case res.Character != "":
			out["character"] = res.Character
		case res.Guild != nil:
			out["guild"] = res.Guild
		}
		if res.Account != "" {
			out["account"] = res.Account
		}
		if r.Gold > 0 {
			out["gold"], out["gold_left"] = res.Gold, res.GoldLeft
		} else {
			out["slot"], out["left"] = res.Slot, res.Left
			out["removed"] = map[string]any{"ref_id": res.RefID, "code": res.Code, "count": res.Count, "plus": res.Plus}
		}
		if res.Source != "" {
			out["source"] = res.Source
		}
		if r.Container == "storage" || r.Container == "guild_storage" {
			out["refreshed"] = res.Refreshed
		}
		if rid != "" {
			out["request_id"] = rid
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + rid + " was applied before; nothing was taken"
			delete(out, "removed")
			s.audit(c, "take", target, nil, out, "")
			return out, nil
		}
		item := &events.Item{ID: res.RefID, Code: res.Code, Plus: res.Plus, Count: res.Count}
		s.audit(c, "take", target, nil, map[string]any{"container": res.Container, "slot": res.Slot, "item": item, "gold": res.Gold,
			"request_id": rid}, "")
		ev := events.Event{Code: "api", Character: res.Character, Account: res.Account, Guild: res.Guild, Container: res.Container,
			Source: res.Source, By: c.by(), RequestID: rid}
		if r.Gold > 0 {
			g := -res.Gold
			ev.Gold = &g
		} else {
			sl := res.Slot
			ev.Item, ev.Slot = item, &sl
		}
		if r.Container == "storage" || r.Container == "guild_storage" {
			ev.Kind = events.KindStorageChanged
			ev.Action = "take"
		} else {
			ev.Kind = events.KindItemTaken
		}
		s.publish(ev)
		return out, nil
	})
}

// ---- storage gives (storage.write) ------------------------------------------

// storageBody is the gives' body: /v1/items' (item, count, plus), or gold.
type storageBody struct {
	Item      json.RawMessage `json:"item"`
	Count     *int            `json:"count"`
	Plus      int             `json:"plus"`
	Gold      *int64          `json:"gold"`
	RequestID string          `json:"request_id"`
}

// parse checks the body: an item or gold, not both. gold < 0 is a take.
func (b *storageBody) parse() (item string, count int, gold int64, err error) {
	if err := requestIDOK(b.RequestID); err != nil {
		return "", 0, 0, err
	}
	if b.Gold != nil {
		if len(b.Item) > 0 || b.Count != nil || b.Plus != 0 {
			return "", 0, 0, errBad(`give "gold" alone, or "item" (with "count" and "plus")`)
		}
		if *b.Gold == 0 {
			return "", 0, 0, errBad("gold: a whole number, not 0 (a negative amount takes gold out, with items.take on)")
		}
		return "", 0, *b.Gold, nil
	}
	item = itemRef(b.Item)
	if item == "" {
		return "", 0, 0, errBad(`item: the item table's id (a whole number) or its code name (a string); or give "gold"`)
	}
	count = 1
	if b.Count != nil {
		count = *b.Count
	}
	if count < 1 {
		return "", 0, 0, errBad("count: at least 1")
	}
	if b.Plus < 0 {
		return "", 0, 0, errBad("plus: at least 0")
	}
	return item, count, 0, nil
}

// itemRef is a body's item: a positive id or a code name, "" for neither.
func itemRef(raw json.RawMessage) string {
	var asNumber json.Number
	var asText string
	switch {
	case len(raw) == 0:
	case json.Unmarshal(raw, &asText) == nil:
		return strings.TrimSpace(asText)
	case json.Unmarshal(raw, &asNumber) == nil:
		if n, err := strconv.ParseInt(asNumber.String(), 10, 64); err == nil && n > 0 {
			return strconv.FormatInt(n, 10)
		}
	}
	return ""
}

func (s *Server) giveAccountStorage(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	var b storageBody
	if err := c.decode(&b); err != nil {
		return err
	}
	item, count, gold, err := b.parse()
	if err != nil {
		return err
	}
	if s.writes().StorageGive == nil {
		return errUnavailable("the storage gives")
	}
	acc, err := s.accountNamed(c)
	if err != nil {
		return err
	}
	if gold < 0 {
		return s.storageGoldTake(c, "account_storage_take", b.RequestID, TakeRequest{Container: "storage", AccountID: acc.ID,
			Owner: acc.Username, Gold: -gold}, "account "+acc.Username)
	}
	return s.give(c, "account_storage_give", b.RequestID, StorageGiveRequest{Container: "storage", AccountID: acc.ID, Owner: acc.Username,
		Item: item, Count: count, Plus: b.Plus, Gold: gold}, "account "+acc.Username)
}

func (s *Server) giveGuildStorage(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	var b storageBody
	if err := c.decode(&b); err != nil {
		return err
	}
	item, count, gold, err := b.parse()
	if err != nil {
		return err
	}
	if s.writes().StorageGive == nil {
		return errUnavailable("the storage gives")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		return err
	}
	if gold < 0 {
		return s.storageGoldTake(c, "guild_storage_take", b.RequestID, TakeRequest{Container: "guild_storage", GuildID: g.ID,
			Owner: g.Name, Gold: -gold}, "guild "+g.Name)
	}
	return s.give(c, "guild_storage_give", b.RequestID, StorageGiveRequest{Container: "guild_storage", GuildID: g.ID, Owner: g.Name,
		Item: item, Count: count, Plus: b.Plus, Gold: gold}, "guild "+g.Name)
}

// storageGoldTake is a negative gold on a give route: a take, items.take's.
func (s *Server) storageGoldTake(c *call, endpoint, rid string, r TakeRequest, target string) error {
	if groupDisabled("items.take") {
		return disabledRoute("items.take")
	}
	if s.writes().TakeItem == nil {
		return errUnavailable("the item takes")
	}
	return s.take(c, endpoint, rid, r, target)
}

func (s *Server) give(c *call, endpoint, rid string, r StorageGiveRequest, target string) error {
	hook := s.writes().StorageGive
	r.Claim = claimKey(c, endpoint, rid)
	canon := r
	canon.Claim = ""
	return s.once(c, endpoint, rid, canon, func() (any, error) {
		res, err := hook(c.ctx, r)
		if err != nil {
			return nil, s.writeFailed(c, "give", target, err)
		}
		out := map[string]any{"ok": true, "container": res.Container, "refreshed": res.Refreshed}
		if res.Account != "" {
			out["account"] = res.Account
		}
		if res.Guild != nil {
			out["guild"] = res.Guild
		}
		var item *events.Item
		if r.Gold > 0 {
			out["gold"], out["gold_after"] = res.Gold, res.GoldAfter
		} else {
			item = &events.Item{ID: res.RefID, Code: res.Code, Plus: res.Plus, Count: res.Count}
			out["item"], out["slots"] = item, res.Slots
		}
		if rid != "" {
			out["request_id"] = rid
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + rid + " was applied before; nothing was given"
			delete(out, "slots")
			s.audit(c, "give", target, nil, out, "")
			return out, nil
		}
		s.audit(c, "give", target, nil, map[string]any{"container": res.Container, "item": item, "gold": res.Gold, "slots": res.Slots,
			"request_id": rid}, "")
		ev := events.Event{Kind: events.KindStorageChanged, Code: "api", Action: "give", Account: res.Account, Guild: res.Guild,
			Container: res.Container, Item: item, By: c.by(), RequestID: rid}
		if r.Gold > 0 {
			g := res.Gold
			ev.Gold = &g
		}
		s.publish(ev)
		return out, nil
	})
}

// ---- PATCH /v1/guilds/{guild} (guilds.write) -------------------------------

func (s *Server) patchGuild(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	var req struct {
		Name        *string `json:"name"`
		Notice      *Notice `json:"notice"`
		Level       *Change `json:"level"`
		GP          *Change `json:"gp"`
		StorageGold *Change `json:"storage_gold"`
		RequestID   string  `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		ch   *Change
	}{{"level", req.Level}, {"gp", req.GP}, {"storage_gold", req.StorageGold}} {
		if err := f.ch.check(f.name); err != nil {
			return err
		}
	}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" || !utf8.ValidString(n) {
			return errBad("name: the guild's new name")
		}
		req.Name = &n
	}
	if req.Name == nil && req.Notice == nil && req.Level == nil && req.GP == nil && req.StorageGold == nil {
		return errBad("give at least one of name, notice, level, gp and storage_gold")
	}
	hook := s.writes().Guild
	if hook == nil {
		return errUnavailable("the guild writes")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		return err
	}
	canon := struct {
		ID                     int64
		Name                   *string
		Notice                 *Notice
		Level, GP, StorageGold *Change
	}{g.ID, req.Name, req.Notice, req.Level, req.GP, req.StorageGold}
	target := "guild " + g.Name
	return s.once(c, "guild_patch", req.RequestID, canon, func() (any, error) {
		res, err := hook(c.ctx, GuildPatch{GuildID: g.ID, Name: req.Name, Notice: req.Notice, Level: req.Level, GP: req.GP,
			StorageGold: req.StorageGold, GoldTake: GroupOn("items.take"), Claim: claimKey(c, "guild_patch", req.RequestID)})
		if err != nil {
			return nil, s.writeFailed(c, "guild", target, err)
		}
		out := map[string]any{"ok": true, "guild": res.Guild, "values": res.Values, "changes": nonNilChanges(res.Changes), "told": res.Told}
		if req.RequestID != "" {
			out["request_id"] = req.RequestID
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + req.RequestID + " was applied before; nothing was changed"
			out["changes"] = []events.Change{}
			s.audit(c, "guild", target, nil, out, "")
			return out, nil
		}
		s.audit(c, "guild", target, nil, map[string]any{"changes": res.Changes, "request_id": req.RequestID}, "")
		if len(res.Changes) > 0 {
			ref := res.Guild
			s.publish(events.Event{Kind: events.KindGuildChanged, Code: "api", Guild: &ref, Changes: res.Changes, By: c.by(),
				RequestID: req.RequestID})
		}
		return out, nil
	})
}

// ---- guilds.manage -----------------------------------------------------------

func (s *Server) kickGuildMember(c *call) error {
	q, err := queryOnly(c, "request_id")
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	if s.writes().GuildManage == nil {
		return errUnavailable("the guild management")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		return err
	}
	ch, err := s.characterNamed(c, "character")
	if err != nil {
		return err
	}
	return s.manageGuild(c, "guild_kick", rid, GuildManageRequest{Op: OpKick, GuildID: g.ID, CharacterID: ch.ID, Character: ch.Name},
		"guild "+g.Name)
}

func (s *Server) setGuildMaster(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	var req struct {
		Character string `json:"character"`
		RequestID string `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	req.Character = strings.TrimSpace(req.Character)
	if req.Character == "" || len(req.Character) > MaxQueryBytes {
		return errBad(`character: the name of the member who becomes the master`)
	}
	if s.writes().GuildManage == nil {
		return errUnavailable("the guild management")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		return err
	}
	r := s.reads()
	found, err := r.Characters.ByName(c.ctx, req.Character)
	if errors.Is(err, character.ErrNotFound) {
		return errNotFound("no character named " + req.Character)
	}
	if err != nil {
		return err
	}
	return s.manageGuild(c, "guild_master", req.RequestID, GuildManageRequest{Op: OpMaster, GuildID: g.ID, CharacterID: found.ID,
		Character: found.Name}, "guild "+g.Name)
}

func (s *Server) disbandGuild(c *call) error {
	q, err := queryOnly(c, "request_id")
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	if s.writes().GuildManage == nil {
		return errUnavailable("the guild management")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		// A retry of a disband that went through: the guild is gone, the
		// first answer stands.
		if replayed := s.replay(c, "guild_disband", rid); replayed {
			return nil
		}
		return err
	}
	return s.manageGuild(c, "guild_disband", rid, GuildManageRequest{Op: OpDisband, GuildID: g.ID}, "guild "+g.Name)
}

// replay answers a request id's earlier success again when the thing the
// request named is gone (a disbanded guild): it reports whether it did.
func (s *Server) replay(c *call, endpoint, rid string) bool {
	if rid == "" {
		return false
	}
	key := c.who.Name + "\x00" + endpoint + "\x00" + rid
	s.idem.mu.Lock()
	e, seen := s.idem.m[key]
	s.idem.mu.Unlock()
	if !seen {
		return false
	}
	select {
	case <-e.done:
	default:
		return false
	}
	if !e.ok || s.deps.Now().Sub(e.at) >= IdempotencyWindow {
		return false
	}
	c.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.w.Header().Set("Idempotent-Replay", "true")
	c.w.WriteHeader(http.StatusOK)
	_, _ = c.w.Write(e.body)
	return true
}

func (s *Server) manageGuild(c *call, endpoint, rid string, r GuildManageRequest, target string) error {
	hook := s.writes().GuildManage
	r.Claim = claimKey(c, endpoint, rid)
	canon := r
	canon.Claim = ""
	return s.once(c, endpoint, rid, canon, func() (any, error) {
		res, err := hook(c.ctx, r)
		if err != nil {
			return nil, s.writeFailed(c, "guild "+r.Op, target, err)
		}
		ref := res.Guild
		out := map[string]any{"ok": true, "op": r.Op, "guild": ref, "told": res.Told}
		ev := events.Event{Code: "api", Guild: &ref, By: c.by(), RequestID: rid}
		switch r.Op {
		case OpKick:
			out["character"] = res.Character
			ev.Kind, ev.Character = events.KindGuildMemberKicked, res.Character
		case OpMaster:
			out["from"], out["to"] = res.From, res.To
			ev.Kind = events.KindGuildMasterChanged
			ev.Changes = []events.Change{{Field: "master", From: res.From, To: res.To}}
		case OpDisband:
			out["members"] = res.Members
			if res.UnionID != 0 {
				out["union_id"] = res.UnionID
			}
			ev.Kind, ev.UnionID = events.KindGuildDisbanded, res.UnionID
		}
		if rid != "" {
			out["request_id"] = rid
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + rid + " was applied before; nothing was changed"
			s.audit(c, "guild "+r.Op, target, nil, out, "")
			return out, nil
		}
		s.audit(c, "guild "+r.Op, target, nil, out, "")
		s.publish(ev)
		return out, nil
	})
}

// ---- unions.manage -----------------------------------------------------------

// unionID is a path's {id}.
func unionID(c *call) (int64, error) {
	id, err := strconv.ParseInt(c.r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, errBad("id: a union's id, 1 or more")
	}
	return id, nil
}

func (s *Server) removeUnionGuild(c *call) error {
	q, err := queryOnly(c, "request_id")
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	id, err := unionID(c)
	if err != nil {
		return err
	}
	if s.writes().UnionManage == nil {
		return errUnavailable("the union management")
	}
	g, err := s.guildNamed(c)
	if err != nil {
		return err
	}
	return s.manageUnion(c, "union_remove", rid, UnionManageRequest{Op: OpRemove, UnionID: id, GuildID: g.ID})
}

func (s *Server) setUnionLeader(c *call) error {
	if _, err := queryOnly(c); err != nil {
		return err
	}
	var req struct {
		Guild     json.RawMessage `json:"guild"`
		RequestID string          `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	id, err := unionID(c)
	if err != nil {
		return err
	}
	key := itemRef(req.Guild)
	if key == "" {
		return errBad(`guild: the guild's id (a whole number) or its name (a string)`)
	}
	if s.writes().UnionManage == nil {
		return errUnavailable("the union management")
	}
	r := s.reads()
	if r.Guilds == nil {
		return errUnavailable("the guild reads")
	}
	var g *guild.Guild
	if n, perr := strconv.ParseInt(key, 10, 64); perr == nil && string(req.Guild) == key {
		g, err = r.Guilds.Get(c.ctx, n)
	} else {
		g, err = r.Guilds.GuildByName(c.ctx, key)
	}
	if errors.Is(err, guild.ErrGuildNotFound) {
		return errNotFound("no guild " + key)
	}
	if err != nil {
		return err
	}
	return s.manageUnion(c, "union_leader", req.RequestID, UnionManageRequest{Op: OpLeader, UnionID: id, GuildID: g.ID})
}

func (s *Server) disbandUnion(c *call) error {
	q, err := queryOnly(c, "request_id")
	if err != nil {
		return err
	}
	rid, err := requestIDParam(q)
	if err != nil {
		return err
	}
	id, err := unionID(c)
	if err != nil {
		return err
	}
	if s.writes().UnionManage == nil {
		return errUnavailable("the union management")
	}
	return s.manageUnion(c, "union_disband", rid, UnionManageRequest{Op: OpDisband, UnionID: id})
}

func (s *Server) manageUnion(c *call, endpoint, rid string, r UnionManageRequest) error {
	hook := s.writes().UnionManage
	r.Claim = claimKey(c, endpoint, rid)
	canon := r
	canon.Claim = ""
	target := "union " + strconv.FormatInt(r.UnionID, 10)
	return s.once(c, endpoint, rid, canon, func() (any, error) {
		res, err := hook(c.ctx, r)
		if err != nil {
			return nil, s.writeFailed(c, "union "+r.Op, target, err)
		}
		guilds := res.Guilds
		if guilds == nil {
			guilds = []events.Ref{}
		}
		out := map[string]any{"ok": true, "op": r.Op, "union_id": res.UnionID, "broken": res.Broken, "guilds": guilds}
		ev := events.Event{Kind: events.KindUnionChanged, UnionID: res.UnionID, Guild: res.Guild, By: c.by(), RequestID: rid}
		switch r.Op {
		case OpRemove:
			out["guild"] = res.Guild
			ev.Code = "guild_removed"
		case OpLeader:
			out["from"], out["to"] = res.From, res.To
			ev.Code = "leader_changed"
			ev.Guild = res.To
			if res.From != nil && res.To != nil {
				ev.Changes = []events.Change{{Field: "leader", From: *res.From, To: *res.To}}
			}
		case OpDisband:
			ev.Code = "disbanded"
		}
		if res.Broken && r.Op != OpDisband {
			out["message"] = "fewer than two guilds were left, or the leading guild went: the union is broken up"
		}
		if rid != "" {
			out["request_id"] = rid
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + rid + " was applied before; nothing was changed"
			s.audit(c, "union "+r.Op, target, nil, out, "")
			return out, nil
		}
		s.audit(c, "union "+r.Op, target, nil, out, "")
		s.publish(ev)
		return out, nil
	})
}
