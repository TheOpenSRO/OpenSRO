package friend

import (
	"context"
	"fmt"
	"strings"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// Renamer follows a character's rename (round 838, the name change scroll,
// OURS; round 950, the control API): each friend's row keeps the name it was
// added with (friendships.friend_name), which the list shows and sorts by,
// and each letter the name it was sent under (letters.sender_name).
//
// READ, `_RenameCharNameByID`, inside the rename's transaction: `UPDATE
// _Friend SET FriendCharName = @NewName WHERE FriendCharID = @charid` and
// `UPDATE _Memo SET FromCharName = @NewName WHERE FromCharName = @old_name`
// (by the name: every letter the character sent, in any box). It leaves
// `_BlockedWhisperers` (OwnerID, TargetName) as it is.
type Renamer interface {
	// RenameFriend sets the name every friend list holds for characterID.
	// It joins the context's transaction (round 950).
	RenameFriend(ctx context.Context, characterID int64, name string) error
	// RenameLetterSender sets the sender of every letter sent as old (case
	// ignored, as the original's collation compares) to name, and answers
	// how many letters it changed. It joins the context's transaction.
	RenameLetterSender(ctx context.Context, old, name string) (int64, error)
}

// RenameFriend implements Renamer.
func (m *MemStore) RenameFriend(ctx context.Context, characterID int64, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	was := map[int64]string{}
	for owner, list := range m.friends {
		if old, ok := list[characterID]; ok {
			was[owner] = old
			list[characterID] = name
		}
	}
	if len(was) > 0 {
		txn.OnRollback(ctx, func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			for owner, old := range was {
				if list := m.friends[owner]; list != nil {
					if _, ok := list[characterID]; ok {
						list[characterID] = old
					}
				}
			}
		})
	}
	return nil
}

// RenameFriend implements Renamer.
func (s *SQLStore) RenameFriend(ctx context.Context, characterID int64, name string) error {
	if _, err := txn.Conn(ctx, s.db).ExecContext(ctx, `UPDATE friendships SET friend_name = $1 WHERE friend_id = $2`, name, characterID); err != nil {
		return fmt.Errorf("friend: renaming: %w", err)
	}
	return nil
}

// RenameLetterSender implements Renamer.
func (m *MemStore) RenameLetterSender(ctx context.Context, old, name string) (int64, error) {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	type at struct {
		owner int64
		id    int64
		was   string
	}
	var changed []at
	for owner, box := range s.letters {
		for i := range box {
			if strings.EqualFold(box[i].Sender, old) {
				changed = append(changed, at{owner, box[i].ID, box[i].Sender})
				box[i].Sender = name
			}
		}
	}
	if len(changed) > 0 {
		txn.OnRollback(ctx, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			for _, c := range changed {
				for i := range s.letters[c.owner] {
					if s.letters[c.owner][i].ID == c.id {
						s.letters[c.owner][i].Sender = c.was
					}
				}
			}
		})
	}
	return int64(len(changed)), nil
}

// RenameLetterSender implements Renamer.
func (s *SQLStore) RenameLetterSender(ctx context.Context, old, name string) (int64, error) {
	res, err := txn.Conn(ctx, s.db).ExecContext(ctx, `UPDATE letters SET sender_name = $1 WHERE LOWER(sender_name) = LOWER($2)`, name, old)
	if err != nil {
		return 0, fmt.Errorf("friend: renaming a letter sender: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
