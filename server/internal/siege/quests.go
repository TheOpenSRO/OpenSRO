package siege

import "sync"

// QuestKind is what a siege quest counts (READ s:0x630f90).
type QuestKind uint8

const (
	QuestTower        QuestKind = 1
	QuestGate         QuestKind = 2
	QuestHeart        QuestKind = 3
	QuestFlag         QuestKind = 4
	QuestHeadquarters QuestKind = 5
	QuestGuard        QuestKind = 6
	QuestPlayer       QuestKind = 7
)

// QuestOf is the count a broken structure goes to, 0 for one that has none.
func QuestOf(k StructKind) QuestKind {
	switch k {
	case GuardTower:
		return QuestTower
	case Gate:
		return QuestGate
	case Heart:
		return QuestHeart
	case Flag:
		return QuestFlag
	case Headquarters:
		return QuestHeadquarters
	}
	return 0
}

// The rewards of a quest (READ s:0x631050).
const (
	QuestPaysItem     = 1 // Value of Item
	QuestPaysSkillExp = 2 // Value times a level's experience unit
)

// QuestReward is one reward for the Target-th kill of a kind.
type QuestReward struct {
	Kind   QuestKind
	Target int
	// Goes on: the count is not begun again once it paid.
	GoesOn bool
	Type   int
	Item   int64
	Value  int64
}

// Quests counts everybody's kills. A kill is whose blows did its victim the
// most damage, not whose blow was the last (READ s:0x6317d0, s:0x631a30).
type Quests struct {
	mu      sync.Mutex
	rewards []QuestReward
	hurt    map[int64]*questHurt
	counts  map[questCount]uint8
}

type questHurt struct {
	by   map[int64]int64
	most int64
}

type questCount struct {
	who  int64
	kind QuestKind
}

// SetRewards sets what the kills pay; without any nothing is counted.
func (q *Quests) SetRewards(all []QuestReward) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.rewards = all
}

// Blow books damage done to victim. Of two who did the same the first stays
// ahead.
func (q *Quests) Blow(victim, by int64, damage int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.rewards) == 0 || by == 0 || damage <= 0 {
		return
	}
	h := q.hurt[victim]
	if h == nil {
		h = &questHurt{by: map[int64]int64{}}
		if q.hurt == nil {
			q.hurt = map[int64]*questHurt{}
		}
		q.hurt[victim] = h
	}
	h.by[by] += int64(damage)
	if h.by[by] > h.by[h.most] {
		h.most = by
	}
}

// Kill counts victim's death and forgets its wounds. It returns who has it and
// what that pays. The count is a byte, as in the original.
func (q *Quests) Kill(victim int64, kind QuestKind) (who int64, pays []QuestReward) {
	q.mu.Lock()
	defer q.mu.Unlock()
	h := q.hurt[victim]
	if h == nil || kind == 0 {
		return 0, nil
	}
	delete(q.hurt, victim)
	key := questCount{h.most, kind}
	if q.counts == nil {
		q.counts = map[questCount]uint8{}
	}
	q.counts[key]++
	n, again := q.counts[key], false
	for _, r := range q.rewards {
		if r.Kind == kind && r.Target == int(n) {
			pays = append(pays, r)
			again = again || !r.GoesOn
		}
	}
	if again {
		delete(q.counts, key)
	}
	return h.most, pays
}

// Clear begins all counts again, as a war's end does (READ s:0x631d20).
func (q *Quests) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.hurt, q.counts = nil, nil
}
