package session

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/account"
)

type namesAsked struct{ names []string }

func (n *namesAsked) Authenticate(_ context.Context, name, _ string) (*account.Account, error) {
	n.names = append(n.names, name)
	return nil, account.ErrInvalidCredentials
}

// Round 1313: a name that decides about rights is refused with a hidden
// character in it, never quietly read as the name without it.
func TestHiddenCharactersInRightsAreRefused(t *testing.T) {
	const hidden = "ad\u200bmin"
	req, err := DecodeLoginRequest((&LoginRequest{Username: hidden, Password: "p\u200bw\xff"}).Encode())
	if err != nil || req.Username != hidden || req.Password != "p\u200bw\xff" {
		t.Fatalf("login = %+v, %v; want both as they were sent", req, err)
	}
	asked := &namesAsked{}
	svc := &LoginService{Accounts: asked}
	if out := svc.Login(context.Background(), LoginAttempt{Username: hidden, Password: "x", Remote: &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 1}}); out.Ack.OK {
		t.Fatal("let in")
	}
	for _, n := range asked.names {
		if n != "" {
			t.Errorf("the store was asked for %q", n)
		}
	}
	if _, err := DecodeRegisterRequest((&RegisterRequest{Username: hidden, Password: "x"}).Encode()); !errors.Is(err, errHiddenText) {
		t.Errorf("register: %v", err)
	}
	if _, err := DecodeRegisterRequest((&RegisterRequest{Username: "admin", Password: "x\u200b"}).Encode()); err != nil {
		t.Errorf("register: %v", err)
	}
	for _, r := range []GMCommandRequest{{Name: "a", Line: "/make\u200bitem 1"}, {Name: hidden, Line: "/x"}, {Name: "a", Line: "/x\x00"}} {
		if _, err := DecodeGMCommandRequest(r.Encode()); !errors.Is(err, errHiddenText) {
			t.Errorf("command %q: %v", r.Line, err)
		}
	}
	if r, err := DecodeGMCommandRequest((&GMCommandRequest{Name: "a", Line: "/notice 안녕 مرحبا"}).Encode()); err != nil || r.Line != "/notice 안녕 مرحبا" {
		t.Errorf("command: %+v, %v", r, err)
	}
}

func TestChatLinesAreCleanAndShort(t *testing.T) {
	r, err := DecodeChatSendRequest((&ChatSendRequest{Type: 1, Target: "Na\u200bme", Message: "hi\x00 \u202ethere\r\n\xff" + strings.Repeat("가", 9000)}).Encode())
	if err != nil {
		t.Fatal(err)
	}
	if want := "hi there  " + strings.Repeat("가", chatMaxRunes-10); r.Target != "Name" || r.Message != want {
		t.Errorf("target %q, line of %d bytes %.30q", r.Target, len(r.Message), r.Message)
	}
	g, err := DecodeChatGlobalRequest((&ChatGlobalRequest{Message: "\u2066مرحبا\n"}).Encode())
	if err != nil || g.Message != "مرحبا " {
		t.Errorf("global = %+v, %v", g, err)
	}
	if name, _, ok := stallReadString([]byte("\x04\x00a\xffb\x00")); !ok || name != "ab" {
		t.Errorf("stall text = %q", name)
	}
}

// A text longer than its length field can say does not shift the fields
// after it.
func TestEncodeStringsHoldsItsLength(t *testing.T) {
	f, err := decodeStrings(encodeStrings(strings.Repeat("가", 40000), "next"), 2)
	if err != nil || f[1] != "next" || len(f[0]) != 65535 {
		t.Fatalf("%d fields, %v", len(f), err)
	}
}
