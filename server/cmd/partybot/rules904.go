package main

// Round 904 (QA aid): the server's rules on the wire -- a global message
// from the bag's global chatting item, and the logout countdown -- with every
// answer printed (the service line 0x0138 that carries the rules' refusals,
// the chat result, 0xB005 / 0xB006 / 0x300A).
//
//	-global-chat "text"     send it as a global message (0x7025) with
//	                        -global-item's stack, -global-count times,
//	                        -global-every apart, after -rules-after
//	-logout 1|2             ask to leave (0x7005: 1 Exit, 2 Restart) after
//	                        -logout-after
//	-logout-cancel-after D  then cancel (0x7006) D after the request

import (
	"encoding/binary"
	"flag"
	"fmt"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

var botRules struct {
	after       time.Duration
	globalText  string
	globalItem  int64
	globalCount int
	globalEvery time.Duration
	logout      int
	logoutAfter time.Duration
	cancelAfter time.Duration
	sentAt      time.Time
}

func init() {
	flag.DurationVar(&botRules.after, "rules-after", 3*time.Second, "bot (round 904): the wait before -global-chat")
	flag.StringVar(&botRules.globalText, "global-chat", "", "bot (round 904): send this as a global message with -global-item's stack")
	flag.Int64Var(&botRules.globalItem, "global-item", 0, "bot -global-chat: the global chatting item's reference id")
	flag.IntVar(&botRules.globalCount, "global-count", 1, "bot -global-chat: how many messages")
	flag.DurationVar(&botRules.globalEvery, "global-every", 2*time.Second, "bot -global-chat: the time between them")
	flag.IntVar(&botRules.logout, "logout", 0, "bot (round 904): ask to leave, 0x7005 {mode} (1 Exit, 2 Restart)")
	flag.DurationVar(&botRules.logoutAfter, "logout-after", 5*time.Second, "bot -logout: the wait before the request")
	flag.DurationVar(&botRules.cancelAfter, "logout-cancel-after", 0, "bot -logout: cancel (0x7006) this long after the request; 0 never")
}

func rulesLog(b *bot, format string, args ...any) {
	fmt.Printf("%s [%s] RULES %s\n", time.Now().Format("15:04:05.000"), b.name, fmt.Sprintf(format, args...))
}

// rulesSteps runs the round-904 steps once the bot is in the world.
func (b *bot) rulesSteps() {
	r := &botRules
	if r.globalText != "" {
		go func() {
			time.Sleep(r.after)
			_ = b.send(session.OpInventoryList, (&session.CharacterNameRequest{Name: b.name}).Encode())
			time.Sleep(time.Second)
			for i := 0; i < r.globalCount; i++ {
				if i > 0 {
					time.Sleep(r.globalEvery)
				}
				bagSlots.Lock()
				slot, ok := bagSlots.byItem[r.globalItem]
				bagSlots.Unlock()
				if !ok {
					rulesLog(b, "has no item %d for the global message", r.globalItem)
					return
				}
				rulesLog(b, "global message %d from bag slot %d (0x7025)", i+1, slot)
				_ = b.send(session.OpChatGlobal, (&session.ChatGlobalRequest{InventorySlot: int32(slot), Message: r.globalText}).Encode())
				_ = b.send(session.OpInventoryList, (&session.CharacterNameRequest{Name: b.name}).Encode())
			}
		}()
	}
	if r.logout != 0 {
		go func() {
			time.Sleep(r.logoutAfter)
			r.sentAt = time.Now()
			rulesLog(b, "asks to leave, 0x7005 {%d}", r.logout)
			_ = b.send(proto.OpLogoutRequest, []byte{byte(r.logout)})
			if r.cancelAfter > 0 {
				time.Sleep(r.cancelAfter)
				rulesLog(b, "cancels, 0x7006")
				_ = b.send(session.OpLogoutCancel, nil)
			}
		}()
	}
}

// noteRules prints the answers the rules give.
func (b *bot) noteRules(op uint16, data []byte) {
	since := ""
	if !botRules.sentAt.IsZero() {
		since = fmt.Sprintf(" (%.3f s after 0x7005)", time.Since(botRules.sentAt).Seconds())
	}
	switch op {
	case session.OpServiceLine:
		if len(data) >= 2 {
			n := int(binary.LittleEndian.Uint16(data))
			if 2+n <= len(data) {
				rulesLog(b, "service line %q", string(data[2:2+n]))
			}
		}
	case session.OpChatResult:
		if r, err := session.DecodeChatResult(data); err == nil && r.Type == session.ChatGlobal {
			rulesLog(b, "global result ok=%v code %#04x", r.OK, r.Code)
		}
	case proto.OpLogoutResponse:
		rulesLog(b, "0xB005 % x%s", data, since)
	case session.OpLogoutCancelResponse:
		rulesLog(b, "0xB006 % x%s", data, since)
	case session.OpLogoutDone:
		rulesLog(b, "0x300A%s", since)
	case session.OpExchangeRequestResult:
		rulesLog(b, "0xB081 % x", data)
	case session.OpStallOpenResult:
		rulesLog(b, "0xB0B1 % x", data)
	}
}
