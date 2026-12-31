package session

// Letters and the whisper block list (round 895): the messenger's other two
// parts on the retail wire, beside friend.go's friend list.
// docs/protocol/friends.md (sections 3.1, 3.5, 3.6) has the reading; the
// addresses are its, c: the client, gs: SR_GameServer.exe, sm:
// SR_ShardManager.exe. OpenSRO plays both processes.
//
// Letters (READ):
//
//	C->S 0x730B {}                         the list, on the letter pane's first show
//	S->C 0xB30B {1, u8 n, n x {str sender, u32 senderRefObjID, u32 date, u8 status}} | {2, u16 code}
//	C->S 0x7308 {u8 index}                 read
//	S->C 0xB308 {1, u8 index, str text} | {2, u16 code}
//	C->S 0x7309 {str to, str text}         send
//	S->C 0xB309 {1} | {2, u16 code}
//	C->S 0x730A {u8 index}                 delete
//	S->C 0xB30A {1, u8 index} | {2, u16 code}
//	C->S 0x730C {u8 kind, u8 n, n x str, str text}   a guild (1) or union (2) letter
//	S->C 0xB30C {1, u8 nFailed, nFailed x {str name, u16 code}} | {2, u16 code}
//	S->C 0x3B07 {8, str sender, u32 ref, u32 date}   a new letter, to a recipient in the game
//	S->C 0x3B07 {9, u8 unread}                      at world entry, when any letter is unread
//
// The whisper block list (READ):
//
//	C->S 0x730D {u8 op (1 block, 2 unblock), str name}
//	S->C 0xB30D {u8 op, u8 result[, str name when result is 0]}
//
// The list itself reaches the original client inside the character data,
// 0x3013 (`u8 n, n x str`, gs:0x4e3d86). OpenSRO has no 0x3013, so the same
// section goes out at world entry as OURS 0x00E0 {u8 n, n x str}.

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/friend"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/wiretext"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

const (
	OpLetterRead         uint16 = 0x7308
	OpLetterReadResult   uint16 = 0xB308
	OpLetterSend         uint16 = 0x7309
	OpLetterSendResult   uint16 = 0xB309
	OpLetterDelete       uint16 = 0x730A
	OpLetterDeleteResult uint16 = 0xB30A
	OpLetterList         uint16 = 0x730B
	OpLetterListResult   uint16 = 0xB30B
	OpLetterMulti        uint16 = 0x730C
	OpLetterMultiResult  uint16 = 0xB30C
	OpWhisperBlock       uint16 = 0x730D
	OpWhisperBlockResult uint16 = 0xB30D
	// OpBlockList is OURS: 0x3013's block list section, sent at world entry.
	OpBlockList uint16 = 0x00E0
)

// The pushes' letter kinds (gs:0x5d6cc0, gs:0x5d6c50; c:0x8866c0, c:0x886702).
const (
	MessengerLetter byte = 8
	MessengerUnread byte = 9
)

// The letter codes (the client's category 0x14, c:0x7bacf6; friends.md 4).
const (
	letterCodeFail        uint16 = 2
	letterCodeNoName      uint16 = 3
	LetterCodeUnknownUser uint16 = 0x640d // MLEAVEERR_USERNOTEXIST
	LetterCodeSendErr     uint16 = 0x6410 // LETTERERR_SENDERR
	LetterCodeBadIndex    uint16 = 0x6411
	LetterCodeNoLetter    uint16 = 0x6412
	LetterCodeBoxFull     uint16 = 0x6414 // LETTERERR_FULLLETTERBOX
	LetterCodeGuildLevel  uint16 = 0x6415
	LetterCodeNoGuild     uint16 = 0x6416
	letterCodeBadKind     uint16 = 5
)

// The multi-letter's kinds and the guild levels they need (gs:0x518330:
// kind 1 refuses level 2 or lower, kind 2 level 3 or lower).
const (
	MultiLetterGuild byte = 1
	MultiLetterUnion byte = 2
)

// The block request's ops and its results as the client reads them
// (gs:0x518ee9, c:0x89c3a0).
const (
	BlockOpAdd    byte = 1
	BlockOpRemove byte = 2

	BlockOK          byte = 0 // "Blocked whisper from [%s]." / "Removed whisper block from [%s]."
	BlockNameExists  byte = 1 // "Name already exists."
	BlockNoSuchUser  byte = 2 // "User does not exist."
	BlockListFull    byte = 3 // "Cannot register any more users to block list."
	BlockOtherFailed byte = 4
)

type messengerRuntime struct {
	chars   character.Store
	letters friend.LetterStore
	blocks  friend.BlockStore
	guilds  guild.Store
	hub     *world.Hub
	// now is the letters' clock (tests pin it).
	now func() time.Time
}

var messengerRT atomic.Pointer[messengerRuntime]

// LetterHandler serves the letter and block messages. friends must
// implement friend.LetterStore and friend.BlockStore (both of the friend
// package's stores do); without them the handler answers nothing.
func LetterHandler(chars character.Store, friends friend.Store, guilds guild.Store, hub *world.Hub) gateway.Handler {
	letters, _ := friends.(friend.LetterStore)
	blocks, _ := friends.(friend.BlockStore)
	rt := &messengerRuntime{chars: chars, letters: letters, blocks: blocks, guilds: guilds, hub: hub, now: time.Now}
	messengerRT.Store(rt)
	return func(ctx context.Context, sess *gateway.Session, p *proto.Packet) error {
		switch p.Opcode {
		case OpLetterList:
			rt.list(ctx, sess)
		case OpLetterRead:
			rt.read(ctx, sess, p.Data)
		case OpLetterSend:
			rt.send(ctx, sess, p.Data)
		case OpLetterDelete:
			rt.remove(ctx, sess, p.Data)
		case OpLetterMulti:
			rt.multi(ctx, sess, p.Data)
		case OpWhisperBlock:
			rt.block(ctx, sess, p.Data)
		}
		return nil
	}
}

// --- encoding ---------------------------------------------------------------

func letterFail(code uint16) []byte { return binary.LittleEndian.AppendUint16([]byte{2}, code) }

// EncodeLetterList is 0xB30B's success (gs:0x5d6bc0 + 0x5db310).
func EncodeLetterList(box []friend.Letter) []byte {
	out := []byte{1, byte(len(box))}
	for _, l := range box {
		out = appendFriendStr(out, l.Sender)
		out = binary.LittleEndian.AppendUint32(out, l.SenderRefObjID)
		out = binary.LittleEndian.AppendUint32(out, friend.PackLetterDate(l.Sent))
		status := byte(0)
		if l.Read {
			status = 1
		}
		out = append(out, status)
	}
	return out
}

// EncodeLetterRead is 0xB308's success (gs:0x5d7a34..0x5d7a6c).
func EncodeLetterRead(index byte, text string) []byte {
	return appendFriendStr([]byte{1, index}, text)
}

// EncodeNewLetter is 0x3B07 kind 8 (gs:0x5d6cc0).
func EncodeNewLetter(sender string, ref uint32, date uint32) []byte {
	out := appendFriendStr([]byte{MessengerLetter}, sender)
	out = binary.LittleEndian.AppendUint32(out, ref)
	return binary.LittleEndian.AppendUint32(out, date)
}

// EncodeBlockResult is 0xB30D: the name only with result 0
// (gs:CGObjPC::_AsyncQuerySucceeded 0x4e8bf6..0x4e8c39, gs:0x518f23).
func EncodeBlockResult(op, result byte, name string) []byte {
	out := []byte{op, result}
	if result == BlockOK {
		out = appendFriendStr(out, name)
	}
	return out
}

// EncodeBlockList is OURS 0x00E0, 0x3013's section: u8 n, n x str.
func EncodeBlockList(names []string) []byte {
	out := []byte{byte(len(names))}
	for _, n := range names {
		out = appendFriendStr(out, n)
	}
	return out
}

// letterStringOK is the string check the send and the block run on names
// and text (gs:0x7312f0, the SQL/abuse filter): OpenSRO tests the quotes
// only, as friend.go's ask does (OURS: the filter's word list is not used).
func letterStringOK(s string) bool { return !strings.ContainsAny(s, `'"`) }

// --- the list, read and delete ----------------------------------------------

func (rt *messengerRuntime) me(sess *gateway.Session) (world.Entity, bool) {
	if rt.letters == nil {
		return world.Entity{}, false
	}
	return rt.hub.For(sess).EntityBySession(sess.ID())
}

// list is 0x730B (gs:0x5180f0 -> 0x5d7820).
func (rt *messengerRuntime) list(ctx context.Context, sess *gateway.Session) {
	me, ok := rt.me(sess)
	if !ok {
		return
	}
	box, err := rt.letters.Letters(ctx, me.CharacterID)
	if err != nil {
		sendTo(sess, OpLetterListResult, letterFail(letterCodeFail))
		return
	}
	sendTo(sess, OpLetterListResult, EncodeLetterList(box))
}

// at is the letter at index in characterID's box with the read and delete
// handlers' codes: an index above 19 is 0x6411, an empty place 0x6412
// (gs:0x5d79c0 / 0x5d7a90).
func (rt *messengerRuntime) at(ctx context.Context, characterID int64, data []byte) (friend.Letter, byte, uint16) {
	if len(data) < 1 {
		return friend.Letter{}, 0, LetterCodeBadIndex
	}
	index := data[0]
	if int(index) >= friend.MaxLetters {
		return friend.Letter{}, index, LetterCodeBadIndex
	}
	box, err := rt.letters.Letters(ctx, characterID)
	if err != nil {
		return friend.Letter{}, index, letterCodeFail
	}
	if int(index) >= len(box) {
		return friend.Letter{}, index, LetterCodeNoLetter
	}
	return box[index], index, 0
}

// read is 0x7308: the letter marked read (gs:0x5d6f80), then its text.
func (rt *messengerRuntime) read(ctx context.Context, sess *gateway.Session, data []byte) {
	me, ok := rt.me(sess)
	if !ok {
		return
	}
	l, index, code := rt.at(ctx, me.CharacterID, data)
	if code != 0 {
		sendTo(sess, OpLetterReadResult, letterFail(code))
		return
	}
	if !l.Read {
		if err := rt.letters.MarkRead(ctx, me.CharacterID, l.ID); err != nil {
			slog.Warn("letter: marking read failed", "character_id", me.CharacterID, "letter", l.ID, "err", err)
		}
	}
	sendTo(sess, OpLetterReadResult, EncodeLetterRead(index, l.Text))
}

// remove is 0x730A (`_Memo_Delete`, gs:0x5d70a0): 2 when the delete fails.
func (rt *messengerRuntime) remove(ctx context.Context, sess *gateway.Session, data []byte) {
	me, ok := rt.me(sess)
	if !ok {
		return
	}
	l, index, code := rt.at(ctx, me.CharacterID, data)
	if code != 0 {
		sendTo(sess, OpLetterDeleteResult, letterFail(code))
		return
	}
	if err := rt.letters.DeleteLetter(ctx, me.CharacterID, l.ID); err != nil {
		sendTo(sess, OpLetterDeleteResult, letterFail(letterCodeFail))
		return
	}
	sendTo(sess, OpLetterDeleteResult, []byte{1, index})
}

// --- sending ----------------------------------------------------------------

// textCode is the text's checks shared by both sends (gs:0x5d7890 /
// 0x5d7900): the string check and 1..1000 letters, else 0x6410.
func textCode(text string) uint16 {
	if !letterStringOK(text) || text == "" || utf8.RuneCountInString(text) > friend.MaxLetterText {
		return LetterCodeSendErr
	}
	return 0
}

// deliver is `_Memo_Add` and its delivery (sm:0x446c00, sm:0x447d00): the
// recipient by name, online or not; -1 (no character) is 0x640d, -2 (a full
// box) 0x6414; a recipient in the game gets kind 8 at once, the others find
// the letter at their next login. Nothing stops a letter to oneself (READ).
func (rt *messengerRuntime) deliver(ctx context.Context, from world.Entity, fromRef uint32, to, text string) uint16 {
	owners, ok := rt.chars.(character.OwnerStore)
	if !ok {
		return letterCodeFail
	}
	target, err := owners.ByName(ctx, to)
	if err != nil || target == nil {
		if errors.Is(err, character.ErrNotFound) || target == nil {
			return LetterCodeUnknownUser
		}
		return letterCodeFail
	}
	text = wiretext.CutRunes(text, friend.MaxLetterText)
	l := friend.Letter{Sender: from.Name, SenderRefObjID: fromRef, Text: text, Sent: rt.now()}
	if _, err := rt.letters.AddLetter(ctx, target.ID, l); err != nil {
		if errors.Is(err, friend.ErrBoxFull) {
			return LetterCodeBoxFull
		}
		slog.Warn("letter: adding failed", "from", from.CharacterID, "to", target.ID, "err", err)
		return letterCodeFail
	}
	if e, ok := reachOf(rt.hub, target.ID); ok {
		sendTo(e.Session, OpMessengerPush, EncodeNewLetter(l.Sender, l.SenderRefObjID, friend.PackLetterDate(l.Sent)))
	}
	return 0
}

func (rt *messengerRuntime) refOf(ctx context.Context, characterID int64) uint32 {
	c, err := rt.chars.GetByID(ctx, characterID)
	if err != nil || c == nil {
		return 0
	}
	ref, _ := modelOf(c)
	return ref
}

// send is 0x7309 (gs:0x518120), its checks in order: a chat ban drops the
// request with 0x3405; the recipient failing the string check is {2, 2};
// the text failing it 0x6410; an empty recipient 3; the text's length
// 0x6410; then `_Memo_Add`. Success is {1} (UIIT_MSG_LETTER_SENDOK).
func (rt *messengerRuntime) send(ctx context.Context, sess *gateway.Session, data []byte) {
	me, ok := rt.me(sess)
	if !ok {
		return
	}
	to, rest, ok := readFriendStr(data)
	if !ok {
		return
	}
	text, _, ok := readFriendStr(rest)
	if !ok {
		return
	}
	if restricted(ctx, sess, RestrictChat, restrictedLetter, me.Name) {
		return
	}
	fail := func(code uint16) { sendTo(sess, OpLetterSendResult, letterFail(code)) }
	switch {
	case !letterStringOK(to):
		fail(letterCodeFail)
		return
	case !letterStringOK(text):
		fail(LetterCodeSendErr)
		return
	case to == "":
		fail(letterCodeNoName)
		return
	}
	if code := textCode(text); code != 0 {
		fail(code)
		return
	}
	if code := rt.deliver(ctx, me, rt.refOf(ctx, me.CharacterID), to, text); code != 0 {
		fail(code)
		return
	}
	sendTo(sess, OpLetterSendResult, []byte{1})
}

// multi is 0x730C (gs:0x518330): no guild 0x6416; kind 1 needs guild level
// 3 or more, kind 2 level 4 or more, else 0x6415; another kind 5. Kind 1
// keeps only the names that are members of the sender's guild
// (gs:0x5d0cf0); kind 2 keeps every name. Then the text's checks and one
// `_Memo_Add` per name; the reply lists the names that failed with their
// codes (sm:0x448180).
func (rt *messengerRuntime) multi(ctx context.Context, sess *gateway.Session, data []byte) {
	me, ok := rt.me(sess)
	if !ok || len(data) < 2 {
		return
	}
	kind, n := data[0], int(data[1])
	rest := data[2:]
	names := make([]string, 0, n)
	for i := 0; i < n; i++ {
		s, r, ok := readFriendStr(rest)
		if !ok {
			return
		}
		names, rest = append(names, s), r
	}
	text, _, ok := readFriendStr(rest)
	if !ok {
		return
	}
	if restricted(ctx, sess, RestrictChat, restrictedLetter, me.Name) {
		return
	}
	fail := func(code uint16) { sendTo(sess, OpLetterMultiResult, letterFail(code)) }
	var g *guild.Guild
	if rt.guilds != nil {
		g, _ = rt.guilds.GetByCharacter(ctx, me.CharacterID)
	}
	if g == nil {
		fail(LetterCodeNoGuild)
		return
	}
	switch kind {
	case MultiLetterGuild:
		if g.Level <= 2 {
			fail(LetterCodeGuildLevel)
			return
		}
		kept := names[:0]
		for _, name := range names {
			for _, m := range g.Members {
				if strings.EqualFold(m.Name, name) {
					kept = append(kept, name)
					break
				}
			}
		}
		names = kept
	case MultiLetterUnion:
		if g.Level <= 3 {
			fail(LetterCodeGuildLevel)
			return
		}
	default:
		fail(letterCodeBadKind)
		return
	}
	for _, name := range names {
		if name == "" || !letterStringOK(name) {
			fail(letterCodeNoName)
			return
		}
	}
	if code := textCode(text); code != 0 {
		fail(code)
		return
	}
	ref := rt.refOf(ctx, me.CharacterID)
	type failed struct {
		name string
		code uint16
	}
	var bad []failed
	for _, name := range names {
		if code := rt.deliver(ctx, me, ref, name, text); code != 0 {
			bad = append(bad, failed{name, code})
		}
	}
	out := []byte{1, byte(len(bad))}
	for _, f := range bad {
		out = binary.LittleEndian.AppendUint16(appendFriendStr(out, f.name), f.code)
	}
	sendTo(sess, OpLetterMultiResult, out)
}

// --- the whisper block list -------------------------------------------------

// block is 0x730D (gs:0x518db0): op 1 blocks (gs:GObjPC::0x4356f0), op 2
// unblocks (gs:0x435ae0). The block's checks in order: the name already
// listed (1), 20 names already (3), one's own name (2), the string check
// (4); then `_BlockedWhisperer_Add`. The unblock's: the name not listed (2),
// the string check (4).
func (rt *messengerRuntime) block(ctx context.Context, sess *gateway.Session, data []byte) {
	if rt.blocks == nil || len(data) < 1 {
		return
	}
	me, ok := rt.hub.For(sess).EntityBySession(sess.ID())
	if !ok {
		return
	}
	op := data[0]
	name, _, ok := readFriendStr(data[1:])
	if !ok {
		return
	}
	reply := func(result byte) { sendTo(sess, OpWhisperBlockResult, EncodeBlockResult(op, result, name)) }
	list, err := rt.blocks.Blocked(ctx, me.CharacterID)
	if err != nil {
		reply(BlockOtherFailed)
		return
	}
	listed := false
	for _, n := range list {
		listed = listed || strings.EqualFold(n, name)
	}
	switch op {
	case BlockOpAdd:
		switch {
		case listed:
			reply(BlockNameExists)
			return
		case len(list) >= friend.MaxBlocked:
			reply(BlockListFull)
			return
		case strings.EqualFold(name, me.Name):
			reply(BlockNoSuchUser)
			return
		case name == "" || !letterStringOK(name):
			reply(BlockOtherFailed)
			return
		}
		// `_BlockedWhisperer_Add`'s status 3 is sent as 2, "User does not
		// exist." (gs:0x435930): a name no character has (INFERRED from the
		// text; the procedure's body is not read).
		if owners, ok := rt.chars.(character.OwnerStore); ok {
			if c, err := owners.ByName(ctx, name); err != nil || c == nil {
				reply(BlockNoSuchUser)
				return
			}
		}
		if err := rt.blocks.Block(ctx, me.CharacterID, name); err != nil {
			switch {
			case errors.Is(err, friend.ErrAlreadyBlocked):
				reply(BlockNameExists)
			case errors.Is(err, friend.ErrBlockListFull):
				reply(BlockListFull)
			default:
				reply(BlockOtherFailed)
			}
			return
		}
		reply(BlockOK)
	case BlockOpRemove:
		if !listed {
			reply(BlockNoSuchUser)
			return
		}
		if !letterStringOK(name) {
			reply(BlockOtherFailed)
			return
		}
		if err := rt.blocks.Unblock(ctx, me.CharacterID, name); err != nil {
			if errors.Is(err, friend.ErrNotBlocked) {
				reply(BlockNoSuchUser)
			} else {
				reply(BlockOtherFailed)
			}
			return
		}
		reply(BlockOK)
	}
}

// whisperBlocked reports whether targetID has blocked whispers from
// senderName: the whisper path drops such a line before delivering it
// (gs:0x415212, 0x435db0 == 2 -> no 0x3026).
func whisperBlocked(ctx context.Context, targetID int64, senderName string) bool {
	rt := messengerRT.Load()
	if rt == nil || rt.blocks == nil {
		return false
	}
	list, err := rt.blocks.Blocked(ctx, targetID)
	if err != nil {
		return false
	}
	for _, n := range list {
		if strings.EqualFold(n, senderName) {
			return true
		}
	}
	return false
}

// --- world entry --------------------------------------------------------------

// messengerBeforeFriends sends the block list (0x3013's section, OURS
// 0x00E0), which the original carries in the character data ahead of the
// friend list.
func messengerBeforeFriends(ctx context.Context, sess *gateway.Session, owned *character.Character) {
	rt := messengerRT.Load()
	if rt == nil || rt.blocks == nil || owned == nil {
		return
	}
	list, err := rt.blocks.Blocked(ctx, owned.ID)
	if err != nil {
		slog.Warn("block: loading the list failed", "character_id", owned.ID, "err", err)
		return
	}
	sendTo(sess, OpBlockList, EncodeBlockList(list))
}

// messengerAfterFriends is the letters' load at world entry: kind 9 with the
// unread count, only when a letter is unread (gs:0x43e3e6 -> gs:0x5d6c50).
func messengerAfterFriends(ctx context.Context, sess *gateway.Session, owned *character.Character) {
	rt := messengerRT.Load()
	if rt == nil || rt.letters == nil || owned == nil {
		return
	}
	box, err := rt.letters.Letters(ctx, owned.ID)
	if err != nil {
		return
	}
	unread := 0
	for _, l := range box {
		if !l.Read {
			unread++
		}
	}
	if unread > 0 {
		sendTo(sess, OpMessengerPush, []byte{MessengerUnread, byte(unread)})
	}
}
