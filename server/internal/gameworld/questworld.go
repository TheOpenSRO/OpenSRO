package gameworld

import "time"

// A quest's own world (round 1037, docs/protocol/quests.md 7b): a layer one
// player or one party enters for a quest, with a script that runs while they
// are in it. READ from the quests' world handlers (OnUpdate, OnEnterWorld and
// OnDead of each quest in the game server); three shapes serve them all.
// Labels: READ, INFERRED, OURS, OPEN.

// The shapes of a quest world.
const (
	// QuestWorldTest: a captain and, every so often, a soldier; the player
	// passes by killing the captain or by living until the time is up.
	QuestWorldTest = "test"
	// QuestWorldGhost: a scene of safety, then a ghost, which counts only
	// when it is killed berserk.
	QuestWorldGhost = "ghost"
	// QuestWorldBoss: one boss or several in turn; each speaks before it
	// fights, and a gate opens where the last one fell.
	QuestWorldBoss = "boss"
	// QuestWorldScene: a scene, and the quest is done.
	QuestWorldScene = "scene"
	// QuestWorldEscort: a companion to bring to a place in half an hour, with
	// attackers on the way; a scene comes first or last.
	QuestWorldEscort = "escort"
)

// The scripts' times (READ s:0x8f1130, s:0x900510, s:0x8f6720, s:0x8f64f0,
// s:0x8a1940, s:0x8dc800).
const (
	QuestTestWait    = 10 * time.Second
	QuestHalfTime    = 5 * time.Minute
	QuestFailedStays = 15 * time.Second
	QuestGhostSafe   = 12 * time.Second
	QuestGhostStays  = 10 * time.Second
	QuestBossWait    = 30 * time.Second
	QuestBossStill   = 2 * time.Second
	QuestBossSays    = 5 * time.Second
	QuestBossGoes    = 10 * time.Second
	QuestBossAfter   = time.Minute
	// QuestEscortTime is told at ten and five minutes left (s:0x8e6e00).
	QuestEscortTime = 30 * time.Minute
	questEscortAdds = 2
	// QuestOnwardStays is how long a world stands after its players were sent
	// on to the next (OURS: an invitation's time).
	QuestOnwardStays = 30 * time.Second
)

// QuestLine is an escort's words and how long they stand.
type QuestLine struct {
	Key   string
	Stays time.Duration
}

// QuestStage is one boss of a QuestWorldBoss.
type QuestStage struct {
	Monster string
	Says    []string // before the fight
	Dies    string
	Wins    string // when the time is up or nobody is left
}

// QuestScript is a quest world's script.
type QuestScript struct {
	Shape string
	// Boss, Adds and AddEvery are the test's and the ghost's: AddEvery is
	// the time between two soldiers; with AddAfterDeath the next one comes
	// that long after the last one's death, never two at once.
	Boss, Add     string
	AddEvery      time.Duration
	AddAfterDeath bool
	Stages        []QuestStage
	// Fight is a boss world's time, from the first boss's fight to the end
	// of the last one's: 20 minutes for one boss, 30 for four in turn.
	Fight time.Duration
	// Scene is the scene's length, After the one's that ends an escort.
	Scene, After  time.Duration
	Escort, Hello string
	Lines         []QuestLine
	// Onward: the way leads into another world when this one is done.
	Onward bool
	// Notices: the fight's begin, ten and five minutes left, passed, failed.
	Begin, Ten, Five, Pass, Fail string
}

// QuestHost is what a script does to its world.
type QuestHost interface {
	// Spawn sets code in the world: at the script's place, or near a player
	// for a boss. Asleep: it stands still and cannot be hurt until Wake.
	Spawn(code string, asleep bool) (int64, bool)
	Wake(id int64)
	Alive(id int64) bool
	Remove(id int64)
	Say(id int64, key string)
	Notice(key string)
	// Clock shows the time the quest has left; 0 takes it away.
	Clock(left time.Duration)
	// Safe keeps everyone from harm; Hold keeps them where they are.
	Safe(d time.Duration)
	Hold(on bool)
	// Living counts the players in the world who are alive.
	Living() int
	// Passed gives the quest to everyone here who has it under way.
	Passed()
	// Escort sets the companion beside the player; EscortSays is its words;
	// There reports a player at the place.
	Escort(code string)
	EscortSays(key string)
	There() bool
	// Failed takes the quest from everyone here.
	Failed()
	// Onward sends everyone to the next world.
	Onward()
	// Gate opens the way out where the last boss fell.
	Gate()
	// End sends everyone back and closes the world.
	End(why string)
}

// QuestFight is a running script. It starts with the first player's arrival;
// its host calls Tick a few times a second.
type QuestFight struct {
	s    *QuestScript
	h    QuestHost
	step int
	from time.Time // the first tick
	at   time.Time // when the step's next thing is due
	next time.Time // the next soldier
	boss int64
	add  int64
	n    int // the stage
	said int
	half int       // the notices given
	due  time.Time // a boss world's next notice, or its end
	lost bool      // the boss has won and says so
	over bool
}

// The steps.
const (
	questWait = iota
	questSpeak
	questRun
	questGo // a boss fell; the next world opens
	questLeave
)

// NewQuestFight starts s on h.
func NewQuestFight(s *QuestScript, h QuestHost) *QuestFight { return &QuestFight{s: s, h: h} }

// Over reports a script that has ended.
func (f *QuestFight) Over() bool { return f.over }

// Leaving reports the last wait, after the win or the defeat.
func (f *QuestFight) Leaving() bool { return f.step >= questGo }

// Boss is the boss that stands now, 0 for none.
func (f *QuestFight) Boss() int64 { return f.boss }

func (f *QuestFight) end(why string) {
	f.over = true
	f.h.End(why)
}

// Tick runs the script to now.
func (f *QuestFight) Tick(now time.Time) {
	if f.over {
		return
	}
	if f.from.IsZero() {
		f.from = now
		switch f.s.Shape {
		case QuestWorldGhost:
			f.h.Safe(QuestGhostSafe)
			f.at = now.Add(QuestGhostSafe)
		case QuestWorldBoss:
			f.at = now.Add(QuestBossWait)
		case QuestWorldScene, QuestWorldEscort:
			if f.s.Scene > 0 {
				f.h.Safe(f.s.Scene)
			}
			f.at = now.Add(f.s.Scene)
		default:
			f.at = now.Add(QuestTestWait)
		}
		return
	}
	if f.step == questLeave {
		if !now.Before(f.at) {
			f.end("done")
		}
		return
	}
	switch f.s.Shape {
	case QuestWorldBoss:
		f.tickBoss(now)
	case QuestWorldScene:
		if !now.Before(f.at) {
			f.finish(now)
		}
	case QuestWorldEscort:
		f.tickEscort(now)
	default:
		f.tickTest(now)
	}
}

// finish gives the quest and ends the world, or sends everyone on.
func (f *QuestFight) finish(now time.Time) {
	f.h.Passed()
	if !f.s.Onward {
		f.end("done")
		return
	}
	f.h.Onward()
	f.step, f.at = questLeave, now.Add(QuestOnwardStays)
}

// tickEscort is the way with a companion (READ s:0x8e6e00, s:0x8ea610: only
// the player has to arrive).
func (f *QuestFight) tickEscort(now time.Time) {
	switch f.step {
	case questWait:
		if now.Before(f.at) {
			return
		}
		f.h.Escort(f.s.Escort)
		if f.s.Hello != "" {
			f.h.EscortSays(f.s.Hello)
		}
		f.h.Clock(QuestEscortTime)
		f.h.Notice(f.s.Begin)
		f.next, f.due = now.Add(f.s.AddEvery), now.Add(QuestEscortTime-2*QuestHalfTime)
		f.step = questRun
	case questRun:
		if f.h.There() {
			f.h.Clock(0)
			f.step, f.at = questSpeak, now.Add(f.s.After)
			if f.s.After > 0 {
				f.h.Safe(f.s.After)
			}
			return
		}
		if !now.Before(f.due) {
			f.half++
			f.due = now.Add(QuestHalfTime)
			switch f.half {
			case 1:
				f.h.Notice(f.s.Ten)
			case 2:
				f.h.Notice(f.s.Five)
			default:
				f.h.Clock(0)
				f.h.Notice(f.s.Fail)
				f.h.Failed()
				f.end("time")
			}
			return
		}
		if !now.Before(f.next) {
			f.next = now.Add(f.s.AddEvery)
			for range questEscortAdds {
				f.h.Spawn(f.s.Add, false)
			}
		}
	case questSpeak:
		if now.Before(f.at) {
			return
		}
		if f.said < len(f.s.Lines) {
			l := f.s.Lines[f.said]
			f.h.EscortSays(l.Key)
			f.said++
			f.at = now.Add(l.Stays)
			return
		}
		f.finish(now)
	}
}

// tickTest is the test's and the ghost's: ten minutes, told at five.
func (f *QuestFight) tickTest(now time.Time) {
	if f.step == questWait {
		if now.Before(f.at) {
			return
		}
		id, ok := f.h.Spawn(f.s.Boss, false)
		if !ok {
			f.end("the monster cannot stand")
			return
		}
		f.boss, f.step = id, questRun
		f.at, f.next = now.Add(QuestHalfTime), now
		f.h.Clock(2 * QuestHalfTime)
		return
	}
	test := f.s.Shape == QuestWorldTest
	if test && f.h.Living() == 0 {
		// Everyone fell before the captain: he goes, and so do they.
		f.h.Remove(f.boss)
		f.h.Clock(0)
		f.h.Notice(f.s.Fail)
		f.step, f.at = questLeave, now.Add(QuestFailedStays)
		return
	}
	if test && f.half == 0 && f.s.Add != "" {
		f.soldiers(now)
	}
	if now.Before(f.at) {
		return
	}
	if f.half == 0 {
		f.half, f.at = 1, now.Add(QuestHalfTime)
		f.h.Clock(QuestHalfTime)
		f.h.Notice(f.s.Five)
		return
	}
	if test {
		f.pass()
	}
	f.end("time")
}

// soldiers brings the next one (READ s:0x8f153a: every 30 s; s:0x90091a and
// s:0x9003d0: ten minutes after the last, or after its death).
func (f *QuestFight) soldiers(now time.Time) {
	if f.s.AddAfterDeath && f.add != 0 && !f.h.Alive(f.add) {
		f.add, f.next = 0, now.Add(f.s.AddEvery)
	}
	if now.Before(f.next) {
		return
	}
	if id, ok := f.h.Spawn(f.s.Add, false); ok {
		f.add = id
	}
	f.next = now.Add(f.s.AddEvery)
}

func (f *QuestFight) pass() {
	f.h.Passed()
	f.h.Clock(0)
	f.h.Notice(f.s.Pass)
}

// Died tells the script a monster of its world died. berserk is whether the
// ghost's killer was (READ s:0x8f64f0, s:0x8f7e70).
func (f *QuestFight) Died(id int64, now time.Time, berserk bool) {
	if f.over || id == 0 || id != f.boss || f.Leaving() {
		return
	}
	switch f.s.Shape {
	case QuestWorldTest:
		f.boss = 0
		f.pass()
		f.end("passed")
	case QuestWorldGhost:
		f.boss = 0
		f.h.Clock(0)
		if berserk {
			f.h.Passed()
		} else {
			f.h.Notice(f.s.Fail)
		}
		f.step, f.at = questLeave, now.Add(QuestGhostStays)
	case QuestWorldBoss:
		st := f.s.Stages[f.n]
		f.h.Say(id, st.Dies)
		f.h.Hold(false)
		f.boss = 0
		if f.n++; f.n < len(f.s.Stages) {
			// The next one comes as the first did; the clock runs on
			// (READ s:0x8dbcf0: only the kill's own time is kept).
			f.step, f.said, f.at = questWait, 0, now.Add(QuestBossWait)
			return
		}
		f.h.Clock(0)
		if f.s.Onward {
			f.due = time.Time{}
			f.step, f.at = questGo, now.Add(QuestBossAfter)
			return
		}
		f.h.Passed()
		f.h.Gate()
		f.step, f.at = questLeave, now.Add(QuestBossAfter)
	}
}

// tickBoss is a boss world's: the wait, the boss's words with everyone held
// where they are, the fight, its notices and its end.
func (f *QuestFight) tickBoss(now time.Time) {
	st := f.s.Stages[min(f.n, len(f.s.Stages)-1)]
	if !f.due.IsZero() && !now.Before(f.due) {
		f.bossTime(now, st)
		return
	}
	switch f.step {
	case questWait:
		if now.Before(f.at) {
			return
		}
		id, ok := f.h.Spawn(st.Monster, true)
		if !ok {
			f.end("the monster cannot stand")
			return
		}
		f.boss, f.step, f.said = id, questSpeak, 0
		f.at = now.Add(QuestBossStill)
		f.h.Hold(true)
	case questSpeak:
		if now.Before(f.at) {
			return
		}
		if f.said < len(st.Says) {
			f.h.Say(f.boss, st.Says[f.said])
			f.said++
			f.at = now.Add(QuestBossSays)
			return
		}
		f.h.Hold(false)
		f.h.Wake(f.boss)
		f.step = questRun
		if f.due.IsZero() {
			f.due = now.Add(f.s.Fight - 2*QuestHalfTime)
			f.h.Clock(f.s.Fight)
			f.h.Notice(f.s.Begin)
		}
	case questGo:
		if !now.Before(f.at) {
			f.h.Onward()
			f.step, f.at = questLeave, now.Add(QuestOnwardStays)
		}
	case questRun:
		if !f.lost && f.h.Living() == 0 {
			f.h.Say(f.boss, st.Wins)
			f.lost = true
		} else if f.lost && f.h.Living() > 0 {
			f.lost = false
		}
	}
}

// bossTime is the fight's clock: ten minutes left, five, none.
func (f *QuestFight) bossTime(now time.Time, st QuestStage) {
	f.half++
	switch f.half {
	case 1:
		f.h.Notice(f.s.Ten)
		f.due = now.Add(QuestHalfTime)
	case 2:
		f.h.Notice(f.s.Five)
		f.due = now.Add(QuestHalfTime)
	default:
		f.h.Clock(0)
		if f.boss != 0 {
			f.h.Say(f.boss, st.Wins)
			f.h.Hold(true)
		}
		f.step, f.at = questLeave, now.Add(QuestBossGoes)
	}
}
