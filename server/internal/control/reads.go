package control

// Round 923 (OURS): the read routes' deps and their shared parts. The reads
// show characters, items, storage, guilds and unions to an operator's tool;
// they hold no rule, write nothing and take no lock on the game loop: each
// reads the stores the game itself writes as it plays (through read-only
// calls: inventory.Peeker, account.SilkPeeker), and an online character's
// position, MP and life from the running world through one hook (Live).
// docs/CONTROL_API.md, "Reads".

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/inventory"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/magicopt"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// Paging limits (OURS).
const (
	DefaultReadLimit = 50
	MaxReadLimit     = 500
	// MaxReadOffset bounds ?offset= (a page past every row is empty).
	MaxReadOffset = 1_000_000
	// MaxQueryBytes bounds ?q= and a name in a path.
	MaxQueryBytes = 64
)

// CharacterReader is the character store's half of the reads.
type CharacterReader interface {
	character.Searcher
	character.OwnerStore
	GetByID(ctx context.Context, characterID int64) (*character.Character, error)
}

// GuildReader is the guild store's half of the reads.
type GuildReader interface {
	guild.Directory
	Get(ctx context.Context, guildID int64) (*guild.Guild, error)
	GetByCharacter(ctx context.Context, characterID int64) (*guild.Guild, error)
	GuildByName(ctx context.Context, name string) (*guild.Guild, error)
	UnionOf(ctx context.Context, guildID int64) (*guild.Union, error)
}

// LiveCharacter is an online character's state the running world holds and
// the stores do not (or not yet): where it stands, its MP, its life.
type LiveCharacter struct {
	// Zone is the zone label the character stands in; Region its 16-bit
	// region id, 0 when its zone has none.
	Zone    string
	Region  int
	X, Y, Z float64
	// Local is the region-local point (round 927, worldmap.LocalOf), nil
	// where a write could not send a character (no frame, an instance).
	Local *worldmap.Local
	Level int
	Dead  bool
	// MP is the live MP, when the mana tracker holds it (HasMP).
	MP    int
	HasMP bool
	// Round 931 (fields931.go): the berserk tracker's state (nil without a
	// tracker), the murder book (nil before the first arrival loaded it),
	// the job state the worn suit gives (1 trader, 2 thief, 3 hunter, 4
	// none; 0 not known) and the buff book (nil not read, empty none).
	Berserk *LiveBerserk
	PK      *LivePK
	JobSuit byte
	Buffs   []LiveBuff
}

// Reads is what the read routes read. Every field may be nil: a nil store
// turns its group off (capabilities false, 503) or leaves its part out of
// an answer.
type Reads struct {
	Characters CharacterReader
	Accounts   account.AccountLookup
	// Silk reads the balances without the starting grant.
	Silk        account.SilkPeeker
	StorageGold account.StorageGoldStore
	ChestSizes  account.ChestSizeStore
	// The containers: the bag (by character), the avatar slots (by
	// character), the warehouse (by account), the COS bags (by COS record)
	// and the guild storage (by guild).
	Bag, Avatars, Warehouse, COSBags, GuildChest inventory.Peeker
	Equipment                                    interface {
		Get(ctx context.Context, characterID int64) ([]equipment.Equipped, error)
	}
	COS interface {
		Get(ctx context.Context, id int64) (cos.Record, error)
		SummonedRides(ctx context.Context, ownerCharID int64) ([]cos.Record, error)
	}
	SkillPoints interface {
		SkillPoints(ctx context.Context, characterID int64) (int, error)
	}
	Jobs interface {
		Get(ctx context.Context, charID int64) (jobs.Record, error)
	}
	Guilds    GuildReader
	GuildGold interface {
		Gold(ctx context.Context, guildID int64) (int64, error)
	}
	// Items names an item's code; MagicOptions a blue option's (nil: the
	// codes are left out).
	Items interface {
		GetItem(ctx context.Context, id int64) (*refdata.Item, error)
	}
	MagicOptions *magicopt.Table
	// Round 931 (fields931.go): the title, the stored PK record and the
	// skill table a buff's code comes from (nil: left out).
	Titles TitleReader
	PK     PKReader
	Skills SkillReader
	// Live is an online character's world state; nil or false reads the
	// character as stored.
	Live func(characterID int64) (LiveCharacter, bool)
}

func (s *Server) reads() *Reads {
	if s.deps.Reads == nil {
		return &Reads{}
	}
	return s.deps.Reads
}

// readAudit is the DEBUG line every read writes (reads are frequent: INFO
// is for the writes).
func (s *Server) readAudit(c *call, target string) {
	attrs := []any{"who", c.who.Name, "what", c.name}
	if target != "" {
		attrs = append(attrs, "target", target)
	}
	if q := c.r.URL.RawQuery; q != "" {
		attrs = append(attrs, "query", q)
	}
	s.log.Debug("control API read", attrs...)
}

// page is a list's ?q=&limit=&offset=.
type page struct {
	Q      string
	Limit  int
	Offset int
}

// pageParams reads a list's query: q, limit and offset, nothing else.
func pageParams(c *call) (page, error) {
	q := c.r.URL.Query()
	for k, v := range q {
		switch k {
		case "q", "limit", "offset":
			if len(v) > 1 {
				return page{}, errBad("%s: give it once", k)
			}
		default:
			return page{}, errBad("unknown parameter %q: the list takes q, limit and offset", k)
		}
	}
	p := page{Q: strings.TrimSpace(q.Get("q")), Limit: DefaultReadLimit}
	if len(p.Q) > MaxQueryBytes || !utf8.ValidString(p.Q) {
		return page{}, errBad("q: at most %d bytes of text", MaxQueryBytes)
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxReadLimit {
			return page{}, errBad("limit: 1..%d", MaxReadLimit)
		}
		p.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > MaxReadOffset {
			return page{}, errBad("offset: 0..%d", MaxReadOffset)
		}
		p.Offset = n
	}
	return p, nil
}

// noParams refuses a query on a route that takes none.
func noParams(c *call) error {
	for k := range c.r.URL.Query() {
		return errBad("unknown parameter %q: this route takes none", k)
	}
	return nil
}

// pathName is a path's {key}: a name, trimmed, at most MaxQueryBytes.
func pathName(c *call, key string) (string, error) {
	v := strings.TrimSpace(c.r.PathValue(key))
	if v == "" || len(v) > MaxQueryBytes || !utf8.ValidString(v) {
		return "", errBad("%s: a name of 1..%d bytes", key, MaxQueryBytes)
	}
	return v, nil
}

// online is the in-world characters by id (GET /v1/players' list).
func (s *Server) online() map[int64]bool {
	out := map[int64]bool{}
	if s.deps.Players == nil {
		return out
	}
	for _, p := range s.deps.Players() {
		out[p.CharacterID] = true
	}
	return out
}

// ---- items ------------------------------------------------------------------

// MagicOptionJSON is one blue option: the raw id and value, and the
// table's code when it has one.
type MagicOptionJSON struct {
	ID    uint16 `json:"id"`
	Value uint32 `json:"value"`
	Code  string `json:"code,omitempty"`
}

// SlotJSON is one occupied slot of a container.
type SlotJSON struct {
	Slot int `json:"slot"`
	// SlotName names an equipment slot (helm ... ring_right).
	SlotName string `json:"slot_name,omitempty"`
	RefID    int64  `json:"ref_id"`
	Code     string `json:"code,omitempty"`
	Count    int    `json:"count"`
	Plus     int    `json:"plus"`
	// AdvPlus is the advanced elixir's plus, on top of Plus.
	AdvPlus int `json:"adv_plus"`
	// Durability is the points left, null for an item that has none (or a
	// row from before durability was kept).
	Durability   *int              `json:"durability"`
	MagicOptions []MagicOptionJSON `json:"magic_options"`
	// Creator is the name an item carries (a specialty good's buyer).
	Creator     string       `json:"creator,omitempty"`
	ModelItemID int64        `json:"model_item_id,omitempty"`
	Variance    uint64       `json:"variance,string"`
	Sockets     []SocketJSON `json:"sockets,omitempty"`
}

// SocketJSON identifies a drilled socket, including one with no stone.
type SocketJSON struct {
	Slot   int    `json:"slot"`
	Level  uint8  `json:"level"`
	Option uint32 `json:"option"`
	Stone  uint32 `json:"stone"`
}

// equipmentSlotNames are equipment.Slot's names, by index.
var equipmentSlotNames = []string{"helm", "mail", "shoulder", "gauntlet", "pants", "boots", "weapon", "shield",
	"job_suit", "earring", "necklace", "ring_left", "ring_right"}

// itemView builds slots, naming codes through the item and option tables.
type itemView struct {
	ctx   context.Context
	items interface {
		GetItem(ctx context.Context, id int64) (*refdata.Item, error)
	}
	opts  *magicopt.Table
	cache map[int64]*refdata.Item
}

func (s *Server) itemView(ctx context.Context) *itemView {
	r := s.reads()
	return &itemView{ctx: ctx, items: r.Items, opts: r.MagicOptions, cache: map[int64]*refdata.Item{}}
}

// item is the table's row for id, nil when there is no table or no row.
func (v *itemView) item(id int64) *refdata.Item {
	if v.items == nil {
		return nil
	}
	if it, ok := v.cache[id]; ok {
		return it
	}
	it, err := v.items.GetItem(v.ctx, id)
	if err != nil {
		it = nil
	}
	v.cache[id] = it
	return it
}

func (v *itemView) slot(index int, itemID int64, count int, inst inventory.Instance) SlotJSON {
	out := SlotJSON{Slot: index, RefID: itemID, Count: max(count, 1), Plus: int(inst.OptLevel), AdvPlus: int(inst.AdvElixir), Creator: inst.Creator,
		ModelItemID: inst.Model, Variance: inst.Variance, MagicOptions: []MagicOptionJSON{}}
	for i, socket := range inst.Sockets {
		if socket.Made {
			out.Sockets = append(out.Sockets, SocketJSON{Slot: i, Level: socket.Level, Option: socket.Option, Stone: socket.Stone})
		}
	}
	if it := v.item(itemID); it != nil {
		out.Code = it.CodeName
	}
	if inst.Durability >= 0 {
		d := inst.Durability
		out.Durability = &d
	}
	for _, p := range inst.MagParams {
		mo := MagicOptionJSON{ID: inventory.MagParamOption(p), Value: inventory.MagParamValue(p)}
		if v.opts != nil {
			if row := v.opts.ByID(mo.ID); row != nil {
				mo.Code = row.Code
			}
		}
		out.MagicOptions = append(out.MagicOptions, mo)
	}
	return out
}

func (v *itemView) slots(in []inventory.Slot) []SlotJSON {
	out := make([]SlotJSON, 0, len(in))
	for _, sl := range in {
		out = append(out, v.slot(sl.Index, sl.ItemID, sl.Quantity, sl.Instance()))
	}
	return out
}

func (v *itemView) worn(e equipment.Equipped) SlotJSON {
	out := v.slot(int(e.Slot), e.ItemID, e.Count(), e.Instance())
	if i := int(e.Slot); i >= 0 && i < len(equipmentSlotNames) {
		out.SlotName = equipmentSlotNames[i]
	}
	return out
}

// isCOSSummoner reports a pet's summon item (cos.IsPetItem): its
// instance's Data word -- OpenSRO's Durability -- is the COS record's id
// once summoned.
func isCOSSummoner(it *refdata.Item) bool {
	return it != nil && cos.IsPetItem(it.TypeID1, it.TypeID2, it.TypeID3, it.TypeID4)
}

// ---- names ------------------------------------------------------------------

// raceName is a Gender string's race.
func raceName(gender string) string {
	if character.RaceOf(gender) == character.RaceEurope {
		return "europe"
	}
	return "china"
}

// jobKindName is a job kind's name, "none" outside the job guilds.
func jobKindName(k jobs.Kind) string {
	switch k {
	case jobs.KindTrader:
		return "trader"
	case jobs.KindThief:
		return "thief"
	case jobs.KindHunter:
		return "hunter"
	}
	return "none"
}

// RefJSON names a guild or a character.
type RefJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// timePtr is t in UTC, nil when zero.
func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}
