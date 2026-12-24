package session

import (
	"context"
	"log/slog"

	"github.com/TheOpenSRO/OpenSRO/server/internal/charmsg"
	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/siege"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Round 1076: what a war's kills pay (docs/protocol/siege.md, "What a kill
// pays").

// questVictim is a structure's or a guard's key in the quests, whose players go
// by their character id.
func questVictim(id int64) int64 { return -id }

// questBlow books a blow at victim.
func questBlow(victim, by int64, damage int) {
	if f := fortressStanding.Load(); f != nil {
		f.quests.Blow(victim, by, damage)
	}
}

// guardKill counts a dead monster if it was a fortress's guard and the war is
// on; killer's blow was the last.
func guardKill(ctx context.Context, d combatDeps, killer int64, m combat.Monster, hits []combat.Hit) {
	f := fortressStanding.Load()
	if f == nil || killer == 0 || guardOf(m.ID) == nil || fortressPeriods()&siege.PeriodWar == 0 {
		return
	}
	for _, h := range hits {
		f.quests.Blow(questVictim(m.ID), h.AttackerID, h.Damage)
	}
	questKill(ctx, d, killer, questVictim(m.ID), siege.QuestGuard)
}

// questKill counts victim's death and pays for it. It goes to who did the most
// damage; one who has left counts, and the killer is paid (READ s:0x631050).
func questKill(ctx context.Context, d combatDeps, killer, victim int64, kind siege.QuestKind) {
	f := fortressStanding.Load()
	if f == nil || d.hub == nil {
		return
	}
	who, pays := f.quests.Kill(victim, kind)
	if len(pays) == 0 {
		return
	}
	e, ok := d.hub.EntityByCharacterID(who)
	if !ok {
		if e, ok = d.hub.EntityByCharacterID(killer); !ok {
			return
		}
	}
	var p *party.Party
	if d.parties != nil {
		p, _ = d.parties.Get(e.CharacterID)
	}
	to, level, share := []world.Entity{e}, e.Level, int64(1)
	if p != nil && len(p.Members) > 0 {
		to, level = nil, 0
		for _, m := range p.Members {
			o, here := d.hub.EntityByCharacterID(m.CharacterID)
			if !here {
				level += m.Level
				continue
			}
			level += o.Level
			if o.Zone == e.Zone && o.Life != world.LifeDead && groundDistance(o.Pos, e.Pos) <= fortressRankReach {
				to = append(to, o)
			}
		}
		// All members share, near or not (READ s:0x5bc340, 0x6311fc).
		level, share = level/len(p.Members), int64(len(p.Members))
	}
	for _, r := range pays {
		var exp int64
		if r.Type == siege.QuestPaysSkillExp {
			unit, _ := levelTable.ExpUnit(level)
			exp = unit * r.Value / share
		}
		for _, o := range to {
			switch r.Type {
			case siege.QuestPaysItem:
				f.questItem(ctx, o, r)
			case siege.QuestPaysSkillExp:
				f.questExp(ctx, o, exp)
			}
		}
	}
	slog.Info("fortress: a kill pays", "character_id", e.CharacterID, "kind", kind, "rewards", len(pays), "to", len(to))
}

func (f *fortressField) questItem(ctx context.Context, e world.Entity, r siege.QuestReward) {
	d := fortressPay.Load()
	if d == nil || d.Bag == nil {
		return
	}
	if err := d.Bag.AddItem(ctx, e.CharacterID, r.Item, int(max(r.Value, 1))); err != nil {
		slog.Info("fortress: a kill's reward found no room", "character_id", e.CharacterID, "item_id", r.Item, "err", err)
		sendStall(e.Session, siege.OpInfo, []byte{siege.InfoQuestLost})
		return
	}
	if slots, err := d.Bag.List(ctx, e.CharacterID); err == nil {
		sendToPeer(e.Session, bagListPacket(ctx, d.Bag, e.CharacterID, slots, d.Items))
	}
}

func (f *fortressField) questExp(ctx context.Context, e world.Entity, exp int64) {
	d := fortressPay.Load()
	if d == nil || d.Regen.Skills == nil || exp <= 0 {
		return
	}
	if _, _, err := d.Regen.Skills.AddSkillExp(ctx, e.CharacterID, exp); err != nil {
		slog.Warn("fortress: a kill's skill experience", "character_id", e.CharacterID, "err", err)
		return
	}
	sendExpGainTo(e.Session, charmsg.ExpGain{SkillExp: exp})
}
