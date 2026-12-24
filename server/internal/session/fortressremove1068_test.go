package session

import (
	"bytes"
	"testing"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
)

func TestFortressRemove1068(t *testing.T) {
	z := startItemField(t, rankSkills{})
	SetFortressGuards(func(code string) *combat.MinionSpec {
		return &combat.MinionSpec{Species: combat.Species{Name: "Guard", CodeName: code}, MaxHP: 1000}
	}, func(string) *combat.MinionSpec { return nil })
	aria, bram := z.aria.CharacterID, z.bram.CharacterID
	z.want(t, "a guard", z.use(z.bram, z.theirs, tabletItem, z.point(z.bram)), 0)
	var id int64
	for id = range z.f.guards {
	}
	member := func(position uint8) *guild.Guild {
		return &guild.Guild{ID: z.theirs.ID, LeaderID: 1, Members: []guild.Member{{CharacterID: bram, SiegeAuthority: position}}}
	}
	z.want(t, "no guard", z.f.dismissFor(z.theirs, bram, id+1, 1), siege.ErrNotAGuard)
	z.want(t, "without a guild", z.f.dismissFor(nil, bram, id, 1), siege.ErrNotGuilds)
	z.want(t, "another guild's", z.f.dismissFor(z.ours, aria, id, 1), siege.ErrNotGuilds)
	z.want(t, "a deputy", z.f.dismissFor(member(siege.SiegeDeputy), bram, id, 1), siege.ErrDismissRank)
	z.want(t, "another fortress's", z.f.dismissFor(z.theirs, bram, id, 3), siege.ErrFailed)
	z.want(t, "the administrator", z.f.dismissFor(member(siege.SiegeBattleManager), bram, id, 1), 0)
	if _, there := z.monsters.Get(id); there || len(z.f.guards) != 0 {
		t.Error("the guard is still there")
	}

	wall := z.f.structs[2]
	take := func(what string, g *guild.Guild, character int64, uid uint32, fortress int64, want uint16) {
		t.Helper()
		got, code := z.f.takeDown(g, character, uid, fortress)
		z.want(t, what, code, want)
		if code == 0 && !bytes.Equal(got, []byte{siege.CmdTakeDown, 1, 3, 0, 0, 0}) {
			t.Errorf("%s: % x", what, got)
		}
	}
	take("one nobody built", z.theirs, bram, wall.uid, 1, siege.ErrNotBuilt)
	z.want(t, "a barricade", z.use(z.bram, z.theirs, wallItem, UseItemRequest{Option: UseOptionFortSite, Place: siege.Place{Fortress: 1, Zone: 3}}), 0)
	take("the heart", z.theirs, bram, z.f.structs[0].uid, 1, siege.ErrNotBuilt)
	take("another guild's", z.ours, aria, wall.uid, 1, siege.ErrNotGuilds)
	take("a member", member(0), bram, wall.uid, 1, siege.ErrTakeDownRank)
	take("another fortress's", z.theirs, bram, wall.uid, 3, siege.ErrFailed)
	take("the deputy", member(siege.SiegeDeputy), bram, wall.uid, 1, 0)
	if _, there := z.monsters.Get(int64(wall.uid)); there || !wall.gone {
		t.Error("the barricade still stands")
	}
}
