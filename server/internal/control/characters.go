package control

// Round 923 (OURS): the character, item and account storage reads.
// docs/CONTROL_API.md, "Reads".
//
//	GET /v1/characters?q=&limit=&offset=   search, online or offline
//	GET /v1/characters/{name}              one character's state
//	GET /v1/characters/{name}/items        its equipment, bag, avatar, job slot and pets
//	GET /v1/accounts/{name}/storage        the account's warehouse and its gold

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/storage"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// storedRegion is the 16-bit region a stored position stands in (as
// session's regionOf names a live one): 0 when nothing is saved or the zone
// has no frame (a dungeon, an instance). The point is in the frame the row
// names (Character.Frame, "x/y"), else the zone's own.
func storedRegion(c *character.Character) int {
	if l, ok := storedLocal(c); ok && !worldmap.IsDungeonRegion(l.Region) {
		return l.Region
	}
	return 0
}

// storedLocal is a stored position as the region-local point a write takes
// back (round 927, worldmap.LocalOf in the row's own frame); ok is false
// when nothing is saved or the zone has neither a frame nor a dungeon.
func storedLocal(c *character.Character) (worldmap.Local, bool) {
	if c.Zone == "" {
		return worldmap.Local{}, false
	}
	return worldmap.LocalOf(c.Zone, c.Frame, c.PosX, c.PosY, c.PosZ)
}

// routes923 registers the read routes.
func (s *Server) routes923(add func(string, endpoint)) {
	add("/v1/capabilities", endpoint{http.MethodGet: {"capabilities", s.capabilities}})
	add("/v1/characters", endpoint{http.MethodGet: {"characters", s.characters}})
	add("/v1/characters/{name}", endpoint{http.MethodGet: {"character", s.character}})
	add("/v1/characters/{name}/items", endpoint{http.MethodGet: {"character_items", s.characterItems}})
	add("/v1/accounts/{name}/storage", endpoint{http.MethodGet: {"account_storage", s.accountStorage}})
	add("/v1/guilds", endpoint{http.MethodGet: {"guilds", s.guilds}})
	add("/v1/guilds/{guild}", endpoint{http.MethodGet: {"guild", s.guildDetail}})
	add("/v1/guilds/{guild}/storage", endpoint{http.MethodGet: {"guild_storage", s.guildStorage}})
	add("/v1/unions", endpoint{http.MethodGet: {"unions", s.unions}})
	add("/v1/unions/{id}", endpoint{http.MethodGet: {"union", s.union}})
}

// CharacterRow is one character a search lists.
type CharacterRow struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Account   string   `json:"account"`
	AccountID int64    `json:"account_id"`
	Level     int      `json:"level"`
	Race      string   `json:"race"`
	Online    bool     `json:"online"`
	Guild     *RefJSON `json:"guild"`
	// Deleting is a character pending deletion (it can be restored until
	// it is removed).
	Deleting bool `json:"deleting"`
}

func (s *Server) characters(c *call) error {
	r := s.reads()
	if r.Characters == nil {
		return errUnavailable("the character list")
	}
	p, err := pageParams(c)
	if err != nil {
		return err
	}
	rows, total, err := r.Characters.Search(c.ctx, p.Q, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	var guilds map[int64]guild.Ref
	if r.Guilds != nil {
		if guilds, err = r.Guilds.GuildsOf(c.ctx, ids); err != nil {
			return err
		}
	}
	on := s.online()
	out := make([]CharacterRow, 0, len(rows))
	for _, row := range rows {
		cr := CharacterRow{ID: row.ID, Name: row.Name, Account: row.Account, AccountID: row.AccountID, Level: row.Level,
			Race: raceName(row.Gender), Online: on[row.ID], Deleting: !row.DeletedAt.IsZero()}
		if g, ok := guilds[row.ID]; ok {
			cr.Guild = &RefJSON{ID: g.ID, Name: g.Name}
		}
		if lv, ok := s.live(row.ID); ok && lv.Level > 0 {
			cr.Level = lv.Level
		}
		out = append(out, cr)
	}
	s.readAudit(c, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"q": p.Q, "limit": p.Limit, "offset": p.Offset, "total": total,
		"count": len(out), "characters": out})
	return nil
}

// live is id's world state when it is online.
func (s *Server) live(id int64) (LiveCharacter, bool) {
	r := s.reads()
	if r.Live == nil {
		return LiveCharacter{}, false
	}
	return r.Live(id)
}

// findCharacter is the character a path names, its whole row.
func (s *Server) findCharacter(c *call) (*character.Character, error) {
	r := s.reads()
	if r.Characters == nil {
		return nil, errUnavailable("the character reads")
	}
	if err := noParams(c); err != nil {
		return nil, err
	}
	name, err := pathName(c, "name")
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

// accountName is id's login name, "" when unknown.
func (s *Server) accountName(ctx context.Context, id int64) string {
	if a := s.reads().Accounts; a != nil {
		if acc, err := a.AccountByID(ctx, id); err == nil {
			return acc.Username
		}
	}
	return ""
}

// SilkJSON is an account's three balances (round 921's kinds).
type SilkJSON struct {
	Silk  int64 `json:"silk"`
	Gift  int64 `json:"gift"`
	Point int64 `json:"point"`
}

// JobJSON is a character's job record.
type JobJSON struct {
	Kind         string `json:"kind"`
	Level        int    `json:"level"`
	Exp          int64  `json:"exp"`
	Contribution int64  `json:"contribution"`
	Alias        string `json:"alias"`
}

// GuildRefJSON is a character's guild, with its union.
type GuildRefJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	UnionID *int64 `json:"union_id"`
}

// CharacterJSON is GET /v1/characters/{name}'s answer.
type CharacterJSON struct {
	// Source is "live" for a character in the world (its position, MP and
	// life read from the running world, the rest from the stores the game
	// writes as it plays) and "stored" for one that is not.
	Source     string `json:"source"`
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Account    string `json:"account"`
	AccountID  int64  `json:"account_id"`
	Online     bool   `json:"online"`
	Race       string `json:"race"`
	Gender     string `json:"gender"`
	RefObjID   int64  `json:"ref_obj_id"`
	Scale      int    `json:"scale"`
	Level      int    `json:"level"`
	MaxLevel   int    `json:"max_level"`
	Exp        int64  `json:"exp"`
	SP         *int   `json:"sp"`
	Gold       int64  `json:"gold"`
	StatPoints int    `json:"stat_points"`
	Str        int    `json:"str"`
	Int        int    `json:"int"`
	HP         int    `json:"hp"`
	// MaxHP, MP and MaxMP are the running world's (MP is not kept, and the
	// maxima take the worn gear's bonuses, worked out in the world): null
	// for a character that is not online.
	MaxHP       *int    `json:"max_hp"`
	MP          *int    `json:"mp"`
	MaxMP       *int    `json:"max_mp"`
	Dead        bool    `json:"dead"`
	BerserkOrbs int     `json:"berserk_orbs"`
	Zone        string  `json:"zone"`
	Region      int     `json:"region"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Z           float64 `json:"z"`
	// Local is where it stands as PATCH's "position" takes it (round 927):
	// the region and the x, y, z inside it. null when nothing is saved or
	// the place has no region a write could send a character to.
	Local      *worldmap.Local `json:"local"`
	Guild      *GuildRefJSON   `json:"guild"`
	Job        *JobJSON        `json:"job"`
	Silk       *SilkJSON       `json:"silk"`
	DeletingAt *time.Time      `json:"deleting_since"`
	// Round 931 (fields931.go). HwanLevel is the title byte (the engine's
	// _CHAR.HwanLevel, 0 none; null without a title store) and CustomTitle
	// a custom title's text. Berserk, JobSuit and Buffs are the running
	// world's, null for a character that is not in it. PK is the murder
	// record; its state is only in the world.
	HwanLevel   *int         `json:"hwan_level"`
	CustomTitle string       `json:"custom_title"`
	Berserk     *BerserkJSON `json:"berserk"`
	JobSuit     *string      `json:"job_suit"`
	PK          *PKJSON      `json:"pk"`
	Buffs       []BuffJSON   `json:"buffs"`
	// NotKept names the fields OpenSRO does not keep, so they are never in
	// the answer.
	NotKept []string `json:"not_kept"`
}

// notKept are CharacterJSON's absent fields (character.EngineOnlyColumns:
// LastLogout is session bookkeeping; no creation time is stored).
var notKept = []string{"created", "last_logout"}

func (s *Server) character(c *call) error {
	ch, err := s.findCharacter(c)
	if err != nil {
		return err
	}
	r := s.reads()
	out := CharacterJSON{Source: "stored", ID: ch.ID, Name: ch.Name, AccountID: ch.AccountID, Account: s.accountName(c.ctx, ch.AccountID),
		Race: raceName(ch.Gender), Gender: ch.Gender, RefObjID: ch.RefObjID, Scale: ch.Scale, Level: ch.Level, MaxLevel: max(ch.MaxLevel, ch.Level), Exp: ch.Exp,
		Gold: ch.Gold, StatPoints: ch.StatPoints, Str: ch.Str, Int: ch.Int, HP: ch.HP, BerserkOrbs: ch.HwanCount,
		Zone: ch.Zone, Region: storedRegion(ch), X: ch.PosX, Y: ch.PosY, Z: ch.PosZ, DeletingAt: timePtr(ch.DeletedAt),
		NotKept: notKept}
	if l, ok := storedLocal(ch); ok {
		out.Local = &l
	}
	lv, live := s.live(ch.ID)
	if live {
		out.Source, out.Online = "live", true
		out.Zone, out.Region, out.X, out.Y, out.Z, out.Dead = lv.Zone, lv.Region, lv.X, lv.Y, lv.Z, lv.Dead
		out.Local = lv.Local
		if lv.Level > 0 {
			out.Level = lv.Level
		}
		maxHP, maxMP := ch.MaxHP(), ch.MaxMP()
		out.MaxHP, out.MaxMP = &maxHP, &maxMP
		// The tracker's rule (mana.Tracker.Current): a character it has not
		// seen is full, and a pool above the maximum reads at it.
		mp := maxMP
		if lv.HasMP {
			mp = min(lv.MP, maxMP)
		}
		out.MP = &mp
	} else {
		out.Online = s.online()[ch.ID]
	}
	if r.SkillPoints != nil {
		sp, err := r.SkillPoints.SkillPoints(c.ctx, ch.ID)
		if err != nil {
			return err
		}
		out.SP = &sp
	}
	if r.Jobs != nil {
		rec, err := r.Jobs.Get(c.ctx, ch.ID)
		if err != nil {
			return err
		}
		out.Job = &JobJSON{Kind: jobKindName(rec.Kind), Level: rec.Level, Exp: rec.Exp, Contribution: rec.Contribution, Alias: rec.Alias}
	}
	if r.Guilds != nil {
		g, err := r.Guilds.GetByCharacter(c.ctx, ch.ID)
		switch {
		case errors.Is(err, guild.ErrNotInGuild):
		case err != nil:
			return err
		case g != nil:
			out.Guild = &GuildRefJSON{ID: g.ID, Name: g.Name}
			u, err := r.Guilds.UnionOf(c.ctx, g.ID)
			if err != nil {
				return err
			}
			if u != nil {
				id := u.ID
				out.Guild.UnionID = &id
			}
		}
	}
	if r.Silk != nil {
		b, err := r.Silk.PeekSilk(c.ctx, ch.AccountID)
		switch {
		case errors.Is(err, account.ErrNoSuchAccount):
		case err != nil:
			return err
		default:
			out.Silk = &SilkJSON{Silk: b.Own, Gift: b.Gift, Point: b.Point}
		}
	}
	if err := s.fields931(c.ctx, ch, &out, lv, live); err != nil {
		return err
	}
	s.readAudit(c, ch.Name)
	writeJSON(c.w, http.StatusOK, out)
	return nil
}

// PetJSON is one of a character's COS and its bag.
type PetJSON struct {
	ID       int64      `json:"id"`
	RefID    int64      `json:"ref_id"`
	Name     string     `json:"name"`
	Level    int        `json:"level"`
	Summoned bool       `json:"summoned"`
	Alive    bool       `json:"alive"`
	BagSize  int        `json:"bag_size"`
	Items    []SlotJSON `json:"items"`
	// SummonSlot is the bag slot of the item that summons it, null for a
	// ride or transport that is out (it belongs to the character).
	SummonSlot *int `json:"summon_slot"`
}

// ItemsJSON is GET /v1/characters/{name}/items' answer.
type ItemsJSON struct {
	Source    string     `json:"source"`
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Equipment []SlotJSON `json:"equipment"`
	// JobSlot is the job suit's slot (equipment slot 8), apart.
	JobSlot   []SlotJSON `json:"job_slot"`
	BagSize   int        `json:"bag_size,omitempty"`
	Inventory []SlotJSON `json:"inventory"`
	Avatar    []SlotJSON `json:"avatar"`
	Pets      []PetJSON  `json:"pets"`
}

func (s *Server) characterItems(c *call) error {
	ch, err := s.findCharacter(c)
	if err != nil {
		return err
	}
	r := s.reads()
	if r.Bag == nil {
		return errUnavailable("the item reads")
	}
	v := s.itemView(c.ctx)
	out := ItemsJSON{Source: "stored", ID: ch.ID, Name: ch.Name, Equipment: []SlotJSON{}, JobSlot: []SlotJSON{},
		Inventory: []SlotJSON{}, Avatar: []SlotJSON{}, Pets: []PetJSON{}}
	if _, ok := s.live(ch.ID); ok {
		out.Source = "live"
	}
	if r.Equipment != nil {
		worn, err := r.Equipment.Get(c.ctx, ch.ID)
		if err != nil {
			return err
		}
		for _, e := range worn {
			if e.Slot == equipment.SlotJobSuit {
				out.JobSlot = append(out.JobSlot, v.worn(e))
			} else {
				out.Equipment = append(out.Equipment, v.worn(e))
			}
		}
	}
	bag, err := r.Bag.Peek(c.ctx, ch.ID)
	if err != nil {
		return err
	}
	out.Inventory = v.slots(bag)
	if store, ok := r.Bag.(inventory.Store); ok {
		out.BagSize = inventory.CapacityOf(c.ctx, store, ch.ID)
	}
	if r.Avatars != nil {
		av, err := r.Avatars.Peek(c.ctx, ch.ID)
		if err != nil {
			return err
		}
		out.Avatar = v.slots(av)
	}
	if out.Pets, err = s.pets(c.ctx, v, ch.ID, bag); err != nil {
		return err
	}
	s.readAudit(c, ch.Name)
	writeJSON(c.w, http.StatusOK, out)
	return nil
}

// pets are the character's COS: each summon item's in its bag, and the
// rides and transports out, with their bags.
func (s *Server) pets(ctx context.Context, v *itemView, charID int64, bag []inventory.Slot) ([]PetJSON, error) {
	r := s.reads()
	out := []PetJSON{}
	if r.COS == nil {
		return out, nil
	}
	seen := map[int64]bool{}
	addPet := func(rec cos.Record, summonSlot *int) error {
		if seen[rec.ID] {
			return nil
		}
		seen[rec.ID] = true
		p := PetJSON{ID: rec.ID, RefID: rec.RefCharID, Name: rec.Name, Level: rec.Level, Summoned: rec.Summoned(), Alive: rec.Alive(),
			BagSize: rec.InvSize, Items: []SlotJSON{}, SummonSlot: summonSlot}
		if rec.InvSize > 0 && r.COSBags != nil {
			items, err := r.COSBags.Peek(ctx, rec.ID)
			if err != nil {
				return err
			}
			p.Items = v.slots(items)
		}
		out = append(out, p)
		return nil
	}
	for _, sl := range bag {
		if sl.Durability <= 0 || !isCOSSummoner(v.item(sl.ItemID)) {
			continue
		}
		rec, err := r.COS.Get(ctx, int64(sl.Durability))
		if errors.Is(err, cos.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		idx := sl.Index
		if err := addPet(rec, &idx); err != nil {
			return nil, err
		}
	}
	rides, err := r.COS.SummonedRides(ctx, charID)
	if err != nil {
		return nil, err
	}
	for _, rec := range rides {
		if err := addPet(rec, nil); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// StorageJSON is a warehouse: the account's or the guild's.
type StorageJSON struct {
	Account   string     `json:"account,omitempty"`
	AccountID int64      `json:"account_id,omitempty"`
	GuildID   int64      `json:"guild_id,omitempty"`
	Guild     string     `json:"guild,omitempty"`
	Gold      int64      `json:"gold"`
	Size      int        `json:"size"`
	Items     []SlotJSON `json:"items"`
}

// accountStorage is the account's warehouse: OpenSRO keeps it per ACCOUNT,
// as the original does (internal/storage: every character of an account
// opens the same warehouse and the same stored gold).
func (s *Server) accountStorage(c *call) error {
	r := s.reads()
	if r.Accounts == nil || r.Warehouse == nil {
		return errUnavailable("the storage reads")
	}
	if err := noParams(c); err != nil {
		return err
	}
	name, err := pathName(c, "name")
	if err != nil {
		return err
	}
	acc, err := r.Accounts.AccountByName(c.ctx, name)
	if errors.Is(err, account.ErrNoSuchAccount) || errors.Is(err, account.ErrInvalidCredentials) {
		return errNotFound("no account named " + name)
	}
	if err != nil {
		return err
	}
	out := StorageJSON{Account: acc.Username, AccountID: acc.ID, Size: storage.DefaultCapacity}
	if r.StorageGold != nil {
		if out.Gold, err = r.StorageGold.StorageGold(c.ctx, acc.ID); err != nil {
			return err
		}
	}
	if r.ChestSizes != nil {
		n, err := r.ChestSizes.ChestSize(c.ctx, acc.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			out.Size = n
		}
	}
	items, err := r.Warehouse.Peek(c.ctx, acc.ID)
	if err != nil {
		return err
	}
	out.Items = s.itemView(c.ctx).slots(items)
	s.readAudit(c, "@"+acc.Username)
	writeJSON(c.w, http.StatusOK, out)
	return nil
}
