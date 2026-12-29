// Package settings is the server's one registry of the rules an operator sets
// (round 904): the gain rates, the capacity, the level minimums and per-action
// delays a private server usually offers, the logout countdown, the highest
// plus and the level cap.
//
// The registry is an atomic pointer to an immutable Settings. A rule reads
// Get() once, where it is enforced, and gets one consistent snapshot; Set and
// Update validate a whole new snapshot and swap it in, so a later control API
// can change any of them while the server runs, without a lock on any game
// path and without a restart. cmd/server fills it once at startup from its
// flags and OPENSRO_* variables (deploy/README.md, "Server rules").
//
// Every default is the server's behaviour before round 904, so a server that
// sets none of them changes nothing -- except the logout countdown, which is
// new in round 904 and defaults to the original's 5 seconds (READ, s:0x50ef70;
// session/logout.go).
//
// What is the original's and what is OpenSRO's is said field by field. In
// short: the rates, the capacity, the per-IP limit, the party creator's level,
// the logout countdown and the highest plus are the engine's own knobs or
// constants; the level minimums for global chat, exchange, stalls and party
// matching, the delays, the SP rate, the level cap below the table's and the
// raised rate ceiling are OURS.
package settings

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/rates"
)

// Defaults and bounds. Each default is today's behaviour.
const (
	// DefaultMaxPlayers is the capacity's default (OURS, round 679).
	DefaultMaxPlayers = 10000
	// MaxMaxPlayers is the status packet's u16.
	MaxMaxPlayers = 65535

	// DefaultPartyCreateMinLevel is the engine's party creator level (READ,
	// GS CParty::CheckCanCreate 0x513f90, `cmp al,5`; party.MinCreatorLevel).
	DefaultPartyCreateMinLevel = 5

	// MaxLevelSetting bounds every level setting: a level is a byte on the
	// wire.
	MaxLevelSetting = 255

	// MaxDelay bounds every per-action delay.
	MaxDelay = 24 * time.Hour

	// DefaultLogoutSeconds is the logout countdown (READ: GObjPC::FUN_0050ef70
	// s:0x50ef7e `mov [esi+0x202c],5`), DefaultLogoutTradeSeconds the one for
	// a player whose transport carries trade goods (s:0x50efd7, 0x3c when
	// IHaveTradeItem answers 1). Both go to the client as 0xB005's u8.
	DefaultLogoutSeconds      = 5
	DefaultLogoutTradeSeconds = 60
	MaxLogoutSeconds          = 255

	// DefaultMaxPlus is the engine's highest plus (READ: the reinforce loader
	// refuses an item past 249 and the setter clamps at 250, 0x505bd0 /
	// 0x506ae0; alchemy.MaxPlus). A setting can lower it, never raise it.
	DefaultMaxPlus = 250

	// MaxNoticeBytes bounds a notice's text: the welcome below, a scheduled
	// notice, the control API's and the GM console's /notice (round 906,
	// OURS: the wire's u16 length allows far more; a line this long already
	// fills the client's notice banner several times over).
	MaxNoticeBytes = 512

	// DefaultServerName is the server's name (round 936): the
	// -retail-shard-name flag's default. MaxServerNameBytes bounds it (OURS).
	DefaultServerName  = "OpenSRO"
	MaxServerNameBytes = 64
)

// How the welcome is shown (round 906, OURS).
const (
	// WelcomeAsNotice is a notice line to the arriving character alone:
	// chat type 7, what a GM notice is (session.BroadcastNotice).
	WelcomeAsNotice = "notice"
	// WelcomeAsBanner is the big centred banner of round 837's login
	// notices (0x00D8, session/loginnotice.go).
	WelcomeAsBanner = "banner"
)

// Settings is one immutable snapshot. Get returns a copy; change it with Set
// or Update.
type Settings struct {
	WeatherEnabled      bool
	DurabilityEnabled   bool // Ordinary equipment wear and failed-reinforcement durability flaws.
	StackSizes          StackSizes
	SeasonalDecorations Seasons
	MinimapButtons      Buttons
	// Rates are the gain multipliers (internal/rates).
	Rates rates.Rates

	// MaxPlayers is the capacity: the server list's max and the login's full
	// check (OURS default, round 679). 1..65535.
	MaxPlayers int
	// Inspection refuses every login but the staff's (round 679).
	Inspection bool
	// MaxUsersPerIP is accounts logged in from one address at once, 0 off
	// (retail's MaxUserForNonePCBangIP). Read on every login since round 906
	// (session.LoginService.PerIPLimit).
	MaxUsersPerIP int

	// Level minimums, 0 = none (OURS, round 904, unless said).
	//
	// GlobalChatMinLevel: the global chatting item's use.
	GlobalChatMinLevel int
	// ExchangeMinLevel: both sides of an exchange request -- the asker and
	// the one asked.
	ExchangeMinLevel int
	// StallMinLevel: opening a stall.
	StallMinLevel int
	// PartyMatchMinLevel: registering a party-matching entry and asking to
	// join one.
	PartyMatchMinLevel int
	// PartyCreateMinLevel: forming a party (CParty::CheckCanCreate: the
	// create request 0x7060 and a party-less character's matching entry),
	// refused 0x2c0a. The engine's 5 is the default (READ,
	// DefaultPartyCreateMinLevel); 0 or 1 lets anyone.
	PartyCreateMinLevel int

	// Per-action delays, 0 = none (OURS, round 904): the least time between
	// two accepted actions of one character.
	GlobalChatDelay time.Duration
	ExchangeDelay   time.Duration
	StallDelay      time.Duration

	// LogoutSeconds is the logout countdown, LogoutTradeSeconds the one with
	// trade goods (READ defaults 5 and 60). 0..255.
	LogoutSeconds      int
	LogoutTradeSeconds int

	// MaxPlus caps the base enhancement. Only regular reinforcement is
	// refused by the reinforce slot (0x540f, READ). 0..250, default 250.
	MaxPlus int

	// LevelCap stops EXP at a level: a character at the cap keeps its EXP
	// just below the next level's requirement, the way the engine holds it at
	// the table's last level (leveldata.Table.Advance). 0 = the table's own
	// last level (the default); otherwise 1..255 (a cap above the table's
	// last level changes nothing).
	LevelCap int

	// WelcomeText is shown to every character as it enters the world, ""
	// none (OURS, round 906: the original's game server sends no greeting of
	// its own; its one login-time notice is the gateway's notice board,
	// 0xA104, before the login). "{name}" in it becomes the character's
	// name. At most MaxNoticeBytes.
	WelcomeText string
	// WelcomeAs is how: WelcomeAsNotice (the default) or WelcomeAsBanner.
	WelcomeAs string

	// BotPolicy is what a client that declares a bot is answered (round 907,
	// OURS; docs/protocol/bot_hello.md): bot.PolicyNameAllowed (the default:
	// any declared bot is accepted), bot.PolicyNameBuiltin (only the
	// client's built-in bot) or bot.PolicyNameRefused (none). Read on every
	// hello (session.LiveBotRules); sessions already accepted stay. It
	// governs declared bots only: one that does not declare itself is not
	// detected.
	BotPolicy string
	// MaxBotsPerIP is sessions from one address whose bot state may be on
	// at once, 0 off (round 907, OURS).
	MaxBotsPerIP int

	// The operator's lists (round 913, OURS; operator913.go): the skills
	// nobody may use or learn, each entry standing for its whole skill group;
	// the items nobody may use; the job kinds nobody may join or wear the
	// suit of. Empty by default.
	BlockedSkills List
	BlockedItems  List
	BlockedJobs   List
	// MaxJobsPerIP and MaxJobsPerDevice are characters wearing a job suit at
	// once from one address and from one device, 0 none (round 913, OURS).
	// Checked when a suit goes on; one already worn stays on.
	MaxJobsPerIP     int
	MaxJobsPerDevice int

	// ControlDisabledRoutes are the control API's optional route groups the
	// operator turned off (round 923, OURS; control923.go). Empty by default.
	ControlDisabledRoutes List
	// ControlEnabledRoutes are the control API's off-by-default route groups
	// the operator turned on (round 924, OURS; control924.go). Empty by
	// default: those groups stay off. ControlDisabledRoutes wins.
	ControlEnabledRoutes List

	// Rules are the operator's scoped rules (round 934, OURS; rules934.go):
	// skills, items and actions refused only where a rule's scope holds.
	// Empty by default, and empty changes nothing.
	Rules Rules

	// What new players start with (round 1294, OURS; gifts.go): the switch, own
	// silk with a new account, gold (0 keeps the server's own start) and items
	// with a new character. Off and empty by default.
	NewPlayerGifts    bool
	NewAccountSilk    int
	NewCharacterGold  int
	NewCharacterItems List

	// ServerName is the server's name (round 936, OURS as a setting): the
	// shard the retail gateway's server list (0xA101) names, read at every
	// list, and the control API's default whisper sender. The boot value is
	// -retail-shard-name. 1..MaxServerNameBytes bytes of UTF-8 text.
	ServerName string
}

// Default is every setting at today's behaviour.
func Default() Settings {
	return Settings{
		Rates:               rates.Default(),
		WeatherEnabled:      true,
		DurabilityEnabled:   true,
		MinimapButtons:      Buttons{1, 2, 3, 4, 5},
		MaxPlayers:          DefaultMaxPlayers,
		PartyCreateMinLevel: DefaultPartyCreateMinLevel,
		LogoutSeconds:       DefaultLogoutSeconds,
		LogoutTradeSeconds:  DefaultLogoutTradeSeconds,
		MaxPlus:             DefaultMaxPlus,
		WelcomeAs:           WelcomeAsNotice,
		BotPolicy:           bot.PolicyNameAllowed,
		ServerName:          DefaultServerName,
	}
}

// NoticeTextOK is the one rule every notice's text meets (round 906): the
// GM console's /notice, the control API's, a scheduled one and the welcome.
// Empty is refused here; the welcome alone allows it (none).
func NoticeTextOK(what, text string) error {
	switch {
	case text == "":
		return fmt.Errorf("%s: no text", what)
	case len(text) > MaxNoticeBytes:
		return fmt.Errorf("%s: %d bytes, want at most %d", what, len(text), MaxNoticeBytes)
	case !utf8.ValidString(text):
		return fmt.Errorf("%s: not UTF-8 text", what)
	}
	return nil
}

func welcomeOK(s Settings) error {
	var errs []error
	if s.WelcomeText != "" {
		errs = append(errs, NoticeTextOK("welcome text", s.WelcomeText))
	}
	if s.WelcomeAs != WelcomeAsNotice && s.WelcomeAs != WelcomeAsBanner {
		errs = append(errs, fmt.Errorf("welcome as %q: want %q or %q", s.WelcomeAs, WelcomeAsNotice, WelcomeAsBanner))
	}
	return errors.Join(errs...)
}

// serverNameOK is the server name's rule (round 936): 1..MaxServerNameBytes
// bytes of UTF-8 with no control character and no space at either end.
func serverNameOK(name string) error {
	switch {
	case name == "":
		return errors.New("server name: empty")
	case len(name) > MaxServerNameBytes:
		return fmt.Errorf("server name: %d bytes, want at most %d", len(name), MaxServerNameBytes)
	case !utf8.ValidString(name):
		return errors.New("server name: not UTF-8 text")
	case strings.TrimSpace(name) != name:
		return errors.New("server name: a space at its start or end")
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return errors.New("server name: a control character")
	}
	return nil
}

func botPolicyOK(name string) error {
	_, err := bot.ParsePolicy(name)
	return err
}

func ratioOK(name string, v float64, follow bool) error {
	if follow && v == 0 {
		return nil
	}
	if v != v || v < rates.MinRatio || v > rates.MaxRatio {
		return fmt.Errorf("%s %v: want %v..%v", name, v, rates.MinRatio, rates.MaxRatio)
	}
	return nil
}

func intOK(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return fmt.Errorf("%s %d: want %d..%d", name, v, lo, hi)
	}
	return nil
}

func delayOK(name string, d time.Duration) error {
	if d < 0 || d > MaxDelay {
		return fmt.Errorf("%s %v: want 0..%v", name, d, MaxDelay)
	}
	return nil
}

// Validate reports every value out of its range.
func (s Settings) Validate() error {
	r := s.Rates
	errs := []error{
		ratioOK("exp ratio", r.Exp, false),
		ratioOK("party exp ratio", r.PartyExp, false),
		ratioOK("sp ratio", r.SP, true),
		ratioOK("party sp ratio", r.PartySP, true),
		ratioOK("drop item ratio", r.DropItem, false),
		ratioOK("gold ratio", r.Gold, false),
	}
	if r.HwanGain != r.HwanGain || r.HwanGain < rates.MinRatio || r.HwanGain > rates.MaxHwanGainFactor {
		errs = append(errs, fmt.Errorf("hwan gain factor %v: want %v..%v", r.HwanGain, rates.MinRatio, rates.MaxHwanGainFactor))
	}
	errs = append(errs,
		intOK("max players", s.MaxPlayers, 1, MaxMaxPlayers),
		intOK("max users per ip", s.MaxUsersPerIP, 0, MaxMaxPlayers),
		intOK("global chat min level", s.GlobalChatMinLevel, 0, MaxLevelSetting),
		intOK("exchange min level", s.ExchangeMinLevel, 0, MaxLevelSetting),
		intOK("stall min level", s.StallMinLevel, 0, MaxLevelSetting),
		intOK("party match min level", s.PartyMatchMinLevel, 0, MaxLevelSetting),
		intOK("party create min level", s.PartyCreateMinLevel, 0, MaxLevelSetting),
		delayOK("global chat delay", s.GlobalChatDelay),
		delayOK("exchange delay", s.ExchangeDelay),
		delayOK("stall delay", s.StallDelay),
		intOK("logout seconds", s.LogoutSeconds, 0, MaxLogoutSeconds),
		intOK("logout trade seconds", s.LogoutTradeSeconds, 0, MaxLogoutSeconds),
		intOK("max plus", s.MaxPlus, 0, DefaultMaxPlus),
		intOK("level cap", s.LevelCap, 0, MaxLevelSetting),
		welcomeOK(s),
		botPolicyOK(s.BotPolicy),
		intOK("max bots per ip", s.MaxBotsPerIP, 0, MaxMaxPlayers),
		operatorOK(s),
		routeListOK(s.ControlDisabledRoutes),
		routeListOKAs("control enabled routes", s.ControlEnabledRoutes),
		rulesOK(s.Rules),
		s.SeasonalDecorations.validate(), s.MinimapButtons.validate(), s.StackSizes.validate(),
		serverNameOK(s.ServerName),
		giftsOK(s),
	)
	return errors.Join(errs...)
}

var current atomic.Pointer[Settings]

func init() {
	d := Default()
	current.Store(&d)
}

// Get returns the live settings: one consistent snapshot, safe for concurrent
// use, never blocking.
func Get() Settings {
	return *current.Load()
}

// Set validates s and makes it the live settings. An invalid s changes
// nothing.
func Set(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	current.Store(&s)
	return nil
}

// Update applies fn to a copy of the live settings and stores the result if
// it validates, retrying when another Set raced it; it returns the stored
// snapshot. fn may run more than once and must not have side effects.
func Update(fn func(*Settings)) (Settings, error) {
	for {
		old := current.Load()
		next := *old
		fn(&next)
		if err := next.Validate(); err != nil {
			return *old, err
		}
		if current.CompareAndSwap(old, &next) {
			return next, nil
		}
	}
}

// Reset puts the defaults back (tests).
func Reset() {
	d := Default()
	current.Store(&d)
}
