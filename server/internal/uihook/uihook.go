// Package uihook is the generic UI hook (round 949, OURS): a menu every
// client shows, windows and HUD lines for one player, and what the player
// pressed. A tool (a filter such as OpenFilter, or any other) describes them
// through the control API (internal/control/ui949.go); the session layer
// (internal/session/ui949.go) keeps each player's and sends them on the
// client's wire; the client draws them with its own window parts. The hook
// holds no feature: with no tool nothing is shown and no packet is sent.
//
// This package is the shared, pure part: the document a window is made of,
// its checks and limits, the canonical form sent to the client, and the
// wire's messages. docs/CONTROL_API.md ("The UI hook") and
// docs/protocol/ui_hook.md are the references.
//
// Everything here is plain text: no markup, no links, no pictures, nothing
// the client runs. A text that carries a control character, a bidirectional
// override or a line separator is refused, so what a player reads is what
// the tool wrote.
package uihook

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/wiretext"
)

// The messages (OURS; OpenSRO's own low range, 0x0140..0x0145 free before
// this round). Strings are u16 length + UTF-8 bytes, little-endian, as
// everywhere on OpenSRO's wire.
const (
	// OpHello, C->S {u8 version}: the client can show the hook's menu,
	// windows and HUD lines, in this version of the document. Sent once
	// after its login is accepted.
	OpHello uint16 = 0x0140
	// OpMenu, S->C {u8 count, count x (str id, str label)}: the whole menu,
	// replacing the one shown; 0 entries takes the button away.
	OpMenu uint16 = 0x0141
	// OpWindow, S->C {str id, str document}: one window, opened or replaced
	// in place; the document is the canonical JSON (Canonical).
	OpWindow uint16 = 0x0142
	// OpClose, S->C {str id}: the window closes (the tool's DELETE).
	OpClose uint16 = 0x0143
	// OpHud, S->C {u8 set, str id, str text, u8 countdown, u32 ms}: a HUD
	// line set (1) or removed (0); with countdown 1 the client counts ms
	// down to 0 by itself.
	OpHud uint16 = 0x0144
	// OpReport, C->S {u8 kind, ...}: what the player did (ReportMenu,
	// ReportAction, ReportClosed).
	OpReport uint16 = 0x0145
)

// Version is the document version this server speaks.
const Version = 1

// The report kinds (OpReport's first byte).
const (
	// ReportMenu: {str entry} -- a menu entry was picked.
	ReportMenu byte = 1
	// ReportAction: {str window, str button, u8 n, n x (str id, str value),
	// u8 m, m x (str id, u16 row)} -- a button was pressed, with the
	// window's inputs and picked rows.
	ReportAction byte = 2
	// ReportClosed: {str window} -- the player closed the window.
	ReportClosed byte = 3
)

// The limits (OURS, proposed in round 949; docs/CONTROL_API.md "Limits").
// Characters are Unicode code points.
const (
	MaxMenuEntries   = 16
	MaxLabelChars    = 32
	MaxWindows       = 8
	MaxDocumentBytes = 16 << 10
	// MaxParts is the most blocks one window holds, those inside its tabs
	// included.
	MaxParts         = 32
	MaxTitleChars    = 48
	MaxIDChars       = 32
	MaxTextChars     = 2000
	MaxTableRows     = 200
	MaxTableColumns  = 8
	MaxCellChars     = 64
	MaxListItems     = 200
	MaxTabs          = 6
	MaxButtons       = 8
	MaxInputChars    = 64
	MaxHudLines      = 4
	MaxHudChars      = 80
	MaxHudUntilDays  = 30
	ReportsPerSecond = 5
)

// MaxWireDocument bounds a canonical document on the wire: a string's u16
// length, under the frame's own payload limit (proto.MaxPayload, 32767).
const MaxWireDocument = 32000

// The block kinds.
const (
	KindText    = "text"
	KindTable   = "table"
	KindList    = "list"
	KindInput   = "input"
	KindButtons = "buttons"
	KindTabs    = "tabs"
)

// Kinds lists the block kinds, in the documentation's order.
var Kinds = []string{KindText, KindTable, KindList, KindInput, KindButtons, KindTabs}

// Limits are the limits by the names the capabilities and the refusals use.
func Limits() map[string]int {
	return map[string]int{
		"menu_entries": MaxMenuEntries, "label_chars": MaxLabelChars, "windows_per_player": MaxWindows,
		"document_bytes": MaxDocumentBytes, "document_parts": MaxParts, "title_chars": MaxTitleChars,
		"id_chars": MaxIDChars, "text_chars": MaxTextChars, "table_rows": MaxTableRows,
		"table_columns": MaxTableColumns, "cell_chars": MaxCellChars, "list_items": MaxListItems,
		"tabs": MaxTabs, "buttons_per_row": MaxButtons, "input_chars": MaxInputChars,
		"hud_lines": MaxHudLines, "hud_chars": MaxHudChars, "hud_until_days": MaxHudUntilDays,
		"reports_per_second": ReportsPerSecond,
	}
}

// LimitError is a value over one of the limits; Limit is its name.
type LimitError struct {
	Limit   string
	Message string
}

func (e *LimitError) Error() string { return "limit " + e.Limit + ": " + e.Message }

func overLimit(limit, format string, a ...any) error {
	return &LimitError{Limit: limit, Message: fmt.Sprintf(format, a...)}
}

// AutoEquip describes the last set available through this menu entry.
// Only the control API sees it. Clients receive just ID and label.
type AutoEquip struct {
	Grade     string `json:"grade"`
	BelowTop  int    `json:"below_top"`
	Plus      int    `json:"plus"`
	ClericRod bool   `json:"cleric_rod"`
}

// Entry is one menu entry.
type Entry struct {
	AutoEquip *AutoEquip `json:"auto_equip,omitempty"`
	ID        string     `json:"id"`
	Label     string     `json:"label"`
}

// Button is one button of a buttons block.
type Button struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Tab is one tab of a tabs block: its label and its blocks (no tabs among
// them).
type Tab struct {
	Label  string  `json:"label"`
	Blocks []Block `json:"blocks"`
}

// Block is one part of a window. Kind says which fields it takes:
//
//   - text: text (up to MaxTextChars, line breaks kept);
//   - table: columns (1..MaxTableColumns headers), rows (up to MaxTableRows,
//     each at most as many cells as columns), pick (rows can be picked; then
//     id is required);
//   - list: id, items (up to MaxListItems): pick one;
//   - input: id, label (optional), value (optional), max (1..MaxInputChars,
//     MaxInputChars when 0);
//   - buttons: buttons (1..MaxButtons);
//   - tabs: tabs (1..MaxTabs), each with blocks.
type Block struct {
	Kind    string     `json:"kind"`
	ID      string     `json:"id,omitempty"`
	Text    string     `json:"text,omitempty"`
	Label   string     `json:"label,omitempty"`
	Columns []string   `json:"columns,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
	Pick    bool       `json:"pick,omitempty"`
	Items   []string   `json:"items,omitempty"`
	// Value is an input's text; absent, the client keeps what the player
	// typed in an input of that id when the window is replaced.
	Value   *string  `json:"value,omitempty"`
	Max     int      `json:"max,omitempty"`
	Buttons []Button `json:"buttons,omitempty"`
	Tabs    []Tab    `json:"tabs,omitempty"`
}

// Doc is a window's document.
type Doc struct {
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
}

// ---- text rules --------------------------------------------------------------

// badRune reports a character a plain text may not carry: a control
// character (a line break only where lines are allowed), the line and
// paragraph separators, the bidirectional embeddings, overrides and isolates,
// and the interlinear annotations -- the characters that make a text read
// otherwise than it is written.
func badRune(r rune, lines bool) bool {
	switch {
	case r == '\n':
		return !lines
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
		return true
	case r == 0x2028, r == 0x2029:
		return true
	case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	case r >= 0xfff9 && r <= 0xfffb:
		return true
	}
	return false
}

// plain checks a text of at most max characters (min at least), what names
// it in a refusal, and limit the limit's name.
func plain(what, s string, min, max int, lines bool, limit string) error {
	if !utf8.ValidString(s) {
		return fmt.Errorf("%s: not valid UTF-8", what)
	}
	n := utf8.RuneCountInString(s)
	if n < min {
		if min == 1 {
			return fmt.Errorf("%s: empty", what)
		}
		return fmt.Errorf("%s: at least %d characters", what, min)
	}
	if n > max {
		return overLimit(limit, "%s has %d characters; at most %d", what, n, max)
	}
	for _, r := range s {
		if badRune(r, lines) {
			return fmt.Errorf("%s: plain text only (character U+%04X is not allowed)", what, r)
		}
	}
	return nil
}

// CheckID is an id's rule: 1..MaxIDChars of A-Z a-z 0-9 . _ : -.
func CheckID(what, id string) error {
	if id == "" {
		return fmt.Errorf("%s: empty", what)
	}
	if len(id) > MaxIDChars {
		return overLimit("id_chars", "%s has %d characters; at most %d", what, len(id), MaxIDChars)
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._:-", c) >= 0) {
			return fmt.Errorf("%s: letters, digits and . _ : - only", what)
		}
	}
	return nil
}

// Clean is a player's text made plain: the characters plain text may not
// carry dropped, cut to max characters.
func Clean(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	n := 0
	for _, r := range s {
		if badRune(r, false) {
			continue
		}
		if n == max {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// ---- the menu ------------------------------------------------------------------

// CheckMenu checks a menu: at most MaxMenuEntries, each id unique, each label
// 1..MaxLabelChars of plain text.
func CheckMenu(entries []Entry) error {
	if len(entries) > MaxMenuEntries {
		return overLimit("menu_entries", "the menu has %d entries; at most %d", len(entries), MaxMenuEntries)
	}
	seen := map[string]bool{}
	for i, e := range entries {
		what := fmt.Sprintf("entry %d", i)
		if err := CheckID(what+" id", e.ID); err != nil {
			return err
		}
		if seen[e.ID] {
			return fmt.Errorf("%s: id %q is used twice", what, e.ID)
		}
		seen[e.ID] = true
		if err := plain(what+" label", e.Label, 1, MaxLabelChars, false, "label_chars"); err != nil {
			return err
		}
	}
	return nil
}

// ---- the document ----------------------------------------------------------------

// ParseDocument reads a window's document (the PUT's body): at most
// MaxDocumentBytes, exactly one JSON object, no unknown field anywhere. It
// returns the document checked, with defaults filled (an input's max), and
// its canonical JSON for the wire. A value over a limit is a *LimitError;
// anything else wrong is a plain error.
func ParseDocument(raw []byte) (*Doc, []byte, error) {
	if len(raw) > MaxDocumentBytes {
		return nil, nil, overLimit("document_bytes", "the document is %d bytes; at most %d", len(raw), MaxDocumentBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var d Doc
	if err := dec.Decode(&d); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil, errors.New("the body must be a JSON object")
		}
		return nil, nil, fmt.Errorf("the body: %v", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("the body must hold one JSON object")
	}
	if err := d.check(); err != nil {
		return nil, nil, err
	}
	wire, err := d.Canonical()
	if err != nil {
		return nil, nil, err
	}
	return &d, wire, nil
}

// Canonical is the document's JSON as the client gets it: only the known
// fields, no HTML escaping, no spaces.
func (d *Doc) Canonical() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	out := bytes.TrimRight(buf.Bytes(), "\n")
	if len(out) > MaxWireDocument {
		return nil, overLimit("document_bytes", "the document is %d bytes as sent; at most %d", len(out), MaxWireDocument)
	}
	return out, nil
}

func (d *Doc) check() error {
	if err := plain("title", d.Title, 1, MaxTitleChars, false, "title_chars"); err != nil {
		return err
	}
	if len(d.Blocks) == 0 {
		return errors.New("blocks: a window needs at least one block")
	}
	c := checker{ids: map[string]string{}}
	for i := range d.Blocks {
		if err := c.block(&d.Blocks[i], fmt.Sprintf("block %d", i), false); err != nil {
			return err
		}
	}
	if c.parts > MaxParts {
		return overLimit("document_parts", "the window has %d blocks; at most %d", c.parts, MaxParts)
	}
	return nil
}

type checker struct {
	parts int
	tabs  int
	// ids are the ids used so far (buttons, inputs, picks) and what used them.
	ids map[string]string
}

func (c *checker) use(id, what string) error {
	if other, ok := c.ids[id]; ok {
		return fmt.Errorf("%s: id %q is already %s's", what, id, other)
	}
	c.ids[id] = what
	return nil
}

// only refuses a field that is not this kind's.
func only(b *Block, what string, allowed ...string) error {
	has := map[string]bool{
		"id": b.ID != "", "text": b.Text != "", "label": b.Label != "", "columns": b.Columns != nil,
		"rows": b.Rows != nil, "pick": b.Pick, "items": b.Items != nil, "value": b.Value != nil,
		"max": b.Max != 0, "buttons": b.Buttons != nil, "tabs": b.Tabs != nil,
	}
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	names := make([]string, 0, len(has))
	for k := range has {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if has[k] && !ok[k] {
			return fmt.Errorf("%s (%s): %q is not a %s block's field", what, b.Kind, k, b.Kind)
		}
	}
	return nil
}

func (c *checker) block(b *Block, what string, inTab bool) error {
	c.parts++
	if c.parts > MaxParts {
		return overLimit("document_parts", "the window has more than %d blocks", MaxParts)
	}
	switch b.Kind {
	case KindText:
		if err := only(b, what, "text"); err != nil {
			return err
		}
		return plain(what+" text", b.Text, 1, MaxTextChars, true, "text_chars")
	case KindTable:
		if err := only(b, what, "id", "columns", "rows", "pick"); err != nil {
			return err
		}
		if len(b.Columns) == 0 {
			return fmt.Errorf("%s (table): columns: at least one", what)
		}
		if len(b.Columns) > MaxTableColumns {
			return overLimit("table_columns", "%s (table) has %d columns; at most %d", what, len(b.Columns), MaxTableColumns)
		}
		for j, col := range b.Columns {
			if err := plain(fmt.Sprintf("%s column %d", what, j), col, 0, MaxLabelChars, false, "label_chars"); err != nil {
				return err
			}
		}
		if len(b.Rows) > MaxTableRows {
			return overLimit("table_rows", "%s (table) has %d rows; at most %d", what, len(b.Rows), MaxTableRows)
		}
		for r, row := range b.Rows {
			if len(row) > len(b.Columns) {
				return overLimit("table_columns", "%s (table) row %d has %d cells; the table has %d columns", what, r, len(row), len(b.Columns))
			}
			for j, cell := range row {
				if err := plain(fmt.Sprintf("%s row %d cell %d", what, r, j), cell, 0, MaxCellChars, false, "cell_chars"); err != nil {
					return err
				}
			}
		}
		if b.Rows == nil {
			b.Rows = [][]string{}
		}
		if b.Pick {
			if err := CheckID(what+" (table) id", b.ID); err != nil {
				return err
			}
			return c.use(b.ID, what)
		}
		if b.ID != "" {
			return fmt.Errorf("%s (table): id is for a table whose rows can be picked (pick: true)", what)
		}
		return nil
	case KindList:
		if err := only(b, what, "id", "items"); err != nil {
			return err
		}
		if err := CheckID(what+" (list) id", b.ID); err != nil {
			return err
		}
		if len(b.Items) > MaxListItems {
			return overLimit("list_items", "%s (list) has %d items; at most %d", what, len(b.Items), MaxListItems)
		}
		for j, it := range b.Items {
			if err := plain(fmt.Sprintf("%s item %d", what, j), it, 0, MaxCellChars, false, "cell_chars"); err != nil {
				return err
			}
		}
		if b.Items == nil {
			b.Items = []string{}
		}
		return c.use(b.ID, what)
	case KindInput:
		if err := only(b, what, "id", "label", "value", "max"); err != nil {
			return err
		}
		if err := CheckID(what+" (input) id", b.ID); err != nil {
			return err
		}
		if err := plain(what+" (input) label", b.Label, 0, MaxLabelChars, false, "label_chars"); err != nil {
			return err
		}
		if b.Max == 0 {
			b.Max = MaxInputChars
		}
		if b.Max < 1 || b.Max > MaxInputChars {
			return overLimit("input_chars", "%s (input) max is %d; 1 to %d", what, b.Max, MaxInputChars)
		}
		if b.Value != nil {
			if err := plain(what+" (input) value", *b.Value, 0, b.Max, false, "input_chars"); err != nil {
				return err
			}
		}
		return c.use(b.ID, what)
	case KindButtons:
		if err := only(b, what, "buttons"); err != nil {
			return err
		}
		if len(b.Buttons) == 0 {
			return fmt.Errorf("%s (buttons): at least one button", what)
		}
		if len(b.Buttons) > MaxButtons {
			return overLimit("buttons_per_row", "%s (buttons) has %d buttons; at most %d", what, len(b.Buttons), MaxButtons)
		}
		for j, btn := range b.Buttons {
			bw := fmt.Sprintf("%s button %d", what, j)
			if err := CheckID(bw+" id", btn.ID); err != nil {
				return err
			}
			if err := plain(bw+" label", btn.Label, 1, MaxLabelChars, false, "label_chars"); err != nil {
				return err
			}
			if err := c.use(btn.ID, bw); err != nil {
				return err
			}
		}
		return nil
	case KindTabs:
		if inTab {
			return fmt.Errorf("%s (tabs): tabs cannot hold tabs", what)
		}
		if err := only(b, what, "tabs"); err != nil {
			return err
		}
		c.tabs++
		if c.tabs > 1 {
			return fmt.Errorf("%s (tabs): a window has at most one tabs block", what)
		}
		if len(b.Tabs) == 0 {
			return fmt.Errorf("%s (tabs): at least one tab", what)
		}
		if len(b.Tabs) > MaxTabs {
			return overLimit("tabs", "%s (tabs) has %d tabs; at most %d", what, len(b.Tabs), MaxTabs)
		}
		for t := range b.Tabs {
			tab := &b.Tabs[t]
			tw := fmt.Sprintf("%s tab %d", what, t)
			if err := plain(tw+" label", tab.Label, 1, MaxLabelChars, false, "label_chars"); err != nil {
				return err
			}
			if len(tab.Blocks) == 0 {
				return fmt.Errorf("%s: a tab needs at least one block", tw)
			}
			for i := range tab.Blocks {
				if err := c.block(&tab.Blocks[i], fmt.Sprintf("%s block %d", tw, i), true); err != nil {
					return err
				}
			}
		}
		return nil
	case "":
		return fmt.Errorf("%s: kind is required (%s)", what, strings.Join(Kinds, ", "))
	}
	return fmt.Errorf("%s: unknown kind %q (want %s)", what, b.Kind, strings.Join(Kinds, ", "))
}

// ---- what a report may name -------------------------------------------------------

// Form is what a window's reports may name: its buttons, its inputs (each
// with its max characters) and its pickable tables and lists (each with its
// row count).
type Form struct {
	Buttons map[string]bool
	Inputs  map[string]int
	Picks   map[string]int
}

// Form is d's.
func (d *Doc) Form() Form {
	f := Form{Buttons: map[string]bool{}, Inputs: map[string]int{}, Picks: map[string]int{}}
	var walk func(bs []Block)
	walk = func(bs []Block) {
		for i := range bs {
			b := &bs[i]
			switch b.Kind {
			case KindButtons:
				for _, btn := range b.Buttons {
					f.Buttons[btn.ID] = true
				}
			case KindInput:
				f.Inputs[b.ID] = b.Max
			case KindTable:
				if b.Pick {
					f.Picks[b.ID] = len(b.Rows)
				}
			case KindList:
				f.Picks[b.ID] = len(b.Items)
			case KindTabs:
				for _, t := range b.Tabs {
					walk(t.Blocks)
				}
			}
		}
	}
	walk(d.Blocks)
	return f
}

// Accept is what a reported press may carry into the feed: nil maps and
// false when the button is not the window's; otherwise the inputs the
// window has (cleaned and cut to their max) and the picks of its pickable
// blocks within their rows. Whatever else the report named is dropped.
func (f Form) Accept(r Report) (inputs map[string]string, picks map[string]int, ok bool) {
	if !f.Buttons[r.Button] {
		return nil, nil, false
	}
	inputs = map[string]string{}
	for id, v := range r.Inputs {
		if max, has := f.Inputs[id]; has {
			inputs[id] = Clean(v, max)
		}
	}
	picks = map[string]int{}
	for id, row := range r.Picks {
		if n, has := f.Picks[id]; has && row >= 0 && row < n {
			picks[id] = row
		}
	}
	return inputs, picks, true
}

// ---- HUD lines ----------------------------------------------------------------------

// HudLine is one HUD line: its text and, when set, the unix time the client
// counts down to.
type HudLine struct {
	Text  string `json:"text"`
	Until *int64 `json:"until"`
}

// CheckHud checks a HUD line at now: 1..MaxHudChars of plain text; until,
// when given, not before 0 and at most MaxHudUntilDays after now (a time
// already past is taken: the client shows 0).
func CheckHud(l HudLine, now time.Time) error {
	if err := plain("text", l.Text, 1, MaxHudChars, false, "hud_chars"); err != nil {
		return err
	}
	if l.Until != nil {
		if *l.Until < 0 {
			return errors.New("until: a unix time in seconds, not negative")
		}
		if max := now.Add(MaxHudUntilDays * 24 * time.Hour).Unix(); *l.Until > max {
			return overLimit("hud_until_days", "until is more than %d days ahead", MaxHudUntilDays)
		}
	}
	return nil
}

// Remaining is how long the client counts down from now, in milliseconds
// (0 for a time past; capped at MaxHudUntilDays).
func (l HudLine) Remaining(now time.Time) uint32 {
	if l.Until == nil {
		return 0
	}
	ms := time.Unix(*l.Until, 0).Sub(now).Milliseconds()
	if ms < 0 {
		return 0
	}
	if most := int64(MaxHudUntilDays) * 24 * 3600 * 1000; ms > most {
		ms = most
	}
	return uint32(ms)
}

// ---- the wire -------------------------------------------------------------------------

func putStr(out []byte, s string) []byte {
	b := []byte(s)
	if len(b) > 0xffff {
		b = b[:0xffff]
	}
	out = binary.LittleEndian.AppendUint16(out, uint16(len(b)))
	return append(out, b...)
}

// EncodeHello is OpHello's body.
func EncodeHello(version int) []byte { return []byte{byte(version)} }

// ErrHello is a hello the server cannot read.
var ErrHello = errors.New("uihook: unreadable hello")

// DecodeHello reads OpHello: the version, 1 or more (a newer client's
// version is answered as this server's own).
func DecodeHello(b []byte) (int, error) {
	if len(b) < 1 || b[0] == 0 {
		return 0, ErrHello
	}
	return int(b[0]), nil
}

// EncodeMenu is OpMenu's body.
func EncodeMenu(entries []Entry) []byte {
	out := []byte{byte(len(entries))}
	for _, e := range entries {
		out = putStr(out, e.ID)
		out = putStr(out, e.Label)
	}
	return out
}

// EncodeWindow is OpWindow's body.
func EncodeWindow(id string, canonical []byte) []byte {
	return putStr(putStr(nil, id), string(canonical))
}

// EncodeClose is OpClose's body.
func EncodeClose(id string) []byte { return putStr(nil, id) }

// EncodeHud is OpHud's body: a line set (with its countdown when until is
// set) or, with l nil, removed.
func EncodeHud(id string, l *HudLine, now time.Time) []byte {
	if l == nil {
		out := putStr([]byte{0}, id)
		out = putStr(out, "")
		return append(out, 0, 0, 0, 0, 0)
	}
	out := putStr([]byte{1}, id)
	out = putStr(out, l.Text)
	if l.Until == nil {
		return append(out, 0, 0, 0, 0, 0)
	}
	out = append(out, 1)
	return binary.LittleEndian.AppendUint32(out, l.Remaining(now))
}

// Report is OpReport, as the client sent it (not yet checked against a
// window: Form.Accept).
type Report struct {
	Kind   byte
	Entry  string
	Window string
	Button string
	Inputs map[string]string
	Picks  map[string]int
}

// Report bounds (OURS): what one report may hold before it is read at all.
const (
	reportMaxID    = 4 * MaxIDChars
	reportMaxValue = 4 * MaxInputChars
	reportMaxPairs = MaxParts
)

// ErrReport is a report the server cannot read; it is dropped.
var ErrReport = errors.New("uihook: unreadable report")

type reader struct {
	b   []byte
	bad bool
}

func (r *reader) u8() byte {
	if len(r.b) < 1 {
		r.bad = true
		return 0
	}
	v := r.b[0]
	r.b = r.b[1:]
	return v
}

func (r *reader) u16() int {
	if len(r.b) < 2 {
		r.bad = true
		return 0
	}
	v := binary.LittleEndian.Uint16(r.b)
	r.b = r.b[2:]
	return int(v)
}

func (r *reader) str(max int) string {
	n := r.u16()
	if r.bad || n > max || n > len(r.b) {
		r.bad = true
		return ""
	}
	s := wiretext.String(r.b[:n])
	r.b = r.b[n:]
	return s
}

// DecodeReport reads OpReport, refusing one whose strings or counts are over
// the report bounds or that has bytes left over.
func DecodeReport(b []byte) (Report, error) {
	r := &reader{b: b}
	rep := Report{Kind: r.u8()}
	switch rep.Kind {
	case ReportMenu:
		rep.Entry = r.str(reportMaxID)
	case ReportClosed:
		rep.Window = r.str(reportMaxID)
	case ReportAction:
		rep.Window = r.str(reportMaxID)
		rep.Button = r.str(reportMaxID)
		n := int(r.u8())
		if n > reportMaxPairs {
			return Report{}, ErrReport
		}
		rep.Inputs = map[string]string{}
		for i := 0; i < n && !r.bad; i++ {
			id := r.str(reportMaxID)
			rep.Inputs[id] = r.str(reportMaxValue)
		}
		m := int(r.u8())
		if m > reportMaxPairs {
			return Report{}, ErrReport
		}
		rep.Picks = map[string]int{}
		for i := 0; i < m && !r.bad; i++ {
			id := r.str(reportMaxID)
			rep.Picks[id] = r.u16()
		}
	default:
		return Report{}, ErrReport
	}
	if r.bad || len(r.b) != 0 {
		return Report{}, ErrReport
	}
	return rep, nil
}

// EncodeReport is OpReport's body (the client's; tests and bots).
func EncodeReport(rep Report) []byte {
	out := []byte{rep.Kind}
	switch rep.Kind {
	case ReportMenu:
		out = putStr(out, rep.Entry)
	case ReportClosed:
		out = putStr(out, rep.Window)
	case ReportAction:
		out = putStr(out, rep.Window)
		out = putStr(out, rep.Button)
		ids := make([]string, 0, len(rep.Inputs))
		for id := range rep.Inputs {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out = append(out, byte(len(ids)))
		for _, id := range ids {
			out = putStr(putStr(out, id), rep.Inputs[id])
		}
		ids = ids[:0]
		for id := range rep.Picks {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		out = append(out, byte(len(ids)))
		for _, id := range ids {
			out = binary.LittleEndian.AppendUint16(putStr(out, id), uint16(rep.Picks[id]))
		}
	}
	return out
}
