# A crowd that trains: what the server carries (round 1008)

`swarm up -hunt` puts bots on a server that really play: each stands at a training spot of its
level with a build, gear and potions, and oBot's fleet runner plays it without a client. This page
is how the load was made and what was measured. Everything here is MEASURED on the date given unless
it says otherwise.

## How the load is made

- `swarm up -hunt -data DIR -obot PATH -addr HOST:PORT -pg DSN -n N -levels LO-HI -seed S`
  (`server/cmd/swarm`, the doc comment has every flag). The same seed gives the same bots, levels,
  builds, gear and spots.
- Spots come from the server's own data: the placed monsters joined with their nests. On the data
  used here 3,845 nests are kept. Left out: 6,041 placements with no nest of their own, 132 nests
  that hatch nothing, 70 that are not ordinary monsters, 16 that are not field monsters. A spot must
  be on ground the navmesh walks. A bot's monster is within three levels under and two over its
  level; at most two bots a spot while another has room.
- Eight builds (OURS): blade, bow, spear and glaive for China; warrior, rogue, wizard and warrior
  with a shield for Europe. Stat points spent, masteries at the level's cap, every skill row the
  masteries allow, plain gear of the level on every slot, 500 health and 500 mana potions, return
  and resurrection scrolls.
- The bots are played by `obot fleet` (oBot's `docs/FLEET.md`): they buff, attack with skills,
  pick gold up, drink, and read a resurrection scroll when they die. They do not walk back from
  town or buy potions: a bot out of scrolls above level 10 stays in town, a bot out of potions
  stops drinking.
- `swarm probe` runs beside the crowd: one more character somewhere quiet that clicks four times a
  second and times the server's answer.

## The measurement (2026-12-19)

One machine held the server, its Postgres and the bots: 16 cores (32 threads), 32 GB, shared with
other work. So the bots' own load competes with the server's from about 1,000 bots up, and the
last column of the first table says when the bot side fell behind. The server ran with the flags
of a full world (`-full-map`, monster AI, aggro and battle on, 67,273 monsters). Each step: bots
logged in at 50 a second, 30 s to settle, then 120 s measured from the server's `/metrics` and the
fleet's own counters. Levels 1-100, seed 7.

Four builds, the same seed, bots and spots: v0.1.766, v0.1.767, v0.1.767 with this round's first
two fixes, and that with the ground items' window ("+ item window", the third fix below).

| build | bots | in world | server CPU (cores) | RSS MB | goroutines | packets out /s | MB out /s | DB queries /s | DB avg ms | probe p50 ms | probe p99 ms | probe max ms | worst loop (p99 <= ms) | loop overruns | sessions the server closed | bot drops | kills /bot/min | deaths | fleet CPU (cores) | fleet pass avg ms | fleet late passes |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| v0.1.766 | 100 | 100 | 0.21 | 501 | 347 | 2614 | 0.10 | 1990 | 0.13 | 0.13 | 0.25 | 0.25 | potions 50 | 0 | 0 | 0 | 3.82 | 55 | 0.03 | 0.20 | 0 |
| v0.1.766 | 250 | 250 | 0.59 | 709 | 826 | 14346 | 0.48 | 5165 | 0.13 | 0.12 | 3.94 | 3.94 | potions 100 | 0 | 0 | 0 | 3.73 | 120 | 0.14 | 0.87 | 0 |
| v0.1.766 | 500 | 498 | 1.45 | 879 | 1616 | 53378 | 1.74 | 9977 | 0.20 | 0.12 | 2.05 | 2.05 | potions 500 | 0 | 11 | 9 | 3.63 | 237 | 0.49 | 3.37 | 0 |
| v0.1.766 | 1000 | 997 | 4.57 | 1127 | 3152 | 207497 | 6.64 | 20203 | 0.40 | 0.18 | 4.19 | 4.19 | potions 2500 | 184 | 47 | 47 | 3.63 | 418 | 2.03 | 15.61 | 0 |
| v0.1.766 | 2000 | 2000 | 6.90 | 1462 | 6629 | 355045 | 11.28 | 27859 | 0.72 | 93.36 | 1045.79 | 1045.79 | potions >10000 | 420 | 0 | 0 | 1.60 | 1418 | 7.44 | 49.58 | 6104 |
| v0.1.767 | 100 | 100 | 0.21 | 501 | 347 | 2485 | 0.09 | 1981 | 0.15 | 0.13 | 0.27 | 0.27 | potions 50 | 2 | 0 | 0 | 3.64 | 33 | 0.03 | 0.15 | 0 |
| v0.1.767 | 250 | 250 | 0.55 | 714 | 819 | 13508 | 0.46 | 5128 | 0.13 | 0.12 | 0.81 | 0.81 | potions 100 | 0 | 0 | 0 | 3.48 | 114 | 0.14 | 0.83 | 0 |
| v0.1.767 | 500 | 497 | 1.39 | 888 | 1608 | 53110 | 1.73 | 10281 | 0.19 | 0.12 | 4.15 | 4.15 | potions 500 | 0 | 23 | 21 | 3.60 | 223 | 0.50 | 3.25 | 0 |
| v0.1.767 | 1000 | 998 | 4.13 | 1111 | 3248 | 200604 | 6.42 | 19810 | 0.41 | 0.15 | 3.76 | 3.76 | potions 2500 | 165 | 27 | 27 | 3.50 | 373 | 2.00 | 15.18 | 0 |
| v0.1.767 | 2000 | 1982 | 6.31 | 1465 | 6547 | 342348 | 10.93 | 28282 | 0.72 | 124.75 | 1213.85 | 1213.85 | potions >10000 | 642 | 1012 | 1126 | 1.52 | 1985 | 7.90 | 52.28 | 8810 |
| v0.1.767 | 3000 | 2758 | 6.00 | 1675 | 8965 | 267814 | 9.09 | 27548 | 0.73 | 810.26 | 2014.82 | 2014.82 | mover >10000 | 346 | 5321 | 5617 | 0.67 | 2321 | 8.47 | 49.24 | 11142 |
| v0.1.767 + fixes | 1000 | 1000 | 3.74 | 1021 | 3245 | 201123 | 6.45 | 20059 | 0.31 | 0.14 | 8.58 | 8.58 | potions 1000 | 26 | 0 | 0 | 3.57 | 420 | 1.66 | 13.77 | 0 |
| v0.1.767 + fixes | 2000 | 2000 | 6.21 | 1471 | 6679 | 349726 | 11.10 | 27835 | 0.73 | 144.11 | 987.37 | 987.37 | potions >10000 | 648 | 0 | 0 | 1.47 | 1980 | 8.51 | 55.22 | 10555 |
| + item window | 1000 | 1000 | 1.88 | 1001 | 3145 | 6998 | 0.37 | 20497 | 0.30 | 0.13 | 2.55 | 2.55 | potions 1000 | 17 | 0 | 0 | 3.65 | 395 | 0.14 | 0.83 | 0 |
| + item window | 2000 | 2000 | 3.66 | 1262 | 6359 | 16745 | 0.81 | 38397 | 0.34 | 0.13 | 1.97 | 1.97 | potions >10000 | 178 | 0 | 0 | 3.18 | 1158 | 0.32 | 0.95 | 0 |
| + item window | 3000 | 3000 | 5.38 | 1504 | 9417 | 29183 | 1.29 | 53366 | 0.35 | 0.15 | 12.63 | 12.63 | potions >10000 | 570 | 0 | 0 | 2.57 | 2567 | 0.52 | 1.59 | 0 |

The loops and the handlers (a handler's time includes its waits for a lock, a database connection and a full send queue, so its "cores" column is handler-seconds a second, not CPU):

| build | bots | monster_ai avg ms | monster_ai cores | monster_aoi avg ms | potions avg ms | regen avg ms | status avg ms | combat handler avg ms | combat handler p99 <= ms | combat handler cores | item handler cores | GC pause max ms | sched latency p99 ms |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| v0.1.766 | 100 | 2.999 | 0.030 | 0.098 | 22.942 | 2.276 | 2.205 | 1.313 | 10.000 | 0.077 | 0.040 | 0.17 | 0.92 |
| v0.1.766 | 250 | 8.377 | 0.084 | 0.276 | 67.946 | 5.814 | 4.985 | 1.315 | 10.000 | 0.204 | 0.103 | 0.65 | 0.92 |
| v0.1.766 | 500 | 17.194 | 0.172 | 0.623 | 184.767 | 17.783 | 10.310 | 1.766 | 25.000 | 0.585 | 0.301 | 1.64 | 0.92 |
| v0.1.766 | 1000 | 39.598 | 0.396 | 2.207 | 803.995 | 72.339 | 42.636 | 4.480 | 50.000 | 2.773 | 1.322 | 4.92 | 10.49 |
| v0.1.766 | 2000 | 1318.873 | 0.999 | 17.354 | 48109.653 | 21950.856 | 1397.149 | 180.856 | 2500.000 | 306.965 | 151.134 | 10.13 | 10.49 |
| v0.1.767 | 100 | 2.973 | 0.030 | 0.096 | 22.819 | 2.532 | 2.649 | 1.522 | 10.000 | 0.087 | 0.047 | 0.17 | 0.92 |
| v0.1.767 | 250 | 8.373 | 0.084 | 0.289 | 68.634 | 5.913 | 4.911 | 1.294 | 10.000 | 0.197 | 0.108 | 0.18 | 0.92 |
| v0.1.767 | 500 | 16.951 | 0.169 | 0.667 | 184.804 | 16.529 | 11.290 | 1.762 | 25.000 | 0.568 | 0.301 | 1.84 | 0.92 |
| v0.1.767 | 1000 | 39.009 | 0.390 | 2.376 | 793.371 | 72.368 | 41.307 | 4.151 | 50.000 | 2.578 | 1.258 | 3.44 | 10.49 |
| v0.1.767 | 2000 | 411.991 | 1.002 | 17.491 | 40090.993 | 28827.063 | 2241.548 | 257.798 | 2500.000 | 429.543 | 176.591 | 42.57 | 10.49 |
| v0.1.767 | 3000 | 985.914 | 0.965 | 26.074 | - | 83287.044 | 20172.562 | 578.420 | 5000.000 | 1040.646 | 253.875 | 57.40 | 10.49 |
| v0.1.767 + fixes | 1000 | 37.233 | 0.372 | 1.980 | 646.707 | 57.456 | 27.838 | 3.097 | 50.000 | 1.967 | 0.927 | 2.03 | 10.49 |
| v0.1.767 + fixes | 2000 | 525.185 | 1.001 | 16.915 | 84969.246 | 20652.015 | 2156.646 | 286.077 | 2500.000 | 474.426 | 176.308 | 16.33 | 10.49 |
| + item window | 1000 | 31.308 | 0.313 | 1.851 | 614.811 | 55.613 | 21.982 | 2.884 | 50.000 | 1.873 | 0.844 | 0.46 | 0.92 |
| + item window | 2000 | 60.534 | 0.605 | 4.321 | 3022.988 | 486.342 | 62.711 | 5.234 | 100.000 | 6.874 | 3.890 | 0.71 | 0.92 |
| + item window | 3000 | 88.215 | 0.883 | 7.703 | 10076.634 | 2677.330 | 98.286 | 8.278 | 100.000 | 17.509 | 11.880 | 1.63 | 0.92 |

Columns: "sessions the server closed" are handler errors (the ground-item list, below); "bot drops"
is what the fleet saw. "worst loop" is the slowest periodic loop and the histogram bucket its 99th
percentile fell in.

### What v0.1.767 changed, at 1,000 bots

A 30 s CPU profile of each build at the same step:

| | v0.1.766 | v0.1.767 |
|---|---|---|
| CPU in the profile | 146.6 s (4.9 cores) | 133.8 s (4.4 cores) |
| `monsterWatchers` (who hears about a blow on a monster) | 7.73 s (5.3 %) | 0.07 s |
| `world.EntitiesInZone` | 5.49 s | 1.65 s |
| `performAttack` | 6.40 s | 3.18 s |
| garbage collector (`gcBgMarkWorker`) | 7.47 s | 4.16 s |
| writing to sockets (`writeLoop`) | 65.7 s (45 %) | 64.0 s (48 %) |
| server CPU over the 120 s | 4.57 cores | 4.13 cores |

v0.1.766 read every player of the zone for each blow on a monster, and under `-full-map` the zone
is the whole world; v0.1.767 reads only the players whose window holds the monster. That cost is
gone: about a tenth of the server's CPU at 1,000 hunters, and it grew with the square of the
crowd. Answer times and the highest step held are the same for both builds, because something
larger limits both (next section).

### The server on a machine of its own

v0.1.767 on a 10-core Apple M4 with its Postgres, behind the connection filter, the bots on another
machine over the local network. 120 s a step, levels 1-100, nobody else online. No probe ran here.

| bots | in world | server CPU (cores) | heap MB | packets out /s | SQL statements /s | SQL avg ms | kills /bot/min | sessions the server closed | bot drops | potion pass avg ms |
|---|---|---|---|---|---|---|---|---|---|---|
| 50 | 50 | 0.28 | 370 | 760 | 1,004 | 0.22 | 3.57 | 0 | 0 | 18 |
| 200 | 200 | 0.60 | 514 | 8,830 | 4,153 | 0.21 | 3.62 | 0 | 0 | 47 |
| 500 | 500 | 0.95 | 583 | 49,700 | 10,008 | 0.24 | 3.42 | 0 | 0 | 92 |

Logins took 8-14 ms at the median and 59 ms at the worst. The same growth of the packets shows:
ten times the bots, sixty-five times the packets.

## The limit, and why

v0.1.766 and v0.1.767 are comfortable to 500 bots, hold 1,000, and fail at 2,000 (the probe's
median answer goes from 0.15 ms to about 100 ms, its p99 over 1 s; kills per bot fall by more than
half). With the ground items' window (fixed below) the server answers at 3,000 as it does at 100,
and what gives first is the potion pass.

**Ground items were told to the whole world (fixed in this round, below).** A drop, a pick-up, the pick-up motion, the end of an
owner's 30 s and an expiry each go to every session of the item's zone, and under `-full-map`
that is everyone. Packets out per second, v0.1.767:

| bots | all packets out | item appeared (0x006c) | item gone (0x006d) | pick-up motion (0x3036) | owner released (0x006e) | everything else |
|---|---|---|---|---|---|---|
| 100 | 2,485 | 704 | 593 | 593 | 114 | 481 |
| 250 | 13,508 | 4,142 | 3,803 | 3,533 | 732 | 1,298 |
| 500 | 53,110 | 17,037 | 15,782 | 14,555 | 2,795 | 2,941 |
| 1,000 | 200,604 | 66,327 | 60,342 | 57,064 | 10,280 | 6,591 |

Twice the bots, four times the packets: at 1,000 bots 97 % of what the server sends is ground-item
news for players who cannot see the item, and writing it is nearly half of the server's CPU. Every
other message grows in step with the crowd.

The same four messages with the items' window, per second:

| bots | all packets out | item appeared (0x006c) | item gone (0x006d) | pick-up motion (0x3036) | owner released (0x006e) | everything else |
|---|---|---|---|---|---|---|
| 1,000 | 6,998 | 123 | 115 | 87 | 12 | 6,661 |
| 2,000 | 16,745 | 316 | 298 | 204 | 34 | 15,893 |
| 3,000 | 29,183 | 498 | 471 | 294 | 57 | 27,863 |

At 1,000 bots the server sends 6,998 packets a second where it sent 201,123, and uses 1.88 cores
where it used 3.74; at 2,000, 16,745 where it sent 349,726, 3.66 cores where it used 6.21, and the
probe's median answer is 0.13 ms where it was 144 ms (p99 1.97 ms where it was 987 ms). The bots'
own cost fell with it: the fleet used 0.32 cores for 2,000 bots where it used 8.5, so from this
build on the bot side no longer competes with the server on the shared machine.

**The potion pass is one after another.** `potionQueueTick` steps each drinking character in turn,
with two store reads and a stats build each (about 0.8 ms): 23 ms a pass at 100 bots, 185 ms at
500, 794 ms at 1,000. Its period is one second, so from about 1,200 characters with a potion
running the pass is late and potions land late. Not changed: its order is documented and tested.
With the items' window this is the first thing to give: the pass takes 0.6 s at 1,000 bots, 3.0 s
at 2,000 and 10 s at 3,000, so a potion's later steps land seconds late, bots die more (1,158
deaths in the 120 s at 2,000, 2,567 at 3,000) and kills per bot fall from 3.65 a minute at 1,000
to 3.18 at 2,000 and 2.57 at 3,000. The server still answers a click in 0.15 ms at 3,000.

**Twenty SQL statements a bot a second.** At 1,000 bots 19,800 statements a second: 7,600 reads of
`equipment_slots` and 6,600 of `characters` (each blow and each stats push reads the character and
what it wears). The stores pool (32 connections) had 308,000 waits for a connection by the end of
that step. `OPENSRO_PG_MAX_CONNS` raises the pool; a cache of the worn gear would remove most of
the reads. Not changed. With the items' window: 38,400 statements a second at 2,000 bots and
53,400 at 3,000, still 0.35 ms each, but handlers spent 818 s of the 120 s at 2,000 waiting for one
of the 32 connections (3,128 s at 3,000).

## Fixed in this round

- **The ground-item list closed the session that asked.** The answer to `OpGroundItemList` named
  every item of the zone; with a crowd hunting it passed a frame's 32,767 bytes, the frame writer
  refused it and the session was closed (23 sessions in 120 s at 500 bots, 1,012 at 2,000, each
  bot then logging in again and asking again). The answer is now the whole list when it fits and
  the nearest items that fit when it does not. After: no session closed at 1,000 or at 2,000 bots, and all 2,000 stay in the world.
- **The database pool closed and reopened its connections.** The pool kept at most half of its
  connections idle, so a busy server closed one on every release above the half and opened another
  a moment later: 33,375 connections closed by the end of the 1,000-bot step. Every connection may
  now stay idle; a quiet pool still shrinks after five minutes. After, at 1,000 bots: none closed, the average statement 0.31 ms where it was 0.41, the time spent waiting for a connection halved (55 s where it was 111 s in the 120 s), server CPU 3.74 cores where it was 4.13, the potion pass late 26 times where it was 165. At 2,000 bots the pool itself is a wall: handlers wait for one of its 32 connections about 600 at a time.
- **Ground-item news goes to the players who can see the item.** An item's appearing, its
  removal, the pick-up motion and the owner's release went to every session of the zone. They now
  go to the sessions whose window holds the item's cell -- the monsters' window, 3 x 3 blocks of
  320 units -- and the list names the window's items. A player who walks is sent the items of the
  cells its window gains (marked as lying there already, so the client shows them without the drop
  sound) and the removal of those in the cells it loses. Who may pick an item and the owner a
  viewer is shown are unchanged. `docs/protocol/ground_items.md`, "Who is told";
  `server/internal/session/groundaoi.go`. After: the tables above. Not measured: a crowd that
  walks. These bots fight where they stand, so the enter and leave messages a walking player is
  owed were exercised by the unit tests, not by this load.

## Running it

    swarm up -hunt -data /path/to/data -obot /path/to/obot -addr 127.0.0.1:15779 \
        -pg "$DSN" -prefix hunta -n 500 -levels 1-100 -seed 7 -rate 50
    swarm status -prefix hunta
    swarm down -pg "$DSN" -prefix hunta

`up` prints the bots by region and monster and writes `WHERE.txt` (one line a bot: level, build,
region, monster, minimap X and Y) in the profiles directory. `down` stops the fleets, removes the
profiles and deletes exactly the accounts `prefix0000..` and every row that names them.

A server behind a filter that limits connections or accounts by address will turn most of a crowd
from one machine away; the summary line counts the refused logins and names the reason.
