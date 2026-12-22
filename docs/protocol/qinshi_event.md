# The Qin-Shi Tomb's event: the guardians, B6 and Medusa (round 1025)

Labels: READ, MEASURED, INFERRED, OURS, OPEN (AGENTS.md). Everything about the
event is READ unless marked. Points are dungeon space, `(region; x, y, z)`; the
server's world point is `(x, y, -z)` (dungeon.md).

## 1. The event

| | |
|---|---|
| Opens | daily at 10:59:12 and 13:59:12, server time |
| The snake leads to it for | 600 s |
| Floors | a new layer each of world 14 `INS_QINSHI_FLOOR_5` (region 0x8003) and 15 `INS_QINSHI_FLOOR_6` (0x8002) |
| A layer's life | 5 h, or 6 h with nobody inside (the event's own; the world rows carry 0 / 0) |
| Users | 500 a layer, 5 layers a world (the world rows) |

At the opening both layers are made, the B4 snake (`STORE_TQ_SNAKEGATE`) leads
to B5 at (0x8003; -1335, -42, 642), both floors' scripts start and every player
gets `0x300C {u16 0x0C10}`. At the end the snake is taken off the event and
every player gets `{u16 0x0C11}`. The layers live on, with everyone in them.

Client: 0x0C10 shows `UIIT_TQ_F4_TELEPORT_OPEN` and 0x0C11
`UIIT_TQ_F4_TELEPORT_CLOSE`, each as the banner and as a type-0 system line.
On OpenSRO's wire both ride `OpUniqueNotice` (0x0110), as every 0x300C word.

## 2. The scripts' engine

An actor spawns waves or gates in ordered steps (`gameworld/actors.go`):

- The first trigger initialises an actor with one condition for each actor it
  needs. A trigger counts the condition of the actor it came from. With every
  condition counted (or none), the steps start.
- A trigger to an actor that has started or finished is ignored.
- A wave step spawns its monsters within 20 of its point and waits until all
  are dead. A gate step stands its gate. Then the step's trigger is queued and
  the next step begins. The queue is drained before each pass.
- A wave that cannot spawn is dropped and triggers nothing. A gate that cannot
  stand is tried again.

The passes run whether or not anyone is inside. A rank-3 monster's spawn is
announced as any unique's (unique_notice.md).

## 3. B5

| Actor | Spawns | At | Then |
|---|---|---|---|
| East | `MOB_TQ_EASTGUARDIAN` | 16203, -75, -396 | FlameMaster |
| South | `MOB_TQ_SOUTHGUARDIAN` | 222, -38, -15928 | FlameMaster |
| West | `MOB_TQ_WESTGUARDIAN` | -15163, -10, 1733 | FlameMaster |
| North | `MOB_TQ_NORTHGUARDIAN` | 267, -10, 15848 | FlameMaster |
| FlameMaster, needs all four | `MOB_TQ_FLAMEMASTER` | -1210, -51, -932 | Portal |
| Portal | three gates to B6 | below | |

The gates lead to B6's east (7086, 140, 73), south (69, 140, -7092) and west
(-7089, 140, -71). They stand at (1498, 59, 1650), (1815, 68, -1334) and
(-1349, 68, 1101), dealt out in one of the six orders at random.

## 4. B6

| Actor | Spawns | At | Then |
|---|---|---|---|
| East | `MOB_TQ_BLACKSNAKE` | 8207, 132, -10 | Portal1 |
| South | the four `MOB_TQ_SNAKEGENERAL`s, one after another | -17, 132, -8213 | Portal2 |
| West | fifteen waves of five, one after another | -8199, 132, 25 | Portal3 |
| North | `MOB_TQ_WHITESNAKE`, Medusa | 37, 132, 8199 | Portal5 |
| Portal1, 2, 3, 5 | a gate to the middle (0, 1785, 59) | in their area | Portal4 |
| Portal4 | the gate to Medusa's area (-73, 140, 7089) | -131, 1890, 2535 | |

Any one of the east, south or west areas opens the way to Medusa: Portal4 opens
on the first trigger and ignores the rest. The waves' monsters are in
`gameworld/qinshi.go`.

MEASURED on the client's archive: every point above stands on the floors'
walkable surface, B5's third gate 61 over it.

## 5. The gates

A gate is `INS_QUEST_TELEPORT` with one kind-2 destination, a random yaw, no
owner and no access rule: the record's restricted and access bytes are 0. It is
selected and used as a Dimension hole's (forgotten_world.md 4 and 5) and goes
with its layer.

OURS: the server also asks that the player is alive, in the gate's layer and
within its select range. A gate inside a layer moves the player there without
an entry; a gate to B6 is an entry (`CanEnter`, the `_CharInstanceWorldData`
row) that keeps the return point taken at the snake.

## 6. OpenSRO

- `session/qinshi_event.go` runs the schedule. `-qinshi-event-times`
  (`OPENSRO_QINSHI_EVENT_TIMES`) sets the openings, `off` runs none. It needs
  `-gameworld-dir` and does not run on a cluster.
- OURS: outside the event the snake keeps its link to the open world's B5
  (teleport_network.md). A server started inside the ten minutes opens the
  event for what is left of them. A restart ends a running event.
- OURS: the two worlds get a start position when the tables have none, for the
  layer's frame, a GM's entry and `/unstuck`.
- INFERRED: the monsters run their species' own tactics row with the floors'
  nest radius, 150.
- GM: `/instance qinshi open [minutes]`, `close`, `status`.
- OPEN: the talk window shows the Forgotten World's gate lines for these gates
  too.
