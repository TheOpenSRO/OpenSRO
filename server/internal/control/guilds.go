package control

// Round 923 (OURS): the guild and union reads. docs/CONTROL_API.md, "Reads".
//
//	GET /v1/guilds?q=&limit=&offset=   search
//	GET /v1/guilds/{guild}             one guild (an id or a name): members, notice, union, storage gold
//	GET /v1/guilds/{guild}/storage     its storage's items and gold
//	GET /v1/unions                     every union
//	GET /v1/unions/{id}                one union

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guildstorage"
)

// GuildRow is one guild a search lists.
type GuildRow struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Level   int     `json:"level"`
	GP      int64   `json:"gp"`
	Members int     `json:"members"`
	Master  RefJSON `json:"master"`
	UnionID *int64  `json:"union_id"`
}

func (s *Server) guilds(c *call) error {
	r := s.reads()
	if r.Guilds == nil {
		return errUnavailable("the guild reads")
	}
	p, err := pageParams(c)
	if err != nil {
		return err
	}
	rows, total, err := r.Guilds.SearchGuilds(c.ctx, p.Q, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	out := make([]GuildRow, 0, len(rows))
	for _, g := range rows {
		gr := GuildRow{ID: g.ID, Name: g.Name, Level: g.Level, GP: g.GatheredSP, Members: g.Members,
			Master: RefJSON{ID: g.LeaderID, Name: g.LeaderName}}
		if g.UnionID != 0 {
			id := g.UnionID
			gr.UnionID = &id
		}
		out = append(out, gr)
	}
	s.readAudit(c, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"q": p.Q, "limit": p.Limit, "offset": p.Offset, "total": total,
		"count": len(out), "guilds": out})
	return nil
}

// findGuild is the guild a path's {guild} names: a whole number is an id,
// anything else a name (compared without case). A guild whose name is all
// digits is reached by its id.
func (s *Server) findGuild(c *call) (*guild.Guild, error) {
	r := s.reads()
	if r.Guilds == nil {
		return nil, errUnavailable("the guild reads")
	}
	if err := noParams(c); err != nil {
		return nil, err
	}
	key, err := pathName(c, "guild")
	if err != nil {
		return nil, err
	}
	var g *guild.Guild
	if id, perr := strconv.ParseInt(key, 10, 64); perr == nil {
		if id < 1 {
			return nil, errBad("guild: an id of 1 or more, or a name")
		}
		g, err = r.Guilds.Get(c.ctx, id)
	} else {
		g, err = r.Guilds.GuildByName(c.ctx, key)
	}
	if errors.Is(err, guild.ErrGuildNotFound) {
		return nil, errNotFound("no guild " + key)
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

// MemberJSON is one guild member.
type MemberJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Role is "master" or "member" (OpenSRO has no vice master).
	Role string `json:"role"`
	// Permissions is the member's permission mask (guild.Permission: 1
	// invite, 2 expel, 8 storage, 16 notice; the master holds every bit);
	// PermissionNames names its known bits.
	Permissions     uint32   `json:"permissions"`
	PermissionNames []string `json:"permission_names"`
	Nickname        string   `json:"nickname"`
	// Level is the character's (null when its row is gone).
	Level        *int  `json:"level"`
	GPDonated    int64 `json:"gp_donated"`
	Contribution int64 `json:"contribution"`
	WarKills     int64 `json:"war_kills"`
	WarDeaths    int64 `json:"war_deaths"`
	Online       bool  `json:"online"`
}

// UnionJSON is a union: its id, the leading guild and the member guilds
// by slot.
type UnionJSON struct {
	ID     int64            `json:"id"`
	Leader RefJSON          `json:"leader"`
	Guilds []UnionGuildJSON `json:"guilds"`
}

// UnionGuildJSON is one member guild and its slot.
type UnionGuildJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slot int    `json:"slot"`
}

// GuildJSON is GET /v1/guilds/{guild}'s answer.
type GuildJSON struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Level  int     `json:"level"`
	GP     int64   `json:"gp"`
	Master RefJSON `json:"master"`
	Notice struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"notice"`
	Union       *UnionJSON   `json:"union"`
	StorageGold *int64       `json:"storage_gold"`
	StorageSize int          `json:"storage_size"`
	Members     []MemberJSON `json:"members"`
}

var permissionNames = []struct {
	bit  guild.Permission
	name string
}{{guild.PermInvite, "invite"}, {guild.PermExpel, "expel"}, {guild.PermWarehouse, "storage"}, {guild.PermNotice, "notice"}}

func (s *Server) guildDetail(c *call) error {
	g, err := s.findGuild(c)
	if err != nil {
		return err
	}
	r := s.reads()
	out := GuildJSON{ID: g.ID, Name: g.Name, Level: g.Level, GP: g.GatheredSP, Master: RefJSON{ID: g.LeaderID},
		StorageSize: guildstorage.Capacity(g.Level), Members: []MemberJSON{}}
	out.Notice.Title, out.Notice.Body = g.NoticeTitle, g.NoticeBody
	on := s.online()
	for _, m := range g.Members {
		mj := MemberJSON{ID: m.CharacterID, Name: m.Name, Role: "member", Permissions: uint32(m.Permission), PermissionNames: []string{},
			Nickname: m.Nickname, GPDonated: m.GPDonation, Contribution: m.Contribution, WarKills: m.WarKill, WarDeaths: m.WarKilled,
			Online: on[m.CharacterID]}
		if m.Role == guild.RoleLeader || m.CharacterID == g.LeaderID {
			mj.Role = "master"
		}
		if m.CharacterID == g.LeaderID {
			out.Master.Name = m.Name
		}
		for _, p := range permissionNames {
			if m.Permission&p.bit != 0 {
				mj.PermissionNames = append(mj.PermissionNames, p.name)
			}
		}
		if lv, ok := s.live(m.CharacterID); ok && lv.Level > 0 {
			l := lv.Level
			mj.Level = &l
		} else if r.Characters != nil {
			if ch, err := r.Characters.GetByID(c.ctx, m.CharacterID); err == nil {
				l := ch.Level
				mj.Level = &l
			}
		}
		out.Members = append(out.Members, mj)
	}
	u, err := r.Guilds.UnionOf(c.ctx, g.ID)
	if err != nil {
		return err
	}
	if u != nil {
		if out.Union, err = s.unionView(c, u); err != nil {
			return err
		}
	}
	if r.GuildGold != nil {
		gold, err := r.GuildGold.Gold(c.ctx, g.ID)
		if err != nil {
			return err
		}
		out.StorageGold = &gold
	}
	s.readAudit(c, g.Name)
	writeJSON(c.w, http.StatusOK, out)
	return nil
}

// unionView names a union's guilds. The leader is slot 0's guild
// (guild.Union.LeaderGuildID; INFERRED there).
func (s *Server) unionView(c *call, u *guild.Union) (*UnionJSON, error) {
	r := s.reads()
	out := &UnionJSON{ID: u.ID, Leader: RefJSON{ID: u.LeaderGuildID()}}
	out.Guilds = []UnionGuildJSON{}

	for slot, gid := range u.Slots {
		if gid == 0 {
			continue
		}
		name := ""
		g, err := r.Guilds.Get(c.ctx, gid)
		switch {
		case errors.Is(err, guild.ErrGuildNotFound):
		case err != nil:
			return nil, err
		default:
			name = g.Name
		}
		if gid == out.Leader.ID {
			out.Leader.Name = name
		}
		out.Guilds = append(out.Guilds, UnionGuildJSON{ID: gid, Name: name, Slot: slot})

	}
	return out, nil
}

func (s *Server) guildStorage(c *call) error {
	r := s.reads()
	if r.GuildChest == nil {
		return errUnavailable("the guild storage reads")
	}
	g, err := s.findGuild(c)
	if err != nil {
		return err
	}
	out := StorageJSON{GuildID: g.ID, Guild: g.Name, Size: guildstorage.Capacity(g.Level)}
	if r.GuildGold != nil {
		if out.Gold, err = r.GuildGold.Gold(c.ctx, g.ID); err != nil {
			return err
		}
	}
	items, err := r.GuildChest.Peek(c.ctx, g.ID)
	if err != nil {
		return err
	}
	out.Items = s.itemView(c.ctx).slots(items)
	s.readAudit(c, g.Name)
	writeJSON(c.w, http.StatusOK, out)
	return nil
}

func (s *Server) unions(c *call) error {
	r := s.reads()
	if r.Guilds == nil {
		return errUnavailable("the union reads")
	}
	if err := noParams(c); err != nil {
		return err
	}
	us, err := r.Guilds.Unions(c.ctx)
	if err != nil {
		return err
	}
	out := make([]*UnionJSON, 0, len(us))
	for _, u := range us {
		v, err := s.unionView(c, u)
		if err != nil {
			return err
		}
		out = append(out, v)
	}
	s.readAudit(c, "")
	writeJSON(c.w, http.StatusOK, map[string]any{"count": len(out), "unions": out})
	return nil
}

func (s *Server) union(c *call) error {
	r := s.reads()
	if r.Guilds == nil {
		return errUnavailable("the union reads")
	}
	if err := noParams(c); err != nil {
		return err
	}
	id, err := strconv.ParseInt(c.r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return errBad("id: a union's id, 1 or more")
	}
	u, err := r.Guilds.UnionByID(c.ctx, id)
	if errors.Is(err, guild.ErrUnionNotFound) {
		return errNotFound("no union " + strconv.FormatInt(id, 10))
	}
	if err != nil {
		return err
	}
	v, err := s.unionView(c, u)
	if err != nil {
		return err
	}
	s.readAudit(c, strconv.FormatInt(id, 10))
	writeJSON(c.w, http.StatusOK, v)
	return nil
}
