package friend

import (
	"context"
	"strings"
	"sync"
)

// The in-memory letters and block lists (round 895), beside MemStore's
// friendships. Kept in their own maps under their own lock.
type memMessenger struct {
	mu      sync.Mutex
	nextID  int64
	letters map[int64][]Letter // owner -> box, in arrival order
	blocked map[int64][]string // owner -> names, in add order
}

func (m *MemStore) msg() *memMessenger {
	m.msgOnce.Do(func() {
		m.messenger = &memMessenger{letters: map[int64][]Letter{}, blocked: map[int64][]string{}}
	})
	return m.messenger
}

// AddLetter implements LetterStore.
func (m *MemStore) AddLetter(_ context.Context, ownerID int64, l Letter) (int64, error) {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.letters[ownerID]) >= MaxLetters {
		return 0, ErrBoxFull
	}
	s.nextID++
	l.ID = s.nextID
	s.letters[ownerID] = append(s.letters[ownerID], l)
	return l.ID, nil
}

// Letters implements LetterStore.
func (m *MemStore) Letters(_ context.Context, ownerID int64) ([]Letter, error) {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Letter(nil), s.letters[ownerID]...), nil
}

// MarkRead implements LetterStore.
func (m *MemStore) MarkRead(_ context.Context, ownerID, id int64) error {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.letters[ownerID] {
		if s.letters[ownerID][i].ID == id {
			s.letters[ownerID][i].Read = true
			return nil
		}
	}
	return ErrNoLetter
}

// DeleteLetter implements LetterStore.
func (m *MemStore) DeleteLetter(_ context.Context, ownerID, id int64) error {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	box := s.letters[ownerID]
	for i := range box {
		if box[i].ID == id {
			s.letters[ownerID] = append(box[:i:i], box[i+1:]...)
			return nil
		}
	}
	return ErrNoLetter
}

// Blocked implements BlockStore.
func (m *MemStore) Blocked(_ context.Context, ownerID int64) ([]string, error) {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.blocked[ownerID]...), nil
}

// Block implements BlockStore.
func (m *MemStore) Block(_ context.Context, ownerID int64, name string) error {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.blocked[ownerID] {
		if strings.EqualFold(n, name) {
			return ErrAlreadyBlocked
		}
	}
	if len(s.blocked[ownerID]) >= MaxBlocked {
		return ErrBlockListFull
	}
	s.blocked[ownerID] = append(s.blocked[ownerID], name)
	return nil
}

// Unblock implements BlockStore.
func (m *MemStore) Unblock(_ context.Context, ownerID int64, name string) error {
	s := m.msg()
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.blocked[ownerID]
	for i, n := range list {
		if strings.EqualFold(n, name) {
			s.blocked[ownerID] = append(list[:i:i], list[i+1:]...)
			return nil
		}
	}
	return ErrNotBlocked
}
