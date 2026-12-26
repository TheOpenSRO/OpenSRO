package session

import (
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// OpChatShut {u8 seconds} shuts the client's chat box (READ, 0x302d; the
// client's c:0x872010 hands the byte to its own flood block).
const OpChatShut uint16 = 0x00CE

// The chat's flood limit (READ, round 1177: CGObjPC::vslot_398 0x4f0c20 and
// the counters' FUN_004ddae0). A plain line of anyone but a GM counts
// (GObjPC::FUN_004b1750 cases 1 and 3). The fourth within chatFastWindow of
// the first, or the sixth within chatSlowWindow, is dropped and the chat is
// shut for chatShutTime; each count starts afresh once its window was missed.
const (
	chatFastLines  = 4
	chatFastWindow = 4000 * time.Millisecond
	chatSlowLines  = 6
	chatSlowWindow = 10000 * time.Millisecond
	chatShutTime   = 10 * time.Second
)

const chatFloodKey = "chat_flood"

type chatVerdict int

const (
	chatPasses  chatVerdict = iota
	chatTooMany             // this line shut the chat
	chatIsShut              // said while it is shut
)

type chatFlood struct {
	until                time.Time
	fastFrom, slowFrom   time.Time
	fastCount, slowCount int
}

func (f *chatFlood) line(now time.Time) chatVerdict {
	if !now.After(f.until) {
		return chatIsShut
	}
	f.fastCount++
	f.slowCount++
	if f.fastCount == 1 {
		f.fastFrom = now
	}
	if f.slowCount == 1 {
		f.slowFrom = now
	}
	if f.fastCount == chatFastLines {
		if now.Sub(f.fastFrom) <= chatFastWindow {
			*f = chatFlood{until: now.Add(chatShutTime)}
			return chatTooMany
		}
		f.fastCount, f.fastFrom = 0, now
	}
	if f.slowCount >= chatSlowLines {
		if now.Sub(f.slowFrom) <= chatSlowWindow {
			*f = chatFlood{until: now.Add(chatShutTime)}
			return chatTooMany
		}
		f.slowCount, f.slowFrom = 0, now
	}
	return chatPasses
}

// countChatLine counts a plain line of sess's, and tells the client when it
// shut the chat. A connection's packets are handled one at a time.
func countChatLine(sess *gateway.Session, now time.Time) chatVerdict {
	v, _ := sess.Get(chatFloodKey)
	f, _ := v.(*chatFlood)
	if f == nil {
		f = &chatFlood{}
		sess.Set(chatFloodKey, f)
	}
	verdict := f.line(now)
	if verdict == chatTooMany {
		sess.Send(&proto.Packet{Opcode: OpChatShut, Data: []byte{byte(chatShutTime / time.Second)}})
	}
	return verdict
}
