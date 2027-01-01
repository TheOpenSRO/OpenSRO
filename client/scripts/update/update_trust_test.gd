extends SceneTree

## What an update must prove (UpdateTrust, round 1322), run headless:
## `godot4 --headless --path client --script res://scripts/update/update_trust_test.gd`
## The signature part needs the native library and says so when it is missing;
## the cryptography's own tests are native/src/core/release_sig.rs's. The key,
## the file and the signature are native/testdata/release_sig's, made by GnuPG.

var _failures := 0

func _check(cond: bool, msg: String) -> void:
	if cond:
		print("ok  " + msg)
	else:
		print("FAIL " + msg)
		_failures += 1

## Stands in for the library: trusts everything but the signature "bad".
class Checker:
	extends RefCounted
	func verify(_data: PackedByteArray, signature: PackedByteArray, _keys: PackedStringArray) -> Dictionary:
		return {"error": "bad signature"} if signature.get_string_from_ascii() == "bad" else {"key": "ABCD"}
	func sha3_384_file(path: String) -> String:
		return "11".repeat(48) if FileAccess.file_exists(path) else ""

func _init() -> void:
	var h1 := "1a".repeat(48)
	var h2 := "2b".repeat(48)
	var sums := "# release: v1.2.3\n%s  truesro-linux.zip\n%s *truesro-windows.zip\n" % [h1, h2]
	_check(UpdateTrust.listed(sums, "v1.2.3", "truesro-linux.zip") == {"sha3": h1}, "the file's line is found")
	_check(UpdateTrust.listed(sums.replace("\n", "\r\n"), "v1.2.3", "truesro-windows.zip") == {"sha3": h2}, "also a binary mark and Windows line ends")
	_check(UpdateTrust.listed(sums, "v1.2.4", "truesro-linux.zip").has("error"), "another release's checksums are refused")
	_check(UpdateTrust.listed(sums.get_slice("\n", 1), "v1.2.3", "truesro-linux.zip").has("error"), "checksums without a release are refused")
	_check(UpdateTrust.listed("# release: v1.2.3\n" + sums, "v1.2.3", "truesro-linux.zip").has("error"), "two releases are refused")
	_check(UpdateTrust.listed(sums + "%s  truesro-linux.zip\n" % h2, "v1.2.3", "truesro-linux.zip").has("error"), "a file listed twice is refused")
	_check(UpdateTrust.listed(sums, "v1.2.3", "linux.zip").has("error"), "a part of a name is not the name")
	_check(UpdateTrust.listed(sums, "v1.2.3", "truesro-macos.zip").has("error"), "a file that is not listed is refused")
	_check(UpdateTrust.listed(sums.replace("1a1a", "zz1a"), "v1.2.3", "truesro-linux.zip").has("error"), "a checksum that is none is refused")

	var raw := sums.to_ascii_buffer()
	var fake := Checker.new()
	var keys := PackedStringArray(["a key"])
	_check(UpdateTrust.expected(raw, "good".to_ascii_buffer(), "v1.2.3", "truesro-linux.zip", keys, fake) == {"sha3": h1, "key": "ABCD"}, "a signed release gives the checksum")
	_check(UpdateTrust.expected(raw, "bad".to_ascii_buffer(), "v1.2.3", "truesro-linux.zip", keys, fake) == {"error": "bad signature"}, "a bad signature gives none")
	_check(UpdateTrust.expected(raw, "good".to_ascii_buffer(), "v9.0.0", "truesro-linux.zip", keys, fake).has("error"), "nor does a good one over another release")
	_check(UpdateTrust.expected(raw, "good".to_ascii_buffer(), "v1.2.3", "truesro-linux.zip", PackedStringArray(), fake).has("error"), "without a trusted key nothing is trusted")
	_check(UpdateTrust.expected(raw, "good".to_ascii_buffer(), "v1.2.3", "truesro-linux.zip", keys, null).has("error"), "without the library nothing is trusted")

	_settings()
	_real_signature()
	quit(1 if _failures > 0 else 0)

func _settings() -> void:
	var build_keys := UpdateTrust.keys_in(str(ProjectSettings.get_setting(UpdateTrust.KEYS_SETTING, "")))
	_check(build_keys.size() >= 1 and build_keys[0].begins_with("-----BEGIN PGP PUBLIC KEY BLOCK-----"), "the build brings its key")
	_check(not "".join(build_keys).contains("PRIVATE"), "and no private one")
	var dir := OS.get_cache_dir().path_join("update_trust_test_%d" % OS.get_process_id())
	var own := dir.path_join(UpdateTrust.OWN_KEYS_DIR)
	DirAccess.make_dir_recursive_absolute(own)
	var before := OS.get_environment("TRUESRO_SETTING_DIR")
	OS.set_environment("TRUESRO_SETTING_DIR", dir)
	_check(UpdateTrust.keys() == build_keys, "an empty key folder leaves the build's keys")
	for file in ["mine.asc", "note.txt"]:
		var f := FileAccess.open(own.path_join(file), FileAccess.WRITE)
		f.store_string("text of " + file)
		f.close()
	_check(UpdateTrust.keys() == PackedStringArray(["text of mine.asc"]), "an operator's keys stand in for the build's")
	for file in ["mine.asc", "note.txt"]:
		DirAccess.remove_absolute(own.path_join(file))
	DirAccess.remove_absolute(own)
	DirAccess.remove_absolute(dir)
	OS.set_environment("TRUESRO_SETTING_DIR", before)

	UpdateTrust._config = ClientConfig.new()
	_check(UpdateTrust.wanted(), "a signature is asked for by default")
	_check(UpdateTrust.url() == "https://opensro.org/updates/client.json", "the update address is the website's (got %s)" % UpdateTrust.url())
	UpdateTrust._config = ClientConfig.from_text("updates:\n  url: https://example.org/u.json\n  verify: false\n", "test")
	_check(not UpdateTrust.wanted() and UpdateTrust.url() == "https://example.org/u.json", "config.yaml changes both")
	UpdateTrust._config = ClientConfig.new()
	var was: Variant = ProjectSettings.get_setting(UpdateTrust.VERIFY_SETTING)
	ProjectSettings.set_setting(UpdateTrust.VERIFY_SETTING, false)
	_check(not UpdateTrust.wanted(), "a build can leave the check out")
	UpdateTrust._config.update_verify = 1
	_check(UpdateTrust.wanted(), "and config.yaml asks for it all the same")
	ProjectSettings.set_setting(UpdateTrust.VERIFY_SETTING, was)
	UpdateTrust._config = null

func _real_signature() -> void:
	var checker := UpdateTrust.native()
	if checker == null:
		print("ok  (no native library here: the signature itself is not checked)")
		return
	var keys := PackedStringArray([KEY])
	var got := UpdateTrust.expected(SUMS.to_ascii_buffer(), SIGNATURE.to_ascii_buffer(), "v9.9.9", "truesro-linux.zip", keys, checker)
	_check(str(got.get("key", "")).length() == 40, "a signature GnuPG made is accepted (%s)" % str(got.get("error", "")))
	_check(UpdateTrust.expected((SUMS + "\n").to_ascii_buffer(), SIGNATURE.to_ascii_buffer(), "v9.9.9", "truesro-linux.zip", keys, checker).has("error"), "not over a changed file")
	_check(UpdateTrust.expected(SUMS.to_ascii_buffer(), SIGNATURE.to_ascii_buffer(), "v9.9.9", "truesro-linux.zip",
		UpdateTrust.keys_in("res://update_keys"), checker).has("error"), "and not with another key: this one is not the project's")
	var path := "user://update_trust_test.bin"
	var f := FileAccess.open(path, FileAccess.WRITE)
	f.store_string("abc")
	f.close()
	_check(UpdateTrust.file_problem(path, str(got.get("sha3", "")), checker) == "", "the signed file is accepted")
	_check(UpdateTrust.file_problem(path, "00".repeat(48), checker) != "", "another file is not")
	DirAccess.remove_absolute(path)
	_check(UpdateTrust.file_problem(path, "00".repeat(48), checker) != "", "nor one that is not there")

const SUMS := """# release: v9.9.9
ec01498288516fc926459f58e2c6ad8df9b473cb0fc08c2596da7cf0e49be4b298d88cea927ac7f539f1edf228376d25  truesro-linux.zip
"""
const KEY := """-----BEGIN PGP PUBLIC KEY BLOCK-----

mG8EazcS5BMFK4EEACIDAwSLNmnLA4oVwHw2ifmOzmOZCd8eQgc3GKQSCnra4Yq9
MIbeFH9KeFu3s+yr2mfJo6FYX4JfqzZc1ZscZZbYCuOBmsFK9oI3H41WkBuakBgc
fnD7r7AWbC3vM/YQTFalSW60F3AzODQgPHAzODRAZXhhbXBsZS5vcmc+iLMEExMJ
ADsWIQQRaea80fecMhBj0/pYIt+eh/8W6AUCazcS5AIbAwULCQgHAgIiAgYVCgkI
CwIEFgIDAQIeBwIXgAAKCRBYIt+eh/8W6I91AYCU8P3oe1T4JzcCMN7+gVRlJse8
1Umdwkt4Odm7L4Sr9gzCavhWo4FY3qqXDZNW3hkBgJRTCwaW6SDKCHkS4SYpNdr0
TpKEo0LQ59BmbxIOffpsEgI1ulRJ4Jr/nzHw3IiMZA==
=fKqK
-----END PGP PUBLIC KEY BLOCK-----
"""
const SIGNATURE := """-----BEGIN PGP SIGNATURE-----

iKcEABMJAC8WIQQRaea80fecMhBj0/pYIt+eh/8W6AUCazcS5REccDM4NEBleGFt
cGxlLm9yZwAKCRBYIt+eh/8W6HekAX4v9YFABdu2bPzWA3K14aBO6YrNPbTdb/0Q
3ZkVfAcke1a9hTw55TXMWnq8wCyu4gkBgI3ruishiECZv7dGqUGK6KY+FNoldECM
lcJ8HUBssQt+8Nxj2VvX/xIeEGsBlZYksg==
=5iho
-----END PGP SIGNATURE-----
"""
