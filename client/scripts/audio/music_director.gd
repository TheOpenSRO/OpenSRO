extends Node
class_name MusicDirector

## The zone music and the ambient beds (round 612): the node that turns
## ZoneMusic's and AmbientBeds' decisions into players. It lives under the
## "Audio" autoload as its child "Music" (`Audio.music`), so the world and
## the front-end screens reach it the same way:
##
##   Audio.music.set_area_at(region_x, region_y, local_x, local_z)
##       the player's position, every few ticks (World3D) -- resolves the zone
##       name in the English regioninfo.txt (RECT first, then ALL) and calls
##   Audio.music.set_area(zone_name)          SetArea (vslot_026)
##   Audio.music.enter_loading(reason)        the loading screen: silence
##   Audio.music.play_intro()                 the title screen's IntroBGM
##   Audio.music.push_bgm(name, level) / pop_bgm(all, level)
##       the override levels: ZoneMusic.LEVEL_SIEGE (1) is fortress war's
##       fortress_war.ogg (Siege_OnStructAllInfo 0x89624d pushes it, READ),
##       ZoneMusic.LEVEL_SCRIPT (3) a script's S_SetBGM (Process_S_SetBGM,
##       FUN_00509950, READ). Nothing in this client calls them yet; they are
##       the hooks for the siege and scene systems.
##   Audio.music.set_game_hour(h)
##       THE CLOCK (round 786): the game clock's hour (GameClock.hours, from
##       the server's 0x3020 / 0x3027; docs/protocol/game_clock.md), told by
##       World3D with the zone label's tick. Retail reads its clock as hours
##       (FUN_008b01b0) and picks the night list for h < 4 or h > 20 at each
##       zone change (READ). Before a clock (a server older than round 786)
##       the hour is -1 and the DAY list plays -- recorded, not guessed.
##
## Every music change logs one line, `AUDIO bgm: <zone> -> <file>`, and every
## ambient start `AUDIO ambient: <zone> <day|night>: beds [...], <n> one-shots`;
## ZoneMusic and AmbientBeds say what is READ and what is ours.

## The English region table (65 sections, MEASURED) -- Data.pk2's root copy,
## md5-identical to Media.pk2's server_dep one; the Shader\ copy the zone
## label reads names only 15 Korean zones.
const REGIONINFO_PATH := RegioninfoReader.ENGLISH_PATH

var music := ZoneMusic.new()
var _seasons := []
## OURS. A Christmas playlist spans adjacent towns and fields. Keep
## the last known music area across gaps in the region table, as SetArea
## keeps playing there. A load or world exit clears that association.
var _bgm_zone: EnvSoundTable.Zone
var _carols := []
var _carols_loaded := false
var ambient := AmbientBeds.new()
## The area SetArea last took ("" = none).
var area := ""
## Game hour, or -1 for "no clock" (day).
var game_hour := -1.0

var _bgm_player: AudioStreamPlayer
var _bed_players: Array = []
## Normalised path -> Array of one-shot players.
var _shot_players: Dictionary = {}
var _env_table: Dictionary = {}
var _env_loaded := false
var _regioninfo: RegioninfoReader.ParsedTable = null
var _regioninfo_loaded := false
var _rng := RandomNumberGenerator.new()
var _intro_bgm := ""
var _intro_loaded := false
var _clock_logged := false
## Seconds until the one-line playing report after a start (-1 = none due).
var _report_in := -1.0
## Decodes running on a WorkerThreadPool task (review follow-up): each
## {id, label, t0}. A zone's track, beds and one-shots decode there, so no
## large file decodes on a gameplay frame; what waits for them is below.
var _tasks: Array = []
var _dirs_warmed := false
## Data.pk2 folders the first effect sounds come from (effectsound's folders,
## MEASURED: player, monster, ui and env hold most rows).
const WARM_DIRS := ["ui", "player", "monster", "env", "skill", "common"]
## A track whose start order came before its decode finished.
var _waiting_track := ""
## The current list's beds wait for their decode.
var _beds_waiting := false

func _ready() -> void:
	_rng.randomize()
	_bgm_player = AudioStreamPlayer.new()
	_bgm_player.name = "BGM"
	_bgm_player.bus = AudioOptions.BUS_BGM
	add_child(_bgm_player)
	_bgm_player.finished.connect(_on_track_finished)

## Every decode task is waited for before this node goes (round 754): Godot
## 4.7 frees a finished but never-waited task's Callable at its pool's
## shutdown, after the scripts are gone, and the process aborts at quit
## (MEASURED, round 754's probe of one never-waited task: rc 134 under 4.7.2, leak lines
## only under 4.2.2).
func _exit_tree() -> void:
	for t in _tasks:
		PoolWait.task(t["id"])
	_tasks.clear()

func _process(delta: float) -> void:
	_poll_tasks()
	music.advance(delta)
	_drain_commands()
	var options := _options()
	_bgm_player.volume_db = music.fade_offset_db(AudioOptions.slider_db(options.bgm) if options != null else 0.0)
	if _report_in >= 0.0:
		_report_in -= delta
		if _report_in < 0.0:
			print("AUDIO bgm: %s playing=%s at %.2f s of %.2f s (player volume %.1f dB on the BGM bus)" % [
				music.sounding, str(_bgm_player.playing), _bgm_player.get_playback_position(),
				_bgm_player.stream.get_length() if _bgm_player.stream != null else 0.0, _bgm_player.volume_db])
	if options != null and options.env_muted:
		return
	for s in ambient.advance(delta, func(): return _rng.randi()):
		var shot: AmbientBeds.Shot = s
		_play_shot(shot.file)
		if not shot.played:
			shot.played = true
			print("AUDIO ambient: %s one-shot %s first play, next in %d s" % [area, shot.file, shot.countdown])

# --- the zone -----------------------------------------------------------------

## The zone at a region-local position, from the English regioninfo.txt,
## or "" when no row claims it.
func zone_at(region_x: int, region_y: int, local_x: float, local_z: float) -> String:
	var table := _region_table()
	if table == null:
		return ""
	return table.zone_name_for_position(region_x, region_y, local_x, local_z)

func set_area_at(region_x: int, region_y: int, local_x: float, local_z: float) -> void:
	set_area(zone_at(region_x, region_y, local_x, local_z))

## Re-evaluate just the soundtrack on a live event change. Ambient
## beds keep their clocks and higher-priority scripts still win.
func set_seasons(sets: Array) -> void:
	if _seasons == sets:
		return
	_seasons = sets.duplicate()
	if _bgm_zone == null:
		return
	var selected := _area_track(_bgm_zone)
	if selected == music.zone_bgm:
		return
	var outcome := music.enter_area(true, selected)
	_drain_commands()
	print("AUDIO bgm: %s -> %s (%s)" % [area, selected, outcome])

## The region file labels caves and arenas FIELD too. Use the normal
## town/field music families plus the two desert tracks instead. The
## survival colosseum borrows a town track but has its own event.
static func christmas_area(zone: EnvSoundTable.Zone) -> bool:
	if zone.name == "Survival_Colosseum":
		return false
	var parts := zone.bgm.to_lower().get_basename().split("_")
	return zone.event_tracks.has("christmas") or "town" in parts or "field" in parts \
		or zone.name in ["Arabia_Desert", "Phantom_Desert"]

static func carol_files(paths: Array) -> Array:
	var tracks := []
	var pattern := RegEx.create_from_string(r"^event_carol_[0-9]{2}\.ogg$")
	for path: String in paths:
		if pattern.search(path) != null:
			tracks.append(path)
	tracks.sort()
	return tracks

func _area_track(zone: EnvSoundTable.Zone) -> String:
	if "christmas" in _seasons and christmas_area(zone):
		if not _carols_loaded:
			_carols = carol_files(AudioBank.music_files())
			_carols_loaded = true
		if not _carols.is_empty():
			if music.zone_bgm in _carols:
				return music.zone_bgm
			var first: String = zone.event_tracks.get("christmas", "")
			return first if first in _carols else _carols[0]
	if "halloween" in _seasons and zone.event_tracks.has("halloween"):
		var path: String = zone.event_tracks.halloween
		if AudioBank.is_cached(path, true) or AudioBank.has_file(path):
			return path
	return zone.bgm

func _on_track_finished() -> void:
	if music.state != ZoneMusic.State.PLAYING or music.active_level >= 0 or music.muted:
		return
	if music.sounding != music.zone_bgm or music.sounding not in _carols:
		return
	_next_carol(music.sounding, false)
	_drain_commands()

## A finished stream needs no fade. Skip damaged files for this world,
## falling back to the area's normal selection if none decode.
func _next_carol(current: String, failed: bool) -> void:
	var i := _carols.find(current)
	if i < 0 or _bgm_zone == null or "christmas" not in _seasons:
		return
	if failed:
		_carols.remove_at(i)
	else:
		i += 1
	music.stop()
	var next: String = _area_track(_bgm_zone) if _carols.is_empty() else _carols[i % _carols.size()]
	music.enter_area(true, next)
	print("AUDIO bgm: %s -> %s (playlist)" % [area, next])

## SetArea (vslot_026, READ): nothing when unchanged; else stop the ambient,
## take the zone's record, play its music (ZoneMusic decides) and start the
## day or night list.
func set_area(zone_name: String) -> void:
	if zone_name == area:
		return
	var previous := area
	area = zone_name
	_stop_ambient()
	var zone: EnvSoundTable.Zone = env_table().get(zone_name) if zone_name != "" else null
	var night := AmbientBeds.is_night(game_hour)
	var selected := _area_track(zone) if zone != null else ""
	if zone != null:
		_bgm_zone = zone
		_prefetch_zone(zone, night, selected)
	var track_before := music.track
	var outcome := music.enter_area(zone != null, selected)
	_drain_commands()
	match outcome:
		"start", "fade":
			print("AUDIO bgm: %s -> %s (%s)" % [zone_name, selected, "start" if outcome == "start" else "fade out %s over %.1f s, then start" % [track_before, ZoneMusic.FADE_STEPS * ZoneMusic.FADE_STEP_SECONDS]])
		"same":
			print("AUDIO area: %s -> %s: same track %s keeps playing" % [previous if previous != "" else "-", zone_name, selected])
		"held":
			print("AUDIO area: %s: its track %s waits (%s)" % [zone_name, selected, "BGM muted" if music.muted else "override level %d playing" % music.active_level])
		"unknown":
			print("AUDIO area: %s has no sound record -- the music keeps playing%s" % [
				zone_name if zone_name != "" else "(none)", (" (%s)" % music.sounding) if music.sounding != "" else ""])
	if zone == null:
		return
	if not _clock_logged:
		_clock_logged = true
		if game_hour < 0.0:
			print("AUDIO clock: no game clock from the server yet -- the day ambient list plays (retail: night is hour < 4 or > 20)")
		else:
			print("AUDIO clock: game hour %.2f -- the %s ambient list (night is hour < 4 or > 20, READ)" % [game_hour, "night" if night else "day"])
	var beds := ambient.start(zone.list_for(night))
	print("AUDIO ambient: %s %s: beds %s, %d one-shots%s" % [zone_name, "night" if night else "day", str(Array(beds)),
		ambient.shots.size(), " (decoding)" if _beds_waiting else ""])
	if not _beds_waiting:
		_start_beds()

## The loading screen (FUN_0084ab20, READ): music and ambient stop, the area
## is cleared, every override level is popped.
func enter_loading(reason: String = "") -> void:
	_preload_tables()
	_waiting_track = ""
	var was := music.sounding
	music.enter_loading()
	_stop_ambient()
	area = ""
	_bgm_zone = null
	_drain_commands()
	if was != "":
		print("AUDIO bgm: loading (%s) -- %s stops, the loading screen is silent" % [reason, was])

## Leaving the world for the front end: the ambient stops and the area is
## forgotten; the music keeps playing until the title screen pushes its own
## (OURS: retail's world -> title path goes through CPSQuit, not read here).
func leave_world() -> void:
	_seasons.clear()
	_carols.clear()
	_carols_loaded = false
	_stop_ambient()
	area = ""
	_bgm_zone = null

## CPSTitle::OnCreate pushes option.txt's IntroBGM at level 0 (0x86be78,
## READ); server select, character select and character create touch
## nothing, so it keeps playing through them (INFERRED from the absence of
## any other caller).
##
## `override` (round 678, OURS) is an operator's title music from the
## front-end theme (FrontEndTheme.bgm, -login-bgm); retail has only the one
## global IntroBGM, so "" keeps option.txt's.
func play_intro(override: String = "") -> void:
	var name := override if override != "" else intro_bgm()
	if name == "":
		return
	var before := music.sounding
	music.push(name, ZoneMusic.LEVEL_TITLE)
	_drain_commands()
	if music.sounding != before:
		print("AUDIO bgm: title -> %s" % name)

func intro_bgm() -> String:
	if not _intro_loaded:
		_intro_loaded = true
		var bytes := AudioBank.read_table("media", EnvSoundTable.OPTION_PATH)
		if not bytes.is_empty():
			_intro_bgm = EnvSoundTable.parse_intro_bgm(bytes)
			if _intro_bgm == "":
				print("AUDIO: %s names no IntroBGM -- the title is silent" % EnvSoundTable.OPTION_PATH)
	return _intro_bgm

func push_bgm(name: String, level: int) -> void:
	music.push(name, level)
	_drain_commands()
	print("AUDIO bgm: override level %d -> %s" % [level, name])

func pop_bgm(all_levels: bool, level: int = 0) -> void:
	music.pop(all_levels, level)
	_drain_commands()
	print("AUDIO bgm: override %s popped -> %s" % ["every level" if all_levels else "level %d" % level, music.track if music.track != "" else "silence"])

func set_game_hour(hour: float) -> void:
	game_hour = hour

## The mutes, from AudioService.set_options: BGM mute stops the track and
## un-mute restarts it from the top (READ); Env mute stops the ambient and
## un-mute restarts the beds (OURS: retail's un-mute leaves the bed silent
## until the next zone change, a bug read at 0xa6e36c and not copied).
func apply_mutes(options: AudioOptions) -> void:
	music.set_muted(options.bgm_muted)
	_drain_commands()
	if options.env_muted:
		_stop_env_players()
	elif _bed_players.is_empty() and not ambient.beds.is_empty():
		_start_beds()

# --- tables -------------------------------------------------------------------

func env_table() -> Dictionary:
	if not _env_loaded:
		_env_loaded = true
		var bytes := AudioBank.read_table("media", EnvSoundTable.PATH)
		if not bytes.is_empty():
			_env_table = EnvSoundTable.parse(bytes)
			print("AUDIO: effectenvsnd %d zones" % _env_table.size())
	return _env_table

## Test seam.
func set_env_table(table: Dictionary) -> void:
	_env_table = table
	_env_loaded = true

func _region_table() -> RegioninfoReader.ParsedTable:
	if not _regioninfo_loaded:
		_regioninfo_loaded = true
		var bytes := AudioBank.read_table("data", REGIONINFO_PATH)
		if not bytes.is_empty():
			_regioninfo = RegioninfoReader.parse(bytes)
			if _regioninfo != null:
				print("AUDIO: %s %d zones" % [REGIONINFO_PATH, _regioninfo.zones.size()])
	return _regioninfo

## Test seam.
func set_region_table(table: RegioninfoReader.ParsedTable) -> void:
	_regioninfo = table
	_regioninfo_loaded = true

# --- players ------------------------------------------------------------------

func _drain_commands() -> void:
	if _bgm_player == null:
		return
	while not music.commands.is_empty():
		var cmd: Array = music.commands.pop_front()
		if cmd[0] == "stop":
			_waiting_track = ""
			_bgm_player.stop()
			_bgm_player.stream = null
			_report_in = -1.0
		else:
			var carol: bool = cmd[1] in _carols and music.active_level < 0 and "christmas" in _seasons
			if not AudioBank.is_cached(cmd[1], not carol):
				# Not decoded yet: stop the old track (its fade is over) and
				# start this one when its worker decode finishes.
				_bgm_player.stop()
				_bgm_player.stream = null
				_waiting_track = cmd[1]
				if _tasks.is_empty(): # else _poll_tasks retries after the running decodes
					var path: String = cmd[1]
					var task := AudioBank.prefetch([], [path]) if carol else AudioBank.prefetch([path], [])
					_add_task(task, path)
				continue
			_waiting_track = ""
			var stream := AudioBank.stream(cmd[1]) if carol else AudioBank.looping(cmd[1])
			if stream == null and carol:
				_next_carol(cmd[1], true)
				continue
			if stream == null:
				print("AUDIO bgm: %s is not in Music.pk2 -- silence (retail's streamer goes idle the same way)" % cmd[1])
				_bgm_player.stop()
				_bgm_player.stream = null
				continue
			_bgm_player.stream = stream
			_bgm_player.volume_db = 0.0
			if is_inside_tree():
				_bgm_player.play()
			_report_in = 1.0
			if carol and _carols.size() > 1:
				var next: String = _carols[(_carols.find(cmd[1]) + 1) % _carols.size()]
				_add_task(AudioBank.prefetch([], [next]), next)

func _start_beds() -> void:
	var options := _options()
	if options != null and options.env_muted:
		return
	for file in ambient.beds:
		var stream := AudioBank.looping(EnvSoundTable.ENV_PREFIX + file)
		if stream == null:
			continue
		var p := AudioStreamPlayer.new()
		p.bus = AudioOptions.BUS_ENV
		p.stream = stream
		p.name = "Bed%d" % _bed_players.size()
		add_child(p)
		if is_inside_tree():
			p.play()
		_bed_players.append(p)

func _play_shot(file: String) -> void:
	var path := AudioBank.normalise(EnvSoundTable.ENV_PREFIX + file)
	var stream := AudioBank.stream(path)
	if stream == null or not is_inside_tree():
		return
	var players: Array = _shot_players.get(path, [])
	var player: AudioStreamPlayer = null
	for p in players:
		if not (p as AudioStreamPlayer).playing:
			player = p
			break
	if player == null:
		player = AudioStreamPlayer.new()
		player.bus = AudioOptions.BUS_ENV
		add_child(player)
		players.append(player)
		_shot_players[path] = players
	player.stream = stream
	player.play()

func _stop_ambient() -> void:
	ambient.stop()
	_beds_waiting = false
	_stop_env_players()

func _stop_env_players() -> void:
	for p in _bed_players:
		(p as AudioStreamPlayer).stop()
		(p as Node).queue_free()
	_bed_players.clear()
	# One-shot players go with their zone (review follow-up: they were kept
	# for ever, one set per file ever played).
	for path in _shot_players:
		for p in _shot_players[path]:
			(p as AudioStreamPlayer).stop()
			(p as Node).queue_free()
	_shot_players.clear()

## A zone's track, beds and one-shots, decoded on a worker (review
## follow-up). Before it, the first zone decoded them on the frame that
## entered it (50 ms measured at Jangan on the box).
func _prefetch_zone(zone: EnvSoundTable.Zone, night: bool, selected: String) -> void:
	var looped: Array = [] if selected in _carols else [selected]
	var plain: Array = [selected] if selected in _carols else []
	for e in zone.list_for(night):
		var path: String = EnvSoundTable.ENV_PREFIX + e.file
		if e.a == 0:
			looped.append(path)
		else:
			plain.append(path)
	var id := AudioBank.prefetch(looped, plain)
	if id >= 0:
		_beds_waiting = true
		_add_task(id, zone.name)

func _add_task(id: int, label: String) -> void:
	if id >= 0:
		_tasks.append({"id": id, "label": label, "t0": Time.get_ticks_usec()})

## Finishes decodes that are done, then starts what waited for them.
func _poll_tasks() -> void:
	if _tasks.is_empty():
		return
	var done := false
	for t in _tasks.duplicate():
		if WorkerThreadPool.is_task_completed(t["id"]):
			PoolWait.task(t["id"])
			_tasks.erase(t)
			done = true
			print("AUDIO worker: %s ready in %d ms; cache %s" % [
				t["label"], (Time.get_ticks_usec() - int(t["t0"])) / 1000, AudioBank.cache_summary()])
	if not done or not _tasks.is_empty():
		return
	if _waiting_track != "":
		var pending := _waiting_track
		_waiting_track = ""
		if pending == music.sounding:
			music.commands.append(["start", pending])
			_drain_commands()
			if not _tasks.is_empty():
				return
	if _beds_waiting:
		_beds_waiting = false
		_start_beds()

## Blocks until every running decode is done (tests and the timing probe).
func wait_decodes() -> void:
	while not _tasks.is_empty():
		_poll_tasks()
		OS.delay_msec(1)

## The tables, read behind the loading screen (review follow-up): before, the
## first effect key paid for the effect table (140 ms on the box), the first
## sound object for characterInfo and the first zone for effectenvsnd and
## regioninfo.txt, each on a gameplay frame. Each loads once.
func _preload_tables() -> void:
	var parts: Array = []
	var t := Time.get_ticks_usec()
	var svc := get_parent() as AudioService
	if svc != null:
		parts.append_array(svc.preload_tables())
	if not _env_loaded:
		t = Time.get_ticks_usec()
		env_table()
		parts.append("effectenvsnd %d ms" % ((Time.get_ticks_usec() - t) / 1000))
	if not _regioninfo_loaded:
		t = Time.get_ticks_usec()
		_region_table()
		parts.append("regioninfo.txt %d ms" % ((Time.get_ticks_usec() - t) / 1000))
	if not _dirs_warmed:
		# Data.pk2's folder listings (185 ms measured) on a worker: the first
		# sound of a folder then does not read them on a gameplay frame.
		_dirs_warmed = true
		_add_task(WorkerThreadPool.add_task(AudioBank.warm_directories.bind(WARM_DIRS), true, "audio folders"), "Data.pk2 prim\\snd folders")
	if not parts.is_empty():
		print("AUDIO tables read behind the loading screen: %s" % ", ".join(parts))

func _options() -> AudioOptions:
	var svc := get_parent() as AudioService
	return svc.options if svc != null else null

## What is sounding, for QA lines and tests.
func bgm_player() -> AudioStreamPlayer:
	return _bgm_player

func beds_playing() -> int:
	var n := 0
	for p in _bed_players:
		if (p as AudioStreamPlayer).playing:
			n += 1
	return n
