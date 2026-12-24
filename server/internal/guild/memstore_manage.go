package guild

import "context"

// The MemStore's notice, permissions and hand-over (round 844, manage.go).

// SetNotice implements ManageStore.
func (m *MemStore) SetNotice(_ context.Context, guildID int64, title, body string) (*Guild, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.byID[guildID]
	if g == nil {
		return nil, ErrGuildNotFound
	}
	g.NoticeTitle, g.NoticeBody = title, body
	return m.copy(g), nil
}

// SetPermissions implements ManageStore.
func (m *MemStore) SetPermissions(_ context.Context, guildID int64, changes []PermissionChange) (*Guild, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.byID[guildID]
	if g == nil {
		return nil, ErrGuildNotFound
	}
	at := make([]*Member, len(changes))
	for i, c := range changes {
		var err error
		if at[i], err = ordinaryMember(g, c.CharacterID); err != nil {
			return nil, err
		}
	}
	for i, c := range changes {
		at[i].Permission = c.Permission
	}
	return m.copy(g), nil
}

// SetSiegePositions implements ManageStore.
func (m *MemStore) SetSiegePositions(_ context.Context, guildID int64, changes []PositionChange) (*Guild, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.byID[guildID]
	if g == nil {
		return nil, ErrGuildNotFound
	}
	at := make([]*Member, len(changes))
	for i, c := range changes {
		var err error
		if at[i], err = ordinaryMember(g, c.CharacterID); err != nil {
			return nil, err
		}
	}
	for i, c := range changes {
		at[i].SiegeAuthority = c.Position
	}
	return m.copy(g), nil
}

// ordinaryMember is g's member id, who is not its master.
func ordinaryMember(g *Guild, id int64) (*Member, error) {
	for i := range g.Members {
		if m := &g.Members[i]; m.CharacterID == id {
			if m.Role == RoleLeader {
				return nil, ErrIsMaster
			}
			return m, nil
		}
	}
	return nil, ErrNotInGuild
}

// TransferMaster implements ManageStore.
func (m *MemStore) TransferMaster(_ context.Context, guildID, toID int64) (*Guild, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := m.byID[guildID]
	if g == nil {
		return nil, ErrGuildNotFound
	}
	to := -1
	for i := range g.Members {
		if g.Members[i].CharacterID == toID {
			to = i
		}
	}
	if to < 0 {
		return nil, ErrNotInGuild
	}
	if g.Members[to].Role == RoleLeader {
		return nil, ErrIsMaster
	}
	for i := range g.Members {
		if g.Members[i].Role == RoleLeader {
			g.Members[i].Role = RoleMember
			g.Members[i].Permission = MasterHandOverPermission
			g.Members[i].SiegeAuthority = SiegeNone
		}
	}
	g.Members[to].Role = RoleLeader
	g.Members[to].Permission = PermAll
	g.Members[to].SiegeAuthority = SiegeCommander
	g.LeaderID = toID
	return m.copy(g), nil
}
