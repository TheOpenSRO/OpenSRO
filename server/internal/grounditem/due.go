package grounditem

import "time"

// due is an item id and when its time comes, counted from Hub.start.
type due struct {
	at time.Duration
	id int64
}

// dueQueue is a binary heap of dues, the soonest first.
type dueQueue []due

func (q *dueQueue) push(d due) {
	*q = append(*q, d)
	h := *q
	for i := len(h) - 1; i > 0; {
		up := (i - 1) / 2
		if h[up].at <= h[i].at {
			break
		}
		h[up], h[i] = h[i], h[up]
		i = up
	}
}

// pop takes the soonest item whose time has come at now.
func (q *dueQueue) pop(now time.Duration) (id int64, ok bool) {
	h := *q
	if len(h) == 0 || h[0].at > now {
		return 0, false
	}
	id = h[0].id
	last := len(h) - 1
	h[0] = h[last]
	h = h[:last]
	*q = h
	for i := 0; ; {
		least := i
		for c := 2*i + 1; c <= 2*i+2 && c < last; c++ {
			if h[c].at < h[least].at {
				least = c
			}
		}
		if least == i {
			return id, true
		}
		h[i], h[least] = h[least], h[i]
		i = least
	}
}
