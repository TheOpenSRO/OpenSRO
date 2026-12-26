// Package events is the server's feed of what it refuses and enforces on
// its own (round 908, OURS): a login it refuses, a connection it ends, a
// muted player's chat it drops, a trade it refuses by a ban or an operator's
// rule, and every mute, ban, unban and kick a GM or a control API token
// makes. The control API serves it as GET /v1/events (docs/CONTROL_API.md,
// "Events"), so a tool such as a filter's panel can show why a player was
// turned away.
//
// The feed is an in-memory ring of the newest events (-control-events-size,
// DefaultCapacity). Ids count up from 1 in each process; a boot id, random
// per process, tells a reader that the server restarted and the ids began
// again. A reader that falls further behind than the ring holds is told how
// many events it missed.
//
// Nothing here decides anything: each rule publishes at the one place it
// refuses or acts (session.LoginService.Login, session.restricted, the
// round-904 rule helpers, session.GMSessions' kicks, the GM rules in
// internal/gm). An event never carries a password, a token's secret, a chat
// line's text or a whole device id: only the 12-hex tag.
//
// Round 921 (OURS) adds what a token gave or sent (message_sent,
// silk_granted, item_granted) and plain facts of the game for any tool to
// follow (unique_spawned, unique_killed, pvp_kill, exchange_done,
// stall_sold, plus_reached, level_up). The game publishes each fact where
// it decides it and holds no opinion about it: what a tool does with a fact
// (a ranking, a reward, an announcement) is the tool's.
package events

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/worldmap"
)

// The kinds.
const (
	// KindLoginRefused: a login the server refused for its own reasons.
	KindLoginRefused = "login_refused"
	// KindKicked: a connection the server ended (a GM's or a token's kick, a
	// ban's, a protocol rule's).
	KindKicked = "kicked"
	// KindChatDropped: a chat-banned player's line (or letter, notice, global)
	// dropped.
	KindChatDropped = "chat_dropped"
	// KindTradeRefused: a trade-banned player's exchange or stall refused.
	KindTradeRefused = "trade_refused"
	// KindRuleRefused: an action refused by an operator's level minimum or
	// delay (round 904), blocked skill, item or job, or job limit (round
	// 913).
	KindRuleRefused = "rule_refused"
	// The punishments a GM or a token set or lift.
	KindMuted         = "muted"
	KindUnmuted       = "unmuted"
	KindTradeBanned   = "trade_banned"
	KindTradeUnbanned = "trade_unbanned"
	KindBanned        = "banned"
	KindUnbanned      = "unbanned"

	// Round 921: what a control API token gave or sent (by, request_id).
	KindMessageSent = "message_sent"
	KindSilkGranted = "silk_granted"
	KindItemGranted = "item_granted"

	// Round 921: facts of the game, published where the game decides them;
	// never rate-limited.
	KindUniqueSpawned = "unique_spawned"
	KindUniqueKilled  = "unique_killed"
	KindPvPKill       = "pvp_kill"
	KindExchangeDone  = "exchange_done"
	KindStallSold     = "stall_sold"
	KindPlusReached   = "plus_reached"
	KindLevelUp       = "level_up"

	// Round 924: what a control API token changed (by, request_id).
	KindCharacterChanged   = "character_changed"
	KindItemTaken          = "item_taken"
	KindStorageChanged     = "storage_changed"
	KindGuildChanged       = "guild_changed"
	KindGuildMemberKicked  = "guild_member_kicked"
	KindGuildMasterChanged = "guild_master_changed"
	KindGuildDisbanded     = "guild_disbanded"
	KindUnionChanged       = "union_changed"

	// Round 949: what a player did in the UI hook's menu and windows
	// (internal/session/ui949.go): a menu entry picked, a window's button
	// pressed (with its inputs and picked rows), a window closed.
	KindUIMenu   = "ui_menu"
	KindUIAction = "ui_action"
	KindUIClosed = "ui_closed"

	// Round 950: a character's new name, by a control API token (code
	// "api") or the name change scroll at character select ("scroll").
	KindCharacterRenamed = "character_renamed"
	// Round 1181: a player's teleport is done.
	KindTeleported = "teleported"
)

// Kinds lists every kind, in the documentation's order.
var Kinds = []string{KindLoginRefused, KindKicked, KindChatDropped, KindTradeRefused, KindRuleRefused,
	KindMuted, KindUnmuted, KindTradeBanned, KindTradeUnbanned, KindBanned, KindUnbanned,
	KindMessageSent, KindSilkGranted, KindItemGranted,
	KindUniqueSpawned, KindUniqueKilled, KindPvPKill, KindExchangeDone, KindStallSold, KindPlusReached, KindLevelUp,
	KindCharacterChanged, KindItemTaken, KindStorageChanged, KindGuildChanged, KindGuildMemberKicked,
	KindGuildMasterChanged, KindGuildDisbanded, KindUnionChanged,
	KindUIMenu, KindUIAction, KindUIClosed, KindCharacterRenamed, KindTeleported}

// By's values for what nobody did by hand.
const (
	// ByServer is a rule of the server's own (the automatic block for wrong
	// passwords, a protocol rule's disconnect).
	ByServer = "server"
)

// DefaultCapacity is the ring's size when -control-events-size is not set.
const DefaultCapacity = 10000

// MaxCapacity bounds -control-events-size.
const MaxCapacity = 1000000

// RateWindow is how long a rate-limited key stays quiet after an event
// (PublishLimited).
const RateWindow = time.Minute

// TagLen is a device tag's length (device.TagLen); a longer Device is cut.
const TagLen = 12

// Event is one entry. Fields that do not apply are left out of the JSON.
type Event struct {
	// ID counts from 1 in this process.
	ID uint64 `json:"id"`
	// Time is when it happened (UTC; RFC 3339 in JSON).
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
	// Code says which rule or which cause (the kinds table in
	// docs/CONTROL_API.md).
	Code string `json:"code"`
	// Action is what was refused or dropped (rule_refused: exchange, stall,
	// global_chat, and since round 913 skill_use, skill_learn, item_use,
	// job_join, job_suit; chat_dropped and trade_refused: the request).
	Action    string `json:"action,omitempty"`
	Character string `json:"character,omitempty"`
	Account   string `json:"account,omitempty"`
	AccountID int64  `json:"account_id,omitempty"`
	IP        string `json:"ip,omitempty"`
	// Device is the client's device tag (12 hex characters), never the
	// whole id.
	Device string `json:"device,omitempty"`
	// Message is the text the player was shown, when the server sent text.
	Message string `json:"message,omitempty"`
	// MessageKey is the client's own message the player was shown, by its
	// text key (UIIT_...), when the server answered with a code the client
	// words itself (round 913's rules; docs/CONTROL_API.md).
	MessageKey string `json:"message_key,omitempty"`
	// Subject is what a rule_refused event's action named (round 913): a
	// skill's or an item's code name, or a job kind; SubjectID the skill's
	// or item's ref id.
	Subject   string `json:"subject,omitempty"`
	SubjectID int64  `json:"subject_id,omitempty"`
	// Limit is the limit a refused action met (round 913's job limits).
	Limit int `json:"limit,omitempty"`
	// Rule is the id of the scoped rule that refused (round 934; code
	// scoped_rule).
	Rule string `json:"rule,omitempty"`
	// Reason is a punishment's reason (what a blocked player is shown at the
	// login).
	Reason string `json:"reason,omitempty"`
	// Until is a punishment's end; Forever is set instead for one with none.
	Until   *time.Time `json:"until,omitempty"`
	Forever bool       `json:"forever,omitempty"`
	// By is who acted: "gm:<account>", "control:<token name>" or "server".
	By string `json:"by,omitempty"`
	// Serial is the punishment's or device ban's record number.
	Serial int64 `json:"serial,omitempty"`
	// Suppressed is how many events of the same key PublishLimited held back
	// since the last one it let through.
	Suppressed int `json:"suppressed,omitempty"`

	// Round 921 (docs/CONTROL_API.md, "The kinds").

	// RequestID is the request_id a token sent with a grant or a message.
	RequestID string `json:"request_id,omitempty"`
	// As is how a message_sent was shown: system, whisper or banner. The
	// text itself is never in the event.
	As string `json:"as,omitempty"`
	// Amount is a silk_granted's asked change (negative takes away);
	// Changed what was really changed (a take stops at 0, so it can be
	// less, or 0); Balance the balance of that kind after it (0 included).
	Amount  int64  `json:"amount,omitempty"`
	Changed *int64 `json:"changed,omitempty"`
	Balance *int64 `json:"balance,omitempty"`
	// Item is the item a grant, a sale or an upgrade was about.
	Item *Item `json:"item,omitempty"`
	// Monster is a unique_spawned's or unique_killed's monster.
	Monster *Monster `json:"monster,omitempty"`
	// Zone, Region, X and Z are where it happened: the zone label, the
	// 16-bit region id (0: a place with no region frame) and the world
	// position in that zone's frame.
	Zone   string   `json:"zone,omitempty"`
	Region int      `json:"region,omitempty"`
	X      *float64 `json:"x,omitempty"`
	Z      *float64 `json:"z,omitempty"`
	// Local is the same place region-local (round 927,
	// worldmap.LocalOf): what PATCH /v1/characters/{name} takes back
	// unchanged as its position. Absent where a write could send no
	// character (an instance, a zone with no frame); its y absent where the
	// server keeps no height (a field monster's).
	Local *worldmap.Local `json:"local,omitempty"`
	// Killer and Victim are a pvp_kill's two players; Killer also a
	// unique_killed's. Party is the killer's party (every member's
	// character name, the killer included) and PartyKill whether the kill
	// went to that party (unique_killed).
	Killer    *Who     `json:"killer,omitempty"`
	Victim    *Who     `json:"victim,omitempty"`
	Party     []string `json:"party,omitempty"`
	PartyKill *bool    `json:"party_kill,omitempty"`
	// Sides are an exchange_done's two sides.
	Sides []Side `json:"sides,omitempty"`
	// Seller, Buyer and Price are a stall_sold's.
	Seller *Who   `json:"seller,omitempty"`
	Buyer  *Who   `json:"buyer,omitempty"`
	Price  *int64 `json:"price,omitempty"`
	// From and To are a level_up's levels: one event per level-up message,
	// so a gain of several levels at once is one event.
	From int `json:"from,omitempty"`
	To   int `json:"to,omitempty"`

	// Round 924 (docs/CONTROL_API.md, "Writes").

	// Changes are a character_changed's, guild_changed's or
	// guild_master_changed's fields, each with its value before and after.
	Changes []Change `json:"changes,omitempty"`
	// Guild is the guild a guild_* or union_changed event is about, and the
	// guild storage a storage_changed names.
	Guild *Ref `json:"guild,omitempty"`
	// UnionID is a union_changed's union.
	UnionID int64 `json:"union_id,omitempty"`
	// Container is where an item_taken or storage_changed happened:
	// inventory, equipment, job_slot, storage or guild_storage. Slot is the
	// slot in it.
	Container string `json:"container,omitempty"`
	Slot      *int   `json:"slot,omitempty"`
	// Gold is a storage_changed's gold moved: positive in, negative out.
	Gold *int64 `json:"gold,omitempty"`
	// Source is a character_changed's or item_taken's path: "live" through
	// the running game, "stored" into the stores of a character that is not
	// in the world.
	Source string `json:"source,omitempty"`

	// Round 950: a character_renamed's names before and after (Character
	// is the new one too).
	Old string `json:"old,omitempty"`
	New string `json:"new,omitempty"`

	// Destination is where a refused teleport would have arrived (round
	// 936, a scoped rule's rule_refused).
	Destination *Destination `json:"destination,omitempty"`

	// Round 949 (the UI hook). Entry is a ui_menu's entry id; Window a
	// ui_action's or ui_closed's window id, Button a ui_action's button id.
	// Inputs are the window's text inputs as the player left them (id ->
	// text, each cut to its input's max) and Picks its picked rows (id ->
	// row from 0); only ids the window has, so both are bounded by it.
	Entry  string            `json:"entry,omitempty"`
	Window string            `json:"window,omitempty"`
	Button string            `json:"button,omitempty"`
	Inputs map[string]string `json:"inputs,omitempty"`
	Picks  map[string]int    `json:"picks,omitempty"`
}

// Destination is a teleport's arrival (round 936): the zone label the
// character would be kept under, the 16-bit region and the region-local
// point (absent where the server cannot name one), or an instance world's
// code.
type Destination struct {
	Zone   string          `json:"zone,omitempty"`
	Region int             `json:"region,omitempty"`
	Local  *worldmap.Local `json:"local,omitempty"`
	World  string          `json:"world,omitempty"`
}

// Change is one field's change (round 924).
type Change struct {
	Field string `json:"field"`
	From  any    `json:"from"`
	To    any    `json:"to"`
}

// Ref names a guild (round 924).
type Ref struct {
	ID   int64  `json:"id"`
	Name string `json:"name,omitempty"`
}

// Who is a character in an event, with its account when it is known.
type Who struct {
	Character string `json:"character"`
	Account   string `json:"account,omitempty"`
}

// Item is an item in an event: the item table's id and code name, the plus
// (OptLevel) and the count. AdvElixir is the advanced elixir's plus the
// item carries, set only where the event says so (plus_reached).
type Item struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Plus      int    `json:"plus"`
	Count     int    `json:"count,omitempty"`
	AdvElixir *int   `json:"adv_elixir,omitempty"`
}

// Monster is a monster in an event: its id in the world, its
// characterdata id and code name, and its name as the server's table has it.
type Monster struct {
	ID    int64  `json:"id"`
	RefID int64  `json:"ref_id"`
	Code  string `json:"code"`
	Name  string `json:"name,omitempty"`
}

// Side is one side of an exchange: who, the gold it gave and the items it
// gave (each by code name, plus and count).
type Side struct {
	Character string `json:"character"`
	Account   string `json:"account,omitempty"`
	Gold      int64  `json:"gold"`
	Items     []Item `json:"items"`
}

// SetPos fills Zone, Region, X and Z.
func (e *Event) SetPos(zone string, region int, x, z float64) {
	e.Zone, e.Region, e.X, e.Z = zone, region, &x, &z
}

// SetEnd fills Until or Forever from a punishment's end: the zero time is
// forever.
func (e *Event) SetEnd(end time.Time) {
	if end.IsZero() {
		e.Forever, e.Until = true, nil
		return
	}
	u := end.UTC()
	e.Until, e.Forever = &u, false
}

// Cause is why a connection is ended, for its kicked event: the code, who
// (By) and the reason, if any.
type Cause struct {
	Code   string
	By     string
	Reason string
}

// The kicked codes.
const (
	// KickByHand is a GM's /ban or a token's POST /v1/kick.
	KickByHand = "kick"
	// KickBan is an account ban's (/block, POST /v1/ban) disconnect.
	KickBan = "ban"
	// KickDeviceBan is a device ban's.
	KickDeviceBan = "device_ban"
	// KickProtocol is the original's own disconnect for a request out of
	// place (a stall leave outside a stall).
	KickProtocol = "protocol"
)

// Log is the ring. Use New; the zero value is not ready.
type Log struct {
	mu   sync.Mutex
	boot string
	ring []Event
	// head is where the oldest event is; n how many are held.
	head, n int
	// next is the next event's id.
	next uint64
	// wake is closed and replaced on every Publish (the long-poll's signal).
	wake chan struct{}
	now  func() time.Time
	// limits are PublishLimited's keys.
	limits map[string]*limit
	swept  time.Time
}

type limit struct {
	last       time.Time
	suppressed int
}

// New is an empty ring of capacity events (DefaultCapacity when <= 0) with a
// fresh boot id.
func New(capacity int) *Log {
	if capacity <= 0 {
		capacity = DefaultCapacity
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	return &Log{boot: hex.EncodeToString(b[:]), ring: make([]Event, capacity), next: 1, wake: make(chan struct{}),
		now: time.Now, limits: map[string]*limit{}}
}

// Default is the process's feed: every rule publishes here and the control
// API reads it.
var Default = New(DefaultCapacity)

// Boot is the process's boot id: 16 hex characters, new at every start.
func (l *Log) Boot() string { return l.boot }

// Capacity is the ring's size.
func (l *Log) Capacity() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.ring)
}

// Resize sets the ring's size (at boot, from -control-events-size), keeping
// the newest events that fit.
func (l *Log) Resize(capacity int) {
	if capacity <= 0 {
		capacity = DefaultCapacity
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	held := l.heldLocked()
	if len(held) > capacity {
		held = held[len(held)-capacity:]
	}
	l.ring = make([]Event, capacity)
	copy(l.ring, held)
	l.head, l.n = 0, len(held)
}

// SetClock replaces the clock (tests).
func (l *Log) SetClock(now func() time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.now = now
}

func (l *Log) heldLocked() []Event {
	out := make([]Event, 0, l.n)
	for i := 0; i < l.n; i++ {
		out = append(out, l.ring[(l.head+i)%len(l.ring)])
	}
	return out
}

// Publish stamps e with the next id and the time and adds it, dropping the
// oldest event when the ring is full. It returns the id.
func (l *Log) Publish(e Event) uint64 {
	l.mu.Lock()
	id := l.publishLocked(e)
	l.mu.Unlock()
	metrics.ControlEvent(e.Kind)
	return id
}

func (l *Log) publishLocked(e Event) uint64 {
	e.ID = l.next
	l.next++
	if e.Time.IsZero() {
		e.Time = l.now()
	}
	e.Time = e.Time.UTC()
	if len(e.Device) > TagLen {
		e.Device = e.Device[:TagLen]
	}
	if e.Device == "-" {
		e.Device = ""
	}
	if l.n < len(l.ring) {
		l.ring[(l.head+l.n)%len(l.ring)] = e
		l.n++
	} else {
		l.ring[l.head] = e
		l.head = (l.head + 1) % len(l.ring)
	}
	close(l.wake)
	l.wake = make(chan struct{})
	return e.ID
}

// PublishLimited publishes e unless an event of the same key went out less
// than RateWindow ago; then it only counts it, and the next event of the key
// that goes out carries the count in Suppressed. It reports whether e went
// out. A muted player who keeps typing makes one event a minute.
func (l *Log) PublishLimited(key string, e Event) bool {
	l.mu.Lock()
	now := l.now()
	if now.Sub(l.swept) >= RateWindow {
		for k, v := range l.limits {
			if now.Sub(v.last) >= RateWindow && v.suppressed == 0 {
				delete(l.limits, k)
			}
		}
		l.swept = now
	}
	lim, ok := l.limits[key]
	if ok && now.Sub(lim.last) < RateWindow {
		lim.suppressed++
		l.mu.Unlock()
		metrics.ControlEventSuppressed(e.Kind)
		return false
	}
	if !ok {
		lim = &limit{}
		l.limits[key] = lim
	}
	e.Suppressed = lim.suppressed
	lim.last, lim.suppressed = now, 0
	e.Time = now
	l.publishLocked(e)
	l.mu.Unlock()
	metrics.ControlEvent(e.Kind)
	return true
}

// Page is one read of the feed.
type Page struct {
	// Boot is the process's boot id.
	Boot string `json:"boot"`
	// Events are the events after the reader's id, oldest first.
	Events []Event `json:"events"`
	// Next is the id to read after next time: the last event's, or the
	// reader's own when there was none.
	Next uint64 `json:"next"`
	// Reset is set when the reader's id belongs to another run of the server
	// (its boot id differs, or the id is past the newest): the page starts
	// from the oldest event held.
	Reset bool `json:"reset"`
	// Missed counts the events after the reader's id that the ring no longer
	// holds.
	Missed uint64 `json:"missed"`
}

// Latest is an "after" that means the newest event now: a reader that wants
// only what happens from here on.
const Latest = ^uint64(0)

// Read is the events after the id after, at most limit of them; boot is
// the reader's boot id ("" for none). It also returns the channel the next
// Publish closes.
func (l *Log) Read(after uint64, boot string, limit int) (Page, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	newest := l.next - 1
	oldest := l.next - uint64(l.n) // the oldest held's id; next when none
	p := Page{Boot: l.boot, Events: []Event{}}
	switch {
	case after == Latest:
		after = newest
	case boot != "" && boot != l.boot, after > newest:
		p.Reset = true
		after = 0
	}
	if after+1 < oldest {
		p.Missed = oldest - after - 1
	}
	p.Next = after
	start := uint64(0)
	if after >= oldest {
		start = after - oldest + 1
	}
	for i := start; i < uint64(l.n) && len(p.Events) < limit; i++ {
		e := l.ring[(l.head+int(i))%len(l.ring)]
		p.Events = append(p.Events, e)
		p.Next = e.ID
	}
	return p, l.wake
}

// Wait is Read, and when nothing is there yet, waits up to wait for an
// event (the long poll), or until ctx or done ends.
func (l *Log) Wait(ctx context.Context, done <-chan struct{}, after uint64, boot string, limit int, wait time.Duration) Page {
	p, wake := l.Read(after, boot, limit)
	if len(p.Events) > 0 || wait <= 0 || limit <= 0 {
		return p
	}
	// From here the reader's place is p.Next in this boot (a reset or
	// "latest" has been settled by the first read).
	after, boot = p.Next, p.Boot
	reset := p.Reset
	t := time.NewTimer(wait)
	defer t.Stop()
	for {
		select {
		case <-wake:
		case <-t.C:
			return p
		case <-ctx.Done():
			return p
		case <-done:
			return p
		}
		p, wake = l.Read(after, boot, limit)
		// The same place is read again, so Missed is counted afresh from
		// it; only the reset needs carrying.
		p.Reset = p.Reset || reset
		if len(p.Events) > 0 {
			return p
		}
	}
}

// Publish adds e to Default.
func Publish(e Event) uint64 { return Default.Publish(e) }

// PublishLimited is Default.PublishLimited.
func PublishLimited(key string, e Event) bool { return Default.PublishLimited(key, e) }
