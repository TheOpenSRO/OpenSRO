package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/friend"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 895: letters and the whisper block list on the retail wire
// (letter.go, docs/protocol/friends.md 3.5 and 3.6).

func TestLetterWireLayouts(t *testing.T) {
	check := func(what string, got, want []byte) {
		t.Helper()
		if !bytes.Equal(got, want) {
			t.Errorf("%s: % x, want % x", what, got, want)
		}
	}
	// A synthetic date: 2031-02-03 04:05:06.
	at := time.Date(2031, 2, 3, 4, 5, 6, 0, time.Local)
	date := friend.PackLetterDate(at)
	if want := uint32(31 | 2<<6 | 3<<10 | 4<<15 | 5<<20 | 6<<26); date != want {
		t.Errorf("the packed date %#x, want %#x", date, want)
	}
	d := binary.LittleEndian.AppendUint32(nil, date)
	check("0xB30B", EncodeLetterList([]friend.Letter{{Sender: "Al", SenderRefObjID: 1907, Sent: at, Read: true}}),
		append(append([]byte{1, 1, 2, 0, 'A', 'l', 0x73, 0x07, 0, 0}, d...), 1))
	check("0xB308", EncodeLetterRead(3, "hi"), []byte{1, 3, 2, 0, 'h', 'i'})
	check("0x3B07 kind 8", EncodeNewLetter("Al", 1907, date), append([]byte{8, 2, 0, 'A', 'l', 0x73, 0x07, 0, 0}, d...))
	check("0xB30D ok", EncodeBlockResult(1, BlockOK, "Al"), []byte{1, 0, 2, 0, 'A', 'l'})
	check("0xB30D refused", EncodeBlockResult(2, BlockNoSuchUser, "Al"), []byte{2, 2})
	check("0x00E0", EncodeBlockList([]string{"Al", "Bo"}), []byte{2, 2, 0, 'A', 'l', 2, 0, 'B', 'o'})
}

// letterFixture is Aria and Bram in the world with the letter and chat
// handlers over store. The runtime goes in after both have entered and away
// after the test (the package's one global).
func letterFixture(t *testing.T, store *friend.MemStore, guilds guild.Store) *deadWorldFixture {
	t.Helper()
	var rt *messengerRuntime
	f := startDeadWorldFixtureWith(t, func(chars character.Store, hub *world.Hub) gateway.Handler {
		h := gateway.Chain(LetterHandler(chars, store, guilds, hub), ChatHandler(ChatDeps{Hub: hub}))
		rt = messengerRT.Swap(nil)
		return h
	})
	rt.now = func() time.Time { return time.Date(2031, 2, 3, 4, 5, 6, 0, time.Local) }
	messengerRT.Store(rt)
	t.Cleanup(func() { messengerRT.Store(nil) })
	return f
}

func letterSend(to, text string) []byte { return appendFriendStr(appendFriendStr(nil, to), text) }

// Aria writes to Bram, who is in the game: Aria hears {1}, Bram the kind-8
// push; Bram's list, read (status 1 after), delete, and the index codes.
func TestLetterSendReadDelete(t *testing.T) {
	store := friend.NewMemStore()
	f := letterFixture(t, store, nil)
	f.send(t, f.connA, OpLetterSend, letterSend("Bram", "hello there"))
	if got := nextOp(t, f.connA, f.rA, OpLetterSendResult).Data; !bytes.Equal(got, []byte{1}) {
		t.Fatalf("0xB309 % x, want {1}", got)
	}
	push := nextOp(t, f.connB, f.rB, OpMessengerPush).Data
	if push[0] != MessengerLetter || !bytes.Equal(push[1:7], appendFriendStr(nil, "Aria")) {
		t.Errorf("Bram's push % x: want kind 8 from Aria", push)
	}
	f.send(t, f.connB, OpLetterList, nil)
	list := nextOp(t, f.connB, f.rB, OpLetterListResult).Data
	if list[0] != 1 || list[1] != 1 || list[len(list)-1] != 0 {
		t.Errorf("0xB30B % x: want one unread letter", list)
	}
	f.send(t, f.connB, OpLetterRead, []byte{0})
	if got := nextOp(t, f.connB, f.rB, OpLetterReadResult).Data; !bytes.Equal(got, EncodeLetterRead(0, "hello there")) {
		t.Errorf("0xB308 % x", got)
	}
	f.send(t, f.connB, OpLetterList, nil)
	if list := nextOp(t, f.connB, f.rB, OpLetterListResult).Data; list[len(list)-1] != 1 {
		t.Errorf("after reading, status % x, want 1", list[len(list)-1])
	}
	f.send(t, f.connB, OpLetterRead, []byte{20})
	if got := nextOp(t, f.connB, f.rB, OpLetterReadResult).Data; !bytes.Equal(got, letterFail(LetterCodeBadIndex)) {
		t.Errorf("index 20: % x, want 0x6411", got)
	}
	f.send(t, f.connB, OpLetterDelete, []byte{1})
	if got := nextOp(t, f.connB, f.rB, OpLetterDeleteResult).Data; !bytes.Equal(got, letterFail(LetterCodeNoLetter)) {
		t.Errorf("an empty place: % x, want 0x6412", got)
	}
	f.send(t, f.connB, OpLetterDelete, []byte{0})
	if got := nextOp(t, f.connB, f.rB, OpLetterDeleteResult).Data; !bytes.Equal(got, []byte{1, 0}) {
		t.Errorf("0xB30A % x, want {1, 0}", got)
	}
	if box, _ := store.Letters(context.Background(), f.bram); len(box) != 0 {
		t.Errorf("Bram's box keeps %d letters", len(box))
	}
}

// The send's refusals in order, and a full box.
func TestLetterSendRefusals(t *testing.T) {
	store := friend.NewMemStore()
	f := letterFixture(t, store, nil)
	for _, c := range []struct {
		to, text string
		code     uint16
	}{
		{"Br'am", "x", letterCodeFail},
		{"Bram", `say "x"`, LetterCodeSendErr},
		{"", "x", letterCodeNoName},
		{"Bram", "", LetterCodeSendErr},
		{"Bram", strings.Repeat("a", friend.MaxLetterText+1), LetterCodeSendErr},
		{"Nobody", "x", LetterCodeUnknownUser},
	} {
		f.send(t, f.connA, OpLetterSend, letterSend(c.to, c.text))
		if got := nextOp(t, f.connA, f.rA, OpLetterSendResult).Data; !bytes.Equal(got, letterFail(c.code)) {
			t.Errorf("to %q: % x, want %#x", c.to, got, c.code)
		}
	}
	ctx := context.Background()
	for i := 0; i < friend.MaxLetters; i++ {
		if _, err := store.AddLetter(ctx, f.bram, friend.Letter{Sender: "X", Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	f.send(t, f.connA, OpLetterSend, letterSend("bram", "x")) // any case finds him
	if got := nextOp(t, f.connA, f.rA, OpLetterSendResult).Data; !bytes.Equal(got, letterFail(LetterCodeBoxFull)) {
		t.Errorf("a full box: % x, want 0x6414", got)
	}
	// Exactly 1000 bytes goes through, to oneself (nothing forbids it).
	f.send(t, f.connA, OpLetterSend, letterSend("Aria", strings.Repeat("a", friend.MaxLetterText)))
	if got := nextOp(t, f.connA, f.rA, OpLetterSendResult).Data; !bytes.Equal(got, []byte{1}) {
		t.Errorf("1000 bytes to oneself: % x, want {1}", got)
	}
}

// A guild letter: no guild 0x6416; level 2 is too low for kind 1 (0x6415);
// at level 3 only members are written to, and the names that fail come
// back with their codes.
func TestLetterMulti(t *testing.T) {
	store := friend.NewMemStore()
	guilds := guild.NewMemStore()
	f := letterFixture(t, store, guilds)
	multi := func(kind byte, names []string, text string) []byte {
		out := []byte{kind, byte(len(names))}
		for _, n := range names {
			out = appendFriendStr(out, n)
		}
		return appendFriendStr(out, text)
	}
	f.send(t, f.connA, OpLetterMulti, multi(1, []string{"Bram"}, "x"))
	if got := nextOp(t, f.connA, f.rA, OpLetterMultiResult).Data; !bytes.Equal(got, letterFail(LetterCodeNoGuild)) {
		t.Errorf("no guild: % x", got)
	}
	ctx := context.Background()
	g, err := guilds.Create(ctx, "Synthetic", f.aria, "Aria")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := guilds.Join(ctx, g.ID, f.bram, "Bram"); err != nil {
		t.Fatal(err)
	}
	f.send(t, f.connA, OpLetterMulti, multi(1, []string{"Bram"}, "x"))
	if got := nextOp(t, f.connA, f.rA, OpLetterMultiResult).Data; !bytes.Equal(got, letterFail(LetterCodeGuildLevel)) {
		t.Errorf("level 1: % x, want 0x6415", got)
	}
	if err := guilds.AddPoints(ctx, g.ID, f.aria, 50_000_000); err != nil {
		t.Fatal(err)
	}
	for g.Level < 3 {
		if g, err = guilds.LevelUp(ctx, f.aria, true, 1<<40, func(int64) error { return nil }); err != nil {
			t.Fatal("raising the guild's level:", err)
		}
	}
	f.send(t, f.connA, OpLetterMulti, multi(1, []string{"Bram", "Stranger"}, "x"))
	if got := nextOp(t, f.connA, f.rA, OpLetterMultiResult).Data; !bytes.Equal(got, []byte{1, 0}) {
		t.Errorf("kind 1 at level 3: % x, want {1, 0} (the stranger dropped)", got)
	}
	if box, _ := store.Letters(ctx, f.bram); len(box) != 1 {
		t.Errorf("Bram got %d letters, want 1", len(box))
	}
	f.send(t, f.connA, OpLetterMulti, multi(2, []string{"Bram"}, "x"))
	if got := nextOp(t, f.connA, f.rA, OpLetterMultiResult).Data; !bytes.Equal(got, letterFail(LetterCodeGuildLevel)) {
		t.Errorf("kind 2 at level 3: % x, want 0x6415", got)
	}
}

func blockReq(op byte, name string) []byte { return appendFriendStr([]byte{op}, name) }

// Bram blocks Aria: her whisper is dropped (she still hears her own
// result); the refusals; the unblock lets the next whisper through.
func TestWhisperBlock(t *testing.T) {
	store := friend.NewMemStore()
	f := letterFixture(t, store, nil)
	f.send(t, f.connB, OpWhisperBlock, blockReq(BlockOpAdd, "Aria"))
	if got := nextOp(t, f.connB, f.rB, OpWhisperBlockResult).Data; !bytes.Equal(got, EncodeBlockResult(1, BlockOK, "Aria")) {
		t.Fatalf("block: % x", got)
	}
	whisper := (&ChatSendRequest{Type: ChatWhisper, Index: 1, Target: "Bram", Message: "psst"}).Encode()
	f.send(t, f.connA, OpChatSend, whisper)
	if got := nextOp(t, f.connA, f.rA, OpChatResult); got == nil {
		t.Fatal("Aria heard no result")
	}
	noOp(t, f.connB, f.rB, OpChatUpdate)
	for _, c := range []struct {
		op     byte
		name   string
		result byte
	}{
		{BlockOpAdd, "aria", BlockNameExists},
		{BlockOpAdd, "Bram", BlockNoSuchUser},
		{BlockOpAdd, "Nobody", BlockNoSuchUser},
		{BlockOpAdd, "No'body", BlockOtherFailed},
		{BlockOpRemove, "Zed", BlockNoSuchUser},
	} {
		f.send(t, f.connB, OpWhisperBlock, blockReq(c.op, c.name))
		if got := nextOp(t, f.connB, f.rB, OpWhisperBlockResult).Data; !bytes.Equal(got, EncodeBlockResult(c.op, c.result, c.name)) {
			t.Errorf("op %d %q: % x, want result %d", c.op, c.name, got, c.result)
		}
	}
	f.send(t, f.connB, OpWhisperBlock, blockReq(BlockOpRemove, "Aria"))
	if got := nextOp(t, f.connB, f.rB, OpWhisperBlockResult).Data; !bytes.Equal(got, EncodeBlockResult(2, BlockOK, "Aria")) {
		t.Errorf("unblock: % x", got)
	}
	f.send(t, f.connA, OpChatSend, whisper)
	if got := nextOp(t, f.connB, f.rB, OpChatUpdate).Data; !bytes.Contains(got, []byte("psst")) {
		t.Errorf("after the unblock Bram hears % x", got)
	}
	// Twenty names fill the list: the next is result 3.
	ctx := context.Background()
	for i := 0; i < friend.MaxBlocked; i++ {
		if err := store.Block(ctx, f.bram, "Filler"+string(rune('A'+i))); err != nil {
			t.Fatal(err)
		}
	}
	f.send(t, f.connB, OpWhisperBlock, blockReq(BlockOpAdd, "Aria"))
	if got := nextOp(t, f.connB, f.rB, OpWhisperBlockResult).Data; !bytes.Equal(got, EncodeBlockResult(1, BlockListFull, "Aria")) {
		t.Errorf("a full list: % x, want result 3", got)
	}
}

// World entry: the block list (OURS 0x00E0) and the unread notice, kind 9,
// only with a letter unread.
func TestMessengerWorldEntry(t *testing.T) {
	store := friend.NewMemStore()
	f := letterFixture(t, store, nil)
	ctx := context.Background()
	ea, _ := f.hub.EntityByCharacterID(f.aria)
	aria, _ := f.chars.GetByID(ctx, f.aria)
	messengerAfterFriends(ctx, ea.Session, aria)
	noOp(t, f.connA, f.rA, OpMessengerPush)
	_ = store.Block(ctx, f.aria, "Bram")
	for i := 0; i < 2; i++ {
		_, _ = store.AddLetter(ctx, f.aria, friend.Letter{Sender: "Bram", Text: "x"})
	}
	messengerBeforeFriends(ctx, ea.Session, aria)
	if got := nextOp(t, f.connA, f.rA, OpBlockList).Data; !bytes.Equal(got, EncodeBlockList([]string{"Bram"})) {
		t.Errorf("0x00E0 % x", got)
	}
	messengerAfterFriends(ctx, ea.Session, aria)
	if got := nextOp(t, f.connA, f.rA, OpMessengerPush).Data; !bytes.Equal(got, []byte{MessengerUnread, 2}) {
		t.Errorf("kind 9 % x, want {9, 2}", got)
	}
}
