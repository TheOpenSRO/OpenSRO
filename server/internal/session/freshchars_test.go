package session

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Every in-memory character store counts its ids from 1, while the package
// keeps what a character does by id: a test that ends without the leave
// (LeaveWorldOnDisconnect) hands it to the next test's character. So a new
// store's first characters start unknown here. A real id is one character's
// for good.
func init() {
	character.OnNewMemStore = func() {
		for id := int64(1); id <= 16; id++ {
			forgetCharacterForTest(id)
		}
		for id := int64(1); id <= 64; id++ {
			statusFX.forgetMonster(id) // a monster hub's ids start at 1 too
		}
		forgetActions()
	}
}

func forgetCharacterForTest(id int64) {
	if h, ok := world.Locate(id); ok {
		if e, ok := h.EntityByCharacterID(id); ok && e.Session != nil {
			h.Leave(e.Session)
		}
	}
	playerViews.Delete(id)
	cancelActions(id)
	motions.clear(id)
	forgetPlayerKnock(id)
	buffBooks.EndAll(id)
	buffBooks.SetGMSpeedFactor(id, 1)
	forgetWarpLanding(id)
	forgetArrival(id)
	forgetLandings(id)
	forgetCharacterSkillState(id)
	forgetQuestions(id)
	itemCooldowns.mu.Lock()
	delete(itemCooldowns.until, id)
	delete(itemCooldowns.perItem, id)
	delete(itemCooldowns.perItemKey, id)
	itemCooldowns.mu.Unlock()
	if box := partyDepsBox.Load(); box != nil && box.Parties != nil {
		box.Parties.TakeInvite(id)
	}
	forgetJobMode(id)
	forgetJobRecord(id)
	dropCape(id)
	pks.mu.Lock()
	delete(pks.m, id)
	pks.mu.Unlock()
	capeDeaths.Delete(id)
	guildPlates.Delete(id)
	eventTeams.Delete(id)
	stallDecoOverride.Delete(id)
	unstuckLast.Delete(id)
	lastDeathLoss.Delete(id)
	cosWorld.mu.Lock()
	for _, o := range cosWorld.byOwner[id] {
		delete(cosWorld.byUID, o.uid)
	}
	delete(cosWorld.byOwner, id)
	cosWorld.mu.Unlock()
	forgetRider(id)
	statusFX.forgetCharacterForTest(id)
	chanceMemory.Forget(id)
	forgetLeftPlayer(nil, id)
}
