package session

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

func TestGuildLeaveBroadcastsNewLeader(t *testing.T) {
	ctx := context.Background()
	guilds := guild.NewMemStore()
	f := startDeadWorldFixtureWith(t, func(chars character.Store, hub *world.Hub) gateway.Handler {
		return testGuildHandler(t, chars, guilds, hub)
	})
	aria, err := f.chars.GetByID(ctx, f.aria)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	qualifyFounder(t, f.chars, aria)

	readResult := func(conn net.Conn, r *bufio.Reader, opcode uint16) *proto.Packet {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			p, err := proto.Read(r, nil, nil)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if p.Opcode == opcode {
				return p
			}
		}
	}

	f.send(t, f.connA, OpGuildCreate, (&GuildCreateRequest{CharacterName: "Aria", GuildName: "SilkLegion"}).Encode())
	p := readResult(f.connA, f.rA, OpGuildCreateResult)
	gr, err := DecodeGuildResult(p.Data)
	if err != nil || gr.Error != "" {
		t.Fatalf("create guild: err=%v result=%+v", err, gr)
	}
	f.send(t, f.connB, OpGuildJoin, (&GuildJoinRequest{CharacterName: "Bram", GuildID: gr.GuildID}).Encode())
	p = readResult(f.connB, f.rB, OpGuildJoinResult)
	if gr, err = DecodeGuildResult(p.Data); err != nil || gr.Error != "" {
		t.Fatalf("join guild: err=%v result=%+v", err, gr)
	}
	p = readResult(f.connA, f.rA, OpGuildInfoResult)
	joined, err := DecodeGuildResult(p.Data)
	if err != nil {
		t.Fatalf("decode join broadcast: %v", err)
	}
	if len(joined.Members) != 2 {
		t.Fatalf("Aria's roster after Bram joined: %+v, want 2 members", joined)
	}
	// Bram, the joiner, gets his own copy too (after his join result).
	p = readResult(f.connB, f.rB, OpGuildInfoResult)
	if g, err := DecodeGuildResult(p.Data); err != nil || len(g.Members) != 2 {
		t.Fatalf("Bram's roster after joining: %+v (err=%v), want 2 members", g, err)
	}

	f.send(t, f.connA, OpGuildLeave, (&CharacterNameRequest{Name: "Aria"}).Encode())
	p = readResult(f.connA, f.rA, OpGuildLeaveResult)
	if lr, err := DecodeGuildLeaveResult(p.Data); err != nil || !lr.OK {
		t.Fatalf("leave guild: err=%v result=%+v", err, lr)
	}
	p = readResult(f.connB, f.rB, OpGuildInfoResult)
	after, err := DecodeGuildResult(p.Data)
	if err != nil {
		t.Fatalf("decode guild info: %v", err)
	}
	if after.LeaderID != f.bram || len(after.Members) != 1 || after.Members[0].CharacterID != f.bram {
		t.Fatalf("Bram's roster after Aria left: %+v, want Bram as sole master", after)
	}
}
