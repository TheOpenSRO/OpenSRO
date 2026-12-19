package session

import (
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/cos"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/statuseffect"
)

// READ Combat_ApplyStatusEffects (0x5906c0) rejects vehicles (slot 0x34).
// The "st" block feeds slot 14 on the actual striker, including the
// defender's short-range response at 0x5a0b80. Do not stun its owner.
func stunPet(source int64, sourceLevel int, pet *cosObj, row *refdata.Skill, now time.Time) {
	if pet == nil || row == nil || row.StatusParams == "" {
		return
	}
	cosWorld.mu.Lock()
	eligible := pet.kind == cos.KindGrowth && !pet.dead && pet.rec.HP > 0 && cosWorld.byUID[pet.uid] == pet
	level := pet.row.Level
	cosWorld.mu.Unlock()
	if !eligible {
		return
	}
	for _, run := range statuseffect.ParseRuns(row.StatusParams) {
		if run.Code != "st" {
			continue
		}
		r, ok := statuseffect.Resolve(run, statuseffect.Target{Level: level, CasterLevel: sourceLevel}, statusFX.ms(now), statusRoller(source))
		if !ok {
			return
		}
		cosWorld.mu.Lock()
		if pet.dead || pet.rec.HP <= 0 || cosWorld.byUID[pet.uid] != pet {
			cosWorld.mu.Unlock()
			return
		}
		pet.stunUntil, pet.stunLevel = now.Add(time.Duration(r.DurationMs)*time.Millisecond), byte(r.Level)
		moving := pet.moving
		if moving {
			pet.pos, pet.moving = pet.at(now), false
		}
		cosWorld.mu.Unlock()
		if moving {
			sendCOSStop(pet)
		}
		sendPetStatus(pet, now)
		return
	}
}

// A late observer gets the same status after the pet's spawn as a
// player who watched the stun land. The COS runtime guards the timer.
func petStatus(o *cosObj, now time.Time) ObjectStatus {
	cosWorld.mu.Lock()
	defer cosWorld.mu.Unlock()
	msg := ObjectStatus{OwnerKind: OwnerCOS, OwnerID: int64(o.uid)}
	if !o.dead && o.stunUntil.After(now) {
		msg.Mask = statuseffect.MaskForSlot(statuseffect.SlotStun)
		msg.Levels = []byte{o.stunLevel}
	}
	return msg
}

func sendPetStatus(o *cosObj, now time.Time) {
	st := petStatus(o, now)
	sendAboutCOS(o, OpObjectStatus, st.Encode())
}
