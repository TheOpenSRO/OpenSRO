package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/jobs"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// Two clients on opposed jobs. A synthetic attack reaches the handler via
// OpUseSkill. The attacker and victim must get the same landing, despite
// the victim's extra exp field. A down attack can follow a knockdown.
func TestPvPKnocks(t *testing.T) {
	for _, down := range []bool{true, false} {
		name := "back"
		if down {
			name = "down"
		}
		t.Run(name, func(t *testing.T) {
			forceKnock(t, 100)
			ctx := context.Background()
			row := r785Rows()[r785Knock]
			da := r785Rows()[r785Knock]
			da.ID, da.GroupID = 985030, 985030
			att := run("att", 5, 100, 10, 10, 100)
			da.ParamWords = words(0, att, run("da", 150))
			kind, dist, hold := byte(HitKindKnockback), 25., uint32(2000)
			if down {
				row.ParamWords = words(0, att, run("ko", 40, 50), run("kb", 100, 25))
				row.ActionDurationMs = 900
				kind, dist, hold = HitKindKnockdown, 20, 4400
			}
			w := startFriendWorld(t, row, da)
			for _, id := range []int64{w.aria.id, w.bram.id} {
				if err := w.chars.SetLeveling(ctx, id, 50, 0, 0, 60, 60); err != nil {
					t.Fatal(err)
				}
				w.hub.SetLevel(id, 50)
				if err := w.chars.ResetHP(ctx, id); err != nil {
					t.Fatal(err)
				}
				forgetPlayerKnock(id)
			}
			jobStates.Store(w.aria.id, jobs.StateThief)
			jobStates.Store(w.bram.id, jobs.StateTrader)
			t.Cleanup(func() {
				jobStates.Delete(w.aria.id)
				jobStates.Delete(w.bram.id)
				pvpKeepUp.cancel(w.aria.id)
				forgetPlayerKnock(w.bram.id)
			})
			v, _ := w.hub.EntityByCharacterID(w.bram.id)
			a, _ := w.hub.EntityByCharacterID(w.aria.id)
			to := a.Pos
			to.X += 8
			if _, ok := w.hub.Relocate(v.Session, to, world.MoveRelocate, 0); !ok {
				t.Fatal("setup move failed")
			}
			cast := func(id int64) *AttackResult {
				return w.cast(t, &UseSkillRequest{SkillID: id, TargetMonsterID: w.bram.id, TargetType: TargetCharacter, HasTargetType: true})
			}
			if ar := cast(row.ID); ar.Error != "" || ar.MonsterDamage < 1 || ar.MonsterDied {
				t.Fatalf("cast %+v", ar)
			}
			both := w.aria.expect(t, OpPlayerStruck).Data
			own := w.bram.expect(t, OpPlayerStruck).Data
			if len(both) != 22+PlayerKnockSize+4 || len(own) != 30+PlayerKnockSize+4 || both[13]&8 == 0 || !bytes.Equal(both[:22], own[:22]) || !bytes.Equal(both[22:], own[30:]) {
				t.Fatalf("different pushes %x and %x", both, own)
			}
			if got := binary.LittleEndian.Uint32(both[22+PlayerKnockSize:]); got != hold {
				t.Fatalf("hold %d, want %d", got, hold)
			}
			to.X += dist
			landed, region, x, y, z := truncatedLanding(v.Zone, to)
			want := PlayerKnock{Kind: kind, Region: region, X: x, Y: y, Z: z}
			v, _ = w.hub.EntityByCharacterID(w.bram.id)
			if !bytes.Equal(both[22:22+PlayerKnockSize], want.appendTo(nil)) || v.Pos != landed {
				t.Fatalf("landing %x at %+v want %+v at %+v", both[22:], v.Pos, want, landed)
			}
			now := time.Now()
			if k, ok := playerKnockOf(v.CharacterID, now); !ok || k.down != down {
				t.Fatalf("wrong motion %+v", k)
			}
			if moved, _ := motions.movedUnrooted(v.CharacterID, now); moved == down {
				t.Fatalf("down=%t accepted walk=%t", down, moved)
			}
			if !down {
				return
			}
			if ar := cast(skSmashA1); ar.Error != invalidTargetRefusal {
				t.Fatalf("ordinary skill hit a downed player: %+v", ar)
			}
			if ar := cast(da.ID); ar.Error != "" || ar.MonsterDamage < 1 {
				t.Fatalf("down attack %+v", ar)
			}
			if len(w.bram.expect(t, OpPlayerStruck).Data) != 30 {
				t.Error("second knock while down")
			}
		})
	}
}
