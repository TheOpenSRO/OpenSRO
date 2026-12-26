package session

// Round 950: PATCH /v1/characters/{name} with "name" through the real control
// server over HTTP, its hook the session's (ControlWrites), on a world with
// Aria and Bram in it and Cyra out of it, with a guild, a friend list, a
// letter box and an academy camp that hold copies of the names:
//
//   - offline (Cyra): every copy renamed, the old name retired (taken for
//     good, a create refused), the route answering under the new name and
//     404 under the old, a request_id answered once, the event and the audit;
//   - the refusals: 400 naming creation's rule, 409 name_taken (another's
//     name, a retired one, its own in another case), 400 for name with other
//     fields or not a string;
//   - in the world (Aria): her connection closed first (kicked, code rename),
//     Bram sees her leave, the rename after the save, a Start under either
//     name refused while it runs, and she enters again under the new name;
//   - all or nothing: a failure after any step leaves every copy, the name
//     and the retired list as they were (the memory stores here, Postgres in
//     TestRename950SQLAllOrNothing).

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/academy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/friend"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gm"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

type fix950 struct {
	since time.Time
	*deadWorldFixture
	addr     string
	accounts *account.MemStore
	guilds   *guild.MemStore
	friends  *friend.MemStore
	acad     *academy.MemStore
	cyra     int64
	api      *api944
	online   *OnlineAccounts
	mu       sync.Mutex
	order    []string
}

// note adds what happened to f.order.
func (f *fix950) note(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, s)
}

func (f *fix950) noted() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.order, "; ")
}

// startFix950 is the world above, its disconnects running the world's
// leave (WorldDisconnectHandler: the save and the hub's removal), and the
// guild, friend and academy runtimes on memory stores.
func startFix950(t *testing.T) *fix950 {
	t.Helper()
	ctx := context.Background()
	f := &fix950{since: time.Now(), deadWorldFixture: &deadWorldFixture{}, accounts: account.NewMemStore(),
		guilds: guild.NewMemStore(), friends: friend.NewMemStore(), acad: academy.NewMemStore()}
	f.accounts.Add("alice", "hunter2")
	f.accounts.Add("bob", "hunter3")
	f.accounts.Add("cyd", "hunter4")
	chars := character.NewMemStore()
	aria, _ := chars.Create(ctx, 1, "Aria")
	bram, _ := chars.Create(ctx, 2, "Bram")
	cyra, _ := chars.Create(ctx, 3, "Cyra")
	f.chars, f.aria, f.bram, f.cyra = chars, aria.ID, bram.ID, cyra.ID
	f.hub = world.NewHub()

	// The copies: Cyra in Bram's guild, Bram's friend, the sender of a
	// letter in Bram's box, a member of Aria's academy camp; Aria a friend
	// of Bram's and a member of his guild too.
	g, err := f.guilds.Create(ctx, "Pumas950", f.bram, "Bram")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct {
		id   int64
		name string
	}{{f.cyra, "Cyra"}, {f.aria, "Aria"}} {
		if _, err := f.guilds.Join(ctx, g.ID, m.id, m.name); err != nil {
			t.Fatal(err)
		}
		if err := f.friends.AddFriendship(ctx, f.bram, "Bram", m.id, m.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.friends.AddLetter(ctx, f.bram, friend.Letter{Sender: "Cyra", Text: "hello", Sent: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.friends.AddLetter(ctx, f.bram, friend.Letter{Sender: "Aria", Text: "hi", Sent: time.Now()}); err != nil {
		t.Fatal(err)
	}
	camp, err := f.acad.Found(ctx, academy.Joiner{CharID: f.aria, RefObjID: 1907, Name: "Aria", CurLevel: 50, MaxLevel: 50}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.acad.AddMember(ctx, camp.ID, academy.Joiner{CharID: f.cyra, RefObjID: 1907, Name: "Cyra", CurLevel: 10, MaxLevel: 10}, time.Now()); err != nil {
		t.Fatal(err)
	}
	// The accounts online as cmd/server keeps them: claimed at the login,
	// let go last on a disconnect, after the world's save (here a slow one,
	// 60 ms, and its end noted in f.order).
	f.online = NewOnlineAccounts()
	login := LoginHandler(f.accounts)
	claim := func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		if p.Opcode != OpLogin {
			return nil
		}
		err := login(ctx, sess, p)
		if id, ok := AuthenticatedAccountID(sess); ok {
			f.online.Claim(id, sess, nil)
		}
		return err
	}
	handle := gateway.Chain(claim, WorldHandlerWithHook(chars, nil, f.hub, nil, nil))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f.addr = ln.Addr().String()
	ln.Close()
	leave := WorldDisconnectHandler(f.hub, chars)
	srv := &gateway.Server{Addr: f.addr, Handle: handle, OnDisconnect: func(sess *gateway.Session) {
		leave(sess)
		time.Sleep(60 * time.Millisecond)
		if id, ok := AuthenticatedAccountID(sess); ok {
			f.note(fmt.Sprintf("disconnected %d", id))
		}
		f.online.Release(sess)
	}}
	sctx, cancel := context.WithCancel(context.Background())
	endSessionsWithTest(t, srv)
	go func() { _ = srv.ListenAndServe(sctx) }()
	t.Cleanup(cancel)
	f.connA = dialTestServer(t, f.addr)
	t.Cleanup(func() { f.connA.Close() })
	f.rA = bufio.NewReader(f.connA)
	f.connB = dialTestServer(t, f.addr)
	t.Cleanup(func() { f.connB.Close() })
	f.rB = bufio.NewReader(f.connB)
	f.login(t, f.connA, f.rA, "alice", "hunter2", "Aria")
	f.login(t, f.connB, f.rB, "bob", "hunter3", "Bram")
	expectPlayerSpawn(t, f.connA, f.rA, f.bram)
	expectPlayerSpawn(t, f.connB, f.rB, f.aria)
	// The runtimes after the entries (their entry packets are not this
	// test's).
	prevG, prevF, prevA := guildOps.Load(), friendRT.Load(), academyRT.Load()
	guildOps.Store(&guildOpsDeps{chars: chars, guilds: f.guilds, hub: f.hub})
	friendRT.Store(&friendRuntime{chars: chars, friends: f.friends, hub: f.hub, jobs: map[uint32]*friendJob{}})
	academyRT.Store(&academyRuntime{AcademyDeps: AcademyDeps{Store: f.acad, Chars: chars, Hub: f.hub}, board: academy.NewBoard(),
		live: map[int64]*acLive{}, invites: map[int64]*acInvite{}, joins: map[int64]*acJoin{}})
	t.Cleanup(func() { guildOps.Store(prevG); friendRT.Store(prevF); academyRT.Store(prevA) })

	tokens, err := control.ParseTokens([]byte("panel:" + secret944 + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	f.api = &api944{t: t, log: &bytes.Buffer{}, ev: events.New(256)}
	cs, err := control.New(control.Config{Tokens: tokens, Logger: slog.New(slog.NewTextHandler(f.api.log, nil))},
		control.Deps{Version: "v0.0.0-test", Started: time.Now(), Events: f.api.ev,
			Reads: &control.Reads{Characters: chars, Live: ControlLive(f.hub)},
			Writes: ControlWrites(ControlWriteDeps{Hub: f.hub, Online: f.online, GM: &gm.Deps{Chars: chars, AccountLookup: f.accounts},
				Guilds: f.guilds})}, nil)
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(cs.Handler())
	t.Cleanup(hs.Close)
	f.api.url = hs.URL
	return f
}

// names are every copy of characterID's name the fixture holds: the
// character's, its guild member row's, Bram's friend list's, the academy's,
// and the senders of Bram's letters.
func (f *fix950) names(t *testing.T, characterID int64) []string {
	t.Helper()
	ctx := context.Background()
	c, err := f.chars.GetByID(ctx, characterID)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{"character=" + c.Name}
	if g, err := f.guilds.GetByCharacter(ctx, characterID); err == nil {
		for _, m := range g.Members {
			if m.CharacterID == characterID {
				out = append(out, "guild="+m.Name)
			}
		}
	}
	fl, _ := f.friends.ListFriends(ctx, f.bram)
	for _, fr := range fl {
		if fr.CharacterID == characterID {
			out = append(out, "friend="+fr.Name)
		}
	}
	if camp, err := f.acad.CampOf(ctx, characterID); err == nil {
		for _, m := range camp.Members {
			if m.CharID == characterID {
				out = append(out, "academy="+m.Name)
			}
		}
	}
	ls, _ := f.friends.Letters(ctx, f.bram)
	var senders []string
	for _, l := range ls {
		senders = append(senders, l.Sender)
	}
	return append(out, "letters="+strings.Join(senders, ","))
}

func (f *fix950) feed(kind string) []events.Event {
	var out []events.Event
	for _, l := range []*events.Log{f.api.ev, events.Default} {
		p, _ := l.Read(0, "", 10000)
		for _, e := range p.Events {
			if e.Kind == kind && !e.Time.Before(f.since) { // events.Default is the process's
				out = append(out, e)
			}
		}
	}
	return out
}

func TestRename950Offline(t *testing.T) {
	f := startFix950(t)
	ctx := context.Background()
	a := f.api

	// The refusals first: nothing may change.
	a.refused("Cyra", `{"name":"C"}`, 400, "2 to 12")
	a.refused("Cyra", `{"name":"ThirteenChars"}`, 400, "2 to 12")
	a.refused("Cyra", `{"name":"Cy ra"}`, 400, "character creation rule")
	a.refused("Cyra", `{"name":"Cy'ra"}`, 400, "character creation rule")
	a.refused("Cyra", `{"name":"Bram"}`, 409, "name_taken")
	a.refused("Cyra", `{"name":"bRAM"}`, 409, "name_taken")
	a.refused("Cyra", `{"name":"CYRA"}`, 409, "name_taken")
	a.refused("Cyra", `{"name":"Cyrene","level":{"set":2}}`, 400, "name: give it alone")
	a.refused("Cyra", `{"name":5}`, 400, "name: a string")
	a.refused("Nobody950", `{"name":"Cyrene"}`, 404, "not_found")
	want := []string{"character=Cyra", "guild=Cyra", "friend=Cyra", "academy=Cyra", "letters=Cyra,Aria"}
	if got := f.names(t, f.cyra); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after the refusals %v", got)
	}

	m, ch := a.ok("Cyra", `{"name":"Cyrene","request_id":"r950-1"}`)
	if m["source"] != "stored" || m["disconnected"] != false || m["old_name"] != "Cyra" || m["new_name"] != "Cyrene" ||
		m["character"] != "Cyrene" || m["account"] != "cyd" || len(ch) != 1 || fmt.Sprint(ch["name"]) != "[Cyra Cyrene]" {
		t.Fatalf("rename: %v %v", m, ch)
	}
	want = []string{"character=Cyrene", "guild=Cyrene", "friend=Cyrene", "academy=Cyrene", "letters=Cyrene,Aria"}
	if got := f.names(t, f.cyra); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after the rename %v", got)
	}
	// The old name is retired: taken for good, a create refused.
	if taken, _ := f.chars.NameTaken(ctx, "cyra"); !taken {
		t.Fatal("the old name was freed")
	}
	if _, err := f.chars.CreateCharacter(ctx, 9, character.NewCharacter{Name: "Cyra"}); !errors.Is(err, character.ErrNameTaken) {
		t.Fatalf("a create under the retired name: %v", err)
	}
	// The route answers under the new name; the old one is gone.
	if code, _, _ := a.do("GET", "/v1/characters/Cyrene", ""); code != 200 {
		t.Fatalf("GET the new name %d", code)
	}
	if code, _, _ := a.do("GET", "/v1/characters/Cyra", ""); code != 404 {
		t.Fatalf("GET the old name %d", code)
	}
	// The same request again: the first answer (the old name resolves no
	// more), nothing changed.
	if code, m2, h := a.do("PATCH", "/v1/characters/Cyra", `{"name":"Cyrene","request_id":"r950-1"}`); code != 200 ||
		h.Get("Idempotent-Replay") != "true" || m2["new_name"] != "Cyrene" {
		t.Fatalf("replay %d %v %v", code, m2, h)
	}
	a.refused("Cyra", `{"name":"Cyrene"}`, 404, "not_found")
	// Back to the old name: refused, as the original's name list refuses it.
	a.refused("Cyrene", `{"name":"Cyra"}`, 409, "name_taken")

	ev := f.feed(events.KindCharacterRenamed)
	if len(ev) != 1 || ev[0].Old != "Cyra" || ev[0].New != "Cyrene" || ev[0].Account != "cyd" || ev[0].Character != "Cyrene" ||
		ev[0].By != "control:panel" || ev[0].Code != "api" || ev[0].RequestID != "r950-1" {
		t.Fatalf("events %+v", ev)
	}
	logs := a.log.String()
	if !strings.Contains(logs, "character rename") || !strings.Contains(logs, "name_taken") || strings.Contains(logs, secret944) {
		t.Fatalf("audit:\n%s", logs)
	}
	// No one was disconnected: Aria and Bram still in the world.
	for _, id := range []int64{f.aria, f.bram} {
		if _, ok := f.hub.EntityByCharacterID(id); !ok {
			t.Fatalf("%d left the world", id)
		}
	}
}

func TestRename950InWorld(t *testing.T) {
	f := startFix950(t)
	ctx := context.Background()
	before := len(f.feed(events.KindKicked))
	renameStepHook = func(s string) error {
		if s == "characters" {
			f.note("renamed")
		}
		return nil
	}
	t.Cleanup(func() { renameStepHook = nil })

	m, ch := f.api.ok("Aria", `{"name":"Ariadne"}`)
	if m["disconnected"] != true || m["source"] != "stored" || m["old_name"] != "Aria" || fmt.Sprint(ch["name"]) != "[Aria Ariadne]" {
		t.Fatalf("rename: %v %v", m, ch)
	}
	// The disconnect's hooks (the save, the account let go) ended before the
	// rename's first write.
	if got := f.noted(); got != fmt.Sprintf("disconnected %d; renamed", 1) {
		t.Fatalf("order: %s", got)
	}
	if _, held := f.online.Session(1); held {
		t.Fatal("alice is still online")
	}
	// A PATCH sent on the answer goes through at once (stored: she is out).
	if m, _ := f.api.ok("Ariadne", `{"gold":{"add":950}}`); m["source"] != "stored" {
		t.Fatalf("the PATCH after: %v", m)
	}
	// Her connection was closed; Bram saw her leave; the world has her no
	// more, and her stores hold the new name.
	f.connA.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, err := f.rA.ReadByte(); err != nil {
			break
		}
	}
	expectPlayerDespawn(t, f.connB, f.rB, f.aria)
	if _, ok := f.hub.EntityByCharacterID(f.aria); ok {
		t.Fatal("Aria is still in the world")
	}
	want := []string{"character=Ariadne", "guild=Ariadne", "friend=Ariadne", "academy=Ariadne", "letters=Cyra,Ariadne"}
	if got := f.names(t, f.aria); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after the rename %v", got)
	}
	kicked := f.feed(events.KindKicked)
	if len(kicked) != before+1 || kicked[len(kicked)-1].Code != KickedRename || kicked[len(kicked)-1].Character != "Aria" ||
		kicked[len(kicked)-1].By != "control:panel" {
		t.Fatalf("kicked %+v", kicked)
	}

	// She logs in again: the old name is not hers any more, the new one is.
	conn := dialTestServer(t, f.addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	f.send(t, conn, OpLogin, (&LoginRequest{Username: "alice", Password: "hunter2"}).Encode())
	if lr, err := DecodeLoginResult(f.read(t, conn, r).Data); err != nil || !lr.OK {
		t.Fatalf("login %v %+v", err, lr)
	}
	f.send(t, conn, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Aria"}).Encode())
	if res, err := DecodeEnterWorldResult(f.read(t, conn, r).Data); err != nil || res.OK {
		t.Fatalf("entered under the old name: %v %+v", err, res)
	}
	// While a rename of hers runs, she cannot enter.
	renaming.Store(f.aria, struct{}{})
	f.send(t, conn, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Ariadne"}).Encode())
	res, err := DecodeEnterWorldResult(f.read(t, conn, r).Data)
	renaming.Delete(f.aria)
	if err != nil || res.OK {
		t.Fatalf("entered during a rename: %v %+v", err, res)
	}
	if code := startRefusalForService(ctx, f.chars, f.aria); code != 0 {
		t.Fatalf("still refused after the rename: %#x", code)
	}
	f.send(t, conn, OpEnterWorld, (&EnterWorldRequest{CharacterName: "Ariadne"}).Encode())
	if res, err := DecodeEnterWorldResult(f.read(t, conn, r).Data); err != nil || !res.OK {
		t.Fatalf("entering under the new name: %v %+v", err, res)
	}
	expectPlayerSpawn(t, f.connB, f.rB, f.aria)
	if e, ok := f.hub.EntityByCharacterID(f.aria); !ok || e.Name != "Ariadne" {
		t.Fatalf("in the world as %+v %v", e, ok)
	}
}

// TestRename950AtSelect: Cyra's account logged in, at character select (not
// in the world): its connection is closed first too, then the rename.
func TestRename950AtSelect(t *testing.T) {
	f := startFix950(t)
	conn := dialTestServer(t, f.addr)
	defer conn.Close()
	r := bufio.NewReader(conn)
	f.send(t, conn, OpLogin, (&LoginRequest{Username: "cyd", Password: "hunter4"}).Encode())
	if lr, err := DecodeLoginResult(f.read(t, conn, r).Data); err != nil || !lr.OK {
		t.Fatalf("login %v %+v", err, lr)
	}
	// The fixture claims the account after its reply is written.
	if !waitFor(t, 2*time.Second, func() bool { _, held := f.online.Session(3); return held }) {
		t.Fatal("cyd is not online")
	}
	m, _ := f.api.ok("Cyra", `{"name":"Cyrene"}`)
	if m["disconnected"] != true || m["new_name"] != "Cyrene" {
		t.Fatalf("rename: %v", m)
	}
	if got := f.noted(); got != "disconnected 3" {
		t.Fatalf("order: %s", got)
	}
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := r.ReadByte(); err == nil {
		t.Fatal("the connection is still open")
	}
	// Aria and Bram, in the world, stayed.
	for _, id := range []int64{f.aria, f.bram} {
		if _, ok := f.hub.EntityByCharacterID(id); !ok {
			t.Fatalf("%d left the world", id)
		}
	}
}

func TestRename950AllOrNothing(t *testing.T) {
	f := startFix950(t)
	steps := []string{"characters", "guild_members", "friendships", "letters", "academy_members"}
	want := []string{"character=Cyra", "guild=Cyra", "friend=Cyra", "academy=Cyra", "letters=Cyra,Aria"}
	for _, step := range steps {
		renameStepHook = func(s string) error {
			if s == step {
				return errors.New("injected failure at " + s)
			}
			return nil
		}
		code, m, _ := f.api.do("PATCH", "/v1/characters/Cyra", `{"name":"Cyrene"}`)
		renameStepHook = nil
		if code != 500 {
			t.Fatalf("failure at %s: %d %v", step, code, m)
		}
		if got := f.names(t, f.cyra); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("failure at %s left %v", step, got)
		}
		if taken, _ := f.chars.NameTaken(context.Background(), "Cyrene"); taken {
			t.Fatalf("failure at %s left the new name taken", step)
		}
	}
	if n := len(f.feed(events.KindCharacterRenamed)); n != 0 {
		t.Fatalf("%d renamed events for failed renames", n)
	}
	// And then it goes through.
	f.api.ok("Cyra", `{"name":"Cyrene"}`)
	if got := f.names(t, f.cyra); got[0] != "character=Cyrene" {
		t.Fatalf("after the failures %v", got)
	}
}

// TestRename950SQLAllOrNothing runs renameEverywhere on the Postgres stores
// sharing one pool, as cmd/server wires them: a failure at the last step
// undoes every table; then the rename lands in every table and retires the
// old name.
func TestRename950SQLAllOrNothing(t *testing.T) {
	ctx := context.Background()
	db, err := txn.OpenPool(inventoryTestDSN(), 8)
	if err != nil {
		t.Fatalf("OpenPool: %v", err)
	}
	defer db.Close()
	chars, err := character.NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	guilds, err := guild.NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	friends, err := friend.NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	acad, err := academy.NewSQLStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`TRUNCATE characters RESTART IDENTITY CASCADE; TRUNCATE economy_ops; TRUNCATE guilds CASCADE;
		TRUNCATE guild_members; TRUNCATE friendships; TRUNCATE letters; TRUNCATE academy_camps CASCADE`); err != nil {
		t.Fatalf("truncating: %v", err)
	}
	dora, err := chars.Create(ctx, 1, "Dora950")
	if err != nil {
		t.Fatal(err)
	}
	eli, err := chars.Create(ctx, 2, "Eli950")
	if err != nil {
		t.Fatal(err)
	}
	g, err := guilds.Create(ctx, "Lynx950", eli.ID, "Eli950")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := guilds.Join(ctx, g.ID, dora.ID, "Dora950"); err != nil {
		t.Fatal(err)
	}
	if err := friends.AddFriendship(ctx, eli.ID, "Eli950", dora.ID, "Dora950"); err != nil {
		t.Fatal(err)
	}
	if _, err := friends.AddLetter(ctx, eli.ID, friend.Letter{Sender: "Dora950", Text: "hello", Sent: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := acad.Found(ctx, academy.Joiner{CharID: dora.ID, RefObjID: 1907, Name: "Dora950", CurLevel: 50, MaxLevel: 50}, time.Now()); err != nil {
		t.Fatal(err)
	}
	st := renameStores{chars: chars, guilds: guilds, friends: friends, academy: acad}
	copies := func() string {
		var c, gm, fr, ac, le string
		db.QueryRow(`SELECT name FROM characters WHERE id = $1`, dora.ID).Scan(&c)
		db.QueryRow(`SELECT character_name FROM guild_members WHERE character_id = $1`, dora.ID).Scan(&gm)
		db.QueryRow(`SELECT friend_name FROM friendships WHERE friend_id = $1`, dora.ID).Scan(&fr)
		db.QueryRow(`SELECT char_name FROM academy_members WHERE char_id = $1`, dora.ID).Scan(&ac)
		db.QueryRow(`SELECT sender_name FROM letters WHERE owner_id = $1`, eli.ID).Scan(&le)
		return strings.Join([]string{c, gm, fr, ac, le}, ",")
	}
	if got := copies(); got != "Dora950,Dora950,Dora950,Dora950,Dora950" {
		t.Fatalf("set up %s", got)
	}
	renameStepHook = func(s string) error {
		if s == "academy_members" {
			return errors.New("injected")
		}
		return nil
	}
	err = renameEverywhere(ctx, st, dora.ID, "Dora950", "Dorothea", "r950-sql-1", nil)
	renameStepHook = nil
	if err == nil {
		t.Fatal("the injected failure passed")
	}
	if got := copies(); got != "Dora950,Dora950,Dora950,Dora950,Dora950" {
		t.Fatalf("a failed rename left %s", got)
	}
	if taken, _ := chars.NameTaken(ctx, "dorothea"); taken {
		t.Fatal("a failed rename left the new name taken")
	}
	if ok, _ := txn.For(chars).Applied(ctx, "r950-sql-1"); ok {
		t.Fatal("a failed rename kept its ledger key")
	}
	if err := renameEverywhere(ctx, st, dora.ID, "Dora950", "Dorothea", "r950-sql-1", nil); err != nil {
		t.Fatal(err)
	}
	if got := copies(); got != "Dorothea,Dorothea,Dorothea,Dorothea,Dorothea" {
		t.Fatalf("after the rename %s", got)
	}
	if taken, _ := chars.NameTaken(ctx, "DORA950"); !taken {
		t.Fatal("the old name was freed")
	}
	var retired string
	if err := db.QueryRow(`SELECT string_agg(name, ',') FROM character_retired_names WHERE character_id = $1`, dora.ID).
		Scan(&retired); err != nil || retired != "Dora950" {
		t.Fatalf("retired %q %v", retired, err)
	}
	if _, err := chars.CreateCharacter(ctx, 3, character.NewCharacter{Name: "dora950"}); !errors.Is(err, character.ErrNameTaken) {
		t.Fatalf("a create under the retired name: %v", err)
	}
	// The same ledger key again: already applied, nothing changes.
	if err := renameEverywhere(ctx, st, dora.ID, "Dorothea", "Dot950", "r950-sql-1", nil); !errors.Is(err, txn.ErrAlreadyApplied) {
		t.Fatalf("the key again: %v", err)
	}
	if got := copies(); got != "Dorothea,Dorothea,Dorothea,Dorothea,Dorothea" {
		t.Fatalf("a replayed key changed %s", got)
	}
}
