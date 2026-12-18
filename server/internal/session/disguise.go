package session

import (
	"context"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/equipment"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// READ s:0x515b30. The transform slot blocks Berserk even for msch 3
// (Illusion). The apply switch changes a PC's appearance only for 1 and
// 2. Illusion keeps the ordinary timed buff and its skill effects.
func transformActive(id int64) bool {
	for _, r := range buffBooks.Active(id) {
		if r.Transform >= 1 && r.Transform <= 4 {
			return true
		}
	}
	return false
}

func transformParams(row *refdata.Skill) (kind, limit int) {
	if row == nil || !row.HasParams() {
		return 0, 0
	}
	v, ok := row.Runs().Values("msch")
	if ok && len(v) >= 2 {
		return int(v[0]), int(v[1])
	}
	return 0, 0
}

// READ s:0x58cc70, s:0x58ded4: the copy checks the target's level,
// job suit and cape (0x4959d0). The caster must also be out of job mode
// and cape PvP. OURS: do not use another copy as the source.
func disguiseRefusal(ctx context.Context, caster int64, target world.Entity, limit int) string {
	if target.CharacterID <= 0 || target.CharacterID == caster || target.Held || target.Life != world.LifeAlive || target.Level > limit ||
		transformActive(target.CharacterID) || protectedNow(target.CharacterID, time.Now()) {
		return invalidTargetRefusal
	}
	// INFERRED vslot 335 tests privileged accounts (arrival_guard.md).
	if target.Session != nil {
		user, _ := AuthenticatedUsername(target.Session)
		if zoneSpotGM(user) {
			return invalidTargetRefusal
		}
	}
	for _, id := range []int64{caster, target.CharacterID} {
		if capeOf(id) != 0 || inJobMode(ctx, id) {
			return invalidTargetRefusal
		}
	}
	return ""
}

// READ s:0x4f0040: the target's visual is copied to the caster. OURS: use
// the existing snapshot codec without a name, position or character id.
// Copy only visible slots, including avatar keys (CharacterLook). Retain
// the result on the caster's buff so a new observer sees the same outfit
// even after the source has changed gear or left the world.
func disguiseSnapshot(ctx context.Context, chars character.Store, eq equipment.Store, id int64) (string, error) {
	c, err := chars.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	if c == nil {
		return "", character.ErrNotFound
	}
	ref, scale := modelOf(c)
	s := EntitySnapshot{HasModel: true, RefObjID: ref, Scale: scale, Gender: c.Gender}
	if eq != nil {
		worn, err := eq.Get(ctx, id)
		if err != nil {
			return "", err
		}
		for _, it := range worn {
			if it.Slot < 0 || it.Slot >= equipment.SlotJobSuit || it.ItemID <= 0 {
				continue
			}
			s.Equipped = append(s.Equipped, EquippedSnapshot{Slot: int(it.Slot), ItemID: displayRef(it.ItemID, it.Model), Plus: it.EffectivePlus()})
		}
	}
	const avatarKeyBase = 200
	for i, a := range avatarSpawnItems(ctx, id) {
		s.Equipped = append(s.Equipped, EquippedSnapshot{Slot: avatarKeyBase + i, ItemID: int64(a.ref), Plus: a.plus})
	}
	return string(s.EncodeEntered()), nil
}
