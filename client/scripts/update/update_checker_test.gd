extends SceneTree

## Exercises UpdateChecker's pure version-comparison/asset-selection logic,
## run headless:
## `godot4 --headless --path client --script res://scripts/update/update_checker_test.gd`

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

func _init() -> void:
	var key := "opensro/updates/managed"
	var previous: Variant = ProjectSettings.get_setting(key, null)
	ProjectSettings.set_setting(key, null)
	_check(not AutoUpdater.managed_install(), "normal installs check public releases")
	ProjectSettings.set_setting(key, true)
	var updater := AutoUpdater.new()
	var done := []
	updater.up_to_date.connect(func(): done.append(true))
	# No HTTPRequest nodes are built before _ready. A managed install
	# must continue to Login without consulting the network.
	updater.check_for_update()
	_check(done == [true], "managed install continues exactly once")
	updater.free()
	ProjectSettings.set_setting(key, previous)

	_check(UpdateChecker.parse_version("v1.2.3") == [1, 2, 3], "parses a real vMAJOR.MINOR.PATCH tag")
	_check(UpdateChecker.parse_version("1.2.3") == [1, 2, 3], "parses without a leading v too")
	_check(UpdateChecker.parse_version("v1.2") == [], "rejects a tag with too few components")
	_check(UpdateChecker.parse_version("v1.2.3.4") == [], "rejects a tag with too many components")
	_check(UpdateChecker.parse_version("v1.2.x") == [], "rejects a non-numeric component")
	_check(UpdateChecker.parse_version("") == [], "rejects an empty tag")

	_check(UpdateChecker.is_newer_version("v1.0.0", "v1.0.1"), "patch bump is newer")
	_check(UpdateChecker.is_newer_version("v1.0.0", "v1.1.0"), "minor bump is newer")
	_check(UpdateChecker.is_newer_version("v1.0.0", "v2.0.0"), "major bump is newer")
	_check(not UpdateChecker.is_newer_version("v1.0.0", "v1.0.0"), "identical version is not newer")
	_check(not UpdateChecker.is_newer_version("v1.5.0", "v1.4.9"), "older patch is not newer")
	_check(not UpdateChecker.is_newer_version("v2.0.0", "v1.9.9"), "older major is not newer")
	_check(not UpdateChecker.is_newer_version("v1.0.0", "not-a-version"), "unparseable latest tag never claims an update")
	_check(not UpdateChecker.is_newer_version("not-a-version", "v1.0.0"), "unparseable current tag never claims an update")

	_check(UpdateChecker.asset_name_for_os("Windows") == "opensro-windows.zip", "real Windows asset name (got %s)" % UpdateChecker.asset_name_for_os("Windows"))
	_check(UpdateChecker.asset_name_for_os("Linux") == "opensro-linux.zip", "real Linux asset name (got %s)" % UpdateChecker.asset_name_for_os("Linux"))
	_check(UpdateChecker.asset_name_for_os("macOS") == "opensro-macos.zip", "real macOS asset name (got %s)" % UpdateChecker.asset_name_for_os("macOS"))
	_check(UpdateChecker.asset_name_for_os("Android") == "", "no real asset name for a platform this project doesn't build for")

	# macOS: the game is an .app; the update goes into the bundle, its own
	# files (the zip, the staging folder, the summary) beside it.
	var mac_exe := "/Users/p/Games/OpenSRO/OpenSRO.app/Contents/MacOS/OpenSRO"
	_check(AutoUpdater.bundle_of(mac_exe, "macOS") == "/Users/p/Games/OpenSRO/OpenSRO.app", "macOS: the bundle of the executable (got %s)" % AutoUpdater.bundle_of(mac_exe, "macOS"))
	_check(AutoUpdater.bundle_of(mac_exe, "Linux") == "", "a path that looks like a bundle is not one on Linux")
	_check(AutoUpdater.bundle_of("/Users/p/build/OpenSRO", "macOS") == "", "macOS: a bare executable has no bundle")
	_check(AutoUpdater.bundle_of("/Users/p/x.app/Contents/Helpers/OpenSRO", "macOS") == "", "macOS: only Contents/MacOS is the bundle's executable folder")
	_check(AutoUpdater.install_dir_for(mac_exe, "macOS") == "/Users/p/Games/OpenSRO/OpenSRO.app", "macOS: the update is installed into the bundle")
	_check(AutoUpdater.work_dir_for(mac_exe, "macOS") == "/Users/p/Games/OpenSRO", "macOS: the update's own files go beside the bundle")
	_check(AutoUpdater.install_dir_for("/opt/opensro/OpenSRO.x86_64", "Linux") == "/opt/opensro", "Linux: installed beside the executable")
	_check(AutoUpdater.work_dir_for("/opt/opensro/OpenSRO.x86_64", "Linux") == "/opt/opensro", "Linux: the update's own files beside the executable")
	_check(AutoUpdater.install_dir_for("C:/Games/OpenSRO/OpenSRO.exe", "Windows") == "C:/Games/OpenSRO", "Windows: installed beside the executable")
	_check(AutoUpdater.exe_rel_for(mac_exe, "macOS") == "Contents/MacOS/OpenSRO", "macOS: the executable's path inside the bundle")
	_check(AutoUpdater.exe_rel_for("/opt/opensro/OpenSRO.x86_64", "Linux") == "OpenSRO.x86_64", "Linux: the executable's own name")
	_check(AutoUpdater.staged_app(PackedStringArray(["pk2", "OpenSRO.app"])) == "OpenSRO.app", "the one .app of an unpacked update")
	_check(AutoUpdater.staged_app(PackedStringArray(["pk2"])) == "", "an unpacked update without an .app")
	_check(AutoUpdater.staged_app(PackedStringArray(["A.app", "B.app"])) == "", "two .app folders: not guessed")
	var mac_args := AutoUpdater.macos_relaunch_args(4242, "/Users/p/Games/Open SRO/OpenSRO.app")
	_check(mac_args.size() == 5 and mac_args[3] == "4242" and mac_args[4] == "/Users/p/Games/Open SRO/OpenSRO.app", "macOS relaunch: the pid and the bundle are positional parameters")
	_check(mac_args[1].contains("/usr/bin/open -n \"$2\"") and not mac_args[1].contains("Open SRO"), "macOS relaunch: opens the bundle, no path spliced into the script")
	_check(UpdateInstaller.is_native_library("Contents/Frameworks/libopensro_native.dylib"), "the macOS readers' library is a native library to the installer")
	# Round 704: the project and its repository are OpenSRO; old installs look
	# for the old names and are not updated (the user's decision, 2026-10-03).
	_check(AutoUpdater.RELEASES_API_URL == "https://api.github.com/repos/TheOpenSRO/OpenSRO/releases/latest",
		"the releases API is the OpenSRO repository's (got %s)" % AutoUpdater.RELEASES_API_URL)
	# Round 885: a token GitHub refuses (expired: 401) is dropped and the
	# check asked again without it; the shipped builds carry none.
	_check(AutoUpdater.should_retry_without_token(true, 401), "a refused token (401) is retried without it")
	_check(AutoUpdater.should_retry_without_token(true, 403), "a forbidden token (403) is retried without it")
	_check(not AutoUpdater.should_retry_without_token(false, 401), "a request sent without a token is not retried")
	_check(not AutoUpdater.should_retry_without_token(true, 200), "an answered check is not retried")
	_check(not AutoUpdater.should_retry_without_token(true, 404), "only 401/403 drop the token")
	_check(not Array(AutoUpdater.request_headers(false)).any(func(h): return String(h).begins_with("Authorization")),
		"no Authorization header once the token is dropped")
	_check(UpdateChecker.GITHUB_TOKEN == "", "the source carries no update token")
	_check(AutoUpdater.windows_relaunch_script(1, "C:/G/jogo-a\u00e7\u00e3o.exe").contains("%~dp0OpenSRO.exe"),
		"a non-ASCII executable name falls back to OpenSRO.exe, release.yml's name")

	var assets := [
		{"name": "opensro-windows.zip", "browser_download_url": "https://example.com/windows.zip", "url": "https://api.example.com/assets/1"},
		{"name": "opensro-linux.zip", "browser_download_url": "https://example.com/linux.zip", "url": "https://api.example.com/assets/2"},
	]
	_check(UpdateChecker.find_asset_url(assets, "opensro-windows.zip") == "https://example.com/windows.zip", "finds the real matching asset's URL")
	_check(UpdateChecker.find_asset_url(assets, "opensro-macos.zip") == "", "no real URL for an asset that isn't present")
	_check(UpdateChecker.find_asset_url(assets, "") == "", "empty asset name never matches")
	_check(UpdateChecker.find_asset_url([], "opensro-windows.zip") == "", "no real assets at all -> no URL")

	_check(UpdateChecker.find_asset_api_url(assets, "opensro-windows.zip") == "https://api.example.com/assets/1", "finds the real matching asset's API url")
	_check(UpdateChecker.find_asset_api_url(assets, "opensro-macos.zip") == "", "no real API url for an asset that isn't present")
	_check(UpdateChecker.find_asset_api_url(assets, "") == "", "empty asset name never matches (API url)")

	if _failures == 0:
		print("ALL PASS")
	quit()
