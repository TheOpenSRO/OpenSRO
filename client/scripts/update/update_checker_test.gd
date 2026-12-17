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
	_check(UpdateChecker.asset_name_for_os("macOS") == "", "no real asset name for a platform this project doesn't build for")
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
