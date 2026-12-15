package session

// Login notices (round 837, OURS; the user's request): a large notice shown
// to one account when it enters the world. OPENSRO_LOGIN_NOTICES lists them
// as "account=text;account=text" (account names match case-insensitively).
// The client draws it as a big centred banner (HudBigNotice).
//
//	S->C 0x00D8 {u16 len, text}   OURS, sent once per world entry

import (
	"strings"
	"sync/atomic"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/settings"
)

// OpBigNotice is the OURS big-notice message.
const OpBigNotice uint16 = 0x00D8

var loginNotices atomic.Pointer[map[string]string]

// SetLoginNotices installs the notices from OPENSRO_LOGIN_NOTICES' format.
func SetLoginNotices(spec string) int {
	m := ParseLoginNotices(spec)
	loginNotices.Store(&m)
	return len(m)
}

// ParseLoginNotices reads "account=text;account=text"; blank or malformed
// parts are skipped.
func ParseLoginNotices(spec string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(spec, ";") {
		name, text, ok := strings.Cut(part, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		text = strings.TrimSpace(text)
		if !ok || name == "" || text == "" {
			continue
		}
		out[name] = text
	}
	return out
}

// EncodeBigNotice is 0x00D8's body.
func EncodeBigNotice(text string) []byte {
	b := []byte(text)
	out := []byte{byte(len(b)), byte(len(b) >> 8)}
	return append(out, b...)
}

// loginNoticeAfterEnter greets the arriving character: the server's welcome
// (round 906, settings.WelcomeText), then its account's own notice, if it
// has one.
func loginNoticeAfterEnter(sess *gateway.Session, charName string) {
	sendWelcome(sess, charName)
	m := loginNotices.Load()
	if m == nil || len(*m) == 0 {
		return
	}
	name, ok := AuthenticatedUsername(sess)
	if !ok {
		return
	}
	if text, ok := (*m)[strings.ToLower(name)]; ok {
		sendToPeer(sess, &proto.Packet{Opcode: OpBigNotice, Data: EncodeBigNotice(text)})
	}
}

// sendWelcome sends the registry's welcome to one arriving character (round
// 906, OURS: the original's game server greets no one; its only login-time
// notice is the gateway's board, 0xA104, which OpenSRO answers empty).
// "notice" is chat type 7 to that character alone -- the line and the
// banner a GM notice makes (READ, docs/protocol/chat.md, "Notices") --
// "banner" the big notice above (0x00D8). {name} becomes the character's
// name. Read live, so a change through the control API greets the next
// arrival.
func sendWelcome(sess *gateway.Session, charName string) {
	s := settings.Get()
	if s.WelcomeText == "" {
		return
	}
	text := strings.ReplaceAll(s.WelcomeText, "{name}", charName)
	if s.WelcomeAs == settings.WelcomeAsBanner {
		sendToPeer(sess, &proto.Packet{Opcode: OpBigNotice, Data: EncodeBigNotice(text)})
		return
	}
	sendToPeer(sess, &proto.Packet{Opcode: OpChatUpdate, Data: (&ChatUpdate{Type: ChatNotice, Message: text}).Encode()})
}
