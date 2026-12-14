package main

// Round 895 (QA aids): -messenger-timed plays the other player's side of a
// letter or whisper-block check at set times after the bot is in the world,
// on the retail wire (session/letter.go, session/chat.go):
//
//	5s=letter:Name:text   0x7309 {to, text}
//	8s=whisper:Name:text  a whisper (0x7025 type 2)
//	9s=block:Name         0x730D {1, name}; unblock:Name is {2, name}
//	10s=list              0x730B (the bot's own letters)
//	12s=learn:id          learns skill id (OpLearnSkill)
//	15s=cast:id:Name      casts skill id on the player Name (a resurrection
//	                      on a dead player sends that player 0x3080's offer)
//
// The answers (0xB309, 0xB30B, 0xB30D, 0x3B07 kinds 8 and 9, 0xB025, the
// learn's result and a cast's result) are logged as MESSENGER lines.

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

var botMessengerTimed string

// botWeapon is -bot-weapon.
var botWeapon int

// messengerCastAt is when the last cast step was sent: the attack result
// that follows within a few seconds is the cast's and is logged.
var messengerCastAt atomic.Int64

func messengerLog(b *bot, format string, args ...any) {
	fmt.Printf("%s [%s] MESSENGER %s\n", time.Now().Format("15:04:05.000"), b.name, fmt.Sprintf(format, args...))
}

func messengerStr(s string) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, uint16(len(s))), s...)
}

// timedMessenger starts -messenger-timed's steps.
func (b *bot) timedMessenger() {
	start := time.Now()
	for _, item := range strings.Split(botMessengerTimed, ";") {
		item = strings.TrimSpace(item)
		at, step, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		d, err := time.ParseDuration(strings.TrimSpace(at))
		if err != nil {
			messengerLog(b, "-messenger-timed: bad time %q", at)
			continue
		}
		kind, rest, _ := strings.Cut(strings.TrimSpace(step), ":")
		go func() {
			time.Sleep(time.Until(start.Add(d)))
			switch kind {
			case "letter":
				to, text, _ := strings.Cut(rest, ":")
				messengerLog(b, "sends a letter to %s: %q (0x7309)", to, text)
				_ = b.send(session.OpLetterSend, append(messengerStr(to), messengerStr(text)...))
			case "whisper":
				to, text, _ := strings.Cut(rest, ":")
				messengerLog(b, "whispers to %s: %q", to, text)
				_ = b.send(session.OpChatSend, (&session.ChatSendRequest{Type: session.ChatWhisper, Index: 1, Target: to, Message: text}).Encode())
			case "block", "unblock":
				op := byte(1)
				if kind == "unblock" {
					op = 2
				}
				messengerLog(b, "%s %s (0x730D {%d})", kind, rest, op)
				_ = b.send(session.OpWhisperBlock, append([]byte{op}, messengerStr(rest)...))
			case "learn":
				id, _ := strconv.ParseInt(rest, 10, 64)
				messengerLog(b, "learns skill %d", id)
				_ = b.send(session.OpLearnSkill, (&session.LearnSkillRequest{CharacterName: b.name, SkillID: id}).Encode())
			case "cast":
				sid, who, _ := strings.Cut(rest, ":")
				id, _ := strconv.ParseInt(sid, 10, 64)
				target, ok := b.idOf(who)
				if !ok {
					messengerLog(b, "cast %d: %s not seen", id, who)
					return
				}
				messengerLog(b, "casts skill %d on %s (character %d)", id, who, target)
				messengerCastAt.Store(time.Now().UnixMilli())
				_ = b.send(session.OpUseSkill, (&session.UseSkillRequest{CharacterName: b.name, SkillID: id,
					TargetMonsterID: target, TargetType: session.TargetCharacter, HasTargetType: true}).Encode())
			case "list":
				messengerLog(b, "asks for its letters (0x730B)")
				_ = b.send(session.OpLetterList, nil)
			default:
				messengerLog(b, "-messenger-timed: unknown step %q", step)
			}
		}()
	}
}

// noteMessenger logs the messenger's answers.
func (b *bot) noteMessenger(op uint16, data []byte) {
	switch op {
	case session.OpLetterSendResult, session.OpLetterListResult, session.OpWhisperBlockResult,
		session.OpLetterReadResult, session.OpLetterDeleteResult, session.OpBlockList:
		messengerLog(b, "%#04x % x", op, data)
	case session.OpLearnSkillResult:
		messengerLog(b, "learn result % x", data)
	case session.OpAttackResult:
		if time.Now().UnixMilli()-messengerCastAt.Load() < 3000 {
			messengerLog(b, "cast result % x", data)
		}
	case session.OpChatResult:
		messengerLog(b, "chat result % x", data)
	case session.OpMessengerPush:
		if len(data) > 0 && (data[0] == 8 || data[0] == 9) {
			messengerLog(b, "0x3B07 kind %d % x", data[0], data)
		}
	}
}
