# Dev tools

None of these tools bundle or commit any game data; you point them at your own files. All need a
real (even if software/offscreen) GL context — run them under `xvfb-run` with
`LIBGL_ALWAYS_SOFTWARE=1` on a machine without a display, or drop `xvfb-run` if you're already on
a machine with a display. See each script's header comment for full usage.

`qa_shot.sh` — **the way to look at the world.** Runs the client against real pk2 archives, puts
the player at a given region-local spot, frames the camera, and collects the rendered frames. It
drives the QA hooks documented at the top of `client/scripts/World3D.gd` (`OPENSRO_QA_*`), which
also cover walking a heading, hiding meshes by name, reporting what the camera is pointing at,
sweeping a region for spots where a player would stand under the geometry, and firing rays through
a wall to see which arches are actually open.

Two things about it are worth knowing before you wait on a run:

**It uses the GPU when there is one.** Godot's Linux GL backend draws through GLX on X11 and Xvfb
has no DRI, so without help every frame is rasterised on the CPU and a screenshot costs minutes.
When `vglrun` and a readable `/dev/dri/renderD128` are both present the script routes GLX through
EGL on the render node instead, and says which path it took on stderr. If a log ever says
"falling back to software GL", something about the render node changed — that is worth fixing
before waiting on anything else.

**It draws with the renderer players run.** From round 693 that is Forward+ (Vulkan):
`project.godot` says `rendering_method="forward_plus"`, and `qa_shot.sh` and `perf_gate.sh` read
that line from the client copy they run, unless `RENDERER=gl_compatibility` (qa_shot) or
`--renderer` / `--ab-renderer` (the gate) says otherwise. Forward+ cannot present to Xvfb, so it
runs through `xwl_run.sh`, a private headless weston with Xwayland that RADV presents to directly
(docs/RENDER_BOX.md, "Vulkan (Forward+)"). Compatibility runs as before, through VirtualGL on Xvfb.
Each run repeats Godot's own banner on stderr: `qa_shot: ran Vulkan API ... - Forward+ - Using
Vulkan Device #0: AMD - AMD Radeon RX 7600 (RADV NAVI33)`. **`llvmpipe` there means the CPU** --
which is what a Forward+ run under plain Xvfb silently gets. From round 581 to 692 every box render
and every release was Compatibility. Before round 581, releases ran Forward+ while the box drew
Compatibility. Keep that in mind when reading an older round's picture against a tester's.
`scripts/project_settings_test.gd` fails if the setting stops applying.

**NPC talk renders need `--server` since round 727.** The talk menu is the server's interaction-id
set (`0xB045`); `OPENSRO_QA_TALK` without a server shows a gate's lines (built from its teleport
point) but an NPC's greeting and end line only. Round 725/726's offline recipes (`docs/rounds/
r725.md`) no longer show store or storage lines. A `--server` run needs the NPC table:
`OPENSRO_NPCPOS_CSV` and `OPENSRO_NPCS_CSV` (the server refuses `-npcpos-csv` without
`-npcs-csv`); `/var/tmp/r727/live.sh` on the box is a working recipe, with `/tp` to stand within
300 of the NPC, since `QA_AT` does not move the server's copy of the player.

**The Godot binary** (round 754; 4.7.2 the default from round 760, 4.8 from round 888). Every tool
runs `/opt/godot-bin/Godot_v4.8-stable_linux.x86_64` unless `GODOT_BIN` names another:
`GODOT_BIN=/opt/godot-bin/Godot_v4.7.2-stable_linux.x86_64` runs a revision from rounds 760-887 and
`GODOT_BIN=/opt/godot-bin/Godot_v4.2.2-stable_linux.x86_64` one from before round 760
(`remote_godot.sh`, `qa_shot.sh`, `crowd_run.sh`, `check_scripts.sh` and the two box tests);
`perf_gate.sh` runs `GODOT_BIN` on both sides, or `BASE_GODOT_BIN` on the base side only (a base on
any binary but 4.2.2 gets its own suffixed shared copy and cache: the unsuffixed ones on the box
were imported by 4.2.2), and `PERF_BOX_LOCK=/var/tmp/godot-lock/lock` holds the box lock around
each run. Use a lane's own `RENDER_DIR` and `GODOT_LOCK`: a copy imported by a newer Godot is
upgraded and must not be run by an older one again. A pre-888 base against this branch:
`BASE_GODOT_BIN=/opt/godot-bin/Godot_v4.7.2-stable_linux.x86_64 perf_gate.sh --base <rev>` (a
pre-760 one: `..._v4.2.2-...`).
The client runs the separate render thread from round 760 (`project.godot`); `CROWD_GODOT_ARGS=
"--render-thread safe"` gives a crowd boot the default one. `docs/rounds/r754.md` has the spike,
`docs/rounds/r760.md` the switch; round 888 (docs/WORLD_ISSUES.md) the move to 4.8.

**What a player saw, and for how long** (round 785). The movie writer reads every frame back
before the next one starts, so its frames say what each frame drew, never how long the screen
showed it -- and under the separate render thread presentation is the render thread's.
`QA_SHOT_REALTIME=1` runs `qa_shot.sh` in real time (no `--write-movie`; `--frames` still ends
it), and `QA_SHOT_XCAPTURE=<dir>` grabs the window as the X server shows it (`xcapture.sh`: xwd,
each grab named by its unix ns; `QA_XCAPTURE_START` / `_SECONDS` / `_SLEEP` bound it, ~4 ms a grab
at 640x360, ~0.9 MB each -- delete the directory after). `OPENSRO_QA_FRAMELOG=1` prints a
`QA FRAMELOG frame <n> unix <s> dt <ms> screen up|none` line a frame on the same clock, and
`xcapture_series.py <dir> <ref> [--from s --to s]` classifies each grab against a reference image
of the loading screen (`LS` = fraction of pixels within 8 of it; screen, world or black).
`/var/tmp/r785-load/rt*.sh` on the box are the round's recipes.

`OPENSRO_QA_WATER_SORT=1` (round 780) prints, at every `QA SHOT`, the transparent pass's order
for each region's terrain overlays and water as Godot computes it (`QA WATER SORT` / `QA WATER
ORDER` lines): a water surface "drawn before" an overlay patch is one that patch paints over.

**Ground flicker, the overlays' order** (round 786, "Ground textures no longer flicker" in
docs/WORLD_ISSUES.md). `overlay_sort_probe.gd` runs windowed (`xwl_run.sh -s 320x180 <godot>
--rendering-method forward_plus --rendering-driver vulkan --resolution 320x180 --path .
--script res://tools/overlay_sort_probe.gd`): six synthetic regions from the real builder, a still
camera, 300 invisible transparent quads of which six are hidden or shown a frame, and a
`PROBE RESULT ... frames_changed <n> distinct_pictures <n>` line -- any change is the overlays'
order moving. `OPENSRO_QA_OVERLAY_ORDER=tie` (any run) puts every overlay back at one priority, as
before the fix; `=desc` reverses the ranks (which pixels the order touches: `frame_ab.py` of a
`desc` and a default frame). `OPENSRO_QA_ALPHA_STIR=<n>[,<step>[,<toggle>[,<spread>]]]` puts n
invisible transparent walkers into a world run (QaAlphaStir; `OPENSRO_QA_ALPHA_STIR_SHOW=1` draws
them red). `ground_overlap_census.gd` (`OPENSRO_MAP_PK2_PATH`, `CENSUS_REGIONS="x,y;..."` or
`CENSUS_ALL=1`) counts the quads two or more overlays cover and each region's overlay surfaces.

`QA_SHOT_REAP=0` skips qa_shot's start-up kill of every Godot, Xvfb and weston on the box. Use it
with your own `GODOT_LOCK` in a lane, so another lane's runs survive. `frame_ab.py a.png b.png
[--box x,y,w,h]` (numpy + ImageMagick, on the box) prints how two frames differ: mean colour, luma
percentiles, the fraction of pixels off by more than 8 and 32, and white and black fractions. It is
the A/B measurement of round 693's renderer table.

`measure_alpha_cards.gd` (round 695) asks whether real cut-out textures keep their holes under the
renderer it runs on: each named `.ddj` is built through `DdjReader` as the game builds it, drawn
1:1 with the client's alpha test over magenta, and the magenta pixels counted against the CPU
decode's count (`ALPHA <file> dxt1|game ... expected cut <x> rendered cut <y> MATCH|DIFFERS`;
`dxt1` forces the pre-695 DXT1 upload). Run it windowed through `xwl_run.sh` (Forward+) or
VirtualGL (Compatibility); its header has the lines. `OPENSRO_QA_DXT1_KEEP=1` makes a whole run
keep DXT1 the old way, for a before picture; `OPENSRO_QA_UI_SCALE=<f>` runs the world at a UI
scale (a QA run starts past Boot, so at 1.0 otherwise), and `ViewportPixels:` lines in the log say
what each 3D preview renders at.

**The bloom under Compatibility** (round 707). `retail_bloom_box_test.sh <client dir> [out dir]`
runs on the box, under your lock, and fails if the Bloom row draws a black frame under
Compatibility: `measure_retail_bloom.gd` at 1280 x 720 with a depth-reading 3D pass (the world's
WorldFog is one, and it is what blacked the screen: RetailBloom's header), then the Jangan spawn
with Bloom off at start, stepped to on and off (the bloom must ADD light over the plain frame x
198/255: a pass that read a black screen keeps exactly that), and a second boot with Bloom off
stepped to Brightness 3 (the brightness pass reads the screen too). About 4 minutes.
Round 760 removed RetailBloom's 3D anchor (Godot 4.7.2 keeps the back buffer's colour) and
with it the `OPENSRO_QA_BLOOM_NO_ANCHOR` self-test. Run it after a change to
RetailBloom, WorldFog, the brightness pass or any 3D screen or depth read. A Compatibility frame
must be checked with a 3D view in the scene: round 702's canvas-only measurement passed while the
game drew black.

**Startup dominates, so batch the pictures.** Loading the region grid costs roughly 65 seconds
against 0.33 seconds a frame, so six pictures taken as six runs pays that cost six times. Use
`--shots` to visit several viewpoints in one boot, and `--radius` to load fewer regions when the
check only looks at one:

```
qa_shot.sh --out /var/tmp/tour --frames 220 --region '97\168.m' --radius 1 \
  --shots "square@1002,1020:0,-25,700;gate@1062,1560:0,2,45;shops@300,1100:270,-8,60"
```

Each viewpoint prints `QA SHOT <name> frame <n>` in the log; pull that numbered frame from the
output directory. Six viewpoints this way took 116 seconds against about nine and a half minutes
as six separate runs. Beside each, a `QA GRID <name> frame <n> at <x/y> local <lx>,<lz>: cells=..
queued=.. npc_regions=.. nav_graphs=.. navmesh=.. heightmaps=.. collisions=.. object_templates=..
objects=.. orphans=.. static_mem=..` line (round 563) names the region the player is standing in
and reads the region grid's bookkeeping (`RegionGridState`) and the process's object and memory
counts at that moment. A viewpoint's `x,z` are local to the region
under the player, so a spot just past its edge hops one region over -- `w@-30,1020` lands 30
units into the region to the west, `e@1950,1020` into the one to the east -- which is how a
boundary-crossing tour is taken in 28 ticks a hop instead of a 38-second walk: round 563's
`w1..w3@-30,1020;e1..e3@1950,1020` at `--radius 1` unloads 97/168 at the third hop and streams
it back in at the fifth, and its `region x/y unloaded` / `region x/y forgotten` / `NPC(s) placed
in x/y` lines are the measurement. `qa_shot.sh` runs no import, so a script that names a new
`class_name` needs one `remote_godot.sh check` (or `tests`) shipped first, or `World3D.gd` fails
to parse with `Identifier "..." not declared` (round 563 lost one run to it).

**A reconnect is a run, not a hand test.** `--reconnect <tick|drain>` leaves the world and
re-enters it in the same process -- the tester's "disconnect and reconnect without closing the
client", after which the ground came back white (round 558). Direct by default (World3D ->
World3D; until round 560 the route that isolated `World3D.gd`'s `static var` caches, which are
instance state since); `--reconnect-via-login` takes the
tester's route through Login and CharacterSelect, which sign back in with the QA account. Every
hook re-arms on the second entry, so `--shots` names each viewpoint once per entry, and each
entry prints a `QA ENTRY <n> loaded ...` line (renderer texture/buffer/video memory, object and
orphan counts, the world's ground/water/environment caches, its scenery template and texture
caches, the viewport's `debug_draw`, the fog and baked-light inputs)
and one `QA TEXPROBE <n> surface <i> ...` line per surface material of the centre cell's
terrain; a zone change's drain prints the same lines tagged `zone` (`QA ENTRY <n> zone loaded`),
so a count of `QA ENTRY <n> loaded` stays one per entry. What a second entry pays to decode its
own textures is on its `ground textures for <region> -- N ids, N resolved, D decoded now in M ms`
lines and its `water animation -- 30 of 30 frames decoded in M ms` line (round 560).
Measure, do not look: the lower 40% of the two `QA SHOT` frames from the same camera
(`convert f<n>.png -gravity south -crop 100%x40%+0+0 -format "%[fx:mean.r] %[fx:mean.g]
%[fx:mean.b]" info:`), pass 2 against pass 1's own mean, with >= 0.9 the "white" bound; the
`QA ENTRY` numbers of pass 2 against pass 1's; and `grep -c 'SCRIPT ERROR\|previously freed'`
split at the `QA RECONNECT` line. `--reconnect drain` fires while the entry's loading screen is
still up (the drop that lands on a tester mid-load); it needs the loading-screen drain, which
`--reconnect` exports (`OPENSRO_QA_FORCE_LOADING=1`), and hides the HUD (`OPENSRO_QA_NOUI=1`)
because the HUD sits in the measured band:

```
qa_shot.sh --out /var/tmp/reconnect --server --region '97\168.m' --radius 1 --frames 400 \
  --reconnect 200 --shots "square@1002,1020:0,-25,700"
```

**A town teleport is a run too** (round 578). `--teleport <id>` with `OPENSRO_QA_CLICK=gate`
exported clicks the nearest Dimensional Gate, chooses its 'Select teleport area' line through the
talk box's own handler, and clicks the talk box's destination line for teleportdata id `<id>` (2 is
Donwhang from Jangan; round 603 -- the client lists destinations in the talk box, there is no
board), printing the talk box's lines as drawn (`QA TELEPORT: talk line: 1. ...`) and
`QA TELEPORT: requested <gate> -> <id>`. The server needs the teleport tables
(`OPENSRO_TELEPORT_DIR`, or `$PK2_DIR/teleport`; `qa_shot.sh` passes `-teleport-dir` when the
CSVs are there). Measure from the log: `World3D: teleport accepted -- ... waiver <w>: <receipt>`,
a second `region grid loaded`, `World3D: teleport arrival in RealTerrain_<x>_<y> at local (x, z)`,
and the server's `msg=teleport ... fee=<f> waiver=<w> gm=<b>`. A GM run exports
`OPENSRO_GM_ACCOUNTS=qa` and `OPENSRO_QA_COMMANDS="/level 30"` (the QA character is level 1, so
it is waived by level before the GM rule is reached); `OPENSRO_QA_FORCE_LOADING=1` shows the zone
change's loading screen (`LoadingScreen: up at frame ...`). The QA account cannot pay: only a GM
can raise its level, and a GM is never charged -- the charge and the short-purse refusal are
`server/internal/session/teleport_test.go`'s.

```
OPENSRO_QA_CLICK=gate qa_shot.sh --out /var/tmp/teleport --server --region '97\168.m' --radius 1 \
  --at 1230,1380 --frames 1100 --size 640x360 --teleport 2
```

**A hotbar key is a run too** (round 598). `OPENSRO_QA_HOTKEY="<tick>:<key>,..."` pushes
real key presses through the viewport at those ticks, so a number key reaches the underbar the way
a player's does; it prints `QA HOTKEY`, then `QA QUICKSLOT <index> (<label>): skill <id>, target
<monster>`, `QA CAST: use_skill ...`, and each attack result's `QA BERSERK: gauge <g> ... <n> of 5
orbs lit` as drawn (or `QA ATTACK RESULT: refused (...)`). The QA character knows no skill, so a
run learns one first: `OPENSRO_GM_ACCOUNTS=qa`, `OPENSRO_QA_COMMANDS="/level 20;/sp 100000"`
(tick 60), `OPENSRO_QA_LEARN="257x5;3"` (tick 90: raise Bicheon five times, learn skill 3, each
reply printed as `QA LEARN`), then `OPENSRO_QA_HOTBAR=<tick>` assigns it through the same path a
window click takes. `OPENSRO_QA_HOTBAR_SKILLS="3,143"` (round 614) assigns those skill ids
instead, in order, with the Basic_Code their skilldata row names -- e.g. Smash and the water
self-heal (`OPENSRO_QA_LEARN="257x5;276x5;3;143"`), whose cast sounds then print as `AUDIO cast
READY/...` and `AUDIO cast ACT_S/...` (docs/protocol/SOUND_FORMAT.md, "Combat and skill sounds").

```
OPENSRO_GM_ACCOUNTS=qa OPENSRO_QA_COMMANDS="/level 20;/sp 100000" OPENSRO_QA_LEARN="257x5;3" \
  OPENSRO_QA_HOTBAR=200 OPENSRO_QA_HOTKEY="300:1,420:1,540:1" OPENSRO_QA_ATTACK_FAST=1 \
  OPENSRO_QA_ATTACK_GOTO=1 qa_shot.sh --server --attack --frames 620 --out /var/tmp/hotbar
```

**The title screen is a run too** (round 678). `qa_shot.sh --scene res://scenes/Login.tscn` (or a
lane-safe xvfb run of it) with `OPENSRO_QA_TITLE_SEEK=0,12,26,40` stands the intro's camera at those
times, waits for the region window, and logs `QA TITLE SHOT t=<t> frame <n> target (...) pitch ..
yaw .. dist ..`, then fades the login window in and logs `QA LOGIN SHOT frame <n>`;
`OPENSRO_QA_TITLE_HOUR=0..3` pins the random hour and `OPENSRO_LOGIN_INTRO=<name>` picks the intro.
Three tools measure it instead of looking: `check_intro_scripts.gd -- --media=<Media.pk2>` checks
every intro in an archive (keyframes, length, the path through each keyframe, the clamp, the regions),
`measure_login_ready.tscn` (run as the main scene) clicks at the screen's first frame and prints how
long the login takes to become interactable and fully faded in, and its longest frame, and
`dump_title_layout.gd -- --media=<Media.pk2>` prints pstitle.txt's Title and Login controls as the
frame reads them. `OPENSRO_QA_FRONT_INPUT="<frame>:<action>;..."` (round 862, `QaFrontInput`) plays
keys and clicks on the login screen as `OPENSRO_QA_INPUT` does in the world: `key:` / `type:` /
`click:x,y` / `clickfield:username_edit`, `skipintro`, `snap:<name>` / `snapfield:<edit>:<name>` (the
edit's rect grown 20 x 8 px) into `OPENSRO_QA_SNAP_DIR`, and `editstate:<edit>` (`QA FRONT` lines);
run it with `QA_SHOT_REALTIME=1 QA_SHOT_MAX_FPS=30` so a snap every few frames catches the caret's
200 ms blink both ways.

**Sounds are logged, not heard** (round 613). The box's Godot runs the dummy audio driver, so every
animation-fired sound prints one `AUDIO <effect key> t=<key ms> clip <type>:<group> <body> at
<x,y,z>` line (at most one per key per second, the swallowed count appended), and a silent one
`AUDIO skip <event> (<why>)`. `OPENSRO_QA_AUDIO_TRACE=1` adds an `AUDIO clip` line each time a
body starts a clip, saying which entry it is and whether it has a sound set. Footsteps on several
materials: `OPENSRO_QA_WALK=180 qa_shot.sh --server --region '97\168.m' --radius 1 --at 1002,1020
--frames 1200`; swings, moans and deaths: the attack loop with `OPENSRO_GM_ACCOUNTS=qa
OPENSRO_QA_COMMANDS="/level 60" OPENSRO_QA_ATTACK_FAST=1 OPENSRO_QA_ATTACK_GOTO=1`.

**So is a player's input** (round 605). `OPENSRO_QA_INPUT="<tick>:<action>;..."` plays clicks
(`click:x,y`, `rclick:x,y`, `node:<control name>`, `drag:x,y,x2,y2`), keys (`key:i`, `key:shift+q`,
`type:hello`, with the keycode, physical keycode, label and character an OS key carries), hovers
(`hover:x,y`), `talk` (the NPC talk box) and `census` (every visible focusable control that is not
a button) into the viewport, one per tick. The tick after each prints `QA INPUT <n> <action>:
open=[...] focus=<control> world_keys=[...]`: the windows on screen, who holds the keyboard, and
the keys that got past every HUD handler to `World3D._unhandled_input`. A panel key that toggled
its window is not in `world_keys` (HudPanels consumed it); an unbound one like `j` is, unless a
text line has the keyboard. Round 605's runs (a line of chat, then the bar's buttons, then keys)
are this, at 1280x720; `node:` finds a control by name, so it survives a layout that moves.

`hit:x,y` (round 850) lists every shown control that would take a press there, in tree order;
round 942 adds `picked=`, what Godot's own picking gives at the point (a message box is
top-level, so it is picked before controls its host's place in the tree lists first), and
`uiorder`, the UI's children bottom to top with the shown message boxes (MsgBoxOrder's
keep-on-top pass).

Round 912 added `botstate`: one JSON line about the built-in bot (whether the library is loaded,
its state and status line, the "Bot on" label, the behaviours, the log's line count, how long
`start` took, whether the library has read the game files and how long after the Start click it
had, the steps while it read and after with their cost in microseconds, the longest time between
two frames while it read, when its first request came, the frame rate, where the character
stands), the System menu's rows and size when it is open, and the Bot window when it is
(its place, status, button, file line and the log rows shown). The Bot row is
`node:OURS_SYSTEM_BTN_BOT`, the window's button `node:BotToggle`. Since round 948 the client prints (`OPENSRO_QA_BOT_LOG=0` turns it off)
each of the bot's log lines as `BOT: ...`. The profile is `bot/<account>@<character>.toml` in the user folder (lower case): give the
run its own (`XDG_DATA_HOME=<dir>`, the file under `<dir>/godot/app_userdata/OpenSRO/`).
Round 916 added the Bot window's Profile page: `node:BotPage` changes the page, the field is
`node:BotProfileText` (click it, then `type:` and `key:` steps go into it), the buttons
`node:BotProfileSave`, `node:BotProfileCheck`, `node:BotProfileExample`, `node:BotProfileRevert`,
the question box's `node:GDR_SIMPLE_BTN_OK` (Yes) and `node:GDR_SIMPLE_BTN_CANCEL` (No).
`botstate` also gives the file's text (`file`, null when there is none), `can_check`,
`has_example`, `checks`, `check_last_us`, `check_worst_us`, `unsaved` and `profile_page` (page,
text, mark, verdict, buttons, focus, caret, scroll, whether the question box is up). `key:space`
sends a Space without a character, which a text field does not take: use `type:` for a space.
`probe_obot_library.gd -- --check` prints the library's example and `check_profile`'s verdicts
and cost.
`tools/probe_obot_library.gd` (`remote_godot.sh script res://tools/probe_obot_library.gd -- [--force]
[--media=<Media.pk2>] [--data=<Data.pk2>] [--profile=<file>]`) loads the library with no game and
prints what it answers, how long `start` and a `step` take and how long until it has read the
game files (`is_ready`); `--force` calls the loader even
when the library's file is not there (it shows the errors the client avoids).

Round 927 added `bodyat:<name>`: another player's body as drawn, where it stands, where this
player stands, and the distance between them across the ground and in height (`... across 0.00 up
0.00`), to measure that a teleport put two characters together.

Round 608 added `key:ctrl+1` (Ctrl held), `down:<key>` / `up:<key>` (hold V, Z or Space across
ticks) and `whisper_from:<name>` (a whisper arrives, for R's reply), and a `keymap=[...]` field:
what the key table ran (`KEYMAP <key> -> <action> <arg>: <result>`, also printed as it happens).
With held V the log prints `QA KEYS: V held -- <n> of <m> monster bodies drawn; the nearest ...
hovers as '<kind>'`. `OPENSRO_QA_BERSERK=tab` presses Tab through the viewport once the gauge is
full, instead of sending the request itself.

```
OPENSRO_QA_INPUT="300:click:220,647;310:type:hello;320:key:enter;330:click:946,689;340:key:k" \
  qa_shot.sh --server --region '97\168.m' --at 1002,1020 --radius 1 --frames 700 --out /var/tmp/input
```

### Sound

The client plays the retail sounds from the player's own archives (round 611;
`docs/protocol/SOUND_FORMAT.md` is the contract): effects and ambient from `Data.pk2`
(`OPENSRO_PK2_PATH`), the tables from `Media.pk2` (`OPENSRO_MEDIA_PK2_PATH`), and the music from
**`Music.pk2`, which `qa_shot.sh` exports as `OPENSRO_MUSIC_PK2_PATH="$PK2_DIR/Music.pk2"`**
(a downloaded build finds it in the `pk2` folder like the others). A missing archive, file or key
is silent, with one line each:

```
AUDIO: Music.pk2 not found (OPENSRO_MUSIC_PK2_PATH or the pk2 folder) -- its sounds are silent
AUDIO: no prim\snd\env\kk_day.wav in Data.pk2 -- that sound is silent
AUDIO: no effect row for PLAYER:snd_walk1:-:-:-:- -- silent
AUDIO: effect table 6004 rows under 5428 keys
AUDIO options: BGM 30, Effect 50, Env 50
```

The music and ambient (round 612) log one line per change -- `AUDIO bgm: title ->
maintheme_cut.ogg`, `AUDIO bgm: Jangan -> Jangan_Town.ogg (start)`, `AUDIO bgm: Jangan_Field ->
Jangan_Field.ogg (fade out Jangan_Town.ogg over 2.5 s, then start)`, `AUDIO bgm: loading (zone
change) -- ... the loading screen is silent`, `AUDIO ambient: Jangan day: beds [...], 6 one-shots`
-- and one `AUDIO bgm: <file> playing=true at 0.98 s of <length> s` a second after each start. A
`--write-movie` run (every `qa_shot.sh` run) also writes the mix as `f.wav` beside the frames;
its level per quarter second is a measurement of what played. The full list is in
`docs/protocol/SOUND_FORMAT.md`.

The box's Godot mixes through the dummy driver, so a run is measured, not heard: players report
`playing` and advance their playback position (the `audio_*_test.gd` suites check that), and the
log lines above say what was loaded. `probe_audio.gd` measures the code against the real archives
-- rows and keys parsed, characterInfo codes, and the format and length of sample sounds (one of
each 8-, 16- and 24-bit kind, and two music files):

```
client/tools/remote_godot.sh sync
ssh root@192.168.10.78 'su - ghidra -c "cd /opt/opensro-client && P=/opt/sro-files/client; \
  OPENSRO_PK2_PATH=\$P/Data.pk2 OPENSRO_MEDIA_PK2_PATH=\$P/Media.pk2 OPENSRO_MUSIC_PK2_PATH=\$P/Music.pk2 \
  /opt/godot-bin/Godot_v4.2.2-stable_linux.x86_64 --headless --path . --script res://tools/probe_audio.gd"'
```

### Scenery materials: the foliage census

`foliage_census.gd` (round 625) reads models the way `ObjectLoader` does. For each mesh piece it
prints:

- the vertex and triangle counts;
- the skin;
- the layer and its flag word, with `[test=.. two=..]` from the client's rule
  (`ObjectLoader.layer_draw_rule`);
- any env-map mod;
- the texture's fourCC, and its alpha below 250 and below 128, over the whole texture and under the
  mesh's own UV triangles (`uv_alpha<128`: what the alpha test would really cut).

It ends with a `CLASS` count of each failure kind. By default it covers the tree and foliage models
of Map.pk2's `object.ifo`. `--under=res/item --all` covers everything under a Data.pk2 directory,
and `--near=97/168:x,z,r` lists a region's placements around a spot, with their models:

```
client/tools/remote_godot.sh script res://tools/foliage_census.gd -- \
  --pk2=/opt/sro-files/client/Data.pk2 --map=/opt/sro-files/client/Map.pk2 [--under=res/item --all]
```

### Map objects: are they placed, and do they draw? (round 643)

Two halves, both over every region. **Placement**, in Go on the box (5 s): `mapobjcensus` builds
the set of objects the retail loader builds (every region `.o2`'s lists 1 and 2, skip bit clear,
one per key -- docs/protocol/MAPO2_FORMAT.md, "Round 643") and says which of them the client's
placement rule draws. Without `-ownerframe` it reproduces the rule before round 643 (the `.o`,
`.o2` list 2, the height filter); `-ownerframe` is the rule since. `-grep bridge` or
`-region 92/135` lists the undrawn keys (and the placements it counts as moved into their
owner's frame); `-media <Media.pk2>` adds `force_addobject.txt`'s rows, the second object source
(round 643's review); `-key 97/168#43009` lists every record of one key, skip-bit ones included;
`-dumpmodels <file>` writes every model with its key count for the second half:

```
cd server && go run ./cmd/mapobjcensus -map /opt/sro-files/client/Map.pk2 \
  -media /opt/sro-files/client/Media.pk2 [-ownerframe] [-grep stab] [-region 91/135] [-key 97/168#43009] \
  [-dumpmodels /var/tmp/<lane>/models.tsv]
```

**Loading**, in GDScript (2 minutes for 2,567 models): `map_object_census.gd` prepares each model
of that list through `ObjectLoader.prepare_object` and classes it `LOAD_FAILED` (with the reason:
file absent, reader refused, `.bms` version), `MESH_LESS`, `PIECE_MISSING`, `ZERO_TRIS`,
`NO_MATERIAL`, `NO_TEXTURE`, `HEADER_SCAN` (the forward scan read it) or `CUT_AWAY` (the alpha test
keeps under 1 % of the texels), weighted by the keys behind it:

```
client/tools/remote_godot.sh script res://tools/map_object_census.gd -- \
  --pk2=/opt/sro-files/client/Data.pk2 --models=/var/tmp/<lane>/models.tsv [--verbose] [--match=bridge]
```

In the world, `OPENSRO_QA_OBJECTS=<fragment>,...` prints at every `--shots` viewpoint one
`QA OBJECT <shot> <node> key <owner>#<uid> held by <region> (listed by N) at world (..)
region-local (..) of <region>: P piece(s), T triangle(s), visible <b>, in frustum <b>, <d> from
the camera` per placed object whose node name holds a fragment, or `<fragment>: none placed` --
the triangles are the drawn surfaces' own index counts.

### Map objects that move: the animation census and its cost

`mapanim_census.gd` (round 645) classes every model of Map.pk2's `object.ifo` by what could animate
it: `skeletal`, `skel_only`, `texani`, `dy` (cloth) and `motion`. It adds `animates` for what this
client plays: the model is built with `ObjectLoader.load_object` and has its player (round 645
review). A named clip that fails to build is `clip_fails`, with a `CLIPFAIL` line saying why. Each
model's placements are counted over every region's
`.o` and `.o2` list 2. It prints one `MODEL` line per classed model, with its clips (Duration,
IsCyclic, bones), its `default` group entries and its object.ifo flag, then `CLASS` totals.
`--regions` adds per-region counts, `--region=100/134 --all` lists everything a region places, and
`--where=edimmu` prints the placements of matching models. It takes about 60 seconds for the whole
map.

```
client/tools/remote_godot.sh script res://tools/mapanim_census.gd -- \
  --pk2=/opt/sro-files/client/Data.pk2 --map=/opt/sro-files/client/Map.pk2 [--regions]
```

`mapanim_bench.gd` places `--count` copies of each `--models` path and times uncapped frames with
every clip running, every clip paused and none placed. Low-processor sleep and vsync are off; the
default headless loop sleeps 6.9 ms a frame, which swamps the measurement. It can also run with the
GL renderer, under `xvfb-run` and `vglrun` without `--headless`. `--noskin` and `--nomesh` strip
the copies' skins or meshes, to split the cost. In the world,
`OPENSRO_QA_MAPANIM=n` prints the driver's counts and the process time every n frames;
`OPENSRO_NO_MAP_ANIM=1` is the A/B.

### Water and ambient effects: the census (round 786)

`water_census.gd` reads every model of Map.pk2's `object.ifo` the way ObjectLoader does and classes
its live mods: `ambient_fx` (an `ambient` particle set), `clip_fx` / `default_fx` (particles in a
clip's set), `texani0` / `texani1` (TEXANI on stage 0 / 1), `multitex` / `multitexrev`,
`texani1_mt` / `texani1_bare` (a mode-1 TEXANI with or without a MULTITEX on its material),
`mtrl`, `skeletal`, `dy`, `motion`, and `water` when a name it carries looks like water. Placements
are the objects the world builds (World3D.region_placements: `.o2` lists 1 and 2, skip bit clear,
one per key, in the owner region), with `near_list` the `lists[2]` ones (480 range) and
`gate_places` those within 30 of a teleportbuilding row (the pre-786 ambient scope; give
`--media`). Lines: `MODEL` with each live mod (the material's layer and texture), `CLASS` totals,
`SUPPORT` before/after counts, `FXTOTAL` / `REGIONFX` ambient entries per region, `AT` placements
(`--where`), `IN` a region's models (`--region=91/49`). `--match` and `--where` take words joined by
`+`. About 3 minutes for the whole map.

```
client/tools/remote_godot.sh script res://tools/water_census.gd -- --pk2=/opt/sro-files/client/Data.pk2 \
  --map=/opt/sro-files/client/Map.pk2 --media=/opt/sro-files/client/Media.pk2 --placed-only [--match=fount+turtle]
```

In the world, `OPENSRO_QA_WORLD_FX=1` prints `QA WORLDFX` every 120 frames (hosts, in range, built,
the effects stepping by file, this frame's decide / build / step cost and the mean a ticked frame
since the last line) and a `QA WORLDFX placed` line per effect, its place in its object's frame;
`OPENSRO_QA_WORLD_FX=off` plays none of them (the before frame); `OPENSRO_QA_WORLD_FX_BLEND=linear`
drops round 722's display-value twins from them (an A/B of that blend's cost). With
`QA_SHOT_REALTIME=1` the mean is on the wall clock. `perf_gate.sh --sites alex` stands in Alexandria's library square
facing the fountain whose sprays and spouts animate.


### Particle effects: the `.efp` census

`EfpReader.decode` (and its Go twin `efp.Decode`) reads the typed tree of every particle
effect (round 619; `docs/protocol/EFP_FORMAT.md` is the contract). The census measures
what fraction of the player's own `Particles.pk2` it reads: headers parsed, trees decoded
to the exact byte, failures by reason, and the files using each feature. It prints only
counts and paths. There are three ways to run it, and all should agree (round 619:
4,170 files, 4,103 decoded, 4,096 to the exact byte, 95,801 nodes):

```
# Go, on the box (0.8 s): the full report, with the feature table
cd server && go run ./cmd/efpcensus -pk2 /opt/sro-files/client/Particles.pk2
# one file's decoded tree
go run ./cmd/efpcensus -pk2 /opt/sro-files/client/Particles.pk2 -show 'battle\deco_charge_light_a.efp'
# the same census as a Go test; it is skipped where the variable is unset, which includes CI
OPENSRO_PARTICLES_PK2=/opt/sro-files/client/Particles.pk2 go test -count=1 -run TestRetailCensus -v ./internal/efp
# GDScript twin (22 s), after a sync
client/tools/remote_godot.sh script res://tools/efp_census.gd -- --pk2=/opt/sro-files/client/Particles.pk2
# the two readers value for value: one md5 of a canonical dump per file, diffed (prints IDENTICAL)
RENDER_DIR=... GODOT_LOCK=... client/tools/efp_dump_diff.sh
```

`TestRetailCensus` fails if any of the measured results regresses: decoded files, exact decodes,
HeadLen matches or Frame* key counts.

**Building every file into an effect** (round 620). `--build` also builds each decoded file into
an `EfpEffect` with its real meshes and textures, and runs 40 frames (2 s) of its simulation. It
then reports:
- how many files build;
- how many draw every node they mean to draw;
- how many draw at least one node;
- the skip reasons, bucketed. These are render modes not drawn yet, assets that did not load, and
  commands no rule covers.

It takes 86 s:

```
client/tools/remote_godot.sh script res://tools/efp_census.gd -- --pk2=/opt/sro-files/client/Particles.pk2 --build
```

**Seeing effects play** (round 620). There are two hooks. The frames show what the renderer did;
they prove nothing about retail.
- `OPENSRO_QA_EFFECT="<efp>[;<efp>...]"` plays those files on the player at tick 20, looping.
  They are spaced `OPENSRO_QA_EFFECT_SPACING` native units apart (default 40). Each file prints
  `QA EFFECT <path> at x <x>: <n> node(s) drawn, skipped [...]`.
- `OPENSRO_QA_CAST="<skill id>[,...]"` runs each skill's effect phases on the player in turn,
  every `OPENSRO_QA_CAST_PERIOD` ticks (default 160):
  - `SkillEffects.cast` at +0: READY now, then WAIT and SHOT by the skill's timing columns;
  - `shot` and `hit` (SHOT/1) at +30;
  - `act` (ACT_S) at +40;
  - the ACT_L aura (token 1) from +41 until the next skill starts.

  Each step prints a `QA CAST tick <t> ...` line, and each effect an `EFFECTS skill ...` line
  giving its ActType, bone and nodes drawn.

```
OPENSRO_QA_NOUI=1 OPENSRO_QA_CAST=90,113,114,149,3 qa_shot.sh --out /var/tmp/cast --region '97\168.m' \
  --radius 1 --at 1002,1020 --yaw 30 --pitch -12 --dist 70 --frames 860
```

**Measuring how effects play** (round 785, `efp_probe.gd`). It plays a file, a skill's rows or every
effect the skilleffectset rows name on a host that stands or runs, at a given render rate, and
counts per 50 ms frame what is alive and drawn, how far from the host, what follows a dead
ancestor, what lies outside the cull box, draws that lag, pops and refused spawns:

```
client/tools/remote_godot.sh script res://tools/efp_probe.gd -- --pk2dir=/opt/sro-files/client \
    --skills=8150,8214 --fps=144 --speed=525 --seconds=4 [--tree] [--trace]
client/tools/remote_godot.sh script res://tools/efp_probe.gd -- --pk2dir=/opt/sro-files/client \
    --census --quiet --fps=144 --speed=50 --seconds=3          # 1,359 runs, about 100 s
```

`--files=` takes `/` for `\` (a backslash does not survive the ssh and su layers).

**Effects that drift off their host** (round 786). `--drift` puts each job through scenarios --
`stand`, `jump` (moved `--jump=x,y,z` in one frame, as motion), `zone` (a zone change as the
original plays it: the effect moved whole by the frames' offset `--frame=x,y,z`,
`EfpEffect.shift_effects`, then the host by `--jump`), `walk`, `turn` -- and prints how far the
drawn particles stand from the placement point against the effect's own still spread, and how
many of those are still in sight of the body (`DRIFT` / `CENSUS DRIFT` lines); `--equip` adds
the seal and enchant glows. In the live client, `OPENSRO_QA_FXDRIFT`
(World3D's header; `FxDriftProbe`) does the same on the player's real effects over a scripted
stand, walk, turn and gate teleport; `/var/tmp/r786-fx/drift.sh` on the box is the round's recipe.

```
client/tools/remote_godot.sh script res://tools/efp_probe.gd -- --pk2dir=/opt/sro-files/client \
    --census --equip --drift --modes=jump,zone --fps=20 --quiet
```

Round 786's second part: `zigzag` turns the walk 90 degrees every half second (a player's clicks);
`--physics=60` moves the host on 60 Hz ticks, as World3D moves the player, and `--physics-effects`
places the effect through the game's tick gate (`EfpEffect.tick_gate`), so `--fps=240 --physics=60`
with and without it is the gate's A/B. `efp_linkmode_census.gd` holds every node's LinkMode
controller against its body's follow block (CEFCLinkMode::vslot_005, 0x00cb9370). In the client,
`OPENSRO_QA_FX_NOGATE=1` turns the gate off and `OPENSRO_QA_PHYSICS_TICKS=24` runs the physics
slower than the movie writer's 60 frames, so a render shows a fast screen's case;
`/var/tmp/r786-fx/play.sh` and `walkshot.sh` on the box are the round's ordinary-play recipes.

**EquipFx's masters in Rust** (round 763, `EfpSimNative`; `native/README.md`, "The effect
simulation"). Three checks hold the native simulation to the GDScript one, bit for bit:
- `res://scripts/efp/efp_native_test.gd` (a suite; synthetic effects, both ways);
- `res://tools/efp_native_parity.gd` on the real EquipFx files: every particle of every master,
  every frame, against the main thread's order, at `--threads=1,2,4,all`, with the draw buffers,
  chains and Link strips every `--draw_every` frames; prints `PARITY OK|FAIL`. `--cap=<n>` (0:
  none), `--time=1` times each mode (GDScript main thread, GDScript pool, native at each thread
  count) instead;
- `res://tools/efp_native_draw_check.gd`, under a real renderer (`xwl_run.sh ... --rendering-method
  forward_plus`): the MultiMeshes read back from the RenderingServer, GDScript-written against
  natively written.

```
client/tools/remote_godot.sh script res://tools/efp_native_parity.gd -- --n=60 --frames=600 --fps=30
su - ghidra -c "flock /var/tmp/godot-lock/lock <dir>/tools/xwl_run.sh -s 640x360 /opt/godot-bin/Godot_v4.8-stable_linux.x86_64 \
  --rendering-method forward_plus --rendering-driver vulkan --path <dir> --script res://tools/efp_native_draw_check.gd -- --n=74"
```

`OPENSRO_EFP_NATIVE=0` keeps the masters in GDScript (the A/B), `OPENSRO_EFP_THREADS=<n>` sets the
batch's threads (the main thread included; default min(4, cores, Godot's pool)). The crowd probe's
`QA CROWD split` has `efp_links` (the Link strips' rebuild) beside `efp_draws`.

### Performance gate

`perf_gate.sh` is the before/after every world round runs (AGENTS.md, "Performance: every world
round runs the gate"). It ships the working tree and its base (`git merge-base HEAD origin/dev`,
or `--base`/`--head` revisions) to `/opt/opensro-client-perf-<lane>-{base,head}` on the box,
boots each at fixed views, interleaved base/head, and reads four numbers from the client's log:

| number | from | SLOWER when (OURS) |
|---|---|---|
| frame ms | the mean of the last 30 `--print-fps` samples after the first 5, standing still | +max(0.5 ms, 5 %) |
| entry ms | `region grid loaded in N ms`, the real loading drain (`OPENSRO_QA_FORCE_LOADING=1`) | +max(1 s, 10 %) |
| freeze ms | the largest `longest work frame W ms` of the run's LoadTimings summaries | +max(100 ms, 25 %) |
| hitches | the summaries' `H over 100 ms`, summed | +2 |

A verdict also needs the ranges apart (no head run better than a base run), so a noisy run cannot
fail it alone. Views: `jangan` (97/168 at 1002,1020), `reeds` (98/157 at 900,900), `cross` (97/168
from 120,1020 walking west into 97/167: the load benchmark's crossing (b) below), `hotan`, and
`ferry` (90/143 at 464,879 looking west: the Donwhang-region ferry landing, its reeds and the river;
round 648). A site may carry its own frame count (the fifth field of `view`); the ferry's 2.6 ms
frames need 12,000 frames for the 30 once-a-second samples, which 3,000 frames did not give.

```
client/tools/perf_gate.sh                                   # all three default views, 3 runs each
client/tools/perf_gate.sh --sites jangan --runs 3           # ~6 minutes
client/tools/perf_gate.sh --base 8658370 --head c306c51 --sites jangan   # the proof: SLOWER (+3.0)
```

**The renderer (round 693).** Each side runs the renderer its own `project.godot` names, so a
gate across round 693 compares Compatibility (base) with Forward+ (head). `--renderer R` puts both
sides on R. `--ab-renderer R` compares one build with itself, its base side on R (no base cache, no
native library), which is how round 693 measured Forward+ against Compatibility:

```
client/tools/perf_gate.sh --ab-renderer gl_compatibility --sites jangan,mobs
```

Every run's renderer is read back from Godot's banner. A run on the wrong renderer, or on llvmpipe,
fails the gate. Cached Forward+ bases are kept apart (`..._fp.vals`).

The first 5 once-a-second samples are dropped (round 693, found by round 694's review). The
first second carries the first cell's build (8-1000 ms), and seconds 2-5 are still raised (8 / 16 /
12 / 9.8 ms under GL, 55 / 3.35 / 5.05 / 4.06 under Forward+). A 3,000-frame GL run gives about
27 samples, so its "last 30" took the start-up in and could read SLOWER.

Forward+ at the Jangan spawn draws in about 3 ms (round 693). 3,000 frames is then about 9 s,
under the 15 samples (10 after the 5 dropped) the frame figure needs, and the gate stops with "missing
numbers". Give such a gate `--frames 12000`. The two renderers also reach the screen differently on
the box: Compatibility through VirtualGL's read-back, Forward+ through Xwayland directly. Measured
once at the spawn, Compatibility drew 8.2 ms through Xwayland against 10.5 through VirtualGL. So
the gate's Compatibility frame carries about 2 ms that a player's machine does not pay.

Each run waits until no other lane's Godot is running and is repeated if one overlaps it: the CPU
is what lanes share (one render uses about 3.3 of the box's 10 cores; six at once put it at 89 %
busy and ran 2.8x slower a frame, while the GPU averaged 37 %; 2026-09-30, `amdgpu_top` and
`vmstat`). Gates queue on `/var/tmp/perf-gate.lock`. The logs stay in `/var/tmp/perf-<lane>/`.

**A base is measured once (2026-09-30).** The base revision's numbers are cached per (revision,
view, frames) in `/var/tmp/perf-cache/` on the box, and its client copy is shared as
`/opt/opensro-client-perf-base-<rev12>` (shipped and imported once, under a per-revision lock). A
later gate runs one fresh base run first and keeps the cache only if that run is within the gate's
own SLOWER threshold of the cached median; otherwise the box has drifted and the base is measured
again in full. Measured at Jangan with 2 runs a side: 216 s without either, 180 s with the cached
numbers, 170 s with the shared copy too; with the default 3 runs a gate boots 4 times instead of 6.

The proof, 2026-09-30, three runs each (ms per frame 11.49/11.05/11.04 against 14.43/13.91/14.06):

```
jangan  frame ms   base 11.05  head 14.06  (+3.0)  SLOWER
jangan  entry ms   base 14310  head 13946  (-364.0)  SAME
jangan  freeze ms  base 4893  head 4733  (-160.0)  SAME
jangan  hitches    base 5  head 5  (+0.0)  SAME
```

It also shows what a player waits through at every Jangan entry: about 14 s, with a single frame
of about 4.9 s and five over 100 ms.

### Windows test machines (round 890)

`winbox.sh` runs the shipped Windows build on real Windows PCs from the Linux side: it copies a
release zip and the archives over SSH, starts the game **on the machine's desktop** with the
variables, arguments and steps a job names, and brings back the log (each line stamped with the
milliseconds since the start), screenshots, PresentMon frame times, memory, crash dumps, the
graphics driver's resets (TDR, System event 4101) and the Windows Error Reporting folders of a
GPU hang. Its header lists every command and job key; `winbox/runner.ps1` is the desktop side.

Nothing about the machines is in the repository. A shell file outside it
(`WINBOX_CONF`, default `~/.config/opensro/winbox.conf`) names the hosts file, the SSH key, the
desktop user, and where runs are brought back. A hosts line is `name address [tags...]`; a
selector is a name, an address, a tag or `all`, and several machines run at once.

What a machine needs once: OpenSSH server with the key, the user signing in to the desktop by
itself, and the screen and sleep timeouts off on AC (a locked or asleep desktop draws nothing).
`setup` then makes `<root>` (default `C:\OpenSRO-test`), copies the tools and PresentMon, sets
WER LocalDumps for `OpenSRO.exe` (full dumps into `<root>\dumps`) and no crash dialog, and
registers two tasks of the signed-in user: the runner (elevated, for PresentMon's ETW session)
and the game (not elevated, as a player starts it). Why tasks: an SSH session is Windows session
0, which has no desktop, so a game started from it draws nowhere.

```
client/tools/winbox.sh all setup
client/tools/winbox.sh all pk2 /path/to/pk2dir            # the archives (and sro_client.exe for the cursor)
client/tools/winbox.sh all build opensro-windows.zip v0.1.662
client/tools/winbox.sh all info                           # adapter, driver, feature levels, memory
client/tools/winbox.sh all run jobs/title.job t_cold      # brought back to $WINBOX_OUT/<host>/t_cold/
```

A job (`key=value` lines; `include=` nests; `@N@` is the machine's place in the hosts file, so
each machine can have its own server port and account):

```
build=v0.1.662
# override: keep | none | d3d12 | vulkan | opengl3
override=none
# a cold start: Godot's caches and the drivers' per-user shader caches
fresh_shader_cache=1
fresh_driver_cache=1
env=OPENSRO_QA_SERVER=server:1793@N@
env=OPENSRO_QA_ACCOUNT=account@N@:password
env=OPENSRO_QA_CHARACTER=Name@N@
env=OPENSRO_QA_RECONNECT_VIA_LOGIN=1
# GM lines, run once at the world's tick 60:
env=OPENSRO_QA_COMMANDS=/hour 12
args=--print-fps --disable-vsync
step=wait 300 LoadingScreen: lifted
step=sleep 15
step=shot day
# PresentMon for 20 s (frames, mean, p50/p95/p99, worst), then memory (working set,
# private bytes, GPU dedicated and shared), then 25 drag-resizes of the window's corner
step=pm day 20
step=mem day
step=drag 25
step=quit
```

A run's folder holds `timed.txt` (the runner's notes in brackets among the stamped log lines),
`result.txt` (exit code, crashed, GPU resets, dumps), `game.log`, the shots, `pm_<label>.csv` and
`.txt`, any dumps and WER report folders. `run` prints the result and the summary notes.

Practicalities, all MEASURED in round 890:
- Any key or an Alt tap skips the title intro, so the runner never sends one unless a step asks;
  `focus` taps F24, which no screen reads. A shot reads the window, so it needs no focus.
- The shipped build has path overrides compiled out: a scene argument (`res://scenes/World3D.tscn`)
  makes it quit with "Scene path was specified on the command line ...". Offline sites
  (`OPENSRO_QA_ZONE`) therefore need a debug export; the shipped build reaches the world through a
  server and `OPENSRO_QA_RECONNECT_VIA_LOGIN`.
- An update check against an address that does not answer costs about 30 s at the title. Point
  `OPENSRO_QA_UPDATE_URL` at something that answers (a static `{"tag_name": "<version>"}`).
- The log is flushed per line only with `run/flush_stdout_on_print`, which every `override=` value
  writes; `override=keep` adds it when there is no override.cfg.
- `resolution=` and `fullscreen=` are the game's own saved settings: the runner writes them before the start and puts the file back after the run. (Before it did, one `fullscreen=1` run left every later run on that machine full screen at 2560x1440 -- 89 ms frames that looked like a slow machine.)
- Without `sro_client.exe` in the pk2 folder the game has no cursor of its own.
- `chat <line>` types into the game's chat, but only the first chat of a run lands reliably; a later one can find the chat line open, close it with its Enter, and type its letters as hotkeys (Help, the guild window, quick slots). GM lines go in `env=OPENSRO_QA_COMMANDS` instead, one batch per run, so a day, a night and a field view are three runs.
- A runner is never overwritten while a run uses it, and `stop` ends the runner, the game and
  PresentMon on a machine.
### Crowd probe (rounds 736, 739)

The gate's views have no crowd. For other players at 20 / 200 / 1000, `crowd_run.sh` boots one
`QaCrowdProbe` run (r736's recipe at the Jangan spawn, 1920x1080 Forward+), waits for no other
lane's Godot and counts any that overlap. Run it on the box, under the box lock, from a shipped
client; its header has the switches, and `docs/rounds/r739.md` ("How to rerun") what each line
means:

```
flock /var/tmp/godot-lock/lock /opt/opensro-client-<lane>/tools/crowd_run.sh \
  /opt/opensro-client-<lane> /var/tmp/<lane>/n1000.log 1000 base,move,net,base
```

A boot printing `overlap:` above 0 shared the CPU with another lane: repeat it. A 1000-body boot
takes about 5 minutes; its log is about 0.4 MB.

**Where a frame goes (round 748).** After each `QA CROWD step` line, and once for the arrival, the
probe prints `QA CROWD split <step>`: the frame's phases in ms a frame (`phys_cb` the physics
callbacks, `phys_engine` the rest of each physics step with its message flushes, `proc_cb` the
`_process` callbacks, `post_flush`, `draw` RenderingServer's draw, `post_tail`), then the timers
the code feeds while the probe runs (`FrameSplit`: World3D's `w_*` in `_process` and `p_*` in the
physics step, EquipFx's `fx_driver` / `fx_effects`, `rs_setup` the draw's scene update,
`rs_main_cpu` / `rs_overlay_cpu` each viewport's render). Read it instead of `process_ms`: Godot's
`TIME_PROCESS` is the longest process-plus-render of the last second, not script time
(`frame_split.gd`'s header has the source lines). `QA DRESS` lines name every body whose dressing
took over 40 ms, by phase.

**Threads, cores and the GPU (round 757).** `CROWD_SAMPLE=1` also samples, every half second, the
client's threads' CPU (`/proc/<pid>/task`), the box's cores (`/proc/stat`) and the GPU
(`gpu_sample`), and prints one `QA THREADS <step>` line per step from the step's own wall-clock
window (`unix=` on the step line): `main` (the main thread, in cores), `others` (every other
thread together), `box_busy` (all processes) and `gpu_gfx`. `crowd_threads.py` does the sampling
and the report. Other switches: `CROWD_GODOT_ARGS` (`--render-thread separate`), `CROWD_TIMEOUT`,
`CROWD_NOWAIT=1` (an error-count run that need not wait for other lanes). The census adds which
nodes physics-process or process, by class (round 757 found 18,035 `Skeleton3D`s there).

**The main thread natively (round 757).** The box cannot run `perf` (the host's
`perf_event_paranoid` is 4). `main_thread_stacks.py sample <client dir> <out> <s>` takes the
main thread's stack with `eu-stack` four times a second; `report <out> <t0> <t1>` gives each
function's share. Use it with a Godot built with symbols (round 757: 4.2.2-stable
`template_release production=yes lto=none debug_symbols=yes`, about 6 minutes on the box at -j10;
pass it as `GODOT=` to `crowd_run.sh`). GDScript functions show as `GDScriptFunction::call`; the
probe's `FrameSplit` labels name those.

**An arrival (round 756).** Before the arrival line the probe prints `QA CROWD visible`: the frames
and seconds from the first packet until every lineup body was drawn (dressed, or a CrowdGpu ghost),
their worst frame and how many were over 100 ms. `OPENSRO_QA_LINEUP_WALKUP=<s>` brings the lineup
one 320-unit block at a time, nearest first, each as one group spawn (the 0x3017..0x3018 bracket),
every `<s>` seconds -- the walk-up toward a crowd -- and the probe prints a `QA CROWD page` line per
block. `OPENSRO_QA_GHOSTS=0` arrives as before round 756 (dressed, no ghosts);
`OPENSRO_QA_PREP_RUNNING=<n>` lets n template tasks run at once. Round 756's review hooks:
`OPENSRO_QA_LINEUP_BUFFS=1` sends one OpBuffStart a body right after its page, as the server does
(`QA BUFFS`), and `OPENSRO_QA_LINEUP_RUNAT=<s>` starts every lineup body walking s seconds after the
spawn (`QA RUNAT`, with the ghosts before and after). `crowd_run.sh` counts any lane's
Godot (`[G]odot_v4|[x]vfb-run`) as an overlap.

**A whole page, and a crowd leaving (round 762).** An arriving page is held at alpha 0 and revealed
in one frame (`World3D: <n> arriving bod(ies) revealed together` with the template counts);
`OPENSRO_QA_HOLD=0` shows each ghost as it is made (as before), `OPENSRO_QA_PREWARM=0` skips the
player bodies' background templates. The probe's `leave` step makes every lineup body leave in one
call (a group despawn) and `back` brings them all back as one group (`QA CROWD back visible`);
`walk=<dx>/<dz>` and `deck=<dx>/<dz>` click that far from the player (the live walk out of the
crowd's blocks and back). `OPENSRO_QA_FRAME_LOG=<path>` writes a line a frame (the bodies drawn,
held, fading, departing, the bytes received, and the frame's FrameSplit timers), and
`OPENSRO_QA_DRESS_REPORT_MS` lowers the `QA DRESS` floor. NetClient prints a `QA NET group` line per
player group spawn (records, bytes, decode and handling ms) while FrameSplit is on.
`docs/rounds/r762.md` has the recipes and the analysis.
Round 762's second session: the frame log also carries the crowd budget (`budget_ms` the aim,
`budget_own_ms` the last frame less the budgeted work, `budget_spent_ms`), the longest single dispatch
and its opcode (`max_op_ms`, `max_opcode`; 0x3018 is a group's share), the probe's own time
(`qa_probe`: take it out of `frame_ms` for the client's frame) and the phases of a ghost (`ga_*`,
`tw_*`), the flush (`gf_*`, `gu_*`), the player's tick (`pp_*`) and the ticks (`pt_*`);
`OPENSRO_QA_FRAME_LOG_RS=1` adds the render thread's last frame (`rs_cpu`, `rs_setup_ms`) and the
pipeline compilations (each read waits for the render thread: diagnostics only).
Round 762's review fixes: the probe's `half` step makes the east half of the lineup leave as one
group despawn, and `cross` is a walk across a block line -- the bodies still there leave as one group
despawn and the kept half arrives as one group spawn in the same batch (the despawn read first, as
NetClient reads one group after the other). `OPENSRO_QA_GHOST_FX=0` gives ghosts no weapon particles
(the A/B of their cost); the census and step lines carry `fx_ghost_hosts`, `fx_ghost_shown` (EquipFx
holders on ghosts, all within 720 units) and `fx_ghost_far` (the farthest of them). With
`OPENSRO_QA_LINEUP_STEP_MS` the probe's `leave` and `back` steps hand their group over a frame's share
at a time, as NetClient reads one; without it, in one call (the before tree).
Round 764: the ghosts' weapon particles are drawn by EquipFxBatch (`docs/rounds/r764.md` section 2):
`OPENSRO_QA_EQUIPFX_BATCH=0` puts them back on EquipFx's holders (the 64 nearest in view),
`OPENSRO_QA_EQUIPFX_HOSTS=<n>` sets how many hosts the batches draw (500; 0: every one within 720),
`OPENSRO_QA_EQUIPFX_RANGE=<units>` draws only within that distance (the GPU's share by distance).
The step lines carry `fx_in_view` (ghost hosts within 720) and `fx_batch_hosts` / `fx_batch_draws` /
`fx_batch_instances` / `fx_batch_live`; the probe's `fxab` step draws one held frame by the batches,
by holders for the same hosts, with none, and by the batches again (`fxab_<n>_*.png` in
`OPENSRO_QA_CROWD_SHOTS`), and prints each pair's difference. `OPENSRO_QA_BUDGET_WORK=0` gives the crowd
budget round 762's rule (the whole frame, not the main thread's work); `OPENSRO_QA_DRESS_IDLE=1`
dresses idle ghosts in the background again.
Round 764's review: with the library, EquipFxBatch's hosts are chosen, culled and placed natively
(`SrEfpHosts`); `OPENSRO_QA_EQUIPFX_NATIVE=0` forces the GDScript fallback (the shader composes each
host's frame). `OPENSRO_QA_EQUIPFX_HOSTS=0` is retail's rule (every host within 720, no limit). A frame
in 600 prints `QA FXBATCH` (hosts within reach, chosen, drawn, dressed hosts batched, batches, the frames
texture's rows); the step line adds `fx_batch_chosen` and `fx_batch_direct`, the split `fxb_native` and
`fxb_parts`. For `fxab` with the library, run it with `OPENSRO_QA_EQUIPFX_HOSTS=0` and a small crowd: the
holders are made for every host within 720.

**The live crowd and the swarm's gear (round 759).** `CROWD_LIVE=<host:port>` makes `crowd_run.sh`
sign in to a running server (QaSignIn: register if new, log in, create the character if missing,
enter) as `OPENSRO_QA_ACCOUNT` / `OPENSRO_QA_CHARACTER` -- never a GM account -- with
`OPENSRO_QA_LINEUP=none`: the probe (`QaCrowdProbe.live`) waits `OPENSRO_QA_CROWD_LIVE_WAIT`
seconds (90) for the server's players to arrive and dress, takes every other player then in the
world as its bodies and runs the steps. The player stands where the server keeps it (QA_AT does
not move the server's copy; walk it there with `OPENSRO_QA_WALK_TO`, whose `deck:<dx>,<dz>`
clicks land on an object's floor, and the server remembers the spot for the next login).
In live mode, or with `OPENSRO_QA_CROWD_PERSEC=1`, a `QA LIVE sec=<n>` line every second: fps,
mean and worst frame, the engine's draw / object / primitive monitors, `rs_cpu`/`rs_gpu`/
`rs_setup`, `TIME_PROCESS`/`TIME_PHYSICS_PROCESS`, the frame's phases (FrameSplit), the packets
received and their read and dispatch time (`net_read`, `net_dispatch`), the bodies (others, near
or undressed, still to dress), CrowdGpu's far bodies, ghosts and groups (`live_groups`, the
distinct meshes, twins and shaders among them, the groups of 1 and of at most 3 instances),
EquipFx's hosts, shown holders and kinds, and the batched plates; every 5 s `QA LIVE ops`, the
opcodes by dispatch time; every 60 s `QA LIVE groups split`, the live groups there would be if a
group were keyed by less (`CrowdGpu.split_census`). `OPENSRO_QA_LINEUP=swarm` (with
`OPENSRO_QA_LINEUP_COUNT`) dresses an offline lineup as `server/cmd/swarm` dresses its bots
(`QaSwarmGear`: its looks, its gear catalogue read from the item table, its pluses), so the live
crowd's variety is reproducible without the server. `docs/rounds/r759.md` has the recipes.

`arrival_bench.gd` (a `--script` tool, headless or under the GPU) times what one arriving body
costs on the main thread, phase by phase, for 300 random kits from the item table (build, the far
parts, the recipe, a ghost first and again), and checks that the far parts of each kind's recipe
are those of its built body (`BENCH parity`):

```
remote_godot.sh script res://tools/arrival_bench.gd -- --pk2=<Data.pk2> --media=<Media.pk2> [--count=300]
```

### Release checks (round 668)

- `check_native_library.sh <lib> windows|linux [entry symbol]`: the built library stands alone.
  On Windows that means system DLLs only; on Linux, base libraries only and glibc at or below
  2.28. It must also export its entry symbol and be stripped. The symbol is `gdext_rust_init`
  (the native readers') unless a third argument names another: `obot_godot_init` for the
  built-in bot's library (round 915).
- `check_release_zip.sh <zip> windows|linux|macos [--run]`: the zip carries the exe, the `.pck`, the
  native readers' library and (round 915) the built-in bot's next to the exe, and
  `THIRD_PARTY_NOTICES.txt`, which must name oBot at the commit `native/obot.pin` pins; the
  `.pck` carries `opensro_native.gdextension` and `scripts/bot/obot_godot.gdextension.cfg`.
  `--run` (Linux) starts the exported game headless three times: as shipped (`native readers
  ON`, `OBotLibrary: the built-in bot is here`, no extension error); with the bot's library
  renamed to `.off` (not one line about it, everything else as shipped); and with the readers'
  library renamed to `.off` (`native readers OFF`, the bot's library still loaded).
- `check_release_zip_test.sh <zip> windows|linux|macos` (round 915): that check's negatives. From a
  copy of a zip that passes it takes away, one at a time, the bot's library, its entry symbol
  (the readers' library under its name), its part of the notices, the pinned commit there, and
  its description in the `.pck`; each must fail the check with the words for it. The release
  workflow runs it on both zips.
- `run_gd_tests.sh`: every `*_test.gd`, one at a time, with the `godot` on PATH. This is CI's
  loop. On the box, use `remote_godot.sh tests` instead.

release.yml runs the first two; native/README.md, "CI".

### Asset packs (round 789)

The client opens its archives once, as one set (`AssetArchives`, `client/scripts/assets/`): the
loose `custom/` folder, the packs (`*.pk3`, `*.zip`, extra `*.pk2`; a later name wins) and the
five base archives. Everything about packs is OURS; deploy/README.md's "Asset packs" is the
operator's view. For a run on the box:

| Variable | Does |
|---|---|
| `OPENSRO_PACK_DIR=<folder>` | read packs from this folder instead of the Data archive's own (`/opt/sro-files/client` holds none; put test packs under `/var/tmp/<lane>/`, never there) |
| `OPENSRO_ASSET_SOURCE=pk2\|pk3\|mixed` | the source mode (setting/config.yaml's `assets.source` otherwise; `mixed` by default) |
| `OPENSRO_QA_WHICH="path;path"` | log `QA WHICH <path> -> <layer> (<file>); also in ...` once the set opens |
| `OPENSRO_PACK_LOG=all` | name every overridden path in the load log, not the first 10 |

`which_layer.gd` answers the same question headless:

```
OPENSRO_PK2_PATH=/opt/sro-files/client/Data.pk2 OPENSRO_MEDIA_PK2_PATH=... OPENSRO_PACK_DIR=/var/tmp/k789/packs \
  godot --headless --path client --script res://tools/which_layer.gd -- 'minimap\168x97.ddj' 'k789\readme.txt'
# SET packs in /var/tmp/k789/packs: 1 (highest first) ...
# WHICH minimap\168x97.ddj -> z_k789_test.pk3 (/var/tmp/k789/packs/z_k789_test.pk3); also in base Media
```

`pk3_parity.gd --pk2=<x.pk2> --pk3=<x.pk3> [--every=N]` reads every file of a `.pk2` against its
converted `.pk3` (lane G's `pk2topk3`) through the GDScript and the native pack readers and compares
their folder listings: `PK3 PARITY OK <n> files` or `PARITY FAIL` lines (remote_godot.sh exits 1).
Lane G's converted retail archives are in `/var/tmp/g789/pk3/` on the box.

`pack_bench.gd` is the load benchmark: the same 20,000 Data lookups and reads on a plain
`Pk2Reader`, on the set with an empty pack folder, and on the set with `--packs=<dir>` over it
(`MEDIAN plain|empty|packs: open view find read ms`). Round 789's numbers are in docs/rounds/r789k.md.
A pack for a test is a plain zip made on the box, e.g. with Python's `zipfile` from a file
`/var/tmp/pk2list -extract` pulled out; it is game data and never enters the repo. The perf gate
compares with and without packs as one build two ways: `perf_gate.sh --ab-env
"OPENSRO_ASSET_SOURCE=pk2" --env "OPENSRO_PACK_DIR=/var/tmp/k789/packs"` (the base side reads the
`.pk2` alone; both sides carry the native library, as `--ab-env` needs). `--cold` drops the `.pk3`
and `.zip` archives from the page cache too, and the packs in `OPENSRO_PACK_DIR` when `--env` sets it.

The tests: `scripts/pk2/pk3_reader_test.gd` (the zip reader: stored, deflated, zip64, unsafe names,
bombs, conflicts, a ZIPPacker zip, threads, and GDScript/native parity) and
`scripts/assets/asset_archives_test.gd` (the cascade, the modes, `custom/`, merged folders, the
environment's set and `reopen()`), both on synthetic archives written to `user://` by
`scripts/pk2/pk3_test_archives.gd`.

### Native readers A/B (round 667)

The pk2 reader and the `.ddj` per-pixel decodes have a native (Rust, GDExtension) twin, set out in
native/README.md. One build compares both ways. `OPENSRO_NATIVE=0` forces the GDScript path even
when the library loaded, and the client logs which path it took once:
`NativeAssets: native readers ON|OFF (...)`.

```
native/build.sh                                                       # client/native_bin/libopensro_native.so
PERF_LANE=native667 client/tools/perf_gate.sh --ab-env OPENSRO_NATIVE=0 --sites jangan,mobs          # warm
PERF_LANE=native667 client/tools/perf_gate.sh --ab-env OPENSRO_NATIVE=0 --sites jangan,mobs --cold   # cold
```

- `--ab-env "VAR=value ..."` runs the base side on the head's own copy with those variables, so
  "base" here means the same build on the GDScript path. No base revision is shipped, and the base
  cache is neither read nor written.
- `--cold` evicts every `*.pk2` from the page cache before each run, with
  `posix_fadvise(DONTNEED)`, because the box's container cannot write `/proc/sys/vm/drop_caches`.
  `fincore` records what stayed resident in `<log>.cold`. This is the storage-bound case. Godot
  and the project stay cached.
- **Both sides carry the same library state, and the gate checks it** (round 667's review, M1).
  Each run's log line `NativeAssets: native readers ON|OFF` is read back:
  - **The ordinary base/head gate ships the library to NEITHER side**, nor the `.gdextension`, so
    both sides read in GDScript. A world round's gate then measures that round and never the
    native speed-up. Before this rule, a working tree with `client/native_bin` built got the
    library on the head only. A run whose log says ON fails the gate.
  - **`--ab-env` ships one copy with the working tree's library.** It refuses `--head REV` (a
    revision carries no library), and refuses a tree without
    `client/native_bin/libopensro_native.so`. Every head run must log ON and every base run must
    not, or the gate fails with
    `FAIL native readers <state>, this side must be <ON|not ON>`.
  - The self-test is `PERF_SELFTEST_DROP_LIB=1 client/tools/perf_gate.sh --ab-env OPENSRO_NATIVE=0
    --sites jangan --runs 1`. It ships the copy without its library and must fail on the first
    head run.

Per function, `OPENSRO_PARSE_PROFILE=1` makes the client print `PARSEPROF` lines
(`client/scripts/pk2/parse_profile.gd`): a table of every reader's time on the main thread and on
the workers, once after the boot tables and once with the entry's LoadTimings summary. Round 667
ranked the port by these lines.

`client/tools/native_parity.gd` holds the two paths to each other on the real archives, and
`client/tools/native_parity_models.gd` does the same for every `.bms`, `.ban` and `.bsk` (round 669).
`client/scripts/pk2/native_assets_test.gd` does the same on synthetic input, and checks the
fallback when the library is absent (`NO_NATIVE=1 client/tools/remote_godot.sh tests`).

A box directory synced before round 704 (the rename) keeps its old `srrevamp_native.gdextension`
beside the new `opensro_native.gdextension`, because a sync only adds files: delete the old one.

The text tables (round 671) have their own pair: `table_parity.gd` runs every ported reader both
ways on every `.txt` of every archive (about 70 s; `--max-fails=N` prints more FAIL lines), and
`client/scripts/npc/native_tables_test.gd` on synthetic tables. `probe_table_cost.gd` prints, per
boot and entry table, what the GDScript decode, line split and tab split cost and what each reader
costs both ways:

```
client/tools/remote_godot.sh script res://tools/table_parity.gd -- --pk2-dir=/opt/sro-files/client
client/tools/remote_godot.sh script res://tools/probe_table_cost.gd -- --pk2-dir=/opt/sro-files/client
```

### Skinned map objects: where the vertices go (round 648)

`probe_map_anim_pose.gd` builds one map object the way the world does (ObjectLoader, then
MapAnimation) and CPU-skins every skinned piece at the given clip times, printing each piece's
box still against posed, and each bone's `.bsk` rest against the clip's first key. The reeds'
streaks were one line of it: `posed size (3.7e24, ...)` against `still size (154, 22, 104)`.
`census_bsk_bind.gd` walks every `.bsk` in Data.pk2 and prints the skeletons whose composed rest
disagrees with the world binds the file stores, and whose root local is unset.

```
remote_godot.sh script res://tools/probe_map_anim_pose.gd -- --pk2=$PK2/Data.pk2 \
  '--file=res/nature/china/dunhuang/reed/fw_cd_reeds_l.bsr' --seconds=0,0.5
remote_godot.sh script res://tools/census_bsk_bind.gd -- --pk2=$PK2/Data.pk2
```

`census_unskinned_pieces.gd` (round 816) lists every animated skeletal model's pieces with no bone
palette -- the ones the original draws still in the model's own space (the storage keepers' chests)
-- and `render_npc.gd --frame=N --yaw=D` renders a model posed, from any side.

```
remote_godot.sh script res://tools/census_unskinned_pieces.gd -- --pk2=$PK2/Data.pk2
```

`audit_input_bleed.gd` (round 818) opens every game window and pushes a mouse motion (and, with
`--wheel=1`, a wheel step) at every few pixels of each on-screen drawn control, counting what reaches
`_unhandled_input` -- where the world walks and zooms. It should print `TOTAL leaking points: 0`.

```
remote_godot.sh script res://tools/audit_input_bleed.gd -- --pk2=$PK2/Media.pk2 --wheel=1 [--panel=guild] [--step=4]
```

`window_hole_census.gd` (round 858) opens every HUD window and box, one at a time, and measures
where each lets the world show through (`HoleCensus`, `scripts/ui/hole_census.gd`: a magenta and a
green ground straight behind the window, the pixels that differ inside its drawn area). It prints
`HOLES <window> full <n> part <n>` and a `PIECE` line per hole, naming what is drawn there:
`UNCOVERED` (nothing -- a missing piece) or the topmost art and its texel alpha (the art's own
transparency, which the original draws too). A real renderer is needed (the frame is read back):

```
su - ghidra -c "flock <lock> <dir>/tools/xwl_run.sh -s 1920x1080 <godot> --rendering-method forward_plus \
  --rendering-driver vulkan --resolution 1920x1080 --path <dir> --script res://tools/window_hole_census.gd \
  -- --pk2=$PK2/Media.pk2 [--panel=help ...] [--out=<dir for the magenta frames>]"
```

In a real client run the same measure is `OPENSRO_QA_HOLES=LoginWindow,...` (node names, measured
`OPENSRO_QA_HOLES_AT` seconds after the scene's `_ready`; Login, CharacterSelect, CharacterCreate,
Boot and World3D) or the QA input step `holes:<name>` in the world.

`OPENSRO_QA_NOWATER=1` builds no block water, for a pixel diff that measures what the water draws
(round 648's water-on/off diff). A lane that must not stop other lanes' renders runs its client with
`xvfb-run -a ... --write-movie` under its own lock instead of `qa_shot.sh`, whose start-up reap
kills every Godot on the box.

### Character appearance: the 52 bodies, Height and Volume (round 683)

`measure_create_cycles.gd` (round 685) builds a piece of the customize screen, lets it run, frees
it and prints the engine's object count and static memory after each cycle -- `--mode=screen` (the
whole scene), `backdrop`, `appearance`, `preview` -- so growth per cycle is pinned to the piece that
leaks it; `--mode=swaps` prints the preview's swap times over every Figure, weapon and set, cold
then cached. Run it headless on the box with the archive variables set
(`res://tools/measure_create_cycles.gd -- --mode=backdrop --cycles=4 --race=china`).

`appearance_probe.gd` checks `CharCatalog` against charselect.md (52 Figures, 5 + 9 weapons, a
shield per race, 3 armour sets per race and sex, 104 ids), builds every Figure with a kit through
`CharacterAppearance` (cold and warm build times), measures the head bone at Height 0/2/4 and the
CPU-skinned girth at Volume 0/2/4, and with `--out` renders the 52 at each Height and Volume plus
one body per race and sex side by side. A failed check prints `PARITY FAIL`. It needs a GL context
for `--out`, so a lane runs it under its own lock with `xvfb-run -a -s "-screen 0 1600x1200x24"
vglrun -d egl0 ... --rendering-driver opengl3 --resolution 1600x1200 --script
res://tools/appearance_probe.gd -- --pk2=$PK2/Data.pk2 --media=$PK2/Media.pk2 --out=/var/tmp/<lane>/shots`.
Without `--out` it runs headless through `remote_godot.sh script`.

`avatar_probe.gd` (round 789) checks avatars against the archive: how many avatar ids find their
charactervisualchange ConditionID-2 row by TypeID word and Param7 (`AVATAR CENSUS`; MEASURED 1,347 of
1,355 on the box), that no devil's spirit has a ConditionID-1 row, how many men's hats hide the hair by
their own attachable block (`AVATAR HAIR`, `--hats=<n>`, 0 skips), and one China man and one Europe
woman in a full armour set with a hat, a dress, an attachment and a flag, built with the arbitration
on and off (`AVATAR BUILD` lines: what each draws). With `--out` (GL context, as appearance_probe) it
renders each pair, off left and on right, front and back. `--hat= --dress= --attach= --flag=` pick
the avatars, `--race=china|europe|both` the bodies. A failed check prints `PARITY FAIL`.

`--showthrough=1` (GL context) measures how much of each worn armour set the body's own pieces cover,
front and back, in flat colours (`--showthrough=all` for every Figure). `--stdir=<dir>` saves the
frames, `--shrink=<f>` scales every body piece towards its bones first, `--bind` skips the idle pose,
and `--norender` skips the lineups. `probe_body_armour.gd --body=<.bsr> --items=<a.bsr,b.bsr>` counts
an item's vertices that sit on a body vertex (headless; pass paths with `/`, which survive the ssh).

### Avatar items and retextures: `avatar_retexture_probe.gd` (round 789)

`avatar_retexture_probe.gd` builds avatar items (or any worn item) through `CharacterAppearance` on
the first Figure of each race of the item's sex, and checks a new item's whole chain:

- `--chain=<id,...>` (headless, `remote_godot.sh script`): the row's name (through the tables
  `textdataname.txt` lists), its icon, its `.bsr`, the `.bsr`'s material and meshes, the `.bmt`'s
  layers and their `.ddj`, each with the layer that served it (`overlay` or `archive`); a link that
  does not resolve is `PARITY FAIL`.
- `--items=<id,...>` / `--outfits=<id+id,...>` with `--out=<dir>` (GL context): front and back of
  each item (or group worn together) on a China and a Europe body, one PNG per entry.
- `--dump=<dir>` with `--items`: each item's meshes as JSON (bind-pose positions, normals, UVs,
  triangles) for a texture painter. Game data: keep it on the box.
- `--overlay=<dir>`: loose files under `<dir>` by their pk2 path, served before the archives
  (`<dir>/res/item/avatar/x.bsr` answers `res\item\avatar\x.bsr`, case ignored). It is the probe's
  stand-in for the pack layer, so an unpacked `.pk3` can be checked before the client reads packs.

GL runs need `xvfb-run` + `vglrun` as `appearance_probe.gd` does; round 789's lane used
`/var/tmp/x789/src/gl.sh <log> res://tools/avatar_retexture_probe.gd -- --pk2=... --media=...
--overlay=/var/tmp/x789/pack --out=/var/tmp/x789/shots --outfits=78901+78903,78902+78904`.
The texture formats and the `.bsr`/`.bmt` copies are made with `server/cmd/ddjtool` and
`server/cmd/retexture`; the recipe is `docs/rounds/r789x.md`.

### Avatars live, end to end (round 789 lane E)

The scripts are `/var/tmp/e789/*.sh` on the box and `docs/rounds/r789e.md` (a server with
`-client-packs`, the CSVs exported through the pack, a GM account, the clients under their own lock).
The hooks, all QA only and all needing `--server`:

- `OPENSRO_QA_EQUIP_BAG="300:201=78901,330:200=78903"` puts the bag's avatar down on the equipment
  window (HudPanels' avatar drop, 0x7034 type 0x24); `OPENSRO_QA_AVATAR_OFF="<tick>:<storage slot>"`
  takes one off (0x23).
- `OPENSRO_QA_AVATAR_LIVE="<tick>:show|hide,..."` opens the inventory in its avatar view over the
  server's own avatar list and draws every worn avatar's tooltip down the right edge (`QA AVATAR LIVE`,
  `QA AVATAR TIP`); `OPENSRO_QA_AVATAR_VIEW=1` is the same view with no server.
- `OPENSRO_QA_GRANT="<tick>:<item id>:<option>[:<confirm tick>]"`, with the blacksmith's grant window
  open (`OPENSRO_QA_TALK=NPC_CH_SMITH@260 OPENSRO_QA_TALK_PICK=2@320`, standing there by `--at
  330,1380`), puts the bag item down on it, prints every row (`QA GRANT row`), selects the first whose
  code contains `<option>` (`AVATAR_INT`) and presses Confirm, at `<confirm tick>` when given so a
  frame shows the selection; `QA GRANT drawn` lines say what the rows draw.
- `OPENSRO_QA_SHOTS_FROM=<tick>` holds `--shots` back until the server has dressed the player.
- Loading times: leave `--disable-vsync` out of the job. Players have vsync on, and without it a quad core's login
  window takes the processor from the background loads (round 1192).
- `OPENSRO_QA_LOGIN_HOLD=<seconds>` with `--reconnect-via-login` keeps the login window up that long before the
  scripted sign-in, as a player typing would (round 1192).
- `OPENSRO_QA_SELECT_HOLD=<seconds>` with `--reconnect-via-login` keeps the select screen up that
  long (the character selected half way, the camera flying to it) before the scripted start, so the
  lobby record's avatars are on the movie frames (`QA SELECT HOLD` lines name the frames).
- `OPENSRO_QA_STATS_LOG=1`'s `QA STATS` lines carry STR and INT, for a granted option.

Two clients: `--second-client "OPENSRO_QA_ACCOUNT=...|OPENSRO_QA_CHARACTER=...|OPENSRO_QA_COMMANDS=/tp
130 20|OPENSRO_QA_RECONNECT_VIA_LOGIN=1|OPENSRO_QA_SELECT_HOLD=1"` (a `--scene Login.tscn` run must
pass `OPENSRO_QA_RECONNECT_VIA_LOGIN=1` itself: qa_shot exports it only after the second client
started). Give a `--reconnect-via-login` run `--region '97\168.m'` too: without it the shots' "region
under the player" is the palace's, 98/168, and the player is drawn a region away from the server's spot.

**A `--server` run's grid is in the server's frame** (round 943). With a server's entry behind it, the
`--region` grid is built in the entry's FrameRegion (`World3D.qa_grid_frame`), so the player's saved
spot, the monsters and a GM move stand where the server has them; `--at` is a local spot of
`--region` itself, wherever the server stood the player. Before, the grid was `--region`'s own
frame: a login on a spot saved in 96/172 with `--region '96\172.m'` drew the player over 95/176
(no terrain) and the void recovery and the server's corrections took turns. `--region ""` leaves
`OPENSRO_MAPM_PATH` empty, and the client takes a player's own entry: the loading screen and the
grid the server's zone names. `OPENSRO_QA_PROBE_TICKS=<n>` prints the `QA <tick> local` line every
n ticks (60), with the world position, frame and clock while the player is off every region.

### Bodies in the world: clips, T-poses and feet (round 689)

`body_anim_probe.gd` (headless, `remote_godot.sh script`) builds every one of the 52 Figures and,
for each core action (stand, walk, run, the four plain-attack types, hit, die, sit down, sit, stand
up) in `default` and every weapon group the race can hold, resolves the clip and checks it plays
(the file is there, parses and drives the skeleton's bones). `--lookup=world` is BodyAnimations
(the client's READ rule); `--lookup=old` the lookup World3D used before round 689, for the
before/after. A clip that does not play prints `TPOSE ...` and `PARITY FAIL`; `FIGURE` lines give
each body's lowest skinned point at bind and at its stand clip's first frame (`feet`).

In the world, `OPENSRO_QA_LINEUP` (scripts/world/qa_lineup.gd) spawns the Figures through the
other-player path and prints a `LINEUP` line per body per phase (`posed yes|TPOSE`, `feet` against
the walkable surface) and a `LINEUP SUMMARY`; `OPENSRO_QA_LINEUP_SHOTS=<dir>` saves the screen.
It needs a GL context; the lane runs it under its own lock, in real time and without the movie
writer, e.g. `/var/tmp/world689/gl.sh <out> <env file>` with `OPENSRO_MAPM_PATH=97\168.m`,
`OPENSRO_QA_AT=1002,1100`, `OPENSRO_QA_LINEUP=all`, `OPENSRO_QA_LINEUP_WEAPONS=each`,
`OPENSRO_QA_LINEUP_ACTIONS=stand,run,sit,attack`, `OPENSRO_QA_LINEUP_QUIT=1`. With
`OPENSRO_QA_LINEUP=none` and `OPENSRO_QA_SERVER` it measures the player and the server's other
players instead (`OPENSRO_QA_CREATE=ref:scale:chest:legs:feet:weapon` makes the character; the
live pair is `/var/tmp/world689/live.sh`). The world needs `OPENSRO_MAPM_PATH` offline: without it
the grid builds no cells and the lineup never finds ground.

### A crowd's animation: the shared skin and the baked poses (round 738)

`crowd_anim_probe.gd` runs headless through `remote_godot.sh script ... -- --pk2=... --media=...`,
for about a minute. It measures three things against the real archives:

- **The shared skin (A2).** It builds the 52 Figures, each at Volume 0, 2 and 4, twice:
  - once with per-piece skins (`CharacterAppearance.canonical = false`, the old way);
  - once with the one shared skin.

  It CPU-skins every visible vertex of both builds under a stand and a run pose. It prints the
  worst distance between the two builds (round 738: 0 over 1,184,652 vertices; over 1e-4 is a
  `PARITY FAIL`). It also prints the skins and binds each build registers on a body skeleton.
- **The pose quantum (A3).** For every clip those bodies play, the worst bone displacement of the
  baked pose against the exact one, with the bone named.
- **One frame's motion (A4).** The worst bone motion in 1/60 s, in pixels at 300 and 900 units.

In the world, `QaCrowdProbe`'s `anim=<1i34|->` steps switch the round's rules for one step, and
`OPENSRO_QA_CROWD_SKINS=own` builds a boot with the old per-piece skins (`docs/rounds/r738.md`).

### The far crowd on the GPU (round 747)

`CrowdGpu` (`scripts/world/crowd_gpu.gd`) draws far other players as MultiMesh instances skinned in
the vertex shader. `crowd_gpu_probe.gd` holds it to the near path on real Figures (+13 kit, Volume
0/2/4, standing or running), two ways:

- `--mode=cpu`, headless (`remote_godot.sh script res://tools/crowd_gpu_probe.gd -- --pk2=...
  --media=... --mode=cpu`, about a minute): every visible vertex skinned by the body's own skins
  (Godot's sum) against `CrowdGpu.cpu_skin` (the vertex shader's arithmetic on the textures' data).
  Over 1e-3 units is `PARITY FAIL` (round 747: 8e-6 over 22,230 vertices).
- `--mode=pixels --out=<dir>`, on the GPU: the row drawn by the near path, then by CrowdGpu, at the
  same clip times, saved as `<renderer>_<near|far>_<t>.png` for `frame_ab.py` (whose `d2` and `dmax`
  fields round 747 added). Forward+ through `xwl_run.sh ... --rendering-method forward_plus
  --rendering-driver vulkan --script res://tools/crowd_gpu_probe.gd -- ...`, Compatibility through
  `xvfb-run -a ... vglrun -d egl0 ... --rendering-driver opengl3`; a shader that fails to compile
  shows as `SHADER ERROR`.

- `--mode=census` (round 747's review, F8; headless, about 25 minutes): every item the item table
  draws on a body, on the first Figure of each race and sex, and every visible surface's draw kind;
  each item with a blended part (which keeps a body near) is printed.

In the world: `OPENSRO_QA_CROWD_GPU=0` (or `[video] gpu_crowd = false` in `user://settings.cfg`) boots without it, `OPENSRO_QA_CROWD_NEAR=<n>` keeps `n`
bodies near (64), `QaCrowdProbe`'s `anim=1i34` step turns it off for one step (`5` is A5), and its
`ab` step saves the same frame drawn with A5 on and off (`OPENSRO_QA_CROWD_SHOTS=<dir>`), clocks held,
with the near and far bodies' screen boxes for `frame_ab.py --box`. A step may join switches with `+`
(`net+sound`); `farsound` silences only the far bodies' clip sounds and `mute` every effect voice. Each `QA CROWD step` line ends
with `gpu: far=.. groups=.. instances=.. ... kept_near={..}` and `gpu_ms` / `others_ms`.

### Load benchmark

Every map and loading change is measured on the two runs below, before and after, and on nothing
else. The numbers are log lines from `World3D.gd`'s `LoadTimings`
(`client/scripts/world/load_timings.gd`, round 561), never a frame.

**The metric is main-thread work time per frame, not `delta`.** `qa_shot.sh` always passes
`--write-movie`, and Godot's movie writer forces `--fixed-fps`, which "disables real-time
synchronization" (Godot 4.2, command line reference); `editor/movie_writer/fps` is 60 and the
project does not override it, so `_process`/`_physics_process` receive `delta` = 1/60 s on every
frame however long the frame took -- a hitch metric built on `delta` reads 16.7 ms for ever. The
wall clock is no better, because every movie frame pays the writer's readback and PNG (the 0.33 s
a frame above). So `World3D._physics_process` times its own step with `Time.get_ticks_usec()`,
each cell's build is timed around `_load_region_cell` (and the centre cell in
`_load_region_neighborhood`), and the two are summed per drawn frame. Nothing else counts as
work: the loading screen's own build (`LoadingScreen: up ... built in N ms`, 672-711 ms across
round 562's three runs) and the HUD's (`_try_initialize_pk2_ui`) run in `_ready` between physics
steps, so neither reaches `longest work frame` -- they are part of `D` below, and the screen's
cost is read from its own line. Three lines carry it:

- `World3D: cell 97/167 built in N ms at frame f (terrain T [...], objects O [...], npcs P
  [tables])` -- one per cell as it is built. The three group totals are
  the stopwatches around the phases (the same numbers the `region grid loaded` split has summed
  since round 156) and are **main-thread time only**; the bracketed sub-phases are laps inside
  them, and need not add up to the group. Since round 565 a region's terrain is a job built on the
  main thread (`_terrain_job`: the one-time tables and a snapshot of the caches), a *prepare*
  (`_terrain_prepare`: plain data) and a *commit* (`_terrain_commit`: everything that owns an RID
  or touches the tree), and the terrain list has two shapes:
  - a cell built on the main thread -- the grid's centre, always, and every cell under
    `OPENSRO_SYNC_LOAD=1` -- lists all three halves in order: `terrain T [tiletable, objindex,
    snapshot, read, parse, env, lightmap, textures, mesh, heights, navmesh, walls, navgraph,
    images, upload, setup, collision, wallshape, water, graph]` (`env` the centre's alone;
    `tiletable` and `objindex` are cached after the first call, so only the centre's are
    non-zero);
  - a streamed neighbour (the default) lists the commit alone as its terrain and the prepare after
    the groups, off the main thread: `terrain T [images, upload, setup, collision, wallshape,
    water, graph], objects O [...], npcs P [...]; off the main thread: terrain P [read, parse,
    lightmap, textures, mesh, heights, navmesh, walls, navgraph]`. The off-thread figure is the
    task's own time and is **never** in `built in`, in a frame's work or in the `terrain` group
    totals. A streamed cell's job snapshots -- `_terrain_job`'s and, since round 566,
    `_objects_job`'s (`ObjectTemplateCache.held_keys()`, `ObjectLoader.snapshot_textures`, each
    O(entries)) -- are built at dispatch, between cells, so they are on no cell line (their
    `snapshot` laps are dropped: no cell is open). In play the dispatch runs inside the physics
    step (`_process_stream_queue`), so it counts in that frame's work; under the loading screen
    the drain's coroutine dispatches outside any physics step, so it counts in no frame's work and
    lands in `D`. Neither is measured on its own (round 565's and 566's reviews).

  Since round 566 the objects are split the same way -- `_objects_job` (main thread: the object
  index and a snapshot of the templates held, the textures uploaded and the heightmaps parsed),
  `_objects_prepare` (plain data: `ObjectLoader.prepare_object` per model) and `_objects_commit`
  -- and prepare on the same task, after the terrain (`_cell_prepare`). The objects list has the
  same two shapes: on the main thread `objects O [snapshot, parse, own, models, textures,
  templates, place]`; streamed, `objects O [textures, templates, place]` with `; off the main
  thread: terrain P [...], objects Q [parse, own, models]` after the groups (a lap with nothing to
  do is left out: a cell whose models the world already holds has no `templates`, one with no
  `.o2` stops after `parse`). The objects line of a streamed cell (`World3D: loaded N/M real map
  objects from ...`) ends `-- prepared off the main thread, dispatched at frame f; K template(s)
  built unprepared`: K counts the templates the commit had to build whole on the main thread
  (one released or evicted between the dispatch and the commit), and is 0 when the prepare
  covered them all.

  What the laps are: `read`/`parse` the `.m`; `lightmap` the `.t` decoded to an Image; `textures`
  the ground tiles this world does not hold yet decoded to Images; `mesh` the surfaces as arrays;
  `heights` the collision's data: the region's 97x97 height grid (`TerrainCollision.heights_from_region`,
  round 567), or under `OPENSRO_TERRAIN_TRIMESH=1` the trimesh's face list
  (`MapmTerrainBuilder.surface_faces`, what `create_trimesh_shape()` used to read back out of the
  mesh; the lap was `faces` in rounds 565-566); `navmesh` the `.nvm` read and
  parsed; `walls` the wall triangles; `navgraph` the object navigation meshes and
  `NavGraph.build`; then `images` the ImageTexture uploads; `upload` the ArrayMesh and its
  materials; `setup` the group, the untextured material, the placement and the nodes (round 564's
  lap); `collision` the shape alone -- since round 567 the `HeightMapShape3D` (`TerrainCollision.make_shape`),
  until then and under `OPENSRO_TERRAIN_TRIMESH=1` the `ConcavePolygonShape3D.set_faces` (round
  156's bottleneck, before round 160's archive fix); `wallshape` the walls' shape and body; `water`; `graph` the walkable
  graph's registration. The objects': `snapshot` the job's; `parse` the `.o2` read and parsed,
  and its lists 1 and 2 taken one object per key in the owner's frame (`World3D.region_placements`,
  round 643; the `.o` and `.o2` merged until then); `own` the region's own heightmap, read and
  parsed under Pk2Reader's lock when the grid does not hold it (until round 643 the
  placement-ownership test by height, over the eight neighbours' heightmaps too); `models`
  `ObjectLoader.prepare_object` for every model the world holds no template for (the `.bsr`,
  `.bms`, `.bmt` parsed, the mesh arrays and trimesh faces built, the textures decoded to Images
  and their alpha classified on them); then `textures` the ImageTexture uploads; `templates`
  `ObjectLoader.commit_object` (the ArrayMeshes, materials, shapes and nodes of each new
  template, or a whole unprepared build); `place` the container, and each placement's duplicate,
  transform and add. Every stopwatch is a lap (round 564's rule, held by `load_timings_test.gd`
  for both groups), so the laps cover each group less each lap's whole-ms truncation; outside
  them are only the path check before the job, the log lines the commit prints first, and its
  closing print, unmeasured.
- `World3D: region grid loaded in N ms (terrain T, objects O, npcs P) at frame f -- C cells S ms,
  D ms outside the cells over A awaited frames` -- the drain's total against the cells' own sum.
  **The check is `S <= N`, not equality**: under the loading screen (`OPENSRO_QA_FORCE_LOADING=1`)
  `_ready` puts the screen up and awaits the frame that draws it before the centre cell (round
  562; the drain built it after the centre cell until then), the HUD is built between the centre
  cell and the drain, and the drain awaits a frame after every batch -- all of that is `D`, and
  `A` counts the screen's frame with the drain's own (`_ready` hands it on); on the synchronous
  QA path `D` is small. A sum above the total is a bug in the clock and the line says so. Since
  round 565 the line ends `; terrain X ms prepared off the main thread` when cells prepared on
  tasks -- not in the split or in `S`, which are the main thread's. Cells a frame under the
  screen: threaded (the default), the drain is the only pump while it runs and commits at most
  `LOADING_CELLS_PER_FRAME` = 2 prepared cells a frame, as many as have finished preparing
  (`TERRAIN_JOBS_IN_FLIGHT` = 2 prepare at once). Under `OPENSRO_SYNC_LOAD=1` it is the
  pre-round-565 schedule: a batch is `LOADING_CELLS_PER_FRAME` = 2, but the frame builds three --
  the same frame's physics step runs `_process_stream_queue`, which pops `STREAM_CELLS_PER_FRAME`
  = 1 more from the same `_load_queue` -- the baseline's three `built in` lines a frame at frames
  14-21. Read the cells a frame from the log, not from the constants.
- `World3D: longest work frame W ms at frame f (cell x/y) over F frames since the last summary;
  p95 Q ms; H over 100 ms; longest wall gap G ms at frame f; run longest ...; grid C cells terrain T
  objects O npcs P ms` -- at the end of each drain, every 600 physics ticks (`_qa_step` runs for
  every player, so a real player's log carries it too) and when the world leaves the tree. A
  summary covers the window since the previous one, so the drain's summary is the
  entry and the tick-600 summary is the play after it (a crossing). 100 ms is a reporting bucket,
  not a game value. The wall gap carries the movie writer's floor: compare on the work column.
- `LoadingScreen: up at frame f (media reused|opened|none, N ms; backdrop decoded|missing, N ms;
  built in N ms)` -- the frame the "NOW LOADING" screen joined the tree in (drawn from the next
  one on), whether it read its backdrop through the Media.pk2 the world already held (`reused`,
  every login and teleport since round 562) or opened a reader of its own (`opened`, what every
  screen did before), what that open and the backdrop's decode cost, and the screen's whole
  build. Its place in the log is the entry's first check: it comes before the centre cell's
  `ground textures for` and `built in` lines, or the player watched a black window for the
  centre cell. `OPENSRO_QA_NOUI=1` hides `$UI/Control`, which the screen is a child of, so a
  benchmark run's frames never show it; the log order is the measurement, and a run without
  `NOUI` shows the art from the first drawn frame after the line.

The two runs, verbatim, so before/after numbers come from identical commands. Both hide the HUD
and take the real awaiting drain (the QA path would build the whole grid in `_ready`, one frame);
both sign in to a server, so the entry is the player-shaped one. While the box lock is held by
round 558's orphaned run (2026-09-25), export `GODOT_LOCK=/var/tmp/<lane>/lock` first.

(a) Entry -- the 5x5 grid a player waits for:

```
OPENSRO_QA_FORCE_LOADING=1 OPENSRO_QA_NOUI=1 qa_shot.sh --out /var/tmp/loadbench --server \
  --region '97\168.m' --radius 2 --frames 200
```

(b) Crossing -- a walk west out of 97/168 into 97/167, so in-play streaming is measured too:

```
OPENSRO_QA_FORCE_LOADING=1 OPENSRO_QA_NOUI=1 qa_shot.sh --out /var/tmp/loadcross --server \
  --region '97\168.m' --radius 2 --at 120,1020 --walk 270 --frames 600
```

The start (120, 1020) was picked with `walk_probe.gd` (`--region=97/168 --from=120,1020
--heading=270 --steps=400`, round 561): open terrain at y 0.0 all the way past local x = 0 with no
wall contact, where (150, 1020) stands on `cj_armo` and meets a wall at x = 138. World heading 270
is local -x; at the character table's 50 units a second (`World3D.gd`, `_move_speed`) the edge is
2.4 s, 144 movie frames, in, so the new column streams well inside 600. Read the first
`NAV <tick>: footing settled on terrain at local x, z` line and the `QA 60 local x, y, z` line to
see where the walk really began (the roof-escape can move a start near a building; in the
baseline run tick 60 stood at local 71, 0, 1020 -- fifty units west of the start, as 50 a second
says), and take the crossing's longest frame from the tick-600 summary, not the drain's -- or from
the exit summary if no tick-600 summary printed: `_qa_tick` counts physics steps from `_ready` on,
less the frames `--at` waits for its region (`_qa_step`), so with `--frames 600` the tick-600
summary lands on the run's last frame or two (in the baseline, 576 frames after the drain's at
frame 23), and a run where it lands after `--quit-after` leaves the same window to `_exit_tree`'s
summary. To read a run:
`grep -E 'LoadingScreen: up|built in|region grid loaded|longest work frame|footing settled|^QA +[0-9]+ local' <run>.log`.
The BEFORE for the whole map/loading epic (round 561, 2026-09-25, hardware GL, the commands
above; the full lines and the per-phase sums are in `docs/RE_COMPLETION.md`, round 561):

```
(a) cell 97/168 built in 5373 ms at frame 13 (terrain 1609 [.. tiletable 944, navgraph 212 ..],
        objects 2093 [.. own 319, templates 1670 ..], npcs 1671 [tables 925])   -- the centre
    24 neighbours 231..1120 ms, mean 417, three a frame at frames 14-21 (2 drain + 1 stream)
    region grid loaded in 22752 ms (terrain 7996, objects 5037, npcs 2355) at frame 22
        -- 25 cells 15388 ms, 7364 ms outside the cells over 9 awaited frames
    longest work frame 5374 ms at frame 13 (cell 97/168); p95 2844 ms; 9 over 100 ms
    in play (exit summary, 177 frames): longest work frame 6 ms; p95 6 ms; wall gap 368 ms
        standing at the server's spawn: QA 60 local 960, -32, 960 on object cj_jang_gate at -32.6
(b) longest work frame 328 ms at frame 162 (cell 98/165) over 576 frames; p95 5 ms;
        5 over 100 ms; longest wall gap 723 ms   -- the tick-600 summary; the column
        95..99/165 streamed one cell a frame at frames 160-164, 270..323 ms each
```

AFTER round 562 (the screen before the centre cell, on the archive the world already holds; the
same command, the same box, 2026-09-25; `docs/RE_COMPLETION.md`, round 562, has the full lines and
the frame measurements of a run with the HUD shown):

```
(a) LoadingScreen: up at frame 13 (media reused, 0 ms; backdrop decoded, 674 ms; built in 676 ms)
    cell 97/168 built in 5200 ms at frame 14 (terrain 1575 [.. tiletable 937, navgraph 195 ..],
        objects 1951 [.. own 323, templates 1532 ..], npcs 1673 [tables 939])   -- the centre,
        the frame after the screen's
    24 neighbours three a frame at frames 15-22 (2 drain + 1 stream)
    region grid loaded in 22884 ms (terrain 8004, objects 5015, npcs 2347) at frame 23
        -- 25 cells 15365 ms, 7519 ms outside the cells over 10 awaited frames
    longest work frame 5259 ms at frame 14 (cell 97/168); p95 2919 ms; 9 over 100 ms
    in play (exit summary, 176 frames): longest work frame 7 ms; p95 6 ms; wall gap 366 ms
(b) not re-run: nothing in play changed.
```

The tenth awaited frame is the one `_drain_initial_load` now draws after the centre cell and
before its first batch (the gauge's first tick, which counts the centre): without it round 562's
first run had the first two neighbours in the centre's frame and the longest work frame read
7,506 ms for a 5,234 ms centre cell. The centre cell is what the next rounds are measured on, so
a change that merges it with a batch would show here as a regression and later as an improvement
without either being one; read the cells a frame from the log when the longest frame moves.

AFTER round 565 (a streamed cell's terrain prepared on a worker thread, committed on the main
thread), against BASE re-measured the same day on the same box -- round 561's BEFORE predates
rounds 562-563 (`docs/RE_COMPLETION.md`, round 565, has the full lines). In this block and the
AFTER blocks below, (b)'s column is listed in the order its cells were committed -- 97, 96, 98,
95, 99/165, the same in every crossing run of rounds 565-567 -- not in region order: the 85 ms of
round 567's BASE is 98/165's, not 97/165's (labelled `95..99/165` until round 568; round 567's
review):

```
(a) BASE   cell 97/168 built in 5202 ms at frame 13; three cells a frame at 14-21
           region grid loaded in 22726 ms (terrain 7961, objects 4890, npcs 2331) at frame 22
               -- 25 cells 15181 ms, 7545 ms outside the cells over 10 awaited frames
           longest work frame 5265 ms at frame 13 (cell 97/168); p95 2841 ms; 9 over 100 ms
    565    cell 97/168 built in 5245 ms at frame 14 (synchronous by design); two a frame at 15-26
           region grid loaded in 19711 ms (terrain 2873, objects 5182, npcs 2375) at frame 27
               -- 25 cells 10430 ms, 9281 ms outside the cells over 14 awaited frames;
               terrain 5809 ms prepared off the main thread
           longest work frame 5306 ms at frame 14 (cell 97/168); p95 1772 ms; 13 over 100 ms
(b) BASE   97,96,98,95,99/165: 304, 304, 328, 271, 291 ms at frames 161-165 (terrain 231-262 each)
           longest work frame 334 ms at frame 163 (cell 98/165) over 575 frames; 5 over 100 ms
    565    97,96,98,95,99/165: 105, 127, 123, 73, 69 ms at frames 162-166 (terrain 39-44 each, and
               202-227 ms prepared off the main thread)
           longest work frame 144 ms at frame 163 (cell 96/165) over 570 frames; 3 over 100 ms
```

With `OPENSRO_SYNC_LOAD=1` the same crossing command reads the old schedule back -- three cells a
frame under the screen, the column one a frame at 245-308 ms, `longest work frame 314 ms`.

AFTER round 566 (a streamed cell's objects prepared on the same task as its terrain, committed on
the main thread; the SHIPPED code, whose pump commits a finished cell before it dispatches the
next), against BASE (round 565's code) re-measured the same day on the same box
(`docs/RE_COMPLETION.md`, round 566, has the full lines and the per-phase sums). Until round 566's
second review this block held the first write's run, which dispatched first (crossing 112 ms,
entry p95 1025 ms):

```
(a) BASE   cell 97/168 built in 5208 ms at frame 14 (objects 1974 [.. own 308, templates 1573 ..])
           region grid loaded in 19795 ms (terrain 2810, objects 5346, npcs 2361) at frame 27
               -- 25 cells 10517 ms, 9278 ms outside the cells over 14 awaited frames;
               terrain 5795 ms prepared off the main thread
           longest work frame 5269 ms at frame 14 (cell 97/168); p95 1848 ms; 13 over 100 ms
    566    cell 97/168 built in 5073 ms at frame 13 (objects 1796 [.. own 318, models 1322,
               textures 6, templates 55 ..]; synchronous by design)
           region grid loaded in 18078 ms (terrain 2756, objects 2268, npcs 2434) at frame 29
               -- 25 cells 7457 ms, 10621 ms outside the cells over 17 awaited frames;
               terrain 5916 ms prepared off the main thread; objects 2869 ms prepared off the
               main thread
           longest work frame 5134 ms at frame 13 (cell 97/168); p95 990 ms; 8 over 100 ms
(b) BASE   97,96,98,95,99/165: 108, 123, 123, 70, 69 ms at frames 161-165
               (objects 65, 83, 42, 30, 26)
           longest work frame 140 ms at frame 163 (cell 98/165) over 571 frames; 3 over 100 ms
    566    97,96,98,95,99/165: 50, 46, 87, 51, 49 ms at frames 159-163 (objects 11, 7, 11, 10, 5
               on the main thread; 14-91 ms prepared off it)
           longest work frame 118 ms at frame 161 (cell 98/165) over 571 frames; 1 over 100 ms
```

An earlier run of the same shipped order (the review fix's, before the counter was corrected):
crossing `longest work frame 109 ms at frame 164 (cell 98/165)`, entry p95 947 ms, 7 over 100 ms.

The review fix of round 566 (`_pump_cell_jobs` commits a finished cell before it dispatches the
next; the `prepared again` line counts what a task prepared that another commit had cached),
dispatch-first (A, as first written) against finish-first (B), the same instrumented code, one run
each. Re-run by the second review fix with the corrected count (the first counter took textures a
job only NAMED from its snapshot for decoded ones, and the objects' `here` heightmap for one they
read; its A/B totals, 103 -> 66 and 145 -> 84, are withdrawn):

```
(a) A      region grid loaded in 17858 ms (terrain 2846, objects 2303, npcs 2510) at frame 29
               -- 25 cells 7659 ms, 10199 ms outside the cells over 16 awaited frames
           longest work frame 5090 ms at frame 14 (cell 97/168); p95 954 ms; 13 over 100 ms
           prepared again over the 24 streamed cells: 10 tiles, 8 object navmeshes, 2 heightmaps,
               16 models, 31 object textures (67); `decoded now` sum 58
    B      region grid loaded in 18078 ms (terrain 2756, objects 2268, npcs 2434) at frame 29
               -- 25 cells 7457 ms, 10621 ms outside the cells over 17 awaited frames
           longest work frame 5134 ms at frame 13 (cell 97/168); p95 990 ms; 8 over 100 ms
           prepared again: 3 tiles, 4 object navmeshes, 1 heightmap, 7 models, 13 object textures
               (28); `decoded now` sum 51
(b) A      97,96,98,95,99/165: 53, 51, 94, 49, 49 ms; longest work frame 114 ms at frame 164
               (cell 98/165)
               prepared again over 29 streamed cells: 102
    B      97,96,98,95,99/165: 50, 46, 87, 51, 49 ms; longest work frame 118 ms at frame 161
               (cell 98/165)
               prepared again: 32
```

The first pair (same code but the counter) read (b) 111 -> 109 ms and (a) p95 1004 -> 947 ms: at
one run each the order's effect on those frames is inside the run-to-run spread.

Alpha probes in the load path (`OPENSRO_QA_ALPHA_LOG=1` on command (a); BASE through a throwaway
copy that prints the same line at each of its three `get_image()` probe sites): **0 before and 0
after** -- every layer of every material the 25 cells build is decided by its flag word
(`ObjectLoader.LAYER_FLAG_MASK`), so the readback path was never reached here. Forced with
`OPENSRO_QA_MATS=1` as a control (every solid textured material then consults its fraction):
690 probes before, all texture readbacks; 690 after, 0 readbacks (449 on decoded Images, 241
statistics measured earlier), the same 341 texture/statistic pairs consulted the same number of
times and the same 52 `QA MAT` lines. 327 pairs read identically; 14 differ by at most 0.0002 of
a fraction, and 6 of those gave two values across the readback's own consults while the Image
gives one -- the readback is the unsteady side (none is near a threshold: 0.05 cuts, 0.20
reports).

AFTER round 567 (a region's terrain collision is a `HeightMapShape3D` over its height grid,
`TerrainCollision`, instead of a `ConcavePolygonShape3D` of the mesh's triangles), against BASE
(round 566's code) re-measured the same day on the same box, and the same code with
`OPENSRO_TERRAIN_TRIMESH=1` (the old trimesh, for A/B); `docs/RE_COMPLETION.md`, round 567, has
the full lines, the per-phase sums and the ground probes. The streamed-cell sums are over the
cells' own lines (the entry's 24 neighbours, the crossing run's 29 streamed cells). Which code:
BASE ran `git archive f25ab65`; the 567 and TRI runs ran round 567's code before
`OPENSRO_QA_GROUND_RAYS` was changed to wait for the grid -- a QA-only hook neither run enables
(round 567 says so; its ray runs, `rays3_*`, ran the committed code). The entry's p95 950 -> 914
ms is inside run-to-run spread (TRI, the old collision on the same code, read 957); the frames over
100 ms (9 -> 5, TRI 9) and the per-cell `collision` lap are the numbers that moved (round 567's
review). A crossing's own entry drain (its `region grid loaded` line) is (a)'s command plus
`--at 120,1020`, so it is compared with (b)'s drain below, not (a)'s: round 572 compared its
crossing's 17754 ms with (a)'s 17299, and the review caught it. (b)'s drains were read off
`/var/tmp/r567/{base,after,tri}_cross.log` in round 574; no record had quoted them:

```
(a) BASE   cell 97/168 built in 5035 ms at frame 14 (terrain 1563 [.. faces 7 .. collision 27 ..])
           region grid loaded in 18042 ms (terrain 2753, objects 2248, npcs 2448) at frame 30
               -- 25 cells 7449 ms, 10593 ms outside the cells over 17 awaited frames
           longest work frame 5095 ms at frame 14 (cell 97/168); p95 950 ms; 9 over 100 ms
           24 streamed cells: built in 2399 ms; terrain commit 1177, collision 657 (23-37 each)
    567    cell 97/168 built in 5011 ms at frame 13 (terrain 1528 [.. heights 3 .. collision 0 ..])
           region grid loaded in 17299 ms (terrain 2054, objects 2283, npcs 2421) at frame 29
               -- 25 cells 6757 ms, 10542 ms outside the cells over 17 awaited frames
           longest work frame 5074 ms at frame 13 (cell 97/168); p95 914 ms; 5 over 100 ms
           24 streamed cells: built in 1735 ms; terrain commit 513, collision 0 (every cell)
    TRI    region grid loaded in 18048 ms (terrain 2739, ...); p95 957 ms; 9 over 100 ms
           24 streamed cells: built in 2345 ms; terrain commit 1160, collision 656
(b) BASE   97,96,98,95,99/165: 50, 45, 85, 49, 49 ms at frames 161-165
               (collision 24, 24, 25, 26, 27)
           longest work frame 106 ms at frame 163 (cell 98/165) over 569 frames; 1 over 100 ms
           29 streamed cells: built in 2617 ms; terrain commit 1367, collision 791
    567    97,96,98,95,99/165: 29, 21, 60, 23, 22 ms at frames 162-166 (collision 0 each)
           longest work frame 86 ms at frame 164 (cell 98/165) over 569 frames; 0 over 100 ms
           29 streamed cells: built in 1868 ms; terrain commit 584, collision 0
           its own entry drain: region grid loaded in 17395 ms at frame 30; p95 930 ms;
               5 over 100 ms (BASE 18401 ms, p95 954, 8; TRI 18544 ms, p95 967, 8)
    TRI    97,96,98,95,99/165: 49, 45, 85, 48, 49 ms (collision 24-27); longest work frame 113 ms at
               frame 163 (cell 98/165); 1 over 100 ms
```

The `heights` lap is the prepare's (off the main thread for a streamed cell: 86 ms over the
entry's 24 against `faces`' 193). The heightfield's `collision` lap reads 0 on every cell line --
whole-ms truncation, so under 1 ms a cell. `OPENSRO_QA_GROUND_RAYS=n` (World3D.gd's QA header)
is the regression probe for the ground itself: on an n x n lattice of every loaded region it fires
vertical and slanted rays at the terrain collision and holds each hit to the drawn mesh's own
triangle, sweeps the camera arm's sphere down (`cast_motion`, the camera spring's query) and moves
the player's own body down (`body_test_motion`, move_and_slide's), printing `QA GROUND` lines to
diff between a run and a `OPENSRO_TERRAIN_TRIMESH=1` run.

Rules the off-thread loading items are held to, kept beside the benchmark so the two travel
together. Round 565 (terrain) implements them, and round 566 (objects) holds to them too.

1. **The prepare-thread rule.** A prepare constructs NO Node and NO RID-owning Resource --
   no `MeshInstance3D`, `StaticBody3D`, `ArrayMesh`, `Material`, `ImageTexture` or `Shape3D`;
   Images, packed arrays, Arrays, Dictionaries and the readers' RefCounted structs only -- touches
   neither the scene tree nor the RenderingServer nor the PhysicsServer, and prints none of its
   own lines (they go in the job; the commit prints them in order) -- though a reader it calls
   may still `push_error` from the task on a malformed file (`DdjReader.to_image`'s "failed to
   build Image", `MapmTerrainBuilder`'s "region has N blocks", the `MapmReader` / `NvmReader` and
   object readers' parse errors; worded "prints nothing" until round 568, round 565's review). A
   main-thread commit builds the objects.
   World3D's `_terrain_prepare` is static, so it cannot reach the node's state;
   `terrain_prepare_test.gd` walks a prepared job and fails on any Node or Resource in it other
   than an Image. Round 566: `_objects_prepare` and `_cell_prepare` are static too, and
   `ObjectLoader.prepare_object` writes nothing static (what `_missing` would report and the QA
   lines go in its result, for `commit_object` to report); `objects_prepare_test.gd` and
   `object_loader_test.gd` walk the same way. No texture is read back to decide a material's
   alpha: the probes measure the Image the texture is uploaded from (`ObjectLoader._alpha_stat`),
   and `OPENSRO_QA_ALPHA_LOG=1` prints one `QA ALPHA:` line per probe consulted -- the count of
   alpha probes in the load path, each saying it came from the decoded Image or from a statistic
   measured earlier.
2. **Reads and caches.** The scene tree is not thread-safe, and `Pk2Reader` was not until round
   565: one handle shares one `FileAccess` (a read is a seek then a get_buffer) and one directory
   cache, and it now takes a per-handle lock around both (`pk2_reader_test.gd` runs 4 tasks x 200
   concurrent reads). Every World3D cache a prepare consults is snapshotted into its job on the
   main thread before dispatch (`_terrain_job`: ground tiles by filename and a decoded flag, never
   the texture; the region's cached navmesh; a copy of the object navigation meshes;
   `_objects_job`, round 566: the template paths held, the uploaded textures by key, fourCC and
   measured alpha statistics, never the texture, and the heightmaps the grid holds), and the
   commit merges what the prepare read back into the caches, keeping an entry another commit
   cached first. `_pump_cell_jobs` commits a finished cell BEFORE it dispatches the next (round
   566's review; it dispatched first until then), so the next snapshot holds what that commit
   cached. Each committed streamed cell prints `World3D: cell x/y prepared again what an earlier
   commit had cached -- N ground tile(s), N navmesh(es), N object navigation mesh(es), N
   heightmap(s) the objects read, N model(s), N object texture(s) decoded` (`_prepared_again`,
   counted before its commit merges anything): what its task read or built that a commit landing
   after its snapshot had already cached, so it was thrown away -- a texture only if the task
   decoded it (one its snapshot held is named, not decoded, and not counted -- unless
   `_alpha_stat` decoded it again for a statistic the snapshot lacked and a commit since has
   carried that statistic in, which counts from round 568), a heightmap only if
   the objects read it (not the region's own, taken from the terrain prepare's parse). It can stay
   above zero: a job cannot see what the job preparing beside it will commit (the entry's 24
   cells: 28 finish-first, 67 when the pump dispatched first; `docs/RE_COMPLETION.md`, round
   566). The placement-ownership test's
   neighbour heightmaps are READ ON THE TASK, under the lock, not pre-parsed on the main thread:
   their parse is most of the `own` lap, which pre-parsing would put back in the frame.
3. **The QA-drain contract.** A QA run (`OPENSRO_MAPM_PATH` set, no `OPENSRO_QA_FORCE_LOADING`)
   must still have every cell committed before its first shot, so `_drain_initial_load`'s QA branch
   dispatches, waits for each task (`WorkerThreadPool.wait_for_task_completion`) and commits
   before it returns -- `--shots`, `--radius` and the movie writer keep their contract.
4. **Stale jobs.** A prepared cell is committed only if it is still wanted (not loaded meanwhile,
   still inside the player's window -- else `cell x/y prepared but not committed -- <why>`), and
   a zone change, a new grid and the world leaving the tree wait for every task still running
   and drop it (`N cell(s) still preparing dropped (<why>) -- waited M ms`), so a reconnect cannot
   commit into a freed world. `objects_prepare_test.gd` holds the guard and the drop headless
   since round 568 (no box log of rounds 565-567 carries a `prepared but not committed` line).

`OPENSRO_SYNC_LOAD=1` is the escape hatch for one release after round 565: every cell's terrain
and (round 566) objects are prepared and committed on the main thread on the pre-round-565
schedule (above), for a tester to fall back to or compare against. It restores the SCHEDULE
only, not the old code: the terrain still runs `_terrain_prepare` then `_terrain_commit` with
the collision round 567 gives it (the heightfield; the faces `MapmTerrainBuilder.surface_faces`
builds under `OPENSRO_TERRAIN_TRIMESH=1`), and the objects `_objects_prepare` then
`_objects_commit`, through the split `ObjectLoader` (`prepare_object` then `commit_object`) and
the trimesh faces `ObjectLoader._piece_faces` builds -- back to back on the main thread. The
grid's centre is built on the main thread either way -- its height anchors every neighbour and
its environment lights them.

`dump_ddj.gd` — writes any real `.ddj` texture out as a PNG, and reports its fourCC, the format it
decompresses to, and how many texels are opaque, transparent or partial. Written to settle which
spelling of the region minimap filename was real (`<y>x<x>.ddj`), and useful whenever a texture
renders wrong and the question is whether its alpha survived decoding.

`check_object_yaw.gd` — measures which yaw convention places map objects where a region's own
`.nvm` says they are: every navmesh object's navigation mesh is placed under eight candidate
conventions and scored against the cells that list it and the object-to-object linked edges, with
`--scan` to sample regions across the map and `--list` to name the objects whose yaw can tell the
conventions apart. Written for round 506, where it confirmed (with the client binary's own matrix)
that the game's turn is the negated yaw.

`probe_monster_front.gd` — measures which way each roster monster's body faces in the space its
skeleton is placed in: the mean toe-minus-foot bone vector and the head-minus-pelvis offset, at the
bind pose and at the walk clip's first frame, with the player's body (`CHAR_CH_MAN_FIGHTER`, local
-Z) as the control -- the run counts only if its last line says the control reads -Z. It resolves
each species the way World3D does (by code, then by display name) and prints one `MODEL <bsr>
<front>` line per model; those are `MonsterMotion.FRONT_BY_MODEL`. Headless, renders nothing; ship
the working copy first (`script` does not sync):
`client/tools/remote_godot.sh sync && client/tools/remote_godot.sh script res://tools/probe_monster_front.gd -- --pk2=/opt/sro-files/client/Data.pk2 --media=/opt/sro-files/client/Media.pk2`.
Written for round 533, where all seven roster models read -Z. `--all=1` (round 673) measures every
model a `MOB_` row draws (155) instead of the roster and ends with a `TALLY` line: 117 read -Z, 36
name no axis, 2 (the event Jinn pets) read +Z on one weak reading, none +-X -- the evidence for
`MonsterMotion.MODEL_FRONT`, which since round 673 turns every drawn model (the table is gone).

`plate_pixels.py` (round 673) counts a name plate's own pixels in a movie frame where the client
says it projects: a run with `OPENSRO_QA_SHOTS` and `OPENSRO_QA_PLATES=1` prints one `QA PLATE`
line per monster at each shot (its distance from the camera and from the player, its screen point),
and the tool counts cream-beside-black pixels in a 140 x 22 box there. Pure Python (the box has no
PIL); run it on the box against the run's directory: `python3 plate_pixels.py <dir>` (add `--white`
for the round's retail monster look -- white glyphs on a translucent box, no outline -- which
counts pixels >= 235 in every channel instead). Round 673's
before/after: the same monster 73 from the player had 97 plate pixels at camera distance 87 and none
at 103 (looking straight down) before, and its name at every shot after.

`probe_seasonal.gd` counts what round 583's seasonal filter leaves out of real regions. It runs
World3D's own `_objects_job` and `_objects_prepare` over each region (Jangan's nine by default,
`--region=<y>/<x>` for others) and prints the hidden count per set. It also counts the seasonal
object records in each region's `.nvm`. `--seasonal=<list>` stands in for `OPENSRO_SEASONAL`,
which the remote runner does not pass through. `--full=1` runs the prepare to the end, reading
every model, and counts the seasonal pieces still among the placements (`DRAWN`). It is headless
and takes seconds. Ship the working copy first:
`client/tools/remote_godot.sh sync && client/tools/remote_godot.sh script res://tools/probe_seasonal.gd -- --map=/opt/sro-files/client/Map.pk2 --data=/opt/sro-files/client/Data.pk2`.

`render_asset.gd` — loads a real mesh + real texture from a real pk2 archive through this
project's own readers (`Pk2Reader`, `BmsReader`, `DdjReader`) and renders a screenshot to disk.

`render_skeleton.gd` — loads a real `.bsk` skeleton file (not necessarily from a pk2 — real
samples so far have only been found as loose files, see `docs/protocol/BSK_FORMAT.md`) through
`BskReader` and renders its bone hierarchy (a line segment per bone-to-parent connection, a small
sphere at each joint) to disk.

`render_skeleton_animated.gd` — loads a real `.bsk` skeleton and a real `.ban` animation, applies
the animation's rotation (relative to its own first keyframe) to one named bone and all of its
descendants via simple forward kinematics, and renders two screenshots (bind pose vs. animated
pose) so the movement is visible as a before/after comparison. The `.ban` and `.bsk` files don't
need to be from the same character/skeleton — this demonstrates the playback mechanism against
any real keyframe data landing on a matching bone name, not a claim that a specific animation
belongs to a specific skeleton.

`render_skeleton3d_animated.gd` — the real-engine counterpart to `render_skeleton_animated.gd`:
loads a real `.bsk` skeleton and a real `.ban` animation, builds an actual Godot `Skeleton3D` via
`Skeleton3DBuilder`, and applies the animation's rotation via `Skeleton3D`'s own pose-rotation
propagation (not manual per-bone math) — every descendant bone moves correctly through the
engine's real hierarchy. Renders the same bind-pose/animated-pose before/after comparison.

`render_character.gd` — loads a real `.bsk` skeleton and a directory of real body-part `.bms`
meshes (loose files — see `docs/protocol/BSK_FORMAT.md`), assembles them rigidly via
`CharacterAssembler`, and renders a screenshot. Rigid, because it predates the finding that
`.bms` carries per-vertex skinning after all (`docs/protocol/BMS_FORMAT.md`); the game itself
assembles a character through `SkinnedBsrAssembler` from its `.bsr`.

`check_item_requirements.gd` — characterises the item table's equipment rows against a real
archive: that column 52's worn model exists in Data.pk2 for every row (7,264 of 7,264), that the
code name's race/gender/piece letters agree with `Country`/`ReqGender`/`TypeID4`, and which
requirement types occur (1, and the six European mastery ids). The measurements behind
`docs/protocol/ITEM_FORMAT.md`.

`extract_pk2_file.gd` — copies one file out of a pk2 archive to disk, for picking a format apart
offline against several files at once (how the `.bsr` animation-group layout was settled). What
comes out is game data: keep it in a scratch directory, never in the repo.

`dump_text_table.gd` — prints any `server_dep\silkroad\textdata\*.txt` table with every column
numbered, so a column index can be read off rather than counted; several of those tables carry
their own header row naming the columns. `dump_ddj_sizes.gd` prints the pixel size and
compression of named `.ddj` textures — a frame's insets, a name plate's cap width — so those
numbers are measured rather than eyeballed. Both take forward slashes in archive paths, because
backslashes do not survive ssh and su to the render box.

`check_2dt_files.gd` — reads every `res_ui\*.2dt` window file in a real `Media.pk2` with
`TwoDtReader` and checks each the way the client's loader takes it: the size is exactly
`4 + count * 976`, one root at record 0, every (parent, grandparent) link resolves, the string
fields are ASCII, and every texture piece `TwoDtBuilder` derives exists in the archive. It also
measures the tile-before-content draw order the builder relies on. `docs/protocol/2DT_FORMAT.md`
is the format.

`render_map_objects.gd` — loads a real `.o` (`Map.pk2` object-placement) file through
`MapoReader` and renders a top-down scatter of every placed object's real world position, colored
by type ID, to disk. Doesn't resolve type IDs to real `.bsr` models — no mapping from a `.mapo`
type ID to a resource path has been found anywhere in this project's data (see
`docs/protocol/MAPO_FORMAT.md`), so this renders simple colored markers, not the actual scenery.

## Godot runs on the render box, never here

AGENTS.md's hard rule. `remote_godot.sh` ships the working copy to
`192.168.10.78` and runs the command there, so following it is one line:

```
client/tools/remote_godot.sh check     # every script and scene compiles
client/tools/remote_godot.sh tests     # every *_test.gd (discovered, not listed)
client/tools/remote_godot.sh script '--script res://tools/dump_layout.gd -- --pk2=... --file=ifinventory'
client/tools/remote_godot.sh sync      # ship the working copy, run nothing
```

`check` and `tests` run the import first, because `check_scripts.gd` cannot
tell a broken script from an unregistered `class_name` on a cold cache.

`tests` marks a suite failed on a `FAIL` line, a `Parse Error`, or a
`SCRIPT ERROR` -- Godot's line for a GDScript runtime error (a call on a
freed instance, a script that failed to compile). Such an error aborts only
the function it happened in and lets the suite go on to `ALL PASS`, so
until round 556 a suite could pass while a script errored (round 522 saw
`hud_window_test.gd` do it on every run; round 551's freed-panel negative
printed the error and `ALL PASS` in one output). The `at:` line under the
error is printed with it. `ERROR:` does not fail a suite: readers
`push_error` on the bad input their negative cases feed them (20 of 85
suites in round 556's audit), and the dummy renderer reports leaked RIDs
at exit (3 more: `character_assembler`, `monster_assembler`, `hud_window`).
A suite that errors in `_init` before its `quit()` does not fail;
it hangs, because the run never ends -- put the checks in a callee, or
reach a method through `has_method`/`call` so a missing one FAILS instead.

## NPCs in a render (round 708)

Only a server spawns NPCs now. A run without `--server` sets `OPENSRO_QA_LOCAL_NPCS=1` (QA only):
the client builds spawn records from the archive's own `npcpos.txt` and faces them by the
`NpcFacing` stand-in, as before round 708; `perf_gate.sh` sets it on both sides. A `--server` run
gives the server NPCs when `npcpos.csv` and `monsters.csv` (or `npcs.csv`) sit beside the pk2s or
are named by `OPENSRO_NPCPOS_CSV` / `OPENSRO_MONSTERS_CSV` / `OPENSRO_NPCS_CSV`, with
`OPENSRO_NEST_DB_DIR` for the nest angles; otherwise it falls back to `OPENSRO_QA_LOCAL_NPCS`.
**Note:** `-npcpos-csv` and `-monsters-csv` are also the monster roster's inputs, so such a run's
roster monsters stand at their real npcpos spots with their table numbers, not at the own-design
anchors a run without them uses -- compare monster views only between runs with the same inputs.
`OPENSRO_QA_NPC_FACING_AUDIT=1` prints, for each NPC turned by the server's angle, the navigation
graph's open side and the angle between them (`QA NPCFACE`). A shot may name its region:
`name@x,z,97/168:yaw,pitch,dist`.
