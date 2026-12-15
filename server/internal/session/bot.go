package session

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/metrics"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// OpBotHello is a client's declaration that a bot plays its session (round
// 907, OURS; docs/protocol/bot_hello.md): client -> server, any time on the
// game connection, before the login or after it. Payload: u8 version (1),
// u8 kind (1 a program of its own with no client, 2 a program beside a
// client, 3 the client's built-in bot), u8 state (1 on, 0 off)
// (bot.EncodeHello). Every hello that can be read is answered with one
// OpBotAnswer. It is whatever the client says: a bot that does not declare
// itself is not detected by this.
const OpBotHello uint16 = 0x000C

// OpBotAnswer is the server's answer to one OpBotHello: server -> client,
// u8 version (1), u8 verdict (1 accepted, 2 no bots here, 3 only the
// built-in bot here, 4 too many bots from this address), u8 policy (the
// server's now: 1 allowed, 2 built-in only, 3 refused) (bot.EncodeAnswer).
const OpBotAnswer uint16 = 0x000D

// botKindKey is the gateway.Session value a session's bot state is kept
// under: the kind while it is on, bot.KindNone otherwise.
const botKindKey = "session.bot_kind"

// botRefusedKey marks a session whose hello was refused before its login:
// the answer is sent, and the session is closed at its next frame, which is
// read and dropped (BotRefusedGuard), or after BotRefusedGrace.
const botRefusedKey = "session.bot_refused"

// BotRefusedGrace is how long a connection refused before its login may
// stay silent before the server closes it (OURS).
const BotRefusedGrace = 2 * time.Second

// botRefused reports whether sess was refused before its login and waits
// for its close.
func botRefused(sess *gateway.Session) bool {
	if sess == nil {
		return false
	}
	v, ok := sess.Get(botRefusedKey)
	return ok && v == true
}

// BotRefusedGuard goes first in the handler chain: a session whose hello
// was refused before its login is closed at its next frame, whatever the
// frame, before any other handler sees it -- no login, no registration, no
// second answer. Reading that frame first is what makes the close an
// orderly one: a bot with no client sends its login right behind the
// hello, and a close with that login unread could reset the connection
// before the client had read the answer.
func BotRefusedGuard() gateway.Handler {
	return func(_ context.Context, sess *gateway.Session, _ *proto.Packet) error {
		if botRefused(sess) {
			return gateway.ErrEndSession
		}
		return nil
	}
}

// SessionBot is the kind of bot sess declared and the server accepted,
// bot.KindNone when it declared none, declared it off, or was refused.
func SessionBot(sess *gateway.Session) bot.Kind {
	if sess == nil {
		return bot.KindNone
	}
	v, ok := sess.Get(botKindKey)
	if !ok {
		return bot.KindNone
	}
	k, _ := v.(bot.Kind)
	return k
}

// BotRules are the operator's settings a hello meets: the policy, and how
// many sessions from one address may have their bot state on at once (0 no
// limit).
type BotRules struct {
	Policy   bot.Policy
	MaxPerIP int
}

// LiveBotRules reads the rules from the settings registry, so a change made
// while the server runs (the control API's bot_policy and max_bots_per_ip)
// applies to the hellos from then on. Sessions already accepted stay.
func LiveBotRules() BotRules {
	s := settings.Get()
	p, err := bot.ParsePolicy(s.BotPolicy)
	if err != nil {
		p = bot.PolicyAllowed // the registry validates it; the zero Settings of a test
	}
	return BotRules{Policy: p, MaxPerIP: s.MaxBotsPerIP}
}

// BotSessions is the table of sessions whose bot state is on (round 907):
// what the per-address limit counts, opensro_bots_online reads and /bots
// lists from. A session enters when a hello with state 1 is accepted and
// leaves with a hello of state 0, a refused hello, or its end (Release, from
// the gateway's OnDisconnect).
type BotSessions struct {
	mu sync.Mutex
	on map[uint64]botEntry
	// closing holds the grace timers of the sessions refused before their
	// login, stopped when the session ends first (Release).
	closing map[uint64]*time.Timer
}

type botEntry struct {
	kind bot.Kind
	ip   string
}

// NewBotSessions returns an empty table.
func NewBotSessions() *BotSessions {
	return &BotSessions{on: map[uint64]botEntry{}, closing: map[uint64]*time.Timer{}}
}

// botIP is the address sess's bot is counted under, as the per-IP account
// limit identifies one (ipOf); "" for a session with no address of its own,
// which is never limited.
func botIP(sess *gateway.Session) string {
	ip := ipOf(sess.RemoteAddr())
	if ip == (gateway.RelayAddr{Text: "remote"}).String() {
		return ""
	}
	return ip
}

// Declare decides one readable hello of sess under rules and records the
// result. State 0 is always accepted and clears the session's state. State
// 1 meets the policy, then the per-address limit (the session itself is not
// counted, so a repeated state 1 is not counted twice), and is then
// recorded with its kind. A refused hello leaves the session not a bot:
// one whose state was on (a second hello with another kind, or after the
// policy changed) has it cleared, as the client it answers keeps its bot
// off.
func (b *BotSessions) Declare(sess *gateway.Session, h bot.Hello, rules BotRules) bot.Verdict {
	b.mu.Lock()
	defer b.mu.Unlock()
	id := sess.ID()
	if !h.On {
		delete(b.on, id)
		sess.Set(botKindKey, bot.KindNone)
		return bot.VerdictAccepted
	}
	v := rules.Policy.Check(h.Kind)
	ip := botIP(sess)
	if v.Accepted() && rules.MaxPerIP > 0 && ip != "" {
		n := 0
		for other, e := range b.on {
			if other != id && e.ip == ip {
				n++
			}
		}
		if n >= rules.MaxPerIP {
			v = bot.VerdictAddressLimit
		}
	}
	if !v.Accepted() {
		delete(b.on, id)
		sess.Set(botKindKey, bot.KindNone)
		return v
	}
	b.on[id] = botEntry{kind: h.Kind, ip: ip}
	sess.Set(botKindKey, h.Kind)
	return v
}

// refuseBeforeLogin marks sess as refused before its login and starts its
// grace: its next frame closes it (BotRefusedGuard), and if none comes
// within BotRefusedGrace the session is asked to end (gateway.Session.
// RequestEnd, which interrupts its read and ends it as a handler would).
func (b *BotSessions) refuseBeforeLogin(sess *gateway.Session) {
	sess.Set(botRefusedKey, true)
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, waiting := b.closing[sess.ID()]; waiting {
		return
	}
	b.closing[sess.ID()] = time.AfterFunc(BotRefusedGrace, sess.RequestEnd)
}

// Release forgets sess: its place under the per-address limit is free and
// its grace timer, if it was refused before its login, is stopped. Safe for
// a session that never declared a bot.
func (b *BotSessions) Release(sess *gateway.Session) {
	if b == nil || sess == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.on, sess.ID())
	if t, waiting := b.closing[sess.ID()]; waiting {
		t.Stop()
		delete(b.closing, sess.ID())
	}
}

// Count is how many sessions have their bot state on.
func (b *BotSessions) Count() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.on)
}

// ByKind counts the sessions whose bot state is on by kind name, every kind
// present (0 for none), for opensro_bots_online.
func (b *BotSessions) ByKind() map[string]int {
	out := make(map[string]int, len(bot.Kinds))
	for _, k := range bot.Kinds {
		out[k.String()] = 0
	}
	if b == nil {
		return out
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range b.on {
		out[e.kind.String()]++
	}
	return out
}

// BotHelloHandler answers OpBotHello (round 907, OURS). A hello that can be
// read is decided by bots under rules() (nil: LiveBotRules), counted
// (opensro_bot_hellos_total) and answered with one OpBotAnswer carrying the
// verdict and the policy now. Refused before the login, the answer is sent
// and the session marked: its next frame is read and dropped and the
// connection closed (BotRefusedGuard, first in the chain; this handler does
// the same for a further hello), or it is closed after BotRefusedGrace if no
// frame comes, so no login follows on it. Refused after the login, the
// session stays logged in and is not a bot.
//
// A hello that cannot be read -- another version, a wrong length, a kind or
// a state outside the lists -- is ignored and logged as an unreadable device
// hello is (an unknown version at DEBUG: a newer client is not a fault;
// anything else at WARN) and gets no answer.
//
// The lines log only what the hello carried, beside the account and the
// address the session already has.
func BotHelloHandler(bots *BotSessions, rules func() BotRules, logger *slog.Logger) gateway.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	if bots == nil {
		bots = NewBotSessions()
	}
	if rules == nil {
		rules = LiveBotRules
	}
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpBotHello {
			return nil
		}
		if botRefused(sess) {
			return gateway.ErrEndSession // refused before its login: no second answer
		}
		h, err := bot.DecodeHello(p.Data)
		if err != nil {
			lvl := slog.LevelWarn
			if errors.Is(err, bot.ErrVersion) {
				lvl = slog.LevelDebug // a newer client: not a fault
			}
			metrics.BotHello("unreadable")
			logger.Log(ctx, lvl, "bot hello ignored", "addr", sess.RemoteAddr(), "err", err)
			return nil
		}
		r := rules()
		v := bots.Declare(sess, h, r)
		metrics.BotHello(v.Label())
		state := 0
		if h.On {
			state = 1
		}
		account, authed := AuthenticatedUsername(sess)
		ip := ipOf(sess.RemoteAddr())
		switch {
		case authed:
			logger.Info("bot hello", "account", account, "ip", ip, "kind", h.Kind.String(), "state", state, "verdict", v.Label())
		case !v.Accepted():
			// No login follows on this connection, so no login line would
			// say it.
			logger.Info("bot hello refused before login", "ip", ip, "kind", h.Kind.String(), "state", state, "verdict", v.Label())
		default:
			// Accepted before the login: the login line says it (bot=<kind>).
			logger.Debug("bot hello before login", "ip", ip, "kind", h.Kind.String(), "state", state, "verdict", v.Label())
		}
		if err := sess.Send(&proto.Packet{Opcode: OpBotAnswer, Data: bot.EncodeAnswer(bot.Answer{Verdict: v, Policy: r.Policy})}); err != nil {
			return err
		}
		if !v.Accepted() && !authed {
			bots.refuseBeforeLogin(sess)
		}
		return nil
	}
}

// OnlineBots implements gm.BotControl (round 907): the characters in the
// world whose session's bot state is on, by name, with the kind.
func (g GMSessions) OnlineBots() []gm.OnlineBot {
	return onlineBots(g.Hub)
}

func onlineBots(hub *world.Hub) []gm.OnlineBot {
	var out []gm.OnlineBot
	if hub == nil {
		return out
	}
	for _, e := range allEntitiesAnywhere(hub) {
		if k := SessionBot(e.Session); k != bot.KindNone {
			out = append(out, gm.OnlineBot{Name: e.Name, Kind: k.String()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
