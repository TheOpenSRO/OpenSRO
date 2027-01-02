#!/bin/bash
# Checks a release zip carries the native readers' library, and the built-in bot's (round
# 915), where the exported game looks for them (round 668; native/README.md, "CI").
#   client/tools/check_release_zip.sh dist/truesro-windows.zip windows
#   client/tools/check_release_zip.sh dist/truesro-linux.zip linux [--run]
#   client/tools/check_release_zip.sh dist/truesro-macos.zip macos
#
# Every zip must hold, in its one top-level folder: the executable, its .pck, the library
# NEXT TO the executable (Godot exports a GDExtension library beside the executable,
# editor_export_platform_pc.cpp, and OS::open_dynamic_library falls back to the
# executable's folder when res://native_bin/... is not a real file; 4.2.2, 4.7.2 and 4.8 alike), and
# THIRD_PARTY_NOTICES.txt. The .pck must carry truesro_native.gdextension and the
# .godot/extension_list.cfg that names it, or the exported game never loads the library.
# The library itself goes through check_native_library.sh (imports, export, stripped).
# Round 760 (Godot 4.7.2): the executable must be an engine the library accepts -- its
# version string (`4.7.2.stable.official` in the 4.7.2 templates, `4.8.stable.official` in
# 4.8's: no ".0", round 888) at or above the
# .gdextension's compatibility_minimum (4.7) -- or the game would refuse its own library and
# read everything in GDScript; and the notices must name the same Godot release.
#
# --run (linux only) also runs the exported game headless, twice:
#   - as shipped: the log must say "native readers ON" and "native effect simulation ON"
#     (round 763) and hold no GDExtension error;
#   - with the library renamed to .off (the fallback test): the log must say the library was
#     not found and that the GDScript readers (and effect simulation) are used.
# Round 763: the library must also carry the effect simulation's classes (both zips).
#
# Round 915 (OURS): every zip also carries the built-in bot's library, oBot's, held as
# strictly (native/README.md, "The built-in bot's library"):
#   - obot_godot.dll / libobot_godot.so NEXT TO the executable (the release workflow puts it
#     there itself: the engine's export copies only the libraries of the *.gdextension files
#     it lists, and this one's description is deliberately not one);
#   - it passes check_native_library.sh with the entry symbol its description names;
#   - the .pck carries that description, scripts/bot/obot_godot.gdextension.cfg (the export
#     presets' include filter), or the game has nothing to hand the engine;
#   - THIRD_PARTY_NOTICES.txt names oBot at the commit native/obot.pin pins and lists its
#     library's crates with their texts.
# --run then also asks of the Linux game:
#   - as shipped: its log says "OBotLibrary: the built-in bot is here (... interface N ...)"
#     with this client's own interface number, and no other OBotLibrary line;
#   - with the bot's library renamed to .off (and the readers' library in place): the log
#     holds NOTHING about it -- no OBotLibrary line, no line naming the library, no error --
#     and every check of the as-shipped run for the native readers still passes.
#
# macos (Apple silicon): the game is TrueSRO.app in the zip's one folder, beside an empty pk2
# folder and the notices. The executable is in Contents/MacOS, the .pck in
# Contents/Resources, both libraries in Contents/Frameworks, where the engine's export puts
# them (the bot's as a dependency of truesro_native.gdextension) before it seals and signs
# the bundle. So more is asked: the executable is marked executable in the zip (a zip made
# without the bit gives an app that does not start), and the bundle's seal
# (Contents/_CodeSignature/CodeResources) lists the .pck and both libraries -- a file put
# into the bundle after the export is not in it, and macOS then calls the app damaged. The
# signature itself cannot be verified here (no Apple tool on a Linux runner). Nothing is run.
# Round 1331: every zip also carries oBot's own programs (client/tools/get_obot.sh): beside the
# executable, on macOS in oBot/; marked executable where that is written down; and the notices
# name their release.
# Exits 1 on any failure.
set -euo pipefail
name=TrueSRO; low=truesro
zip="${1:?zip path}"
kind="${2:?windows|linux|macos}"
run="${3:-}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fail=0
bad() { echo "FAIL $*"; fail=1; }

case "$kind" in
  windows) top=$low-windows; exe=$name.exe; lib=truesro_native.dll; bot=obot_godot.dll; extra=truesro-compatibility.bat; launcher="$name Launcher.exe"; programs="obot.exe obot-gui.exe" ;;
  linux) top=$low-linux; exe=$name.x86_64; lib=libtruesro_native.so; bot=libobot_godot.so; extra=truesro-compatibility.sh; launcher="$name Launcher"; programs="obot obot-gui" ;;
  macos) top=$low-macos; app=$name.app/Contents; exe=$app/MacOS/$name; pck=$app/Resources/$name.pck
    lib=$app/Frameworks/libtruesro_native.dylib; bot=$app/Frameworks/libobot_godot.dylib
    extra="$app/Info.plist $app/_CodeSignature/CodeResources pk2/PUT_YOUR_PK2_FILES_HERE.txt"
    where="inside $name.app (Contents/Frameworks)"; launcher="Launcher/$name Launcher.app/Contents/MacOS/launcher"; programs="oBot/obot oBot/obot-gui" ;;
  *) echo "usage: $0 <zip> windows|linux|macos [--run]" >&2; exit 2 ;;
esac
pck="${pck:-$name.pck}"
[ -n "${where:-}" ] || where="next to the game's executable"

listing=$(unzip -Z1 "$zip")
# $extra: the Compatibility launcher (round 693), the way in for a machine without Vulkan;
# on macOS the bundle's own files and the empty pk2 folder beside it.
for f in "$exe" "$pck" "$lib" "$bot" THIRD_PARTY_NOTICES.txt $extra; do
  grep -qx "$top/$f" <<< "$listing" || bad "$zip has no $top/$f"
done
echo "$zip: $(grep -c . <<< "$listing") entries"
# Round 1326: the launcher that comes with the game (client/tools/get_launcher.sh). On macOS
# never beside the game's .app: see the count of .app below.
grep -qx "$top/$launcher" <<< "$listing" || bad "$zip has no $top/$launcher"
[ "$kind" = windows ] || unzip -Z "$zip" "$top/$launcher" 2>/dev/null | grep -q '^-rwx' || bad "$launcher is not marked executable in the zip"
for f in $programs; do
  grep -qx "$top/$f" <<< "$listing" || { bad "$zip has no $top/$f"; continue; }
  [ "$kind" = windows ] || unzip -Z "$zip" "$top/$f" 2>/dev/null | grep -q '^-rwx' || bad "$f is not marked executable in the zip"
done

tmp=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/var/tmp}}/check_release_zip.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
unzip -q "$zip" -d "$tmp"
dir="$tmp/$top"
if [ "$kind" = macos ]; then
  unzip -Z "$zip" "$top/$exe" 2>/dev/null | grep -q '^-rwx' || bad "$exe is not marked executable in the zip (the app would not start)"
  [ "$(grep -c "^$top/[^/]*\.app/\$" <<< "$listing" || true)" = 1 ] || bad "$zip does not hold exactly one .app in $top/"
  seal="$dir/$app/_CodeSignature/CodeResources"
  if [ -f "$seal" ]; then
    for f in Resources/$name.pck "Frameworks/${lib##*/}" "Frameworks/${bot##*/}"; do
      grep -q "<key>$f</key>" "$seal" || bad "the bundle's seal does not list $f (put into the bundle after the export signed it?)"
    done
  fi
fi
if [ -f "$dir/$pck" ]; then
  in_pck=$(LC_ALL=C grep -aoE 'res://truesro_native\.gdextension|truesro_native\.gdextension|\.godot/extension_list\.cfg' "$dir/$pck" | sort -u || true)
  grep -q 'truesro_native.gdextension' <<< "$in_pck" || bad "$name.pck does not carry truesro_native.gdextension"
  # Round 1324: what the game itself brings and would miss only when it is needed: the
  # start window's own picture, and the keys an update is checked with (round 1322).
  for f in 'start_window\.png' 'update_keys/[A-Za-z0-9_.-]+\.asc'; do
    LC_ALL=C grep -aqE "$f" "$dir/$pck" || bad "$name.pck does not carry $f"
  done
  grep -q 'extension_list.cfg' <<< "$in_pck" || bad "$name.pck does not carry .godot/extension_list.cfg"
  # Round 915: the bot's library is described by a file the engine does not list
  # (OBotLibrary.CONFIG); it reaches the .pck only through the presets' include filter.
  LC_ALL=C grep -aq 'scripts/bot/obot_godot\.gdextension\.cfg' "$dir/$pck" \
    || bad "$name.pck does not carry scripts/bot/obot_godot.gdextension.cfg (export_presets.cfg's include_filter)"
fi
# The engine in the zip against the library's floor (round 760).
floor=$(sed -n 's/^compatibility_minimum *= *"\{0,1\}\([0-9.]*\)"\{0,1\}.*/\1/p' "$here/../truesro_native.gdextension" | head -1)
engine=""
if [ -f "$dir/$exe" ]; then
  engine=$(LC_ALL=C grep -aoE '[0-9]+\.[0-9]+(\.[0-9]+)?\.stable\.official' "$dir/$exe" | head -1 | sed 's/\.stable\.official//' || true)
  echo "engine: Godot ${engine:-unknown}; the library's floor: ${floor:-unknown}"
  if [ -z "$engine" ] || [ -z "$floor" ]; then
    bad "could not read the engine version from $exe or the floor from truesro_native.gdextension"
  elif [ "$(printf '%s\n%s\n' "$floor" "$engine" | sort -V | head -1)" != "$floor" ]; then
    bad "$exe is Godot $engine, below the native library's compatibility_minimum $floor"
  fi
fi
if [ -f "$dir/$lib" ]; then
  bash "$here/check_native_library.sh" "$dir/$lib" "$kind" || fail=1
  # Round 763: the library carries the effect simulation (its classes are registered by name).
  for cls in SrEfpSim SrEfpTemplate SrEfpBatch SrEfpHosts; do
    LC_ALL=C grep -aq "$cls" "$dir/$lib" || bad "$lib lacks $cls (the effect simulation, round 763)"
  done
  sha256sum "$dir/$lib" | sed "s#$tmp/##"
fi
# Round 915: the built-in bot's library, by the entry symbol its description names and the
# interface number this client was written for.
bot_cfg="$here/../scripts/bot/obot_godot.gdextension.cfg"
bot_entry=$(sed -n 's/^entry_symbol *= *"\([A-Za-z0-9_]*\)".*/\1/p' "$bot_cfg" | head -1)
bot_api=$(sed -n 's/^const API *:= *\([0-9]*\).*/\1/p' "$here/../scripts/bot/obot_library.gd" | head -1)
bot_pin=$(sed -n 's/^commit[[:space:]]*=[[:space:]]*\([0-9a-f]*\).*/\1/p' "$here/../../native/obot.pin" | head -1)
if [ -z "$bot_entry" ] || [ -z "$bot_api" ] || [ -z "$bot_pin" ]; then
  bad "could not read the bot library's entry symbol ($bot_cfg), OBotLibrary.API or native/obot.pin's commit"
fi
if [ -f "$dir/$bot" ] && [ -n "$bot_entry" ]; then
  bash "$here/check_native_library.sh" "$dir/$bot" "$kind" "$bot_entry" || fail=1
  # The one class the client asks the library for (OBotLibrary.CLASS).
  LC_ALL=C grep -aq 'OBotEmbedded' "$dir/$bot" || bad "$bot lacks the class OBotEmbedded"
  sha256sum "$dir/$bot" | sed "s#$tmp/##"
fi
if [ -f "$dir/THIRD_PARTY_NOTICES.txt" ]; then
  notices="$dir/THIRD_PARTY_NOTICES.txt"
  grep -q "^THE BUILT-IN BOT'S LIBRARY" "$notices" || bad "THIRD_PARTY_NOTICES.txt does not name the built-in bot's library"
  grep -q "^${bot##*/}, $where, is oBot" "$notices" || bad "THIRD_PARTY_NOTICES.txt does not say what $bot is"
  if [ -n "$bot_pin" ] && ! grep -qE "^ +commit +$bot_pin\$" "$notices"; then
    bad "THIRD_PARTY_NOTICES.txt does not name oBot's pinned commit $bot_pin"
  fi
  grep -q "^FULL LICENCE TEXTS OF THE CRATES OF OBOT'S LIBRARY" "$notices" || bad "THIRD_PARTY_NOTICES.txt lacks the licence texts of oBot's crates"
  grep -qE '^  obot-godot [0-9.]+  MIT  \(oBot, crates/obot-godot\)$' "$notices" || bad "THIRD_PARTY_NOTICES.txt does not list oBot's own crates"
  grep -q 'MPL-2.0' "$notices" || bad "THIRD_PARTY_NOTICES.txt names no MPL-2.0 crate"
  grep -q '^Mozilla Public License Version 2.0' "$notices" || bad "THIRD_PARTY_NOTICES.txt lacks the MPL-2.0 text"
  grep -q '^FULL LICENCE TEXTS OF THE CRATES' "$notices" || bad "THIRD_PARTY_NOTICES.txt lacks the crates' licence texts"
  grep -q '^THE RUST STANDARD LIBRARY' "$notices" || bad "THIRD_PARTY_NOTICES.txt lacks the Rust standard library's texts"
  grep -qF "OpenLauncher $(sed -n 's/^version *= *//p' "$here/../../native/openlauncher.pin"), MIT" "$notices" || bad "THIRD_PARTY_NOTICES.txt does not name the launcher's pinned release"
  grep -qF "are oBot $(sed -n 's/^version *= *//p' "$here/../../native/obot.pin"), MIT" "$notices" || bad "THIRD_PARTY_NOTICES.txt does not name the pinned release of oBot's programs"
  grep -q '^GODOT ENGINE 4\.' "$notices" || bad "THIRD_PARTY_NOTICES.txt lacks Godot Engine's licence and notices"
  if [ -n "$engine" ] && ! grep -q "^GODOT ENGINE ${engine}" "$notices"; then
    bad "THIRD_PARTY_NOTICES.txt names another Godot release than the executable's $engine"
  fi
fi

if [ "$run" = "--run" ]; then
  [ "$kind" = linux ] || { echo "--run only runs the Linux build" >&2; exit 2; }
  chmod +x "$dir/$exe"
  run_game() {  # $1: log file. HOME is the scratch dir, so user:// lands there too.
    (cd "$dir" && HOME="$tmp/home" timeout 120 "./$exe" --headless --quit-after 120 > "$1" 2>&1) || true
  }
  run_game "$tmp/on.log"
  echo "--- as shipped:"
  grep -E 'NativeAssets|EfpSimNative|GDExtension|extension' "$tmp/on.log" || true
  grep -q 'NativeAssets: native readers ON' "$tmp/on.log" || bad "the exported game did not load $lib (no 'native readers ON' line)"
  grep -q 'EfpSimNative: native effect simulation ON' "$tmp/on.log" || bad "the exported game does not simulate effects natively (no 'native effect simulation ON' line)"
  if grep -qiE 'ERROR.*(GDExtension|extension)|extension.*ERROR' "$tmp/on.log"; then bad "the exported game logged a GDExtension error with the library present"; fi
  # Round 915: the built-in bot's library, by the game's own line (OBotLibrary.available(),
  # asked by the NetClient autoload at every start), and no line of a library it refused.
  grep -E 'OBotLibrary|obot_godot' "$tmp/on.log" || true
  grep -qE "^OBotLibrary: the built-in bot is here \(oBot [0-9.]+, interface $bot_api, .*$bot\)\$" "$tmp/on.log" \
    || bad "the exported game did not load $bot (no 'OBotLibrary: the built-in bot is here (oBot x.y.z, interface $bot_api, ...$bot)' line)"
  if grep -q 'OBotLibrary: .*no built-in bot' "$tmp/on.log"; then bad "the exported game refused $bot"; fi

  # Round 915: without the bot's library there is nothing of it, and nothing else changes.
  mv "$dir/$bot" "$dir/$bot.off"
  run_game "$tmp/nobot.log"
  echo "--- with $bot renamed to $bot.off:"
  grep -E 'NativeAssets|EfpSimNative|GDExtension|extension|ERROR' "$tmp/nobot.log" || true
  if grep -iE 'OBotLibrary|OBotEmbedded|obot' "$tmp/nobot.log"; then bad "with $bot renamed away the game still logs something about it (the lines above)"; fi
  grep -q 'NativeAssets: native readers ON' "$tmp/nobot.log" || bad "with $bot renamed away the game did not load $lib (no 'native readers ON' line)"
  grep -q 'EfpSimNative: native effect simulation ON' "$tmp/nobot.log" || bad "with $bot renamed away there is no 'native effect simulation ON' line"
  if grep -qiE 'ERROR.*(GDExtension|extension|dynamic library)|extension.*ERROR' "$tmp/nobot.log"; then bad "with $bot renamed away the game logged an extension error"; fi
  # The same number of ERROR lines as the run with it: its absence adds none of any kind.
  e_on=$(grep -c 'ERROR' "$tmp/on.log" || true); e_nobot=$(grep -c 'ERROR' "$tmp/nobot.log" || true)
  echo "ERROR lines: $e_on as shipped, $e_nobot without $bot"
  [ "$e_nobot" -le "$e_on" ] || bad "without $bot the game logs more ERROR lines ($e_nobot) than with it ($e_on)"
  mv "$dir/$bot.off" "$dir/$bot"

  mv "$dir/$lib" "$dir/$lib.off"
  run_game "$tmp/off.log"
  echo "--- with $lib renamed to $lib.off:"
  grep -E 'NativeAssets|EfpSimNative|GDExtension|extension|ERROR' "$tmp/off.log" || true
  grep -q 'NativeAssets: native readers OFF' "$tmp/off.log" || bad "with the library renamed there is no 'native readers OFF' line"
  grep -q 'NativeAssets: native readers ON' "$tmp/off.log" && bad "with the library renamed the game still says ON"
  grep -q 'EfpSimNative: native effect simulation OFF' "$tmp/off.log" || bad "with the library renamed there is no 'native effect simulation OFF' line"
  # Round 915: the bot's library does not need the readers' one.
  grep -q '^OBotLibrary: the built-in bot is here' "$tmp/off.log" || bad "with $lib renamed the game did not load $bot"
  mv "$dir/$lib.off" "$dir/$lib"
fi

[ "$fail" = 0 ] && echo "ok  $zip ($kind)"
exit "$fail"
