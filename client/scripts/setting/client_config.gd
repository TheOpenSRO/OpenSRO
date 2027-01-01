extends RefCounted
class_name ClientConfig

## The client's general configuration file, `setting/config.yaml` beside the
## executable (round 679, OURS) -- the folder where, as in retail's own
## client folder (whose `setting\` holds SROptionSet.dat, wndpos.dat and the
## rest, MEASURED in the box's retail install), the client's own settings and
## save data live. A private server ships it with the client to point the
## login screen at its servers and pick the title intro, without rebuilding
## or re-signing anything: the folder holds DATA only. Nothing in it is ever
## loaded as code.
##
## The shape (YamlLite reads it; every key optional):
##
##   global:
##     loginScreen: constantinople     # the title intro (FrontEndTheme.intro)
##     region: US                      # kept, reserved (see below)
##   display:
##     renderer: compatibility         # or forward_plus (round 693, RendererChoice)
##     graphics_api: vulkan            # or d3d12; Windows only (round 889)
##   assets:
##     source: mixed                   # or pk2 / pk3 (round 789, Pk2Config.source_mode)
##   servers:
##     MyServer:                       # the name the login screen shows
##       type: truesro                 # REQUIRED: truesro or legacy
##       gateway: { address: login.example.com, port: 15779 }
##       agent:   { address: agent.example.com, port: 15884 }
##     Other:
##       type: legacy
##       gateway: { address: 203.0.113.7 }   # port defaults to 15779
##
## - `servers` present and non-empty: the login screen's Server field shows
##   the chosen server's NAME, read-only, with a LIST button to choose
##   another; the client connects to its gateway. Absent or empty: today's
##   editable host:port field.
## - `type` (round 681, OURS, required) is the protocol the server speaks:
##   `truesro`, this project's own (the status is asked with 0x0007), or
##   `legacy`, the original gateway protocol (the status is the gateway's own
##   shard list, asked the way the retail client asks: ServerStatus,
##   RetailGatewayClient). An entry without a type, or with another word, is
##   skipped with a warning. Once this project's server also speaks the
##   original protocol (the superset plan, docs/protocol/PROTOCOL_DECISION.md),
##   `truesro` will mean "also has our extensions" rather than another wire.
## - `gateway` is where the client connects (address + port), as retail's
##   DIVISIONINFO.TXT host list and GATEPORT.TXT port are (README).
## - `agent`: retail's gateway hands the client its agent server's address in
##   the login reply. Round 788: for a `legacy` server a configured agent
##   stands in for the address the gateway names -- a proxy or private-server
##   feature (OURS, RetailLogin); this project's server is one process with no
##   such hand-off, so an `truesro` entry's is kept unused.
## - `display.renderer` (round 693, OURS): `forward_plus` (the default) or
##   `compatibility`. Godot picks its renderer before any script runs, so
##   Boot records the word in `override.cfg` beside the game
##   (RendererChoice) and it takes effect at the NEXT start. Unset, the
##   choice already recorded there stands. It cannot rescue a machine
##   without Vulkan by itself -- Boot never runs there -- the native
##   library's fall back does (RendererChoice's header).
## - `display.graphics_api` (round 889, OURS): `d3d12` (the default on
##   Windows) or `vulkan`, the driver Forward+ draws through, recorded in
##   `override.cfg` (`rendering_device/driver.windows`) at boot as
##   display.renderer is, for the NEXT start. Where the platform offers no
##   such choice (Linux: Vulkan only) the word is read and ignored.
## - `assets.source` (round 789, OURS): where the game's archives come from
##   -- `pk2` (the retail .pk2 only; asset packs ignored), `pk3` (the base
##   archives converted to .pk3; no .pk2 read) or `mixed` (the default: the
##   packs over the base archives). Read at the first archive open
##   (Pk2Config.source_mode); TRUESRO_ASSET_SOURCE overrides it. The operator
##   steps are deploy/README.md's "Asset packs".
## - `updates.url`, `updates.verify` (round 1322, OURS): where updates come
##   from and whether they must be signed by a key this install trusts
##   (UpdateTrust; docs/SIGNED_UPDATES.md). The build's own when unset.
## - `startWindow.width`, `.height` (together) and `.seconds` (round 1324, OURS):
##   the small window at the start, whose pictures a server puts into
##   setting/start_window (StartWindow). The original's 400 x 148 and 2 when unset.
## - `launcher.address` and the keys beside it (round 1328, OURS): a patch server
##   the LAUNCHER installs and updates this game from; it reads and judges them
##   itself. The game only learns that somebody else updates it (AutoUpdater).
## - `global.region` is parsed and kept, reserved: what it may drive is in
##   deploy/README.md ("Configuring the client").
##
## A file that does not parse is reported (with its line) in the log and
## ignored whole, as if absent; a server entry that is incomplete is skipped
## with a warning, the others kept; an unknown key is a warning only, so a
## newer file still loads in an older client.

const FILE_NAME := "config.yaml"
const DEFAULT_PORT := 15779
## OURS: what the login screen's 86-px server slot can show, and a bound on
## a file nobody should need to scroll.
const NAME_MAX := 32
const SERVERS_MAX := 64
## Round 681: the values of a server's `type`.
const TYPES := ["truesro", "legacy"]
## The project was called srrevamp until round 704 and OpenSRO until round
## 1320, and a config.yaml written before then names this project's servers
## `type: srrevamp` or `type: opensro`. The file lives beside the game, untouched by the update,
## so the old word is still read as `truesro`, with a warning to rename it.
const OLD_TYPE_NAMES := ["srrevamp", "opensro"]

class ServerEntry:
	var name := ""
	var gateway_host := ""
	var gateway_port := DEFAULT_PORT
	## "truesro" or "legacy" (TYPES).
	var type := "truesro"
	var agent_host := ""
	var agent_port := 0
	## The YAML line the entry starts on is not tracked; its order is.
	var index := 0

	func gateway_address() -> String:
		return "%s:%d" % [gateway_host, gateway_port]

var login_screen := ""
var region := ""
## display.renderer, normalised (RendererChoice.normalise): "forward_plus",
## "gl_compatibility", or "" when the file does not set it.
var renderer := ""
## display.graphics_api, normalised (RendererChoice.normalise_driver): "d3d12",
## "vulkan", "metal", or "" when the file does not set it.
var graphics_api := ""
## assets.source (round 789): "pk2", "pk3", "mixed", or "" when unset.
var asset_source := ""
## updates.url (round 1322), "" when unset; updates.verify: 1, 0, or -1 when unset.
var update_url := ""
var update_verify := -1
## startWindow (round 1324): ZERO and 0.0 when unset.
var start_window_size := Vector2i.ZERO
var start_window_seconds := 0.0
## launcher (round 1328): whether it names a patch server.
var launcher_updates := false
var servers: Array = [] # of ServerEntry, in the file's order
## Where it was read from ("" when no file).
var source := ""

## `<executable's folder>/setting`, or TRUESRO_SETTING_DIR (a developer's or
## a QA run's own folder), as custom_dir and the pk2 folder are found.
static func setting_dir() -> String:
	var env := OS.get_environment("TRUESRO_SETTING_DIR")
	if env != "":
		return env
	return GameFolder.dir().path_join("setting")

static func config_path() -> String:
	return setting_dir().path_join(FILE_NAME)

## The config at the usual place: never null (an empty config when the file
## is missing or unusable, with why in `warnings`).
static func load_default(warnings: PackedStringArray = PackedStringArray()) -> ClientConfig:
	return load_file(config_path(), warnings)

static func load_file(path: String, warnings: PackedStringArray = PackedStringArray()) -> ClientConfig:
	if not FileAccess.file_exists(path):
		return ClientConfig.new()
	var f := FileAccess.open(path, FileAccess.READ)
	if f == null:
		warnings.append("%s could not be read (error %d) -- ignored" % [path, FileAccess.get_open_error()])
		return ClientConfig.new()
	# The size before the read (round 679's review): a huge file is not read.
	if f.get_length() > YamlLite.MAX_BYTES:
		warnings.append("%s is %d bytes, more than %d -- ignored" % [path, f.get_length(), YamlLite.MAX_BYTES])
		return ClientConfig.new()
	var text := f.get_as_text()
	f.close()
	var c := from_text(text, path, warnings)
	return c

## A config from YAML text. `where` names it in warnings.
static func from_text(text: String, where: String, warnings: PackedStringArray = PackedStringArray()) -> ClientConfig:
	var c := ClientConfig.new()
	var parsed := YamlLite.parse(text)
	if parsed.has("error"):
		warnings.append("%s %s -- the whole file is ignored" % [where, parsed["error"]])
		return c
	c.source = where
	var root: Dictionary = parsed["data"]
	for k in root.keys():
		if not (str(k) in ["global", "servers", "display", "assets", "updates", "startWindow", "launcher"]):
			warnings.append("%s: unknown top-level key '%s' -- ignored" % [where, k])
	var g = root.get("global", null)
	if g != null and not (g is Dictionary):
		warnings.append("%s: 'global' is not a map -- ignored" % where)
	elif g is Dictionary:
		for k in g.keys():
			if not (str(k) in ["loginScreen", "region"]):
				warnings.append("%s: unknown key 'global.%s' -- ignored" % [where, k])
		var intro = g.get("loginScreen", null)
		if intro != null:
			var clean := FrontEndTheme.sanitize("intro", str(intro), warnings)
			c.login_screen = clean
		var region = g.get("region", null)
		if region != null:
			var r := str(region).strip_edges()
			if r.length() <= 16 and FrontEndTheme.is_safe_name(r):
				c.region = r
			else:
				warnings.append("%s: global.region '%s' is not a short code -- ignored" % [where, region])
	var d = root.get("display", null)
	if d != null and not (d is Dictionary):
		warnings.append("%s: 'display' is not a map -- ignored" % where)
	elif d is Dictionary:
		for k in d.keys():
			if not (str(k) in ["renderer", "graphics_api"]):
				warnings.append("%s: unknown key 'display.%s' -- ignored" % [where, k])
		var rw = d.get("renderer", null)
		if rw != null:
			var rn := RendererChoice.normalise(str(rw))
			if rn == "":
				warnings.append("%s: display.renderer '%s' is not forward_plus or compatibility -- ignored" % [where, rw])
			else:
				c.renderer = rn
		var gw = d.get("graphics_api", null)
		if gw != null:
			var gn := RendererChoice.normalise_driver(str(gw))
			if gn == "":
				warnings.append("%s: display.graphics_api '%s' is not d3d12 or vulkan -- ignored" % [where, gw])
			else:
				c.graphics_api = gn
	var a = root.get("assets", null)
	if a != null and not (a is Dictionary):
		warnings.append("%s: 'assets' is not a map -- ignored" % where)
	elif a is Dictionary:
		for k in a.keys():
			if not (str(k) in ["source"]):
				warnings.append("%s: unknown key 'assets.%s' -- ignored" % [where, k])
		var src = a.get("source", null)
		if src != null:
			var m := Pk2Config.normalise_mode(str(src))
			if m == "":
				warnings.append("%s: assets.source '%s' is not pk2, pk3 or mixed -- ignored" % [where, src])
			else:
				c.asset_source = m
	var u = root.get("updates", null)
	if u != null and not (u is Dictionary):
		warnings.append("%s: 'updates' is not a map -- ignored" % where)
	elif u is Dictionary:
		for k in u.keys():
			if not (str(k) in ["url", "verify"]):
				warnings.append("%s: unknown key 'updates.%s' -- ignored" % [where, k])
		var url = u.get("url", null)
		if url != null:
			var address := str(url).strip_edges()
			if address.begins_with("https://") and address.length() > 8 and not address.contains(" ") and _printable(address):
				c.update_url = address
			else:
				warnings.append("%s: updates.url '%s' is not an https:// address -- ignored" % [where, url])
		var verify = u.get("verify", null)
		if verify is bool:
			c.update_verify = 1 if verify else 0
		elif verify != null:
			warnings.append("%s: updates.verify '%s' is not true or false -- ignored" % [where, verify])
	var w = root.get("startWindow", null)
	if w != null and not (w is Dictionary):
		warnings.append("%s: 'startWindow' is not a map -- ignored" % where)
	elif w is Dictionary:
		for k in w.keys():
			if not (str(k) in ["width", "height", "seconds"]):
				warnings.append("%s: unknown key 'startWindow.%s' -- ignored" % [where, k])
		if w.has("width") or w.has("height"):
			var width = w.get("width")
			var height = w.get("height")
			if width is int and height is int and width >= 200 and width <= 1280 and height >= 80 and height <= 720:
				c.start_window_size = Vector2i(width, height)
			else:
				warnings.append("%s: startWindow needs both width (200 to 1280) and height (80 to 720) -- ignored" % where)
		if w.has("seconds"):
			var seconds = w.get("seconds")
			if seconds is int and seconds >= 1 and seconds <= 60:
				c.start_window_seconds = float(seconds)
			else:
				warnings.append("%s: startWindow.seconds '%s' is not a whole number from 1 to 60 -- ignored" % [where, seconds])
	var l = root.get("launcher", null)
	if l != null and not (l is Dictionary):
		warnings.append("%s: 'launcher' is not a map -- ignored" % where)
	elif l is Dictionary:
		var address = l.get("address", null)
		c.launcher_updates = (address is String and address != "") or (address is Array and not address.is_empty())
	var s = root.get("servers", null)
	if s != null and not (s is Dictionary):
		warnings.append("%s: 'servers' is not a map of name -> server -- ignored" % where)
	elif s is Dictionary:
		var seen := {}
		for name in s.keys():
			# Two keys that are one name once trimmed ("A " and "A"): the
			# first stands (round 679's review).
			var trimmed := str(name).strip_edges()
			if seen.has(trimmed):
				warnings.append("%s: server '%s' is listed twice -- the second is ignored" % [where, trimmed])
				continue
			seen[trimmed] = true
			if c.servers.size() >= SERVERS_MAX:
				warnings.append("%s: more than %d servers -- the rest are ignored" % [where, SERVERS_MAX])
				break
			var e := _entry(str(name), s[name], where, warnings)
			if e != null:
				e.index = c.servers.size()
				c.servers.append(e)
	return c

static func _entry(name: String, v, where: String, warnings: PackedStringArray) -> ServerEntry:
	var n := name.strip_edges()
	if n == "" or n.length() > NAME_MAX or not _printable(n):
		warnings.append("%s: server name '%s' must be 1-%d printable characters -- skipped" % [where, name, NAME_MAX])
		return null
	if not (v is Dictionary):
		warnings.append("%s: server '%s' is not a map with a gateway -- skipped" % [where, n])
		return null
	for k in v.keys():
		if not (str(k) in ["type", "gateway", "agent"]):
			warnings.append("%s: unknown key 'servers.%s.%s' -- ignored" % [where, n, k])
	var t = v.get("type", null)
	if t == null:
		warnings.append("%s: server '%s' has no type (one of: %s) -- skipped" % [where, n, ", ".join(TYPES)])
		return null
	var type := str(t).strip_edges()
	if type in OLD_TYPE_NAMES:
		warnings.append("%s: server '%s' type '%s' is the project's old name -- read as 'truesro'; rename it in the file" % [where, n, type])
		type = "truesro"
	if not (type in TYPES):
		warnings.append("%s: server '%s' type '%s' is not one of: %s -- skipped" % [where, n, type, ", ".join(TYPES)])
		return null
	var gw := _endpoint(v.get("gateway", null), DEFAULT_PORT)
	if gw.has("error"):
		warnings.append("%s: server '%s' gateway %s -- skipped" % [where, n, gw["error"]])
		return null
	var e := ServerEntry.new()
	e.name = n
	e.type = type
	e.gateway_host = gw["host"]
	e.gateway_port = gw["port"]
	if v.get("agent", null) != null:
		var ag := _endpoint(v["agent"], 0)
		if ag.has("error"):
			warnings.append("%s: server '%s' agent %s -- the agent is ignored" % [where, n, ag["error"]])
		else:
			e.agent_host = ag["host"]
			e.agent_port = ag["port"]
	return e

## {address, port} -> {"host", "port"} or {"error"}. `default_port` 0 means
## the port is required.
static func _endpoint(v, default_port: int) -> Dictionary:
	if v == null:
		return {"error": "is missing"}
	if not (v is Dictionary):
		return {"error": "is not { address: ..., port: ... }"}
	var a = v.get("address", null)
	var host := "" if a == null else str(a).strip_edges()
	if not is_valid_host(host):
		return {"error": "address '%s' is not a host name or IP address" % host}
	var p = v.get("port", null)
	var port := default_port
	if p != null:
		if not (p is int):
			return {"error": "port '%s' is not a number" % str(p)}
		port = p
	if port < 1 or port > 65535:
		return {"error": "port %d is not 1-65535" % port if p != null else "has no port"}
	return {"host": host, "port": port}

## A DNS name or an IPv4/IPv6 literal: no spaces, no scheme, no path.
static func is_valid_host(h: String) -> bool:
	if h == "" or h.length() > 253:
		return false
	if h.is_valid_ip_address():
		return true
	for label in h.split("."):
		if label == "" or label.length() > 63 or label.begins_with("-") or label.ends_with("-"):
			return false
		for ch in label:
			var ok := (ch >= "a" and ch <= "z") or (ch >= "A" and ch <= "Z") or (ch >= "0" and ch <= "9") or ch == "-" or ch == "_"
			if not ok:
				return false
	return true

static func _printable(s: String) -> bool:
	for ch in s:
		var code := ch.unicode_at(0)
		if code < 0x20 or code == 0x7f:
			return false
	return true

func has_servers() -> bool:
	return not servers.is_empty()

func server_named(n: String) -> ServerEntry:
	for e in servers:
		if (e as ServerEntry).name == n:
			return e
	return null

## The server the login screen starts on: the one remembered last time if
## the file still lists it, else the file's first. Null without servers.
func pick_server(remembered: String) -> ServerEntry:
	if servers.is_empty():
		return null
	var e := server_named(remembered)
	return e if e != null else servers[0]

## This file's share of the front-end theme: only the intro so far
## (global.loginScreen). Null when it sets nothing.
func to_theme() -> FrontEndTheme:
	if login_screen == "":
		return null
	var t := FrontEndTheme.new()
	t.intro = login_screen
	return t

func describe() -> String:
	var names := PackedStringArray()
	for e in servers:
		names.append("%s=%s (%s)" % [(e as ServerEntry).name, (e as ServerEntry).gateway_address(), (e as ServerEntry).type])
	return "loginScreen=%s region=%s renderer=%s graphics_api=%s assets.source=%s servers=[%s]" % [login_screen if login_screen != "" else "(unset)",
		region if region != "" else "(unset)", renderer if renderer != "" else "(unset)",
		graphics_api if graphics_api != "" else "(unset)",
		asset_source if asset_source != "" else "(unset)", ", ".join(names)]
