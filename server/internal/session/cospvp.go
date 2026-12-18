package session

import (
	"context"
	"encoding/binary"
	"fmt"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/combat"
	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// An attack pet in PvP (round 899; docs/protocol/pvp.md "Pets in PvP").
// READ:
//
//   - The client (c:0x8a5fd0) sends 0x70C5 {pet, 2, target} for each of its
//     own attack pets in attack mode (+0x163a8 == 1) with no target
//     (+0x163cc == 0) when its owner's offensive action begins (0x3000 /
//     0x3002). Nothing there limits the target to a monster.
//   - The server's who-may-hit-whom for a COS, s:0x528f40 (every COS vtable
//     but the captured one's s:0x529760 and vtable 0xaf40fc's s:0x4a66c0):
//     0x3006 without an owner (cos+0x1cd8); 0x3020 for body types 2 / 3 / 4
//     and the fortress's same-team case; otherwise the OWNER's own test,
//     s:0x5293a0 (CGObjPC::vslot_394, pvpRefusal here), against the target,
//     its refusal told as 0xB0C5 {2, 2, code}.
//
// So an attack pet joins its owner against any player-side target the owner
// may hit (an opposing cape, a murder, job PvP, a guild war) and is refused
// exactly where the owner would be (one team, a party member, a town, ...).
// It does not defend on its own: it takes the owner's target. Its blow
// counts against its owner (the battle state, the PK books, the death
// cause: s:0x4e6590 takes a COS killer's owner).
//
// OURS, disclosed: 0x70C5's fifth byte names the target's kind (3 a
// character, 4 a COS; OpAttack's kind), since OpenSRO's monster and
// character ids share one range; the refusal adds the pet's uid after the
// code (the original's body after the code is not read); the blow is the
// pet's skill damage (as on a monster, cosStrike) against the player's
// armour, mitigation, block and critical evasion (pvpStrike's defender
// side), not traced through the engine for a COS attacker.

// cosPvPSpot is a player-side target's place and body radius.
type cosPvPSpot struct {
	pos world.Position
	bc  int
	ok  bool
}

// characterSpot is character id's place in zone, alive.
func characterSpot(hub *world.Hub, id int64, zone string, now time.Time) cosPvPSpot {
	if hub == nil {
		return cosPvPSpot{}
	}
	e, ok := hub.EntityByCharacterID(id)
	if !ok || e.Zone != zone || e.Life != world.LifeAlive {
		return cosPvPSpot{}
	}
	pos := e.Pos
	if e.Move != nil {
		if p, _ := e.Move.At(now); p != (world.Position{}) {
			pos = p
		}
	}
	return cosPvPSpot{pos: pos, bc: combat.PlayerBCRadius, ok: true}
}

// cosSpotLocked is COS uid's place in zone, alive; w.mu held.
func (w *cosRuntime) cosSpotLocked(uid uint32, zone string, now time.Time) cosPvPSpot {
	t := w.byUID[uid]
	if t == nil || t.dead || t.zone != zone {
		return cosPvPSpot{}
	}
	return cosPvPSpot{pos: t.at(now), bc: t.row.BCRadius, ok: true}
}

// cosAttackFail is 0xB0C5 {2, 2, u16 code, u32 pet}.
func cosAttackFail(pet uint32, code uint16) []byte {
	out := binary.LittleEndian.AppendUint16([]byte{2, cos.CommandAttack}, code)
	return binary.LittleEndian.AppendUint32(out, pet)
}

// cosAttackPlayerSide is 0x70C5 attack at a character or a COS: s:0x528f40
// first, then the pet takes the target.
func cosAttackPlayerSide(sess *gateway.Session, hub *world.Hub, owner world.Entity, o *cosObj, kind byte, id int64) error {
	cosWorld.mu.Lock()
	k, dead := o.kind, o.dead
	cosWorld.mu.Unlock()
	if k != cos.KindGrowth || dead || hub == nil {
		return nil
	}
	d, _ := skillDeps()
	d.hub = hub
	ctx := context.Background()
	t, ok := resolvePvPTarget(d.hub, owner, kind, id)
	if !ok {
		return sess.Send(&proto.Packet{Opcode: cos.OpCOSCommandAck, Data: cosAttackFail(o.uid, jobs.ErrWrongTarget)})
	}
	if code := pvpRefusal(ctx, d, owner, t); code != 0 {
		slog.Info("cos: a pet's attack refused", "owner", owner.CharacterID, "cos", o.uid, "target_kind", kind,
			"target", id, "code", fmt.Sprintf("0x%x", code))
		return sess.Send(&proto.Packet{Opcode: cos.OpCOSCommandAck, Data: cosAttackFail(o.uid, code)})
	}
	cosWorld.mu.Lock()
	if !o.dead {
		o.target, o.targetKind, o.pick = id, kind, 0
	}
	cosWorld.mu.Unlock()
	return nil
}

// cosStrikePlayerSide is an attack pet's blow on a player-side target, the
// owner's test run again first (s:0x528f40 at each blow).
func cosStrikePlayerSide(ctx context.Context, cd combatDeps, o *cosObj, kind byte, id int64) {
	if cd.hub == nil {
		cd.hub = cosWorld.depsNow().hub
	}
	drop := func() {
		cosWorld.mu.Lock()
		if o.target == id && o.targetKind == kind {
			o.target, o.targetKind = 0, 0
		}
		cosWorld.mu.Unlock()
	}
	if cd.hub == nil || cd.chars == nil {
		drop()
		return
	}
	owner, ok := cd.hub.EntityByCharacterID(o.owner)
	if !ok {
		drop()
		return
	}
	t, ok := resolvePvPTarget(cd.hub, owner, kind, id)
	if !ok {
		drop()
		return
	}
	if code := pvpRefusal(ctx, cd, owner, t); code != 0 {
		drop()
		if owner.Session != nil {
			_ = owner.Session.Send(&proto.Packet{Opcode: cos.OpCOSCommandAck, Data: cosAttackFail(o.uid, code)})
		}
		return
	}
	h, err := cosBlowOnPlayerSide(ctx, cd, o, t)
	if err != nil {
		return
	}
	out := pvpApplyBy(ctx, cd, owner, o.uid, t, []pvpHit{h})
	if cosTrace {
		cosWorld.depsNow().logger.Info("cos: a pet struck a player-side target", "cos", o.uid, "kind", kind, "target", id,
			"damage", out.total, "hp", out.hp, "died", out.died)
	}
	if out.died {
		drop()
	}
}

// cosBlowOnPlayerSide resolves one blow of o on t.
func cosBlowOnPlayerSide(ctx context.Context, cd combatDeps, o *cosObj, t pvpTarget) (pvpHit, error) {
	cosWorld.mu.Lock()
	row, hgp, level := o.row, o.rec.HGP, o.rec.Level
	cosWorld.mu.Unlock()
	lo, hi := 1, 1
	var sk combat.MonsterSkill
	if s, ok := cosAttack(row); ok {
		lo, hi, sk = s.AttMin, s.AttMax, s
	}
	if hi < lo {
		hi = lo
	}
	base := rollDamage(lo, hi)
	if hgp < cos.HGPLow {
		base /= 2
	}
	at := combat.AttackType(sk.AttType)
	magical := sk.ID != 0 && at.IsMagical() && !at.IsPhysical()
	crit := 0
	if sk.ID == 0 || at.IsPhysical() {
		crit = critWithSkill(row.Critical(), sk.CritAdd, sk.CritPct)
	}
	var def, block, defLevel int
	var defPct, critEvade float64
	defID := t.char
	if t.cos != nil {
		cosWorld.mu.Lock()
		r := t.cos.row
		cosWorld.mu.Unlock()
		defLevel, def, defPct, block = r.Level, r.Defense(), float64(r.Level), r.Block()
		critEvade = monsterEvasion
		defID = int64(t.uid)
	} else {
		defLevel = t.owner.Level
		str, intel := 0, 0
		if c, err := cd.chars.GetByID(ctx, t.char); err == nil && c != nil {
			str, intel = c.TotalStr(), c.TotalInt()
		}
		var err error
		if magical {
			def, err = defenderMagArmor(ctx, t.char, intel, cd.eq, cd.items)
		} else {
			def, err = defenderArmor(ctx, t.char, str, cd.eq, cd.items)
		}
		if err != nil {
			return pvpHit{}, err
		}
		defPct = playerMitigationPercent(ctx, t.char, cd.eq, cd.items, magical)
		block = defenderBlock(ctx, t.char, cd.eq, cd.items, at)
		critEvade = playerEvadeCrit(ctx, t.char, cd.eq)
	}
	blow := resolveBlow(base, defPct, def, combat.EvadedChance(crit, critEvade), combat.EvadedChance(block, monsterEvasion),
		level, defLevel, int64(o.uid), defID)
	h := pvpHit{magical: magical, critical: blow.Critical, blocked: blow.Blocked}
	if !blow.Blocked {
		dmg := blow.Damage
		if t.cos == nil {
			dmg = applyPlayerTakenFrom(t.char, magical, dmg, 1, at)
		}
		if dmg < 1 {
			dmg = 1
		}
		h.damage = dmg
	}
	return h, nil
}
