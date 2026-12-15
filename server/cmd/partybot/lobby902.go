package main

// The lobby timing run (round 902, OURS): how long a player waits between
// asking for the character list and seeing it, and between selecting a
// character and the world's answer, measured on the wire.
//
//	partybot -mode lobby -addr HOST:PORT -name ACCOUNT [-lists 5] [-chars A,B,C] [-start A]
//
// Logs in ACCOUNT (lower-cased; registered with partybot's password when it
// is new), creates each -chars character the account does not hold yet (the
// starting kit; needs the server's -chargen-csv), asks for the list (0x7007
// action 2) -lists times, then, with -start, starts that character (0x7001)
// and leaves. Prints each round trip; the server's own side is
// opensro_gateway_handler_seconds{group="lobby"} and
// opensro_db_queries_total{pool="refdata"}.

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

var (
	lobbyLists = flag.Int("lists", 5, "lobby (round 902): how many character lists to time")
	lobbyChars = flag.String("chars", "", "lobby: characters to create on the account first, comma-separated")
	lobbyStart = flag.String("start", "", "lobby: the character to start (0x7001) after the lists; empty: none")
)

// lobbyWait is how long the run waits for an answer: a slow list is what it
// measures, so readSync's 5 s would cut it short.
const lobbyWait = 2 * time.Minute

// readLong reads until op arrives, waiting up to lobbyWait.
func (b *bot) readLong(op uint16) (*proto.Packet, error) {
	deadline := time.Now().Add(lobbyWait)
	for {
		b.conn.SetReadDeadline(deadline)
		p, err := proto.Read(b.r, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("%s waiting for 0x%04x: %w", b.name, op, err)
		}
		if p.Opcode == op {
			return p, nil
		}
	}
}

func lobbyTiming(addr, name string, lists int, chars, start string) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	b := &bot{name: name, conn: conn, r: bufio.NewReader(conn), in: make(chan *proto.Packet, 256), other: make(chan *proto.Packet, 64), ground: make(chan *proto.Packet, 256), seen: map[string]int64{},
		quest: make(chan *proto.Packet, 4096), uidByRef: map[uint32]uint32{}, acad: make(chan *proto.Packet, 1024)}
	user := strings.ToLower(name)
	const pw = "partybot-pw"
	b.send(session.OpRegister, (&session.RegisterRequest{Username: user, Password: pw}).Encode())
	if _, err := b.readSync(session.OpRegisterResult); err != nil {
		return err
	}
	b.send(session.OpLogin, (&session.LoginRequest{Username: user, Password: pw}).Encode())
	p, err := b.readSync(session.OpLoginResult)
	if err != nil {
		return err
	}
	if lr, err := session.DecodeLoginResult(p.Data); err != nil || !lr.OK {
		return fmt.Errorf("%s: login refused: %+v %v", user, lr, err)
	}
	for _, c := range strings.Split(chars, ",") {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		kit := chinaKit
		kit.Name = c
		b.send(session.OpLobby, kit.Encode())
		p, err := b.readSync(session.OpLobbyResult)
		if err != nil {
			return err
		}
		r, err := session.DecodeLobbyResult(p.Data)
		if err != nil {
			return err
		}
		fmt.Printf("[%s] create %s: ok=%v code=0x%x\n", user, c, r.OK, r.Code)
	}
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	for i := 1; i <= lists; i++ {
		t0 := time.Now()
		b.send(session.OpLobby, (&session.LobbyRequest{Action: session.LobbyList}).Encode())
		p, err := b.readLong(session.OpLobbyResult)
		if err != nil {
			return err
		}
		d := time.Since(t0)
		r, err := session.DecodeLobbyResult(p.Data)
		if err != nil || !r.OK {
			return fmt.Errorf("list %d refused: %+v %v", i, r, err)
		}
		fmt.Printf("[%s] list %d: %d characters in %.1f ms\n", user, i, len(r.Characters), ms(d))
	}
	if start == "" {
		return nil
	}
	t0 := time.Now()
	b.send(session.OpStart, (&session.StartRequest{Name: start}).Encode())
	p, err = b.readLong(session.OpEnterWorldResult)
	if err != nil {
		return err
	}
	answered := time.Since(t0)
	er, err := session.DecodeEnterWorldResult(p.Data)
	if err != nil || !er.OK {
		return fmt.Errorf("start %s refused: %+v %v", start, er, err)
	}
	if _, err := b.readLong(session.OpSelfID); err != nil {
		return err
	}
	fmt.Printf("[%s] start %s: answered in %.1f ms, own id in %.1f ms\n", user, start, ms(answered), ms(time.Since(t0)))
	return nil
}
