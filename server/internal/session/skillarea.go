package session

import (
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// One cast reserves ammunition and charges weapon wear once, regardless
// of how many defenders were selected. Compute all rolls before the debit.
type playerRoll struct {
	target    pvpTarget
	hits      []pvpHit
	imbueOnly bool
}
type areaRoll struct {
	monsters []targetOutcome
	players  []playerRoll
}

func (c *castContext) rollArea(first areaTarget, basic bool) (areaRoll, error) {
	var a areaRoll
	for i, t := range c.attackArea(first, basic) {
		if t.opponent != nil {
			hits, err := c.strikePlayer(*t.opponent, t.skillTarget)
			if err != nil {
				return areaRoll{}, err
			}
			a.players = append(a.players, playerRoll{*t.opponent, hits, t.Role == 1})
		} else {
			o, err := c.strike(t.skillTarget)
			if err != nil {
				return areaRoll{}, err
			}
			if o.ok {
				a.monsters = append(a.monsters, o)
			} else if i == 0 {
				return areaRoll{}, nil
			}
		}
	}
	return a, nil
}

// Revalidate every secondary before settlement. A change of identity,
// visibility, party or combat state cannot authorize an incidental hit.
func (c *castContext) landSecondary(rolls []playerRoll, action *ActionBlock) (drained int) {
	for _, r := range rolls {
		t, ok := resolvePvPTarget(c.d.hub, c.attacker, r.target.kind, int64(r.target.uid))
		if !ok || !r.target.sameObject(t) || !c.areaEnemy(t) {
			continue
		}
		r.target = t
		o := c.landOpponent(r, true, action != nil)
		if o.dropped {
			continue
		}
		if isLifeDrain(c.row) {
			drained += o.total
		}
		if action != nil {
			appendPlayerHits(action, t, o, r.hits)
		}
	}
	return drained
}

func (c *castContext) landOpponent(r playerRoll, independent, skill bool) pvpOutcome {
	for i := range r.hits {
		r.hits[i].independent = independent
		r.hits[i].skillContact = skill && r.target.cos == nil
	}
	o := pvpApply(c.ctx, c.d, c.attacker, r.target, r.hits)
	if !o.dropped && !o.died && !o.blocked {
		if skill && !r.imbueOnly {
			playerStates(c.ctx, c.d, c.casterID, r.target, c.row)
		}
		if c.imbue != nil {
			playerStates(c.ctx, c.d, c.casterID, r.target, c.imbue.row)
		}
	}
	return o
}

// Send monster updates after the action. The action arms the client's
// contact events and prevents a second hit reaction from the HP update.
type areaUpdates func() error

func (u areaUpdates) send() error {
	if u != nil {
		return u()
	}
	return nil
}

// A player-targeted attack can kill monsters. Use the same award and
// notification paths as a monster-targeted chain, with the primary's
// HP, death and cooldown kept separate from each secondary.
func (c *castContext) finishPlayerArea(sess *gateway.Session, a areaRoll, res *AttackResult, basic bool) (areaUpdates, error) {
	var action *ActionBlock
	if !basic {
		action = res.Action
	}
	drained := c.landSecondary(a.players[1:], action)
	if len(a.monsters) > 0 {
		res.Action.HitCount = max(res.Action.HitCount, uint8(c.terms.hits))
		c.apply(a.monsters, res.Action)
	}
	if isLifeDrain(c.row) {
		// Use only settled damage for the heal, including on blocked rows.
		drained += int(res.MonsterDamage) + drainedBy(a.monsters)
		if drained > 0 {
			if hp := healCharacter(c.ctx, c.d.hub, c.d.chars, c.d.eq, c.d.items, c.d.skills, c.d.mp, c.attacker, drained, 0); hp >= 0 {
				res.PlayerHP = int32(hp)
			}
		}
	}
	if len(a.monsters) == 0 {
		return nil, nil
	}
	levels, kills, err := payKills(c.ctx, c.d, c.casterID, a.monsters, res)
	if err != nil {
		return nil, err
	}
	return func() error {
		for _, lu := range levels {
			announceLevelUp(c.d.hub, c.casterID, lu, c.d.chars)
			if err := sess.Send(&proto.Packet{Opcode: OpLevelUp, Data: lu.Encode()}); err != nil {
				return err
			}
		}
		for _, k := range kills {
			if k.exp != nil {
				sendExpGainTo(sess, *k.exp)
			}
		}
		return announceOutcomes(c.ctx, c.d, sess, c.casterID, a.monsters, kills, false)
	}, nil
}

// The primary's relation and cast response are handled by the skill
// handler. A linked effect needs its own timer and token on each victim.
func (c *castContext) areaDebuff(t pvpTarget, linked bool) {
	if t.cos != nil && (linked || !c.row.Runs().Has("st")) {
		return
	}
	if linked {
		if pulsMs(c.row) <= 0 {
			return
		}
		l := buffLock(t.char)
		l.Lock()
		started := startBuffOnLocked(c.d.hub, c.row, c.casterID, t.char, c.now) == startDone
		l.Unlock()
		if !started {
			return
		}
	} else {
		if c.row.StatusParams == "" {
			return
		}
		effectOnPlayer(c.ctx, c.d, c.casterID, t, c.row)
	}
	pkBlow(c.ctx, c.d.hub, c.attacker, t.owner)
	markBattle(c.d.hub, c.casterID, c.now)
	markBattle(c.d.hub, t.owner.CharacterID, c.now)
}
