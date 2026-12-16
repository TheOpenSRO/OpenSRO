package guild

import (
	"context"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
)

// MemberRenamer follows a character's rename (round 838, the name change
// scroll, OURS; round 950, the control API): a member row keeps the name it
// joined with (guild_members.character_name), which the member list shows.
// READ, `_RenameCharNameByID`: `UPDATE _GuildMember SET CharName = @NewName
// WHERE CharID = @charid`, inside the rename's transaction.
type MemberRenamer interface {
	// RenameMember sets characterID's member name; a character in no guild
	// is not an error. It joins the context's transaction (round 950).
	RenameMember(ctx context.Context, characterID int64, name string) error
}

// RenameMember implements MemberRenamer.
func (m *MemStore) RenameMember(ctx context.Context, characterID int64, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.ofChar[characterID]
	if !ok {
		return nil
	}
	g := m.byID[gid]
	if g == nil {
		return nil
	}
	for i := range g.Members {
		if g.Members[i].CharacterID == characterID {
			old := g.Members[i].Name
			g.Members[i].Name = name
			txn.OnRollback(ctx, func() {
				m.mu.Lock()
				defer m.mu.Unlock()
				if g := m.byID[gid]; g != nil {
					for j := range g.Members {
						if g.Members[j].CharacterID == characterID {
							g.Members[j].Name = old
						}
					}
				}
			})
		}
	}
	return nil
}

// RenameMember implements MemberRenamer.
func (s *SQLStore) RenameMember(ctx context.Context, characterID int64, name string) error {
	if _, err := txn.Conn(ctx, s.db).ExecContext(ctx, `UPDATE guild_members SET character_name = $1 WHERE character_id = $2`, name, characterID); err != nil {
		return fmt.Errorf("guild: renaming a member: %w", err)
	}
	return nil
}
