package session

import (
	"context"
	"encoding/binary"
	"log/slog"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/gameworld"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/refdata"
	"github.com/TheOpenSRO/OpenSRO/server/internal/timedjob"
)

// Round 1150: the long re-use times are kept over a logout and a restart.
//
// READ: ItemCooldowns::Arm (s:0x64c320) and the skill arm (s:0x64c700) both
// store a timed job of category 6 for a delay above 299,999 ms, an item's with
// the code 100 and a skill's with 200; a shorter one lives in memory only. The
// time runs on while the character is out (the job holds the clock time of
// the use). At a world entry 0x3077 (s:0x64bae0, read by c:0x88e090) names
// the kept ones alone: {u8 n, n x {u32 item, u32 ms left}, u8 m, m x {u32
// skill, u32 ms left}}.

// keptCoolTime is the shortest re-use time that is kept.
const keptCoolTime = 300 * time.Second

// keptSkillSub marks a skill's row among the category-6 jobs (OURS: the
// original tells the two apart by the job's code).
const keptSkillSub = "skill"

// armItemCoolTime arms the item's COOLTIME after a use, and keeps a long one.
func armItemCoolTime(ctx context.Context, characterID int64, it *refdata.Item, now time.Time) {
	d := time.Duration(it.CooltimeMs) * time.Millisecond
	itemCooldowns.ArmItem(characterID, it.ID, it.CooltimeGroup, d, now)
	keepCoolTime(ctx, characterID, "", it.ID, it.CooltimeGroup, d, now)
}

// keepCoolTime stores one long re-use time; a shorter one is not stored.
func keepCoolTime(ctx context.Context, characterID int64, sub string, ref int64, group uint32, d time.Duration, now time.Time) {
	st := gameWorldDeps().Timed
	if st == nil || d < keptCoolTime {
		return
	}
	if err := st.Put(ctx, timedjob.Job{CharID: characterID, Type: TimedJobItemCoolTime, Sub: sub, Ref: ref, Key: int64(group),
		Start: now, End: now.Add(d)}); err != nil {
		slog.Warn("a long re-use time was not kept", "character_id", characterID, "ref", ref, "kind", sub, "err", err)
	}
}

// CoolTimeLeft is one entry of 0x3077.
type CoolTimeLeft struct {
	Ref    uint32
	LeftMs uint32
}

// EncodeCoolTimes is 0x3077's body. A count is one byte.
func EncodeCoolTimes(items, skills []CoolTimeLeft) []byte {
	var b []byte
	for _, list := range [][]CoolTimeLeft{items, skills} {
		list = list[:min(len(list), 255)]
		b = append(b, byte(len(list)))
		for _, e := range list {
			b = binary.LittleEndian.AppendUint32(b, e.Ref)
			b = binary.LittleEndian.AppendUint32(b, e.LeftMs)
		}
	}
	return b
}

// restoreCoolTimes re-arms the kept re-use times at a world entry, forgets
// the ones that have run out, and returns what is still running.
func restoreCoolTimes(ctx context.Context, characterID int64, now time.Time) (items, skills []CoolTimeLeft) {
	st := gameWorldDeps().Timed
	if st == nil {
		return nil, nil
	}
	jobs, err := st.List(ctx, characterID)
	if err != nil {
		slog.Warn("the kept re-use times were not read", "character_id", characterID, "err", err)
		return nil, nil
	}
	// Round 872: the kept rows are the truth for the holes' group. The
	// tracker is process-wide and outlives a logout, so a row taken away
	// while the character was out (the Forgotten World timer reset, or an
	// operator's hand) must not leave the old timer in memory: the group
	// is cleared first and armed again from the rows alone.
	itemCooldowns.ClearGroup(characterID, gameworld.HoleCoolGroup, now)
	for _, j := range jobs {
		if j.Type != TimedJobItemCoolTime {
			continue
		}
		left := j.End.Sub(now)
		if left <= 0 {
			_ = st.Delete(ctx, characterID, j.Type, j.Sub, j.Ref)
			continue
		}
		e := CoolTimeLeft{Ref: uint32(j.Ref), LeftMs: uint32(left.Milliseconds())}
		if j.Sub == keptSkillSub {
			if j.Key != 0 {
				skillGroupCooldowns.Arm(characterID, uint32(j.Key), left, now)
			}
			skills = append(skills, e)
			continue
		}
		itemCooldowns.ArmItem(characterID, j.Ref, uint32(j.Key), left, now)
		items = append(items, e)
	}
	return items, skills
}

// sendKeptCoolTimes restores characterID's kept re-use times and tells its
// client, with the arrival. Nothing running, nothing sent (OURS: whether the
// original sends the two zero counts is not read).
func sendKeptCoolTimes(ctx context.Context, characterID int64, sess *gateway.Session, now time.Time) {
	if items, skills := restoreCoolTimes(ctx, characterID, now); len(items)+len(skills) > 0 {
		sendAfterArrival(characterID, sess, &proto.Packet{Opcode: proto.OpCoolTimeRestore, Data: EncodeCoolTimes(items, skills)}, true)
	}
}
