package gameworld

import "time"

// The Qin-Shi Tomb's event floors (round 1025, docs/protocol/
// qinshi_event.md): B5 with its four guardians and the Flame Master, B6 with
// its four areas and Medusa. Every name, point, count and time here is READ
// from the two floors' scripts and the event's schedule unless it says
// otherwise. Points are dungeon space (worldmap.DungeonToWorld).
const (
	QinShiFloor5 = "INS_QINSHI_FLOOR_5"
	QinShiFloor6 = "INS_QINSHI_FLOOR_6"

	QinShiRegion5 uint16 = 0x8003
	QinShiRegion6 uint16 = 0x8002

	// QinShiDuration and QinShiEmptyRemain are the event layers' own times:
	// their _RefGame_World rows carry none.
	QinShiDuration    = 5 * time.Hour
	QinShiEmptyRemain = 6 * time.Hour

	// QinShiWindow is how long the B4 snake leads into the event.
	QinShiWindow = 600 * time.Second

	// The 0x300C words of the snake gate's opening and closing: no payload.
	NoticeQinShiOpen  uint16 = 0x0C10
	NoticeQinShiClose uint16 = 0x0C11
)

// QinShiTimes are the event's daily openings, seconds after midnight:
// 10:59:12 and 13:59:12.
var QinShiTimes = []time.Duration{
	10*time.Hour + 59*time.Minute + 12*time.Second,
	13*time.Hour + 59*time.Minute + 12*time.Second,
}

// QinShiArrival5 is where the snake gate leads on B5.
var QinShiArrival5 = StartPos{Region: QinShiRegion5, X: -1335, Y: -42, Z: 642}

// qinShiArrivals6 are the B5 gates' destinations: B6 east, south and west.
var qinShiArrivals6 = [3]StartPos{
	{Region: QinShiRegion6, X: 7086, Y: 140, Z: 73},
	{Region: QinShiRegion6, X: 69, Y: 140, Z: -7092},
	{Region: QinShiRegion6, X: -7089, Y: 140, Z: -71},
}

// qinShiGates5 are the three places B5's gates stand and qinShiShuffles the
// orders they are dealt out in, one of the six at random.
var qinShiGates5 = [3][3]float64{{1498, 59, 1650}, {1815, 68, -1334}, {-1349, 68, 1101}}
var qinShiShuffles = [6][3]int{{0, 1, 2}, {0, 2, 1}, {1, 2, 0}, {1, 0, 2}, {2, 0, 1}, {2, 1, 0}}

// qinShiStart are the actors both scripts start, in order.
func qinShiStart(floor string) []string {
	return []string{floor + "East", floor + "West", floor + "North", floor + "South"}
}

// QinShiScript5 is B5's script: the four guardians, then the Flame Master
// they need dead, then three gates to b6. pick answers 0..n-1 (the shuffle).
func QinShiScript5(b6 *World, pick func(n int) int) (defs []ActorDef, start []string) {
	const p = "Chins_Floor5_"
	flame, portal := p+"FlameMaster", p+"Portal"
	wave := func(name, code string, x, y, z float64, next string, needs ...string) ActorDef {
		return ActorDef{Name: name, Needs: needs, Steps: []ActorStep{{Monster: code, Count: 1, Region: QinShiRegion5, X: x, Y: y, Z: z, Trigger: next}}}
	}
	defs = []ActorDef{
		wave(p+"East", "MOB_TQ_EASTGUARDIAN", 16203, -75, -396, flame),
		wave(p+"South", "MOB_TQ_SOUTHGUARDIAN", 222, -38, -15928, flame),
		wave(p+"West", "MOB_TQ_WESTGUARDIAN", -15163, -10, 1733, flame),
		wave(p+"North", "MOB_TQ_NORTHGUARDIAN", 267, -10, 15848, flame),
		wave(flame, "MOB_TQ_FLAMEMASTER", -1210, -51, -932, portal, p+"East", p+"West", p+"North", p+"South"),
	}
	gates := ActorDef{Name: portal}
	order := qinShiShuffles[pick(len(qinShiShuffles))]
	for i, to := range qinShiArrivals6 {
		at := qinShiGates5[order[i]]
		gates.Steps = append(gates.Steps, ActorStep{Region: QinShiRegion5, X: at[0], Y: at[1], Z: at[2], To: to, ToWorld: b6})
	}
	return append(defs, gates), qinShiStart(p)
}

// QinShiScript6 is B6's script: each area's monsters open a gate to the
// middle, the first of those four gates opens the one to Medusa's area.
func QinShiScript6() (defs []ActorDef, start []string) {
	const p = "Chins_Floor6_"
	middle := p + "Portal4"
	waves := func(name string, x, y, z float64, count int, next string, codes ...string) ActorDef {
		d := ActorDef{Name: name}
		for i, c := range codes {
			st := ActorStep{Monster: "MOB_TQ_" + c, Count: count, Region: QinShiRegion6, X: x, Y: y, Z: z}
			if i == len(codes)-1 {
				st.Trigger = next
			}
			d.Steps = append(d.Steps, st)
		}
		return d
	}
	gate := func(name string, x, y, z float64, to StartPos, next string) ActorDef {
		to.Region = QinShiRegion6
		return ActorDef{Name: name, Steps: []ActorStep{{Region: QinShiRegion6, X: x, Y: y, Z: z, To: to, Trigger: next}}}
	}
	centre := StartPos{X: 0, Y: 1785, Z: 59}
	return []ActorDef{
		waves(p+"East", 8207, 132, -10, 1, p+"Portal1", "BLACKSNAKE"),
		waves(p+"South", -17, 132, -8213, 1, p+"Portal2", "SNAKEGENERAL", "SNAKEGENERAL_CLON", "SNAKEGENERAL_CLON2", "SNAKEGENERAL_CLON3"),
		waves(p+"West", -8199, 132, 25, 5, p+"Portal3",
			"TOMBBUGGHOST_CLON2", "SNAKESLAVE_CLON2", "TOMBBUGGHOST_CLON", "SNAKEWOMAN_CLON2", "TOMBBUGGHOST",
			"SNAKESLAVE_CLON", "SNAKEWOMAN_CLON", "SNAKEDEMON_CLON2", "SNAKESLAVE", "SNAKEDEMON_CLON",
			"SNAKEMAN_CLON2", "SNAKEWOMAN", "SNAKEMAN_CLON", "SNAKEDEMON", "SNAKEMAN"),
		waves(p+"North", 37, 132, 8199, 1, p+"Portal5", "WHITESNAKE"),
		gate(p+"Portal1", 4585, -49, 39, centre, middle),
		gate(p+"Portal2", 37, -49, -4586, centre, middle),
		gate(p+"Portal3", -4587, -49, -40, centre, middle),
		gate(p+"Portal5", -42, -49, 4584, centre, middle),
		gate(middle, -131, 1890, 2535, StartPos{X: -73, Y: 140, Z: 7089}, ""),
	}, qinShiStart(p)
}

// supplementQinShi gives the two event floors a start position when the
// tables carry none (OURS: the original warps straight to the gates' points;
// here a layer's frame, a GM's entry and /unstuck need one).
func supplementQinShi(ref *Ref) {
	for code, at := range map[string]StartPos{QinShiFloor5: QinShiArrival5, QinShiFloor6: qinShiArrivals6[0]} {
		if w := ref.WorldByCode(code); w != nil && len(w.Starts) == 0 && w.HasRegion(at.Region) {
			w.Starts = []StartPos{at}
		}
	}
}
