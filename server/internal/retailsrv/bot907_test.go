package retailsrv

import (
	"context"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// Round 907: the bot hello is OpenSRO's own and never on the retail
// listener (the original client does not send it). Its gateway and its agent
// drop a 0x000C like any opcode they do not name: no answer, no error, and
// the session is not a bot.
func TestBot907NotOnRetailListener(t *testing.T) {
	c := &Config{}
	hello := &proto.Packet{Opcode: session.OpBotHello, Data: bot.EncodeHello(bot.Hello{Kind: bot.KindExternal, On: true})}
	for name, h := range map[string]gateway.Handler{"gateway": GatewayHandler(c), "agent": AgentHandler(c)} {
		sess := gateway.NewTestSession(1)
		sent := 0
		untap := sess.Tap(func(uint16, []byte) { sent++ })
		if err := h(context.Background(), sess, hello); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		untap()
		if sent != 0 || session.SessionBot(sess) != bot.KindNone {
			t.Errorf("%s: %d packet(s) sent, session bot %s", name, sent, session.SessionBot(sess))
		}
	}
}
