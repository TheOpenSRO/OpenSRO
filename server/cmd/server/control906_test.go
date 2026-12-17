package main

// Round 906: the control API on the real server (this package's binary run
// as the server, -in-memory), with characters on the client's own wire:
// the welcome and a notice reach them, a mute drops a character's chat and
// an unmute lets it through, a level minimum and the per-IP limit change
// live, a kick ends the connection, a ban refuses the login and the unban
// lets it in, a scheduled notice fires, and the state file brings the
// overrides back after a restart. And the server refuses to start with a
// non-loopback address or without a token file. NEGATIVE: before round 906
// nothing listens on -control-addr and the server does not know the flag.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// A synthetic token.
const token906 = "panel:test-secret-0123456789abcdef"

// server906 is one server process.
type server906 struct {
	t      *testing.T
	cmd    *exec.Cmd
	out    *lockedBuffer
	gw     string
	api    string
	exited chan error
}

// runServer906 starts the server with args (space-separated, no quoting)
// and env; it does not wait for it.
func runServer906(t *testing.T, args string, env ...string) *server906 {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OPENSRO_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, runServerEnv+"=1", runServerEnv+"_ARGS="+args)
	cmd.Env = append(cmd.Env, env...)
	s := &server906{t: t, cmd: cmd, out: &lockedBuffer{}, exited: make(chan error, 1)}
	cmd.Stdout, cmd.Stderr = s.out, s.out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { s.exited <- cmd.Wait() }()
	t.Cleanup(func() {
		s.stop()
		if t.Failed() {
			t.Logf("server log (tail):\n%s", tail(s.out.String(), 60))
		}
	})
	return s
}

func (s *server906) stop() {
	if s.cmd.ProcessState == nil {
		_ = s.cmd.Process.Kill()
		select {
		case <-s.exited:
		case <-time.After(10 * time.Second):
		}
	}
}

// startServer906 starts the server with the API on and waits for both
// listeners.
func startServer906(t *testing.T, dir string, env ...string) *server906 {
	t.Helper()
	gw, api := freePort(t), freePort(t)
	tokens := filepath.Join(dir, "tokens")
	if err := os.WriteFile(tokens, []byte(token906+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A synthetic creatable catalogue (ids as references, the fields the
	// create rule reads; no game data): the China man and his starting kit.
	model := refdata.Creatable{ID: 1909, Kind: refdata.CreatableModel, Country: 0, Sex: 1, TypeID1: 1, TypeID2: 1}
	item := func(id int64, sex, t3, t4 int) refdata.Creatable {
		return refdata.Creatable{ID: id, Kind: refdata.CreatableItem, Country: 0, Sex: sex, TypeID1: 3, TypeID2: 1, TypeID3: t3, TypeID4: t4, MaxStack: 1}
	}
	var csv bytes.Buffer
	if err := refdata.WriteCreatableCSV(&csv, refdata.NewCreatableSet([]refdata.Creatable{
		model, item(3643, 1, 1, 3), item(3644, 1, 1, 4), item(3645, 1, 1, 6), item(3632, 2, 6, 2),
	})); err != nil {
		t.Fatal(err)
	}
	chargen := filepath.Join(dir, "chargen.csv")
	if err := os.WriteFile(chargen, csv.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	s := runServer906(t, fmt.Sprintf("-in-memory -addr %s -control-addr %s -control-token-file %s -control-state-file %s -gm-accounts gm906 -chargen-csv %s",
		gw, api, tokens, filepath.Join(dir, "state.json"), chargen), env...)
	s.gw, s.api = gw, api
	for deadline := time.Now().Add(90 * time.Second); ; {
		if code, _ := s.call("GET", "/v1/status", ""); code == 200 {
			break
		}
		select {
		case err := <-s.exited:
			t.Fatalf("the server exited: %v\n%s", err, tail(s.out.String(), 40))
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("the control API never answered")
		}
		time.Sleep(100 * time.Millisecond)
	}
	return s
}

// call sends one API request with the token; 0 when nothing answers.
func (s *server906) call(method, path, body string) (int, map[string]any) {
	s.t.Helper()
	req, _ := http.NewRequest(method, "http://"+s.api+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(token906, "panel:"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return resp.StatusCode, m
}

func (s *server906) must(method, path, body string) map[string]any {
	s.t.Helper()
	code, m := s.call(method, path, body)
	if code != 200 && code != 201 {
		s.t.Fatalf("%s %s %s: %d %v", method, path, body, code, m)
	}
	return m
}

// client906 is a character on the client's wire.
type client906 struct {
	t    *testing.T
	name string
	conn net.Conn
	mu   sync.Mutex
	got  []*proto.Packet
	wake chan struct{}
	gone chan struct{}
	id   int64
}

func dial906(t *testing.T, addr, name string) *client906 {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c := &client906{t: t, name: name, conn: conn, wake: make(chan struct{}, 1), gone: make(chan struct{})}
	go func() {
		defer close(c.gone)
		r := bufio.NewReader(conn)
		for {
			p, err := proto.Read(r, nil, nil)
			if err != nil {
				return
			}
			c.mu.Lock()
			c.got = append(c.got, p)
			c.mu.Unlock()
			select {
			case c.wake <- struct{}{}:
			default:
			}
		}
	}()
	t.Cleanup(func() { conn.Close() })
	return c
}

func (c *client906) send(op uint16, data []byte) {
	_ = proto.Write(c.conn, &proto.Packet{Opcode: op, Data: data}, nil, nil)
}

// wait takes the first packet matching ok within d; nil (and no failure)
// when none comes and quiet is set.
func (c *client906) waitFor(what string, d time.Duration, quiet bool, ok func(*proto.Packet) bool) *proto.Packet {
	c.t.Helper()
	end := time.Now().Add(d)
	for {
		c.mu.Lock()
		for i, p := range c.got {
			if ok(p) {
				c.got = append(c.got[:i:i], c.got[i+1:]...)
				c.mu.Unlock()
				return p
			}
		}
		c.mu.Unlock()
		left := time.Until(end)
		if left <= 0 {
			if !quiet {
				c.t.Fatalf("%s: no %s in %v", c.name, what, d)
			}
			return nil
		}
		select {
		case <-c.wake:
		case <-time.After(left):
		}
	}
}

func (c *client906) wait(what string, ok func(*proto.Packet) bool) *proto.Packet {
	c.t.Helper()
	return c.waitFor(what, 10*time.Second, false, ok)
}

func op906(op uint16) func(*proto.Packet) bool {
	return func(p *proto.Packet) bool { return p.Opcode == op }
}

func chat906(kind byte, text string) func(*proto.Packet) bool {
	return func(p *proto.Packet) bool {
		if p.Opcode != session.OpChatUpdate {
			return false
		}
		u, err := session.DecodeChatUpdate(p.Data)
		return err == nil && u.Type == kind && u.Message == text
	}
}

// login logs user in (registering it the first time) and answers the
// result.
func (c *client906) login(user string, register bool) *session.LoginResult {
	c.t.Helper()
	if register {
		c.send(session.OpRegister, (&session.RegisterRequest{Username: user, Password: "pw"}).Encode())
		c.wait("the register result", op906(session.OpRegisterResult))
	}
	c.send(session.OpLogin, (&session.LoginRequest{Username: user, Password: "pw"}).Encode())
	lr, err := session.DecodeLoginResult(c.wait("the login result", op906(session.OpLoginResult)).Data)
	if err != nil {
		c.t.Fatal(err)
	}
	return lr
}

// enter registers user, makes the character and enters the world.
func (c *client906) enter(user string, create bool) {
	c.t.Helper()
	if lr := c.login(user, create); !lr.OK {
		c.t.Fatalf("%s: login %+v", c.name, lr)
	}
	if create {
		kit := session.LobbyRequest{Action: session.LobbyCreate, Name: c.name, RefObjID: 1909, Scale: 0x22,
			Chest: 3643, Legs: 3644, Feet: 3645, Weapon: 3632}
		c.send(session.OpLobby, kit.Encode())
		c.wait("the lobby result", op906(session.OpLobbyResult))
	}
	c.send(session.OpStart, (&session.StartRequest{Name: c.name}).Encode())
	if er, err := session.DecodeEnterWorldResult(c.wait("the world entry", op906(session.OpEnterWorldResult)).Data); err != nil || !er.OK {
		c.t.Fatalf("%s: enter %+v %v", c.name, er, err)
	}
	self, err := session.DecodeSelfID(c.wait("the self id", op906(session.OpSelfID)).Data)
	if err != nil {
		c.t.Fatal(err)
	}
	c.id = self.CharacterID
	c.send(session.OpReadyToPlay, nil)
}

// whisper sends text to one character: a whisper has no range, so it does
// not depend on where the two stand.
func (c *client906) whisper(to, text string) {
	c.send(session.OpChatSend, (&session.ChatSendRequest{Type: session.ChatWhisper, Index: 1, Target: to, Message: text}).Encode())
}

func TestControl906RealServer(t *testing.T) {
	dir := t.TempDir()
	s := startServer906(t, dir, "OPENSRO_WELCOME_TEXT=Welcome, {name}!")

	a := dial906(t, s.gw, "Aria906")
	a.enter("aria906", true)
	a.wait("the welcome", chat906(session.ChatNotice, "Welcome, Aria906!"))
	b := dial906(t, s.gw, "Bram906")
	b.enter("bram906", true)
	b.wait("the welcome", chat906(session.ChatNotice, "Welcome, Bram906!"))

	m := s.must("GET", "/v1/status", "")
	if m["players_online"] != 2.0 || m["accounts_online"] != 2.0 || m["capacity"] != 10000.0 {
		t.Fatalf("status %v", m)
	}
	m = s.must("GET", "/v1/players", "")
	ps, _ := m["players"].([]any)
	if len(ps) != 2 || ps[0].(map[string]any)["name"] != "Aria906" || ps[0].(map[string]any)["account"] != "aria906" ||
		ps[0].(map[string]any)["ip"] != "127.0.0.1" || ps[0].(map[string]any)["connected_since"] == nil {
		t.Fatalf("players %v", m)
	}

	// A notice reaches both as the GM's does: chat type 7.
	if m := s.must("POST", "/v1/notice", `{"text":"Maintenance at 18:00."}`); m["reached"] != 2.0 {
		t.Fatalf("notice %v", m)
	}
	a.wait("the notice", chat906(session.ChatNotice, "Maintenance at 18:00."))
	b.wait("the notice", chat906(session.ChatNotice, "Maintenance at 18:00."))

	// Mute: Bram's whisper is dropped with 0x3405 and Aria hears nothing;
	// the unmute lets the next one through.
	s.must("POST", "/v1/mute", `{"character":"Bram906","minutes":10,"reason":"spam"}`)
	b.whisper("Aria906", "can you hear me")
	if p := b.wait("the restriction", op906(session.OpRestriction)); len(p.Data) < 1 || p.Data[0] != session.RestrictChat {
		t.Fatalf("restriction % x", p.Data)
	}
	if a.waitFor("a muted line", time.Second, true, chat906(session.ChatWhisper, "can you hear me")) != nil {
		t.Fatal("Aria heard the muted line")
	}
	s.must("DELETE", "/v1/mute", `{"character":"Bram906"}`)
	b.whisper("Aria906", "and now")
	a.wait("the unmuted line", chat906(session.ChatWhisper, "and now"))

	// A level minimum, live: a stall at 20 is refused with its line; back to
	// the boot value (0), the stall opens. (A stall needs no one near; the
	// two characters may stand anywhere in the zone.)
	s.must("PATCH", "/v1/settings", `{"stall_min_level":20}`)
	title := append(binary.LittleEndian.AppendUint16(nil, 9), "QA stall!"...)
	b.send(session.OpStallOpen, title)
	line := b.wait("the refusal line", op906(session.OpServiceLine))
	if !strings.Contains(string(line.Data), "level 20 or higher to open a stall") {
		t.Fatalf("line %q", line.Data)
	}
	if p := b.wait("the stall's refusal", op906(session.OpStallOpenResult)); len(p.Data) < 1 || p.Data[0] != 2 {
		t.Fatalf("0xB0B1 % x", p.Data)
	}
	s.must("PATCH", "/v1/settings", `{"stall_min_level":null}`)
	b.send(session.OpStallOpen, title)
	if p := b.wait("the stall", op906(session.OpStallOpenResult)); len(p.Data) < 1 || p.Data[0] != 1 {
		t.Fatalf("0xB0B1 % x after the minimum's removal", p.Data)
	}

	// The per-IP limit, live: at 2 a third login from here is refused.
	s.must("PATCH", "/v1/settings", `{"max_users_per_ip":2}`)
	c := dial906(t, s.gw, "Cato906")
	c.send(session.OpRegister, (&session.RegisterRequest{Username: "cato906", Password: "pw"}).Encode())
	c.wait("the register result", op906(session.OpRegisterResult))
	if lr := c.login("cato906", false); lr.OK {
		t.Fatal("a third login under the per-IP limit 2")
	}
	s.must("PATCH", "/v1/settings", `{"max_users_per_ip":null}`)

	// Kick: the connection ends; the list no longer has him.
	if m := s.must("POST", "/v1/kick", `{"character":"Bram906"}`); m["message"] != "kicked Bram906" {
		t.Fatalf("kick %v", m)
	}
	select {
	case <-b.gone:
	case <-time.After(10 * time.Second):
		t.Fatal("the kicked connection is still open")
	}
	waitPlayers906(t, s, 1)

	// Ban: the login is refused with the reason; the unban lets it in.
	if m := s.must("POST", "/v1/ban", `{"account":"bram906","forever":true,"reason":"botting"}`); m["punishment"] == nil {
		t.Fatalf("ban %v", m)
	}
	b2 := dial906(t, s.gw, "Bram906")
	if lr := b2.login("bram906", false); lr.OK || !strings.Contains(lr.Reason, "botting") {
		t.Fatalf("banned login %+v", lr)
	}
	m = s.must("GET", "/v1/bans", "")
	if accs := m["accounts"].([]any); len(accs) != 1 || accs[0].(map[string]any)["executor"] != "control:panel" {
		t.Fatalf("bans %v", m)
	}
	s.must("DELETE", "/v1/ban", `{"account":"bram906"}`)
	b3 := dial906(t, s.gw, "Bram906")
	b3.enter("bram906", false)

	// A scheduled notice: its start two seconds ahead.
	start := time.Now().Add(2 * time.Second).UTC().Format(time.RFC3339Nano)
	s.must("POST", "/v1/notices/schedule", `{"text":"Scheduled notice.","every_minutes":60,"start":"`+start+`"}`)
	a.waitFor("the scheduled notice", 8*time.Second, false, chat906(session.ChatNotice, "Scheduled notice."))

	// The welcome as the banner, live.
	s.must("PATCH", "/v1/settings", `{"welcome_as":"banner","welcome_text":"Big welcome, {name}"}`)
	c2 := dial906(t, s.gw, "Cato906")
	c2.enter("cato906", true)
	p := c2.wait("the banner", op906(session.OpBigNotice))
	if want := session.EncodeBigNotice("Big welcome, Cato906"); string(p.Data) != string(want) {
		t.Fatalf("banner % x", p.Data)
	}

	// The audit lines, one per change, by the token's name; never the secret.
	log := s.out.String()
	for _, want := range []string{"what=notice", "what=mute", "what=unmute", "what=settings", "what=kick", "what=ban", "what=unban",
		`what="schedule add"`, "who=panel", "scheduled notice sent"} {
		if !strings.Contains(log, want) {
			t.Errorf("no %q in the log", want)
		}
	}
	if strings.Contains(log, "test-secret-0123456789abcdef") {
		t.Fatal("the secret reached the log")
	}

	// A restart: the state file brings the overrides and the schedule back.
	s.stop()
	s2 := startServer906(t, dir)
	m = s2.must("GET", "/v1/settings", "")
	set := m["settings"].(map[string]any)
	if set["welcome_as"] != "banner" || set["welcome_text"] != "Big welcome, {name}" || len(m["overrides"].([]any)) != 2 {
		t.Fatalf("after the restart %v", m)
	}
	if sch := s2.must("GET", "/v1/notices/schedule", "")["schedule"].([]any); len(sch) != 1 {
		t.Fatalf("schedule after the restart %v", sch)
	}
}

func waitPlayers906(t *testing.T, s *server906, n int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; {
		if m := s.must("GET", "/v1/players", ""); m["count"] == float64(n) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the list never came to %d", n)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// The server refuses to start with the API on a non-loopback address
// (unless allowed) or without a token file, before it loads anything.
func TestControl906RefusesToStart(t *testing.T) {
	dir := t.TempDir()
	tokens := filepath.Join(dir, "tokens")
	if err := os.WriteFile(tokens, []byte(token906+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ args, want string }{
		{"-control-addr 0.0.0.0:1 -control-token-file " + tokens, "is not a loopback address"},
		{"-control-addr :1 -control-token-file " + tokens, "is not a loopback address"},
		{"-control-addr 127.0.0.1:1", "-control-token-file is required"},
		{"-control-addr 127.0.0.1:1 -control-token-file " + filepath.Join(dir, "missing"), "token file"},
	} {
		s := runServer906(t, "-in-memory -addr "+freePort(t)+" "+c.args)
		select {
		case err := <-s.exited:
			ee, ok := err.(*exec.ExitError)
			if !ok || ee.ExitCode() != 2 || !strings.Contains(s.out.String(), c.want) {
				t.Errorf("%s: exit %v, log:\n%s", c.args, err, tail(s.out.String(), 10))
			}
		case <-time.After(60 * time.Second):
			t.Errorf("%s: the server started", c.args)
		}
	}
}
