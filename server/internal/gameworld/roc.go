package gameworld

import (
	"encoding/binary"
	"math/rand"
	"strings"
	"time"
)

// Legendary Roc (round 1033, docs/protocol/roc.md): the summit behind Roc
// Mountain's gate, one layer everybody shares, which the schedule opens.
// Labels: READ (s: the game server, c: the client), INFERRED, OURS, OPEN.
const (
	RocTop = "INS_ROC_TOP"
	// RocGatePoint is the link's end on the summit; RocKeyItem is what its
	// rules ask for (types 4 and 5: held, and one used up at the entry).
	RocGatePoint = "GATE_RC_ROC_GATE"
	RocKeyItem   = "ITEM_QNO_RM_MEETROC_6_01"
	RocCode      = "MOB_RM_ROC"
	RocExitGate  = "INS_QUEST_TELEPORT"
	RocFrenzy    = "MSKILL_RM_ROC_ATTACK10"
	// RocArrival is his arrival's scene, a script of the client's.
	RocArrival = "roc_entrance"

	SealStonePrefix = "MOB_RM_SEALSTONE"

	// The 0x300C words of the fight (READ s:0x64ad00, c:0x874ea0): {u8
	// minutes} to his frenzy, {u8 minutes} until he flies off, {str key}.
	NoticeRocFrenzy uint16 = 0x0C14
	NoticeRocLeaves uint16 = 0x0C15
	NoticeRocText   uint16 = 0x0C16

	RocAppearKey    = "UIIT_MSG_QUEST_ROC_APPEAR"
	RocDisappearKey = "UIIT_MSG_QUEST_ROC_DISAPPEAR"
	RocStonesKey    = "UIIT_MSG_QUEST_ROC_BREAK_STONE"
)

// The fight's times (READ s:0x5fee00, s:0x5ffa50, s:0x600350).
const (
	// RocWindow is how long the gate stays open.
	RocWindow = 10 * time.Minute
	// RocStonesTime is how long the stones and what they bring may take.
	RocStonesTime = time.Hour
	// RocWait is from the last of those to the scene, RocScene the scene's
	// length.
	RocWait  = 10 * time.Minute
	RocScene = 42 * time.Second
	// RocFrenzyAt is his frenzy after he came, RocFrenzyStep each growth.
	RocFrenzyAt    = time.Hour
	RocFrenzyStep  = 10 * time.Minute
	RocSpiritsStep = 5 * time.Minute
	// RocStays is how long he stays; RocAfter how long the summit does once
	// he is dead.
	RocStays = 210 * time.Minute
	RocAfter = 30 * time.Minute
)

// The frenzy's growth, 'mom' {600000, 10, 6, 1} (READ s:0x584668: count x
// value 3 x value 1 percent; INFERRED: value 2 is the most counts).
const (
	RocFrenzyPercent = 10
	RocFrenzyMax     = 6
)

const rocRegion = 26045

// RocStones are the eight Seal Stones; each brings its own monster when it
// breaks, by its one skill (the first Demon Shaitan, the others a Wingtribe
// Knight each).
var RocStones = []ActorStep{
	{Monster: SealStonePrefix, Region: 26301, X: 1031.79, Y: 17.9, Z: 165.58},
	{Monster: SealStonePrefix + "_2", Region: rocRegion, X: 467.65, Y: 8.04, Z: 1805.65},
	{Monster: SealStonePrefix + "_3", Region: rocRegion, X: 171.01, Y: -0.95, Z: 1311.78},
	{Monster: SealStonePrefix + "_4", Region: rocRegion, X: 436.02, Y: -4.36, Z: 779.72},
	{Monster: SealStonePrefix + "_5", Region: rocRegion, X: 999.71, Y: -4.05, Z: 550.84},
	{Monster: SealStonePrefix + "_6", Region: rocRegion, X: 1586.43, Y: -13.06, Z: 728.75},
	{Monster: SealStonePrefix + "_7", Region: rocRegion, X: 1582.73, Y: 17.09, Z: 1795.8},
	{Monster: SealStonePrefix + "_8", Region: rocRegion, X: 1858.34, Y: 26.25, Z: 1241.77},
}

var rocHimself = ActorStep{Monster: RocCode, Region: rocRegion, X: 1028.9, Y: -7.29, Z: 1769.52}

// RocSpirits are his four spirits, of which three stand at a time.
var RocSpirits = []ActorStep{
	{Monster: "MOB_RM_SPIRITS", Region: rocRegion, X: 1339.62, Y: -0.52, Z: 1498.44},
	{Monster: "MOB_RM_SPIRITS_CLON", Region: rocRegion, X: 715.95, Y: -27.52, Z: 1101.13},
	{Monster: "MOB_RM_SPIRITS_CLON2", Region: rocRegion, X: 714.96, Y: -23.86, Z: 1497.42},
	{Monster: "MOB_RM_SPIRITS_CLON3", Region: rocRegion, X: 1338.3, Y: -16.68, Z: 1101.78},
}

const rocSpiritsAlive = 3

// rocMinute is a countdown notice: after At, so many minutes are left.
type rocMinute struct {
	At      time.Duration
	Minutes uint8
}

// rocInFrenzy is the frenzy word's minutes once he is in it.
const rocInFrenzy = 255

var rocFrenzyNotices = []rocMinute{{30 * time.Minute, 30}, {45 * time.Minute, 15}, {50 * time.Minute, 10}, {55 * time.Minute, 5},
	{57 * time.Minute, 3}, {59 * time.Minute, 1}, {60 * time.Minute, 0},
	{90 * time.Minute, rocInFrenzy}, {120 * time.Minute, rocInFrenzy}, {150 * time.Minute, rocInFrenzy}, {180 * time.Minute, rocInFrenzy}}

// The leaving notices' times are a second late (READ: 10,801,000 ms, ...).
var rocLeaveNotices = []rocMinute{{180*time.Minute + time.Second, 30}, {195*time.Minute + time.Second, 15}, {200*time.Minute + time.Second, 10},
	{205*time.Minute + time.Second, 5}, {207*time.Minute + time.Second, 3}, {209*time.Minute + time.Second, 1}}

// IsSealStone reports one of the stones.
func IsSealStone(code string) bool { return strings.HasPrefix(code, SealStonePrefix) }

// EncodeRocMinutes is a countdown word's payload, EncodeRocText the text's.
func EncodeRocMinutes(word uint16, minutes uint8) []byte {
	return append(binary.LittleEndian.AppendUint16(nil, word), minutes)
}

func EncodeRocText(key string) []byte {
	b := binary.LittleEndian.AppendUint16(nil, NoticeRocText)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(key)))
	return append(b, key...)
}

// RocHost is what the fight acts on: the summit.
type RocHost interface {
	// Spawn stands one monster exactly at st's point.
	Spawn(st ActorStep) (int64, bool)
	Alive(monster int64) bool
	// Notice goes to everyone on the summit.
	Notice(payload []byte)
	// Scene plays a scene to everyone on the summit.
	Scene(script string, length time.Duration)
	// CloseGate shuts the mountain's gate and says so to everyone.
	CloseGate()
	// Frenzy gives Roc the n-th growth of his frenzy.
	Frenzy(roc int64, n int)
	// ExitGate stands the way out where Roc fell.
	ExitGate()
	// End sends everyone out and closes the summit.
	End(why string)
}

// RocStage is where the fight stands.
type RocStage uint8

const (
	RocStagePending RocStage = iota
	RocStageStones
	RocStageWait
	RocStageScene
	RocStageRoc
	RocStageDead
	RocStageOver
)

func (s RocStage) String() string {
	return [...]string{"pending", "seal stones", "waiting for Roc", "Roc is coming", "Roc", "Roc is dead", "over"}[s]
}

// RocFight is one opening's fight. Its caller serialises it.
type RocFight struct {
	host  RocHost
	shuf  func(int) []int
	stage RocStage
	start time.Time
	next  time.Time
	shut  bool

	// stones is each stone's id, 0 once what it brings is in brought; gone is
	// when it was first seen dead.
	stones  []int64
	gone    []time.Time
	brought []int64

	roc     int64
	rocAt   time.Time
	spirits [4]int64
	rounds  int
	frenzy  int
	said    int
	leaving int
}

// rocStoneGrace is how long a broken stone may take to report what it brought
// (OURS: a death no kill path told of must not hold the fight up).
const rocStoneGrace = 10 * time.Second

// NewRocFight is a fight that starts at its first Tick.
func NewRocFight(host RocHost) *RocFight { return &RocFight{host: host, shuf: rand.Perm} }

// Stage is where the fight stands, Next when it moves on by itself (zero: not
// by the clock alone).
func (f *RocFight) Stage() RocStage { return f.stage }
func (f *RocFight) Next() time.Time { return f.next }

// Brought tells the fight what a broken stone brought.
func (f *RocFight) Brought(stone int64, monsters []int64) {
	for i, id := range f.stones {
		if id == stone && id != 0 {
			f.stones[i] = 0
			f.brought = append(f.brought, monsters...)
		}
	}
}

func (f *RocFight) shutGate() {
	if !f.shut {
		f.shut = true
		f.host.CloseGate()
	}
}

func (f *RocFight) over(why string) {
	f.shutGate()
	f.stage, f.next = RocStageOver, time.Time{}
	f.host.End(why)
}

// Tick is one pass at now.
func (f *RocFight) Tick(now time.Time) {
	if f.stage == RocStagePending {
		for _, st := range RocStones {
			id, ok := f.host.Spawn(st)
			if !ok {
				f.over("a seal stone cannot stand: " + st.Monster)
				return
			}
			f.stones = append(f.stones, id)
		}
		f.gone = make([]time.Time, len(f.stones))
		f.start, f.stage = now, RocStageStones
	}
	if now.Sub(f.start) >= RocWindow {
		f.shutGate()
	}
	switch f.stage {
	case RocStageStones:
		if f.stonesDone(now) {
			f.host.Notice(EncodeRocText(RocStonesKey))
			f.stage, f.next = RocStageWait, now.Add(RocWait)
		} else if now.Sub(f.start) >= RocStonesTime {
			f.over("the seal stones held for an hour")
		}
	case RocStageWait:
		if !now.Before(f.next) {
			f.shutGate()
			f.stage, f.next = RocStageScene, now.Add(RocScene)
			f.host.Scene(RocArrival, RocScene)
		}
	case RocStageScene:
		if now.Before(f.next) {
			return
		}
		id, ok := f.host.Spawn(rocHimself)
		if !ok {
			f.over("Roc cannot stand")
			return
		}
		f.roc, f.rocAt, f.stage, f.next = id, now, RocStageRoc, now.Add(RocStays)
	case RocStageRoc:
		f.fight(now)
	case RocStageDead:
		if !now.Before(f.next) {
			f.over("Roc was beaten")
		}
	}
}

// stonesDone reports every stone broken and everything they brought dead.
func (f *RocFight) stonesDone(now time.Time) bool {
	done := true
	for i, id := range f.stones {
		if id == 0 {
			continue
		}
		if f.host.Alive(id) {
			done = false
			continue
		}
		if f.gone[i].IsZero() {
			f.gone[i] = now
		}
		if now.Sub(f.gone[i]) < rocStoneGrace {
			done = false
		}
	}
	for _, id := range f.brought {
		if f.host.Alive(id) {
			return false
		}
	}
	return done
}

// fight is Roc's own timers.
func (f *RocFight) fight(now time.Time) {
	if !f.host.Alive(f.roc) {
		f.host.ExitGate()
		f.stage, f.next = RocStageDead, now.Add(RocAfter)
		return
	}
	since := now.Sub(f.rocAt)
	for ; f.said < len(rocFrenzyNotices) && since >= rocFrenzyNotices[f.said].At; f.said++ {
		f.host.Notice(EncodeRocMinutes(NoticeRocFrenzy, rocFrenzyNotices[f.said].Minutes))
	}
	for ; f.leaving < len(rocLeaveNotices) && since >= rocLeaveNotices[f.leaving].At; f.leaving++ {
		f.host.Notice(EncodeRocMinutes(NoticeRocLeaves, rocLeaveNotices[f.leaving].Minutes))
	}
	if n := int(since / RocSpiritsStep); n > f.rounds {
		f.rounds = n
		f.callSpirits()
	}
	if since >= RocFrenzyAt {
		n := min(1+int((since-RocFrenzyAt)/RocFrenzyStep), RocFrenzyMax)
		if n > f.frenzy {
			f.frenzy = n
			f.host.Frenzy(f.roc, n)
		}
	}
	if since >= RocStays {
		f.over("Roc flew off")
	}
}

// callSpirits brings missing spirits back, in any order, until three stand.
func (f *RocFight) callSpirits() {
	alive := 0
	for i, id := range f.spirits {
		if id != 0 && f.host.Alive(id) {
			alive++
		} else {
			f.spirits[i] = 0
		}
	}
	for _, i := range f.shuf(len(f.spirits)) {
		if alive >= rocSpiritsAlive {
			return
		}
		if f.spirits[i] == 0 {
			if id, ok := f.host.Spawn(RocSpirits[i]); ok {
				f.spirits[i] = id
				alive++
			}
		}
	}
}

// Skip moves the fight's clock on by d (OURS: the GM's aid).
func (f *RocFight) Skip(d time.Duration) {
	for _, t := range []*time.Time{&f.start, &f.next, &f.rocAt} {
		if !t.IsZero() {
			*t = t.Add(-d)
		}
	}
}
