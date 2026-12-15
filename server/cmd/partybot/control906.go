package main

// Round 906 (QA aid): what the control API does to a player, on the wire --
// the welcome and the notices (printed as chat type=7 lines), the big
// banner 0x00D8, a mute's 0x3405 and the chat results, and the connection's
// end after a kick.
//
//	-say "text"        send it as an all-chat line (0x7025 type 1) after
//	                   -say-after, -say-count times, -say-every apart
//	-control-watch     print the banner, the restriction, every chat result
//	                   and the connection's end

import (
	"encoding/binary"
	"flag"
	"fmt"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

var botControl struct {
	say      string
	sayAfter time.Duration
	sayCount int
	sayEvery time.Duration
	watch    bool
}

func init() {
	flag.StringVar(&botControl.say, "say", "", "bot (round 906): send this as an all-chat line (0x7025 type 1)")
	flag.DurationVar(&botControl.sayAfter, "say-after", 3*time.Second, "bot -say: the wait before the first line")
	flag.IntVar(&botControl.sayCount, "say-count", 1, "bot -say: how many lines")
	flag.DurationVar(&botControl.sayEvery, "say-every", 5*time.Second, "bot -say: the time between them")
	flag.BoolVar(&botControl.watch, "control-watch", false, "bot (round 906): print the banner 0x00D8, 0x3405, every chat result and the connection's end")
}

func controlLog(name, format string, args ...any) {
	fmt.Printf("%s [%s] CONTROL %s\n", time.Now().Format("15:04:05.000"), name, fmt.Sprintf(format, args...))
}

// controlSteps runs the round-906 steps once the bot is in the world.
func (b *bot) controlSteps() {
	c := &botControl
	if c.say == "" {
		return
	}
	go func() {
		time.Sleep(c.sayAfter)
		for i := 0; i < c.sayCount; i++ {
			if i > 0 {
				time.Sleep(c.sayEvery)
			}
			text := c.say
			if c.sayCount > 1 {
				text = fmt.Sprintf("%s #%d", c.say, i+1)
			}
			controlLog(b.name, "says %q (0x7025 type 1)", text)
			_ = b.send(session.OpChatSend, (&session.ChatSendRequest{Type: session.ChatAll, Index: byte(i + 1), Message: text}).Encode())
		}
	}()
}

// noteControl prints what -control-watch asks for.
func (b *bot) noteControl(op uint16, data []byte) {
	if !botControl.watch {
		return
	}
	switch op {
	case session.OpBigNotice:
		if len(data) >= 2 {
			if n := int(binary.LittleEndian.Uint16(data)); 2+n <= len(data) {
				controlLog(b.name, "banner 0x00D8 %q", string(data[2:2+n]))
			}
		}
	case session.OpRestriction:
		controlLog(b.name, "restriction 0x3405 % x", data)
	case session.OpChatResult:
		if r, err := session.DecodeChatResult(data); err == nil && r.Type != session.ChatGlobal {
			controlLog(b.name, "chat result type=%d ok=%v code %#04x", r.Type, r.OK, r.Code)
		}
	}
}

// controlEnded prints the connection's end (a kick, a ban).
func controlEnded(name string, err error) {
	if botControl.watch {
		controlLog(name, "connection ended: %v", err)
	}
}
