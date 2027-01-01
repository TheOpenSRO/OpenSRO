#!/bin/bash
# Puts the launcher (OpenLauncher, another repository: https://github.com/TrueSRO/OpenLauncher)
# beside an exported game, for the release zips (round 1326, OURS).
#   client/tools/get_launcher.sh fetch                      # the pinned release, checked, into $LAUNCHER_DIR
#   client/tools/get_launcher.sh put windows|linux|macos <folder> [TrueSRO|OpenSRO] [version]
# The release is the one native/openlauncher.pin names. Its list of hashes must carry a
# signature by a key in client/update_keys, and every file must be as the list says.
# The launcher that comes with the game has no server's address in it: it starts the game
# and hands over the options and the language. A server's own launcher is built in
# OpenFilter, from the same programs.
# On macOS it is in a folder of its own, Launcher/: the updater of every client so far takes
# an update only when there is exactly one .app beside the notices (AutoUpdater.staged_app).
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"; root="$here/../.."
dir="${LAUNCHER_DIR:-$root/native/target/openlauncher}"
version="$(sed -n 's/^version *= *\(v[0-9][0-9.]*\)$/\1/p' "$root/native/openlauncher.pin")"
[ -n "$version" ] || { echo "native/openlauncher.pin names no version" >&2; exit 2; }
url="${LAUNCHER_URL:-https://github.com/TrueSRO/OpenLauncher/releases/download/$version}"
tool=openlauncher-tool-linux-x86_64

check() {
  local ring; ring="$(mktemp -d)"
  gpg --homedir "$ring" --batch --quiet --import "$root"/client/update_keys/*.asc
  gpg --homedir "$ring" --batch --quiet --trust-model always --verify "$dir/SHA3-384SUMS.asc" "$dir/SHA3-384SUMS" \
    || { rm -rf "$ring"; echo "the launcher's list of files is not signed by a key of ours" >&2; exit 1; }
  rm -rf "$ring"
  [ "$(head -1 "$dir/SHA3-384SUMS")" = "# release: $version" ] || { echo "the list is not of $version" >&2; exit 1; }
  local name want
  for name in "$tool" openlauncher-windows-x86_64.exe openlauncher-linux-x86_64 openlauncher-macos-universal THIRD_PARTY_NOTICES.txt; do
    want="$(awk -v n="$name" '$2 == n { print $1 }' "$dir/SHA3-384SUMS")"
    [ -n "$want" ] && [ "$(openssl dgst -sha3-384 -r "$dir/$name" | cut -d' ' -f1)" = "$want" ] \
      || { echo "$name is not what the signed list says" >&2; exit 1; }
  done
}

case "${1:-}" in
  fetch)
    mkdir -p "$dir"
    for name in SHA3-384SUMS SHA3-384SUMS.asc "$tool" openlauncher-windows-x86_64.exe openlauncher-linux-x86_64 openlauncher-macos-universal THIRD_PARTY_NOTICES.txt; do
      curl -fsSL --retry 3 -o "$dir/$name" "$url/$name"
    done
    check; chmod +x "$dir/$tool"; echo "OpenLauncher $version is in $dir" ;;
  put)
    kind="${2:?windows, linux or macos}"; to="${3:?the folder}"; name="${4:-TrueSRO}"; shown="${5:-${GITHUB_REF_NAME:-}}"
    [[ "$shown" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]] || shown=""
    case "$kind" in
      windows) game="$name.exe"; from=openlauncher-windows-x86_64.exe; out="$to/$name Launcher.exe" ;;
      linux) game="$name.x86_64"; from=openlauncher-linux-x86_64; out="$to/$name Launcher" ;;
      macos) game="$name.app/Contents/MacOS/$name"; from=openlauncher-macos-universal; out="$to/Launcher/$name Launcher.app"; mkdir -p "$to/Launcher" ;;
      *) echo "no system $kind" >&2; exit 2 ;;
    esac
    [ -f "$to/$game" ] || { echo "$to has no $game for the launcher to start" >&2; exit 1; }
    check
    settings="$(mktemp)"
    printf '{"name":"%s","game":"%s","version":"%s"}' "$name" "$game" "${shown#v}" > "$settings"
    "$dir/$tool" build --launcher "$dir/$from" --config "$settings" --out "$out"
    rm -f "$settings"
    [ "$kind" != linux ] || chmod +x "$out"
    # What it is made of, with the licence texts, at the end of the game's own notices.
    notices="$to/THIRD_PARTY_NOTICES.txt"
    if ! grep -qs '^THE LAUNCHER$' "$notices"; then
      { printf '\n\n================================================================\nTHE LAUNCHER\n\n%s is OpenLauncher %s, MIT,\nhttps://github.com/TrueSRO/OpenLauncher. Its own notices follow.\n\n' "${out#"$to"/}" "$version"
        cat "$dir/THIRD_PARTY_NOTICES.txt"; } >> "$notices"
    fi ;;
  *) sed -n '2,6p' "$0"; exit 2 ;;
esac
