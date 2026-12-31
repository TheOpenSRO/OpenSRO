package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/device"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/wiretext"
)

// LoginAttempt is one login as any front door sees it: OpenSRO's own
// 0x0001 or 0x6102, or the retail listener's 0x6102 / 0x6103.
type LoginAttempt struct {
	Username string
	Password string
	// Remote is the client's address (the per-IP limit).
	Remote net.Addr
	// Session is the connection the login came in on. On success the
	// service marks it authenticated and remembers it for the account until
	// it ends ("already connected"). nil only in tests that check a decision.
	Session *gateway.Session
	// Device is the client's device id (round 905, OpDeviceHello); zero for
	// none. Login takes Session's when it is zero.
	Device device.ID
}

// LoginOutcome is the service's decision: the 0xA102 the client is sent
// (Ack; for OpenSRO's own connection the agent fields stay empty), the
// account on success, and whether the connection must be closed after the
// reply is sent (READ: the gateway closes after every GlobalManager refusal
// and after the last allowed wrong password).
type LoginOutcome struct {
	Ack     LoginAck
	Account *account.Account
	Close   bool
	// why names a refusal the Ack alone does not tell apart (round 905: the
	// device rules answer with codes other refusals use too); "" otherwise.
	why string
	// block is the punishment or device ban a blocked login was refused for,
	// when the store said which (round 908: the event's reason and end).
	block *account.Punishment
}

// The device refusals' result labels (round 905): the login line's result,
// opensro_logins_total's label, and LegacyReason's key.
const (
	resultDeviceRequired = "device_required"
	resultDeviceBanned   = "device_banned"
	resultDeviceLimit    = "device_limit"
)

// DefaultDeviceBanReason is a device ban's reason when the GM gives none
// (OURS).
const DefaultDeviceBanReason = "This PC is blocked by a game master."

// The login rules' defaults (round 788).
const (
	// DefaultLoginFailureTolerance is how many wrong passwords an account
	// name may have before the connection is closed and the automatic block
	// is raised: GlobalManager's `LoginFailureTolerance` code default (READ
	// 0x40f3ec; MEASURED 3 in the package's server.cfg too).
	DefaultLoginFailureTolerance = 3
	// DefaultLoginFailureBlockMinutes is the automatic block's length:
	// `LoginFailureBlockTimeMin`'s code default (READ 0x40f404). The package's
	// server.cfg sets 0 (MEASURED), which raises no block.
	DefaultLoginFailureBlockMinutes = 10
	// DefaultLoginPunishmentGuide is the reason the automatic block shows the
	// player (retail's `LoginPunishmentGuide`, an operator's text). OURS:
	// short and neutral; -login-punishment-guide replaces it.
	DefaultLoginPunishmentGuide = "Too many wrong passwords. Please try again later."
	// LoginFailureExpiry is how long an account name's wrong passwords are
	// remembered after the last one. OURS: whether retail's count ever
	// expires by time is OPEN (GlobalManager 0x464ac0 keeps it until the
	// block or a success); a generous hour keeps an attacker's count across
	// tries and lets the table forget names nobody uses.
	LoginFailureExpiry = time.Hour
	// infiniteBlockYears is how far the end time on the wire lies for a
	// punishment with no end (end_at NULL): the begin plus 100 years, what
	// the operator console's "Set Infinite Duration" writes as the end (READ:
	// SR_UserPunishment.dll 0x10006610 -- GetLocalTime twice, `add wYear,
	// 0x64` at 0x10006635, the second time into the Punish End Time pickers
	// 0x408/0x409 with DTM_SETSYSTEMTIME; the first, unchanged, into Punish
	// Begin Time 0x406/0x407).
	infiniteBlockYears = 100
	// maxBlockReasonBytes bounds the reason on the wire: the gateway reads
	// `_QueryBlockGuide`'s reason into a 0x200-byte field at certparam+0x42
	// (READ 0x415f4c), so 511 bytes and the terminator (INFERRED).
	maxBlockReasonBytes = 0x200 - 1
)

// LoginRules are the operator's settings (cmd/server's -login-* flags).
type LoginRules struct {
	// FailureTolerance is the wrong passwords an account name may have; the
	// one that reaches it closes the connection. 0 means the default (3).
	FailureTolerance int
	// BlockMinutes is the automatic login block's length; 0 raises none (the
	// connection is still closed and the count cleared).
	BlockMinutes int
	// PunishmentGuide is the automatic block's reason; "" means the default.
	PunishmentGuide string
	// MaxPerIP is how many accounts may be logged in from one address at once
	// (retail's `MaxUserForNonePCBangIP`); 0 is no limit (OURS default: off).
	MaxPerIP int
	// MaxPerDevice is how many accounts may be logged in from one device id
	// at once (round 905, OURS); 0 is no limit. A login without a device id
	// is never counted.
	MaxPerDevice int
	// RequireDevice refuses a login whose client sent no device id (round
	// 905, OURS; default off: an older client is "an unknown device" and
	// let in).
	RequireDevice bool
}

func (r LoginRules) tolerance() int {
	if r.FailureTolerance <= 0 {
		return DefaultLoginFailureTolerance
	}
	return r.FailureTolerance
}

func (r LoginRules) guide() string {
	if r.PunishmentGuide == "" {
		return DefaultLoginPunishmentGuide
	}
	return r.PunishmentGuide
}

// LoginService is the one place a login is decided (round 788): every front
// door asks it, so the rules -- wrong-password counting and the automatic
// block, punishments, already connected, inspection, full, the per-IP limit
// -- are the same whichever wire the client speaks. See
// docs/protocol/opcodes/login.md, "The login reply, READ (round 788)".
//
// The order is retail's: the password and the account's block first (the
// gateway's certify job), then the full server (the gateway, before it asks
// GlobalManager), then GlobalManager's admission -- already connected, the
// per-IP limit, inspection. Use it by pointer; the zero value with Accounts
// set works (tolerance 3, no automatic block, no inspection or capacity, and
// with Online nil no already-connected rule or IP limit).
type LoginService struct {
	Accounts account.Store
	// Status is the server's state now: inspection and capacity. nil: open,
	// no capacity.
	Status func() ServerStatus
	// Staff reports a GM account (the -gm-accounts list): it passes
	// inspection and a full server (OURS, round 679's review: retail exempts
	// by privileged IP and the account's security bytes from the certify row,
	// INFERRED). nil: nobody.
	Staff func(username string) bool
	// Online is the logged-in table: already connected and the per-IP limit.
	// nil turns both off (tests, tools).
	Online *OnlineAccounts
	Rules  LoginRules
	// Devices is the device ban list (round 905); nil bans no device.
	Devices device.Store
	// PerIPLimit, when set, is the per-IP limit read on every login (round
	// 906: cmd/server reads the settings registry, so the control API
	// changes it live); nil uses Rules.MaxPerIP.
	PerIPLimit func() int
	// DeadAfter is the silence after which a right password takes the place
	// of the account's old connection (round 1047); 0 is LoginDeadAfter.
	DeadAfter time.Duration
	// Now is the clock; nil is time.Now. Location is the zone the block's end
	// time is written in on the wire; nil is time.Local (the gateway sends
	// the database's datetime as stored, the server's local time).
	Now      func() time.Time
	Location *time.Location
	Logger   *slog.Logger

	mu       sync.Mutex
	failures map[string]loginFailures
	swept    time.Time
}

// loginFailures is one account name's wrong passwords.
type loginFailures struct {
	used int
	last time.Time
}

func (s *LoginService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// maxPerIP is the per-IP limit now: PerIPLimit's, else the rules'.
func (s *LoginService) maxPerIP() int {
	if s.PerIPLimit != nil {
		return s.PerIPLimit()
	}
	return s.Rules.MaxPerIP
}

func (s *LoginService) location() *time.Location {
	if s.Location != nil {
		return s.Location
	}
	return time.Local
}

func (s *LoginService) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

func loginRefusal(code uint8, close bool) LoginOutcome {
	return LoginOutcome{Ack: LoginAck{Code: code}, Close: close}
}

// Login decides one attempt, counts it (opensro_logins_total) and logs it:
// one line per decision, "login" with the account, the client's IP, the
// result (never the password) and, last so the fields before keep their
// order for whoever reads the log, the device id's tag (round 905: the first
// 12 hex characters, "-" for none) and then the bot the session declared
// before this login (round 907: external, beside-client or builtin, "-" for
// none; bot.go).
func (s *LoginService) Login(ctx context.Context, a LoginAttempt) LoginOutcome {
	if a.Device.IsZero() {
		a.Device, _ = SessionDevice(a.Session)
	}
	if !wiretext.IsClean(a.Username) {
		a.Username = "" // nobody's name: refused as an unknown one (errHiddenText)
	}
	out := s.login(ctx, a)
	result := out.why
	if result == "" {
		result = loginResultLabel(out.Ack)
	}
	metrics.LoginResult(result)
	lvl := slog.LevelInfo
	if !out.Ack.OK && out.Ack.Code == LoginErrFailed && out.why == "" {
		lvl = slog.LevelWarn // a store failure, not a rule's refusal
	}
	s.logger().Log(ctx, lvl, "login", "account", a.Username, "ip", ipOf(a.Remote), "result", result, "device", a.Device.Tag(),
		"bot", SessionBot(a.Session).String())
	s.publishRefusal(a, out, result)
	return out
}

// loginEventCodes are the refusals the event feed shows (round 908, OURS):
// the server's own reasons, by their result label. A wrong password is the
// player's own mistake and is left out, except the one that reaches the
// tolerance -- the connection closed and the automatic block raised --
// which is wrong_password_limit. A store failure ("failed") is the server's
// trouble, not a rule, and is left out too.
var loginEventCodes = map[string]bool{"blocked": true, "blocked_other": true, "inspection": true, "already_connected": true,
	"full": true, "ip_limit": true, resultDeviceRequired: true, resultDeviceBanned: true, resultDeviceLimit: true}

// publishRefusal puts a refused login in the event feed: the account name
// as typed, the address, the device tag, the code and the words OpenSRO's
// own login reply shows for it (LegacyReason), and a block's reason and end.
// At most one a code, name and address a minute (a client retrying in a
// loop); never the password.
func (s *LoginService) publishRefusal(a LoginAttempt, out LoginOutcome, result string) {
	if out.Ack.OK {
		return
	}
	code := result
	switch {
	case result == "wrong_password" && out.Close:
		code = "wrong_password_limit"
	case !loginEventCodes[result]:
		return
	}
	ip := ipOf(a.Remote)
	e := events.Event{Kind: events.KindLoginRefused, Code: code, Account: a.Username, IP: ip, Message: LegacyReason(out)}
	if !a.Device.IsZero() {
		e.Device = a.Device.Tag()
	}
	if out.block != nil {
		e.Reason, e.AccountID = out.block.Guide, out.block.AccountID
		e.SetEnd(out.block.EndAt)
	}
	events.PublishLimited("login|"+code+"|"+strings.ToLower(a.Username)+"|"+ip, e)
}

// deviceGate is the device rules a login meets before its password is
// checked (round 905, OURS), so a banned device learns nothing about an
// account and costs no password count: no device id under -require-device-id
// is [2,6] and closed (an older client shows its generic "(C7)"); a banned
// device is [2,2,1, reason, end] -- the original's own block message, the
// one an account block shows (READ, LoginBlockPunished) -- and closed.
func (s *LoginService) deviceGate(ctx context.Context, dev device.ID, now time.Time) (LoginOutcome, bool) {
	if dev.IsZero() {
		if s.Rules.RequireDevice {
			out := loginRefusal(LoginErrFailed, true)
			out.why = resultDeviceRequired
			return out, true
		}
		return LoginOutcome{}, false
	}
	if s.Devices == nil {
		return LoginOutcome{}, false
	}
	b, banned, err := s.Devices.ActiveBan(ctx, dev, now)
	if err != nil {
		s.logger().Warn("login: the device ban list failed", "device", dev.Tag(), "err", err)
		return loginRefusal(LoginErrFailed, false), true
	}
	if !banned {
		return LoginOutcome{}, false
	}
	reason := b.Reason
	if reason == "" {
		reason = DefaultDeviceBanReason
	}
	p := account.Punishment{Guide: reason, BeginAt: b.BeginAt, EndAt: b.EndAt}
	return LoginOutcome{Ack: s.blockedAck(p), Close: true, why: resultDeviceBanned, block: &p}, true
}

// loginResultLabel is a decision's result label: "ok" or the refusal.
func loginResultLabel(ack LoginAck) string {
	if ack.OK {
		return "ok"
	}
	switch ack.Code {
	case LoginErrPassword:
		return "wrong_password"
	case LoginErrBlocked:
		switch ack.BlockKind {
		case LoginBlockInspection:
			return "inspection"
		case LoginBlockPunished:
			return "blocked"
		}
		return "blocked_other"
	case LoginErrAlreadyConnected:
		return "already_connected"
	case LoginErrNoShard:
		return "no_shard"
	case LoginErrFull:
		return "full"
	case LoginErrFailed:
		return "failed"
	case LoginErrShardMismatch:
		return "shard_mismatch"
	case LoginErrIPLimit:
		return "ip_limit"
	case LoginErrBilling:
		return "billing"
	case LoginErrAdultOnly:
		return "adult_only"
	}
	return "other"
}

func (s *LoginService) login(ctx context.Context, a LoginAttempt) LoginOutcome {
	now := s.now()
	// A connection that is already logged in (OURS): retail's client leaves
	// the gateway once its login succeeds, so a second login never reaches
	// it; on OpenSRO's one connection it is refused as "already connected",
	// and nothing changes -- the session stays logged in as it was.
	if a.Session != nil {
		if _, authed := AuthenticatedAccountID(a.Session); authed {
			return loginRefusal(LoginErrAlreadyConnected, false)
		}
	}
	if out, refused := s.deviceGate(ctx, a.Device, now); refused {
		return out
	}

	acc, err := s.Accounts.Authenticate(ctx, a.Username, a.Password)
	switch {
	case errors.Is(err, account.ErrInvalidCredentials):
		return s.wrongPassword(ctx, a, now)
	case errors.Is(err, account.ErrBlocked):
		// READ: certify result 3 -> `_QueryBlockGuide` -> [2,2,1, reason,
		// end] (GatewayServer 0x415f46, 0x40dca8); no disconnect follows
		// (0x40dc40 and its caller 0x40dc2a send and return).
		var be *account.BlockedError
		if !errors.As(err, &be) {
			// A store that knows no more than "blocked": no end to show.
			return LoginOutcome{Ack: s.blockedAck(account.Punishment{BeginAt: now})}
		}
		return LoginOutcome{Ack: s.blockedAck(be.Punishment), block: &be.Punishment}
	case err != nil:
		// READ: a certify query error is job 3 -> [2,6] (0x415f1b, 0x40dc83).
		s.logger().Warn("login: the account store failed", "account", a.Username, "err", err)
		return loginRefusal(LoginErrFailed, false)
	}

	s.endDeadSession(ctx, acc)

	staff := s.Staff != nil && s.Staff(acc.Username)
	var st ServerStatus
	if s.Status != nil {
		st = s.Status()
	}
	// The gateway's own shard check: full and not exempt -> [2,5] (READ
	// 0x40d871); no disconnect (none in 0x40d710-0x40de06).
	if !staff && st.Max > 0 && st.Current >= st.Max {
		return loginRefusal(LoginErrFull, false)
	}

	// GlobalManager's admission (0xA200); the gateway disconnects after
	// every refusal (READ 0x405e1d).
	ad := admission{ip: ipOf(a.Remote), maxPerIP: s.maxPerIP(), device: a.Device, maxPerDevice: s.Rules.MaxPerDevice}
	if s.Online != nil {
		if r := s.Online.check(acc.ID, ad); r != admitted {
			return admitRefusal(r)
		}
	}
	// Under inspection (READ: GlobalManager error 3 -> [2,2,2], after the
	// duplicate and IP checks of 0x401b70).
	if st.Inspection && !staff {
		return LoginOutcome{Ack: LoginAck{Code: LoginErrBlocked, BlockKind: LoginBlockInspection}, Close: true}
	}
	if s.Online != nil {
		if r := s.Online.admit(acc.ID, a.Session, ad); r != admitted {
			return admitRefusal(r) // lost a race since the check
		}
	}

	// In. The name's wrong passwords are forgotten: retail forgets them on
	// the image code's success that follows a right password (READ
	// GlobalManager 0xA112 -> 0x40f050); OpenSRO has no image code, so a
	// successful login is that moment (OURS).
	s.mu.Lock()
	delete(s.failures, a.Username)
	s.mu.Unlock()
	if a.Session != nil {
		authenticate(a.Session, acc.ID, acc.Username)
	}
	return LoginOutcome{Ack: LoginAck{OK: true}, Account: acc}
}

const (
	// LoginDeadAfter: a client in play is never silent this long; one that
	// lost its line is, and so may one whose player stands still.
	LoginDeadAfter = 30 * time.Second
	// loginEndWait bounds the wait for the old session's end.
	loginEndWait = 5 * time.Second
)

// endDeadSession ends the account's old connection when a right password
// comes and that one has been silent for DeadAfter (OURS, round 1047): a
// client whose line dropped leaves a connection nobody closes, and its player
// was refused as already connected until it timed out. It waits for the old
// session's end, by when the character is saved and out of the world. A
// connection still heard from keeps the account, as in the original.
func (s *LoginService) endDeadSession(ctx context.Context, acc *account.Account) {
	old, on := s.Online.Session(acc.ID)
	if !on {
		return
	}
	after := s.DeadAfter
	if after <= 0 {
		after = LoginDeadAfter
	}
	silent, known := old.SilentFor()
	if !known || silent < after {
		return
	}
	s.logger().Info("login: the account's silent connection is closed for a new one", "account", acc.Username,
		"addr", old.RemoteAddr(), "silent_s", int(silent.Seconds()))
	_ = old.Close()
	wait := time.NewTimer(loginEndWait)
	defer wait.Stop()
	select {
	case <-old.Gone():
	case <-wait.C:
		s.logger().Warn("login: the silent connection did not end in time", "account", acc.Username)
	case <-ctx.Done():
	}
}

func admitRefusal(r admitResult) LoginOutcome {
	switch r {
	case admitIPLimit:
		return loginRefusal(LoginErrIPLimit, true)
	case admitDeviceLimit:
		// Round 905 (OURS): the per-IP limit's [2,8], the original's
		// nearest "too many from here" -- its client words it as the address's
		// (UIO_MSG_ERROR_CONTENT_FAIL_INSUFFICIENT_IP).
		out := loginRefusal(LoginErrIPLimit, true)
		out.why = resultDeviceLimit
		return out
	}
	return loginRefusal(LoginErrAlreadyConnected, true)
}

// wrongPassword counts one wrong password against name (READ GlobalManager
// 0x464ac0: counted per account NAME, server-wide) and answers [2,1,max,used].
// Below the tolerance the connection stays open; the attempt that reaches it
// clears the count, raises the automatic block and closes (READ 0x4277a5,
// 0x4071c7).
func (s *LoginService) wrongPassword(ctx context.Context, a LoginAttempt, now time.Time) LoginOutcome {
	name := a.Username
	max := s.Rules.tolerance()
	s.mu.Lock()
	if s.failures == nil {
		s.failures = map[string]loginFailures{}
	}
	if now.Sub(s.swept) >= time.Minute {
		for n, f := range s.failures {
			if now.Sub(f.last) >= LoginFailureExpiry {
				delete(s.failures, n)
			}
		}
		s.swept = now
	}
	f := s.failures[name]
	if f.used > 0 && now.Sub(f.last) >= LoginFailureExpiry {
		f = loginFailures{}
	}
	f.used++
	f.last = now
	used := f.used
	last := used >= max
	if last {
		delete(s.failures, name)
	} else {
		s.failures[name] = f
	}
	s.mu.Unlock()

	out := LoginOutcome{Ack: LoginAck{Code: LoginErrPassword, MaxAttempts: uint32(max), UsedAttempts: uint32(used)}}
	if last {
		out.Close = true
		s.punishAutomatically(ctx, a, now, used)
	}
	return out
}

// punishAutomatically raises the automatic login block for name, retail's
// `EXEC _RegisterAutomatedPunishment '<acct>',1,'<punisher>','<guide>',
// '<description>',<minutes>` (READ GlobalManager 0x4277a5). A name with no
// account, or a store that keeps no punishments, gets none.
func (s *LoginService) punishAutomatically(ctx context.Context, a LoginAttempt, now time.Time, used int) {
	name := a.Username
	minutes := s.Rules.BlockMinutes
	if minutes <= 0 {
		return
	}
	store, okStore := s.Accounts.(account.PunishmentStore)
	lookup, okLookup := s.Accounts.(account.AccountLookup)
	if !okStore || !okLookup {
		s.logger().Warn("login: the account store keeps no punishments; no automatic block", "account", name)
		return
	}
	acc, err := lookup.AccountByName(ctx, name)
	if errors.Is(err, account.ErrNoSuchAccount) {
		return
	}
	if err != nil {
		s.logger().Warn("login: the automatic block's account lookup failed", "account", name, "err", err)
		return
	}
	p, err := store.AddPunishment(ctx, account.Punishment{
		AccountID: acc.ID, Type: account.PunishLogin, Executor: account.AutomatedPunisher,
		Guide:       s.Rules.guide(),
		Description: fmt.Sprintf("automatic: %d wrong passwords", used),
		BeginAt:     now, EndAt: now.Add(time.Duration(minutes) * time.Minute),
	})
	if err != nil {
		s.logger().Warn("login: raising the automatic block failed", "account", name, "err", err)
		return
	}
	s.logger().Info("login: automatic block for wrong passwords", "account", name, "serial", p.Serial,
		"minutes", minutes, "until", p.EndAt)
	// Round 908: the server's own ban, in the event feed.
	e := events.Event{Kind: events.KindBanned, Code: "account", Account: acc.Username, AccountID: acc.ID, IP: ipOf(a.Remote),
		Reason: p.Guide, By: events.ByServer, Serial: p.Serial}
	if !a.Device.IsZero() {
		e.Device = a.Device.Tag()
	}
	e.SetEnd(p.EndAt)
	events.Publish(e)
}

// blockedAck is [2,2,1, reason, end] for p: the end in the server's local
// wall time, an infinite one as the begin plus 100 years (infiniteBlockYears).
func (s *LoginService) blockedAck(p account.Punishment) LoginAck {
	loc := s.location()
	end := p.EndAt.In(loc)
	if p.Infinite() {
		b := p.BeginAt.In(loc)
		end = time.Date(b.Year()+infiniteBlockYears, b.Month(), b.Day(), b.Hour(), b.Minute(), b.Second(), 0, loc)
	}
	return LoginAck{Code: LoginErrBlocked, BlockKind: LoginBlockPunished,
		BlockReason: truncateUTF8(p.Guide, maxBlockReasonBytes), BlockEnd: end}
}

// truncateUTF8 cuts s to at most n bytes at a character boundary.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// SessionEnded forgets sess's login: its account may log in again. The
// gateway's OnDisconnect calls it, after the world's bookkeeping has saved
// the character (cmd/server: the last disconnect hook), so a new login of
// the account cannot read the character before the old session's save.
func (s *LoginService) SessionEnded(sess *gateway.Session) {
	s.Online.Release(sess)
}

// LegacyReason is the reason string OpLoginResult carries for an outcome,
// for clients that speak the old 0x0001 (OURS: the words are this server's,
// except inspection and full, which are retail's, round 679).
func LegacyReason(out LoginOutcome) string {
	a := out.Ack
	if a.OK {
		return ""
	}
	switch out.why {
	case resultDeviceRequired:
		return "this server needs a newer client: please update the game"
	case resultDeviceLimit:
		return "too many accounts are connected from this PC"
	case resultDeviceBanned:
		return "this PC is blocked: " + a.BlockReason + " (until " + a.BlockEnd.Format("2006-01-02 15:04:05") + ")"
	}
	switch a.Code {
	case LoginErrPassword:
		if a.UsedAttempts >= a.MaxAttempts {
			return fmt.Sprintf("invalid username or password (%d of %d attempts: disconnected)", a.UsedAttempts, a.MaxAttempts)
		}
		return "invalid username or password"
	case LoginErrBlocked:
		switch a.BlockKind {
		case LoginBlockInspection:
			return LoginRefusedInspection
		case LoginBlockPunished:
			if a.BlockReason == "" {
				return "account blocked until " + a.BlockEnd.Format("2006-01-02 15:04:05")
			}
			return "account blocked: " + a.BlockReason + " (until " + a.BlockEnd.Format("2006-01-02 15:04:05") + ")"
		}
		return "account blocked"
	case LoginErrAlreadyConnected:
		return "this account is already connected"
	case LoginErrFull:
		return LoginRefusedFull
	case LoginErrIPLimit:
		return "too many accounts are connected from your address"
	}
	return "login failed"
}

// LoginHandlerFor answers OpenSRO's old OpLogin 0x0001 through svc, with the
// old OpLoginResult reason string (LegacyReason). The connection is closed
// after the reply when the outcome says so.
func LoginHandlerFor(svc *LoginService) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpLogin {
			return nil
		}
		req, err := DecodeLoginRequest(p.Data)
		if err != nil {
			return sess.Send(&proto.Packet{
				Opcode: OpLoginResult,
				Data:   (&LoginResult{OK: false, Reason: "malformed request"}).Encode(),
			})
		}
		out := svc.Login(ctx, LoginAttempt{Username: req.Username, Password: req.Password,
			Remote: sess.RemoteAddr(), Session: sess})
		res := &LoginResult{OK: out.Ack.OK, Reason: LegacyReason(out)}
		if err := sess.Send(&proto.Packet{Opcode: OpLoginResult, Data: res.Encode()}); err != nil {
			return err
		}
		if out.Close {
			return gateway.ErrEndSession
		}
		return nil
	}
}

// GatewayLoginHandler answers retail's 0x6102 on OpenSRO's own connection
// with retail's 0xA102 (round 788). The session stays open unless the
// outcome says to close it; then the reply is written out first
// (gateway.ErrEndSession drains the queue).
func GatewayLoginHandler(svc *LoginService) gateway.Handler {
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpGatewayLogin {
			return nil
		}
		req, err := DecodeGatewayLoginRequest(p.Data)
		var out LoginOutcome
		if err != nil {
			out = LoginOutcome{Ack: LoginAck{Code: LoginErrFailed}, Close: true}
		} else {
			out = svc.Login(ctx, LoginAttempt{Username: req.Username, Password: req.Password,
				Remote: sess.RemoteAddr(), Session: sess})
		}
		if err := sess.Send(&proto.Packet{Opcode: OpGatewayLoginAck, Data: out.Ack.Encode()}); err != nil {
			return err
		}
		if out.Close {
			return gateway.ErrEndSession
		}
		return nil
	}
}
