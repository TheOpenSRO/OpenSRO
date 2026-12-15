package control

// Round 921 (OURS): three small primitives for an operator's tools -- one
// line to one player (POST /v1/message), silk to an account (POST
// /v1/silk) and an item into an online character's bag (POST /v1/items).
// docs/CONTROL_API.md has the reference. The API decides nothing about why
// or when: a tool that pays silk per hour, rewards a kill or greets a
// player keeps that rule itself. The game runs complete without any tool.
//
// The grants take an optional request_id. A retry with the same token,
// endpoint and request_id within IdempotencyWindow answers what the first
// success answered and changes nothing; the same id with a different
// request is refused. A success is also written in the game's own
// idempotency ledger (txn.Claim, economy_ops) in the grant's transaction,
// so a retry after a lost answer -- or a restart, which empties the
// in-memory answers -- still grants once: it answers duplicate.

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
)

// IdempotencyWindow is how long a request_id's first answer is kept (OURS;
// the ledger keeps its keys as long, txn.PruneLedger's day).
const IdempotencyWindow = 24 * time.Hour

// MaxRequestID bounds a request_id's length.
const MaxRequestID = 64

// MaxReasonBytes bounds a silk grant's reason.
const MaxReasonBytes = 256

// MaxSenderBytes bounds a whisper's sender name (OURS).
const MaxSenderBytes = 32

// The ways a message is shown (POST /v1/message "as").
const (
	// AsSystem is chat type 7 to that player alone: the "(Notice):" line and
	// the notice banner, the GM notice's look (READ c:0x876810, 0x777bf0).
	AsSystem = "system"
	// AsWhisper is chat type 2 from a sender's name: "name(FROM):text"
	// (READ c:0x876810).
	AsWhisper = "whisper"
	// AsBanner is the big notice 0x00D8 (OURS, round 837), the welcome's
	// "banner".
	AsBanner = "banner"
)

// MessageRequest is one line for one player: exactly one of Character and
// Account, Text checked (gm.NoticeText), As one of the As* values and From
// the whisper's sender.
type MessageRequest struct {
	Character, Account string
	Text, As, From     string
}

// MessageResult is who got the line.
type MessageResult struct {
	Character, Account string
}

// ItemRequest is one item for one character in the world: Item is an id
// (decimal) or a code name, Count at least 1, Plus at least 0; Claim the
// ledger key ("" for none).
type ItemRequest struct {
	Character   string
	Item        string
	Count, Plus int
	Claim       string
}

// ItemResult is what was given.
type ItemResult struct {
	Character, Account string
	ItemID             int64
	Code               string
	Count, Plus        int
	// Slots are the bag slots the item went to.
	Slots []int
	// Duplicate: the claim key was in the ledger already; nothing was given.
	Duplicate bool
}

// NotFound, Refused, BadRequest and Unavailable are the errors a Deps
// function answers with for 404, 409, 400 and 503; any other error is a
// 500.
func NotFound(text string) error    { return errNotFound(text) }
func Refused(text string) error     { return errRefused(text) }
func BadRequest(text string) error  { return errBad("%s", text) }
func Unavailable(what string) error { return errUnavailable(what) }

// requestIDOK is a request_id's rule: 1..MaxRequestID of [A-Za-z0-9._:-].
func requestIDOK(id string) error {
	if len(id) > MaxRequestID {
		return errBad("request_id: at most %d characters", MaxRequestID)
	}
	for _, r := range id {
		if !(r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._:-", r))) {
			return errBad("request_id: letters, digits and . _ : - only")
		}
	}
	return nil
}

// idemEntry is a request_id's first answer, or the request still running.
type idemEntry struct {
	sum  [32]byte
	done chan struct{}
	ok   bool
	body []byte
	at   time.Time
}

type idemCache struct {
	mu    sync.Mutex
	m     map[string]*idemEntry
	swept time.Time
}

// claimKey is the ledger key of a token's request_id at an endpoint.
func claimKey(c *call, endpoint, rid string) string {
	if rid == "" {
		return ""
	}
	return "control921:" + endpoint + ":" + c.who.Name + ":" + rid
}

// once runs run for a request with request_id rid (the request's canonical
// form is req), and answers 200 with its value. With a request_id, a retry
// of a success answers the first answer again (header Idempotent-Replay),
// a concurrent retry waits for the first, and the same id with another
// request is refused (409). A failed request leaves no answer: nothing was
// changed, and a retry runs again.
func (s *Server) once(c *call, endpoint, rid string, req any, run func() (any, error)) error {
	if rid == "" {
		v, err := run()
		if err != nil {
			return err
		}
		writeJSON(c.w, http.StatusOK, v)
		return nil
	}
	canon, _ := json.Marshal(req)
	sum := sha256.Sum256(append([]byte(endpoint+"\x00"), canon...))
	key := c.who.Name + "\x00" + endpoint + "\x00" + rid
	var mine *idemEntry
	for mine == nil {
		now := s.deps.Now()
		s.idem.mu.Lock()
		if s.idem.m == nil {
			s.idem.m = map[string]*idemEntry{}
		}
		if now.Sub(s.idem.swept) >= time.Minute {
			for k, e := range s.idem.m {
				if e.ok && now.Sub(e.at) >= IdempotencyWindow {
					delete(s.idem.m, k)
				}
			}
			s.idem.swept = now
		}
		e, seen := s.idem.m[key]
		if seen && e.ok && now.Sub(e.at) >= IdempotencyWindow {
			delete(s.idem.m, key)
			seen = false
		}
		if !seen {
			mine = &idemEntry{sum: sum, done: make(chan struct{})}
			s.idem.m[key] = mine
			s.idem.mu.Unlock()
			break
		}
		s.idem.mu.Unlock()
		if e.sum != sum {
			return errRefused("request_id " + rid + " was used for a different request")
		}
		select {
		case <-e.done:
		case <-c.ctx.Done():
			return &apiError{http.StatusServiceUnavailable, "unavailable", "the first request with request_id " + rid + " is still running; retry"}
		}
		if e.ok {
			c.w.Header().Set("Content-Type", "application/json; charset=utf-8")
			c.w.Header().Set("Idempotent-Replay", "true")
			c.w.WriteHeader(http.StatusOK)
			_, _ = c.w.Write(e.body)
			return nil
		}
		// The first one failed and left nothing: run this one.
	}
	v, err := run()
	s.idem.mu.Lock()
	if err != nil {
		delete(s.idem.m, key)
	} else {
		var b strings.Builder
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v)
		mine.ok, mine.body, mine.at = true, []byte(b.String()), s.deps.Now()
	}
	s.idem.mu.Unlock()
	close(mine.done)
	if err != nil {
		return err
	}
	c.w.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.w.WriteHeader(http.StatusOK)
	_, _ = c.w.Write(mine.body)
	return nil
}

func (s *Server) publish(e events.Event) {
	if s.deps.Events != nil {
		s.deps.Events.Publish(e)
	}
}

// ---- POST /v1/message ------------------------------------------------------

func (s *Server) message(c *call) error {
	var req struct {
		target
		Text      string `json:"text"`
		As        string `json:"as"`
		From      string `json:"from"`
		RequestID string `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := req.target.check(false); err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	as := req.As
	if as == "" {
		as = AsSystem
	}
	switch as {
	case AsSystem, AsBanner:
		if req.From != "" {
			return errBad(`"from" is a whisper's sender; give it only with "as": "whisper"`)
		}
	case AsWhisper:
	default:
		return errBad(`as: "system", "whisper" or "banner"`)
	}
	text, err := gm.NoticeText(req.Text)
	if err != nil {
		return errBad("%v", err)
	}
	from := strings.TrimSpace(req.From)
	if as == AsWhisper {
		if from == "" {
			from = s.deps.ServerName
		}
		if from == "" {
			from = "OpenSRO"
		}
		if len(from) > MaxSenderBytes || !utf8.ValidString(from) || strings.IndexFunc(from, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) >= 0 {
			return errBad("from: 1..%d bytes of UTF-8 with no spaces (a name the client can whisper back to)", MaxSenderBytes)
		}
	}
	if s.deps.Message == nil {
		return errUnavailable("the message")
	}
	req.Text, req.As, req.From = text, as, from
	return s.once(c, "message", req.RequestID, req, func() (any, error) {
		res, err := s.deps.Message(c.ctx, MessageRequest{Character: req.Character, Account: req.Account, Text: text, As: as, From: from})
		if err != nil {
			s.audit(c, "message", req.target.String(), nil, nil, err.Error())
			return nil, err
		}
		after := map[string]any{"as": as, "character": res.Character, "bytes": len(text)}
		if as == AsWhisper {
			after["from"] = from
		}
		s.audit(c, "message", req.target.String(), nil, after, "")
		s.publish(events.Event{Kind: events.KindMessageSent, Code: as, As: as, Character: res.Character,
			Account: res.Account, By: "control:" + c.who.Name, RequestID: req.RequestID})
		out := map[string]any{"ok": true, "as": as, "character": res.Character, "account": res.Account}
		if as == AsWhisper {
			out["from"] = from
		}
		if req.RequestID != "" {
			out["request_id"] = req.RequestID
		}
		return out, nil
	})
}

// ---- POST /v1/silk ---------------------------------------------------------

func (s *Server) silk(c *call) error {
	d, err := s.gmOrErr()
	if err != nil {
		return err
	}
	var req struct {
		target
		Amount    *int64 `json:"amount"`
		Kind      string `json:"kind"`
		Reason    string `json:"reason"`
		RequestID string `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	if err := req.target.check(false); err != nil {
		return err
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	if req.Kind == "" {
		req.Kind = "silk"
	}
	k, ok := gm.APISilkKinds[req.Kind]
	if !ok {
		return errBad(`kind: "silk", "gift" or "point"`)
	}
	if req.Amount == nil || *req.Amount == 0 || *req.Amount > gm.MaxSilkGrant || *req.Amount < -gm.MaxSilkGrant {
		return errBad("amount: a whole number, not 0, from -%d to %d (a negative amount takes away, never below 0)",
			gm.MaxSilkGrant, gm.MaxSilkGrant)
	}
	req.Reason = strings.TrimSpace(req.Reason)
	if len(req.Reason) > MaxReasonBytes || !utf8.ValidString(req.Reason) {
		return errBad("reason: at most %d bytes of UTF-8", MaxReasonBytes)
	}
	amount := *req.Amount
	return s.once(c, "silk", req.RequestID, req, func() (any, error) {
		g, err := d.GrantSilk(c.ctx, req.Account, req.Character, k.Kind, k.Cash, amount, claimKey(c, "silk", req.RequestID))
		switch {
		case errors.Is(err, gm.ErrNoSuchTarget):
			text := strings.TrimSpace(strings.TrimPrefix(err.Error(), gm.ErrNoSuchTarget.Error()))
			s.audit(c, "silk", req.target.String(), nil, nil, text)
			return nil, errNotFound(text)
		case errors.Is(err, gm.ErrNoStore):
			return nil, errUnavailable("the silk store")
		case err != nil:
			s.audit(c, "silk", req.target.String(), nil, nil, err.Error())
			return nil, err
		}
		balance := gm.Balance(g.After, k.Kind)
		online := false
		changed := int64(0)
		if g.Change != nil {
			changed = g.Change.Delta()
			if s.deps.SilkChanged != nil {
				online = s.deps.SilkChanged(g.AccountID, *g.Change)
			}
		}
		out := map[string]any{"ok": true, "account": g.Account, "account_id": g.AccountID, "kind": req.Kind,
			"amount": amount, "changed": changed, "balance": balance,
			"balances": map[string]int64{"silk": g.After.Own, "gift": g.After.Gift, "point": g.After.Point}, "online": online}
		if g.Character != "" {
			out["character"] = g.Character
		}
		if req.RequestID != "" {
			out["request_id"] = req.RequestID
		}
		if g.Duplicate {
			out["duplicate"], out["changed"], out["online"] = true, int64(0), false
			out["message"] = "request_id " + req.RequestID + " was applied before; nothing was changed"
			s.audit(c, "silk", req.target.String(), nil, out, "")
			return out, nil
		}
		s.audit(c, "silk", req.target.String(), nil, map[string]any{"kind": req.Kind, "amount": amount, "changed": changed,
			"balance": balance, "reason": req.Reason, "request_id": req.RequestID}, "")
		s.publish(events.Event{Kind: events.KindSilkGranted, Code: req.Kind, Account: g.Account, AccountID: g.AccountID,
			Character: g.Character, Amount: amount, Changed: &changed, Balance: &balance, Reason: req.Reason, By: "control:" + c.who.Name,
			RequestID: req.RequestID})
		return out, nil
	})
}

// ---- POST /v1/items --------------------------------------------------------

func (s *Server) items(c *call) error {
	var req struct {
		Character string          `json:"character"`
		Item      json.RawMessage `json:"item"`
		Count     *int            `json:"count"`
		Plus      int             `json:"plus"`
		RequestID string          `json:"request_id"`
	}
	if err := c.decode(&req); err != nil {
		return err
	}
	req.Character = strings.TrimSpace(req.Character)
	if req.Character == "" || strings.HasPrefix(req.Character, "@") {
		return errBad(`give "character": the name of a character in the world`)
	}
	if err := requestIDOK(req.RequestID); err != nil {
		return err
	}
	item := ""
	var asNumber json.Number
	var asText string
	switch {
	case json.Unmarshal(req.Item, &asText) == nil:
		item = strings.TrimSpace(asText)
	case json.Unmarshal(req.Item, &asNumber) == nil:
		if n, err := strconv.ParseInt(asNumber.String(), 10, 64); err == nil && n > 0 {
			item = strconv.FormatInt(n, 10)
		}
	}
	if item == "" {
		return errBad(`item: the item table's id (a whole number) or its code name (a string)`)
	}
	count := 1
	if req.Count != nil {
		count = *req.Count
	}
	if count < 1 {
		return errBad("count: at least 1")
	}
	if req.Plus < 0 {
		return errBad("plus: at least 0")
	}
	if s.deps.GiveItem == nil {
		return errUnavailable("the item grant")
	}
	canon := struct {
		Character, Item string
		Count, Plus     int
	}{req.Character, item, count, req.Plus}
	return s.once(c, "items", req.RequestID, canon, func() (any, error) {
		res, err := s.deps.GiveItem(c.ctx, ItemRequest{Character: req.Character, Item: item, Count: count, Plus: req.Plus,
			Claim: claimKey(c, "items", req.RequestID)})
		target := "character " + req.Character
		if err != nil {
			s.audit(c, "items", target, nil, nil, err.Error())
			return nil, err
		}
		view := events.Item{ID: res.ItemID, Code: res.Code, Plus: res.Plus, Count: res.Count}
		out := map[string]any{"ok": true, "character": res.Character, "account": res.Account, "item": view, "slots": res.Slots}
		if req.RequestID != "" {
			out["request_id"] = req.RequestID
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + req.RequestID + " was applied before; nothing was given"
			delete(out, "slots")
			s.audit(c, "items", target, nil, out, "")
			return out, nil
		}
		s.audit(c, "items", target, nil, map[string]any{"item": view, "slots": res.Slots, "request_id": req.RequestID}, "")
		s.publish(events.Event{Kind: events.KindItemGranted, Code: "api", Character: res.Character, Account: res.Account,
			Item: &view, By: "control:" + c.who.Name, RequestID: req.RequestID})
		return out, nil
	})
}
