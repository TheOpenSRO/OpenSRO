// Package customnpc reads the NPCs a server's owner adds (round 1311, OURS):
// a JSON file with who they are, where they stand, what they sell and where
// they take a player. docs/CUSTOM_NPCS.md describes the file.
//
// The client's archives know none of them. Their body is a listed NPC's, and
// the server sends their name, greeting, store and trips with the messages the
// Test Items NPC has (internal/testnpc), so a client needs nothing new.
package customnpc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/npcspawn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/testnpc"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The limits of a definition (OURS): what the client's windows show, with room.
const (
	MaxNPCs     = 1000
	MaxName     = 48
	MaxLabel    = 120
	MaxGreeting = 1000
	MaxTrips    = 32
	MaxGold     = 1_000_000_000_000
)

// ActionTrip is what a trip's talk line runs (session.NPCShopDef.Actions).
const ActionTrip = "trip"

// Region is a region id, written "97/168" as /where prints it, or as the
// number a dungeon has.
type Region int

// UnmarshalJSON reads either form.
func (r *Region) UnmarshalJSON(b []byte) error {
	var n int
	if err := json.Unmarshal(b, &n); err == nil {
		*r = Region(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New(`a region is "97/168" or a number`)
	}
	xs, ys, ok := strings.Cut(s, "/")
	x, errX := strconv.Atoi(strings.TrimSpace(xs))
	y, errY := strconv.Atoi(strings.TrimSpace(ys))
	if !ok || errX != nil || errY != nil || x < 0 || x > 127 || y < 0 || y > 255 {
		return fmt.Errorf(`region %q: want two numbers as in "97/168"`, s)
	}
	*r = Region(worldmap.RegionID(x, y))
	return nil
}

// Place is a spot in the world, in the region's own coordinates, as /where
// prints them under "local".
type Place struct {
	Region Region  `json:"region"`
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	// Y is the height; without it the walkable ground nearest to 0 is taken.
	Y *float64 `json:"y"`
}

func (p Place) check() error {
	if p.Region <= 0 || p.Region > math.MaxUint16 {
		return errors.New("needs a region")
	}
	if worldmap.IsDungeonRegion(int(p.Region)) {
		if p.Y == nil {
			return errors.New("a place in a dungeon needs its height, y")
		}
		return nil
	}
	if p.X < 0 || p.X >= worldmap.RegionSpan || p.Z < 0 || p.Z >= worldmap.RegionSpan {
		return fmt.Errorf("x and z are 0 to %d within a region", int(worldmap.RegionSpan))
	}
	return nil
}

// Good is one item of a store tab: its code name, alone or with a price.
type Good struct {
	Item  string `json:"item"`
	Price *int64 `json:"price"`
}

// UnmarshalJSON reads "ITEM_..." or {"item": "ITEM_...", "price": 5}.
func (g *Good) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &g.Item); err == nil {
		return nil
	}
	type plain Good
	return strict(b, (*plain)(g))
}

// Tab is a tab of the store window: goods by name, then those the rules match
// (testnpc.Rule).
type Tab struct {
	Label string         `json:"label"`
	Goods []Good         `json:"goods"`
	Rules []testnpc.Rule `json:"rules"`
}

// Line is a talk line that opens the store, with its tabs.
type Line struct {
	Label string `json:"label"`
	Tabs  []Tab  `json:"tabs"`
}

// Trip is a talk line that takes the player to a place.
type Trip struct {
	Label string `json:"label"`
	To    Place  `json:"to"`
	Fee   int64  `json:"fee"`
	// MinLevel and MaxLevel are who may go; 0 is no limit.
	MinLevel int `json:"min_level"`
	MaxLevel int `json:"max_level"`
	// Confirm is the question asked first; "" asks none.
	Confirm string `json:"confirm"`
}

// NPC is one definition.
type NPC struct {
	Name     string `json:"name"`
	Look     string `json:"look"` // the code name of the NPC whose body it has
	Greeting string `json:"greeting"`
	At       Place  `json:"at"`
	// Facing is a compass bearing in degrees: 0 north, 90 east.
	Facing float64 `json:"facing"`
	// Free gives every good away; PricePercent changes the prices of those
	// without one of their own (0: as they are).
	Free         bool   `json:"free"`
	PricePercent int64  `json:"price_percent"`
	Store        []Line `json:"store"`
	Trips        []Trip `json:"trips"`
}

func strict(b []byte, to any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(to); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("something follows the end of the definitions")
	}
	return nil
}

// Parse reads the file. A key it does not know is an error: a misspelt one
// would otherwise do nothing without a word.
func Parse(b []byte) ([]NPC, error) {
	var f struct {
		NPCs []NPC `json:"npcs"`
	}
	if err := strict(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &f); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			line := 1 + bytes.Count(b[:min(int(syntax.Offset), len(b))], []byte("\n"))
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		return nil, err
	}
	if len(f.NPCs) > MaxNPCs {
		return nil, fmt.Errorf("%d NPCs, at most %d", len(f.NPCs), MaxNPCs)
	}
	return f.NPCs, nil
}

func text(what, s string, limit int, needed bool) error {
	switch {
	case needed && strings.TrimSpace(s) == "":
		return fmt.Errorf("needs %s", what)
	case utf8.RuneCountInString(s) > limit:
		return fmt.Errorf("%s is longer than %d letters", what, limit)
	case strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 && r != '\n' }):
		return fmt.Errorf("%s has a control character", what)
	}
	return nil
}

func gold(what string, n int64) error {
	if n < 0 || n > MaxGold {
		return fmt.Errorf("%s is %d gold, want 0 to %d", what, n, int64(MaxGold))
	}
	return nil
}

// Check says what is wrong with a definition by itself.
func (n *NPC) Check() error {
	for _, err := range []error{
		text("a name", n.Name, MaxName, true), text("a look", n.Look, MaxLabel, true),
		text("the greeting", n.Greeting, MaxGreeting, false),
	} {
		if err != nil {
			return err
		}
	}
	if err := n.At.check(); err != nil {
		return fmt.Errorf("at: %w", err)
	}
	if n.PricePercent < 0 || n.PricePercent > 10_000 {
		return fmt.Errorf("price_percent %d, want 0 to 10000", n.PricePercent)
	}
	if math.Abs(n.Facing) > 360 {
		return fmt.Errorf("facing %v, want degrees from 0 to 360", n.Facing)
	}
	for i, l := range n.Store {
		if err := text("a label", l.Label, MaxLabel, true); err != nil {
			return fmt.Errorf("store line %d: %w", i+1, err)
		}
		for _, t := range l.Tabs {
			if err := text("a label", t.Label, MaxLabel, true); err != nil {
				return fmt.Errorf("store line %q: a tab %w", l.Label, err)
			}
			for _, g := range t.Goods {
				if g.Item == "" {
					return fmt.Errorf("store line %q, tab %q: a good without an item", l.Label, t.Label)
				}
				if g.Price != nil {
					if err := gold("the price of "+g.Item, *g.Price); err != nil {
						return err
					}
				}
			}
		}
	}
	if len(n.Trips) > MaxTrips {
		return fmt.Errorf("%d trips, at most %d", len(n.Trips), MaxTrips)
	}
	for i, t := range n.Trips {
		err := errors.Join(text("a label", t.Label, MaxLabel, true), text("the question", t.Confirm, MaxGreeting, false),
			gold("the fee", t.Fee), t.To.check())
		if err == nil && (t.MinLevel < 0 || t.MaxLevel < 0 || t.MinLevel > 255 || t.MaxLevel > 255 ||
			t.MaxLevel != 0 && t.MaxLevel < t.MinLevel) {
			err = fmt.Errorf("levels %d to %d", t.MinLevel, t.MaxLevel)
		}
		if err != nil {
			return fmt.Errorf("trip %d: %w", i+1, err)
		}
	}
	return nil
}

// Angle is Facing as a spawn record has it: 0 east, a quarter turn 16384,
// against the clock.
func (n *NPC) Angle() uint16 {
	turn := math.Mod(90-n.Facing, 360)
	if turn < 0 {
		turn += 360
	}
	return uint16(int(math.Round(turn/360*65536)) & 0xffff)
}

// Ready is a definition worked out against the item table.
type Ready struct {
	Shop *testnpc.Shop
	// Prices is what a good costs here, for those that do not cost their own
	// price.
	Prices map[int64]int64
	// Missing are the goods named that the item table lacks. Bargains are those
	// that cost less here than any store pays for them.
	Missing, Bargains []string
}

// Resolve works out the store and the talk lines. own and sells are an item's
// price and what a store pays for it (shop.Price, shop.SellValue).
func (n *NPC) Resolve(items []*refdata.Item, own, sells func(*refdata.Item) int64) (*Ready, error) {
	byCode := make(map[string]*refdata.Item, len(items))
	byID := make(map[int64]*refdata.Item, len(items))
	for _, it := range items {
		byCode[it.CodeName], byID[it.ID] = it, it
	}
	out := &Ready{Prices: map[int64]int64{}}
	d := testnpc.Definition{Name: n.Name, Model: n.Look, Greeting: n.Greeting}
	for _, l := range n.Store {
		line := testnpc.Line{Label: l.Label}
		for _, t := range l.Tabs {
			tab := testnpc.Tab{Label: t.Label}
			for _, g := range t.Goods {
				it := byCode[g.Item]
				if it == nil {
					out.Missing = append(out.Missing, g.Item)
					continue
				}
				tab.Rules = append(tab.Rules, testnpc.Rule{Code: "^" + regexp.QuoteMeta(g.Item) + "$"})
				if g.Price == nil {
					continue
				}
				if was, ok := out.Prices[it.ID]; ok && was != *g.Price {
					return nil, fmt.Errorf("%s has two prices, %d and %d", g.Item, was, *g.Price)
				}
				out.Prices[it.ID] = *g.Price
			}
			tab.Rules = append(tab.Rules, t.Rules...)
			if len(tab.Rules) > 0 {
				line.Tabs = append(line.Tabs, tab)
			}
		}
		if len(line.Tabs) > 0 {
			d.Lines = append(d.Lines, line)
		}
	}
	for i, t := range n.Trips {
		d.Actions = append(d.Actions, testnpc.Action{ID: uint8(i + 1), Label: t.Label, Confirm: t.Confirm, Do: ActionTrip})
	}
	if err := d.Compile(); err != nil {
		return nil, err
	}
	out.Shop = d.Resolve(items)
	if size := len(out.Shop.Encode(0)); size > proto.MaxPayload {
		return nil, fmt.Errorf("the store takes %d bytes, at most %d: fewer goods, or two NPCs", size, proto.MaxPayload)
	}
	if size := len(out.Shop.EncodeActions(0)); size > proto.MaxPayload {
		return nil, fmt.Errorf("the trips take %d bytes, at most %d", size, proto.MaxPayload)
	}
	for id := range out.Shop.Goods() {
		it := byID[id]
		price, set := out.Prices[id]
		if !set {
			switch {
			case n.Free:
				out.Prices[id], price = 0, 0
			case n.PricePercent > 0 && n.PricePercent != 100 && own(it) > 0: // one without a price costs something else
				price = percent(own(it), n.PricePercent)
				out.Prices[id] = price
			default:
				continue
			}
		}
		if price < sells(it) {
			out.Bargains = append(out.Bargains, it.CodeName)
		}
	}
	return out, nil
}

// percent is p hundredths of price, at least 1 and at most MaxGold.
func percent(price, p int64) int64 {
	if price > MaxGold {
		price = MaxGold
	}
	return min(max(price*p/100, 1), MaxGold)
}

// Spawn is the NPC in the world: ref its body's id, y the height it stands at.
// Its code name is no archive's, so nothing the server keeps by code name -- a
// quest, an event, a town's tax -- takes it for the NPC whose body it has.
func (n *NPC) Spawn(ref int64, uid uint32, y float32, store bool) npcspawn.NPC {
	out := npcspawn.NPC{
		Record: npcspawn.Record{
			RefID: uint32(ref), UID: uid, Region: uint16(n.At.Region),
			X: float32(n.At.X), Y: y, Z: float32(n.At.Z), Angle: n.Angle(),
			Flags: npcspawn.FlagName | npcspawn.FlagInteractions, Name: n.Name,
		},
		Code: CodePrefix + n.Name, Shop: store, Source: npcspawn.FromDefinition,
	}
	if store {
		out.Interact = []byte{1}
	}
	return out
}

// CodePrefix begins the code name the server gives such an NPC.
const CodePrefix = "OWN_NPC_"
