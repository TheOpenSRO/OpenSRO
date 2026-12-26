package session

import (
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/academy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/trade"
)

// One open question a player (round 1142). The invitations -- exchange,
// party, guild, war, union, academy, quest world, resurrection -- are all
// answered by the same 0x3080, which does not name what it answers. READ:
// the original makes every one of them through GObjPC::FUN_004ea0d0, which
// posts the player's one 0x3080 wait and fails while another stands
// (FUN_004e7310 -> FUN_0046f470); each maker then answers its own code
// (2: s:0x5be280, 0x5c84b0, 0x5df8b0, 0x47f620; 3: the union's 0x5c6550 and
// the war's 0x5c6b60; a resurrection and a quest world say nothing).

const (
	// codeNotAsked is the makers' 2.
	codeNotAsked uint16 = 2
	// codeGuildsNotAsked is the union's and the war's 3.
	codeGuildsNotAsked uint16 = 3
)

// askMu is held from questionOpen to the new question's entry, so two askers
// at once cannot both find the player free.
var askMu sync.Mutex

// questionOpen reports whether characterID has a question of any kind to
// answer. The caller holds askMu.
func questionOpen(characterID int64) bool {
	if box := partyDepsBox.Load(); box != nil && box.Parties != nil && box.Parties.Invited(characterID) {
		return true
	}
	if d := exchangeRT.Load(); d != nil && d.Trades != nil {
		asked := false
		d.Trades.Do(characterID, func(s *trade.Session, i int) { asked = i == 1 && s.State == trade.StateOpened })
		if asked {
			return true
		}
	}
	guildInvites.mu.Lock()
	_, open := guildInvites.m[characterID]
	guildInvites.mu.Unlock()
	if open {
		return true
	}
	warRequests.mu.Lock()
	_, open = warRequests.m[characterID]
	warRequests.mu.Unlock()
	if open {
		return true
	}
	unionRequests.mu.Lock()
	_, open = unionRequests.m[characterID]
	unionRequests.mu.Unlock()
	if open {
		return true
	}
	if rt := academyRT.Load(); rt != nil {
		rt.mu.Lock()
		_, open = rt.invites[characterID]
		rt.mu.Unlock()
		if open {
			return true
		}
	}
	now := time.Now()
	questWorlds.mu.Lock()
	q, open := questWorlds.invites[characterID]
	questWorlds.mu.Unlock()
	if open && now.Before(q.until) {
		return true
	}
	resurrectOffers.Lock()
	o, open := resurrectOffers.m[characterID]
	resurrectOffers.Unlock()
	return open && now.Before(o.expires)
}

// forgetQuestions drops what a leaving player was asked: its next entry
// answers nothing old. The askers hear the timeout at once (OURS; the party's
// and the exchange's end their own, the resurrection's goes with the skills).
func forgetQuestions(characterID int64) {
	if inv := takeGuildInvite(characterID); inv != nil {
		if d := guildOps.Load(); d != nil {
			d.failInvite(inv, guild.CodeInviteTimeout)
		}
	}
	if r := takeUnionRequest(characterID); r != nil {
		if d := unionDeps(); d != nil {
			failUnionRequest(d, r, guild.CodeInviteTimeout)
		}
	}
	if r := takeWarRequest(characterID); r != nil {
		if d := guildWarBox.Load(); d != nil {
			d.warTimedOut(r)
		}
	}
	if rt := academyRT.Load(); rt != nil {
		if inv := rt.takeInvite(characterID); inv != nil {
			rt.failInvite(inv, academy.ErrInviteTimeout)
		}
	}
	questWorlds.mu.Lock()
	delete(questWorlds.invites, characterID)
	questWorlds.mu.Unlock()
}
