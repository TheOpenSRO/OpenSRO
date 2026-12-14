package friend

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

type messengerStore interface {
	LetterStore
	BlockStore
}

// messengerContract is the letters' and block lists' rules, on either store
// (round 895).
func messengerContract(t *testing.T, s messengerStore) {
	t.Helper()
	ctx := context.Background()
	const owner = 7001
	at := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	var ids []int64
	for i := 0; i < MaxLetters; i++ {
		id, err := s.AddLetter(ctx, owner, Letter{Sender: fmt.Sprintf("S%d", i), SenderRefObjID: 1907, Text: "t", Sent: at})
		if err != nil {
			t.Fatalf("letter %d: %v", i, err)
		}
		ids = append(ids, id)
	}
	if _, err := s.AddLetter(ctx, owner, Letter{Sender: "X", Text: "t", Sent: at}); !errors.Is(err, ErrBoxFull) {
		t.Errorf("the 21st letter: %v, want ErrBoxFull", err)
	}
	box, err := s.Letters(ctx, owner)
	if err != nil || len(box) != MaxLetters || box[0].Sender != "S0" || box[19].Sender != "S19" || box[0].Read {
		t.Fatalf("the box: %d letters, err %v", len(box), err)
	}
	if box[0].SenderRefObjID != 1907 || !box[0].Sent.Equal(at) {
		t.Errorf("the first letter %+v", box[0])
	}
	if err := s.MarkRead(ctx, owner, ids[3]); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteLetter(ctx, owner, ids[0]); err != nil {
		t.Fatal(err)
	}
	box, _ = s.Letters(ctx, owner)
	if len(box) != MaxLetters-1 || box[0].Sender != "S1" || !box[2].Read {
		t.Errorf("after the delete: first %q, the read one at 2: %v", box[0].Sender, box[2].Read)
	}
	if err := s.DeleteLetter(ctx, owner, ids[0]); !errors.Is(err, ErrNoLetter) {
		t.Errorf("deleting again: %v", err)
	}
	if err := s.MarkRead(ctx, owner+1, ids[1]); !errors.Is(err, ErrNoLetter) {
		t.Errorf("another owner's letter: %v", err)
	}

	if err := s.Block(ctx, owner, "Zed"); err != nil {
		t.Fatal(err)
	}
	if err := s.Block(ctx, owner, "zed"); !errors.Is(err, ErrAlreadyBlocked) {
		t.Errorf("blocking again in another case: %v", err)
	}
	for i := 1; i < MaxBlocked; i++ {
		if err := s.Block(ctx, owner, fmt.Sprintf("N%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Block(ctx, owner, "Over"); !errors.Is(err, ErrBlockListFull) {
		t.Errorf("the 21st name: %v", err)
	}
	if err := s.Unblock(ctx, owner, "ZED"); err != nil {
		t.Errorf("unblock in another case: %v", err)
	}
	if err := s.Unblock(ctx, owner, "Zed"); !errors.Is(err, ErrNotBlocked) {
		t.Errorf("unblock again: %v", err)
	}
	list, _ := s.Blocked(ctx, owner)
	if len(list) != MaxBlocked-1 || list[0] != "N1" {
		t.Errorf("the list %v", list)
	}
}

func TestMemStoreMessengerContract(t *testing.T) { messengerContract(t, NewMemStore()) }

func TestSQLStoreMessengerContract(t *testing.T) { messengerContract(t, openTestSQLStore(t)) }
