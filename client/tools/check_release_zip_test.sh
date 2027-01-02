#!/bin/bash
# The negatives of check_release_zip.sh for the built-in bot's library (round 915, OURS): a
# check that cannot fail proves nothing, so each thing it asks for is taken out of a copy of
# a real zip, one at a time, and the check must then FAIL, and say why.
#   client/tools/check_release_zip_test.sh dist/truesro-linux.zip linux
#   client/tools/check_release_zip_test.sh dist/truesro-windows.zip windows
#   client/tools/check_release_zip_test.sh dist/truesro-macos.zip macos
# The zip given must pass as it is. Nothing is run (no --run): these are the static checks.
# Exits 1 when the good zip fails, or when a damaged one passes or fails for another reason.
set -euo pipefail
zip="${1:?zip path}"
kind="${2:?windows|linux|macos}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
case "$kind" in
  windows) top=truesro-windows; lib=truesro_native.dll; bot=obot_godot.dll; launcher="TrueSRO Launcher.exe"; program=obot-gui.exe ;;
  linux) top=truesro-linux; lib=libtruesro_native.so; bot=libobot_godot.so; launcher="TrueSRO Launcher"; program=obot-gui ;;
  macos) top=truesro-macos; app=TrueSRO.app/Contents; exe=$app/MacOS/TrueSRO; pck=$app/Resources/TrueSRO.pck
    lib=$app/Frameworks/libtruesro_native.dylib; bot=$app/Frameworks/libobot_godot.dylib
    launcher="Launcher/TrueSRO Launcher.app/Contents/MacOS/launcher"; program=oBot/obot-gui ;;
  *) echo "usage: $0 <zip> windows|linux|macos" >&2; exit 2 ;;
esac
pck="${pck:-TrueSRO.pck}"
tmp=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/var/tmp}}/check_release_zip_test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
fail=0

out=$(bash "$here/check_release_zip.sh" "$zip" "$kind" 2>&1) || { echo "$out"; echo "FAIL the zip as given does not pass"; exit 1; }
echo "ok  as given: passes"

unzip -q "$zip" -d "$tmp/good"
# $1: what was damaged; $2: the words the check must fail with; then the command that
# damages the copy in $work/$top.
negative() {
  local what="$1" want="$2"; shift 2
  local work="$tmp/work"
  rm -rf "$work"; cp -r "$tmp/good" "$work"
  (cd "$work/$top" && "$@")
  # Stored, not deflated: the check reads names and bytes, and this is quicker.
  (cd "$work" && zip -q -0 -r "$tmp/bad.zip" "$top")
  local got rc=0
  got=$(bash "$here/check_release_zip.sh" "$tmp/bad.zip" "$kind" 2>&1) || rc=$?
  rm -f "$tmp/bad.zip"
  if [ "$rc" = 0 ]; then
    echo "FAIL $what: the check passed"; fail=1
  elif ! grep -qF -- "$want" <<< "$got"; then
    echo "FAIL $what: the check failed, but not with '$want':"; grep '^FAIL' <<< "$got" || true; fail=1
  else
    echo "ok  $what: fails with '$want'"
  fi
}

cut_bot_notice() {  # the notices as they were before the round: no part for the bot's library
  awk '/^THE BUILT-IN BOT.S LIBRARY$/ {skip=1} /^THE RUST STANDARD LIBRARY/ {skip=0} !skip' \
    THIRD_PARTY_NOTICES.txt > n.txt && mv n.txt THIRD_PARTY_NOTICES.txt
}
other_commit() {  # the notices of another build of oBot
  sed -i -E 's/^( +commit +)[0-9a-f]{40}$/\10000000000000000000000000000000000000000/' THIRD_PARTY_NOTICES.txt
}
no_description() {  # a .pck made without the presets' include filter: the name is not in it
  LC_ALL=C sed -i 's#scripts/bot/obot_godot\.gdextension\.cfg#scripts/bot/xbot_godot.gdextension.cfg#g' "$pck"
}

negative "no $bot" "has no $top/$bot" rm "$bot"
other_launcher() {
  sed -i -E 's/OpenLauncher v[0-9.]+, MIT/OpenLauncher v0.0.0, MIT/' THIRD_PARTY_NOTICES.txt
}
negative "notices of another launcher" "does not name the launcher's pinned release" other_launcher
negative "no launcher" "has no $top/$launcher" rm "$launcher"
negative "no $program" "has no $top/$program" rm "$program"
[ "$kind" = windows ] || negative "$program without its executable bit" "$program is not marked executable" chmod a-x "$program"
[ "$kind" = windows ] || negative "a launcher without its executable bit" "$launcher is not marked executable" chmod a-x "$launcher"
negative "$bot with another entry symbol (the readers' library under its name)" "does not export obot_godot_init" cp "$lib" "$bot"
negative "notices without the bot's library" "does not name the built-in bot's library" cut_bot_notice
negative "notices of another commit of oBot" "does not name oBot's pinned commit" other_commit
negative "a .pck without the library's description" "does not carry scripts/bot/obot_godot.gdextension.cfg" no_description
if [ "$kind" = macos ]; then
  unsealed() {  # the bot's library as if it had been copied into the bundle after the export
    sed -i 's#<key>Frameworks/libobot_godot\.dylib</key>#<key>Frameworks/libxbot_godot.dylib</key>#' "$app/_CodeSignature/CodeResources"
  }
  negative "an executable without its executable bit" "is not marked executable in the zip" chmod a-x "$exe"
  negative "a bot's library the seal does not list" "the bundle's seal does not list Frameworks/libobot_godot.dylib" unsealed
fi

[ "$fail" = 0 ] && echo "ok  check_release_zip.sh's negatives ($kind)"
exit "$fail"
