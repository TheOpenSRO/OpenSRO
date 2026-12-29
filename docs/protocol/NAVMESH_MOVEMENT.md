# How the client moves a character on its navigation meshes

Recovered 2026-09-19 from `sro_client.exe`'s own code (the decompiled dump on the render box,
`/var/tmp/decomp_client`, plus `objdump` where the decompiler dropped a register), and measured
against every object navigation mesh the object index names. This is the rule
`client/scripts/nav/nav_walk.gd` implements; the formats themselves are in
[NVM_FORMAT.md](NVM_FORMAT.md) (terrain) and [BMS_FORMAT.md](BMS_FORMAT.md) (objects).

## The functions

| Address | Name (RTTI / this project's) | Role |
|---|---|---|
| `0x4047a0` | `CRTNavMeshTerrain::vslot_002` | The move. Walks the terrain cell by cell; for the cell's object instances runs the per-instance test; if the mover is on an object, runs only that object's walk (or the terrain's too — see the "event" byte). |
| `0x404060` | `RTNavMeshTerrain::FUN_00404060` | Per-instance test: transforms the move into the instance's local frame (`+0x60..+0x98`, the inverse world matrix), calls the object navmesh's `vslot_002`, transforms back, and handles the flags it returns (bit 4 = now on this instance; bit 2 = a linked edge, resolved through the instance's link list at `+0xa0`). |
| `0x44b500` | `CRTNavMeshObj::vslot_002` | Dispatch: if the mover's current cell belongs to this object → the in-object walk; else → the entry test. |
| `0x44a790` | `RTNavMeshObj::FUN_0044a790` | **Entry test** for a mover not on the object. |
| `0x44add0` | `CRTNavMeshObj::FUN_0044add0` | **In-object walk**, recursive cell to cell. |
| `0x4489b0` | the object navmesh deserializer | Reads the `.bms` collision section into runtime cells (0x8c bytes) and edges (0x3c bytes); the edge's file flag byte is stored as-is at edge `+0`. |
| `0x45db20` | edge cell accessor | `GetCell(0)` = `cell_from` (`+0xc`), `GetCell(1)` = `cell_to` (`+0x10`). |

The position the walk carries is `{cell*, instance*, u16 region, x, y, z}`: the character is
**always either on the terrain (`instance == 0`) or on exactly one object instance**, and the
client remembers which. Nothing is inferred from height.

## The entry test (mover on the terrain, `0x44a790`)

For every outline edge in the object's lookup grid along the move, **skipping edges whose flag
has bit 4 (`0x10`) set**, find the nearest crossing (a plain 2D segment test, `0x447b30`). At
that edge:

```
if (flags & 0x80)  result |= 0x80  (+0x100 if the object's +0x98 has bit 3); the hit point is
                                    recorded in a global -- not a movement effect
if (flags & 0x20)  result |= 0x08
if (flags & 0x01 && collide_mode)   -> BLOCKED: position = the crossing pushed 0.01 along its
                                       nearer corner's direction; result |= 1; stay on the terrain cell
else                                -> ENTER: position = the crossing; result |= 4;
                                       the object's cell becomes the current cell
```

There is **no height test anywhere in it**. A character steps onto an object at whatever height
its cell has. Walking *under* something is expressed by the `0x10` flag, not by geometry.

## The in-object walk (mover on the object, `0x44add0`)

From the current cell, test the move against the cell's three edges (minus the one just
crossed). At the first crossed edge, with `bVar5 = flags`:

**A cell's three edges are its own slots (round 644, READ).** The deserializer
(`RTNavMeshObj::FUN_004489b0`) hands every edge, outline list first and in file order, to its
`cell_from` cell and, when `cell_to != 0xFFFF`, to its `cell_to` cell through
`RTNavMeshObj::FUN_0045dcf0`, which appends the edge pointer to the cell's slot list at `+0x28`
while the count at `+0x24` is below 4. The walk reads slots 0..2 (`CRTNavCellTri::FUN_0045dec0`,
the loop counter `iVar11` 0..2), skips the edge it came in by (`param_8`), and on an open internal
edge recurses into `CRTNavCellTri::FUN_0045ded0` -- the edge's other cell. So a mover on an object
meets **only the edges of the cells its walk passes through**. Nothing of the object that is not
connected to the mover's cell is tested -- which matters wherever one mesh holds parts that
overlap in plan: `oas_tarim_rob_s_brid`'s navigation mesh is a deck at y 620 and a sealed pier
footprint (outline `0x03`) on the canyon floor at y 156 directly beneath it. The crossing test is
`FUN_00447b30` (returns 2 for a crossing within both segments, ends included).

```
event gates:     the wide-record extra byte of the edge (+0x38) and of the cells (+0x8b) is
                 checked against the region's event state when its 0xc0 bits are set
                 (0x44a720) -- fortress gates, dungeon doors; can return BLOCKED
if (bVar5 & 0x80) / (bVar5 & 0x20)  -> as above
if (bVar5 & 0x04)  INTERNAL edge:
    if (bVar5 & 0x02) and GetCell(0) == current   -> BLOCKED   (value 2: blocks the cell_from side)
    if (bVar5 & 0x01) and GetCell(1) == current   -> BLOCKED   (value 1: blocks the cell_to side)
    else                                          -> recurse into the neighbouring cell
else               OUTLINE edge:
    if (bVar5 & 0x08)  result |= 2 and the edge's index is looked up in the object's link
                       list (a linked edge -- the mover hands over to the linked object)
    if (collide_mode && (bVar5 & 0x12))           -> BLOCKED   (value 2, or 0x10: no exit here;
                                                     collide_mode is 1 on every walk, below)
    else                                          -> EXIT: result |= 0x10, position = the
                                                     crossing pushed 0.01 out; back on the terrain
```

**`collide_mode` is 1 on every walk the client makes (round 644 review, READ).** It is the
in-object walk's `param_6` and the entry test's `param_5`, both `CRTNavMeshObj::vslot_002`'s
`param_3`. That arrives unchanged from the caller's second argument through the terrain walk
(`CRTNavMeshTerrain::vslot_002` 0x4047a0 pushes its `[ebp+0xc]` as the per-instance test's fourth
argument at 0x404916, 0x404c8d and 0x40511f), the per-instance test (0x404060 pushes its fourth
stack argument as the object walk's second at 0x4041e3), the dungeon walk (0x43f477) and the
region manager (`CRegionManagerBody::vslot_012` 0x412660 pushes its `[ebp+0xc]` at 0x412914).
Every one of the nine calls through the region manager at `0x111a02c` (slot 0x30: 0x5068c3,
0x77b791, 0x9e0ba3, 0x9e0fe0, 0x9e111e, 0x9e12ca, 0x9ed472, 0xa5101c, 0xa54e97) pushes **1** as
that argument, and the no-slide stop `FUN_004045f0` pushes 1 itself (0x4046f5). So `0x02`/`0x10`
outline edges always hold a player in, and a cell whose reachable outline is all `0x02`/`0x10` is
one a player cannot walk out of (`walk_probe --reach` names them).

The two `GetCell` selectors were read off the disassembly (`44b1d5: xor eax,eax` before the
first `call 0x45db20`, `44b1f3: mov eax,1` before the second); the decompiler had dropped them.

**Only the object's own edges are tested while on it.** `vslot_002` at `0x404c71` reads one byte
of the object navmesh, `+0x94`: when it is 0 the move calls the per-instance test for the current
instance alone; when it is 1 it first runs the whole terrain walk with the current instance
excluded (so the terrain's walls and every other object still apply), then the instance's own.
The deserializer sets that byte to 1 at `0x449395`/`0x4495d9` when the collision section's event
list holds a five-character name equal to `"event"` (`0xe14e04`) or `"EVENT"` (`0xe14e0c`) —
exactly those two spellings.

Constants read from `.rdata`: the push distance is the double `0.01` at `0x00e1b820`; the
region span `1920.0` (double) at `0x00e1b800`; the double `1.0` at `0x00e1b7f0` and a float
`1.0` at `0x00e1b7f8` (a same-instance-across-regions distance check, `|Δpos|² > 1` → refuse).

## What the flags mean, then

| bit | value | meaning |
|---:|---:|---|
| 0 | `0x01` | blocks a mover on the edge's `cell_to` side (for an outline edge: from outside — the wall as seen by someone walking in) |
| 1 | `0x02` | blocks a mover on the edge's `cell_from` side (from inside — the wall as seen from the object) |
| 2 | `0x04` | internal edge: joins two cells of the same object |
| 3 | `0x08` | linked edge: stitched to another object's edge (`MapObject.linked_edges` in the `.nvm`) |
| 4 | `0x10` | ignored by a mover who is not on the object; a wall for one who is — the underpass flag |
| 5 | `0x20` | reported upward as result bit 3; no movement effect found |
| 7 | `0x80` | reported upward as result bit 7 and the hit point recorded; no movement effect found |

So `(flags & 3) != 0`, the test [NVM_FORMAT.md](NVM_FORMAT.md) recovered for the terrain, is
"blocked from at least one side"; on object meshes the two bits are used separately.

## Measured over the whole object index

`client/tools/sweep_object_edge_flags.gd`, run against the real `Data.pk2`/`Map.pk2` on
2026-09-19: 2,858 objects, 2,043 with a navigation mesh.

| outline edges (62,120) | | | internal edges (90,018) | | |
|---|---:|---:|---|---:|---:|
| `0x00` open — a doorway | 3,320 | 5.3% | `0x04` open | 84,805 | 94.2% |
| `0x01` | 76 | 0.1% | `0x05` one-way | 13 | |
| `0x03` wall both ways | 50,401 | 81.1% | `0x06` one-way | 12 | |
| `0x08` linked | 242 | 0.4% | `0x07` wall between two cells | 3,402 | 3.8% |
| `0x10` underpass | 553 | 0.9% | `0x14` | 214 | 0.2% |
| `0x18` | 8 | | `0x84` | 60 | 0.1% |
| `0x80` | 296 | 0.5% | `0x86` | 1 | |
| `0x83` wall | 7,168 | 11.5% | `0x87` wall | 1,511 | 1.7% |
| `0x88` | 2 | | | | |
| `0x90` | 54 | 0.1% | | | |

484 objects have at least one open outline edge (can be walked onto); 1,559 are sealed. The
shapes are what the rule predicts: Jangan's shops have one to three doorways against dozens of
walls (`cj_weapon.bsr` 3 open / 31 wall, `cj_armo.bsr` 1 / 44, `cj_luxury.bsr` 2 / 23), the
palace interior ten (`cj_pal_indoor.bsr` 10 / 56), the palace stairs two each (foot and head),
the bamboo trees six open and no walls (a patch you walk over), and the city walls carry the
underpass flag exactly where their walkway crosses a gate (`cj_s.bsr` 121 walls, 21 `0x10`;
`cj_w.bsr` 202 / 26; `cj_e.bsr` 233 / 16).

The `"event"`/`"EVENT"` marker is on 59 objects, all fortress-war structures, dungeon doors and
arena start pads (`barricade_*`, `fort_gate`, `guard_tower`, `togui_door0*`, `colosseum_start0*`,
`bagh_masin_*_door`) — dynamic structures dropped onto the terrain, where the terrain's own walls
must keep applying. No static town object carries it. The 115 objects that name any event at all
otherwise name fortress structure positions (`structure_pos_ja_defensive_01_r0`) and gates
(`gate_jinsi_out`), which the `0xc0`-bit event gates above refer to.

## Confirmed by walking real Jangan

`client/tools/walk_probe.gd` builds region 97/168's graph from the real files and walks it,
printing every doorway and wall (headless, ~10 s a run). Against the weapon shop
(object 33, `cj_weapon`):

- from the terrain north of it, heading south: **onto** the shop through its open north edge at
  z = 1542, across its floor at y 4.6–4.7, **off** through its open south edge at z = 1404, back
  on the terrain, no wall met;
- on its floor heading east: wall at x = 57.3 (its east wall, flag 3), stopped;
- from the terrain east of its walled yard, heading west: wall at x = 220, stopped **on the
  terrain**. This is the case the old height-inferred rule got wrong — the yard floor sits within
  reach, so it lifted the character through the wall onto it, and the yard's walls then held them.

## Which mesh is the navigation mesh (round 644, READ)

The map loader switches on the last letter of the object index's path (`FUN_0042ce60`): `.cpd`
-> `MapLoader::FUN_0042bc00`, `.bsr` -> `MapLoader::FUN_0042c4a0`, `.bms` -> `FUN_0042cbc0`.
For a `.bsr`, `FUN_0042c4a0` reads the header (`FUN_0043bfb0`: the 12-byte magic then fifteen
words) and tests the word at **file offset 0x28** (`mov edi,[esp+0x5c]` at `0x42c73d` against the
buffer pushed as `esp+0x2c`; the decompiler shows the wrong local). Zero: no navigation mesh.
Otherwise it seeks there, reads one length-prefixed string (`FUN_0043c250`) -- the path that opens
the bounding-box block, the "mesh path" BSR_FORMAT.md lists before the bounding box -- and hands it
to `FUN_0042cbc0`, which opens it through the loader's file manager (loader `+0x28`, vtable
`+0x28`, prefixed with `data\` when the loader's `+0x14` is 0), returns 0 when the open fails,
and otherwise reads that `.bms`'s 0x3c-byte header and deserializes the collision section at its
word 0x28 (0 there: no mesh), with its word 0x38 as the record-size bits.

**An empty path is passed on, not refused (round 644 review).** Three `.bsr` files carry a
non-zero word 0x28 that points at a length of 0 -- `euro_esteuro_ph_box2` (word 140),
`alex_minga07` (132), `alex_fstair02` (133), MEASURED -- and nothing between the string read and
the call tests it, so the client calls `FUN_0042cbc0("")` and opens `data\` (READ). What the
open does with that directory name is **not read**: the file manager is GFXFileManager.dll, not
`sro_client.exe`. `NavObjectSource` gives the three no mesh (INFERRED: a directory is not a
file). It reaches no walk either way: no `.nvm` places any of the three (MEASURED). **One mesh.** Rounds 505-643
merged the collision sections of every mesh the `.bsr` lists; `client/tools/navmesh_source_census.gd`
over Data.pk2's `navmesh\object.ifo` (3,268 entries) finds that agreed on 2,039 objects and
differed on 4 (`NavObjectSource`, `client/scripts/nav/nav_object_source.gd`, names them). The graph
now loads the one mesh.

## Census: edges the old rule met from the wrong part (round 644, MEASURED)

`client/tools/nav_phantom_census.gd` counts, over every object navigation mesh, the (cell, edge)
pairs where an edge that is not one of the cell's own slots crosses the cell's interior in plan
and would have stopped (phantom wall) or unseated (phantom exit) a mover there under the
pre-644 all-edges rule. See WORLD_ISSUES.md's six-hundred-and-forty-fourth round for the counts.

## The step (round 1282, READ)

One call of the region manager's slot 12 (c:0x412660, s:0x98b300) moves a record in a straight line. The
record is `{cell, object, region, x, y, z}`, all coordinates 32-bit floats, region-local.

**On the ground** (c:0x4047a0, s:0x9a0710), up to 7 cells a step:

1. Every object the cell lists is asked first (the entry test), for the part of the way inside the cell. The
   nearest crossing wins. An object that lets the mover on takes over the record there.
2. An object that stops the step: for the careful mover (the player's own character and pets) the ground is walked
   up to the contact first, and anything it meets there refuses the step. Everybody else takes the contact.
3. Then the cell's own four sides, in the order highest z, highest x, lowest z, lowest x; several edges can lie
   on a side. A blocking one stops the step at the crossing, moved up to 0.2 toward the cell's centre. When an object
   is met on that short way, the step is refused.
4. An open side leads into the next cell, for the careful mover after the same check of the new cell's objects.
5. The end's height is the ground's there: of the two triangles of its 20-unit tile.

**The contact with an object's edge** is the crossing plus 0.01 along the direction the edge's nearer corner carries (the
byte behind each vertex: an angle of 1/256 turn; x its cosine, z minus its sine), not along the edge's normal.

**On an object** (c:0x44add0) the walk goes from cell to cell through the edges of the cell it is in. Off an open
outline edge it is back on the ground, or, over a linked one (`0x08`), on the object the region's link list
names. A link across a region's side finds the object by its uid and home region in the next region's list;
one that is not there, or more than 1 away in height, refuses the step.

**Over a region's side** the coordinates move by 1920 and the walk goes on in the next region's cell.

**In a dungeon** (c:0x43f390) the walk starts in the record's room, goes through stitched edges
([dungeon.md](dungeon.md)), and asks the rooms of the 200-unit cube around the point.

**Refused or blocked.** A refused step (`0x10000000`) leaves the mover where it was. A blocked one (bit 0) ends at the
contact. The client ends the movement on both (c:0x9e0fff); the server's mover tries again on its next tick
after a refused one (s:0x485740).

**Placing a named point** (c:0x9e11e0): a mover with a record walks there in one step. If a wall is between, the point
resolve takes the surface nearest the named height (c:0x403dd0).

## OpenSRO's walk

`server/internal/navmesh` (`Step`, `WalkFrom`) and `client/scripts/nav/nav_walk.gd` are the same port of the
step above, field and dungeon. The record is carried from step to step on both sides. The data for the server comes
from `server/cmd/export-navmesh`.

MEASURED with recorded results of the step above (`navstuck -replay`): all of 20,899 walks in the field and all of
3,217 in dungeons end within 0.01 of them, blocked or not as recorded, on the same footing. The client's port gives the
same for the samples replayed on it (`client/tools/walk_replay.gd`).

OURS:

- A leg is cut into steps at the regions' sides and where an object is near. The original's steps are as long as the tick.
- After a refused step the server's walk tries shorter ones (0.71, 0.43 and 0.19 of a unit) in place of
  the original's next tick.
- A footing without a record (a login, a position from the database) is the point resolve's.
- A region that isn't loaded has no walls.

### The event gates (rounds 1286, 1288)

READ. A cell's extra byte and an edge's name an event of the mesh in their low 6 bits; 0x40 sets it off on the way from a
lower cell number to a higher (the outside is -1), 0x80 on the way back (c:0x44a720). Coming from outside (c:0x44a790) the
edge's event is asked, then the edge's own blocking, then the cell's event; an event that refuses leaves the mover where
its step began. Inside (c:0x44add0, s:0x9b5380) the crossed edge's is asked, then the cell's that is left, as a way out, and
then the next cell's, as a way in, unless both cells are of the same event; a refusal stops the mover at the
crossing, 0.2 back into its cell.

Which zone (`eventzonedata`) an event is of: a name that ends in `_r` and a number is the zone's without that ending, the
number its turn in degrees (c:0x412120, c:0x4121e0). Any other event of a placed object that `navmesh\objectstring.ifo`
has under (region id << 16 | the object's number in its region) is that row's zone (c:0x413ca0, c:0x414820, c:0x411f60): the
fortresses' gates, barricades and headquarters have meshes that only say `EVENT`. The rest go by their names.

Who is refused (s:0x4aac00): at a zone whose object in the layer is off (a dungeon's trigger door), everybody, in or out.
Else only who comes in; at a zone of type 1 (heart, tower, defensive position, headquarters)
always, of type 2 (barricade) while it is built, of type 3 (gate) while it is shut. Who stands in it walks about and out.
Capture the Flag's two doors are of no type (0): the event itself refuses, in and out, until the door's key is taken
(s:0x5f1a70, s:0x6460c0); the client only who comes in (c:0x9e01c0).

What else hears it: a TELEPORT zone, either way (s:0x4ef480, [dungeon.md](dungeon.md)), and a trigger's
POSITION_EVENTZONE_IN and _OUT.

MEASURED on the real maps: all of the 8 gates, 54 barricades, 26 headquarters, 8 towers and 3 hearts, 47 of the 48
defensive positions and the 69 doors have such cells. The one without (`STRUCTURE_POS_JA_DEFENSIVE_17`) stops nobody.
2,762 walks at 196 closed zones from 16 sides: none came in; 6,239 of 6,240 ways out of them end as with the zone open.

`internal/navmesh/zones.go`, `record.go` (`way.stops`), `session/zonecross.go` (`zonesCrossed`), `nav_walk.gd` (`stops`),
`NavGraph.zone_of`, `World3D._zone_shut`.

