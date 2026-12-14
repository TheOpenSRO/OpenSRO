package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// Round 897 (QA aids, open-world PvP; docs/protocol/pvp.md 10): a bot puts
// on and takes off the Free PvP cape (-cape), swings at a player (-pvp-attack,
// the attack request carries no Alt: the server judges a cape fight and a
// murder attack alike), and logs every PvP message as a "PVP" line.

var botPvP struct {
	capes       string
	attack      string
	attackAfter time.Duration
	attackFor   time.Duration
}

func init() {
	flag.StringVar(&botPvP.capes, "cape", "", "bot (round 897): Free PvP cape requests (0x7516) as \"cape@after[,cape@after...]\", after counted from entering the world; cape 0 off, 1 red, 2 gray, 3 blue, 4 white, 5 yellow (e.g. \"1@2s,0@60s\")")
	flag.StringVar(&botPvP.attack, "pvp-attack", "", "bot (round 897): swing at this player (OpAttack, target kind 3) every 3 s")
	flag.DurationVar(&botPvP.attackAfter, "pvp-attack-after", 15*time.Second, "bot (round 897): when -pvp-attack starts, after entering the world")
	flag.DurationVar(&botPvP.attackFor, "pvp-attack-for", time.Minute, "bot (round 897): how long -pvp-attack swings")
}

func pvpLog(b *bot, format string, args ...any) {
	fmt.Printf("%s [%s] PVP %s\n", time.Now().Format("15:04:05.000"), b.name, fmt.Sprintf(format, args...))
}

// notePvP logs the PvP messages.
func (b *bot) notePvP(op uint16, data []byte) {
	switch op {
	case session.OpStripStart, session.OpStripCancel:
		pvpLog(b, "%#04x % x", op, data)
	case session.OpFreePvPResult:
		if len(data) >= 6 && data[0] == 1 {
			pvpLog(b, "0xB516 cape of %d is now %d", binary.LittleEndian.Uint32(data[1:]), data[5])
		} else if len(data) >= 3 {
			pvpLog(b, "0xB516 refused %#04x", binary.LittleEndian.Uint16(data[1:]))
		}
	case session.OpStateChange:
		if s, ok := session.DecodeStateChange(data); ok && (s.Kind == session.StateKindPvP || s.Kind == session.StateKindBattle) {
			what := "pvp state"
			if s.Kind == session.StateKindBattle {
				what = "battle"
			}
			pvpLog(b, "0x30BF %s of %d = %d", what, s.ObjectID, s.Value)
		}
	case session.OpPKPenalty:
		if len(data) >= 4 {
			pvpLog(b, "0x30CD penalty %d", int32(binary.LittleEndian.Uint32(data)))
		}
	case session.OpPKDaily:
		if len(data) >= 1 {
			pvpLog(b, "0x30CE daily %d", data[0])
		}
	case session.OpPKTotal:
		if len(data) >= 2 {
			pvpLog(b, "0x30D3 total %d", int16(binary.LittleEndian.Uint16(data)))
		}
	case session.OpAttackResult:
		if botPvP.attack == "" {
			return
		}
		if r, err := session.DecodeAttackResult(data); err == nil && r.TargetType == session.PvPTargetCharacter {
			pvpLog(b, "attack result target %d error %q damage %d left %d died %v", r.MonsterID, r.Error, r.MonsterDamage, r.MonsterRemainingHP, r.MonsterDied)
		}
	}
}

// pvpSteps runs -cape and -pvp-attack.
func (b *bot) pvpSteps() {
	if botPvP.capes != "" {
		start := time.Now()
		var steps []struct {
			cape  byte
			after time.Duration
		}
		for _, s := range strings.Split(botPvP.capes, ",") {
			parts := strings.SplitN(strings.TrimSpace(s), "@", 2)
			c, err := strconv.Atoi(parts[0])
			if err != nil {
				pvpLog(b, "-cape: bad cape %q", s)
				return
			}
			var after time.Duration
			if len(parts) == 2 {
				if after, err = time.ParseDuration(parts[1]); err != nil {
					pvpLog(b, "-cape: bad time %q", s)
					return
				}
			}
			steps = append(steps, struct {
				cape  byte
				after time.Duration
			}{byte(c), after})
		}
		go func() {
			for _, s := range steps {
				time.Sleep(time.Until(start.Add(s.after)))
				pvpLog(b, "-> 0x7516 {%d}", s.cape)
				_ = b.send(session.OpFreePvP, []byte{s.cape})
			}
		}()
	}
	if botPvP.attack != "" {
		go func() {
			time.Sleep(botPvP.attackAfter)
			var target int64
			for i := 0; i < 600 && target == 0; i++ {
				if id, ok := b.idOf(botPvP.attack); ok {
					target = id
					break
				}
				time.Sleep(time.Second)
			}
			if target == 0 {
				pvpLog(b, "%s never came into view", botPvP.attack)
				return
			}
			pvpLog(b, "attacking %s (id %d) for %v", botPvP.attack, target, botPvP.attackFor)
			end := time.Now().Add(botPvP.attackFor)
			for time.Now().Before(end) {
				_ = b.send(session.OpAttack, (&session.AttackRequest{CharacterName: b.name, TargetMonsterID: target,
					TargetKind: session.PvPTargetCharacter}).Encode())
				time.Sleep(3 * time.Second)
			}
		}()
	}
}
