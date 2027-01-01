extends RefCounted
class_name UpdateTrust

## What a published update must prove before this client offers and installs it
## (round 1322, OURS; docs/SIGNED_UPDATES.md): the release carries SUMS_NAME, the
## SHA3-384 of every zip and the version they belong to, and SUMS_NAME.asc, an
## OpenPGP signature over that file. The signature is checked first, with the
## keys this install trusts; then the zip's SHA3-384.
##
## Everything a project or an operator may want to change is a setting:
## - where updates come from: `updates.url` in setting/config.yaml, else the
##   project setting URL_SETTING;
## - whether the signature is needed: `updates.verify`, else VERIFY_SETTING;
## - the trusted keys: every *.asc in setting/update_keys, and when that folder
##   has none, every *.asc in the build's own folder, KEYS_SETTING.
##
## The cryptography is the native library's (native/src/core/release_sig.rs):
## Godot has neither SHA-3 nor OpenPGP. Without the library an update that needs
## the check is refused, never installed unchecked.

const URL_SETTING := "truesro/updates/url"
const VERIFY_SETTING := "truesro/updates/verify"
const KEYS_SETTING := "truesro/updates/keys"
## The operator's keys, in ClientConfig.setting_dir().
const OWN_KEYS_DIR := "update_keys"
const SUMS_NAME := "SHA3-384SUMS"
const SIGNATURE_NAME := SUMS_NAME + ".asc"
const RELEASE_LINE := "# release: "
## A checksum file and a signature are under 2 KB; a key with many signatures
## on it can be larger.
const MAX_BYTES := 65536
const NATIVE_CLASS := "SrNativeRelease"

## The client's settings file, read once.
static var _config: ClientConfig = null

static func config() -> ClientConfig:
	if _config == null:
		_config = ClientConfig.load_default()
	return _config

static func url() -> String:
	return config().update_url if config().update_url != "" else str(ProjectSettings.get_setting(URL_SETTING, ""))

static func wanted() -> bool:
	return config().update_verify == 1 if config().update_verify >= 0 else ProjectSettings.get_setting(VERIFY_SETTING, true) != false

## The trusted keys' texts.
static func keys() -> PackedStringArray:
	var own := keys_in(ClientConfig.setting_dir().path_join(OWN_KEYS_DIR))
	return own if not own.is_empty() else keys_in(str(ProjectSettings.get_setting(KEYS_SETTING, "")))

static func keys_in(dir: String) -> PackedStringArray:
	var out := PackedStringArray()
	if dir == "" or not DirAccess.dir_exists_absolute(dir):
		return out
	for file in DirAccess.get_files_at(dir):
		if file.get_extension().to_lower() != "asc":
			continue
		var raw := FileAccess.get_file_as_bytes(dir.path_join(file))
		if raw.is_empty() or raw.size() > MAX_BYTES:
			print("TrueSRO update: the key file %s is empty or too large -- ignored" % file)
			continue
		out.append(raw.get_string_from_ascii())
	return out

## The library's checker, or null without one.
static func native() -> Object:
	return ClassDB.instantiate(NATIVE_CLASS) if ClassDB.class_exists(NATIVE_CLASS) else null

## The SHA3-384 that `sums` gives for `asset_name` of release `tag`, once
## `signature` is found to be a trusted key's: {"sha3", "key"} or {"error"}.
static func expected(sums: PackedByteArray, signature: PackedByteArray, tag: String, asset_name: String,
		trusted: PackedStringArray, checker: Object) -> Dictionary:
	if checker == null:
		return {"error": "this build has no library that can check signatures"}
	if trusted.is_empty():
		return {"error": "no trusted key is installed"}
	var verdict: Dictionary = checker.call("verify", sums, signature, trusted)
	if str(verdict.get("key", "")) == "":
		return {"error": str(verdict.get("error", "the signature could not be checked"))}
	var found := listed(sums.get_string_from_ascii(), tag, asset_name)
	if not found.has("error"):
		found["key"] = verdict["key"]
	return found

## {"sha3"} for `asset_name` in a checksum file of release `tag`, or {"error"}.
## Without the version, an older release's files with their good signature could
## be handed out as a new one.
static func listed(text: String, tag: String, asset_name: String) -> Dictionary:
	var release := ""
	var sha3 := ""
	for line in text.split("\n"):
		line = line.trim_suffix("\r")
		if line.begins_with(RELEASE_LINE):
			if release != "":
				return {"error": "the checksum file names two releases"}
			release = line.substr(RELEASE_LINE.length()).strip_edges()
		elif line.length() > 98 and line.substr(98) == asset_name and line[96] == " " and line[97] in [" ", "*"]:
			if sha3 != "":
				return {"error": "the checksum file lists %s twice" % asset_name}
			sha3 = line.left(96).to_lower()
	if release != tag:
		return {"error": "the checksum file is for release '%s', not %s" % [release, tag]}
	if sha3 == "" or not sha3.is_valid_hex_number():
		return {"error": "the checksum file does not list %s" % asset_name}
	return {"sha3": sha3}

## Why the downloaded file is not the one that was signed, or "".
static func file_problem(path: String, sha3: String, checker: Object) -> String:
	var actual := str(checker.call("sha3_384_file", ProjectSettings.globalize_path(path))) if checker != null else ""
	if actual == "":
		return "its SHA3-384 could not be read"
	return "" if actual == sha3 else "sha3-384 %s, the release signed %s" % [actual, sha3]
