package gameworld

// The triggered actors of a layer (round 1025, docs/protocol/qinshi_event.md):
// the scripted spawners the Qin-Shi Tomb's event floors run on, apart from the
// _RefTrigger engine (package trigger). Labels: READ (s: the game server),
// INFERRED, OURS.
//
// READ: an actor is a wave spawner or a portal spawner with an ordered list of
// steps. It is new until it is first triggered; that initialises it, with one
// condition per actor it needs. A trigger from actor A counts A's condition;
// once every condition has counted at least once (none: at once) its steps
// start. A trigger that reaches a started or a finished actor is ignored --
// so of the four portals that open Medusa's gate only the first does.
//
// A wave step spawns its monsters within ActorSpread of its point and waits
// until all are dead; a portal step stands its gate. Either then queues the
// step's trigger to the next actor and the following step begins. The queue is
// drained before each pass, so a trigger is acted on at the next pass.

// ActorSpread is how far from its point a wave's monsters stand (READ: 20).
const ActorSpread = 20.0

// ActorInit is the name the scripts' first triggers come from (READ).
const ActorInit = "Initialize"

// ActorStep is one step of an actor: Do set for an action, Monster for a wave,
// else a portal.
type ActorStep struct {
	// Do is run once, on its own goroutine: it may open or close worlds.
	Do      func()
	Monster string
	Count   int
	Region  uint16
	X, Y, Z float64
	// To is where a portal step's gate leads, in layer ToWorld (nil: this).
	To      StartPos
	ToWorld *World
	// Trigger is the actor told when the step is done ("" for none).
	Trigger string
}

// ActorDef is an actor of a script.
type ActorDef struct {
	Name  string
	Needs []string
	Steps []ActorStep
}

type actorState uint8

const (
	actorNew     actorState = iota // never triggered
	actorWaiting                   // conditions open
	actorRunning                   // its steps run
	actorDone
)

type actor struct {
	def   ActorDef
	state actorState
	seen  map[string]int
	step  int
	// alive is the running wave's monsters, nil before it spawned.
	alive []int64
}

// ActorHost is what a script acts on: the layer.
type ActorHost interface {
	// SpawnWave spawns a wave step's monsters; false drops the step.
	SpawnWave(st ActorStep) ([]int64, bool)
	// SpawnPortal stands a portal step's gate; false is tried again.
	SpawnPortal(st ActorStep) bool
	Alive(monster int64) bool
}

// Actors is a layer's running script. It is owned by the layer's goroutine.
type Actors struct {
	host   ActorHost
	order  []*actor
	byName map[string]*actor
	queue  [][2]string // from, to
	// Log hears each change of an actor.
	Log func(actor, what string)
}

// NewActors is a script with nothing triggered yet.
func NewActors(defs []ActorDef, host ActorHost) *Actors {
	a := &Actors{host: host, byName: map[string]*actor{}}
	for _, d := range defs {
		x := &actor{def: d}
		a.order = append(a.order, x)
		a.byName[d.Name] = x
	}
	return a
}

// Trigger queues a trigger from one name to an actor.
func (a *Actors) Trigger(from, to string) { a.queue = append(a.queue, [2]string{from, to}) }

func (a *Actors) log(x *actor, what string) {
	if a.Log != nil {
		a.Log(x.def.Name, what)
	}
}

func (a *Actors) deliver(from, to string) {
	x := a.byName[to]
	if x == nil {
		return
	}
	if x.state == actorNew {
		x.state, x.seen = actorWaiting, map[string]int{}
		for _, n := range x.def.Needs {
			x.seen[n] = 0
		}
	}
	if x.state != actorWaiting {
		a.log(x, "trigger ignored")
		return
	}
	if _, ok := x.seen[from]; ok {
		x.seen[from]++
	}
	for _, n := range x.seen {
		if n == 0 {
			return
		}
	}
	x.state = actorRunning
	a.log(x, "started")
}

// Process is one pass: the queued triggers, then each running actor's step.
func (a *Actors) Process() {
	q := a.queue
	a.queue = nil
	for _, t := range q {
		a.deliver(t[0], t[1])
	}
	for _, x := range a.order {
		if x.state == actorRunning {
			a.run(x)
		}
	}
}

func (a *Actors) run(x *actor) {
	for x.step < len(x.def.Steps) {
		st := x.def.Steps[x.step]
		if st.Do != nil {
			a.log(x, "action")
			go st.Do()
		} else if st.Monster == "" {
			if !a.host.SpawnPortal(st) {
				return
			}
			a.log(x, "portal opened")
		} else {
			if x.alive == nil {
				ids, ok := a.host.SpawnWave(st)
				if !ok {
					// READ: a wave that cannot spawn is dropped and tells nobody.
					a.log(x, "wave failed: "+st.Monster)
					x.step++
					continue
				}
				a.log(x, "wave spawned: "+st.Monster)
				x.alive = ids
			}
			left := x.alive[:0]
			for _, id := range x.alive {
				if a.host.Alive(id) {
					left = append(left, id)
				}
			}
			if x.alive = left; len(left) > 0 {
				return
			}
			x.alive = nil
			a.log(x, "wave dead: "+st.Monster)
		}
		if st.Trigger != "" {
			a.Trigger(x.def.Name, st.Trigger)
		}
		x.step++
	}
	x.state = actorDone
}

// Done reports an actor that ran all its steps.
func (a *Actors) Done(name string) bool {
	x := a.byName[name]
	return x != nil && x.state == actorDone
}

// worldActors is the World as its script's host.
type worldActors World

func (h *worldActors) SpawnWave(st ActorStep) ([]int64, bool) {
	w := (*World)(h)
	if w.hooks.ActorWave == nil {
		return nil, false
	}
	return w.hooks.ActorWave(w, st)
}

func (h *worldActors) SpawnPortal(st ActorStep) bool {
	w := (*World)(h)
	return w.hooks.ActorPortal != nil && w.hooks.ActorPortal(w, st)
}

func (h *worldActors) Alive(id int64) bool {
	_, ok := h.Monsters.Get(id)
	return ok
}

// StartActors runs a script on the layer from its next pass on, the actors
// in start triggered in that order. Safe from any goroutine.
func (w *World) StartActors(defs []ActorDef, start []string) {
	w.Post(func() {
		a := NewActors(defs, (*worldActors)(w))
		if w.Logger != nil {
			a.Log = func(actor, what string) {
				w.Logger.Info("instance actor", "world", w.ID.String(), "actor", actor, "what", what)
			}
		}
		for _, n := range start {
			a.Trigger(ActorInit, n)
		}
		w.actors = a
	})
}
